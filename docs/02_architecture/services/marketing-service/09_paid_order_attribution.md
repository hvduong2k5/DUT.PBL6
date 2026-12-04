# MS-14 · Đếm đơn đã thanh toán theo chiến dịch

Storefront nhận token từ query `campaign` khi mở link, giữ trong session của tab và gửi qua `POST /api/v1/checkout` dưới trường tùy chọn `campaign_token`. Các lần thử lại cùng thao tác checkout gửi cùng token. Order xác minh chữ ký và hạn dùng, lưu campaign ID trong checkout operation mà đơn tham chiếu. Token thiếu, hết hạn hoặc sai chữ ký để đơn ở trạng thái chưa quy gán. Giá, voucher và kết quả thanh toán tiếp tục do luồng checkout và Order quyết định.

Order Core ghi sự kiện `vn.omama.order.campaign_paid.v1` vào outbox trong cùng transaction với xác nhận thanh toán lần đầu. Topic `order.marketing.events.v1` truyền order ID, campaign ID và thời điểm thanh toán. Kafka key là order ID. Consumer Marketing ghi theo khóa duy nhất order ID để giao lại sự kiện không làm tăng số đếm.

KPI report trả `attributedPaidOrders` cho toàn campaign, dùng quyền KPI theo phòng ban của endpoint. Số này đếm đơn từng đạt thanh toán xác nhận lần đầu. Đơn vừa tạo và COD chưa xác nhận thu tiền chưa được tính. Hủy hoặc hoàn tiền về sau không sửa số đếm lịch sử này. Thời gian và độ đầy đủ của batch CSV độc lập với số đếm đơn. Số đếm có độ trễ theo consumer và trả null khi consumer tắt.

## Cấu hình và chạy thử

1. Dùng runtime Order Core hỗ trợ thanh toán SePay TEST. Migration 000015 lưu campaign ID cho cả checkout Core và legacy. Sự kiện thanh toán phục vụ Marketing được phát ở luồng xác nhận thanh toán Order Core. Checkout legacy có thể lưu tham chiếu nhưng chưa phát sự kiện này.
2. Cấp biến `ORDER_CAMPAIGN_TOKEN_SECRET` chứa secret ngẫu nhiên tối thiểu 32 byte cho Order và tiến trình tạo link của người vận hành. Chạy `python services/marketing-service/scripts/campaign_token.py <campaign-uuid>`, rồi gắn kết quả vào tham số query `campaign` của link Storefront. Token mặc định hạn 24 giờ và hợp lệ trong tab nhận link.
3. Tạo topic `order.marketing.events.v1` với quyền ghi dành cho Order và quyền đọc dành cho Marketing. Cấu hình Kafka của Order như luồng outbox hiện hành. Cấp `SPRING_KAFKA_BOOTSTRAP_SERVERS` và bật `MARKETING_ORDER_ATTRIBUTION_ENABLED=true` cho Marketing. Flyway tạo bảng nhận sự kiện trước khi listener chạy.
4. Mở link, checkout và xác nhận thanh toán mô phỏng. Sau khi outbox và Kafka xử lý xong, kiểm `attributedPaidOrders` tăng từ 0 lên 1. Giao lại cùng sự kiện và xác nhận vẫn là 1. Một checkout không có token vẫn chạy theo luồng bình thường.

Doanh thu, hoàn tiền và quy tắc quy gán qua nhiều tab hoặc nhiều thiết bị là các bước nghiệp vụ riêng.


## Kiểm chứng ngày 2026-12-04

- Storefront qua kiểm tra kiểu và 31 ca kiểm thử checkout/order.
- Order qua hồi quy app, persistence, transport và migration với PostgreSQL 16. Ca thanh toán mô phỏng xác nhận outbox có đúng một sự kiện quy gán cho đơn.
- Marketing qua kiểm thử KPI report với PostgreSQL. Hai lần nhận cùng sự kiện làm số đếm tăng từ 0 lên 1. Smoke test Kafka thật đã đọc hai bản sao và lưu một order ID.
- Redocly lint đạt cho Customer stable, Admin draft và hợp đồng Order. Cảnh báo nằm ở các phần contract sẵn có.


## Kiểm thử xuyên suốt Storefront ngày 2026-12-04

