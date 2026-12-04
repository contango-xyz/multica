"use client";

// Smart inbox pieces (contango, docs/contango/SMART-INBOX.md) shared by the
// Work panel's Inbox section and the Inbox page: the group filter, the
// Smart / Classic toggle, a signal's brief and the "why it ranks here" line.
// Smart is a view of upstream's Inbox tab: its rows, selection, snooze and
// archive are upstream's; only the order, the sections and the briefs are
// ours.

import { ExternalLink, LayoutTemplate, List, Sparkles } from "@multica/ui/icons";
import type { SmartEntry, SmartSectionId } from "@multica/core/inbox/smart";
import { signalDetails } from "@multica/core/inbox/smart";
import {
  smartInboxFilterCount,
  useSmartInboxFilters,
  useSmartInboxFilterStore,
} from "@multica/core/inbox/smart-filter-store";
import { useSmartInboxViewStore } from "@multica/core/inbox/smart-view-store";
import type { InboxItem } from "@multica/core/types";
import { Button } from "@multica/ui/components/ui/button";
import { IconButton } from "@multica/ui/components/common/icon-button";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@multica/ui/components/ui/dropdown-menu";
import { cn } from "@multica/ui/lib/utils";
import { useT } from "../../i18n";
import { useTimeAgo } from "./inbox-list-item";
import { getInboxDisplayTitle } from "./inbox-display";
import { useInboxTabsOn, useSmartInboxOn } from "./use-smart-inbox";
import { SignalReplyButton } from "./signal-reply-button";
import { SignalBody } from "./signal-body";
import { BriefFields, isPostMergeSignal, MergeFacts, mergeReviewUrl } from "./smart-tabs";

export const SMART_SECTION_IDS: SmartSectionId[] = [
  "merge",
  "decision",
  "access",
  "stalled",
  "blocking",
  "alert",
  "mentions",
  "fyi",
];

/** "Urgent · blocks 3 · 6h": why an entry ranks where it does. */
export function useReasonText() {
  const { t } = useT("inbox");
  const timeAgo = useTimeAgo();
  return (entry: SmartEntry): string => {
    const parts: string[] = [];
    if (entry.reason.priority !== "none") {
      parts.push(t(($) => $.smart.priority[entry.reason.priority]));
    }
    if (entry.reason.blocks > 0) {
      parts.push(t(($) => $.smart.blocks, { count: entry.reason.blocks }));
    }
    parts.push(timeAgo(entry.signal?.rank.since ?? entry.item.created_at));
    return parts.join(" · ");
  };
}

