// @vitest-environment node
import { describe, expect, it } from "vitest";
import type { InboxItem } from "../types";
import { buildSmartRows, smartRowEntries, smartRowSignals } from "./smart-fold";
import { buildSmartSections, doThisFirst, smartCounters } from "./smart";

const NOW = Date.parse("2026-11-02T12:00:00Z");
const hoursAgo = (h: number) => new Date(NOW - h * 3_600_000).toISOString();

function item(over: Partial<Omit<InboxItem, "details">> & { details?: unknown }): InboxItem {
  return {
    id: "x", workspace_id: "ws", recipient_type: "member", recipient_id: "me",
    actor_type: null, actor_id: null, type: "status_changed", severity: "info",
    issue_id: null, title: "t", body: null, issue_status: null, read: true, archived: false,
    created_at: hoursAgo(1),
    ...over,
    details: (over.details ?? null) as InboxItem["details"],
  };
}
const signal = (id: string, group: string, over: Partial<Omit<InboxItem, "details">> = {}) =>
  item({
    id, type: "signal", severity: "action_required", actor_type: "system", title: `Signal ${id}`, read: true,
    details: { key: id, group, summary: `why ${id}`, actions: [], rank: { priority: "high", blocks: 2, since: hoursAgo(6) } },
    ...over,
  });

describe("buildSmartRows", () => {
  const rows = () =>
    buildSmartRows([
      signal("merge-ask", "merge", { issue_id: "ctg-2023", created_at: hoursAgo(0.2) }),
      item({ id: "older-mention", type: "mentioned", issue_id: "ctg-2023", actor_type: "agent", actor_id: "ohno", created_at: hoursAgo(5), details: { comment_id: "c-old" } }),
      item({ id: "mention", type: "mentioned", issue_id: "ctg-2023", actor_type: "agent", actor_id: "brooks", read: false, created_at: hoursAgo(2), details: { comment_id: "c-new" } }),
      item({ id: "status", type: "status_changed", issue_id: "ctg-2023", created_at: hoursAgo(1) }),
      item({ id: "other-mention", type: "mentioned", issue_id: "ctg-9", actor_type: "agent", actor_id: "sutherland", details: { comment_id: "c9" } }),
      signal("fyi-note", "fyi", { issue_id: "ctg-9" }),
    ]);

  it("folds a card's entries into its action signal: one row, the signal's group and text, the tagger's avatar", () => {
    const { items } = rows();
    const onCard = items.filter((i) => i.issue_id === "ctg-2023");
    expect(onCard).toHaveLength(1);
    expect(onCard[0]).toMatchObject({
      id: "merge-ask",
      type: "signal",
      title: "Signal merge-ask",
      actor_type: "agent",
      actor_id: "brooks",
      read: false,
    });
    expect(onCard[0]!.details).toMatchObject({ group: "merge", summary: "why merge-ask", comment_id: "c-new" });
    // The card sits in Merge approvals, not under Mentions & reviews.
    const sections = buildSmartSections(items, NOW);
    expect(sections.find((s) => s.id === "merge")!.entries.map((e) => e.item.id)).toEqual(["merge-ask"]);
    expect(sections.find((s) => s.id === "mentions")!.entries.map((e) => e.item.id)).toEqual(["other-mention"]);
  });

  it("is one row per card: a card without an action signal shows its classic row, the fyi signal folded in", () => {
    const r = rows();
    const onCard = r.items.filter((i) => i.issue_id === "ctg-9");
    expect(onCard.map((i) => i.id)).toEqual(["other-mention"]);
    expect(smartRowSignals(r, onCard[0]!).map((i) => i.id)).toEqual(["fyi-note"]);
  });

  it("read and archive act on every entry of the card", () => {
    const r = rows();
    const row = r.items.find((i) => i.id === "merge-ask")!;
    expect(smartRowEntries(r, row).map((e) => e.id)).toEqual(["merge-ask", "status", "mention", "older-mention"]);
  });

  it("a second action signal on the card folds into the newest one and stays in the card's signals", () => {
    const r = buildSmartRows([
      signal("decide", "decision", { issue_id: "ctg-7", created_at: hoursAgo(3) }),
      signal("merge", "merge", { issue_id: "ctg-7", created_at: hoursAgo(1) }),
    ]);
    expect(r.items.map((i) => i.id)).toEqual(["merge"]);
    expect(smartRowSignals(r, r.items[0]!).map((i) => i.id)).toEqual(["merge", "decide"]);
  });

  it("a signal without a card is its own row", () => {
    const r = buildSmartRows([signal("main-red", "alert"), signal("cd-red", "alert", { created_at: hoursAgo(2) })]);
    expect(r.items.map((i) => i.id)).toEqual(["main-red", "cd-red"]);
  });

  it("keeps the system sender when nobody tagged you on the card", () => {
    const { items } = buildSmartRows([
      signal("stall", "stalled", { issue_id: "ctg-5" }),
      item({ id: "st", type: "status_changed", issue_id: "ctg-5" }),
    ]);
    expect(items).toHaveLength(1);
    expect(items[0]).toMatchObject({ id: "stall", actor_type: "system" });
    expect(items[0]!.details?.comment_id).toBeUndefined();
  });
});

describe("dashboard counts cards", () => {
  it("one card with two action signals counts once and takes one Do-this-first slot", () => {
    const sections = buildSmartSections(
      [
        signal("a1", "merge", { issue_id: "card-a" }),
        signal("a2", "decision", { issue_id: "card-a" }),
        signal("b1", "access", { issue_id: "card-b" }),
      ],
      NOW,
    );
    const counters = smartCounters(sections);
    expect(counters.waiting).toBe(2);
    expect(counters.byGroup).toEqual([
      { id: "merge", count: 1 },
      { id: "decision", count: 1 },
      { id: "access", count: 1 },
    ]);
    expect(doThisFirst(sections).map((e) => e.item.issue_id)).toEqual(["card-a", "card-b"]);
  });
});
