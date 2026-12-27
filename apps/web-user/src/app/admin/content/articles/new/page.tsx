import { EmployeePermissionGate } from "@/components/auth/employee-permission-gate";
import { ContentArticleEditor } from "@/features/content/admin-content-workspace";

export default function AdminContentArticleNewPage() {
  return (
    <EmployeePermissionGate permission="CONTENT_ARTICLE_CREATE">
      <ContentArticleEditor mode="create" />
    </EmployeePermissionGate>
  );
}
