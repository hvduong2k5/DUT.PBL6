export type ContentArticleStatus = "DRAFT" | "PENDING" | "APPROVED" | "REJECTED" | "PUBLISHED";

export interface ContentSEO {
  title: string;
  description: string;
  keywords: string[];
  canonical_url: string;
  schema?: Record<string, unknown>;
}

export interface ContentMedia {
  file_id: string;
  alt: string;
  kind: "image" | "video";
}

export interface PublicArticle {
  id: string;
  title: string;
  slug: string;
  body?: string;
  category: string;
  seo: ContentSEO;
  media: ContentMedia[];
  published_at: string | null;
  created_at: string;
}

export interface PublicArticleList {
  items: PublicArticle[];
  total: number;
  page: number;
  limit: number;
}

export interface AdminArticleRevision {
  id: string;
  number: number;
  status: ContentArticleStatus;
  content: {
    title: string;
    slug: string;
    body?: string;
    category: string;
    seo: ContentSEO;
    media: ContentMedia[];
  };
  created_by: string;
  created_at: string;
}

export interface AdminArticle {
  id: string;
  version: number;
  visible: boolean;
  current_revision: AdminArticleRevision | null;
  published_revision_id: string | null;
  published_at: string | null;
  revisions?: AdminArticleRevision[];
  decisions?: Array<{ id: string; revision_id: string; status: ContentArticleStatus; reason: string; actor_id: string; created_at: string }>;
  slug_history?: Array<{ slug: string; created_at: string }>;
  audit?: Array<{ id: string; revision_id: string; action: string; actor_id: string; reason: string; created_at: string }>;
  created_at: string;
  updated_at: string;
}

export interface AdminArticleList {
  items: AdminArticle[];
  total: number;
  page: number;
  limit: number;
}

export interface ArticleContentInput {
  title: string;
  slug: string;
  body: string;
  category: string;
  seo: ContentSEO;
  media: ContentMedia[];
}
