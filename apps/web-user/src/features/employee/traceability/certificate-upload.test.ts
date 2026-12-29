import { afterEach, describe, expect, it, vi } from "vitest";
import { completeScan } from "./certificate-upload";

const session = { uploadSessionId: "example", uploadPermit: "test", fileId: "id", uploadUrl: "", requiredHeaders: {} };
afterEach(() => { vi.unstubAllGlobals(); vi.useRealTimers(); });

describe("certificate upload completion", () => {
  it("retries a transient 503 once without reuploading the scan", async () => {
    vi.useFakeTimers();
    const send = vi.fn().mockResolvedValueOnce(Response.json({}, { status: 503 }))
      .mockResolvedValueOnce(Response.json({ status: "PROCESSING" }));
    vi.stubGlobal("fetch", send);
    const result = completeScan(session, "same-key");
    await vi.advanceTimersByTimeAsync(1600);
    expect(await result).toEqual({ status: "PROCESSING" });
    expect(send).toHaveBeenCalledTimes(2);
    expect(send.mock.calls[1]).toEqual(send.mock.calls[0]);
    expect(send.mock.calls[0][0]).toBe("/api/admin/trace-media/upload-sessions/example/complete");
  });

  it("never retries a denied upload", async () => {
    const send = vi.fn().mockResolvedValue(Response.json({}, { status: 403 }));
    vi.stubGlobal("fetch", send);
    await expect(completeScan(session, "denied")).rejects.toThrow();
    expect(send).toHaveBeenCalledTimes(1);
  });
});
