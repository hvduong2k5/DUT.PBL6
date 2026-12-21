# Kiểm thử hậu mãi trên VPS dev

Truy cập [Hậu mãi QA](https://pbl.npanhbao.dev/hau-mai/) bằng tài khoản thử riêng cho từng vai trò. Dùng các hồ sơ trình duyệt tách biệt hoặc đăng xuất trước khi đổi vai trò. Dấu chấm cạnh mã đơn cho biết đơn đã có hồ sơ. Các đơn chưa gửi được dùng trong 48 giờ từ lúc giao. Phiên QA có hiệu lực 14 phút. Tài khoản tài chính yêu cầu TOTP 6 chữ số, mỗi mã chỉ dùng một lần trong cùng tiến trình.

## Phạm vi

Đây là trang HTML dành cho QA. Go workspace liên kết trực tiếp các mô-đun Care, Order, Inventory và dùng Shipping qua HTTP. Bốn cơ sở dữ liệu riêng sử dụng socket PostgreSQL của QA. Không dùng thông tin đăng nhập cửa hàng, không kích hoạt các cờ trên Web, không nối Kafka dùng chung, không gửi lệnh đến ngân hàng hoặc hãng vận chuyển thật. Kết quả chỉ xác nhận luồng QA. Kiểm thử qua Keycloak, BFF, cổng API và các worker của cửa hàng vẫn là hạng mục riêng.

## Thao tác

| Tài khoản QA | Thao tác |
|---|---|
| buyer | Chọn số lượng, ghi lý do, gửi yêu cầu, bổ sung thông tin và xem kết quả |
| other | Kiểm tra quyền sở hữu với một khách khác |
| care | Tiếp nhận, yêu cầu bổ sung, thử lại vận đơn hoặc đóng hồ sơ bị từ chối |
| lead | Xem xét, duyệt số lượng từng dòng hoặc từ chối |
| exception | Chỉ duyệt ngoại lệ miễn thu hồi hàng, bắt buộc ghi lý do |
| warehouse | Xác nhận nhận đủ và kiểm tra kiện hàng, giữ cách ly |
| approver | Duyệt số tiền từ quyết định và biên nhận của đúng đơn |
| accounting | Tiếp nhận, nhận việc, bắt đầu hoàn mô phỏng, đính kèm chứng từ |
| control | Tạo chứng từ mô phỏng sau khi bắt đầu hoàn, đối soát sau khi kế toán đính kèm |

Nếu kết quả chưa xác định, hồ sơ chờ xử lý thủ công. Kho chưa nhập lại tồn bán được. Không thay đổi quyết định đã chốt để chạy lại bài thử. Chọn đơn QA chưa có hồ sơ. Trình duyệt khách tự cập nhật mỗi 15 giây khi chờ nhân viên. Bộ đối soát chạy khi khởi động và mỗi phút, chỉ ghi nhận hoàn tất sau khi Order đã xác minh, có sự kiện quyết toán và đúng liên kết biên nhận, hồ sơ, quyết định, kiểm hàng, số tiền.

## Dựng và kiểm tra

Chạy trong thư mục này với Go 1.25 trở lên. Go workspace phải được bật.

~~~sh
go test ./portal/... ./warehouse/... ./order/...
go vet ./portal/... ./warehouse/... ./order/...
CGO_ENABLED=0 go build -o /tmp/qa-after-sales ./portal
~~~

Tạo PostgreSQL 18 riêng, chỉ gắn socket tại /dbsocket với các DB qa_order, qa_care, qa_inventory và qa_shipping. Portal tự chạy migration của ba dịch vụ đầu. Gắn tệp testdata/order-snapshot.v1.examples.json của Order dưới tên snapshot.json trong thư mục chạy. Chỉ chạy một phiên bản portal ghi dữ liệu khi khởi tạo đơn.

- Dùng QA_KEY ngẫu nhiên bền vững, hai token độc lập ORDER_CARE_RETURN_TOKEN và ORDER_CARE_RETURN_ADMISSION_TOKEN, bật ORDER_CARE_RETURN_CONTEXT_ENABLED và ORDER_CARE_RETURN_ADMISSIONS_ENABLED trong tiến trình QA.
- Chạy Shipping với tên mạng pbl6-after-shipping, cổng nội bộ 8012, SHIPPING_GHN_ENABLED=false, nhà vận chuyển FAKE, chỉ kết nối qa_shipping. Portal và Shipping chia sẻ SHIPPING_INTERNAL_TOKEN riêng. Giữ SHIPPING_FAKE_WEBHOOK_SECRET tại Shipping.
- Portal chỉ đọc /config/users.json chứa ánh xạ tài khoản sang Hash và OTP. Hash là SHA-256 dạng hex của mật khẩu ngẫu nhiên ít nhất 192 bit. OTP là khóa TOTP Base32 chỉ cho ba tài khoản tài chính. Giữ tệp cấp phát nguyên bản ngoài repo và chỉ cho quản trị viên QA đọc. Không dùng lại tài khoản thật.
- Chỉ chuyển tiếp đúng đường dẫn /hau-mai/ qua HTTPS tới cổng nội bộ 8006. Không công khai cổng DB, Shipping hay Order.
- Kịch bản portal/ui.cjs sử dụng Chromium, playwright-core và tệp chỉ đọc /config/qa-access.json của trình chạy riêng. Không bật ghi hình hoặc trace khi đăng nhập. Trên VPS QA, chạy bash test.sh MÃ_ĐƠN KỊCH_BẢN từ thư mục triển khai. Chọn full, reject, hold, partial, only hoặc multi. Mỗi kịch bản thay đổi một đơn QA. Khi chạy lại trên đơn đã kết thúc, kịch bản chỉ kiểm tra kết quả hiện có.
