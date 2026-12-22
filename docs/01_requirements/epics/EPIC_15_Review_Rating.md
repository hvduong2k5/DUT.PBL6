# EPIC 15 — Review & Rating

## 1. Mục tiêu Epic

Epic giúp người xem nắm các chủ đề được nhiều người mua đề cập và kiểm tra nhận xét gốc. Epic này cho phép khách hàng đã mua hàng chia sẻ đánh giá có thể xác minh theo đúng sản phẩm/SKU; đồng thời giúp CSKH phát hiện phản hồi tiêu cực, Sales Manager xử lý nội dung vi phạm và phân tích xu hướng chất lượng sản phẩm/dịch vụ.

Epic quản lý vòng đời Review, Rating, Review Media, nhãn Verified Review, phản hồi công khai của nhân viên và quyết định kiểm duyệt. Epic không quản lý dữ liệu Product/SKU gốc, trạng thái Order, quy trình Ticket hỗ trợ, hồ sơ đổi/trả hay phân tích hồ sơ khách hàng; các trách nhiệm đó lần lượt thuộc EPIC 04, 08, 16, 14 và 25.

## 2. Phạm vi phát hành

| Bản phát hành | User Story | Kết quả nghiệp vụ |
| --- | --- | --- |
| **Giai đoạn 2** | `US-REV-01` đến `US-REV-06` | Khách đã mua hàng có thể đánh giá kèm hình ảnh; người xem nhận biết Verified Review; CSKH và Sales Manager theo dõi, xử lý, phản hồi và phân tích đánh giá theo quyền. |
| **Giai đoạn 2** | `US-REV-07`, `US-REV-08` | Khách xem tóm tắt AI theo chủ đề và đọc nhận xét gốc. Nhân viên phát hiện xu hướng, kiểm tra phản ánh theo quyền. |

Toàn bộ Epic có mức ưu tiên **Should Have** theo Product Backlog và không thuộc phạm vi MVP v1.0.

## 3. Actor, quy tắc và phụ thuộc

### 3.1. Actors

| Actor | Vai trò trong Epic |
| --- | --- |
| Registered Customer (`ACT-02`) | Tạo, xem và chỉnh sửa đánh giá cho sản phẩm/SKU đã mua trong phạm vi chính sách. |
| Guest Customer (`ACT-01`) | Xem Rating, Review và nhãn Verified đã được phép công khai. |
| Customer Service (`ACT-11`) | Theo dõi đánh giá tiêu cực, xem ngữ cảnh được phép và phản hồi/hỗ trợ khách hàng. |
| Sales Manager (`ACT-12`) | Kiểm duyệt nội dung vi phạm, phản hồi đánh giá và phân tích xu hướng đánh giá theo quyền. |
| Media / Object Storage (`EXT-09`) | Lưu trữ ảnh Review và cung cấp tài nguyên theo chính sách truy cập. |

### 3.2. Business Rules áp dụng

| Mã | Quy tắc | Ảnh hưởng đến Epic |
| --- | --- | --- |
| `BR-REVIEW-01` | Chỉ khách hàng đã mua sản phẩm mới được tạo Verified Review. | Quyền tạo Review và nhãn Verified phải được xác định từ Order/Order Item hợp lệ, không dựa trên khai báo của khách. |
| `BR-REVIEW-02` | Review phải gắn với sản phẩm/Variant tương ứng. | Mỗi Review phải tham chiếu đúng Product/SKU trên dòng hàng đã mua. |
| `BR-REVIEW-03` | Nội dung vi phạm chính sách có thể bị ẩn hoặc xử lý bởi nhân viên có quyền. | Quyết định kiểm duyệt phải có lý do, phân quyền và khả năng truy vết. |
| `BR-REVIEW-04` | Rating bắt buộc nằm trong thang từ 1 đến 5 sao. | Không chấp nhận Rating thiếu hoặc ngoài miền hợp lệ. |
| `BR-REVIEW-05` | CSKH/Manager được phân quyền có thể Reply Review và phản hồi được hiển thị công khai. | Reply phải thể hiện nguồn nhân viên và tuân theo trạng thái công khai của Review. |
| `BR-REVIEW-06` | Khách hàng được chỉnh sửa Review trong một khoảng thời gian nhất định, mặc định 30 ngày kể từ lúc đăng. | Cửa sổ chỉnh sửa phải được cấu hình và kiểm tra theo thời điểm đăng đầu tiên. |
| `BR-AUTH-04` | Nhân viên chỉ được thực hiện thao tác thuộc quyền được cấp. | Theo dõi, Reply, kiểm duyệt và xem phân tích phải được kiểm soát độc lập theo quyền. |
| `BR-AUDIT-01` | Các thao tác quan trọng phải được ghi Audit Log. | Việc ẩn/khôi phục Review, Reply và thay đổi nội dung quan trọng phải có khả năng truy vết. |

### 3.3. Phụ thuộc và ranh giới giữa Epic

- `EPIC 04 — Product, Variant & SKU`: cung cấp Product/SKU và thông tin công khai; EPIC 15 chỉ gắn Review và số liệu Rating vào đúng đối tượng.
- `EPIC 08 — Order Management`: cung cấp Order Item, chủ sở hữu và trạng thái hoàn tất giao hàng để xác minh quyền đánh giá.
- `EPIC 14 — Return / Refund / Complaint`: quản lý đổi/trả, hoàn tiền và hồ sơ khiếu nại; Review không tự tạo quyết định đổi/trả.
- `EPIC 16 — Customer Service`: quản lý Ticket và quá trình hỗ trợ. EPIC 15 phát hiện/chuyển ngữ cảnh đánh giá tiêu cực nhưng không thay thế Ticket.
- `EPIC 22 — Administration` và `EPIC 23 — Audit & Security`: cung cấp Role/Permission và Audit Log cho Reply, kiểm duyệt và phân tích.
- `EPIC 25 — Customer Analytics`: có thể sử dụng dữ liệu Review đã được phép, nhưng phân tích hồ sơ/hành vi khách hàng không thuộc EPIC 15.
- `EPIC 28 — Notification`: gửi thông báo khi có Reply hoặc thay đổi trạng thái Review nếu chính sách yêu cầu.

## 4. User Stories chi tiết

### US-REV-01 — Đánh giá sản phẩm đã mua

**Actor:** Registered Customer (`ACT-02`)
**Ưu tiên:** Should Have
**Phát hành:** Giai đoạn 2

> Là khách hàng đã mua hàng, tôi muốn đánh giá sản phẩm để chia sẻ trải nghiệm.

**Giá trị nghiệp vụ:** Tạo nguồn phản hồi đáng tin cậy từ giao dịch thực tế, hỗ trợ người mua khác và giúp doanh nghiệp cải thiện chất lượng.

**Tiêu chí chấp nhận:**

```gherkin
Scenario: Tạo Review cho dòng hàng đủ điều kiện
  Given khách hàng đã đăng nhập và sở hữu một Order Item đủ điều kiện đánh giá
  When khách chọn Rating từ 1 đến 5 sao, có thể thêm nội dung hợp lệ rồi gửi Review
  Then hệ thống tạo Review gắn với đúng Order Item, Product và SKU đã mua
  And Review được gắn nhãn Verified theo dữ liệu giao dịch
  And Rating tổng hợp được cập nhật theo Review đang được phép công khai

Scenario: Rating nằm ngoài thang hợp lệ
  Given khách hàng đang tạo hoặc chỉnh sửa Review
  When Rating bị thiếu hoặc nằm ngoài khoảng từ 1 đến 5 sao
  Then hệ thống từ chối lưu Review
  And hiển thị yêu cầu chọn Rating hợp lệ

Scenario: Khách không sở hữu sản phẩm
  Given khách hàng không có Order Item đủ điều kiện cho Product/SKU
  When khách cố tạo Review cho Product/SKU đó
  Then hệ thống từ chối tạo Review
  And không gắn nhãn Verified bằng dữ liệu do khách tự khai báo

Scenario: Tạo Review trùng cho cùng đơn vị mua hàng
  Given khách đã có Review cho Order Item theo quy tắc duy nhất đang áp dụng
  When khách gửi thêm một Review cho cùng đối tượng đó
  Then hệ thống không tạo Review trùng
  And hướng dẫn khách xem hoặc chỉnh sửa Review hiện có nếu còn trong thời hạn

Scenario: Chỉnh sửa Review trong thời hạn
  Given khách là chủ sở hữu Review và vẫn còn trong cửa sổ chỉnh sửa
  When khách cập nhật Rating hoặc nội dung bằng dữ liệu hợp lệ
  Then hệ thống lưu phiên bản mới của Review
  And cập nhật Rating tổng hợp nếu Rating công khai thay đổi
  And lưu thời điểm chỉnh sửa để truy vết

Scenario: Chỉnh sửa Review quá thời hạn
  Given cửa sổ chỉnh sửa Review đã kết thúc
  When khách yêu cầu thay đổi Rating hoặc nội dung
  Then hệ thống từ chối thay đổi trực tiếp
  And hiển thị hướng dẫn xử lý tiếp theo theo chính sách
```

