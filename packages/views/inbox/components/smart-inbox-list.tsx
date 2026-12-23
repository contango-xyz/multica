"use client";

// Smart inbox list on the Inbox page (contango, docs/contango/SMART-INBOX.md):
// Classic's rows, one per card, grouped into Smart's ranked sections. Selection,
// archive and the row context menu are the page's; each section header adds
// its count, its top entry's reason and section actions. The Work panel shows
// the same sections itself (inbox-section.tsx).

import { useRef, type KeyboardEvent } from "react";
import { Archive, CheckCheck, Inbox, MoreHorizontal } from "@multica/ui/icons";
import { inboxRowKey } from "@multica/core/inbox/open-row";
import { ageTint, type SmartEntry, type SmartSection } from "@multica/core/inbox/smart";
import { isEditableShortcutTarget } from "@multica/core/shortcuts";
import { isImeComposing } from "@multica/core/utils";
import type { InboxItem } from "@multica/core/types";
import { IconButton } from "@multica/ui/components/common/icon-button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@multica/ui/components/ui/dropdown-menu";
import { useT } from "../../i18n";
import { InboxListItem } from "./inbox-list-item";
import { useReasonText } from "./smart-inbox";

export function SmartInboxList({
  sections,
  selectedKey,
  onSelect,
  onAction,
  onArchiveSection,
  onMarkSectionRead,
  emptyLabel,
}: {
  sections: SmartSection[];
  selectedKey: string;
  onSelect: (item: InboxItem) => void;
  onAction: (id: string) => void;
  onArchiveSection: (entries: SmartEntry[]) => void;
  onMarkSectionRead: (entries: SmartEntry[]) => void;
  emptyLabel?: string;
}) {
  const { t } = useT("inbox");
  const scrollRef = useRef<HTMLDivElement>(null);
  const flat = sections.flatMap((s) => s.entries.map((e) => e.item));

  // Arrow keys walk the rows across sections, like Classic's list.
  const handleKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
    if (event.defaultPrevented || isImeComposing(event)) return;
    if (event.metaKey || event.ctrlKey || event.altKey || event.shiftKey) return;
    if (isEditableShortcutTarget(event.target)) return;
    event.preventDefault();
    const current = flat.findIndex((item) => inboxRowKey(item) === selectedKey);
    const step = event.key === "ArrowDown" ? 1 : -1;
    const next =
      current < 0 ? (step === 1 ? 0 : flat.length - 1) : Math.min(Math.max(current + step, 0), flat.length - 1);
    const item = flat[next];
    if (!item || next === current) return;
    scrollRef.current
      ?.querySelector(`[data-inbox-row-key="${CSS.escape(inboxRowKey(item))}"]`)
      ?.scrollIntoView({ block: "nearest" });
    onSelect(item);
  };

  return (
    <div
      ref={scrollRef}
      tabIndex={-1}
      onKeyDown={handleKeyDown}
      className="flex-1 min-h-0 overflow-y-auto overflow-x-hidden outline-none"
    >
      <div className="px-2 py-1">
        {sections.length === 0 ? (
          <div className="flex flex-col items-center justify-center py-16 text-muted-foreground">
            <Inbox className="mb-3 h-8 w-8 text-faint-foreground" />
            <p className="text-body">{emptyLabel ?? t(($) => $.smart.empty)}</p>
          </div>
        ) : (
          sections.map((section) => (
            <SmartListSection
              key={section.id}
              section={section}
              selectedKey={selectedKey}
              onSelect={(item) => {
                scrollRef.current?.focus({ preventScroll: true });
                onSelect(item);
              }}
              onAction={onAction}
              onArchiveSection={() => onArchiveSection(section.entries)}
              onMarkSectionRead={() => onMarkSectionRead(section.entries)}
            />
          ))
        )}
      </div>
    </div>
  );
}

/** A section's heading: its name, count and top entry's reason. */
export function SmartSectionHeading({ section, id }: { section: SmartSection; id?: string }) {
  const { t } = useT("inbox");
  const reasonText = useReasonText();
  const top = section.entries[0];
  return (
    <span id={id} className="flex min-w-0 flex-1 items-center whitespace-nowrap text-caption text-muted-foreground">
      <span className="font-medium text-foreground">{t(($) => $.smart.sections[section.id])}</span>
      <span className="tabular-nums">&nbsp;· {section.entries.length}</span>
      {top && section.id !== "fyi" && <span className="min-w-0 truncate">&nbsp;· {reasonText(top)}</span>}
    </span>
  );
}

/** Mark read / Archive all for one section. */
export function SmartSectionMenu({
  onMarkRead,
  onArchiveAll,
  className,
}: {
  onMarkRead: () => void;
  onArchiveAll: () => void;
  className?: string;
}) {
  const { t } = useT("inbox");
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <IconButton
            label={t(($) => $.smart.section_actions)}
            tooltipSide="bottom"
            size="icon-xs"
            className={className ?? "shrink-0 text-muted-foreground"}
          />
        }
      >
        <MoreHorizontal className="size-3.5" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-auto">
        <DropdownMenuItem onClick={onMarkRead}>
          <CheckCheck className="h-4 w-4" />
          {t(($) => $.smart.mark_section_read)}
        </DropdownMenuItem>
        <DropdownMenuItem onClick={onArchiveAll}>
          <Archive className="h-4 w-4" />
          {t(($) => $.smart.archive_section)}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function SmartListSection({
  section,
  selectedKey,
  onSelect,
  onAction,
  onArchiveSection,
  onMarkSectionRead,
}: {
  section: SmartSection;
  selectedKey: string;
  onSelect: (item: InboxItem) => void;
  onAction: (id: string) => void;
  onArchiveSection: () => void;
  onMarkSectionRead: () => void;
}) {
  const headingId = `smart-section-${section.id}`;
  return (
    <section aria-labelledby={headingId} className="pt-2 first:pt-1">
      <div className="flex items-center gap-1 px-2">
        <h2 className="flex min-w-0 flex-1 items-center py-1">
          <SmartSectionHeading section={section} id={headingId} />
        </h2>
        <SmartSectionMenu onMarkRead={onMarkSectionRead} onArchiveAll={onArchiveSection} />
      </div>
      <ul>
        {section.entries.map((entry) => {
          const key = inboxRowKey(entry.item);
          return (
            <li key={entry.item.id} data-inbox-row-key={key}>
              <InboxListItem
                item={entry.item}
                view="inbox"
                isSelected={key === selectedKey}
                inSmartSection
                priority={
                  entry.reason.priority === "urgent" || entry.reason.priority === "high"
                    ? entry.reason.priority
                    : undefined
                }
                ageTint={ageTint(entry)}
                waitingSince={entry.signal?.rank.since ?? undefined}
                onClick={() => onSelect(entry.item)}
                onAction={() => onAction(entry.item.id)}
              />
            </li>
          );
        })}
      </ul>
    </section>
  );
}
