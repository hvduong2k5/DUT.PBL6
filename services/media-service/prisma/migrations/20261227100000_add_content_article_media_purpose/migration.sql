-- Add CONTENT_ARTICLE purpose for editorial/article images.
ALTER TYPE "media_purpose" ADD VALUE IF NOT EXISTS 'CONTENT_ARTICLE';
