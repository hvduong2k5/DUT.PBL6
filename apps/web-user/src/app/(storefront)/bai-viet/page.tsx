import { SiteFooter } from "@/components/layout/site-footer";
import { SiteHeader } from "@/components/layout/site-header";
import { ArticlesList } from "@/features/content/articles-list";

export const metadata = {
  title: "Bài viết | Gói Huế",
  description: "Câu chuyện, kiến thức và tin tức từ Gói Huế.",
};

export default function ArticlesPage() {
  return (
    <>
      <SiteHeader />
      <ArticlesList />
      <SiteFooter />
    </>
  );
}