### US-REV-02 — Đăng hình ảnh thực tế cùng Review

**Actor:** Registered Customer (`ACT-02`)
**Ưu tiên:** Should Have
**Phát hành:** Giai đoạn 2

> Là khách hàng, tôi muốn đăng hình ảnh thực tế cùng đánh giá.

**Giá trị nghiệp vụ:** Hình ảnh thực tế bổ sung bằng chứng trực quan cho trải nghiệm sử dụng và tăng giá trị tham khảo của Review.

**Tiêu chí chấp nhận:**

```gherkin
Scenario: Đính kèm ảnh hợp lệ khi tạo Review
  Given khách đủ điều kiện tạo Review
  And ảnh đáp ứng loại tệp, dung lượng, số lượng và chính sách nội dung
  When khách tải ảnh lên và gửi Review hợp lệ
  Then hệ thống lưu ảnh qua Media Storage
  And liên kết ảnh với đúng Review
  And chỉ công khai ảnh khi ảnh ở trạng thái được phép hiển thị

Scenario: Tệp ảnh không hợp lệ
  Given khách đang tải ảnh cho Review
  When tệp sai định dạng, vượt dung lượng hoặc vượt số lượng được phép
  Then hệ thống từ chối tệp không hợp lệ
  And hiển thị lý do cùng giới hạn áp dụng

Scenario: Tải ảnh bị gián đoạn
  Given quá trình tải ảnh chưa hoàn tất
  When kết nối hoặc Media Storage gặp lỗi
  Then hệ thống không gắn tham chiếu ảnh hỏng vào Review công khai
  And cho phép khách thử lại mà không tạo Review trùng

Scenario: Thay đổi ảnh trong cửa sổ chỉnh sửa
  Given khách là chủ Review và vẫn còn trong thời hạn chỉnh sửa
  When khách thêm hoặc loại bỏ ảnh hợp lệ
  Then hệ thống cập nhật tập ảnh của đúng Review
  And tài nguyên không còn được sử dụng được xử lý theo chính sách lưu giữ

Scenario: Ảnh bị xác định vi phạm
  Given Review có ảnh đã được gửi
  When nhân viên có quyền xác định ảnh vi phạm chính sách
  Then hệ thống cho phép ẩn hoặc xử lý ảnh theo quyết định có lý do
  And không bắt buộc ẩn toàn bộ Review nếu phần nội dung còn lại không vi phạm
```

### US-REV-03 — Nhận biết Verified Review

**Actor:** Guest Customer, Registered Customer
**Ưu tiên:** Should Have
**Phát hành:** Giai đoạn 2

> Là khách hàng, tôi muốn biết đánh giá nào đến từ người đã mua hàng thực tế.

**Giá trị nghiệp vụ:** Người xem phân biệt được phản hồi đã được xác minh bằng giao dịch, tăng độ tin cậy khi lựa chọn sản phẩm.

**Tiêu chí chấp nhận:**

```gherkin
Scenario: Hiển thị nhãn Verified cho Review hợp lệ
  Given Review được tạo từ Order Item đủ điều kiện của chính chủ
  When người xem mở danh sách hoặc chi tiết Review
  Then hệ thống hiển thị nhãn Verified Review
  And nhãn không tiết lộ mã đơn hoặc dữ liệu cá nhân của người đánh giá

Scenario: Không cho phép tự khai báo Verified
  Given một Review không có quan hệ xác minh hợp lệ với Order Item
  When Review được xử lý hoặc hiển thị
  Then hệ thống không gắn nhãn Verified chỉ từ nội dung do người dùng gửi

Scenario: Hiển thị đúng Product/SKU được đánh giá
  Given Review gắn với một SKU cụ thể đã mua
  When người xem xem Review trên trang sản phẩm
  Then hệ thống thể hiện SKU/Variant tương ứng theo dữ liệu được phép công khai
  And không gán Review sang SKU khác

Scenario: Bảo vệ danh tính người đánh giá
  Given Review được phép công khai
  When khách khác xem Review
  Then hệ thống chỉ hiển thị danh tính theo chính sách công khai
  And không hiển thị thông tin giao dịch hoặc liên hệ nhạy cảm
```

### US-REV-04 — Theo dõi đánh giá tiêu cực

**Actor:** Customer Service (`ACT-11`)
**Ưu tiên:** Should Have
**Phát hành:** Giai đoạn 2

> Là CSKH, tôi muốn xem các đánh giá tiêu cực để chủ động hỗ trợ khách hàng.

**Giá trị nghiệp vụ:** CSKH phát hiện sớm trải nghiệm không tốt và chuyển sang quy trình hỗ trợ phù hợp mà không bỏ sót hoặc xử lý trùng.

**Tiêu chí chấp nhận:**

```gherkin
Scenario: Xem hàng đợi Review tiêu cực
  Given CSKH có quyền xem đánh giá tiêu cực
  When CSKH mở hàng đợi Review
  Then hệ thống hiển thị các Review đáp ứng ngưỡng tiêu cực đang áp dụng
  And cho phép lọc theo thời gian, Rating, Product/SKU và trạng thái xử lý

Scenario: Xem ngữ cảnh được phép của Review
  Given CSKH chọn một Review tiêu cực
  When hệ thống tải chi tiết
  Then CSKH thấy Review, Rating, Product/SKU, thời điểm và ngữ cảnh giao dịch cần thiết theo quyền
  And dữ liệu không cần thiết cho hỗ trợ không được hiển thị

Scenario: Chuyển sang quy trình hỗ trợ khách hàng
  Given một Review tiêu cực cần liên hệ hoặc theo dõi
  When CSKH khởi tạo hỗ trợ từ Review
  Then hệ thống chuyển tham chiếu Review và ngữ cảnh được phép sang EPIC 16
  And Review ghi nhận trạng thái đã chuyển hỗ trợ để hạn chế xử lý trùng

Scenario: Review tiêu cực đã có Ticket liên quan
  Given Review đã liên kết với một Ticket đang tồn tại
  When CSKH cố khởi tạo hỗ trợ lần nữa
  Then hệ thống cảnh báo về Ticket hiện có
  And không tạo Ticket trùng ngoài ý muốn

Scenario: Nhân viên không có quyền
  Given nhân viên không có quyền xem hàng đợi Review tiêu cực
  When nhân viên truy cập chức năng
  Then hệ thống từ chối truy cập
  And không tiết lộ nội dung hoặc ngữ cảnh khách hàng
```

### US-REV-05 — Quản lý Review vi phạm chính sách

**Actor:** Sales Manager (`ACT-12`)
**Ưu tiên:** Should Have
**Phát hành:** Giai đoạn 2

> Là Sales Manager, tôi muốn quản lý và xử lý những đánh giá vi phạm chính sách.

**Giá trị nghiệp vụ:** Giữ môi trường đánh giá hữu ích và an toàn nhưng vẫn bảo toàn phản hồi trung thực, lý do xử lý và khả năng kiểm tra quyết định.

**Tiêu chí chấp nhận:**

