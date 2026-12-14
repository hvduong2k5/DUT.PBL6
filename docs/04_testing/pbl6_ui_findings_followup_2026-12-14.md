**Kiểm lại và sửa các phát hiện UI ngày 14/12/2026**

Đối chiếu báo cáo UI ngày 10/12 và mã nguồn `origin/dev` tại `c339e250`.
Bản sửa nằm trên nhánh `codex/ui-test-findings`. Tất cả kết quả dưới đây là
kiểm thử local với fixture riêng. Đã push và mở draft PR #205 vào dev. Chưa triển khai
hoặc nghiệm thu bản sửa mới trên VPS.

| Mục | Thay đổi và bằng chứng local |
|---|---|
| S04 | Web giữ `sort_by` khi có từ khóa và danh mục. Catalog tìm tiếng Việt có dấu, không dấu và Unicode tách dấu. Test mapper thật với PostgreSQL kiểm cả hai chiều giá. |
| S05 | Thêm UUID sản phẩm làm thứ tự phụ khi giá hoặc thời điểm tạo bằng nhau. Fixture kiểm 20 sản phẩm hợp lệ qua 5 trang, ba dạng từ khóa và bốn kiểu sort, không lặp ID và khớp tổng. |
| S06 | Form Ưu đãi dùng bước 1 VND. Playwright xác nhận 345.000đ hợp lệ, request gửi đúng số tiền và hiển thị lỗi mã không tồn tại từ server. |
| S10 | Web đổi `STALE` thành `IGNORED_STALE`, `DUPLICATE` thành `IGNORED_DUPLICATE` và hiển thị nhãn tiếng Việt. Test xác nhận sự kiện cũ không làm đổi trạng thái hiện tại của vận đơn. |
| S11 | Checkout chuyển một cột ở màn hình hẹp và bỏ sticky của summary. Playwright ở 390 px nhập được địa chỉ, lấy được quote và không tràn ngang. Desktop giữ cột summary 380 px. |
| S12 | Chỉ phản hồi thiếu tồn xác định từ lệnh Reserve được đổi thành `INSUFFICIENT_STOCK`. Operation kết thúc FAILED, không tạo Order, giải phóng submission guard và không retry. Test adapter bao phủ hai profile RPC. Test Order dùng PostgreSQL thật và Inventory mô phỏng. Timeout và lỗi truy vấn vẫn giữ cơ chế retry. Chưa chạy lại ca hai người tranh tồn trên VPS. |
| S14 | Bỏ actor kind `USER` không hợp lệ. Audit khóa/mở khóa ghi trạng thái trước/sau. Audit thu hồi role ghi principal, role, phạm vi, thời hạn, trạng thái và version trước/sau. Test tích hợp xác nhận audit khóa/mở khóa được ghi thật vào PostgreSQL. |
| S15 | Theo quyết định của người dùng, explicit `ON_SALE` cần giá ACTIVE D2C_WEB đang hiệu lực. Không thêm điều kiện duyệt sản phẩm. Thiếu giá trả 422 `CATALOG_SKU_PRICE_REQUIRED` và không ghi SKU. Test service kiểm cả từ chối và cho phép. Test PostgreSQL loại giá tương lai, hết hạn, kênh khác và SUPERSEDED. |

Contract khách hàng, contract Admin và hai state matrix đã được cập nhật.
Contract Admin tăng lên `4.0.0` cho điều kiện ON_SALE mới. Catalog bổ sung
migration `V19__fold_vietnamese_catalog_search.sql`, không yêu cầu extension unaccent.

Các kiểm tra đã qua gồm

- Web có 358 test qua. Typecheck qua. Lint không có lỗi, còn 4 cảnh báo có sẵn về điều hướng.
- Catalog có 114 test qua, không bỏ qua test nào. Đã chạy Spotless. Các thay đổi format ngoài phạm vi được loại khỏi diff.
- Identity có 137 test qua và 7 test phụ thuộc môi trường riêng được bỏ qua, gồm Keycloak live và một số migration permission.
- Order qua ba package `internal/paymentinventory`, `internal/persistence` và `internal/domain/core`, với PostgreSQL riêng cho persistence.
- `python packages/contracts/mvp/verify.py` qua, kiểm 15 OpenAPI cùng các contract/codegen liên quan.
- Redocly lint bốn OpenAPI handoff qua, còn các cảnh báo của bộ contract.
- Playwright kiểm checkout mobile, desktop và form voucher bằng API fixture trong trình duyệt.

