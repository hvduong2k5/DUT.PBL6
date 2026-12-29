"use client";
import { useEffect, useState } from "react";
import { caseIdPattern } from "./model";

export function parseEvidenceAccess(value: unknown, fileId: string, now: number) {
  const data = (value as {data?: {file_id?: string; access_url?: string; access_url_expires_at?: string}} | null)?.data;
  if (data?.file_id !== fileId || typeof data.access_url !== "string" || typeof data.access_url_expires_at !== "string") throw new Error("Phản hồi bằng chứng không hợp lệ.");
  const url = new URL(data.access_url); const expires = Date.parse(data.access_url_expires_at);
  if (url.username || url.password || url.hash || !(url.protocol === "https:" || process.env.NODE_ENV !== "production" && url.protocol === "http:" && ["localhost", "127.0.0.1", "[::1]"].includes(url.hostname)) || !Number.isFinite(expires) || expires <= now) throw new Error("Liên kết không an toàn hoặc đã hết hạn.");
  return {url: url.toString(), expires};
}
export function ReturnEvidence({ caseId, fileIds }: {caseId: string; fileIds: string[]}) {
  return <section><h3>Bằng chứng đã gắn hồ sơ</h3>{fileIds.length ? <ul>{[...new Set(fileIds)].map((fileId, index) => <li key={fileId}><EvidenceLink key={`${caseId}:${fileId}`} caseId={caseId} fileId={fileId} index={index + 1} /></li>)}</ul> : <p>Không có tệp bằng chứng.</p>}</section>;
}
function EvidenceLink({caseId, fileId, index}: {caseId: string; fileId: string; index: number}) {
  const [access, setAccess] = useState<{url: string; expires: number}>(); const [busy, setBusy] = useState(false); const [error, setError] = useState("");
  useEffect(() => {
    if (!access) return;
    const timer = setTimeout(() => setAccess(undefined), Math.min(Math.max(0, access.expires - Date.now()), 2147483647));
    return () => clearTimeout(timer);
  }, [access]);
  async function load() {
    if (busy) return; setBusy(true); setError(""); setAccess(undefined);
    try {
      if (!caseIdPattern.test(caseId) || !caseIdPattern.test(fileId)) throw new Error("Mã bằng chứng không hợp lệ.");
      const response = await fetch(`/api/admin/care-returns/cases/${caseId}/evidence/${fileId}/access`, {cache: "no-store", signal: AbortSignal.timeout(15000)});
      if (!response.ok) throw new Error(response.status === 403 ? "Không đủ quyền xem bằng chứng." : response.status === 401 ? "Phiên đã hết hạn." : response.status === 404 ? "Tệp không thuộc hồ sơ hoặc không còn khả dụng." : "Chưa thể cấp liên kết. Thử lại sau.");
      setAccess(parseEvidenceAccess(await response.json(), fileId, Date.now()));
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Không thể mở bằng chứng."); }
    finally { setBusy(false); }
  }
  return <div><span>Bằng chứng {index} </span><button type="button" className="admin-secondary-button" disabled={busy} onClick={() => void load()}>{busy ? "Đang xác minh…" : "Cấp liên kết xem"}</button>{access && <a href={access.url} target="_blank" rel="noopener noreferrer" referrerPolicy="no-referrer"> Mở tệp (liên kết ngắn hạn)</a>}{error && <p role="alert">{error}</p>}</div>;
}