```gherkin
Scenario: Ẩn Review vi phạm
  Given Sales Manager có quyền kiểm duyệt
  And Review vi phạm một chính sách hợp lệ
  When Sales Manager chọn ẩn Review và nhập lý do
  Then Review không còn hiển thị công khai
  And hệ thống lưu người xử lý, thời điểm, lý do và trạng thái trước/sau
  And Rating của Review bị ẩn không còn đóng góp vào Rating công khai

Scenario: Chỉ xử lý Media vi phạm
  Given chỉ một ảnh trong Review vi phạm chính sách
  When Sales Manager quyết định ẩn ảnh và giữ nội dung Review
  Then ảnh vi phạm không còn hiển thị công khai
  And phần Review hợp lệ vẫn được công khai theo trạng thái hiện tại

Scenario: Khôi phục Review sau khi xem xét
  Given Review đang bị ẩn và được xác định đủ điều kiện khôi phục
  When Sales Manager có quyền chọn khôi phục và ghi lý do
  Then Review được hiển thị lại theo chính sách
  And Rating tổng hợp được tính lại nhất quán
  And quyết định khôi phục được ghi nhận để truy vết

Scenario: Từ chối thao tác không có quyền
  Given nhân viên không có quyền kiểm duyệt Review
  When nhân viên cố ẩn hoặc khôi phục Review
  Then hệ thống từ chối thao tác
  And không thay đổi trạng thái Review

Scenario: Xử lý đồng thời trên Review đã thay đổi
  Given Review đã được người khác chỉnh sửa hoặc xử lý sau khi màn hình được tải
  When Sales Manager gửi quyết định dựa trên phiên bản cũ
  Then hệ thống không ghi đè âm thầm trạng thái mới hơn
  And yêu cầu tải lại dữ liệu trước khi quyết định

Scenario: Reply công khai vào Review
  Given CSKH hoặc Sales Manager có quyền Reply
  And Review đang được phép công khai
  When nhân viên gửi nội dung phản hồi hợp lệ
  Then hệ thống gắn Reply với đúng Review và danh tính vai trò nhân viên
  And Reply được hiển thị công khai theo chính sách
  And thao tác có khả năng truy vết

Scenario: Reply vào Review đang bị ẩn
  Given Review không còn được hiển thị công khai
  When nhân viên cố gửi Reply công khai
  Then hệ thống không công khai Reply tách rời Review
  And hiển thị trạng thái hiện tại để nhân viên xử lý phù hợp
```

### US-REV-06 — Phân tích đánh giá

**Actor:** Sales Manager (`ACT-12`)
**Ưu tiên:** Should Have
**Phát hành:** Giai đoạn 2

> Là Manager, tôi muốn phân tích đánh giá để phát hiện vấn đề về chất lượng sản phẩm hoặc dịch vụ.

**Giá trị nghiệp vụ:** Tổng hợp phản hồi thành tín hiệu có thể hành động, giúp phát hiện Rating giảm, sản phẩm/SKU có vấn đề và xu hướng trải nghiệm theo thời gian.

**Tiêu chí chấp nhận:**

```gherkin
Scenario: Xem phân bố Rating
  Given Sales Manager có quyền xem phân tích Review
  When chọn khoảng thời gian và phạm vi sản phẩm
  Then hệ thống hiển thị số Review, Rating trung bình và phân bố từ 1 đến 5 sao
  And số liệu chỉ dùng Review thuộc phạm vi và trạng thái được quy định

Scenario: Phân tích theo Product và SKU
  Given Review được gắn đúng Product/SKU
  When Sales Manager lọc hoặc nhóm số liệu
  Then hệ thống cho phép so sánh kết quả theo Product và SKU
  And không gộp sai các SKU có trải nghiệm khác nhau

Scenario: Theo dõi xu hướng theo thời gian
  Given có dữ liệu Review trong nhiều kỳ
  When Sales Manager chọn kỳ phân tích
  Then hệ thống hiển thị xu hướng Rating và khối lượng Review theo thời gian
  And nêu rõ múi giờ, kỳ dữ liệu và thời điểm cập nhật số liệu

Scenario: Review bị ẩn sau khi báo cáo được tải
  Given một Review đóng góp vào số liệu trước đó nhưng sau đó bị ẩn
  When hệ thống tính lại báo cáo
  Then số liệu công khai loại Review đó theo quy tắc tổng hợp
  And kết quả nhất quán với Rating đang hiển thị cho khách

Scenario: Không có dữ liệu trong phạm vi lọc
  Given bộ lọc không có Review phù hợp
  When Sales Manager xem báo cáo
  Then hệ thống hiển thị trạng thái không có dữ liệu
  And không biểu diễn giá trị không có dữ liệu như Rating bằng 0 sao

Scenario: Người dùng không có quyền xem phân tích
  Given nhân viên không có quyền xem báo cáo Review
  When nhân viên truy cập chức năng
  Then hệ thống từ chối truy cập
  And không cung cấp dữ liệu tổng hợp ngoài phạm vi quyền
```

### US-REV-07 — Xem tóm tắt AI theo chủ đề và đọc nhận xét gốc

**Actor:** Guest Customer (ACT-01), Registered Customer (ACT-02)
**Ưu tiên:** Should Have

> Là người mua, tôi muốn xem những điểm khách đã mua thường nhắc tới và đọc các ý kiến khác nhau trước khi chọn sản phẩm hoặc quy cách.

```gherkin
Scenario: Phát hiện chủ đề mới ngoài danh sách có sẵn
  Given sản phẩm đủ mẫu và nhiều khách nhắc “mè đen hơi đắng” theo các cách khác nhau
  When khách vãng lai mở phần đánh giá
  Then khách thấy chủ đề “Hậu vị đắng của mè đen” kèm số người đề cập nếu đạt ngưỡng
  And bấm vào chủ đề sẽ mở đúng các nhận xét công khai liên quan, kể cả nhận xét không có ảnh

Scenario: Khách đổi quy cách hoặc nguồn bị ẩn
  Given khách đang xem bản tóm tắt có dẫn chứng
  When khách chọn SKU khác hoặc một nguồn không còn được phép hiển thị
  Then hệ thống không dùng lại bản tóm tắt cũ cho phạm vi mới
  And khách vẫn xem được số sao và các đánh giá công khai hiện hành
```

### US-REV-08 — Phát hiện xu hướng và phản ánh cần kiểm tra

**Actor:** Customer Service (ACT-11), Sales Manager (ACT-12)
**Ưu tiên:** Should Have

> Là nhân viên được phân quyền, tôi muốn phát hiện vấn đề mới theo sản phẩm và xem nguyên văn phản ánh trước khi xử lý.

```gherkin
Scenario: Phản ánh nghiêm trọng khi sản phẩm còn ít đánh giá
  Given một khách viết “Mở túi thấy bánh bị mốc” trong bài 4 sao
  When hệ thống nhận diện dấu hiệu cần xác minh
  Then CSKH thấy một cảnh báo nội bộ gắn với bài gốc dù chưa đủ ngưỡng tóm tắt
  And hệ thống không tự kết luận cả sản phẩm bị mốc hay tự tạo quyết định hậu mãi
```

## 5. Functional Requirements

