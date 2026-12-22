# Kiểm thử quản trị trên VPS dev ngày 22/12/2026

## Kiểm tra lại sau sửa trên VPS ngày 22/12/2026

Lần chạy này dùng Web có thay đổi của #232 và #233, nhánh `codex/admin-qa-sweep` tại `944b456c`. Đã kiểm tra cả 22 URL bằng Chromium với bốn phiên Keycloak QA riêng. Các số liệu dưới đây thuộc lượt kiểm tra lại, bảng bên dưới phần này giữ kết quả ban đầu để đối chiếu.

| Nhóm | Kiểm tra lại trên UI |
|---|---|
| Bảng điều khiển | So sánh liên kết của nhân viên quản lý, kho, điều phối và tài xế. Kiểm tra từ chối khi nhân viên kho mở trực tiếp trang tài chính, IAM, CSKH, đơn hàng và điều phối. |
| IAM | Ba danh sách nhân viên, quyền và vai trò lần lượt có 44, 98 và 18 dòng lúc chạy. Đã mở được chi tiết cả ba bằng chuột. Hai vai trò tắt vẫn xuất hiện, không truy vấn lại quyền bị vô hiệu hóa. |
| Kho | Đọc danh sách và chi tiết MX-500 bằng quyền quản lý và quyền kho. Có 46 SKU, tồn vật lý 2.831, giữ chỗ 0. Mở được màn hình nhập kho. Hai truy vấn biên nhận và kiểm nhận trên hồ sơ QA đã hoàn tất đều trả 200. |
| Vận chuyển | Danh sách, chi tiết vận đơn, điều phối và công việc tài xế. Khởi tạo một vận đơn riêng `QA-ADMINFIX-1222` qua dữ liệu thử trong Shipping. Lịch sử rỗng trả 200, tra cứu phân công chưa tồn tại trả 404 như dự kiến. Nhân viên phân công qua UI, đọc lại lịch sử phiên bản 1. Tài xế khác tài khoản nhận đúng chuyến qua UI. Hai thao tác ghi đều trả 200. |
| Danh mục | 47 sản phẩm khác nhau trên 3 trang (20, 20, 7). Lọc theo danh mục còn 6 dòng. Sang trang thứ hai, lấy tên sản phẩm ở trang đó, tìm lại được đúng một dòng, trở về trang đầu, đặt lại bộ lọc và mở chi tiết SKU. Bộ lọc chạy trên danh sách đã tải hết các trang. |
| Đơn, CSKH, giao vận | Ở 1366 × 768 và 1440 × 900 các nút thao tác nằm trong khung nhìn. Bấm chuột mở được chi tiết ở cả ba trang. Trang đổi trả cũ chuyển sang Care và đọc được bốn hồ sơ. Đã mở được chi tiết hồ sơ. |
| Đóng gói, báo cáo, truy xuất | Cả hai trang đóng gói đều liệt kê công việc và mở được chi tiết theo kho. Báo cáo cung ứng có 5 dòng. Truy xuất đọc được danh sách và hồ sơ, trường chỉnh sửa bị khóa theo quyền. |
| Kế toán và thu mua | Tải được hàng đợi thanh toán, hoàn tiền, duyệt hoàn, Care và COD. Đã mở chi tiết hoàn tiền, nhà cung cấp, nguyên liệu và đơn mua. |
| Báo giá B2B | Chưa nghiệm thu. Phiên QA bị từ chối. Chưa có quyền `B2B_REQUEST_VIEW` trên IAM của VPS, chưa thấy tuyến Kong B2B hoặc dịch vụ xử lý báo giá tương ứng trong mã nguồn. Không gán quyền thay thế. |

**Kiểm thử tự động.** Web đã qua 673/673 ca Vitest và kiểm tra TypeScript. Redocly xác nhận bốn hợp đồng OpenAPI hợp lệ, còn cảnh báo. Từ 08:22 đến 08:33 UTC, các dòng GET/POST của Kong có 657 phản hồi 200 và không có phản hồi 429.

**Giới hạn.** Lượt chạy này không tạo đơn bán, thay đổi tồn chung, gọi GHN hoặc chuyển tiền. Vận đơn riêng chỉ dùng để kiểm tra phân công và nhận chuyến. Không gửi sự kiện bàn giao hay giao thành công đến Order vì không có đơn bán tương ứng. Kiểm tra riêng trên PostgreSQL 18 đã qua 11 ca của `TestPostgresInternalDeliveryAssignments` gồm cả tiến trình sau bàn giao, giao lại, trả hàng, kiểm soát phiên bản và ghi sự kiện. Kiểm thử nhập kho, giao quyền theo kho và ba ca kiểm soát chất lượng cũng qua trên cơ sở dữ liệu riêng. Không coi các ca này là thao tác UI trên kho dùng chung.

