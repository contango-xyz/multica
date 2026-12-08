// @vitest-environment node
import { describe, expect, it } from "vitest";
import { canMoveFolder, folderAncestry, isDocFolderReadOnly, isDocReadOnly } from "./tree";
import type { DocFolder } from "../types";
const folder = (id: string, parentId: string | null): DocFolder => ({
  id,
  parentId,
  title: id,
  workspaceId: "ws",
  createdByType: "member",
  createdById: "m",
  createdAt: "",
  updatedAt: "",
});
describe("doc folder moves", () => {
  const folders = [folder("a", null), folder("b", "a"), folder("c", "b")];
  it("rejects self and descendants, permits root and ancestors", () => {
    expect(canMoveFolder(folders, "a", "a")).toBe(false);
    expect(canMoveFolder(folders, "a", "c")).toBe(false);
    expect(canMoveFolder(folders, "c", "a")).toBe(true);
    expect(canMoveFolder(folders, "b", null)).toBe(true);
    expect(folderAncestry(folders, "c").map((f) => f.id)).toEqual([
      "a",
      "b",
      "c",
    ]);
  });
});

describe("read-only doc folders", () => {
  const folders = [
    { ...folder("mirror", null), readOnly: true },
    folder("nested", "mirror"),
    folder("other", null),
  ];
  it("inherits from any ancestor; the top level never is", () => {
    expect(isDocFolderReadOnly(folders, "nested")).toBe(true);
    expect(isDocFolderReadOnly(folders, "other")).toBe(false);
    expect(isDocFolderReadOnly(folders, null)).toBe(false);
  });
  it("a doc is read-only by its own flag or its folder", () => {
    expect(isDocReadOnly(folders, { folderId: "nested", readOnly: false })).toBe(true);
    expect(isDocReadOnly(folders, { folderId: null, readOnly: true })).toBe(true);
    expect(isDocReadOnly(folders, { folderId: "other" })).toBe(false);
  });
});
