import type { DocFolder } from "../types";

/** Folders from the root down to `folderId` (inclusive). */
export function folderAncestry(
  folders: readonly DocFolder[],
  folderId: string | null,
): DocFolder[] {
  const byId = new Map(folders.map((f) => [f.id, f]));
  const chain: DocFolder[] = [];
  let cur = folderId ? byId.get(folderId) : undefined;
  while (cur && chain.length <= folders.length) {
    chain.unshift(cur);
    cur = cur.parentId ? byId.get(cur.parentId) : undefined;
  }
  return chain;
}

/** Whether `folderId` may move under `parentId` without becoming its own ancestor. */
export function canMoveFolder(
  folders: readonly DocFolder[],
  folderId: string,
  parentId: string | null,
): boolean {
  if (parentId === null) return true;
  return !folderAncestry(folders, parentId).some((f) => f.id === folderId);
}

/**
 * Whether the viewer cannot change `folderId` or what is in it: the folder or
 * one of its ancestors is read-only (contango patch 52). The top level never is.
 */
export function isDocFolderReadOnly(
  folders: readonly DocFolder[],
  folderId: string | null,
): boolean {
  return folderAncestry(folders, folderId).some((f) => f.readOnly === true);
}

/**
 * Whether the viewer cannot change a doc. A `doc:updated` event patches the
 * cached doc without the viewer's flag, so the folders decide too.
 */
export function isDocReadOnly(
  folders: readonly DocFolder[],
  doc: { folderId: string | null; readOnly?: boolean },
): boolean {
  return doc.readOnly === true || isDocFolderReadOnly(folders, doc.folderId);
}
