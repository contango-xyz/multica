// @vitest-environment node
import { describe, expect, it } from "vitest";
import type { InboxItem } from "../types";
import { signalDetails } from "./smart";
import { buildSmartRows } from "./smart-fold";
import {
  archiveTargets,
  buildInboxTabs,
  cardHoursLost,
  cardRef,
  INBOX_TABS,
  inboxTabsModeFromParam,
  rowEntries,
  tabBadge,
  tabLists,
  tabHomeEntries,
  TODAY_LIMIT,
} from "./smart-tabs";
import { everyInboxKind, unreadBadgeKeys } from "./smart-tabs.fixture";

const NOW = Date.parse("2026-11-12T12:00:00Z");
const hoursAgo = (h: number) => new Date(NOW - h * 3_600_000).toISOString();

let seq = 0;
function item(over: Partial<Omit<InboxItem, "details">> & { details?: unknown }): InboxItem {
  seq += 1;
  return {
    id: `i${seq}`,
    workspace_id: "ws",
    recipient_type: "member",
    recipient_id: "u",
    actor_type: null,
    actor_id: null,
    type: "mentioned",
    severity: "info",
    issue_id: null,
    title: `item ${seq}`,
    body: null,
    issue_status: null,
    read: false,
    archived: false,
    created_at: hoursAgo(1),
    ...over,
    details: (over.details ?? null) as InboxItem["details"],
  };
}

function sig(
  group: string,
  opts: { key?: string; card?: string; blocks?: number; since?: number; extra?: Record<string, unknown> } = {},
  over: Partial<Omit<InboxItem, "details">> = {},
): InboxItem {
  seq += 1;
  const card = opts.card ?? `card${seq}`;
  return item({
    type: "signal",
    severity: "action_required",
    issue_id: card,
    created_at: hoursAgo(opts.since ?? 1),
    details: {
      key: opts.key ?? `needs-human:${card}:${seq}`,
      group,
      summary: `CTG-${seq} · waiting`,
      actions: [],
      rank: { priority: "medium", blocks: opts.blocks ?? 0, since: hoursAgo(opts.since ?? 1) },
      ...opts.extra,
    },
    ...over,
  });
}

