import type { EmployeePermission } from "@/features/employee/auth/types";

export interface EmployeeNavigationItem {
  href: string;
  label: string;
  icon: string;
  permission?: EmployeePermission;
}

export const EMPLOYEE_NAVIGATION: Array<{ group: string; items: EmployeeNavigationItem[] }> = [
  { group: "Tổng quan", items: [
    { href: "/admin", label: "Bảng điều khiển", icon: "⌂" },
    { href: "/admin/analytics", label: "Báo cáo & điều hành", icon: "▤", permission: "BATCH_VIEW" }
  ] },
  { group: "Chăm sóc khách hàng", items: [
    { href: "/admin/support/tickets", label: "Yêu cầu hỗ trợ", icon: "✉", permission: "TICKET_QUEUE_VIEW" },
    // Single returns entry: the care workspace, the legacy return overview
    // (formerly /admin/returns) and the QA after-sales flow all live here.
    { href: "/admin/care/returns", label: "Đổi trả và hoàn tiền", icon: "↩", permission: "RETURN_CASE_VIEW" }
  ] },
  { group: "Công việc của tôi", items: [
    { href: "/admin/work/warehouse", label: "Nhập kho", icon: "▣", permission: "WAREHOUSE_WORKBENCH_VIEW" },
    { href: "/admin/work/packing", label: "Trạm đóng gói", icon: "▣", permission: "FULFILLMENT_TASK_READ" }
  ] },
  { group: "Danh mục", items: [
    { href: "/admin/catalog/products", label: "Sản phẩm & mã biến thể (SKU)", icon: "◇", permission: "PRODUCT_VIEW" },
    { href: "/admin/media", label: "Thư viện ảnh & tệp", icon: "▧", permission: "CATALOG_MANAGE" }
  ] },
  { group: "Vận hành", items: [
    { href: "/admin/traceability", label: "Hồ sơ nguồn gốc", icon: "◇", permission: "traceability.read_internal" },
    { href: "/admin/procurement", label: "Thu mua & nhận nguyên liệu", icon: "▣" },
    { href: "/admin/packing", label: "Quản lý đóng gói", icon: "▧", permission: "PACKING_MANAGEMENT_VIEW" },
    { href: "/admin/shipping", label: "Quản lý giao vận", icon: "▤", permission: "SHIPMENT_MANAGEMENT_VIEW" }
  ] },
  { group: "Kinh doanh", items: [
    { href: "/admin/orders", label: "Đơn hàng", icon: "▣", permission: "ORDER_VIEW" },
    { href: "/admin/payments", label: "Thanh toán & đối soát", icon: "▤", permission: "PAYMENT_VIEW" },
    { href: "/admin/coupons", label: "Mã giảm giá", icon: "◇", permission: "PROMOTION_VIEW" },
    { href: "/admin/customers", label: "Khách hàng", icon: "♙", permission: "CUSTOMER_PROFILE_VIEW" }
  ] },
  { group: "Nội dung", items: [
    { href: "/admin/content/articles", label: "Bài viết", icon: "✎", permission: "CONTENT_ARTICLE_VIEW" }
  ] },
  { group: "Quản trị", items: [
    { href: "/admin/audit", label: "Nhật ký kiểm toán", icon: "▤", permission: "AUDIT_VIEW" },
    { href: "/admin/administration/employees", label: "Tài khoản nhân viên", icon: "♙", permission: "EMPLOYEE_ACCOUNT_VIEW" },
    { href: "/admin/administration/roles", label: "Vai trò", icon: "◈", permission: "ROLE_VIEW" },
    { href: "/admin/administration/permissions", label: "Quyền hạn", icon: "⌘", permission: "PERMISSION_VIEW" }
  ] }
];
