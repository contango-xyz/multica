// Smart inbox rows (contango, docs/contango/SMART-INBOX.md): one row per card,
// keyed like every Inbox row (`issue_id ?? id`), so selection, the kept open
// row and the issue's inbox bar work on Smart rows exactly as on Classic's.
//
// A card with an unresolved action signal (any group but fyi) shows its
// newest action signal, with the card's other entries (the mention that
// tagged you, comments, status changes, more signals) folded into it. The row
// keeps the signal's title, summary and rank, shows the sender of the latest
// mention, anchors on that mention's comment, and is unread while any folded
// entry is. Every other card is the row Classic shows for it.

import {
  groupInboxRows,
  inboxGroupRow,
  sortInboxNewestFirst,
  withCommentAnchor,
  type InboxAnchorOptions,
} from "./group";
import { signalDetails } from "./smart";
import type { InboxItem } from "../types";

const ADDRESSED = new Set<InboxItem["type"]>(["mentioned", "review_requested"]);

export interface SmartRows {
  /** The rows the Smart view lists, newest first. */
  items: InboxItem[];
  /**
   * Row id → every stored entry it stands for, newest first: what read and
   * archive act on, and the card's signals the detail lists.
   */
  entries: Map<string, InboxItem[]>;
}

function isActionSignal(item: InboxItem): boolean {
  const group = signalDetails(item)?.group;
  return !!group && group !== "fyi";
}

function foldInto(signal: InboxItem, group: readonly InboxItem[]): InboxItem {
  const others = group.filter((e) => e.id !== signal.id);
  const mention = others.find((e) => ADDRESSED.has(e.type));
  const commentId =
    mention?.details?.comment_id ?? others.find((e) => e.details?.comment_id)?.details?.comment_id;
  return {
    ...signal,
    // The sender is whoever tagged you; with no mention it stays the system.
    ...(mention ? { actor_type: mention.actor_type, actor_id: mention.actor_id } : {}),
    read: group.every((e) => e.read),
    details: {
      ...(signal.details ?? {}),
      ...(commentId ? { comment_id: commentId } : {}),
    },
  };
}

/**
 * One row per card from the active (unarchived, unsnoozed) notifications.
 * `options` as for Classic's grouping (mobile renders no app requests).
 */
export function buildSmartRows(active: readonly InboxItem[], options?: InboxAnchorOptions): SmartRows {
  const entries = new Map<string, InboxItem[]>();
  const items: InboxItem[] = [];
  for (const group of groupInboxRows(active.filter((item) => !item.archived))) {
    const host = group[0]?.issue_id ? group.find(isActionSignal) : undefined;
    const row = host ? foldInto(host, group) : inboxGroupRow(group);
    if (!row) continue;
    entries.set(row.id, group);
    items.push(host ? row : withCommentAnchor(row, group, options));
  }
  return { items: sortInboxNewestFirst(items), entries };
}

/** The stored entries a row stands for (itself when unknown). */
export function smartRowEntries(rows: SmartRows, item: InboxItem): InboxItem[] {
  return rows.entries.get(item.id) ?? [item];
}

/** The card's live signals, newest first: what the detail's briefs show. */
export function smartRowSignals(rows: SmartRows, item: InboxItem): InboxItem[] {
  return smartRowEntries(rows, item).filter((entry) => entry.type === "signal");
}
