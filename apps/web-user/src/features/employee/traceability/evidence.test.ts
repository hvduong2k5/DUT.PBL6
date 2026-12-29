import { describe, expect, it } from "vitest";
import { evidenceFileId } from "./types";

describe("saved certificate evidence", () => {
  it("requires a Media document reference with a canonical ID", () => {
    const id = "5ec62d4a-0108-4da8-a562-a38debe807c5";
    expect(evidenceFileId("document:" + id)).toBe(id);
    for (const ref of [undefined, "legacy", "document:old", id, "document:" + id + "/other"]) {
      expect(evidenceFileId(ref)).toBeUndefined();
    }
  });
});