describe("buildInboxTabs", () => {
  it("files signals into their tabs; digest and reminder entries are Today's notices", () => {
    const m = buildInboxTabs(
      [
        sig("decision"),
        sig("access"),
        sig("blocking"),
        sig("merge"),
        sig("merge", { key: "post-merge:CTG-1:core#1" }),
        sig("stalled"),
        sig("fyi"),
        sig("alert"),
        sig("decision", { key: "digest:2026-11-12" }),
        sig("decision", { key: "reminder:pending" }),
        item({ type: "mentioned" }),
      ],
      NOW,
    );
    expect(m.decisions.map((r) => r.entry.signal?.group)).toEqual(
      expect.arrayContaining(["decision", "access", "blocking"]),
    );
    expect(m.decisions).toHaveLength(3);
    expect(m.merges.approval).toHaveLength(1);
    expect(m.merges.postMerge).toHaveLength(1);
    expect(m.today.alerts).toHaveLength(1);
    // stalled, fyi, alert and the mention
    expect(m.else).toHaveLength(4);
    expect(m.else.some((e) => e.signal && /^(digest|reminder):/.test(e.signal.key))).toBe(false);
    expect(m.today.notices.map((e) => e.signal?.key).sort()).toEqual(["digest:2026-11-12", "reminder:pending"]);
    expect(m.decisions.some((r) => /^(digest|reminder):/.test(r.entry.signal?.key ?? ""))).toBe(false);
  });

  // Owner 2026-11-16: the badge showed 1, no tab showed it ("2 asks waiting on you", no card).
  it("puts a card-less reminder on Today as a notice and counts it in Today's badge", () => {
    const reminder = sig("decision", { key: "reminder:pending" }, { issue_id: null, title: "2 asks waiting on you" });
    const cardless = sig("decision", { key: "needs-human:x" }, { issue_id: null });
    const cardlessFyi = sig("fyi", {}, { issue_id: null, severity: "info" });
    const m = buildInboxTabs([reminder, cardless, cardlessFyi], NOW);
    expect(m.today.notices.map((e) => e.item.id).sort()).toEqual([reminder.id, cardless.id].sort());
    expect(m.decisions).toHaveLength(0);
    expect(m.else.map((e) => e.item.id)).toEqual([cardlessFyi.id]);
    expect(m.badges.today).toBe(2);
    const read = buildInboxTabs([{ ...reminder, read: true }], NOW);
    expect(read.today.notices).toHaveLength(1);
    expect(read.badges.today).toBe(0);
  });

  it("folds an agent's re-ask on the same card into one Decisions row", () => {
    const m = buildInboxTabs(
      [sig("decision", { card: "c1", since: 5 }), sig("decision", { card: "c1", since: 1 })],
      NOW,
    );
    expect(m.decisions).toHaveLength(1);
    expect(m.decisions[0]!.entries).toHaveLength(2);
    // The newest ask is shown; the row ranks by the older ask's score.
    expect(m.decisions[0]!.entry.waitedHours).toBeCloseTo(1);
    expect(m.decisions[0]!.score).toBe(Math.max(...m.decisions[0]!.entries.map((e) => e.score)));
  });

  it("moves finished merge asks to Everything else, never hiding them", () => {
    const merged = sig("merge", { extra: { merge: { pr: "#1", state: "merged" } } });
    const queuedCard = sig("merge", {}, { issue_status: "in_merge_queue" });
    const doneCard = sig("merge", {}, { issue_status: "done" });
    const open = sig("merge", { extra: { merge: { pr: "#2", state: "open" } } });
    const postMergeOnDoneCard = sig("merge", { key: "post-merge:CTG-9:core#9" }, { issue_status: "done" });
    const m = buildInboxTabs([merged, queuedCard, doneCard, open, postMergeOnDoneCard], NOW);
    expect(m.merges.approval.map((r) => r.entry.item.id)).toEqual([open.id]);
    expect(m.merges.postMerge.map((r) => r.entry.item.id)).toEqual([postMergeOnDoneCard.id]);
    expect(m.badges.merges).toBe(1);
    expect(m.else.map((e) => e.item.id).sort()).toEqual([merged.id, queuedCard.id, doneCard.id].sort());
  });

  it("ranks Today by score, one row per card, never a Held card, capped at 5", () => {
    const many = Array.from({ length: 7 }, (_, i) => sig("decision", { blocks: i, since: 2 }));
    const held = sig("decision", { blocks: 50, since: 50 }, { issue_status: "held" });
    const merge = sig("merge", { blocks: 20, since: 3 });
    const m = buildInboxTabs([...many, held, merge], NOW);
    expect(m.today.rows).toHaveLength(TODAY_LIMIT);
    expect(m.today.rows[0]!.entry.item.id).toBe(merge.id);
    expect(m.today.rows.some((r) => r.entry.item.id === held.id)).toBe(false);
    // Held cards still show on Decisions.
    expect(m.decisions.some((r) => r.entry.item.id === held.id)).toBe(true);
    expect(m.today.more).toBe(8 - TODAY_LIMIT);
    expect(m.badges.today).toBe(TODAY_LIMIT);
  });

  it("counts only unread rows on Everything else", () => {
    const m = buildInboxTabs([item({ read: true }), item({ read: false }), sig("fyi")], NOW);
    expect(m.badges.elseUnread).toBe(2);
  });

  it("puts an agent question on Decisions and a returning snooze on Today", () => {
    const m = buildInboxTabs(
      buildSmartRows([
        item({ id: "q", type: "agent_question", issue_id: "card-q", severity: "action_required" }),
        item({ id: "z", type: "issue_snoozed", issue_id: "card-z", severity: "action_required" }),
      ]).items,
      NOW,
    );
    expect(m.decisions.map((r) => r.entry.item.id)).toEqual(["q"]);
    expect(m.today.notices.map((e) => e.item.id)).toEqual(["z"]);
    expect(m.else).toHaveLength(0);
  });

  it("ignores archived entries", () => {
    const m = buildInboxTabs([sig("decision", {}, { archived: true })], NOW);
    expect(m.decisions).toHaveLength(0);
  });
});

// Contango patch 49: whatever the unread badge counts is on a tab.
describe("every entry the badge counts is on a tab", () => {
  const cases = everyInboxKind(NOW);
  const raw = cases.flatMap((c) => c.items);
  const model = buildInboxTabs(buildSmartRows(raw).items, NOW);
  const home = tabHomeEntries(model);
  const groupOf = (e: { item: InboxItem }) => e.item.issue_id ?? e.item.id;
  const shown = new Set(INBOX_TABS.flatMap((tab) => home[tab].map(groupOf)));
  const badge = unreadBadgeKeys(raw, NOW);

  it.each(cases.filter((c) => !/not counted/.test(c.kind)))("$kind", ({ items }) => {
    const live = items.filter((i) => !i.archived);
    expect(live.some((i) => shown.has(i.issue_id ?? i.id))).toBe(true);
  });

  it("badge count == sum of the tabs' unread cards", () => {
    const unreadOnTab = (tab: (typeof INBOX_TABS)[number]) =>
      new Set(home[tab].map(groupOf).filter((k) => badge.has(k))).size;
    const sum = INBOX_TABS.reduce((n, tab) => n + unreadOnTab(tab), 0);
    expect(badge.size).toBe(cases.filter((c) => !/not counted/.test(c.kind)).length);
    expect(sum).toBe(badge.size);
    for (const k of badge) expect(shown.has(k)).toBe(true);
  });

  // Upstream v0.14.1 snooze: a snoozed card is neither in the badge nor on a
  // tab, and is back on both once its time has passed.
  it("leaves snoozed cards out of the badge and every tab alike", () => {
    for (const c of cases.filter((k) => /snoozed/.test(k.kind))) {
      const keys = c.items.map((i) => i.issue_id ?? i.id);
      const counted = !/not counted/.test(c.kind);
      for (const k of keys) {
        expect(shown.has(k), `${c.kind} on a tab`).toBe(counted);
        expect(badge.has(k), `${c.kind} in the badge`).toBe(counted);
      }
    }
  });

  it("lists each entry on exactly one tab", () => {
    const ids = INBOX_TABS.flatMap((tab) => home[tab].map((e) => e.item.id));
    expect(new Set(ids).size).toBe(ids.length);
  });
});