**Triển khai.** VPS dùng cổng 8088 cho HTTP quản trị Inventory. Kong cần tuyến workbench, nhận hàng và alias Identity. Web bật `WAREHOUSE_SCOPED_INVENTORY_BFF_ENABLED` và `SHIPPING_COMPANY_BFF_ENABLED`. Shipping dùng `SHIPPING_INTERNAL_ASSIGNMENTS_ENABLED` cùng `SHIPPING_IDENTITY_BASE_URL` trỏ về HTTPS gateway. Các thay đổi container trực tiếp có thể bị CD thay thế. Kiểm tra cấu hình ở Coolify và phiên bản từng dịch vụ sau lần deploy tiếp theo.

## Phạm vi và kết quả ban đầu

Đã mở 22/22 trang có `page.tsx` dưới `apps/web-user/src/app/admin`. Trong đó 13 trang thực hiện được ít nhất một thao tác, 9 trang bị chặn ở bước tải dữ liệu, kiểm tra quyền hoặc cờ tính năng. Hai luồng có ghi dữ liệu mới là xử lý ticket và từ chối đơn mua. Kết quả đọc thành công không xác nhận các thao tác ghi.

- Kiểm thử bằng Chromium qua Playwright trên Web chính với phiên Keycloak riêng theo nghiệp vụ. Kiểm tra cả nội dung trang, kết quả API và trạng thái sau thao tác. HTTP 200 của tài liệu HTML chưa đủ để kết luận.
- Web trên VPS dùng `pbl6-web-post231:1222` gồm bản sửa đóng gói #232. Care ban đầu dùng `pbl6-care-post231:1222`, sau đó dùng `pbl6-care-admin234:1222` để kiểm tra lại nhả ticket. Bản Web này chưa có thay đổi minh chứng đổi trả #233.
- Kiểm thử tự động cục bộ dựa trên `83dc8c10` của dev, đã có #233. Bản sửa Care nằm ở `587392c3`. [PR #234](https://github.com/hvduong2k5/DUT.PBL6/pull/234) chỉ chứa phần giới hạn lượt đọc Kong và kiểm thử liên quan.

## Ma trận kiểm thử

Đường dẫn dưới đây tính từ `/admin`. Cột kết quả ghi thao tác xa nhất đã kiểm tra trong lượt này.

| Trang | Kết quả | Bằng chứng và giới hạn |
|---|---|---|
| `/` | Mở được | Menu thay đổi theo quyền. Một số trang chỉ vào được qua URL trực tiếp. |
| `/administration/employees` | Chặn | API tổng hợp nhân viên trả 404. |
| `/administration/permissions` | Chặn | API tổng hợp quyền trả 404. |
| `/administration/roles` | Chặn | API tổng hợp vai trò trả 404. |
| `/analytics` | Đọc | Báo cáo trả 200 với 5 dòng. Nhân viên kho thiếu quyền phân tích nhận 403 dù thấy nút mở. |
| `/b2b/quotes` | Chặn | Không cấp được quyền xem báo giá từ danh sách quyền hiện có. |
| `/care/returns` | Đọc | 4 hồ sơ, xem được danh sách và chi tiết. Chưa tạo hay phê duyệt hồ sơ mới trong lượt này. |
| `/catalog/products` | Đọc một phần | 20 sản phẩm, tìm từ khóa không khớp còn 0, đặt lại về 20. Mở được chi tiết SKU. Chặn phân trang. |
| `/inventory` | Chặn | GET `/api/admin/inventory/skus` trả 400 cả khi thử lại với hai phạm vi quyền. |
| `/orders` | Đọc | 25 dòng, tìm kiếm rỗng kết quả, đặt lại, tải thêm thành 50, mở chi tiết 200. |
| `/packing` | Đọc | Danh sách công việc theo kho và chi tiết trả 200. Phiên thiếu quyền bị chặn. |
| `/payments` | Đọc | Đã kiểm tra bước xác thực bổ sung, danh sách ca thanh toán, hoàn tiền, phê duyệt, Care, COD và chi tiết hoàn tiền. Kho không truy cập được. |
| `/procurement` | Ghi | Tạo nhà cung cấp, nguyên liệu, giá, đơn mua. Trình duyệt, người khác từ chối, người lập hủy. Tài khoản chỉ có quyền kho nhận 403 ở danh sách nhà cung cấp. |
| `/returns` | Chặn | GET `/api/admin/returns/cases` trả 400 khi thử lại. Đây là trang cũ, tách với Care. |
| `/shipping` | Đọc | Phạm vi kho nhận 403. Tài khoản có quyền toàn cục xem danh sách và chi tiết 200. |
| `/shipping/dispatch` | Chặn | Web báo chưa bật điều phối công ty. |
| `/support/tickets` | Ghi | Tìm kiếm 1 → 0 → 1, mở chi tiết, nhận, nhả, nhận lại, xử lý, ghi chú, trả lời, giải quyết, đóng. Đã xác minh lại phía khách. |
| `/traceability` | Đọc | Danh sách và chi tiết 200. Nhóm trường chỉnh sửa bị khóa với quyền đọc. |
| `/work/delivery` | Chặn | 403 dù có quyền xem, phân công và thực hiện giao hàng toàn cục. |
| `/work/packing` | Đọc | Xem được hàng đợi và chi tiết công việc đóng gói theo kho. |
| `/work/warehouse` | Chặn | GET `/api/admin/inventory/workbench` trả 400 khi tải lại. |
| `/work/warehouse/returns` | Đọc | Nhập thông tin đăng ký của hồ sơ QA đã xử lý, đọc biên nhận và kết quả kiểm tra 200. Không nhận lại hàng. |