| ID | Yêu cầu | Traceability |
| --- | --- | --- |
| `FR-REV-01` | Xác định quyền tạo Review từ Registered Customer, Order Item thuộc chính chủ và điều kiện Order được cấu hình. | `US-REV-01`, `BR-REVIEW-01` |
| `FR-REV-02` | Gắn mỗi Review với đúng Order Item, Product và SKU/Variant đã mua; không nhận quan hệ do khách tự khai báo. | `US-REV-01`, `US-REV-03`, `BR-REVIEW-02` |
| `FR-REV-03` | Bắt buộc Rating là số nguyên thuộc thang 1–5 sao. | `US-REV-01`, `BR-REVIEW-04` |
| `FR-REV-04` | Ngăn tạo Review trùng theo đơn vị duy nhất được chốt và dẫn khách đến Review hiện có. | `US-REV-01` |
| `FR-REV-05` | Cho phép chủ sở hữu chỉnh sửa Review trong cửa sổ cấu hình tính từ lần đăng đầu tiên; lưu thời điểm và lịch sử cần thiết. | `US-REV-01`, `BR-REVIEW-06` |
| `FR-REV-06` | Tạo nhãn Verified Review từ quan hệ giao dịch hợp lệ và không tiết lộ dữ liệu Order nhạy cảm. | `US-REV-01`, `US-REV-03`, `BR-REVIEW-01` |
| `FR-REV-07` | Tiếp nhận ảnh Review theo giới hạn loại tệp, dung lượng và số lượng; chỉ liên kết tài nguyên tải lên hoàn tất. | `US-REV-02` |
| `FR-REV-08` | Quản lý trạng thái công khai của từng Review Media và cho phép xử lý Media vi phạm độc lập với phần Review còn lại. | `US-REV-02`, `US-REV-05`, `BR-REVIEW-03` |
| `FR-REV-09` | Hiển thị Review, Rating, nhãn Verified và SKU/Variant theo dữ liệu được phép công khai, đồng thời bảo vệ danh tính và dữ liệu giao dịch. | `US-REV-03` |
| `FR-REV-10` | Tính Rating tổng hợp từ tập Review hợp lệ theo quy tắc thống nhất và tính lại khi Review/Rating thay đổi trạng thái. | `US-REV-01`, `US-REV-05`, `US-REV-06` |
| `FR-REV-11` | Cung cấp hàng đợi Review tiêu cực cho CSKH với bộ lọc theo thời gian, Rating, Product/SKU và trạng thái xử lý. | `US-REV-04` |
| `FR-REV-12` | Cho phép chuyển Review tiêu cực cùng ngữ cảnh được phép sang quy trình Ticket của EPIC 16 và ngăn khởi tạo trùng ngoài ý muốn. | `US-REV-04`, `EPIC 16` |
| `FR-REV-13` | Cho phép nhân viên có quyền Reply Review; Reply gắn đúng Review, thể hiện vai trò nhân viên và tuân theo trạng thái công khai. | `US-REV-05`, `BR-REVIEW-05` |
| `FR-REV-14` | Cho phép người có quyền ẩn hoặc khôi phục Review/Media với lý do bắt buộc và không xóa cứng bằng chứng kiểm duyệt. | `US-REV-05`, `BR-REVIEW-03` |
| `FR-REV-15` | Ngăn ghi đè quyết định kiểm duyệt khi phiên bản Review đã thay đổi kể từ lúc nhân viên tải dữ liệu. | `US-REV-05` |
| `FR-REV-16` | Ghi Audit Log cho quyết định kiểm duyệt, khôi phục, Reply và các thay đổi quan trọng theo chính sách Audit. | `US-REV-01`, `US-REV-05`, `BR-AUDIT-01` |
| `FR-REV-17` | Cung cấp số Review, Rating trung bình, phân bố sao và xu hướng theo thời gian; hỗ trợ lọc/nhóm theo Product và SKU. | `US-REV-06` |
| `FR-REV-18` | Nêu rõ kỳ dữ liệu, múi giờ, thời điểm cập nhật và quy tắc trạng thái Review được đưa vào phân tích. | `US-REV-06` |
| `FR-REV-19` | Phân biệt trạng thái không có dữ liệu với Rating 0 và bảo đảm số liệu phân tích nhất quán với Rating công khai. | `US-REV-06` |
| `FR-REV-20` | Kiểm soát riêng quyền xem Review tiêu cực, Reply, kiểm duyệt và xem phân tích theo Role/Permission. | `US-REV-04~06`, `BR-AUTH-04` |
| `FR-REV-21` | Phát hiện chủ đề có sẵn và chủ đề động, phân biệt đối tượng, sắc thái và ý phủ định. | `US-REV-07`, `US-REV-08` |
| `FR-REV-22` | Cho khách xem tóm tắt có dẫn chứng theo sản phẩm hoặc SKU, chỉ khi đủ mẫu và đúng quyền công khai. | `US-REV-07` |
| `FR-REV-23` | Thu hồi kết quả lỗi thời và duy trì luồng mua hàng khi AI không khả dụng. | `US-REV-07` |
| `FR-REV-24` | Theo dõi chủ đề và cảnh báo nội bộ có bước xác minh của nhân viên. | `US-REV-08` |

## 6. Vòng đời và quy tắc dữ liệu

### 6.1. Vòng đời Review

```text
ELIGIBLE ORDER ITEM
        │
        ▼
   PUBLISHED ───────► HIDDEN_POLICY
        ▲                    │
        └──── RESTORED ◄─────┘
```

- `PUBLISHED`: Review và các thành phần hợp lệ có thể hiển thị công khai và đóng góp vào Rating tổng hợp.
- `HIDDEN_POLICY`: Review bị ẩn khỏi công khai do quyết định kiểm duyệt có lý do; dữ liệu và lịch sử vẫn được bảo toàn.
- Chỉnh sửa trong thời hạn tạo phiên bản mới của cùng Review, không tạo Review độc lập và không đặt lại ngày bắt đầu cửa sổ chỉnh sửa.
- Nếu Review đang bị ẩn được khách chỉnh sửa, việc sửa nội dung không tự động khôi phục công khai; quy trình xét lại cần được chốt.

### 6.2. Quy tắc định danh và tính hợp lệ

- Review phải có định danh riêng và tham chiếu bất biến đến khách hàng, Order Item, Product và SKU/Variant tại thời điểm mua.
- Nhãn Verified là thuộc tính được suy ra từ giao dịch hợp lệ; không phải trường nội dung cho khách hoặc nhân viên tự bật.
- Order phải xác nhận dòng hàng đã giao thành công. Việc đổi trả hoặc hoàn tiền sau giao không xóa điều kiện này.
- Product/SKU ngừng bán vẫn giữ lịch sử đánh giá. Khi trang sản phẩm không còn công khai, áp dụng quy tắc ở mục 8.2.
- Ảnh Review có vòng đời riêng để một tài nguyên vi phạm có thể bị ẩn mà không làm mất nội dung hợp lệ khác.

### 6.3. Rating tổng hợp và phân tích

- Rating công khai và báo cáo phải dùng cùng tập trạng thái Review được quy định; Review bị ẩn không được tiếp tục làm sai lệch Rating công khai.
- Rating trung bình phải đi kèm số lượng Review; không làm tròn hoặc hiển thị theo cách gây hiểu sai thang 1–5.
- Khi Rating được chỉnh sửa, Review bị ẩn hoặc được khôi phục, dữ liệu tổng hợp phải được cập nhật nhất quán và có cơ chế tránh đếm trùng.
- Phân tích theo SKU phải giữ khả năng tổng hợp lên Product nhưng không làm mất dấu SKU gây ra xu hướng bất thường.
- Nội dung phân tích nhằm đánh giá vấn đề sản phẩm/dịch vụ; việc suy luận hồ sơ hoặc phân khúc khách hàng thuộc EPIC 25 và phải tuân theo quyền riêng tư.

### 6.4. Kiểm duyệt, Reply và quyền riêng tư

- Quyết định ẩn/khôi phục phải lưu lý do, người thực hiện, thời điểm và trạng thái trước/sau; không dùng xóa cứng để che mất lịch sử.
- Reply của nhân viên phải tách biệt với nội dung Review, thể hiện rõ vai trò đại diện doanh nghiệp và không thể tồn tại công khai nếu Review gốc đang bị ẩn.
- Danh sách công khai không được để lộ Order ID, thông tin liên hệ, địa chỉ hoặc dữ liệu giao dịch nhạy cảm.
- CSKH chỉ nhận ngữ cảnh cần thiết để hỗ trợ; thao tác liên hệ, SLA và vòng đời Ticket do EPIC 16 quản lý.
- Các thay đổi đồng thời phải được phát hiện để tránh quyết định kiểm duyệt hoặc chỉnh sửa ghi đè lẫn nhau.

## 7. Traceability

| User Story | Business Rule | Epic phụ thuộc | Kết quả cần kiểm thử |
| --- | --- | --- | --- |
| `US-REV-01` | `BR-REVIEW-01`, `BR-REVIEW-02`, `BR-REVIEW-04`, `BR-REVIEW-06` | EPIC 08, 23 | Chỉ chủ Order Item đủ điều kiện tạo Review 1–5 sao; gắn đúng SKU và chỉ sửa trong thời hạn. |
| `US-REV-02` | `BR-REVIEW-03`, `BR-REVIEW-06` | EXT-09, EPIC 23 | Ảnh hợp lệ gắn đúng Review; lỗi tải không tạo tham chiếu hỏng; Media vi phạm có thể bị xử lý riêng. |
| `US-REV-03` | `BR-REVIEW-01`, `BR-REVIEW-02` | EPIC 04, 08 | Nhãn Verified được suy ra từ giao dịch, đúng SKU và không làm lộ dữ liệu nhạy cảm. |
| `US-REV-04` | `BR-AUTH-04` | EPIC 16, 22 | CSKH có quyền xem đúng hàng đợi, nhận ngữ cảnh tối thiểu và không tạo Ticket trùng. |
| `US-REV-05` | `BR-REVIEW-03`, `BR-REVIEW-05`, `BR-AUTH-04`, `BR-AUDIT-01` | EPIC 22, 23, 28 | Chỉ người có quyền được Reply/kiểm duyệt; quyết định có lý do, không ghi đè và có thể truy vết. |
| `US-REV-06` | `BR-AUTH-04` | EPIC 04, 22, 25 | Báo cáo đúng tập Review, nhất quán với công khai, phân tích được theo Product/SKU và thời gian. |
| `US-REV-07` | `BR-REVIEW-01`, `BR-REVIEW-02`, `BR-REVIEW-03` | Care, Catalog, AI Agent Service | Mọi ý tóm tắt có dẫn chứng công khai đúng sản phẩm và phạm vi lựa chọn. |
| `US-REV-08` | `BR-AUTH-04`, `BR-AUDIT-01` | EPIC 16, 22, 23 | Phân tích và xử lý cảnh báo đúng quyền, có lịch sử. |

