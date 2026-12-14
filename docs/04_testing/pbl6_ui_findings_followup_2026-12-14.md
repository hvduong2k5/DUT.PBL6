**Kiểm lại và sửa các phát hiện UI ngày 14/12/2026**

Đối chiếu báo cáo UI ngày 10/12 và mã nguồn `origin/dev` tại `c339e250`.
Bản sửa nằm trên nhánh `codex/ui-test-findings`, draft PR #205 vào dev.
Các bản vá ứng dụng dưới đây được kiểm local với fixture riêng và chưa triển khai.
Riêng S09 đã sửa tác vụ vận hành và nghiệm thu live, có bằng chứng ở cuối tài liệu.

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

**S09 — khôi phục pipeline nguồn trên VPS ngày 14/12/2026**

Sau khi người dùng bật debugging và cho phép Edge, kết nối tới browser đang mở
đã hoạt động. MCP bị timeout ở `Network.enable`; đọc tab Coolify bằng CDP của
chính browser đó, giữ phiên đăng nhập trong browser. Không tạo profile mới.

Nguyên nhân được xác nhận trước khi sửa

- Ba app Analytics chạy `c339e250`, restart count 0. API có mount config/outbox,
  hai app còn lại chạy `builder` và `collector`, không phải Recommendation sync.
- `recommendation-status` live có Catalog revision 3 và sellability revision 1417
  từ 18/11. Serving generation cũng cũ. GET giỏ trả 503 `RECOMMENDATION_SOURCE_UNAVAILABLE`.
- `rec-fresh.service` vẫn active nhưng gọi `rec-exporter:1` và Analytics image
  `562eb26c` đã bị xóa. Script bỏ stdout/stderr, không kiểm exit code, vẫn ghi
  `cycle done`. Nó chỉ xuất sellability, không refresh Catalog hoặc build mô hình.

Đã cài tác vụ được lưu trong repo vào `/opt/pbl6-recommendation-refresh`, chạy
một lượt thành công rồi thay scheduler cũ bằng `recommendation-refresh.timer`.
Tác vụ lấy image ID của API đang chạy, xuất Catalog/Inventory qua transaction chỉ
đọc trên `om_catalog_db`/`inventory_db`, sync và build bằng credential worker hiện
có. Giữ nguyên scope `order-v3`, kho, fallback policy và mọi freshness guard.
Không migration, đổi feature flag hoặc restart ba app Analytics.

Kết quả live

- Publisher xuất 47 bản ghi Catalog và 6 bản ghi sellability. Timer chạy liên tiếp
  qua nhiều lượt; quan sát Catalog revision 9, sellability 1423, độ trễ cùng 15 giây.
  `Result=success`, exit 0, timer enabled, `rec-fresh.service` inactive.
- GET Web `placement=cart&skuCodes=MX-500` trả 200 với 4 gợi ý. Tiếp tục kiểm qua
  nhiều chu kỳ dài hơn 120 giây, generation/revision tăng và API giữ 200.
- Trên Edge, giỏ ban đầu trống. Thêm đúng một SKU `SKU-002-200` qua UI sản phẩm,
  mở giỏ và thấy “Gợi ý thêm cho bạn” với 4 thẻ sản phẩm. GET trong browser trả
  200, generation `8971e57c-0248-4bbc-801b-29ae55f5f0b0`, không có SKU đang ở giỏ.
  Sau test xóa riêng dòng QA, không checkout hoặc tạo Order.
  Kiểm đích gợi ý Hộp Quà Cố Đô Ngự Thiện có đúng giá 450.000đ và nút thêm giỏ
  khả dụng. Giỏ được trả lại trạng thái trống ban đầu.
- Nguồn `completed_baskets` vẫn cũ, chưa được refresh trong phạm vi này. Strategy
  là `FALLBACK`, reason `STALE_ORDER_SOURCE` và `INSUFFICIENT_BASKETS`, phù hợp
  policy hiện có. Chưa nghiệm thu cá nhân hóa hoặc gợi ý từ lịch sử mua hàng.
- Bổ sung 8 test cho tác vụ refresh và transport PostgreSQL, bao gồm fail trước
  khi export, deploy hai container, lỗi nguồn/build, điều kiện ghi READY và
  transaction chỉ đọc. Ruff qua. Các thay đổi này không đổi REST contract.