S13 đã có nút Báo giá lại trong #203. Lượt này chạy riêng mã nguồn #203 bằng
Playwright với hai phản hồi 503 `PROMOTION_UNAVAILABLE` và `SHIPPING_QUOTE_UNAVAILABLE`.
Sau phục hồi, cùng nút lấy được quote mới, giữ nguyên địa chỉ/voucher và không gửi
POST Accept. S16–S17 tiếp tục thuộc #203. Chưa nghiệm thu các bản sửa này trên VPS.

S07–S09 còn mở. QR mẫu cần mã lô thực sự đã công bố. Support cần kiểm đường
Care và cấu hình sau khi service sẵn sàng. Gợi ý giỏ trả
`RECOMMENDATION_SOURCE_UNAVAILABLE` khi snapshot Catalog hoặc sellability thiếu,
quá cũ hoặc hết hạn theo kiểm tra của Analytics. Cần đối chiếu nguồn live và
quy trình xuất snapshot trước khi quyết định thay đổi vận hành. Không biến lỗi
nguồn thành kết quả rỗng hoặc dữ liệu demo.

Đối chiếu chỉ đọc trên domain nhóm ngày 14/12 xác nhận GET gợi ý giỏ với
`placement=cart&skuCodes=MX-500` trả 503 `RECOMMENDATION_SOURCE_UNAVAILABLE` và
GET QR mẫu qua Web BFF trả 404. GET Support context không kèm phiên đăng nhập
trả 401 `SUPPORT_ERROR`. Lượt này chưa xác nhận lại lỗi 404 của Customer đã
đăng nhập. Không dùng các GET này làm bằng chứng rằng bản sửa local đã được triển khai.

**Phần tiếp tục sau khi mở draft PR #205**

- S07 được đối chiếu thêm với #177. PR đó đã bỏ nút mã mẫu và nhận mã hoặc URL trên tem.
  #205 sửa liên kết mẫu còn sót ở trang sản phẩm sang form tra cứu. Phần form và chuẩn hóa mã
  tiếp tục thuộc #177. Playwright kiểm từ trang sản phẩm đến form và tra cứu mã nhập tay.
- S08 bổ sung đường đăng nhập giữ `returnUrl` khi context trả 401, phân biệt 403 với lỗi dịch vụ,
  giới hạn chờ upstream và đổi upstream context 404 thành 503 `SUPPORT_CONTEXT_UNAVAILABLE`.
  Ticket riêng lẻ vẫn giữ 404. Thông báo lỗi không yêu cầu khách kiểm Mockoon/Gateway.
  Playwright qua 401/403/503 và retry sau khi context hồi phục. Phần tích hợp Care vẫn thuộc #190.
- S09 bổ sung trạng thái nguồn cho lệnh chỉ đọc `recommendation-status`. Kết quả phân biệt nguồn
  chưa nhận, quá cũ, hết hạn hoặc còn hiệu lực, cùng ngưỡng cấu hình. Không in dữ liệu mua hàng
  hoặc credential, không nới điều kiện phục vụ và không thay serving pointer.
- Web có 363 test qua. Các kiểm tra Recommendation với PostgreSQL riêng có 35 test qua, gồm
  các ngưỡng độ mới và lệnh status. Hai test HTTP dành cho Compose đã được thử trực tiếp nhưng
  không chạy đúng fixture do thiếu hostname API và database analytics. Không ghi nhận chúng là đạt.
  Typecheck, lint, Ruff và lint bốn OpenAPI đều qua, còn các cảnh báo có sẵn.
- Chưa xác nhận hoặc sửa được trạng thái nguồn trên VPS. MCP Edge không phản hồi lệnh đọc và
  endpoint debug hiện có cũng không trả dữ liệu. Đã yêu cầu kết nối lại, không khởi động lại browser
  hoặc lấy credential từ profile. Chưa thay đổi production.
