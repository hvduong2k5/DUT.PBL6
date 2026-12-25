import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
import { EmployeeAuthorizationError, requireEmployeeSession } from "@/features/employee/auth/server";
import type { EmployeeSession } from "@/features/employee/auth/types";
import { handleAdminMedia } from "./handler";

vi.mock("@/features/employee/auth/server", async (importOriginal) => ({
  ...await importOriginal<typeof import("@/features/employee/auth/server")>(),
  requireEmployeeSession: vi.fn()
}));

const FILE_ID = "7d4c2f02-6a51-4a1f-9d54-2f2b7a0f9f10";
const SESSION = { permissions: ["CATALOG_MANAGE"] } as unknown as EmployeeSession;
const UPSTREAM_FILE = {
  fileId: FILE_ID,
  objectKey: "products/2026/12/25/secret-key.jpg",
  bucket: "om-private",
  fileName: "mat-ong.jpg",
  mediaType: "image/jpeg",
  sizeBytes: 1234,
  sha256Checksum: "a".repeat(64),
  purpose: "CATALOG_PRODUCT",
  accessLevel: "PRIVATE_RESTRICTED",
  status: "READY",
  variantsMeta: {},
  viewUrl: "https://storage.test/view?sig=secret",
  downloadUrl: "https://storage.test/download?sig=secret",
  createdAt: "2026-12-25T00:00:00.000Z",
  updatedAt: "2026-12-25T00:00:00.000Z"
};

function request(path: string, init: { method?: string; body?: BodyInit; headers?: Record<string, string> } = {}) {
  return new NextRequest(`http://127.0.0.1:3000/api/admin/media${path}`, {
    method: init.method ?? "GET",
    headers: { Cookie: "oma_access_token=test-access-token", Origin: "http://127.0.0.1:3000", ...init.headers },
    body: init.body
  });
}

function stubUpstream(payload: unknown, status = 200) {
  const fetcher = vi.fn(async () => new Response(JSON.stringify(payload), {
    status,
    headers: { "Content-Type": "application/json" }
  }));
  vi.stubGlobal("fetch", fetcher);
  return fetcher;
}