## Lỗi đã sửa và kiểm tra lại

Khách QA tạo ticket gắn đơn QA đã giao (201). Nhân viên nhận rồi nhả ticket gặp HTTP 500. PostgreSQL báo `22001` vì chuỗi băm cộng hậu tố dài 71 ký tự trong cột `CHAR(64)`. Bản sửa băm lại dữ liệu có tiền tố phân biệt thao tác nhả, giữ nguyên schema và kiểm tra phát lại yêu cầu.

Trên cùng ticket sau khi triển khai Care, nhả và nhận lại đều trả 200, chuyển đang xử lý 200, ghi chú nội bộ và trả lời công khai đều 201, giải quyết và đóng đều 200. Khách đăng nhập lại thấy phản hồi công khai và trạng thái đã đóng, không thấy ghi chú nội bộ. Bản ghi cuối là `CLOSED`, phiên bản 7.

## Các lỗi còn mở theo thứ tự nên xử lý

1. **Quản lý quyền.** Mở một trong ba trang quản trị IAM bằng nhân viên có quyền xem. Web tải danh sách vai trò rồi gọi quyền cho từng vai trò qua `Promise.all` trong `features/employee/access/server/compose.ts`. Đối chiếu log với IAM cho thấy 6 lần 404 thuộc 2 vai trò đã vô hiệu hóa nhưng chưa lưu trữ. `IamRoleMapper.xml` liệt kê cả hai, còn truy vấn chi tiết chỉ lấy vai trò đang bật. Cần thống nhất cách hiển thị vai trò vô hiệu hóa, giữ nguyên trạng thái của chúng và kiểm tra lại cả ba trang. Kiểm tra riêng lỗi 403 của dữ liệu nhân sự bổ sung sau đó.
2. **Kho và trang trả hàng cũ.** Mở ba trang bị 400 ở bảng trên rồi bấm tải lại. Chưa thấy tuyến Kong chuyên biệt cho ba đường dẫn upstream tương ứng và chưa thấy `WAREHOUSE_SCOPED_INVENTORY_BFF_ENABLED` trên Web. Cần đối chiếu đích thực của yêu cầu và API từng dịch vụ trước khi thay cấu hình. Chưa kết luận nguyên nhân từ mã 400.
3. **Quyền và cờ triển khai.** IAM trên VPS thiếu `B2B_REQUEST_VIEW` và `SHIPMENT_SENSITIVE_VIEW`. Web yêu cầu quyền thứ hai cho công việc giao hàng. Trang điều phối còn phụ thuộc `SHIPPING_COMPANY_BFF_ENABLED`. Cần xác minh yêu cầu nghiệp vụ, cấu hình và phạm vi dữ liệu trước khi mở.
4. **Bảng tràn màn hình.** Ở 1440 × 900, thử bấm nút chi tiết tại Đơn hàng, Vận chuyển và Ticket. Nút nằm ngoài vùng nhìn thấy kể cả sau thao tác cuộn vào tầm nhìn. Dùng bàn phím Enter mở được chi tiết, chuột hoạt động ở 1920 × 1080. Kiểm tra lại vùng cuộn bảng trong `src/styles/employee.css` ở cả hai kích thước.
5. **Danh mục.** VPS có 47 sản phẩm đang hoạt động, trong đó 45 đã duyệt. `product-catalog-workspace.tsx` chỉ gọi trang đầu, lọc trên mảng đã tải, ghi cố định “Trang 1 / 1” và vô hiệu hóa nút chuyển trang. Cần phân trang và tìm kiếm trên toàn bộ tập có quyền xem. Dùng một SKU ngoài 20 dòng đầu để kiểm tra lại.
6. **Điều hướng.** Đối chiếu menu với quyền hiệu lực và danh sách trang. Kho, phân tích, vận chuyển, B2B, trả hàng cũ và công việc giao hàng thiếu đường dẫn trực tiếp trong cấu hình menu. Cần xác nhận trang nào đã được thay thế trước khi bổ sung.

