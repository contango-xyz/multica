// @vitest-environment node
import { describe, expect, it } from "vitest";
import { EMPTY_INBOX_SQUAD, InboxSquadSchema } from "./squad";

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
