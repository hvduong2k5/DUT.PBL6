# MS-14 · Tích hợp sau demo CSV

## Tự triển khai và tự lấy KPI

| Phần | Thiết kế và triển khai | Demo không tốn phí |
| --- | --- | --- |
| Tự triển khai chiến dịch | Worker lấy execution đến hạn, kiểm lại phê duyệt và gọi dịch vụ gửi. Dùng mã thao tác cố định khi retry. Ghi trạng thái gửi, lỗi và chờ xác nhận dừng. | Dùng hộp thư nội bộ hoặc dịch vụ gửi giả lập. Chạy lại cùng thao tác và đối chiếu chỉ có một lần gửi. |
| Tự lấy KPI | Adapter đọc số liệu theo ngày, ánh xạ ID nguồn sang execution và dùng luồng nhập KPI hiện có. Replay cùng version giữ nguyên số liệu. Đính chính dùng version cao hơn. | Chạy runner theo lịch với thư mục CSV mẫu. Nếu cần trình diễn luồng API, dùng API nguồn giả lập. Tích hợp nguồn thật cần chọn nền tảng và cấp quyền đọc báo cáo. |

## Đơn hàng và doanh thu theo chiến dịch

HLD MS-14 mục 6 và EPIC 21 FR-MKTG-20–24 yêu cầu bằng chứng nối Campaign với Order và nguồn doanh thu đã đối soát. HLD đề xuất token first-party và để việc chốt contract cho các bên. Order sở hữu đơn và trạng thái thanh toán. Finance sở hữu định nghĩa và số liệu doanh thu. Marketing sở hữu quy tắc quy gán và báo cáo.

Kiểm tra origin/dev tại 668b33dc cho thấy Order v3 có paid, cancelled và refund_succeeded. Payload paid không có campaign hay số tiền. Payload refund_succeeded có refund_id, amount và currency. Cây services chưa có Finance Service. Repo có schema Finance v1 invoice_issued và refund_processed nhưng chưa thấy producer tương ứng trong services. Cần xác định nguồn doanh thu ròng thực tế trước khi gọi số liệu là doanh thu đã đối soát.

### Đề xuất triển khai

1. Storefront giữ token chiến dịch xác thực được từ link và chuyển qua checkout. Chốt cách chọn lần chạm hợp lệ gần nhất, TTL và consent. Order lưu tham chiếu cùng đơn để Marketing có thể đọc qua dữ liệu versioned. Checkout tiếp tục xử lý được khi thiếu token và không gọi đồng bộ sang MS-14.
2. Marketing nhận dữ liệu bất đồng bộ theo orderId. Mỗi đơn được gán tối đa một campaign trong một phiên bản quy tắc. Đếm đơn thanh toán đã xác nhận theo chính sách hủy đã chốt. Đơn thiếu bằng chứng để unassigned và phản ánh vào độ đầy đủ của báo cáo.
3. Finance hoặc nguồn được Finance xác nhận cung cấp số liệu theo orderId, tiền tệ, kỳ, trạng thái đối soát và định danh/version điều chỉnh. Chốt dùng snapshot net đã trừ hoàn hoặc các khoản điều chỉnh riêng để tránh trừ hai lần. Marketing áp dụng sự kiện lặp một lần và chỉ trả số tài chính cho quyền phù hợp.
4. Trong lúc chờ contract, Marketing có thể triển khai projection bằng fixture. Ví dụ một đơn 500.000đ gắn campaign, hoàn 100.000đ, kết quả demo một đơn và 400.000đ theo công thức giả lập. Kiểm thêm replay khoản hoàn và đơn thiếu token.

### Tin nhắn cho người phụ trách Storefront và Order

> Mình đang làm báo cáo số đơn theo chiến dịch cho MS-14. Nhờ bạn cùng chốt cách Storefront chuyển token chiến dịch vào checkout và cách Order lưu tham chiếu tùy chọn đó cùng đơn. Marketing cần orderId, tham chiếu chiến dịch đã xác thực và thời điểm ghi nhận qua event hoặc API versioned để ghép với paid/cancelled hiện có. Bạn xác nhận giúp điểm tích hợp và contract có thể mở rộng để mình viết phía nhận. Checkout vẫn chạy khi không có token và không cần gọi Marketing đồng bộ.

### Tin nhắn cho người phụ trách Finance

> Mình đang làm doanh thu theo chiến dịch cho MS-14. Marketing sẽ xác định các orderId thuộc chiến dịch. Nhờ bạn xác nhận nguồn doanh thu ròng đã đối soát theo orderId và quy tắc tính chiết khấu, thuế/phí, hủy và hoàn tiền. Nếu chưa có nguồn được publish, mình muốn cùng chốt contract với orderId, số tiền, currency, kỳ, trạng thái đối soát và ID/version điều chỉnh. Cho mình biết có thể dùng snapshot net đã trừ hoàn hay cần nhận từng khoản hoàn để tránh tính hai lần.


## Kiểm tra các service trên dev tại e4cf34d3

| Luồng | Nguồn hiện có | Phần cần để tích hợp |
| --- | --- | --- |
| Gửi chiến dịch | Thư mục Notification chỉ có src/.gitkeep. Marketing có execution thủ công và ghi nhận dừng. | Dịch vụ gửi cần nhận yêu cầu có mã chống gửi trùng và trả kết quả gửi/dừng để worker Marketing đối soát. |
| Nhập KPI định kỳ | Runner đọc thư mục CSV, chạy theo phiên bản và dùng checkpoint hiện có. | Môi trường cấp token staff theo phòng ban và cấu hình lịch. API nguồn trực tiếp cần provider có quyền đọc báo cáo. |
| Đếm đơn theo chiến dịch | Order v3 có sự kiện trạng thái và hoàn tiền. Storefront và Order chưa có tham chiếu chiến dịch trong checkout đã kiểm tra. | Storefront chuyển tín hiệu và Order lưu, công bố liên kết theo orderId. |
| Doanh thu theo chiến dịch | Có schema Finance và dữ liệu hoàn tiền từ Order. | Nguồn Finance hoặc nguồn thay thế đã được thống nhất cần cung cấp số ròng đã đối soát theo orderId. |

Luồng ghi nhận đơn đã thanh toán trên Order Core đã được triển khai. Xem cấu hình và giới hạn trong [hướng dẫn đếm đơn](09_paid_order_attribution.md).

Marketing đã có [báo cáo tiền thu ròng từ Order Core](09_paid_order_attribution.md). Doanh thu theo sổ kế toán vẫn cần hợp đồng nguồn Finance.

Marketing đã có [worker khởi chạy theo lịch với kênh giả lập](10_scheduled_campaign_dispatch.md). Adapter gửi thật phụ thuộc vào hợp đồng với dịch vụ cung cấp kênh.

Runner đã hỗ trợ [đọc KPI theo lịch từ API nguồn giả lập](07_scheduled_kpi_export.md). Provider thật vẫn cần hợp đồng và quyền đọc phù hợp.
