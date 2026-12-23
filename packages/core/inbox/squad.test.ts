// @vitest-environment node
import { describe, expect, it } from "vitest";
import { EMPTY_INBOX_SQUAD, InboxSquadSchema, squadLoadRows } from "./squad";

describe("InboxSquadSchema", () => {
  it("degrades a malformed response field by field, never failing the screen", () => {
    const parsed = InboxSquadSchema.parse({
      snapshot: { buckets: { people: { hours: "x", share: 0.4 } }, people: "nope", window_hours: "24" },
      received_at: 12,
      inbox_load: [{ user_id: "u1", name: "Ann", decisions: "2", merges: 1 }],
    });
    expect(parsed.snapshot?.buckets.people).toMatchObject({ hours: 0, share: 0.4 });
    expect(parsed.snapshot?.people).toEqual([]);
    expect(parsed.received_at).toBeNull();
    expect(parsed.inbox_load[0]).toMatchObject({ user_id: "u1", decisions: 0, merges: 1, everything_else: 0 });
  });

  it("reads a missing snapshot as no data yet", () => {
    const none = InboxSquadSchema.parse({ snapshot: null, inbox_load: [] });
    expect(none.snapshot).toBe(EMPTY_INBOX_SQUAD.snapshot);
    expect(none.inbox_load).toEqual([]);
    expect(InboxSquadSchema.parse({ snapshot: "junk" }).snapshot).toBeNull();
  });
});

// Contango patch 51: the Squad tab's inbox load joined with the feeder's MVP holds.
const load = (user_id: string, decisions: number) =>
  ({ user_id, name: user_id, decisions, merges: 0, everything_else: 0, new_asks_7d: 0 });

describe("squadLoadRows", () => {
  it("joins holds by user id and sorts most MVP held first, then open asks", () => {
    const data = InboxSquadSchema.parse({
      snapshot: { mvp_holds: [{ user_id: "b", name: "B", asks: 1, mvp: 3, oldest_h: 5 }, { user_id: "c", name: "C", asks: 4, mvp: 0, oldest_h: 50 }] },
      received_at: null,
      inbox_load: [load("a", 9), load("b", 1), load("c", 4)],
    });
    const rows = squadLoadRows(data);
    expect(rows.map((r) => [r.user_id, r.mvp?.mvp ?? null])).toEqual([["b", 3], ["a", null], ["c", 0]]);
  });

  it("a snapshot without mvp_holds (older feeder) or a bad one degrades to no holds", () => {
    for (const snapshot of [{}, { mvp_holds: "nope" }, null]) {
      const data = InboxSquadSchema.parse({ snapshot, received_at: null, inbox_load: [load("a", 1)] });
      expect(squadLoadRows(data)[0]!.mvp).toBeNull();
    }
  });
});
