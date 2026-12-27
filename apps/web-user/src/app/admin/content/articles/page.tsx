import { EmployeePermissionGate } from "@/components/auth/employee-permission-gate";
import { ContentArticlesWorkspace } from "@/features/content/admin-content-workspace";

export default function AdminContentArticlesPage() {
  return (
    <EmployeePermissionGate permission="CONTENT_ARTICLE_VIEW">
      <ContentArticlesWorkspace />
    </EmployeePermissionGate>
  );
}
