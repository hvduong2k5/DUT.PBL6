# Đổi hàng cùng SKU và hoàn tiền trên Web dev

## Mốc nghiệm thu

[Khách hàng](https://pbl.npanhbao.dev/hau-mai) đăng nhập bằng Keycloak và mở Đơn hàng của tôi. [Nhân viên](https://pbl.npanhbao.dev/hau-mai?view=staff) đăng nhập trong một hồ sơ trình duyệt khác và mở Đổi trả và hoàn tiền. [Thoát chế độ demo](https://pbl.npanhbao.dev/hau-mai?view=exit) gỡ lựa chọn bản Web demo. Đăng xuất riêng khi cần đổi tài khoản.

Bản Web dùng mã nguồn của apps/web-user, trang /account/orders, /care/returns, /admin/care/returns, bố cục, tài khoản và đăng nhập OIDC hiện có. Trên VPS dev, proxy chuyển các phiên tự chọn demo sang bản build riêng. Cookie chọn bản Web hết hạn sau hai giờ và không cấp quyền. Phiên dùng chung không đổi. Khi cập nhật code Web, cần dựng lại bản demo riêng.

## Quyền và phạm vi

Mỗi Server Action xác minh danh tính theo cấu hình OIDC, giới hạn trong danh sách principal QA và kiểm tra lại phiên Identity. Hai khách có hồ sơ Profile ACTIVE, không có quyền nhân viên. Chỉ buyer sở hữu các đơn mẫu. Tài khoản other dùng để kiểm tra truy cập chéo. Quyền nhân viên phải có cùng mã quyền và cùng phạm vi kho QA ở cả Keycloak và IAM. Không cấp quyền từ tên vai trò hoặc danh sách quyền phẳng.

| Tài khoản QA | Quyền có tiền tố qa.aftersales. | Công việc |
|---|---|---|
| care | review | Tiếp nhận, yêu cầu bổ sung, thử lại yêu cầu vận đơn hoặc đóng hồ sơ bị từ chối |
| lead | decide | Duyệt số lượng từng dòng, yêu cầu bổ sung hoặc từ chối |
| exception | waive | Duyệt ngoại lệ miễn gửi trả hàng khi hoàn tiền |
| warehouse | inspect | Nhận và kiểm hàng, đóng gói và gửi hàng thay thế |
| approver | approve | Duyệt khoản hoàn |
| accounting | execute | Tiếp nhận, nhận việc, thực hiện và gắn chứng từ |
| control | verify | Cấp chứng từ mô phỏng và đối soát độc lập |

Ba tài khoản tài chính phải nhập TOTP cho từng thao tác. Dùng mã mới cho thao tác tiếp theo của cùng tài khoản. Không đưa thông tin cấp phát hay nội dung tệp cấu hình vào repo, ảnh chụp hoặc log.

## Quy trình

1. Chọn một đơn QA chưa có hồ sơ trong vòng 48 giờ từ khi giao. Chọn số lượng, lý do và hình thức xử lý. Hạn hiển thị theo giờ Việt Nam.
2. CSKH tiếp nhận. Khi cần bổ sung, khách trả lời trên hồ sơ. Trưởng nhóm xét duyệt từng dòng. Quyết định từ chối được đóng riêng.
3. Kho xác nhận đủ hàng và kiểm tra tình trạng kiện. Hàng trả cách ly. Trường hợp chưa xác định dừng để xác minh.
4. Với đổi hàng, kho đóng gói đúng số lượng và mã hàng được duyệt từ tồn thử nghiệm riêng. Gửi tạo một mã vận đơn mô phỏng. Khách xác nhận đã nhận để hoàn tất. Không tạo khoản hoàn.
5. Với hoàn tiền, kế toán trưởng duyệt, kế toán nhận và thực hiện, kiểm soát viên cấp chứng từ mô phỏng. Kế toán đính kèm để kiểm soát viên xác minh. Care đối chiếu biên nhận, quyết định, kết quả kho và giao dịch Order rồi lưu trạng thái hoàn tất.
6. Trang chờ tự làm mới mỗi 10 giây khi đang hiển thị. Dữ liệu cũ phải được tải lại trước khi tiếp tục.

## Giới hạn môi trường

Bản tích hợp chỉ dành cho QA. Web gửi lệnh qua giao tiếp nội bộ mô tả tại docs/03_api_specs/after-sales-qa.openapi.yaml. Backend dùng module Go của Care, Order và Inventory cùng dịch vụ Shipping FAKE, dữ liệu PostgreSQL độc lập. Ý định đổi hàng, tồn cấp đổi và vận đơn thay thế được ghi riêng trong các bảng qa_order_choices, qa_replacement_stock và qa_replacement_events. Không phát Kafka ra môi trường chung, không giao hàng thật hoặc chuyển tiền, không thay đổi tồn dùng chung. Mỗi đơn mẫu dùng cho một hồ sơ. Chưa hỗ trợ đổi khác SKU, bù tiền chênh lệch hoặc xử lý kiện chưa xác định.

Khi bật AFTERSALES_QA_KEY và AFTERSALES_QA_IDS, tiến trình Go chỉ phục vụ giao tiếp riêng tại /native. Cấu hình AFTERSALES_QA_SCOPE của Web phải khớp kho QA. Không công khai cổng 8006. Tệp cấp phát Keycloak và tệp TOTP chỉ gắn vào trình chạy riêng ở /config/accounts.json và /config/qa-access.json. Chạy portal/native-ui.cjs bằng Chromium và playwright-core với mã đơn cùng một trong các ca exchange, refund, reject, hold, smoke. Chạy tuần tự nếu dùng chung tài khoản. Khi chạy tiếp, công cụ bắt đầu từ trạng thái hiện tại, không sửa lại các đơn cũ.
## Chạy bộ kiểm thử độc lập trước đây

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