## Phạm vi tác động

- Bốn thao tác tạo dữ liệu Thu mua trả 201. Đơn mua một đơn vị trị giá 20.000 ₫ được trình, từ chối và hủy với HTTP 200 ở từng bước. Đã xác nhận đơn `CANCELLED`, nguyên liệu `QA234-MAT` ở trạng thái `INACTIVE`, nhà cung cấp `QA234-SUP` ở trạng thái `SUSPENDED`. Giữ lịch sử ticket và đơn mua để tra soát.
- Sau kiểm thử, 6 nhân viên QA đã vô hiệu hóa, không còn quyền và phiên. Một lượt tạo nhân viên giao hàng ban đầu dừng do thiếu quyền, đã kiểm tra tài khoản bị vô hiệu hóa và không có quyền hay phiên. Không cấp ADMIN.
- Trước và sau đều có 46 bản ghi tồn, tổng 2.831 đơn vị, giữ chỗ 0. Không đặt đơn bán mới, gọi vận chuyển thật, gửi SMS hoặc chuyển tiền. Trong cửa sổ quan sát Kong từ 07:29 đến 07:50 UTC, đếm được 532 phản hồi 200 và 0 phản hồi 429 cho GET/POST. Chưa kiểm thử tải cao.
- Chưa nghiệm thu nhánh duyệt mua thành công, nhập hàng và sai lệch, thay đổi quyền, chỉnh sửa sản phẩm, công bố truy xuất, phân công giao, quay video mới, đối soát hay thực hiện hoàn tiền mới, hoặc vòng đời đổi trả mới trên bản Web có #233.

## Kiểm thử tự động đã qua

| Phạm vi | Bằng chứng |
|---|---|
| Web | Vitest 666/666, trong đó 317 ca thuộc `features/employee`. TypeScript `tsc --noEmit --incremental false` thành công. |
| Go | Các gói nghiệp vụ và ứng dụng Thu mua 99 ca qua, Vận chuyển 44, Kho gồm kiểm soát chất lượng 80, Care gồm ticket và đổi trả 81. Tổng 304 ca qua. Ba ca giải phóng hàng sau kiểm tra chất lượng cần PostgreSQL riêng và một ca hợp đồng Care cần bộ kiểm thử Order khởi chạy máy chủ cục bộ. Bốn ca này bị bỏ qua trong lượt chạy Go cục bộ. |
| Care | Kiểm thử Go cho ticket, worker và client hoàn tiền, cùng 11 ca tích hợp trên PostgreSQL 18 riêng. Có kiểm tra gửi lại thao tác nhả ticket. |
| Thu mua | `verify-procurement-admin-contract.py --web-forms` kiểm tra 37 thao tác, 495 mẫu HTTP/JWT và 25 mẫu ghi của Web. `verify-procurement-receipt-contract.py` kiểm tra 3 mẫu phát sự kiện hợp lệ và 6 ca không hợp lệ. |
| Kho | `test-inventory-procurement-contract.py` kiểm tra dữ liệu nhận hàng, đơn vị và giới hạn số. |
| Kiểm nhận hàng trả | `test-return-examination-web-contract.py` và `test-return-examination-relay-contract.py` khớp OpenAPI sau khi chạy `AdminReturnExaminationProxyTest` trên Gradle 9.2.0 với JDK 21. |
| Vận chuyển và khuyến mãi | `verify-shipping-integration.py` qua 13 ca, `verify-promotion-checkout-contracts.py` qua 7 ca. |
| Kong | Trên Kong 3.9.3 riêng với phản hồi giả lập, kiểm tra 220 lượt đọc phiên, 90 lượt đọc khả năng tài khoản và 35 lượt đọc thanh toán. |

Các kiểm thử hợp đồng sử dụng dữ liệu kiểm thử. Kết quả của chúng không thay thế kiểm tra thao tác thực tế trên VPS.
