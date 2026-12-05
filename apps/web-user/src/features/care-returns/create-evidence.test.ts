import { describe, expect, it, vi } from "vitest";
import { ReturnEvidenceJob, validateEvidenceFile } from "./create-evidence";

const owner = "22222222-2222-4222-8222-222222222222";
const id = "33333333-3333-4333-8333-333333333333";
const photo = () => new File([new Uint8Array([137, 80, 78, 71])], "proof.png", { type: "image/png" });
function fixture(fault = "") {
  const file = photo(); const calls: Array<{ url: string; init?: RequestInit }> = []; let failures = 0; let who = owner;
  const fetcher = vi.fn(async (url: RequestInfo | URL, init?: RequestInit) => {
    calls.push({ url: String(url), init });
    if (url === "/api/auth/me") return Response.json({ authenticated: true, customerAccess: true, principal: { principalType: "CUSTOMER", principalId: who } });
    if (String(url).endsWith("/media/upload-sessions")) {
      if (fault === "session" && failures++ === 0) throw new Error("lost session acknowledgement");
      const checksum = JSON.parse(String(init?.body)).checksum_sha256;
      return Response.json({ data: { file_id: id, purpose: "RETURN_EVIDENCE", status: "PENDING_UPLOAD", method: "PUT", upload_url: "https://objects.test/upload?signature=private", required_headers: { "Content-Type": "image/png", "X-Amz-Meta-Sha256": checksum }, upload_url_expires_at: new Date(Date.now() + 60000).toISOString() } });
    }
    if (String(url).startsWith("https://objects.test")) { if (fault === "put" && failures++ === 0) throw new Error("lost PUT acknowledgement"); return new Response(null, { status: 200 }); }
    if (String(url).endsWith("/complete")) {
      if (fault === "complete" && failures++ === 0) throw new Error("lost complete acknowledgement");
      return Response.json({ data: { file_id: id, purpose: "RETURN_EVIDENCE", status: "READY", scan_status: fault === "scanner" ? "PENDING" : "CLEAN", mime_type: "image/png", size_bytes: file.size } });
    }
    throw new Error("Unexpected route");
  });
  return { fetcher, calls, file, job: new ReturnEvidenceJob(file, owner, fetcher as typeof fetch, () => crypto.randomUUID(), "https://web.test"), who: (value: string) => { who = value; } };
}
describe("verified create Return evidence job", () => {
  it("only releases an ID after checksum upload and owned READY/CLEAN completion", async () => {
    const f = fixture(); expect(await f.job.run(new AbortController().signal)).toBe(id);
    const put = f.calls.find(call => call.init?.method === "PUT")!; expect(put.init?.credentials).toBe("omit"); expect(put.init?.redirect).toBe("error");
    expect(Object.keys(put.init?.headers ?? {})).toEqual(["content-type", "x-amz-meta-sha256"]);
    expect((put.init?.headers as Record<string, string>)["x-amz-meta-sha256"]).toMatch(/^[a-f0-9]{64}$/u);
    expect(f.calls.some(call => call.url.endsWith("/returns/intakes"))).toBe(false);
  });
  it("reuses per-phase keys on explicit retry without repeating a confirmed PUT", async () => {
    for (const fault of ["session", "put", "complete"]) {
      const f = fixture(fault); await expect(f.job.run(new AbortController().signal)).rejects.toThrow("Ảnh chưa");
      expect(await f.job.run(new AbortController().signal)).toBe(id);
      const sessions = f.calls.filter(call => call.url.endsWith("/media/upload-sessions"));
      const completions = f.calls.filter(call => call.url.endsWith("/complete"));
      if (fault === "session") { expect(sessions).toHaveLength(2); expect(sessions[0].init?.headers).toEqual(sessions[1].init?.headers); expect(sessions[0].init?.body).toBe(sessions[1].init?.body); }
      if (fault === "complete") { expect(completions).toHaveLength(2); expect(completions[0].init?.headers).toEqual(completions[1].init?.headers); expect(f.calls.filter(call => call.init?.method === "PUT")).toHaveLength(1); }
    }
  });
  it("denies scanner-pending, wrong account, invalid file and abort without exposing provider details", async () => {
    const f = fixture("scanner"); await expect(f.job.run(new AbortController().signal)).rejects.toThrow("READY/CLEAN");
    const g = fixture(); g.who(id); await expect(g.job.run(new AbortController().signal)).rejects.toThrow(); expect(g.calls.some(call => call.init?.method === "PUT")).toBe(false);
    expect(() => validateEvidenceFile(new File(["bad"], "bad.svg", { type: "image/svg+xml" }))).toThrow();
    expect(() => validateEvidenceFile(new File([], "empty.png", { type: "image/png" }))).toThrow();
    const h = fixture(); const controller = new AbortController(); controller.abort(); await expect(h.job.run(controller.signal)).rejects.toThrow(); expect(h.calls).toHaveLength(0);
  });
  it("rejects credential-bearing upload instructions before storage writes", async () => {
    for (const url of ["http://objects.test/upload", "https://user:pass@objects.test/upload", "https://web.test/api/private", "https://objects.test/upload#fragment"]) {
      const f = fixture(); const original = f.fetcher.getMockImplementation()!;
      f.fetcher.mockImplementation(async (target, init) => { const response = await original(target, init); if (String(target).endsWith("/media/upload-sessions")) { const body = await response.json(); body.data.upload_url = url; return Response.json(body); } return response; });
      await expect(f.job.run(new AbortController().signal)).rejects.toThrow(); expect(f.calls.filter(call => call.init?.method === "PUT")).toHaveLength(0);
    }
    const f = fixture(); const original = f.fetcher.getMockImplementation()!;
    f.fetcher.mockImplementation(async (target, init) => { const response = await original(target, init); if (String(target).endsWith("/media/upload-sessions")) { const body = await response.json(); body.data.required_headers.Authorization = "secret"; return Response.json(body); } return response; });
    await expect(f.job.run(new AbortController().signal)).rejects.toThrow(); expect(f.calls.filter(call => call.init?.method === "PUT")).toHaveLength(0);
  });
});