/** Smart's group filter: sections, "Needs my action only" and "Urgent only". */
export function SmartFilterMenu({ wsId, className }: { wsId: string; className?: string }) {
  const { t } = useT("inbox");
  const filters = useSmartInboxFilters(wsId);
  const toggleGroup = useSmartInboxFilterStore((s) => s.toggleGroup);
  const toggleNeedsYouOnly = useSmartInboxFilterStore((s) => s.toggleNeedsYouOnly);
  const toggleUrgentOnly = useSmartInboxFilterStore((s) => s.toggleUrgentOnly);
  const clear = useSmartInboxFilterStore((s) => s.clearSmartFilters);
  const count = smartInboxFilterCount(filters);
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <IconButton
            variant={count > 0 ? "default" : "ghost"}
            size="icon-sm"
            label={t(($) => $.smart.filters.tooltip)}
            tooltipSide="bottom"
            className={cn(
              "text-muted-foreground",
              count > 0 && "w-auto gap-1 bg-brand px-2 text-white hover:bg-brand/90",
              className,
            )}
          />
        }
      >
        <List className="size-4" />
        {count > 0 && <span className="text-caption tabular-nums">{count}</span>}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-auto min-w-48">
        <DropdownMenuCheckboxItem checked={filters.needsYouOnly} onCheckedChange={() => toggleNeedsYouOnly(wsId)}>
          {t(($) => $.smart.filters.needs_you)}
        </DropdownMenuCheckboxItem>
        <DropdownMenuCheckboxItem checked={filters.urgentOnly} onCheckedChange={() => toggleUrgentOnly(wsId)}>
          {t(($) => $.smart.filters.urgent_only)}
        </DropdownMenuCheckboxItem>
        <DropdownMenuSeparator />
        {SMART_SECTION_IDS.map((id) => (
          <DropdownMenuCheckboxItem
            key={id}
            checked={filters.groups.includes(id)}
            onCheckedChange={() => toggleGroup(wsId, id)}
          >
            {t(($) => $.smart.sections[id])}
          </DropdownMenuCheckboxItem>
        ))}
        {count > 0 && (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuItem onClick={() => clear(wsId)}>{t(($) => $.filters.clear)}</DropdownMenuItem>
          </>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

/** Switches the Inbox tab between Smart's sections and Classic's list (remembered). */
export function SmartInboxToggle({ className }: { className?: string }) {
  const { t } = useT("inbox");
  const on = useSmartInboxOn();
  const setMode = useSmartInboxViewStore((s) => s.setMode);
  return (
    <IconButton
      label={on ? t(($) => $.smart.switch_to_classic) : t(($) => $.smart.switch_to_smart)}
      tooltipSide="bottom"
      size="icon-sm"
      variant={on ? "secondary" : "ghost"}
      aria-pressed={on}
      className={cn("text-muted-foreground", className)}
      onClick={() => setMode(on ? "classic" : "smart")}
    >
      <Sparkles className="size-4" />
    </IconButton>
  );
}

/** Switches Smart between the tabs and its sections (contango patch 43; remembered). */
export function InboxTabsToggle({ className }: { className?: string }) {
  const { t } = useT("inbox");
  const on = useInboxTabsOn();
  const setTabsMode = useSmartInboxViewStore((s) => s.setTabsMode);
  return (
    <IconButton
      label={on ? t(($) => $.smart.tabs.switch_to_sections) : t(($) => $.smart.tabs.switch_to_tabs)}
      tooltipSide="bottom"
      size="icon-sm"
      variant={on ? "secondary" : "ghost"}
      aria-pressed={on}
      className={cn("text-muted-foreground", className)}
      onClick={() => setTabsMode(on ? "sections" : "tabs")}
    >
      <LayoutTemplate className="size-4" />
    </IconButton>
  );
}

/**
 * The smart part of a signal: the ask, why it's here, its one-tap answers
 * (patch 18; the first one is the primary button) and its link actions, shown
 * compactly above the issue thread. `showTitleAndBody` is off where the
 * surrounding detail already shows them (a signal without a card).
 */
export function SignalBrief({
  item,
  reason,
  showTitleAndBody = true,
}: {
  item: InboxItem;
  /** The rank line ("Urgent · blocks 3 · 6h"), when the row ranks it. */
  reason?: string;
  showTitleAndBody?: boolean;
}) {
  const { t } = useT("inbox");
  const signal = signalDetails(item);
  if (!signal) return null;
  const body = showTitleAndBody ? item.body : null;
  // A reply can only post on the signal's own card.
  const replies = item.issue_id ? signal.replies : [];
  // Inbox tabs (patch 43): a merge ask is approved on GitHub, so its review
  // page leads; the feeder's plain-words brief stands in for the body.
  const reviewUrl = mergeReviewUrl(signal);
  const postMerge = isPostMergeSignal(signal);
  return (
    <div data-testid="signal-brief" className="space-y-2">
      <header className="space-y-1">
        {showTitleAndBody && <h2 className="break-words text-body font-semibold">{getInboxDisplayTitle(item)}</h2>}
        {signal.summary && <p className="break-words text-body text-muted-foreground">{signal.summary}</p>}
        {reason && <p className="text-caption text-muted-foreground">{reason}</p>}
      </header>
      {signal.brief ? (
        <BriefFields brief={signal.brief} />
      ) : (
        body && <SignalBody body={body} className="text-body" />
      )}
      {signal.merge && !postMerge && <MergeFacts merge={signal.merge} />}
      {(signal.actions.length > 0 || replies.length > 0 || reviewUrl) && (
        <div className="flex flex-row flex-wrap gap-2">
          {reviewUrl && (
            <Button
              variant={postMerge ? "outline" : "default"}
              size="sm"
              render={<a href={reviewUrl} target="_blank" rel="noopener noreferrer" />}
              nativeButton={false}
            >
              <span className="truncate">
                {postMerge ? t(($) => $.smart.tabs.review_on_github) : t(($) => $.smart.tabs.approve_on_github)}
              </span>
              <ExternalLink className="h-3.5 w-3.5 shrink-0" />
            </Button>
          )}
          {replies.map((reply, i) => (
            <SignalReplyButton
              key={`reply-${reply.index}`}
              item={item}
              reply={reply}
              variant={i === 0 ? "default" : "outline"}
              size="sm"
            />
          ))}
          {signal.actions.map((action, i) => (
            <Button
              key={`${action.url}-${i}`}
              variant={i === 0 && replies.length === 0 && !reviewUrl ? "default" : "outline"}
              size="sm"
              render={<a href={action.url} target="_blank" rel="noopener noreferrer" />}
              nativeButton={false}
            >
              <span className="truncate">{action.label}</span>
              <ExternalLink className="h-3.5 w-3.5 shrink-0" />
            </Button>
          ))}
        </div>
      )}
    </div>
  );
}

/**
 * Every live signal on the open card, newest first, above its thread. A card
 * is one row in Smart, so a second ask on it is shown here rather than lost.
 */
export function SignalBriefs({
  signals,
  reasonFor,
  showTitleAndBody,
}: {
  signals: InboxItem[];
  reasonFor?: (item: InboxItem) => string | undefined;
  showTitleAndBody: boolean;
}) {
  if (signals.length === 0) return null;
  // Height, scrolling and the drag handle belong to ResizableSignalBrief.
  return (
    <div className="space-y-3">
      {signals.map((signal) => (
        <SignalBrief
          key={signal.id}
          item={signal}
          reason={reasonFor?.(signal)}
          showTitleAndBody={showTitleAndBody}
        />
      ))}
    </div>
  );
}
