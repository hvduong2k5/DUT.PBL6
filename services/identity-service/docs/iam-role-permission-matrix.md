# Ma trận phân quyền IAM — Identity Service

## Return disposal planning catalogue extension (V38)

| Permission | Native Inventory enforcement | Default grants |
|---|---|---|
| RETURN_GOODS_DISPOSITION_VIEW | GLOBAL or exact configured WAREHOUSE | None |
| RETURN_GOODS_DISPOSITION_PROPOSE | VIEW plus exact WAREHOUSE; GLOBAL write denied | None |
| RETURN_GOODS_DISPOSITION_APPROVE | VIEW plus exact WAREHOUSE; different actor from proposer, approval/rejection only | None |

Manager and warehouse worker are assignment bundles, never hardcoded role checks.
V38 is additive catalogue only: no automatic ADMIN, Care approver, inspector or
receiver authority. Deployment requires reviewed assignments, PermissionSync and
refreshed employee sessions; no assignment is changed by this work. No completion
permission, Identity relay, physical-execution attestation or stock/refund policy
is implemented here. Native planning remains default-off until acceptance.

## Return goods custody catalogue extension (V36)

| Permission | Native enforcement | Default grants |
|---|---|---|
| RETURN_GOODS_VIEW | GLOBAL or WAREHOUSE with the configured receiving warehouse UUID | None |
| RETURN_GOODS_RECEIVE | Same scope and VIEW required; immutable physical custody only | None |

V36 adds catalogue entries only, preserving all existing role permissions and
assignments. No ADMIN, Care reviewer or legacy INVENTORY_RECEIPT_CREATE bypass.
Approve the warehouse role policy explicitly, then use PermissionSyncService
and refresh employee JWTs. Do not reinterpret retail quantities as stock units.
No new Identity relay exists for custody; native Inventory feature stays off.

## Shipping company delivery extension (V24)

| Permission | Required scope | Enforcement |
|---|---|---|
| SHIPMENT_VIEW | GLOBAL | Management shipment reads (V23) |
| SHIPMENT_ASSIGN | GLOBAL | Assign/reassign and assignment/history reads; POST also requires existing USER_VIEW#GLOBAL |
| SHIPMENT_EXECUTE | GLOBAL | Driver list/detail/accept/progress; Shipping additionally requires current assignment ownership and acceptance/version checks |

V24 maps only enabled/non-archived ADMIN bundles; no new role, principal or role assignment.
ADMIN is an assignment bundle, never a runtime permission bypass. Existing assignment scope
is preserved; warehouse grants do not become GLOBAL. Sync affected principals through
PermissionSyncService and refresh JWTs after migration. Seed SQL alone does not update tokens.

**Mục đích:** Định nghĩa rõ ràng danh sách role, permission, scope và quy tắc gán thu hồi trong hệ thống.

**File liên quan:** `services/identity-service/src/main/resources/db/migration/V2__create_iam_role_permission_model.sql`

---

## 1. Danh sách Role hệ thống

| Role Code | Tên hiển thị | Loại | Mô tả | Có được gán cho EMPLOYEE | Có được gán cho CUSTOMER |
|-----------|-------------|------|-------|--------------------------|--------------------------|
| `ADMIN` | Quản trị viên hệ thống | Hệ thống | Super-admin, toàn quyền mọi endpoint admin | Có (chỉ Admin khác) | Không |

> **Quy tắc:** Hiện tại hệ thống chỉ có 1 role phân quyền là `ADMIN` (từ Keycloak realm role → `ROLE_ADMIN` trong Spring Security).
> `CUSTOMER` và `EMPLOYEE` là `principal_type` (loại tài khoản), không phải role phân quyền. Chúng không được liệt kê trong bảng role này.
>
> Các role mở rộng (`USER_MANAGER`, `ROLE_MANAGER`, `AUDITOR`, …) cần được chốt thêm trong thiết kế kỹ thuật nếu hệ thống yêu cầu.

---

## 2. Danh sách Permission

### Procurement (V31)

| Permission Code | Resource | Action | Risk | Enforced scope in Procurement |
|---|---|---|---|---|
| `PROCUREMENT_VIEW` | PROCUREMENT | VIEW | LOW | GLOBAL |
| `PROCUREMENT_MANAGE` | PROCUREMENT | MANAGE | HIGH | GLOBAL; includes contract reads |
| `PROCUREMENT_APPROVE` | PROCUREMENT | APPROVE | HIGH | GLOBAL; maker-checker still applies |
| `PROCUREMENT_RECEIVE` | PROCUREMENT | RECEIVE | HIGH | Matching WAREHOUSE or GLOBAL |
| `PROCUREMENT_VARIANCE_RESOLVE` | PROCUREMENT | VARIANCE_RESOLVE | HIGH | Matching WAREHOUSE or GLOBAL |