Chromium mở link chiến dịch, thêm một sản phẩm qua Storefront, điền địa chỉ và bấm xác nhận VietQR. Request checkout truyền đúng token. Order lưu đúng campaign ID cùng checkout operation và tạo đơn ở trạng thái chờ thanh toán.

Fixture SePay cung cấp giao dịch mô phỏng. Scanner Order đối soát giao dịch, xác nhận thanh toán và phát sự kiện qua outbox vào Kafka. Báo cáo Marketing trả 0 trước checkout, vẫn 0 sau khi đặt đơn và tăng lên 1 sau xác nhận. Phát lại đúng sự kiện outbox, đợi consumer đọc hết và xác nhận báo cáo vẫn là 1. Campaign 9f762d7a-f4c7-428e-8269-5c5082288ad7, Order 5cfac9e4-b5d0-45c6-825b-d64b1e07c881.

Stack dùng Storefront, Order Core, Marketing, PostgreSQL, Redis và broker Kafka thật trong môi trường cô lập. Danh mục, kho, địa chỉ, quyền staff và sao kê dùng fixture. Lượt đầu gặp INVALID_CANONICAL_TERMS khi báo giá dùng đồng hồ ứng dụng song song với timestamp nguồn từ PostgreSQL. Order Core chuyển sang dùng đồng hồ PostgreSQL cho snapshot báo giá, cùng nguồn với lúc chấp nhận checkout và tạo đơn. Hồi quy Go cho app và transport đã qua với PostgreSQL test.

## Tiền đã thu, đã hoàn và thu ròng theo chiến dịch

Order Core lấy tiền đã thu từ khoản thanh toán đã phân bổ cho đơn trong `allocations`, sau mốc thanh toán xác nhận lần đầu. Tiền hoàn chỉ gồm các khoản `SUCCEEDED` trên chính biên nhận đã phân bổ. Quy trình hoàn thủ công ghi `SUCCEEDED` khi sao kê được xác minh là đã chuyển tiền. Khoản hoàn được đề nghị hoặc khoản trả lại một giao dịch nộp thừa chưa phân bổ không làm giảm tiền thu của đơn.

Order phát snapshot tích lũy `vn.omama.order.campaign_payment_balance.v1` trong cùng transaction xác nhận thanh toán hoặc xác minh hoàn tiền. Marketing giữ phiên bản mới nhất theo order ID và tính tiền thu ròng bằng tiền đã thu trừ tiền đã hoàn. Báo cáo vẫn đếm một đơn từng đạt thanh toán dù sau đó có hoàn tiền.

Trên dev tại e4cf34d3, schema Finance v1 có mặt nhưng chưa có nguồn cung cấp doanh thu kế toán đã đối soát theo order ID trong các service. Trường `attributedPayments` vì vậy trình bày số tiền từ Order Core bằng VND. Dữ liệu doanh thu theo kỳ kế toán vẫn cần hợp đồng với Finance. Nhân viên cần quyền `MARKETING_FINANCE_VIEW` theo phạm vi campaign cùng quyền xem KPI. Các đơn đã được đếm trước khi có sự kiện số dư có thể làm phần tiền trả `PARTIAL` cho tới khi có snapshot.

### Nghiệm thu hoàn tiền một phần ngày 2026-12-04

Dùng Order Core với sao kê giả lập và PostgreSQL. Order xác nhận thu 230.000đ rồi xác minh hoàn một phần 76.666đ. Đưa các payload thực tế đã ghi trong outbox Order vào Kafka cô lập và gọi API KPI của Marketing đang chạy.

| Mốc | Đơn đã thanh toán | Đã thu | Đã hoàn | Thu ròng |
| --- | ---: | ---: | ---: | ---: |
| Trước thanh toán | 0 | 0đ | 0đ | 0đ |
| Sau xác nhận thanh toán | 1 | 230.000đ | 0đ | 230.000đ |
| Sau xác minh hoàn một phần | 1 | 230.000đ | 76.666đ | 153.334đ |
| Sau phát lại bản hoàn và bản cũ | 1 | 230.000đ | 76.666đ | 153.334đ |

Tài khoản chỉ có KPI_VIEW vẫn thấy số đơn và nhận null ở trường tiền. Các test Order về hoàn toàn phần, hoàn một phần và xác nhận thanh toán đạt. Test tích hợp Marketing với PostgreSQL và Redocly lint Admin draft cũng đạt.
