# DANH MỤC SỰ KIỆN PHÂN TÁN KAFKA (EAST - WEST ASYNC EVENT CATALOG)

> **Đính chính phạm vi Traceability 21/11/2026:** [Thiết kế QR theo lô](traceability-workflow-design-2026-11-21.md#7-kafka-và-nguyên-tắc-không-kích-hoạt-qr-qua-đóng-gói) thay mô tả kích hoạt QR qua packing bên dưới. QR chỉ công khai qua workflow Traceability; packing không publish/kích hoạt QR. Order dùng `fulfillment.events.v2` làm notification rồi lấy exact sealed proof; danh sách mã lô trong event không đủ map dòng đơn. Procurement → Traceability là planned, không phải consumer đã nghiệm thu. Không thêm Kafka dependency để nối UI nhập kho với form hồ sơ; event/schema hiện có không thay đổi trong lượt thiết kế này.
## HỆ SINH THÁI THƯƠNG MẠI ĐIỆN TỬ & CHUỖI CUNG ỨNG ĐẶC SẢN OCOP HUẾ (MÈ XỬNG O MẠ)

Tất cả các sự kiện bất đồng bộ được quản lý trong thư mục [`packages/events/`](../../packages/events/), tuân thủ định dạng **CNCF CloudEvents 1.0 JSON Schema**.

---

## 1. Bảng Ma Trận Topics & Đăng Ký Consumers Toàn Hệ Thống (Phủ 100% 18 Microservices)

> [!IMPORTANT]
> **Khớp 100% Ma Trận HLD Mục 3.6:** Bảng dưới đây định nghĩa đầy đủ danh sách Producer (Bên phát sinh sự kiện) và 100% Consumer (Bên đăng ký tiêu thụ) trên toàn bộ 18 dịch vụ, giải quyết triệt để tình trạng thiếu hụt consumer dẫn tới vỡ hợp đồng khi tích hợp:

| Topic Tên | Partition Key | Publisher (Bên Bắn) | Danh Sách Consumers Cam Kết (Khớp 100% HLD 3.6) | Mục Đích Nghiệp Vụ |
| :--- | :---: | :--- | :--- | :--- |
| **`order.events.v1`** | `order_id` | `order-service` (MS-04) | • `fulfillment-service` (MS-02 - tạo Picking Task)<br/>• `inventory-service` (MS-01 - trừ kho vật lý FEFO)<br/>• `promotion-service` (MS-07 - ghi nhận voucher đã dùng, tích điểm 1% loyalty)<br/>• `care-service` (MS-06 - mở quyền viết review sau khi OrderCompleted)<br/>• `notification-service` (MS-17 - bắn Zalo ZNS / Push App)<br/>• `analytics-service` (MS-11 - cập nhật GMV real-time) | Vòng đời đơn hàng D2C & POS (`OrderPlaced`, `OrderPaid`, `OrderCancelled`, `OrderCompleted`, `MarketplaceOrderStockFailed`). |
| **`inventory.events.v1`** | `sku_code` | `inventory-service` (MS-01) | • `catalog-service` (MS-05 - làm mới cache tồn Redis)<br/>• `channel-service` (MS-13 - đồng bộ tồn khả dụng lên Shopee/TikTok)<br/>• `procurement-service` (MS-08 - tự động dự thảo PO khi nguyên liệu dưới ngưỡng)<br/>• `marketing-service` (MS-14 - phát động chiến dịch xả hàng cận date)<br/>• `promotion-service` (MS-07 - tạo Flash Sale xả hàng cận date)<br/>• `notification-service` (MS-17 - cảnh báo thủ kho)<br/>• `analytics-service` (MS-11) | Biến động số lượng tồn kho (`StockLevelChanged`, `StockReserved`, `StockReleased`), cảnh báo kẹo cận date 45 ngày (`ExpiryWarningEvent`). |
| **`inventory.stock-changed.v1`** | `sku_code` | `inventory-service` (MS-01) | • `catalog-service` (MS-05 - cập nhật durable stock projection) | Snapshot số lượng có thể bán theo SKU (`StockChangedEvent`). |
| **`fulfillment.events.v1`** | `order_id` | `fulfillment-service` (MS-02) | • `shipping-service` (MS-12 - tạo vận đơn 3PL lấy hàng)<br/>• `order-service` (MS-04 - chuyển trạng thái PACKED)<br/>• Traceability: không kích hoạt QR qua packing; xem đính chính 21/11/2026<br/>• `notification-service` (MS-17) | Thợ xưởng Huế hoàn tất đóng gói, dán tem Seal O Mạ và nạp video kiểm định lên S3 (`PackingCompleted`). |
| **`shipping.events.v1`** | `tracking_code` | `shipping-service` (MS-12) | • `order-service` (MS-04 - chuyển trạng thái SHIPPED/DELIVERED)<br/>• `notification-service` (MS-17) | Cập nhật tiến độ giao vận từ bưu tá 3PL (`ShipmentCreated`, `ShipmentDelivered`, `ShipmentFailed`). |
| **`shipping.return.events.v1`** | `return_shipment_id` | `shipping-service` (MS-12) | `care-service` (MS-06 - adapter đọc trạng thái chuyến hoàn; pending integration acceptance) | Vòng đời chuyến lấy hàng hoàn khách → kho sau khi Care đã duyệt case; tách khỏi luồng giao đi và luồng refund. Schemas: [`return_shipment_created`](../../packages/events/schemas/shipping/return/v1/return_shipment_created.event.json), [`return_shipment_creation_failed`](../../packages/events/schemas/shipping/return/v1/return_shipment_creation_failed.event.json). |
| **`channel.events.v1`** | `marketplace_order_id` | `channel-service` (MS-13) | • `order-service` (MS-04 - Saga Orchestrator độc quyền tiêu thụ để khóa tồn và tạo đơn nội bộ)<br/>• `analytics-service` (MS-11) | Tiếp nhận đơn sàn Shopee/TikTok Shop từ Webhook đối tác, bảo đảm nguyên tắc Centralized Compensation. |
| **`promotion.events.v1`** | `customer_id` | `promotion-service` (MS-07) | • `analytics-service` (MS-11 - phân tích hiệu quả ROI voucher)<br/>• `notification-service` (MS-17 - thông báo cộng điểm thưởng) | Ghi nhận voucher đã dùng (`VoucherUsed`) và tích điểm loyalty (`LoyaltyPointsEarned`). |
| **`care.events.v1`** | `order_id` | `care-service` (MS-06) | • `inventory-service` (MS-01 - nhập lại kho hàng đổi trả còn nguyên vẹn)<br/>• `notification-service` (MS-17) | CSKH xử lý khiếu nại kẹo vỡ/đổi trả (`ReturnTicketApproved`, `ReturnInspected`, `ReviewSubmitted`). |
| **`procurement.events.v1`** | `sku_code` | `procurement-service` (MS-08) | • `inventory-service` (MS-01 - tạo Lô hàng FEFO mới)<br/>• `traceability-service` (planned; cần binding lô/genealogy, chưa nghiệm thu) | Quản lý thu mua nguyên liệu mè/đậu Huế (`GoodsReceived`, `PurchaseOrderApproved`). |
| **`profile.events.v1`** | `customer_id` / `employee_id` | `profile-service` (MS-15) | • `analytics-service` (MS-11 - đồng bộ nhân khẩu học)<br/>• `marketing-service` (MS-14 - cập nhật sở thích kẹo)<br/>• `notification-service` (MS-17 - cảnh báo chứng chỉ VSATTP cho quản đốc)<br/>• `fulfillment-service` (MS-02 - phân quyền nhân sự đóng gói mới) | Vòng đời hồ sơ khách hàng & nhân sự (`ProfileUpdated`, `DefaultAddressSwitched`, `EmployeeOnboarded`, `StaffComplianceWarningEvent`). |
| **`identity.events.v1`** | `user_id` | `identity-service` (MS-16) | • `profile-service` (MS-15 - tự động tạo hồ sơ rỗng ban đầu)<br/>• `marketing-service` (MS-14 - kích hoạt chiến dịch chào mừng khách mới) | Quản lý tài khoản định danh (`UserRegistered`, `UserDeactivated`, `PasswordChanged`). |
| **`audit.events.v1`** | `entity_id` | Tất cả Services | • `audit-service` (MS-18 - Audit Plane) | Ghi nhận chứng cứ kiểm toán pháp lý không thể chối bỏ bằng Hash Chain SHA-256 (`AuditRecordEvent`). |

---

## 2. Chi Tiết Các Sự Kiện Lõi Của Chuỗi Cung Ứng & Phân Vùng

### 2.1. Sự Kiện `OrderPaidEvent` (`vn.omama.order.paid.v1`)
- **Tệp Schema:** [`packages/events/schemas/order/v1/order_paid.event.json`](../../packages/events/schemas/order/v1/order_paid.event.json)
- **Topic:** `order.events.v1` | **Partition Key:** `order_id`
- **Thời điểm bắn:** Ngay khi Webhook ngân hàng VietQR báo tiền về khớp số tiền và đúng chữ ký HMAC.
- **Tác vụ của các Consumer:**
  - `fulfillment-service`: Nhận đơn, tạo phiếu bốc hàng (Picking Task) cho thợ xưởng Hương Thủy.
  - `inventory-service`: Trừ kho vật lý vĩnh viễn theo nguyên tắc FEFO (lấy kẹo trong lô có hạn dùng gần nhất).
  - `promotion-service`: Đánh dấu voucher đã sử dụng chính thức.
  - `notification-service`: Bắn thông báo Zalo ZNS / SMS / Push App: *"O Mạ đã nhận được thanh toán, xưởng đang chuẩn bị kẹo cho bạn!"*.
  - `analytics-service`: Cập nhật chỉ số doanh thu thời gian thực (Real-time GMV).

### 2.2. Sự Kiện `MarketplaceOrderImportedEvent` (`vn.omama.channel.marketplace.order.imported.v1`)
- **Tệp Schema:** [`packages/events/schemas/channel/v1/marketplace_order_imported.event.json`](../../packages/events/schemas/channel/v1/marketplace_order_imported.event.json)
- **Topic:** `channel.events.v1` | **Partition Key:** `marketplace_order_id`
- **Thời điểm bắn:** Khi Channel Service nhận Webhook đơn hàng mới từ sàn Shopee hoặc TikTok Shop.
- **Tác vụ của các Consumer:**
  - `order-service` (Saga Orchestrator): Tiêu thụ sự kiện, tạo đơn hàng nội bộ và độc quyền gọi gRPC `ReserveStock` sang Inventory. Nếu kho hết hàng, bắn sự kiện `MarketplaceOrderStockFailedEvent` để Channel Service báo hủy đơn lên sàn, đảm bảo **100% Centralized Compensation**.

### 2.3. Sự Kiện `ExpiryWarningEvent` (`vn.omama.inventory.batch.expiry.warning.v1`)
- **Tệp Schema:** [`packages/events/schemas/inventory/v1/expiry_warning.event.json`](../../packages/events/schemas/inventory/v1/expiry_warning.event.json)
- **Topic:** `inventory.events.v1` | **Partition Key:** `sku_code`
- **Thời điểm bắn:** Định kỳ 01:00 AM hằng ngày, Scheduled Job quét thấy lô kẹo mè xửng còn dưới 45 ngày hạn sử dụng (FEFO Rule).
- **Tác vụ của các Consumer:**
  - `promotion-service`: Tự động kích hoạt mã giảm giá Flash Sale 20% - 30% xả hàng.
  - `marketing-service`: Đẩy banner khuyến mãi "Tri ân mè xửng Huế chuẩn vị - Ưu đãi có hạn" lên trang chủ.

### 2.5. Sự Kiện `GoodsReceivedEvent` (`vn.omama.procurement.goods.received.v1`)
- **Tệp Schema:** [`packages/events/schemas/procurement/v1/goods_received.event.json`](../../packages/events/schemas/procurement/v1/goods_received.event.json)
- **Producer:** `procurement-service`, qua transactional outbox sau khi kiểm định phiếu nhận hàng commit thành công.
- **Topic:** `procurement.events.v1` | **Partition Key:** `sku_code` | **Một event cho mỗi dòng phiếu nhận**.
- `id` là ID ổn định của dòng receipt; consumer cần deduplicate theo source/CloudEvent ID. Theo consumer PR #118 tại `21775d66`, `quantity_received` là lượng vật lý đưa vào QUARANTINE (kể cả dòng bị Procurement từ chối), không phải tồn bán được. `quantity_accepted`/`quantity_rejected` chỉ là bằng chứng kiểm nhận Procurement; consumer không dùng chúng để tự giải phóng QC. Xử lý trả/hủy hàng bị từ chối và QC phải nghiệm thu riêng, không bật tự động bán toàn bộ lô.
- Envelope bắt buộc có `traceparent`; producer tạo root receipt-local ổn định, unsampled, không giả định có trace HTTP đã lưu. `unit` nhận KG/G/GRAM/UNIT/PIECE (chuẩn hóa hoa); lượng vật lý tối thiểu 0.01, KG đổi chính xác sang gram, các đơn vị còn lại nguyên, không làm tròn và không vượt int32. Inventory vẫn phải cấu hình base unit cho từng SKU và ánh xạ kho.
- Producer luôn gửi các trường bổ sung `receipt_line_id`, `purchase_order_id`, `purchase_order_line_id`, `quantity_accepted`, `quantity_rejected`, `batch_code`, `quality_status` và `inspected_at`; các trường này là optional trong JSON Schema v1 để payload producer cũ vẫn hợp lệ. Event giữ `supplier_id` dạng UUID, `warehouse_id` là mã kho Procurement để Inventory ánh xạ, `sku_code` là mã vật liệu Procurement. `batch_code` được tạo xác định từ receipt/receipt-line; mã lô nhà cung cấp được truyền riêng. Ngày sản xuất/hết hạn được truyền khi có.
- **Tác vụ của các Consumer:**
  - `inventory-service`: Tạo lô nhận hàng QUARANTINE, ngày chưa xác minh để NULL; không gộp lô tùy đoán hoặc cho bán ngay.
  - `traceability-service` (planned): Dữ liệu Receipt chỉ là nguồn tham khảo; chưa đủ binding Batch/genealogy để tự lập hồ sơ, không tự publish hoặc kích hoạt QR.

### 2.6. Sự Kiện Kiểm Toán `AuditRecordEvent` (`vn.omama.audit.record.v1`)
- **Tệp Schema:** [`packages/events/schemas/audit/v1/audit_record.event.json`](../../packages/events/schemas/audit/v1/audit_record.event.json)
- **Topic:** `audit.events.v1` | **Partition Key:** `entity_id`
- **Cơ chế:** Hash Chain SHA-256:
  $$\text{current\_entity\_hash} = \text{SHA-256}(\text{prev\_entity\_hash} + \text{actor\_id} + \text{action} + \text{after\_state} + \text{timestamp})$$
- **Producer đã triển khai trên nhánh `feat/audit-service-foundation` (PR #269):** `identity-service` (#243), `order-service` (#244), `care-service` (#245), `catalog-service` (#246), `inventory-service` (#247), `shipping-service` (#248), `profile-service` (#249), `promotion-service` (#250), `procurement-service` (#251), `media-service` (#252), `traceability-service` (#253), `content-service` (#254), `marketing-service`/`analytics-service`/`ai-agent-service` (#255) và `fulfillment-service` (#257). Mỗi service ghi event vào outbox giao dịch cục bộ trong cùng transaction với thay đổi nghiệp vụ (hoặc với bản ghi audit cục bộ khi không có transaction nghiệp vụ, ví dụ đăng nhập), rồi publisher đẩy sang `audit.events.v1`. `notification-service` (#256) mới ở mức foundation và chưa có thao tác gửi thật để audit. `audit-service` (MS-18) là consumer/ledger duy nhất.
- **PII:** event chỉ mang identifier, action, outcome, reason code và before/after đã redact; không mang email, số điện thoại, địa chỉ, token, signed URL hay secret.
- **Idempotency:** `id` của event là UUID ổn định của bản ghi audit/outbox; consumer dedupe theo `id` vì delivery là at-least-once.

### 2.7. Sự Kiện Cảnh Báo Tuân Thủ VSATTP Nhân Sự `StaffComplianceWarningEvent` (`vn.omama.profile.staff.compliance.warning.v1`)
- **Topic:** `profile.events.v1` | **Partition Key:** `employee_id`
- **Thời điểm bắn:** Định kỳ 02:00 AM hằng ngày, Scheduled Job trong Profile Service quét thấy thợ nấu kẹo/nhân viên đóng gói có chứng chỉ VSATTP còn $\le 30$ ngày hoặc $\le 7$ ngày.
- **Tác vụ của các Consumer:**
  - `notification-service`: Gửi email và thông báo Zalo ZNS cảnh báo đỏ cho Quản đốc xưởng Hương Thủy và Trưởng phòng HR lên danh sách gia hạn tập huấn kịp thời, đảm bảo 100% điều kiện pháp lý của chuẩn OCOP 4 sao.
  - `fulfillment-service`: Cảnh báo điều phối không xếp ca phụ trách dán tem kiểm định cho nhân sự có chứng chỉ hết hạn.

### 2.8. Sự Kiện Khách Hàng Đăng Ký Mới `UserRegistered` (`identity.events.v1.UserRegistered`)
- **Topic:** `identity.events.v1` | **Partition Key:** `user_id` (`principal_id`)
- **Producer:** `identity-service` (MS-16) qua mẫu Transactional Outbox (`identity_outbox`).
- **Thời điểm bắn:** Khi khách hàng hoàn tất đăng ký tài khoản qua API `POST /api/v1/public/customer-registrations` hoặc JIT Provisioning từ OAuth2 / Social Login.
- **Cấu trúc Envelope CloudEvents 1.0:**
  ```json
  {
    "eventId": "f47ac10b-58cc-4372-a567-0e02b2c3d479",
    "eventType": "identity.events.v1.UserRegistered",
    "aggregateType": "IdentityPrincipal",
    "aggregateId": "a1b2c3d4-1111-2222-3333-444455556666",
    "schemaVersion": 1,
    "partitionKey": "a1b2c3d4-1111-2222-3333-444455556666",
    "occurredAt": "2026-11-01T14:30:00Z",
    "payload": {
      "principalId": "a1b2c3d4-1111-2222-3333-444455556666",
      "email": "khachhang@omama.vn",
      "firstName": "Văn Dương",
      "lastName": "Hoàng"
    }
  }
  ```
- **Tác vụ của các Consumer:**
  - `profile-service` (MS-15): Nhận sự kiện để tự động khởi tạo bản ghi hồ sơ khách hàng (`customer_profiles`), gán `user_id = principalId`, gộp họ tên `full_name = strings.TrimSpace(firstName + " " + lastName)` (hoặc fallback email nếu để trống), trạng thái ban đầu `PENDING_VERIFICATION` để chờ khách hàng cập nhật số điện thoại và địa chỉ giao hàng. Consumer xử lý Idempotent để đảm bảo không tạo trùng lặp khi Kafka re-deliver.
  - `marketing-service` (MS-14): Kích hoạt workflow chào mừng khách hàng mới (Welcome Campaign), tự động gửi email chào mừng kèm voucher ưu đãi đơn hàng đầu tiên (First Order Coupon).

### 2.9. Sự Kiện Khóa / Đình Chỉ Tài Khoản `UserSuspended` (`identity.events.v1.UserSuspended`)
- **Topic:** `identity.events.v1` | **Partition Key:** `user_id` (`principal_id`)
- **Producer:** `identity-service` (MS-16).
- **Thời điểm bắn:** Khi Quản trị viên cập nhật trạng thái người dùng thành `SUSPENDED` (`PUT /api/v1/users/{principalId}/status`).
- **Cấu trúc Envelope CloudEvents 1.0:**
  ```json
  {
    "eventId": "e89ba012-34cd-56ef-78ab-901234567890",
    "eventType": "identity.events.v1.UserSuspended",
    "aggregateType": "IdentityPrincipal",
    "aggregateId": "a1b2c3d4-1111-2222-3333-444455556666",
    "schemaVersion": 1,
    "partitionKey": "a1b2c3d4-1111-2222-3333-444455556666",
    "occurredAt": "2026-11-01T15:00:00Z",
    "payload": {
      "principalId": "a1b2c3d4-1111-2222-3333-444455556666",
      "reason": "Vi phạm chính sách thanh toán hoặc gian lận voucher",
      "suspendedAt": "2026-11-01T15:00:00Z"
    }
  }
  ```
- **Tác vụ của các Consumer:**
  - `profile-service`: Cập nhật trạng thái hồ sơ người dùng tương ứng sang trạng thái bị khóa.
  - `order-service` & `fulfillment-service`: Chặn tạo đơn hàng mới hoặc thu hồi các quyền thao tác trên bàn đóng gói/giao hàng của nhân sự bị đình chỉ.

### 2.10. Sự Kiện `StockChangedEvent`
- **Tệp Schema:** [`packages/events/schemas/inventory/v1/stock_level_changed.event.json`](../../packages/events/schemas/inventory/v1/stock_level_changed.event.json)
- **Topic:** `inventory.stock-changed.v1` | **Partition Key:** `sku_code`
- **Payload JSON:** `sku_code`, `sellable_quantity`, `inventory_version`, `source_updated_at`. Đây là JSON trực tiếp được Catalog deserialize thành `StockChangedEvent`, không bọc CloudEvent.
- **Tác dụng:** `catalog-service` cập nhật bảng `sku_stock_projection` khi `inventory_version` mới hơn giá trị đang lưu; customer product list/detail đọc projection thay vì gọi Inventory đồng bộ.
- Inventory phải phát snapshot sau mọi thay đổi ảnh hưởng tồn có thể bán, gồm reserve/release, xuất/nhập kho, hết hạn và cách ly lô. Khi khởi tạo hoặc rebuild projection, Inventory cần phát snapshot hiện tại cho mọi SKU; `NULL` trong projection nghĩa là chưa đồng bộ.
- Consumer group của Catalog là `catalog-stock-projection`, độc lập với Search hoặc Analytics. Kafka chỉ commit offset sau khi transaction cập nhật projection thành công; lỗi database được retry.

### 2.11. Các sự kiện Catalog qua transactional outbox
- `ProductCreated`: [`product_created.event.json`](../../packages/events/schemas/catalog/v1/product_created.event.json)
- `ProductPriceChanged`: [`product_price_changed.event.json`](../../packages/events/schemas/catalog/v1/product_price_changed.event.json)
- **Topic:** `catalog.events.v1` | **Partition Key:** `product_id`
- Outbox publisher giữ nguyên event ID khi retry; consumer cần idempotent vì giao nhận là at-least-once.

### 2.12. Các sự kiện Media Service (`media.events.v1`)
- **Topic:** `media.events.v1` | **Partition Key:** `objectKey`
- **`vn.omama.media.file.uploaded.v1`**: Phát ra khi client gọi `POST /api/v1/media/upload-sessions/{uploadSessionId}/complete` xác nhận file đã tồn tại trên MinIO S3 (`status = PROCESSING`).
- **`vn.omama.media.file.derivatives_ready.v1`**: Phát ra khi worker `sharp` hoàn tất chuyển đổi WebP và tạo 3 kích thước thumbnail (`150x150`, `300x300`, `600x600`), cập nhật `variants_meta` và chuyển `status = READY`. Payload gồm `fileId`, `objectKey`, `bucket`, `variants`. *(Trong phạm vi MVP không phát sự kiện quét mã độc hay `file.approved` từ Media Service; việc duyệt hiển thị do `catalog-service` quyết định).*

### Inventory implementation policy (2026-11-21)

Inventory consumes the canonical schema in section 2.5 unchanged. String supplier
codes map to internal UUIDs; event IDs remain text. Receipt/PO/origin/received_at
are preserved in procurement_receipts. KG converts exactly to grams only for
SKUs configured with GRAM base units; unit-counted SKUs accept integral UNIT/PIECE.
Each immutable receipt line gets a separate quarantined batch with unknown dates
left NULL. Receipt arrival never implies QC approval or sellable stock.

Retries are bounded (5 attempts, 1/2/4/8-second backoff), followed by
procurement.events.dlq.v1 with the standard exception/original-topic headers and
original partition/offset. Poison payloads go directly to DLQ. Source offsets
commit only after transactional processing or durable DLQ acknowledgement.
See services/inventory-service/MIGRATIONS.md for cutover, optional seed and schema jobs.

### Receiving corrections (2026-11-21)

GoodsReceived unit spelling is case-insensitive for KG/G/GRAM/UNIT/PIECE. KG must
convert to an exact integer gram; G/GRAM and UNIT/PIECE require integers, bounded
by int32 Inventory capacity. The canonical JSON Schema now expresses supported
units, precision and bounds. Other Procurement CloudEvent types on this shared
topic are ignored by the Inventory receipt handler; invalid GoodsReceived still
uses the documented retry/DLQ policy. Numeric replay hashes use exact values,
independent of spelling. Permanent event evidence survives inbox retention.

---

## 3. Supplemental event contracts (2026-12-23)

New CloudEvents 1.0 JSON Schemas (draft-07) under [`packages/events/schemas/`](../../packages/events/schemas/) for event types that services already emit in code but that had no shared schema. Every file is validated by `python packages/contracts/mvp/verify.py`; no existing schema was changed.

| Service | Event type | Schema | Topic / partition key |
| :--- | :--- | :--- | :--- |
| profile-service | `vn.omama.profile.updated.v1` | [`profile_updated`](../../packages/events/schemas/profile/v1/profile_updated.event.json) | `profile.events.v1` / `customer_id` |
| profile-service | `vn.omama.profile.address_created.v1` | [`address_created`](../../packages/events/schemas/profile/v1/address_created.event.json) | `profile.events.v1` / `customer_id` |
| profile-service | `vn.omama.profile.address_updated.v1` | [`address_updated`](../../packages/events/schemas/profile/v1/address_updated.event.json) | `profile.events.v1` / `customer_id` |
| profile-service | `vn.omama.profile.address_deleted.v1` | [`address_deleted`](../../packages/events/schemas/profile/v1/address_deleted.event.json) | `profile.events.v1` / `customer_id` |
| profile-service | `vn.omama.profile.default_address_switched.v1` | [`default_address_switched`](../../packages/events/schemas/profile/v1/default_address_switched.event.json) | `profile.events.v1` / `customer_id` |
| profile-service | `vn.omama.profile.guest_order_claimed.v1` | [`guest_order_claimed`](../../packages/events/schemas/profile/v1/guest_order_claimed.event.json) | `profile.events.v1` / `customer_id` |
| media-service | `vn.omama.media.file.uploaded.v1` | [`file_uploaded`](../../packages/events/schemas/media/v1/file_uploaded.event.json) | `media.events.v1` / `objectKey` |
| media-service | `vn.omama.media.file.derivatives_ready.v1` | [`file_derivatives_ready`](../../packages/events/schemas/media/v1/file_derivatives_ready.event.json) | `media.events.v1` / `objectKey` |
| order-service | `vn.omama.payment.receipt_recorded.v1` | [`receipt_recorded`](../../packages/events/schemas/payment/v1/receipt_recorded.event.json) | `payment.events.v1` / `receipt_id` |
| order-service | `vn.omama.payment.refund_settled.v1` | [`refund_settled`](../../packages/events/schemas/payment/v1/refund_settled.event.json) | `payment.events.v1` / `refund_id` |
| care-service | `vn.omama.care.ticket.assigned.v1` | [`ticket_assigned`](../../packages/events/schemas/care/v1/ticket_assigned.event.json) | `care.events.v1` / `ticket_id` |
| care-service | `vn.omama.care.ticket.released.v1` | [`ticket_released`](../../packages/events/schemas/care/v1/ticket_released.event.json) | `care.events.v1` / `ticket_id` |
| care-service | `vn.omama.care.ticket.status-changed.v1` | [`ticket_status_changed`](../../packages/events/schemas/care/v1/ticket_status_changed.event.json) | `care.events.v1` / `ticket_id` |
| care-service | `vn.omama.care.ticket.staff-message.created.v1` | [`ticket_staff_message_created`](../../packages/events/schemas/care/v1/ticket_staff_message_created.event.json) | `care.events.v1` / `ticket_id` |
| care-service | `vn.omama.care.ticket.sla-near-breach.v1` | [`ticket_sla_near_breach`](../../packages/events/schemas/care/v1/ticket_sla_near_breach.event.json) | `care.events.v1` / `ticket_id` |
| care-service | `vn.omama.care.ticket.sla-breached.v1` | [`ticket_sla_breached`](../../packages/events/schemas/care/v1/ticket_sla_breached.event.json) | `care.events.v1` / `ticket_id` |
| traceability-service | `vn.omama.traceability.profile.published.v1` | [`profile_published`](../../packages/events/schemas/traceability/v1/profile_published.event.json) | `traceability.events.v1` / `profile_id` |
| traceability-service | `vn.omama.traceability.profile.suspended.v1` | [`profile_suspended`](../../packages/events/schemas/traceability/v1/profile_suspended.event.json) | `traceability.events.v1` / `profile_id` |
| traceability-service | `vn.omama.traceability.profile.archived.v1` | [`profile_archived`](../../packages/events/schemas/traceability/v1/profile_archived.event.json) | `traceability.events.v1` / `profile_id` |
| traceability-service | `vn.omama.traceability.certification.status.changed.v1` | [`certification_status_changed`](../../packages/events/schemas/traceability/v1/certification_status_changed.event.json) | `traceability.events.v1` / `profile_id` |
| fulfillment-service | `vn.omama.fulfillment.task.accepted.v1` | [`task_accepted`](../../packages/events/schemas/fulfillment/v1/task_accepted.event.json) | `fulfillment.task.events.v1` / `order_id` |

Notes:
- Envelope contents differ by producer. Profile events carry `aggregate_type`/`aggregate_id` and no `subject` or `traceparent`; Media events carry no `datacontenttype`; Care, Traceability, Fulfillment and Order payment events carry `subject`, and Traceability/Fulfillment always carry `traceparent`.
- `task_accepted` is copied from the discovery candidate `docs/03_api_specs/fulfillment-service/task_accepted.v1.candidate.schema.json`, which is kept unchanged.
- The Order payment schemas describe the shape the Order Service producer writes; the service-local candidate `services/order-service/docs/contracts/order-payment-events.candidate.schema.json` remains unactivated.