## 8. Thiết kế bản đầu cho Web khách hàng và Admin

### 8.1. Phạm vi đã chốt

- Khách vãng lai xem được đánh giá công khai. Chỉ chủ dòng hàng đã giao thành công được viết đánh giá. Shop có thể phản hồi công khai. Không mở luồng thảo luận giữa khách hàng.
- Cho phép chỉ chấm sao. Nhận xét và ảnh đều tùy chọn. Đổi hàng, trả hàng hoặc hoàn tiền sau giao không tước quyền đánh giá hay làm mất đánh giá đã đăng.
- Giữ tương thích ứng dụng Flutter hiện có. Bổ sung tóm tắt AI theo chủ đề có sẵn và chủ đề động ngay trên trang sản phẩm, cùng phân tích và cảnh báo nội bộ cho Admin. Luồng tư vấn trong chatbot hiện tại giữ nguyên.

### 8.2. Mặc định đề xuất cho bản đầu

| Tình huống | Hành vi |
| --- | --- |
| Đơn mua nhiều món | Từng dòng hàng có trạng thái đánh giá riêng. Chỉ mở cho dòng đã xác minh giao thành công. Nếu thiếu chứng cứ giao cho một phần đơn, chờ Order xác nhận. |
| Mua nhiều gói trong một dòng | Một đánh giá. Khi mua lại cùng SKU trên đơn khác, khách được đánh giá lần mua mới. Việc gửi hàng thay thế không tự phát sinh lần mua mới. |
| Thời hạn | Mở từ khi giao thành công, không áp hạn đổi trả 48 giờ. Khách được sửa trong 30 ngày tính từ lần đăng đầu, kiểm tra theo giờ máy chủ, không gia hạn sau mỗi lần sửa. |
| Sao và nhận xét | Chọn 1–5 sao nguyên, không có giá trị chọn sẵn. Nhận xét tối đa 1.000 ký tự sau khi bỏ khoảng trắng hai đầu. Nội dung chỉ gồm khoảng trắng được coi là bỏ trống. |
| Danh tính | Tên đã che một phần hoặc “Khách hàng ẩn danh”. Nhãn “Đã mua sản phẩm” do hệ thống xác minh. Không dùng địa chỉ email làm tên dự phòng. |
| Công khai | Công khai sao và chữ hợp lệ sau kiểm tra. Nếu có dấu hiệu lộ thông tin liên hệ, yêu cầu sửa ngay tại biểu mẫu hoặc cho khách chủ động chỉ gửi sao. Không tự cắt bỏ nội dung khách đã viết. |
| Ảnh | Tối đa 5 ảnh JPEG, PNG hoặc WebP, mỗi ảnh tối đa 10 MiB. Duyệt độc lập từng ảnh. Chưa hỗ trợ video. |
| Ẩn và khôi phục | Bắt buộc ghi lý do. Không ẩn vì ít sao, phàn nàn hoặc đã hoàn tiền. Người viết có thể đề nghị xem lại qua CSKH. Bài đang ẩn giữ nguyên trạng thái khi khách sửa. |
| Sản phẩm ngừng bán | Giữ lịch sử đánh giá và quyền xem của chủ bài. Nếu Catalog đã gỡ sản phẩm khỏi trang công khai, ẩn cả danh sách công khai và đường dẫn ảnh liên quan. |

### 8.3. Căn cứ cho lựa chọn kiểm duyệt

