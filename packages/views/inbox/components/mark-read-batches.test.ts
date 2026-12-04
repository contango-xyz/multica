// @vitest-environment node
import { describe, expect, it } from "vitest";
import { MARK_READ_BATCH, markReadInBatches } from "./mark-read-batches";

describe("markReadInBatches", () => {
  it("never has more than a batch in flight and reports a failure", async () => {
    let inFlight = 0;
    let peak = 0;
    const seen: string[] = [];
    const ids = Array.from({ length: 10 }, (_, i) => `n${i}`);
    const failed = await markReadInBatches(ids, async (id) => {
      inFlight++;
      peak = Math.max(peak, inFlight);
      await new Promise((resolve) => setTimeout(resolve, 1));
      inFlight--;
      seen.push(id);
      if (id === "n7") throw new Error("busy");
    });
    expect(peak).toBe(MARK_READ_BATCH);
    expect(seen.sort()).toEqual([...ids].sort());
    expect(failed).toBe(true);
  });

  it("reports success when every read passes", async () => {
    expect(await markReadInBatches(["a", "b"], async () => undefined)).toBe(false);
  });
});