All five have `scope_required=true`. V31 only adds grants to enabled,
non-archived ADMIN roles; it creates no roles, principals or assignments.
The role is an assignment bundle, not an authorization bypass. Other employee
roles require explicit IAM assignment; warehouse grants do not imply GLOBAL.
V31 follows the deployed Shipping seeds V29 and V30.
Run PermissionSync for affected employees (`forceRelogin=false` for additions),
then refresh/login; existing signed tokens are not rewritten. This seed does
not enable Procurement gateway/BFF routes or Web UI.

### Catalog

| Permission Code | Resource | Action | Risk Level | Scope Required | Mô tả |
|-----------------|----------|--------|------------|----------------|-------|
| `CATALOG_VIEW` | CATALOG | VIEW | LOW | FALSE | Xem danh mục và chi tiết sản phẩm trong hệ thống quản trị |
| `CATALOG_MANAGE` | CATALOG | MANAGE | HIGH | TRUE | Tạo/cập nhật/xóa sản phẩm, biến thể, bảng giá, ảnh |
| `CATALOG_APPROVE` | CATALOG | APPROVE | HIGH | TRUE | Phê duyệt/từ chối sản phẩm (chuyển trạng thái vòng đời) |
| `PROMOTION_VIEW` | PROMOTION | VIEW | LOW | TRUE | Đọc quản trị coupon; Promotion yêu cầu grant GLOBAL |
| `PROMOTION_MANAGE` | PROMOTION | MANAGE | HIGH | TRUE | Tạo/sửa/phát hành/tạm dừng coupon; Promotion yêu cầu grant GLOBAL |

Promotion được seed bởi `V32__seed_promotion_permissions.sql`, sau V31 của Procurement.
Migration gán hai quyền cho role ADMIN đang bật và chưa archive. Đồng bộ gán quyền và refresh
token cho nhân viên bị ảnh hưởng sau khi deploy.

> **Quy tắc:** Danh sách permission trên được seed trong migration `V7__seed_identity_roles_and_permissions.sql` và `V8__seed_catalog_permissions.sql` của `identity-service`.
>
> Các permission mở rộng (`USER_VIEW`, `USER_MANAGE`, `ROLE_VIEW`, `ROLE_MANAGE`, …) cần được chốt thêm trong thiết kế kỹ thuật nếu hệ thống yêu cầu quản lý tài khoản/vai trò qua API admin của identity-service.

---

## 3. Phạm vi gán quyền (Scope)

| Scope Type | Ý nghĩa | Ví dụ scope_id |
|------------|---------|----------------|
| `GLOBAL` | Toàn hệ thống | `NULL` |
| `WAREHOUSE` | Kho hàng | Mã kho (ví dụ `WH-001`) |
| `STORE` | Cửa hàng | Mã cửa hàng |
| `REGION` | Vùng miền | Mã vùng |
| `DEPARTMENT` | Phòng ban | Mã phòng ban |
| `BRANCH` | Chi nhánh | Mã chi nhánh |
| `BUSINESS_UNIT` | Đơn vị kinh tế | Mã đơn vị |

> **Quy tắc:** Nếu `scope_type <> 'GLOBAL'`, `scope_id` bắt buộc không rỗng. Nếu `scope_type = 'GLOBAL'`, `scope_id` phải `NULL`.

---

## 4. Quy tắc gán / thu hồi Role

1. **Chỉ EMPLOYEE (`principal_type = EMPLOYEE`) được gán role hành chính.** CUSTOMER không được gán role `ADMIN` hoặc bất kỳ role quản trị nào.
2. **Không self-assignment:** Người dùng không được tự gán role cho chính mình.
3. **Phân tách nhiệm vụ (SoD):** Người tạo yêu cầu gán role không được đồng thời là người phê duyệt cùng yêu cầu đó.
4. **Role được gán kèm thời hạn:** `valid_from`, `valid_until`. Khi hết hạn, tự động chuyển thành `EXPIRED` khi truy vấn.
5. **Thu hồi trước hạn:** Chuyển `assignment_status = 'REVOKED'`, ghi `revoked_by_principal_id`, `reason`.
6. **Bảo vệ Admin cuối cùng:** Không cho phép xóa mềm hoặc thu hồi toàn quyền của Admin cuối cùng còn active trong hệ thống.