describe("admin media BFF handler", () => {
  beforeEach(() => {
    vi.stubEnv("WEB_AUTH_MODE", "identity-bff");
    vi.stubEnv("WEB_PUBLIC_URL", "http://127.0.0.1:3000");
    vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP", "true");
    vi.stubEnv("MEDIA_SERVICE_UPSTREAM_URL", "http://media.test:8022");
    vi.mocked(requireEmployeeSession).mockResolvedValue(SESSION);
  });

  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
    vi.resetAllMocks();
  });

  it("returns 404 for unknown routes without calling upstream", async () => {
    const fetcher = stubUpstream({});
    const response = await handleAdminMedia(request("/nope"), ["nope"]);
    expect(response.status).toBe(404);
    expect(fetcher).not.toHaveBeenCalled();
  });

  it("returns 401 when the employee is not logged in", async () => {
    vi.mocked(requireEmployeeSession).mockRejectedValue(
      new EmployeeAuthorizationError(401, "AUTH_REQUIRED", "Vui lòng đăng nhập.")
    );
    const response = await handleAdminMedia(request(`/files/${FILE_ID}`), ["files", FILE_ID]);
    expect(response.status).toBe(401);
    expect((await response.json()).code).toBe("AUTH_REQUIRED");
  });

  it("returns 403 without CATALOG_MANAGE and does not call upstream", async () => {
    vi.mocked(requireEmployeeSession).mockResolvedValue({ permissions: ["PRODUCT_VIEW"] } as unknown as EmployeeSession);
    const fetcher = stubUpstream(UPSTREAM_FILE);
    const response = await handleAdminMedia(request(`/files/${FILE_ID}`, { method: "DELETE" }), ["files", FILE_ID]);
    expect(response.status).toBe(403);
    expect(fetcher).not.toHaveBeenCalled();
  });

  it("direct-upload relays multipart file and purpose to media-service", async () => {
    const fetcher = stubUpstream({ ...UPSTREAM_FILE, status: "PROCESSING" }, 201);
    const form = new FormData();
    form.set("purpose", "CATALOG_PRODUCT");
    form.set("file", new File([new Uint8Array([1, 2, 3])], "mat-ong.jpg", { type: "image/jpeg" }));
    const response = await handleAdminMedia(
      request("/direct-upload", { method: "POST", body: form }),
      ["direct-upload"]
    );
    expect(response.status).toBe(201);
    const body = await response.json();
    expect(body.fileId).toBe(FILE_ID);
    expect(body).not.toHaveProperty("bucket");
    expect(body.objectKey).toBe("products/2026/12/25/secret-key.jpg");
    const [url, init] = fetcher.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("http://media.test:8022/api/v1/media/direct-upload");
    expect(init.method).toBe("POST");
    expect((init.headers as Record<string, string>).Authorization).toBe("Bearer test-access-token");
    const relayed = init.body as FormData;
    expect(relayed.get("purpose")).toBe("CATALOG_PRODUCT");
    expect((relayed.get("file") as File).name).toBe("mat-ong.jpg");
  });

  it("rejects a purpose outside the admin allowlist", async () => {
    const fetcher = stubUpstream(UPSTREAM_FILE);
    const form = new FormData();
    form.set("purpose", "REFUND_EVIDENCE");
    form.set("file", new File([new Uint8Array([1])], "evidence.jpg", { type: "image/jpeg" }));
    const response = await handleAdminMedia(
      request("/direct-upload", { method: "POST", body: form }),
      ["direct-upload"]
    );
    expect(response.status).toBe(400);
    expect(fetcher).not.toHaveBeenCalled();
  });

  it("rejects a MIME type media-service does not allow for the purpose", async () => {
    const fetcher = stubUpstream(UPSTREAM_FILE);
    const form = new FormData();
    form.set("purpose", "CATALOG_PRODUCT");
    form.set("file", new File(["%PDF"], "doc.pdf", { type: "application/pdf" }));
    const response = await handleAdminMedia(
      request("/direct-upload", { method: "POST", body: form }),
      ["direct-upload"]
    );
    expect(response.status).toBe(415);
    expect(fetcher).not.toHaveBeenCalled();
  });

  it("file read strips presigned URLs and storage internals", async () => {
    stubUpstream(UPSTREAM_FILE);
    const response = await handleAdminMedia(request(`/files/${FILE_ID}`), ["files", FILE_ID]);
    expect(response.status).toBe(200);
    const body = await response.json();
    expect(body.fileName).toBe("mat-ong.jpg");
    expect(body).not.toHaveProperty("viewUrl");
    expect(body).not.toHaveProperty("downloadUrl");
    expect(body).not.toHaveProperty("bucket");
  });

  it("download-url relays the dedicated endpoint and validates the URL", async () => {
    const fetcher = stubUpstream({
      fileId: FILE_ID,
      url: "https://storage.test/om-private/mat-ong.jpg?sig=abc",
      disposition: "attachment",
      expiresAt: "2026-12-25T00:15:00.000Z"
    });
    const response = await handleAdminMedia(
      request(`/files/${FILE_ID}/download-url`),
      ["files", FILE_ID, "download-url"]
    );
    expect(response.status).toBe(200);
    expect((await response.json()).url).toContain("sig=abc");
    expect((fetcher.mock.calls[0] as unknown as [string])[0])
      .toBe(`http://media.test:8022/api/v1/media/${FILE_ID}/download-url`);
  });

  it("delete relays DELETE and returns the archived file", async () => {
    const fetcher = stubUpstream({ ...UPSTREAM_FILE, status: "ARCHIVED" });
    const response = await handleAdminMedia(request(`/files/${FILE_ID}`, { method: "DELETE" }), ["files", FILE_ID]);
    expect(response.status).toBe(200);
    expect((await response.json()).status).toBe("ARCHIVED");
    const [url, init] = fetcher.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe(`http://media.test:8022/api/v1/media/${FILE_ID}`);
    expect(init.method).toBe("DELETE");
  });

  it("rejects mutations from an untrusted origin", async () => {
    const fetcher = stubUpstream(UPSTREAM_FILE);
    const response = await handleAdminMedia(
      request(`/files/${FILE_ID}`, { method: "DELETE", headers: { Origin: "https://evil.test" } }),
      ["files", FILE_ID]
    );
    expect(response.status).toBe(403);
    expect(fetcher).not.toHaveBeenCalled();
  });

  it("passes through a media-service 403 for a file the actor cannot manage", async () => {
    stubUpstream({ statusCode: 403, message: "You are not allowed to modify this media file" }, 403);
    const response = await handleAdminMedia(request(`/files/${FILE_ID}`, { method: "DELETE" }), ["files", FILE_ID]);
    expect(response.status).toBe(403);
    expect((await response.json()).message).toContain("not allowed");
  });
});
