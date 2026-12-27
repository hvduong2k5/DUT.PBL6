import { EmployeePermissionGate } from "@/components/auth/employee-permission-gate";
import { ContentArticleEditor } from "@/features/content/admin-content-workspace";

export default async function AdminContentArticleDetailPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return (
    <EmployeePermissionGate permission="CONTENT_ARTICLE_VIEW">
      <ContentArticleEditor mode="edit" id={id} />
    </EmployeePermissionGate>
  );
}
