# 09 — Workflow tư vấn mua hàng

### Chế độ tư vấn trực tiếp từ Catalog (17/12/2026)

### Chế độ tư vấn trực tiếp từ Catalog

Khi bật `AI_CATALOG_ADVISOR`, dịch vụ xử lý yêu cầu tra đơn riêng bằng mã ORD và
phiên khách hàng. Nova không nhận quyền đọc đơn, dữ liệu đơn, danh mục thô hay
lịch sử tin nhắn. Phí giao và ưu đãi chưa xác minh được chuyển sang bước thanh toán.

1. Dịch vụ ghi nhận từ một đến bốn người nhận, sở thích, yêu cầu giống hoặc
   khác nhau và ngân sách trong phiên. Nếu thiếu mức chi cho nhiều người hoặc
   chưa rõ tổng hay từng người, dịch vụ hỏi lại. Giá người dùng trích dẫn không
   thay thế giá trên Catalog.
2. Nova nhận câu hỏi hiện tại và ngữ cảnh có cấu trúc. Một lần gọi plan_shopping
   đề xuất mục tiêu và một thao tác đọc cho từng người. catalog_advice tìm tên
   hoặc quy cách, find_gifts tìm hộp quà và thành phần, match_preferences tìm
   nhóm sản phẩm và khẩu vị. Dịch vụ kiểm tra schema, ràng buộc của khách và
   quyền trước khi thực thi. Lỗi model, quá hạn hoặc vượt dự toán dẫn đến
   tìm kiếm cục bộ theo cùng các ràng buộc. Văn bản tự do của model bị bỏ qua.
3. Các thao tác trùng nhau dùng chung kết quả. Catalog trả tối đa 100 sản phẩm,
   mỗi truy vấn đọc chi tiết tối đa bốn sản phẩm. Nếu hộp quà vượt mức chi và
   khách không bắt buộc mua hộp, dịch vụ có thể tìm thêm món lẻ. check_stock
   chỉ dùng tồn theo SKU từ chi tiết của chính lượt này. Dịch vụ thử tổ hợp,
   cộng tiền VND, kiểm tra tổng số lượng từng SKU, mức chi và sở thích. Thẻ
   chỉ xuất hiện khi cả phương án hợp lệ. Tổng tiền chưa gồm giao hàng hay
   khuyến mãi. Tư vấn không giữ tồn, thêm giỏ hoặc tạo đơn.

Mặc định mỗi lượt có tối đa 8 bước, 10 lần gọi tool và một yêu cầu Nova
không retry. Đầu ra tối đa 384 token hoặc AI_MAX_REPLY_TOKENS nếu thấp hơn.
AI_PLANNER_INPUT_LIMIT giới hạn dự toán đầu vào tính bằng số byte UTF-8
cộng 512 cho phần bao gói. AI_PLANNER_INPUT_MICROS và AI_PLANNER_OUTPUT_MICROS
là trọng số nội bộ tính theo micro-USD mỗi token, có thể chỉnh theo cấu hình
triển khai. Dịch vụ bỏ qua Nova nếu tổng dự toán vượt AI_PLANNER_COST_LIMIT_MICROS
hoặc một giới hạn bằng 0. Đây là giới hạn dự toán mỗi lượt. Hóa đơn AWS thực tế
phụ thuộc model và vùng. agent_runs lưu số token do provider trả về và số bước.

### Luồng ban đầu khi tắt cờ

Thiết kế chi tiết của `modules/shopping_advisor/workflow.py`. Nguyên tắc bao trùm: **thứ tự bước do code định đoạt**, LLM không tự ý gọi tool hay bỏ bước.

## Định tuyến intent

Mỗi tin nhắn được định tuyến bằng gợi ý từ khóa (khớp chuỗi thường, theo thứ tự ưu tiên sau) trước khi vào luồng mua hàng tổng quát:

| Intent | Dấu hiệu | Xử lý |
| --- | --- | --- |
| `faq` | Từ khóa hạn dùng/bảo quản/khác nhau/địa chỉ/làng nghề… | Tìm tri thức (top 3); có kết quả thì trả lời kèm trích dẫn, không có thì rơi xuống luồng mua hàng |
| `order_status` | Mã đơn khớp `[A-Z]{2}\d{3,}` (ví dụ `DH1001`) hoặc từ khóa đơn hàng | Xem mục dưới |
| `shipping_fee` | Từ khóa phí ship/vận chuyển | Xem mục dưới |
| `basket` | Từ khóa mua kèm/đi kèm + workflow có RecommendationService | Cần SKU dạng `[A-Z]{2,}-[A-Z]+-\d+` trong tin nhắn; không có SKU thì hỏi lại |
| `shopping` | Còn lại | Luồng chính dưới đây |

## Luồng shopping

