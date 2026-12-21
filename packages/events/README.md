> **MVP event routing:** xem [migration](../contracts/mvp/MIGRATION.md#events-và-ingress-adapter). Packing v1 giữ nguyên; package/parcel required dùng fulfillment.events.v2. Shipping proof dùng shipping.events.v2, key shipment_id; current Shipping v1 provider cũng key shipment_id. Các producer/consumer mới vẫn pending. Không coi normalized Order ingress là cùng schema với producer CloudEvents.

# DANH MỤC SỰ KIỆN PHÂN TÁN & QUY CHUẨN KAFKA CLOUDEVENTS (EVENT CATALOG)

> **Traceability scope override 2026-11-21:** [Thiết kế toàn luồng](../../docs/03_api_specs/traceability-workflow-design-2026-11-21.md) xác định packing không kích hoạt QR; chỉ workflow publish của Traceability quyết định công khai. Traceability không đăng ký consumer packing mới trong phạm vi này. Order dùng packing v2 notification + exact sealed proof; Procurement consumer Traceability vẫn planned vì receipt thiếu binding Batch/genealogy. Các bảng tổng quan legacy bên dưới không chứng minh consumer đã triển khai.
### Return examination evidence and opt-in delivery (CARE-RETURN-047/051/052)

[`return_examination_recorded.event.json`](schemas/inventory/v1/return_examination_recorded.event.json)
defines `vn.omama.inventory.return.examination.recorded.v1`. Inventory retains one
event atomically with an immutable factual examination and access audit in its
separate return outbox. This is not a stock event: no stock topic/publisher is
reused. 051 adds an independently default-off dispatcher to the dedicated
`inventory.return-examinations.v1` topic, partition key canonical `case_id`.
Migration 000013 creates its separate mutable delivery ledger; immutable source
evidence is never marked/rewritten. RequireAll synchronous broker acknowledgements,
bounded sends, row-locked dispatch, bounded exponential retry and terminal retained
failures apply. Crash/DB failure after broker acknowledgement may redeliver the
exact original event ID/content; consumers must persist inbox dedupe before
projection. There is no exactly-once claim, automatic topic creation, stock-topic
fallback or log-only success. No dispatcher or Care consumer is activated by
default. Care's 052 consumer now persists canonical inbox dedupe and an immutable
exact-decision/scope-bound observation with atomic system audit. New groups replay
from earliest; offset acknowledgement follows durable ingress, not projection.
Invalid records retain hashes/coordinates only; conflicts and exhausted retries
remain retained. No new staff API/UI is implied. Counts describe physical condition,
not food-safe stock or refundable quantities. Pending disposition/QUARANTINE only;
no private reason, receiving/inspecting employee, retry keys or financial amounts.
Actual SQL-backed producer and negative schema cases are checked by
`scripts/test-return-examination-contract.py`; breaking changes require a new version.

## HỆ SINH THÁI THƯƠNG MẠI ĐIỆN TỬ & CHUỖI CUNG ỨNG ĐẶC SẢN OCOP HUẾ (MÈ XỬNG O MẠ)

Thư mục này chứa toàn bộ các bản hợp đồng sự kiện bất đồng bộ (Asynchronous Event Schemas) của hệ thống, được chuẩn hóa theo định dạng **CNCF CloudEvents 1.0** và lưu trữ dưới dạng **JSON Schema (Draft-07)**.

---

## 1. Bảng Ma Trận Phân Vùng & Đăng Ký Consumers Toàn Hệ Thống (Đầy Đủ 18 Microservices)

> [!CRITICAL]
> **Quy Tắc Sống Còn Của Kafka: Thứ Tự Xử Lý Chỉ Được Bảo Đảm Trong Cùng Một Partition!**
> Việc lựa chọn Partition Key quyết định thứ tự xử lý của chuỗi sự kiện. Bảng dưới ghi routing theo phiên bản; consumer/provider capability phải được xác nhận trước rollout. Order 3.2 dùng [contract proposal](../contracts/order-3.2.md), [v3 schemas](schemas/order/v3/) và [examples](examples/order/v3/); wire files không chứng minh capability đã triển khai:

| Topic Kafka | Partition Key | Publisher (Bên Bắn) | Danh Sách Consumers Cam Kết | Rationale (Lý Do Kỹ Thuật) |
| :--- | :---: | :--- | :--- | :--- |
| **`inventory.return-dispositions.v1`** | `case_id` | Inventory disposal delivery journal (default off, same gate as examinations) | Care inbox and scope-bound projection `return_disposal_observations` (CARE_RETURN_DISPOSITION_EVENTS_ENABLED, independently default off; needs the examination consumer) | Immutable `vn.omama.inventory.return.disposal.completed.v1`, at-least-once event ID dedupe. Quantities only; an attestation, not stock/QC release or refund eligibility. Topic/ACL/consumer acceptance required before activation. |
| **`inventory.return-examinations.v1`** | `case_id` | Inventory separate return examination delivery ledger (default off) | Care canonical inbox and scope-bound observation (independently default off) | Immutable `vn.omama.inventory.return.examination.recorded.v1`, at-least-once event ID dedupe. Quarantine facts only; not stock/QC release or refund eligibility. Topic/ACL/consumer/historical acceptance required before activation. |
| **`care.return-decisions.v1`** | `order_id` | Care transactional outbox, enrolled in the decision transaction only when `CARE_RETURN_DECISION_EVENTS_ENABLED=true` | No in-repo consumer yet; Notification must first ratify its recipient/contact resolver | `vn.omama.care.return.decision-recorded.v1`, closed `care-return-decision.v1` payload (outcome, approved quantities/amounts, ids; no staff identity, reason text or contact). At-least-once, dedupe by decision_id. Topic provisioning required before enabling; the flag does not backfill earlier decisions. |
| **`care.return-holds.v1`** | `order_id` | Care transactional outbox | Order dedicated verified hold adapter (default off) | `vn.omama.care.return.hold-changed.v1`; exact immutable revision readback; case-scoped monotonic state, OR across active cases. Not a refund/restock event. Topic provisioning, historical reconciliation and broker acceptance are required before rollout. |
| **`order.events.v1`** | `order_id` | Order legacy cohort | Legacy deduction/packing consumers only | Giữ riêng cho Orders cũ; không phát cho cohort Order 3.2. |
| **`order.events.v2`** | `order_id` | Order sandbox 3.1 | Sandbox consumers | Schema đóng băng; không thêm required proof của target. |
| **`order.events.v3`** | `order_id` | Order target 3.2 (proposed) | Fulfillment ready → permit/accept barrier; Care/Notification/Analytics facts | Paid không trừ kho/consume voucher. Consumer v3 triển khai trước producer; mỗi Order một cohort/authority. |
| **`inventory.events.v1`** | `sku_code` | `inventory-service` (MS-01) | • `catalog-service` (MS-05 - làm mới cache tồn Redis)<br/>• `channel-service` (MS-13 - đồng bộ tồn khả dụng lên Shopee/TikTok)<br/>• `procurement-service` (MS-08 - tự động dự thảo PO khi nguyên liệu dưới ngưỡng)<br/>• `marketing-service` (MS-14 - phát động chiến dịch xả hàng cận date)<br/>• `promotion-service` (MS-07 - tạo Flash Sale xả hàng cận date)<br/>• `notification-service` (MS-17 - cảnh báo thủ kho)<br/>• `analytics-service` (MS-11) | Đảm bảo các cập nhật biến động tồn kho và cảnh báo hạn dùng kẹo mè xửng luôn tuần tự, không bị race-condition. |
| **`fulfillment.events.v1`** | `order_id` | `fulfillment-service` (MS-02) | • `shipping-service` (MS-12 - gọi API 3PL tạo vận đơn)<br/>• `order-service` (MS-04 - chuyển trạng thái PACKED)<br/>• Traceability: không kích hoạt QR qua packing; xem đính chính 21/11/2026<br/>• `notification-service` (MS-17) | Đảm bảo các mốc đóng gói xưởng và dán tem Seal O Mạ được ráp nối chuẩn xác theo đơn hàng. |
| **`shipping.events.v1`** | `shipment_id` | `shipping-service` (MS-12) | • `order-service` (MS-04 - chuyển trạng thái SHIPPED/DELIVERED)<br/>• `notification-service` (MS-17) | Đảm bảo các checkpoint hành trình từ 3PL (GHN/ViettelPost) được cập nhật theo đúng diễn biến thời gian. |
| **`shipping.return.events.v1`** | `return_shipment_id` | `shipping-service` (MS-12) | `care-service` (MS-06 - adapter trạng thái chuyến hoàn; pending acceptance) | Chuyến lấy hàng hoàn khách → kho sau khi Care duyệt; resource/event riêng, không dùng sự kiện giao đi và không thực hiện refund. Schemas: [`created`](schemas/shipping/return/v1/return_shipment_created.event.json), [`creation-failed`](schemas/shipping/return/v1/return_shipment_creation_failed.event.json). |
| **`channel.events.v1`** | `marketplace_order_id` | `channel-service` (MS-13) | • `order-service` (MS-04 - Inbound Saga Orchestrator độc quyền khóa tồn)<br/>• `analytics-service` (MS-11) | Tiếp nhận đơn sàn Shopee/TikTok, bảo đảm 100% nguyên tắc Centralized Compensation (Mục 3.4). |
| **`promotion.events.v1`** | `customer_id` | `promotion-service` (MS-07) | • `analytics-service` (MS-11 - tính toán ROI chiến dịch)<br/>• `notification-service` (MS-17) | Ghi nhận voucher đã dùng (`VoucherUsed`) và cộng điểm thành viên (`LoyaltyPointsEarned`). |
| **`care.events.v1`** | `order_id` | Care | Order Payment component/Notification theo adapter được thống nhất | Với Order 3.2, approval không tự refund/restock: Order là refund executor; Inventory cần reversal/return proof riêng. Legacy schema không đủ cấp quyền cho target. |
| **`procurement.events.v1`** | `sku_code` | `procurement-service` (MS-08) | • `inventory-service` (MS-01 - tạo Lô hàng FEFO mới)<br/>• `traceability-service` (planned; cần binding lô/genealogy, chưa nghiệm thu) | `GoodsReceived`: one CloudEvent per inspected receipt line; consumers deduplicate by source/event ID; Inventory PR #118 receives physical quantity_received into QUARANTINE, not sellable stock. Procurement inspection fields do not authorize Inventory QC release. |
| **`audit.events.v1`** | `entity_id` | Tất cả Services | • `audit-service` (MS-18 - Audit Plane) | Đảm bảo chuỗi băm Hash Chain (`prev_entity_hash` ➔ `current_entity_hash`) liên tục, chống sửa xóa dữ liệu. |

---

## 2. Cấu Trúc Khung Tiêu Chuẩn CloudEvents 1.0

Mọi thông điệp bắn lên Kafka đều phải bọc trong Envelope chuẩn:

```json
{
  "specversion": "1.0",
  "id": "evt-<uuid-v4>",
  "source": "https://omama.vn/services/<service-name>",
  "type": "vn.omama.<domain>.<event-name>.<version>",
  "subject": "<entity-type>:<entity-id>",
  "time": "2026-10-15T08:30:15.120Z",
  "datacontenttype": "application/json",
  "traceparent": "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",
  "data": {
    "... payload nghiệp vụ đặc thù ..."
  }
}
```

- **Tối thiểu hóa PII (Privacy by Design):** Không truyền trực tiếp Số CMND/CCCD, Số điện thoại đầy đủ, Địa chỉ chi tiết trong các Event phát tán rộng. Chỉ dùng các khóa định danh liên kết (`customer_id`, `shipping_address_id`).

---

## 3. Chính Sách Quản Trị Schema Registry & Dead-Letter-Queue (DLQ)

1. **Chế Độ Tương Thích:** Bắt buộc áp dụng **`BACKWARD COMPATIBILITY`**.
   - Nhà sản xuất (Producer) có thể bổ sung trường mới nhưng trường đó phải là optional (hoặc có giá trị mặc định).
   - Tuyệt đối cấm xóa trường hoặc đổi kiểu dữ liệu của trường đang có trong phiên bản `v1`.
2. **Xử Lý Lỗi Consumer (DLQ Policy):**
   - Nếu Consumer xử lý sự kiện thất bại: Thử lại 3 lần với thuật toán **Exponential Backoff** (1s, 2s, 4s).
   - Nếu sau 3 lần vẫn lỗi: Chỉ commit offset sau khi retry record/DLQ obligation đã được lưu bền vững; không commit offset N+1 khiến record N chưa xử lý bị bỏ qua. Đẩy sự kiện sang Topic Dead-Letter-Queue tương ứng (ví dụ: `order.events.v1.dlq`) kèm Header lý do lỗi (`x-dead-letter-reason`) để đội Vận hành kiểm tra thủ công, không làm tắc nghẽn Consumer Group.
