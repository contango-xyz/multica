/**
 * Marks ids read a few at a time (contango patch 33). A smart section can hold
 * hundreds of rows, one request each, and the server takes four of one
 * person's reads at a time. Resolves to whether any read failed.
 */
export const MARK_READ_BATCH = 4;

export async function markReadInBatches(
  ids: string[],
  markRead: (id: string) => Promise<unknown>,
): Promise<boolean> {
  let failed = false;
  for (let i = 0; i < ids.length; i += MARK_READ_BATCH) {
    const results = await Promise.allSettled(ids.slice(i, i + MARK_READ_BATCH).map((id) => markRead(id)));
    failed ||= results.some((result) => result.status === "rejected");
  }
  return failed;
}
