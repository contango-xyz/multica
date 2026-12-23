// @vitest-environment node
import { describe, expect, it } from "vitest";
import type { InboxItem } from "../types";
import { viaGroupHandle } from "./via-group";

const item = (type: InboxItem["type"], details: unknown) =>
  ({ type, details }) as Pick<InboxItem, "type" | "details">;

describe("viaGroupHandle", () => {
  it("reads the group handle off a group mention", () => {
    expect(
      viaGroupHandle(item("mentioned", { mention_via: "group", mention_group_id: "g1", mention_group_handle: "devops" })),
    ).toBe("devops");
  });

  it("reads items written before the v0.14.1 rebase (details.via_group)", () => {
    expect(viaGroupHandle(item("mentioned", { via_group: { id: "g1", handle: "devops" } }))).toBe("devops");
  });

  it("is null for a direct or @all mention, another type or a malformed value", () => {
    expect(viaGroupHandle(item("mentioned", { comment_id: "c1", mention_via: "member" }))).toBeNull();
    expect(viaGroupHandle(item("mentioned", { mention_via: "all" }))).toBeNull();
    expect(viaGroupHandle(item("mentioned", { mention_via: "group" }))).toBeNull();
    expect(viaGroupHandle(item("mentioned", null))).toBeNull();
    expect(viaGroupHandle(item("mentioned", { via_group: "devops" }))).toBeNull();
    expect(viaGroupHandle(item("mentioned", { via_group: { id: "g1" } }))).toBeNull();
    expect(viaGroupHandle(item("new_comment", { mention_via: "group", mention_group_handle: "devops" }))).toBeNull();
  });
});
