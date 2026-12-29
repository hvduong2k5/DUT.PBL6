import type { AdminArticle, AdminArticleList, ArticleContentInput, PublicArticle, PublicArticleList } from "./types";

async function parse<T>(res: Response): Promise<T> {
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = data as { code?: string; message?: string };
    throw Object.assign(new Error(err.message || "Không thể tải nội dung."), { status: res.status, code: err.code });
  }
  return data as T;
}

function qs(params: Record<string, string | number | undefined>) {
  const sp = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== "") sp.set(k, String(v));
  }
  const s = sp.toString();
  return s ? `?${s}` : "";
}

export const contentService = {
  listPublic(params: { page?: number; limit?: number; q?: string; category?: string }) {
    return fetch(`/api/content/articles${qs(params)}`, { cache: "no-store" }).then((r) => parse<PublicArticleList>(r));
  },
  getPublic(slug: string) {
    return fetch(`/api/content/articles/${encodeURIComponent(slug)}`, { cache: "no-store" }).then((r) => parse<PublicArticle>(r));
  },
  adminList(params: { page?: number; limit?: number; q?: string; category?: string; status?: string }) {
    return fetch(`/api/admin/content/articles${qs(params)}`, { cache: "no-store", credentials: "include" }).then((r) => parse<AdminArticleList>(r));
  },
  adminGet(id: string) {
    return fetch(`/api/admin/content/articles/${encodeURIComponent(id)}`, { cache: "no-store", credentials: "include" }).then((r) => parse<AdminArticle>(r));
  },
  adminCreate(input: ArticleContentInput) {
    return fetch(`/api/admin/content/articles`, {
      method: "POST",
      credentials: "include",
      headers: { "Content-Type": "application/json", "Idempotency-Key": crypto.randomUUID() },
      body: JSON.stringify(input),
    }).then((r) => parse<AdminArticle>(r));
  },
  adminUpdate(id: string, version: number, input: Partial<ArticleContentInput>) {
    return fetch(`/api/admin/content/articles/${encodeURIComponent(id)}`, {
      method: "PATCH",
      credentials: "include",
      headers: { "Content-Type": "application/json", "Idempotency-Key": crypto.randomUUID() },
      body: JSON.stringify({ version, ...input }),
    }).then((r) => parse<AdminArticle>(r));
  },
  adminAction(id: string, action: "submit" | "approve" | "reject" | "publish" | "hide" | "restore", version: number, reason?: string) {
    return fetch(`/api/admin/content/articles/${encodeURIComponent(id)}/${action}`, {
      method: "POST",
      credentials: "include",
      headers: { "Content-Type": "application/json", "Idempotency-Key": crypto.randomUUID() },
      body: JSON.stringify({ version, ...(reason ? { reason } : {}) }),
    }).then((r) => parse<AdminArticle>(r));
  },
};