[TikTok Shop US](https://seller-us.tiktok.com/university/essay?from=policy&identity=1&knowledge_id=153963492919083&role=1) cho phép đính kèm ảnh, duy trì đánh giá sau hoàn tiền và nêu yêu cầu bảo vệ thông tin cá nhân. [Amazon](https://trustworthyshopping.aboutamazon.com/how-amazon-maintains-a-trusted-review-experience) mô tả biện pháp phát hiện đánh giá giả trước khi hiển thị và cơ chế báo cáo vi phạm sau đăng.

Với Gói Huế, ảnh hộp quà dễ chứa mặt người, số điện thoại hoặc địa chỉ trên nhãn giao hàng. Duyệt ảnh thủ công là lựa chọn riêng cho quy mô một cửa hàng. Bước quét tệp chỉ kiểm tra an toàn kỹ thuật. Ảnh chờ duyệt hoặc bị từ chối không ảnh hưởng điểm và phần chữ hợp lệ.

## 9. Luồng giao diện

### 9.1. Khách hàng

1. **Đơn hàng của tôi** hiển thị “Viết đánh giá”, “Sửa đánh giá” kèm hạn sửa hoặc “Xem đánh giá” trên từng dòng hàng. Nếu mở từ trang sản phẩm, cho chọn quy cách và ngày mua đủ điều kiện. Nếu khách chưa mua, giải thích điều kiện thay vì hiện biểu mẫu sẽ bị từ chối.
2. **Biểu mẫu** hiện ảnh, tên và quy cách sản phẩm. Thang sao là một nhóm lựa chọn có thể dùng bàn phím, có nhãn từ “Rất không hài lòng” tới “Rất hài lòng”. Ô nhận xét gợi ý về hương vị, độ ngọt và đóng gói. Trước khi tải ảnh, nhắc khách che thông tin trên vận đơn.
3. **Tải ảnh** có ảnh xem trước, tiến trình, xóa, thử lại từng tệp. Cho phép gửi không kèm tệp lỗi khi khách chủ động bỏ tệp. Nếu lỗi mạng khi gửi bài, giữ nội dung và thử lại với cùng khóa yêu cầu.
4. **Sau khi gửi** hiển thị “Cảm ơn bạn đã đánh giá” và số ảnh chờ duyệt nếu có. Không hiển thị ID kỹ thuật. Mục “Đánh giá của tôi” có các bộ lọc chờ đánh giá, đã đánh giá, có phản hồi, ảnh cần xem lại. Tác giả thấy lý do từ chối phù hợp để thay ảnh trong hạn sửa.
5. **Trang sản phẩm** hiện số sao, tổng lượt, phân bố 5 đến 1 sao và danh sách 10 bài mỗi trang. Lọc theo sao, quy cách, có ảnh đã duyệt và có nhận xét. Sắp xếp mặc định mới nhất, tùy chọn sao cao hoặc thấp trước. Dùng thời gian đăng rồi định danh ổn định để phân thứ tự khi bằng điểm.
6. **Thẻ đánh giá** hiện tên an toàn, nhãn đã mua, quy cách, thời gian, dấu đã chỉnh sửa, phần chữ nếu có, ảnh đã duyệt và phản hồi của Gói Huế. Ảnh phóng to hỗ trợ vuốt, phím mũi tên, Escape và trả tiêu điểm khi đóng.
7. **Trạng thái trống** phân biệt “Chưa có đánh giá” với “Không có đánh giá khớp bộ lọc”. Khi dịch vụ lỗi, hiện nút thử lại và giữ thao tác xem sản phẩm, thêm giỏ hoạt động. Không hiển thị 0 sao cho sản phẩm chưa có đánh giá.

### 9.2. CSKH và quản lý

- Trang **Quản lý đánh giá** gồm Tổng quan, Tất cả, Cần phản hồi, Duyệt ảnh và Đã ẩn. Lọc theo sản phẩm, SKU, sao, thời gian, trạng thái hỗ trợ và trạng thái phản hồi.
- Đưa bài 1–2 sao vào hàng đợi ưu tiên kể cả khi khách chỉ chấm sao. [TikTok Shop](https://seller-us.tiktok.com/university/essay?knowledge_id=6599730126833451&lang=en) hướng dẫn lọc bài 1–2 sao chưa phản hồi. [Amazon](https://sell.amazon.com/uk/tools/customer-reviews) cho phép chủ động liên hệ để hỗ trợ khách có đánh giá thấp.
- CSKH có thể trả lời công khai, tạo ticket khi cần hoặc đánh dấu đã xử lý với lý do. Ví dụ, nhận xét “quá ngọt” có thể được tư vấn món khác. Hàng bị vỡ cần trao đổi riêng qua ticket. Không tự hoàn tiền, phát voucher hay yêu cầu khách đổi sao.
- Mỗi bài có một phản hồi chính thức hiện hành, có lịch sử sửa. Không đưa dữ liệu đơn hàng hoặc thông tin liên hệ vào phản hồi. Khi bài bị ẩn, ẩn cả phản hồi và ảnh. Khi khôi phục, chỉ hiện ảnh còn được duyệt.
- Nếu khách sửa xuống 1–2 sao, đưa phiên bản mới vào hàng đợi. Nếu sửa lên 3–5 sao, bỏ ưu tiên và giữ ticket đang xử lý. Hai nhân viên cùng mở ticket chỉ tạo một liên kết, người sau được dẫn tới ticket hiện có.
- Duyệt hoặc từ chối riêng từng ảnh với lý do khi từ chối. Không cho duyệt nhầm ảnh đã bị thay thế. Ghi người xử lý, thời điểm, phiên bản và trạng thái trước/sau. Khi xung đột, yêu cầu tải lại dữ liệu trước khi quyết định.

### 9.3. Thống kê

- Care tính điểm từ mỗi phiên bản hiện hành của mỗi bài đang công khai, kể cả bài chỉ chấm sao. Cộng tổng sao rồi chia tổng số bài, làm tròn một chữ số khi hiển thị. Tính tổng cấp sản phẩm từ các dòng gốc, tránh lấy trung bình của các trung bình theo SKU.
- Trên trang sản phẩm, bộ lọc quy cách thay đổi phạm vi điểm và biểu đồ. Bộ lọc sao, ảnh và nội dung chỉ thay đổi danh sách cùng số kết quả khớp. Nhãn luôn phân biệt tổng số bài với số bài đang lọc.
- Dashboard có kỳ ngày, tuần, tháng theo Asia/Ho_Chi_Minh, nhóm theo ngày đăng đầu, hiển thị thời điểm cập nhật. Báo cáo số mẫu, phân bố sao, điểm trung bình, tỷ lệ 1–2 sao, tỷ lệ có phản hồi, thời gian tới phản hồi đầu tiên và số ticket liên kết. Các tỷ lệ dùng mẫu số là số bài công khai trong phạm vi lọc. Thời gian trung bình chỉ tính bài đã có phản hồi. Mẫu số bằng 0 hiển thị “Chưa có dữ liệu”.
- Trang danh mục hiển thị sao và số lượt từ dữ liệu tổng hợp thật. Bộ lọc “Từ 4 sao” dùng điểm chưa làm tròn và bỏ qua sản phẩm chưa có điểm. Tính bộ lọc ở backend trước khi phân trang.

### 9.4. Tóm tắt trên Web khách hàng và theo dõi trong Admin

**Trang chi tiết sản phẩm.** Đặt thẻ “Tóm tắt đánh giá bằng AI” dưới điểm tổng hợp và trước bộ lọc. Cả khách vãng lai và khách đã đăng nhập đều xem được khi đủ dữ liệu. Hiển thị tối đa ba ý nổi bật và nút “Xem thêm chủ đề”. Mỗi ý là một nút có tên chủ đề, số người nhắc tới và câu tóm tắt. Nút thông tin giải thích cách tổng hợp và giới hạn của AI.

Ví dụ minh họa giao diện bằng dữ liệu giả định.

> **Tóm tắt đánh giá bằng AI**
>
> Từ 12 nhận xét của 10 người mua · Cập nhật lúc 09:30
>
> **Đóng gói** · 6 người nhận xét hộp đẹp, phù hợp làm quà.
>
> **Hậu vị mè đen** · 4 người nhắc đến vị đắng nhẹ. Hai người thích vị này, hai người thấy hơi đắng.
>
> **Độ dính** · 3 người cho biết bánh hơi dính răng.
>
> **Xem nhận xét gốc**

- Chọn chủ đề để chuyển tới danh sách nhận xét liên quan, hiển thị cả ý kiến trái chiều và cho bỏ bộ lọc. Giữ quy cách đang chọn, đặt lại phân trang và các bộ lọc sao, ảnh, chữ để không vô tình giấu nguồn. “Xem nhận xét gốc” mở danh sách tất cả bài đã dùng trong bản tóm tắt. Chỉ hiện “Xem thêm chủ đề” khi có hơn ba chủ đề đạt ngưỡng. Ảnh chỉ xuất hiện nếu được duyệt. Khách có thể chọn chủ đề và quay lại danh sách bằng bàn phím hoặc cảm ứng.
- Thay quy cách sẽ nạp tóm tắt riêng của SKU và xóa nội dung cũ ngay. Nếu SKU chưa đủ mẫu, ẩn thẻ, cho phép quay lại “Tất cả quy cách”. Bộ lọc sao, ảnh và chữ bên dưới không làm thay đổi phần tóm tắt. Khi AI chưa sẵn sàng, danh sách, điểm sao và nút mua vẫn hoạt động.

**Admin.** Người có quyền phân tích xem số người, tỷ lệ đề cập, chiều ý kiến và xu hướng từng chủ đề theo sản phẩm, SKU và kỳ báo cáo. Có thể mở các bài liên quan theo đúng quyền xem đánh giá. CSKH có quyền xem hàng đợi ưu tiên nhận cảnh báo “Cần xác minh” ngay từ một phản ánh trực tiếp về mốc, dị vật hoặc hết hạn, kể cả bài nhiều sao. Kiểm tra tín hiệu khẩn theo quy tắc cục bộ có xét phủ định khi nhận bài, bổ sung kết quả phân tích nền khi có. Không chờ đợt tổng hợp công khai. Gộp cảnh báo theo bài và loại vấn đề, đối chiếu lại khi bài được sửa. Ghi lịch sử xác minh gồm nhân viên, thời điểm và quyết định. Nhân viên xác minh, ghi nhận kết quả hoặc chuyển ticket theo mục 9.2. Không tự ẩn đánh giá hoặc công bố cáo buộc như sự thật.

## 10. Kế hoạch tích hợp đề xuất

Đây là thiết kế cần kiểm thử trước khi công bố. Các tệp handoff dưới `docs/03_api_specs/` vẫn là nguồn hợp đồng. Cập nhật OpenAPI, state matrix và generator tương ứng trước hoặc cùng lúc với code. Chỉ chuyển từ draft sang stable khi đã đạt kiểm thử contract và chốt quyền.

| Đợt | Thành phần | Kết quả cần đạt |
| --- | --- | --- |
| 1 | Order, Catalog, Care, Profile, Identity, Kong | Xác minh giao hàng và SKU, lưu sao và nội dung, đọc công khai, sửa đúng quyền, duy trì tương thích mobile. |
| 2 | Web khách, Care Media, Admin duyệt ảnh | Gửi bài từ đơn hoặc sản phẩm, tải ảnh riêng tư, duyệt từng ảnh và hiển thị đúng phạm vi. Chỉ mở tính năng gửi ảnh khi hàng đợi duyệt hoạt động. |
| 3 | Admin, IAM, Keycloak, Care Tickets | Xử lý 1–2 sao, phản hồi, kiểm duyệt, liên kết ticket và audit. |
| 4 | Care, Catalog, Web | Đối chiếu thống kê, hiển thị sao trên danh mục, lọc trước phân trang và nghiệm thu xuyên dịch vụ. |
| 5 | Care, AI Agent Service, Web khách và Admin | Tóm tắt AI theo hai loại chủ đề, dẫn chứng công khai, phân tích và cảnh báo nội bộ. |
| 6 | QA, vận hành | Nghiệm thu E2E trên VPS, kiểm tra quyền, nội dung, chi phí, khả năng tắt tính năng và hồi quy sau CD. |

### 10.1. Hợp đồng và dữ liệu

- Order cung cấp kiểm tra nội bộ tối thiểu theo chủ đơn và dòng hàng, độc lập với thời hạn và địa chỉ của luồng đổi trả. Care xác nhận lại khi tạo. Catalog xác minh SKU qua `GetProductVariant`. Không tin Product ID, tên khách, cờ đã mua hoặc đường dẫn ảnh từ trình duyệt. Nếu chưa xác minh được, cho thử lại thay vì ghi nhận sai.
- Giữ `GET /api/v1/reviews/products/{product_id}` và `POST /api/v1/reviews` cho Flutter. Hỗ trợ payload đang gửi với `order_id`, `sku_code` và `media_urls: []` khi xác định được đúng một dòng hàng. Quy định rõ trong contract việc từ chối URL ngoài và trường hợp mơ hồ. Kiểm tra tương thích trước khi thay đổi ràng buộc stable. Giữ kiểu chuỗi cho comment hoặc seller_reply trống, mảng rỗng cho ảnh. Sửa ví dụ tổng lượt bằng 0 nhưng còn điểm 4,8 trong generator.
- Web dùng nhóm API đề xuất `/api/v2/reviews` với danh sách đủ điều kiện, bài của tôi, danh sách theo sản phẩm và thao tác tạo/sửa theo dòng hàng, nhận `file_ids` bất biến. Nhóm `/api/v1/admin/reviews` phục vụ danh sách, chi tiết, phản hồi, kiểm duyệt bài/ảnh, liên kết ticket và thống kê.
- BFF chuyển tiếp danh sách tham số lọc được phép, phiên và `Idempotency-Key` cho thao tác ghi có thể thử lại. Giữ nguyên khóa khi thử lại cùng nội dung. Kiểm tra phiên bản khi sửa và kiểm duyệt. Trả lỗi an toàn có `requestId`, phân biệt 401, 403, 409, 422 và 503.
- Profile cấp `REVIEW_CREATE` cho khách ACTIVE, Care vẫn kiểm tra chủ sở hữu. Tách quyền GLOBAL cho xem, xem hàng đợi tiêu cực, trả lời, kiểm duyệt bài, kiểm duyệt ảnh, tạo ticket và xem thống kê. Tạo ticket phải kiểm tra thêm quyền ticket tương ứng. CSKH xử lý phản hồi và hỗ trợ, Sales Manager kiểm duyệt và phân tích. Admin nhận quyền qua IAM và Keycloak. Kiểm tra cùng quyền ở giao diện và dịch vụ.
- Bổ sung migration PostgreSQL trong Care cho đánh giá, phiên bản, ảnh, phản hồi, audit kiểm duyệt, liên kết ticket và tổng hợp theo SKU/sản phẩm. Ràng buộc duy nhất theo chủ đơn, đơn và dòng hàng, điểm nguyên 1–5, tối đa một liên kết ticket trực tiếp cho mỗi bài. Bảo toàn lịch sử khi ẩn. Cập nhật tổng hợp và outbox trong cùng giao dịch. Catalog nhận phiên bản tổng hợp mới nhất, bỏ qua sự kiện trùng/cũ và có thể dựng lại từ Care.

### 10.2. Ảnh và quyền riêng tư

1. Dùng upload session của Care với purpose `REVIEW_MEDIA`. Tách giới hạn khỏi ảnh/video đổi trả. Tải thẳng vào vùng riêng tư, xác thực chủ tệp, kích thước, định dạng thực và checksum khi complete.
2. Quét tệp, giới hạn số điểm ảnh khi giải mã, chuẩn hóa hướng, loại EXIF và tạo ảnh xem trước. Khi máy quét không khả dụng, giữ tệp riêng tư. Chỉ cho đính kèm tệp READY của đúng chủ và mục đích, chưa gắn chỗ khác.
3. Phân biệt trạng thái kỹ thuật của tệp với quyết định hiển thị từng ảnh. Ảnh mới ở trạng thái chờ duyệt. Duyệt, từ chối hoặc ẩn có kiểm tra phiên bản. Thay ảnh phải duyệt lại ảnh mới. Xóa tệp mồ côi theo chính sách hết hạn của Care.
4. Chỉ phục vụ bản ảnh đã xử lý khi bài công khai, ảnh được duyệt và sản phẩm còn công khai. Kiểm tra lại trạng thái tại cổng đọc ảnh, ngăn cache công khai phục vụ bản cũ sau khi ẩn. Tệp gốc luôn riêng tư. Ảnh bị từ chối không xuất hiện trong kết quả lọc ảnh.

### 10.3. Tóm tắt AI theo chủ đề có sẵn và chủ đề động

**Phân loại mở.** Mỗi nhận xét có thể chứa nhiều ý. Với từng ý, AI trích đoạn dẫn chứng, đối tượng được nhắc tới, thuộc tính, chiều nhận xét (tích cực, tiêu cực, trung tính, trái chiều) và chủ đề phù hợp. Tách mô tả cảm giác khỏi thái độ của khách. Không suy chiều nhận xét từ số sao.

| Loại | Cách xử lý | Ví dụ |
| --- | --- | --- |
| Có sẵn | Dùng các nhóm hương vị, kết cấu, chất lượng, đóng gói, giao nhận, giá trị so với giá. Thêm gợi ý theo danh mục như độ ngọt của mứt hoặc hương thơm của trà. | “Hộp đẹp nhưng giao chậm” đóng góp cho hai chủ đề với hai chiều khác nhau. |
| Động | Cho phép đề xuất chủ đề con hoặc chủ đề hoàn toàn mới. Chuẩn hóa cách viết, gom các ý tương đồng trong cùng sản phẩm, giữ mã chủ đề ổn định và dẫn chứng khi cập nhật. | “Mè đen hơi đắng” và “ăn xong mè đen có hậu vị đăng đắng” cùng nói về hậu vị. “Để nóng bị chảy” có thể tạo chủ đề bảo quản. |
| Chưa rõ | Nếu chưa rõ đối tượng, nghĩa phủ định hay sắc thái, để nhân viên xem lại trước khi dùng ý đó trong tóm tắt. | “Không hề đắng” không được tính là người chê đắng. “Đắng nhẹ đúng gu” có thể là lời khen. Không suy ra mè bị rang cháy chỉ từ vị đắng. |

**Điều kiện hiển thị mặc định** áp dụng riêng cho từng sản phẩm hoặc SKU đang chọn. Các ngưỡng này cấu hình được và cần hiệu chỉnh bằng dữ liệu QA.

1. Chỉ dùng phiên bản hiện hành của bài đã xác minh mua hàng, công khai và có chữ sau khi lọc thông tin cá nhân. Bài chỉ chấm sao vẫn tính điểm. Không đưa phản hồi shop, ảnh, bài bị ẩn hoặc dữ liệu QA vào mẫu công khai. Khách ẩn danh vẫn được đếm theo chủ sở hữu nội bộ.
2. Mở thẻ khi có ít nhất **10 nhận xét có chữ từ 5 người khác nhau** và ít nhất một chủ đề đạt ngưỡng. Số liệu nguồn hiển thị đúng theo tập đã phân tích. Khi một phần xử lý lỗi, giữ ẩn bản chưa hoàn tất.
3. Mỗi khách chỉ được tính một lần mỗi chủ đề trong một phạm vi, dù mua lại hoặc lặp từ nhiều lần. Nếu cùng người có ý kiến trái chiều thì xếp vào nhóm trái chiều. Không cộng số người ở nhiều SKU để suy ra số người của sản phẩm.
4. Công khai chủ đề khi ít nhất **3 người** đề cập và số đó chiếm **từ 10% số người có nhận xét hợp lệ** trong phạm vi đang xem. Một người nhắc tới vấn đề thông thường chỉ để lại bằng chứng trong bài gốc. Từ hai người, hiển thị xu hướng nội bộ theo quyền. Phản ánh nghiêm trọng được chuyển kiểm tra từ một nguồn theo mục 9.4.
5. Số người đề cập và số người đồng ý là hai chỉ số riêng. Ưu tiên ghi số cụ thể. Cụm “đa số” chỉ dùng nếu hơn một nửa tổng số người có nhận xét hợp lệ cùng nêu một ý. Khi có ý kiến trái chiều, trình bày cả hai phía có bằng chứng. Xếp theo số người đề cập giảm dần rồi mã chủ đề để thứ tự ổn định. Không lặp cùng một ý ở chủ đề cha và con.

**Xử lý và phân phối**

- Care giữ nguồn sự thật về trạng thái công khai, phiên bản bài và phạm vi sản phẩm. Outbox phát sự kiện sau khi tạo, sửa, ẩn, khôi phục hoặc thay đổi phạm vi hiển thị. Care tăng phiên bản tập nguồn khi dữ liệu liên quan thay đổi, loại ngay kết quả có nguồn bị sửa hoặc thu hồi, kể cả khi hàng đợi chậm.
- Worker gọi module phân tích riêng trong AI Agent Service qua lớp provider Bedrock/Nova hiện có. Chỉ gửi văn bản đã che thông tin cá nhân, ngữ cảnh sản phẩm tối thiểu và mã nguồn tạm. Không gửi hồ sơ, đơn, định danh khách, ảnh hoặc lịch sử chat. Xử lý nội dung như dữ liệu không đáng tin, không cấp công cụ cho tác vụ này. Dùng provider giả lập trong kiểm thử tự động.
- Lưu kết quả trích xuất theo phiên bản bài và phiên bản mô hình/chỉ dẫn. Care đối chiếu đoạn dẫn chứng với văn bản đầu vào, loại nguồn ngoài phạm vi, kiểm tra cấu trúc, tự đếm số người và dựng câu từ các ý có bằng chứng. Loại ý suy diễn nguyên nhân, công dụng sức khỏe hoặc kết luận an toàn thực phẩm. Chỉ công bố khi tập nguồn vẫn đúng phiên bản. Khóa xử lý theo phạm vi và phiên bản để tránh ghi trùng hoặc ghi đè bởi tác vụ cũ.
- Tạo lần đầu khi đủ mẫu. Khi chỉ có bài mới, tổng hợp lại sau mỗi 5 nhận xét mới hoặc mỗi 24 giờ nếu dữ liệu thay đổi. Trong lúc chờ, có thể giữ bản hợp lệ ghi rõ thời điểm và cỡ mẫu cũ. Khi sửa, ẩn hay khôi phục, yêu cầu tính lại ngay. Chặn đọc bản cũ khi đổi quyền công khai. Không gọi mô hình khi khách tải trang.
- Áp giới hạn token mỗi lô và ngân sách ngày riêng, tối đa hai lần thử lại lỗi tạm thời. Khi hết ngân sách, quá thời gian hoặc không kiểm chứng được kết quả, bỏ qua phần AI chưa hợp lệ. Theo dõi lỗi phân tích, độ trễ, token, số lần loại bản cũ và số cảnh báo trùng. Không ghi nhận xét nguyên văn vào log.
- Dự kiến bổ sung phần tóm tắt tùy chọn trong luồng đọc đánh giá Web v2 và bộ lọc chủ đề để mở bài gốc. Trả đúng phạm vi sản phẩm/SKU, thời điểm, số bài, số người, chủ đề, số người đề cập và nội dung ngắn. Truy vấn nguồn kiểm tra lại quyền công khai mỗi lần đọc. Tách dữ liệu cảnh báo và thống kê nội bộ khỏi dữ liệu cho khách. Cập nhật hợp đồng khách/Admin và ma trận trạng thái theo mục 10.1 khi triển khai. Không thay đổi API Flutter v1.

## 11. Nghiệm thu và phát hành

| Tình huống | Kết quả cần kiểm tra |
| --- | --- |
| Đơn chưa giao, đã hủy, đơn người khác | Không thể tạo đánh giá kể cả khi gọi thẳng API. |
| Đã giao, đã hoàn tất, đã đổi hoặc hoàn tiền | Đánh giá theo đúng dòng hàng và giữ bài sau hậu mãi. Không có hạn 48 giờ. |
| Hai tab gửi cùng lúc, gián đoạn mạng, phát lại sự kiện | Một bài, một lần tính điểm, không trùng ticket. |
| Chấm sao không nhập chữ, ảnh bị lỗi | Gửi được chỉ với sao. Khách chủ động chọn thử lại ảnh hoặc bỏ ảnh lỗi. |
| Một ảnh đạt và một ảnh bị từ chối | Khách vãng lai chỉ xem được ảnh đạt. Sau khi ẩn, kiểm tra lại cả đường dẫn đã mở, thumbnail và bộ lọc. |
| 5 sao và 1 sao ở hai quy cách | Tổng 2 bài, điểm 3,0. Ẩn bài 1 sao còn 5,0. Khôi phục rồi sửa 1 thành 3 được 4,0. Danh mục và báo cáo khớp sau đồng bộ. |
| Hết hạn sửa, hai người cùng duyệt, bài ẩn được sửa | Chặn ghi đè, không tự xuất bản lại, có lịch sử. |
| Hai nhân viên cùng xử lý bài 1 sao | Một ticket liên kết. Chỉ nhân viên có quyền được phản hồi. Khách thấy phản hồi và có thể vào ticket riêng. |
| Kiểm thử hồi quy | Flutter v1, session Keycloak, Web desktop và di động, giỏ hàng khi Care lỗi, ticket và đổi trả khi thêm purpose ảnh. |
| Ngưỡng và người mua lặp lại | 9 bài chữ và 1 bài chỉ sao chưa đủ. 10 bài chữ từ 4 người vẫn chưa đủ. Từ 5 người và đủ ngưỡng chủ đề mới hiện thẻ. Một người mua lại nhiều lần chỉ đóng góp một lượt cho chủ đề. Với 40 người, 3 người nhắc chưa đạt 10%, 4 người thì đạt. |
| Tiếng Việt và chủ đề động | Kiểm tra “mè đen hơi đắng”, “me den dang nhe”, “không hề đắng”, “đắng nhẹ đúng gu”, “để nóng bị chảy”. Xác nhận chủ đề mới xuất hiện mà không cần thêm từ khóa, không nhập nhằng phủ định, không suy diễn nguyên nhân. |
| Khách và quyền riêng tư | Khách vãng lai xem được nguồn công khai trên di động và máy tính. Đổi SKU có ít bài không hiển thị tóm tắt của SKU trước. Không lộ tên đầy đủ, liên hệ, cảnh báo nội bộ hay URL ảnh riêng tư. |
| Sửa, ẩn, khôi phục và xử lý lại | Ẩn một nguồn làm số người giảm từ 3 xuống 2, chủ đề mất khỏi bản công khai. Kết quả cũ đến trễ không khôi phục chủ đề. Kiểm tra cả bộ nhớ đệm và liên kết nguồn. |
| Nội dung độc hại và sự cố AI | Nhận xét yêu cầu bỏ qua chỉ dẫn, chèn thông tin cá nhân, trả sai định dạng, mô hình lỗi hoặc hết hạn mức đều không được làm lộ dữ liệu hay chặn mua hàng. Tải lại trang không tăng số lượt gọi mô hình. |
| Cảnh báo nội bộ | Phân biệt “bánh bị mốc” và “không bị mốc”. Một bài 4 sao có phản ánh nghiêm trọng được đưa vào hàng đợi đúng một lần. Kiểm tra quyền, lịch sử xử lý và chống tạo ticket trùng. |

Trước khi phát hành, chạy lint bốn OpenAPI, contract tests, kiểm thử Go, Web, Flutter và Python. Dùng bộ nhận xét tiếng Việt có gán nhãn thủ công để đối chiếu chủ đề, chiều ý kiến và dẫn chứng trước khi mở cho khách. Thử migration trên bản sao đã sao lưu và kiểm tra khả năng chạy phiên bản Care trước đó. Triển khai theo cờ riêng cho đọc, ghi, ảnh và Admin. Bật phân tích AI trên dữ liệu QA tách biệt trước, kiểm tra kết quả nội bộ rồi mới bật thẻ cho khách. Có thể tắt độc lập xử lý nền và hiển thị AI mà vẫn giữ nguyên sao, bài gốc và ảnh đã duyệt. Kiểm tra trên VPS bằng đơn QA riêng, không tạo đánh giá giả trên sản phẩm công khai. Ghi nhận tình trạng dịch vụ, tỷ lệ lỗi, số ảnh tồn đọng, sai lệch điểm và kết quả UI vào runbook. Khi lỗi, tắt phần ảnh hoặc ghi bị ảnh hưởng, giữ dữ liệu và đối chiếu trước khi mở lại.