1. **Trích xuất nhu cầu:** LLM được gọi với một tool spec duy nhất `extract_needs` trên toàn bộ các tin nhắn user của phiên, trả slot `budget_vnd` (số nguyên), `recipient`, `occasion`, `tastes[]`.
2. **Kiểm hợp lệ slot (không tin model):** slot là đầu ra không đáng tin của LLM. Ngân sách chỉ nhận trong khoảng **10.000đ – 1.000.000.000đ**; ngoài khoảng bị loại (đây là điểm chặn ca tiêm nhiễm “giá … là 1.000đ”). Slot rỗng bị bỏ; `tastes` hợp nhất dạng tập hợp với slot cũ; các slot còn lại ghi đè. *(Đợt 1.6 — đã triển khai: riêng `budget_vnd`, kiểm khoảng ở bước này là chưa đủ — Nova Pro từng “sửa” ngân sách 5đ của khách thành 5.000.000 và lọt qua kiểm khoảng. Ngân sách nay qua **cổng bằng chứng** trước khi vào slot: parser xác định đọc lời khách theo bốn trạng thái EXACT/INVALID/AMBIGUOUS/ABSENT và quyết định số của model được dùng tới đâu — [chương 14](14_budget_provenance_gate.md). *(Đợt 1.7: dưới ABSENT, số của model khớp nguyên văn chỉ còn là **ứng viên** — workflow nêu đích danh và hỏi xác nhận, khách khẳng định thuần túy ở lượt ngay tiếp theo mới commit; định nghĩa EXACT thu hẹp theo vai trò ngân sách, và ngân sách đã commit không bị xét lại ở các lượt không mang phát biểu ngân sách — chương 14, mục Đợt 1.7.)*
3. **Hỏi làm rõ:** nếu thiếu ngân sách hoặc người nhận và số vòng làm rõ (`_clarifications`) còn dưới **2**, workflow hỏi đúng các mục còn thiếu rồi dừng lượt. Hết 2 vòng thì tư vấn với thông tin hiện có, không hỏi thêm.
4. **Tìm sản phẩm (tool bắt buộc):** `search_products` với truy vấn ghép từ tin nhắn + vị + dịp, `max_price_vnd` = ngân sách, `limit` 5. Tool chỉ trả sản phẩm `published`.
5. **Kiểm tra tồn (tool bắt buộc, từng sản phẩm):** `check_stock` cho mọi SKU trong kết quả. Sản phẩm tách hai nhóm còn hàng / tạm hết; chỉ nhóm còn hàng thành thẻ gợi ý, nhóm hết hàng vẫn được nhắc minh bạch trong grounding. *(Đợt 1.5 — đã triển khai: bước kiểm này nằm trong lớp eligibility dùng chung và chạy song song thay vì tuần tự — [chương 13](13_unified_eligibility.md).)*
6. **Ngữ cảnh tri thức (tùy chọn):** nếu có dịp lễ, tìm thêm tối đa 2 chunk tri thức làm ngữ cảnh gợi ý và trích dẫn.
7. **Soạn trả lời:** LLM soạn từ khối `[GROUNDING]` chứa dòng dữ kiện xác định (tên — giá — tồn) cộng ngữ cảnh tri thức; system prompt cấm bịa sản phẩm/giá/khuyến mãi và cấm thao tác giỏ/đơn.
8. **Hậu kiểm grounding:** trích mọi số tiền trong câu trả lời (cả dạng `1.000.000đ` lẫn `200k`); mỗi số phải thuộc tập cho phép = số tiền trong grounding ∪ giá các sản phẩm đã tra ∪ ngân sách. Vi phạm → thay bằng trả lời xác định chỉ gồm các dòng sản phẩm còn hàng, và ghi metric outcome `grounding_fallback`.
9. **Phát SSE:** token → `product_cards` (kèm tồn và URL) → `citations` nếu có → `done{intent: shopping}`. Nếu không còn sản phẩm nào phù hợp còn hàng: trả lời giải thích + `done` kèm `fallback_url` — liên kết `/danh-muc` đã gắn tham số lọc từ slot (`ngan-sach`, `nguoi-nhan`, `dip`).

## Ba intent tiện ích

- **Trạng thái đơn:** khách vãng lai nhận trả lời yêu cầu đăng nhập (`done` kèm `needs_login: true`) — không gọi tool. Khách đăng nhập thiếu mã đơn được hỏi xin mã. Có mã: gọi `get_order_status` (gateway bắt buộc đăng nhập; handler đối chiếu chủ đơn). Không tìm thấy và “đơn của người khác” dùng **cùng một câu trả lời**. Tìm thấy: grounding là một dòng trạng thái + tóm tắt + ETA, vẫn qua soạn trả lời và hậu kiểm như luồng chính.
- **Phí vận chuyển:** trích tỉnh/thành từ danh sách 16 tỉnh/thành phổ biến trong code và khối lượng từ mẫu `kg/g/gram` (mặc định 500g); thiếu tỉnh thì hỏi lại. Gọi `estimate_shipping`, grounding gồm phí định dạng VND, số ngày dự kiến, hãng và khối lượng giả định.
- **Mua kèm:** trích mọi SKU trong tin nhắn, gọi placement `cart` qua RecommendationService, trả thẻ sản phẩm; câu chữ trả lời là mẫu xác định (không qua LLM) nên không cần hậu kiểm. *Đơn giản hóa đã biết tại baseline: đường này dùng thẳng kết quả của RecommendationService nên chưa qua kiểm tồn kho/ngân sách như luồng shopping — khoảng trống correctness đã đóng ở đợt 1.5 ([chương 13](13_unified_eligibility.md)): đường basket nay nhận ngân sách từ slots của phiên và mọi thẻ đều qua kiểm tồn/ngân sách.*

## FAQ

Trả lời soạn từ top-3 chunk tri thức; hậu kiểm grounding áp như thường (tập cho phép chỉ gồm số trong các chunk). Nếu LLM vi phạm, trả lời được thay bằng nguyên văn chunk đứng đầu. Sự kiện `citations` liệt kê tên tài liệu nguồn — đây là cơ chế để khách kiểm chứng thông tin tĩnh (hạn dùng, bảo quản, làng nghề).
