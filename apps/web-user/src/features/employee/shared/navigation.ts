import type { EmployeePermission } from "@/features/employee/auth/types";

export interface EmployeeNavigationItem {
  href: string;
  label: string;
  icon: string;
  permission?: EmployeePermission;
}

export const EMPLOYEE_NAVIGATION: Array<{ group: string; items: EmployeeNavigationItem[] }> = [
  { group: "Chăm sóc khách hàng", items: [
    { href: "/admin/support/tickets", label: "Yêu cầu hỗ trợ", icon: "✉", permission: "TICKET_QUEUE_VIEW" },
    { href: "/admin/reviews", label: "Đánh giá sản phẩm", icon: "☆", permission: "REVIEW_VIEW" },
    { href: "/admin/care/returns", label: "Hồ sơ đổi trả", icon: "↩", permission: "RETURN_CASE_VIEW" }
  ] },
  { group: "Tổng quan", items: [{ href: "/admin", label: "Bảng điều khiển", icon: "⌂" }] },
  { group: "Công việc của tôi", items: [
    { href: "/admin/work/delivery", label: "Giao hàng của tôi", icon: "▤", permission: "SHIPMENT_EXECUTE" },
    { href: "/admin/work/warehouse/returns", label: "Kiểm nhận hàng trả", icon: "↩", permission: "RETURN_GOODS_VIEW" },
    { href: "/admin/work/warehouse", label: "Nhập kho", icon: "▣", permission: "WAREHOUSE_WORKBENCH_VIEW" },
    { href: "/admin/work/packing", label: "Workbench đóng gói", icon: "▣", permission: "FULFILLMENT_TASK_READ" }
  ] },
  { group: "Danh mục", items: [{ href: "/admin/catalog/products", label: "Sản phẩm & SKU", icon: "◇", permission: "PRODUCT_VIEW" }] },
  { group: "Vận hành", items: [
    { href: "/admin/inventory", label: "Tồn kho", icon: "▣", permission: "INVENTORY_MANAGEMENT_VIEW" },
    { href: "/admin/analytics", label: "Báo cáo cung ứng", icon: "▤", permission: "ANALYTICS_SUPPLY_VIEW" },
    { href: "/admin/shipping", label: "Vận chuyển", icon: "▣", permission: "SHIPMENT_MANAGEMENT_VIEW" },
    { href: "/admin/shipping/dispatch", label: "Điều phối nội bộ", icon: "↗", permission: "SHIPMENT_ASSIGN" },
    { href: "/admin/traceability", label: "Hồ sơ nguồn gốc", icon: "◇", permission: "traceability.read_internal" },
    { href: "/admin/procurement", label: "Thu mua & nhận nguyên liệu", icon: "▣" },
    { href: "/admin/packing", label: "Quản lý đóng gói", icon: "▧", permission: "PACKING_MANAGEMENT_VIEW" }
  ] },
  { group: "Kinh doanh", items: [
    { href: "/admin/b2b/quotes", label: "Báo giá doanh nghiệp", icon: "▤", permission: "B2B_REQUEST_VIEW" },
    { href: "/admin/orders", label: "Đơn hàng", icon: "▣", permission: "ORDER_VIEW" },
    { href: "/admin/payments", label: "Thanh toán & đối soát", icon: "▤", permission: "PAYMENT_VIEW" }
  ] },
  { group: "Quản trị", items: [
    { href: "/admin/audit", label: "Nhật ký kiểm toán", icon: "▤", permission: "AUDIT_VIEW" },
    { href: "/admin/administration/employees", label: "Tài khoản nhân viên", icon: "♙", permission: "EMPLOYEE_ACCOUNT_VIEW" },
    { href: "/admin/administration/roles", label: "Role", icon: "◈", permission: "ROLE_VIEW" },
    { href: "/admin/administration/permissions", label: "Permission", icon: "⌘", permission: "PERMISSION_VIEW" }
  ] }
];