describe("helpers", () => {
  it("reads the card ref from the summary", () => {
    expect(cardRef(sig("decision"))).toMatch(/^CTG-\d+$/);
    expect(cardRef(item({ details: { summary: "no ref here" } }))).toBeNull();
  });

  it("card-hours lost is blocks × hours waited", () => {
    const m = buildInboxTabs([sig("decision", { blocks: 3, since: 10 })], NOW);
    expect(cardHoursLost(m.decisions[0]!.entry)).toBeCloseTo(30);
  });

  it("parses the brief and merge facts, tolerating junk", () => {
    const parsed = signalDetails(
      sig("merge", {
        extra: {
          brief: { situation: "S", recommend: "R", default: "", reply_with: "`done`" },
          merge: { pr: "#3840", url: "javascript:x", review_url: "https://github.com/a/b/pull/1/files", ci: "purple", lines: 212, state: "weird" },
        },
      }),
    );
    expect(parsed?.brief).toEqual({ situation: "S", recommend: "R", default: "", defaultApplies: false, replyWith: "`done`" });
    expect(parsed?.merge).toMatchObject({ pr: "#3840", url: null, reviewUrl: "https://github.com/a/b/pull/1/files", ci: "unknown", lines: 212, state: "open" });
    expect(signalDetails(sig("decision"))?.brief).toBeNull();
    expect(signalDetails(sig("decision", { extra: { brief: "nonsense" } }))?.brief).toBeNull();
  });

  it("archives one entry per card, plus each entry with no card", () => {
    const m = buildInboxTabs(
      [
        sig("decision", { card: "c1", since: 3 }),
        sig("decision", { card: "c1", since: 1 }),
        sig("decision", { card: "c2" }),
        item({ type: "mentioned", issue_id: null, title: "loose 1" }),
        item({ type: "mentioned", issue_id: null, title: "loose 2" }),
      ],
      NOW,
    );
    const decisionTargets = archiveTargets(rowEntries(m.decisions));
    expect(decisionTargets.map((e) => e.item.issue_id).sort()).toEqual(["c1", "c2"]);
    expect(archiveTargets(m.else).map((e) => e.item.title).sort()).toEqual(["loose 1", "loose 2"]);
  });

  it("chooses tabs unless sections were picked", () => {
    expect(inboxTabsModeFromParam(null, null)).toBe("tabs");
    expect(inboxTabsModeFromParam("0", "tabs")).toBe("sections");
    expect(inboxTabsModeFromParam(null, "sections")).toBe("sections");
    expect(inboxTabsModeFromParam("1", "sections")).toBe("tabs");
  });
});

describe("snoozed rows (upstream's Snoozed list)", () => {
  it("leaves a snoozed card off every tab until it comes back", () => {
    const until = new Date(NOW + 3_600_000).toISOString();
    const snoozed = sig("decision", { card: "s1" }, { snoozed_until: until });
    const back = sig("decision", { card: "s2" }, { snoozed_until: hoursAgo(1) });
    const m = buildInboxTabs([snoozed, back, item({ snoozed_until: until })], NOW);
    expect(m.decisions.map((r) => r.entry.item.id)).toEqual([back.id]);
    expect(m.else).toHaveLength(0);
    expect(m.today.rows.map((r) => r.entry.item.id)).toEqual([back.id]);
  });
});

describe("tabLists", () => {
  it("lists each tab's rows in display order under their headings", () => {
    const alert = sig("alert", { key: "fix-main:x" });
    const decision = sig("decision", { blocks: 2 });
    const approval = sig("merge", { extra: { merge: { pr: "#1", state: "open" } } });
    const post = sig("merge", { key: "post-merge:CTG-1:core#2" }, { issue_status: "done" });
    const mention = item({ type: "mentioned" });
    const m = buildInboxTabs([alert, decision, approval, post, mention], NOW);
    const ids = (tab: Parameters<typeof tabLists>[1]) =>
      tabLists(m, tab).map((l) => [l.id, l.rows.map((e) => e.item.id)]);
    expect(ids("today")).toEqual([
      ["alerts", [alert.id]],
      ["today", m.today.rows.map((r) => r.entry.item.id)],
    ]);
    expect(ids("decisions")).toEqual([["decisions", [decision.id]]]);
    expect(ids("merges")).toEqual([
      ["approval", [approval.id]],
      ["post_merge", [post.id]],
    ]);
    expect(ids("else").map(([id]) => id)).toEqual(["else"]);
    expect(ids("squad")).toEqual([]);
    expect(tabBadge(m, "merges")).toBe(1);
    expect(tabBadge(m, "squad")).toBe(0);
  });
});