---

## 5. Break-glass (Khẩn cấp)

- Khi cần cấp quyền tạm thời ngay lập tức cho xử lý sự cố:
  - Tạo assignment với `valid_until` ngắn (ví dụ 24 giờ).
  - Ghi lý do khẩn cấp trong `reason`.
  - Phải có audit log đầy đủ.
  - Sau khi hết thời gian, quyền tự động hết hiệu lực.

---

## 6. Quy tắc chung

- **Role name là assignment bundle:** Không dùng tên role làm điểm kiểm duy nhất cho phân quyền. Phải kiểm tra `permission_code` thông qua `iam_role_permissions`.
- **Admin authorization:** Dựa trên `permission-and-scope`, không chỉ dựa trên `role_name`.
- **Idempotency-Key:** Bắt buộc cho các thao tác create/action có thể thử lại.
- **Empty collections:** Trả về 200 với mảng rỗng và tổng bằng 0.
- **401:** Xác thực bị bỏ lỗi hoặc không hợp lệ.
- **403:** Danh tính đã biết nhưng quyền hạn/khả năng/sở hữu/phạm vi không đủ.
- **`principal_type` không phải phân quyền:** `CUSTOMER` và `EMPLOYEE` chỉ phân loại loại tài khoản, không dùng để kiểm tra quyền truy cập endpoint.

---

## 7. Quy tắc JWT claims (chốt trước PR #71 / #73)

Migration ordering: Promotion V32 follows Shipping V29/V30 and Procurement V31. Verify the target Flyway history before rollout.

Shipping rollout (V23): `SHIPMENT_VIEW` is seeded and assigned to enabled, non-archived ADMIN roles. Direct Shipping reads require `SHIPMENT_VIEW#GLOBAL` in a JWT for `omama-api`; warehouse/department-only assignments do not grant global access. After deploying this additive migration, sync affected principals through `PermissionSyncService` with `forceRelogin=false`, then refresh JWTs. V22 is the prerequisite FINANCE seed from PR #163. The seed does not create principals, widen assignment scope or bypass permission checks with an ADMIN role.

- **Thêm claim `principal_type` vào JWT.** Giá trị: `CUSTOMER` hoặc `EMPLOYEE`. Nguồn: `identity_principals.principal_type`. Được ghi vào Keycloak user attribute `principal_type`, rồi protocol mapper đưa vào claim `principal_type` của access token.
- **Stale data tối đa 15 phút:** Access token chỉ sống 15 phút (`accessTokenLifespan = 900s`). Nếu `principal_type` thay đổi (rất hiếm), token cũ vẫn có giá trị đến khi hết hạn, sau đó phải refresh để nhận claim mới.
- `permission_grants` là nguồn quyền staff có thẩm quyền theo 2-A. Mỗi phần tử trói `permission` với `scope_type` + `scope_id` của chính assignment sinh ra nó; **không ghép chéo** giữa các phần tử.
  - `scope_type = GLOBAL` ⇒ `scope_id` phải `null`.
  - `scope_type = WAREHOUSE/STORE/REGION/DEPARTMENT/BRANCH/BUSINESS_UNIT` ⇒ `scope_id` bắt buộc có giá trị.
- `permissions` (flat list) chỉ giữ cho consumer cũ (Catalog, Identity tự kiểm) trong giai đoạn chuyển tiếp. Consumer mới **không được** dùng danh sách phẳng để kiểm phạm vi; phải dùng `permission_grants`.
- `realm_access.roles` chỉ dùng để sinh authority `ROLE_*` (ví dụ `ROLE_ADMIN`), không làm bypass kiểm tra permission chi tiết.
- `amr` / `auth_time` phục vụ kiểm tra MFA gần đây cho thao tác rủi cao (6-B) — consumer nào cần thì kiểm, không phải mọi request.

## 8. Care Return evidence extension (V35)

`RETURN_EVIDENCE_VIEW` is a HIGH-risk scoped grant for private evidence bound to
a Care Return case. It is additive to enabled/non-archived ADMIN bundles, not an
ADMIN role bypass. Issuance also requires `RETURN_CASE_VIEW`, both with exact
`#GLOBAL` grants. It does not grant decisions, return waivers or financial actions.
After V35 run PermissionSync for affected principals and refresh employee sessions.
Existing Return relay/Web gates remain default-off until acceptance.
