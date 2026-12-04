# MS-14 · Khởi chạy chiến dịch theo lịch bằng kênh giả lập

Trên dev tại e4cf34d3, Notification mới có thư mục khung. Marketing hỗ trợ chế độ SIMULATED để vận hành thử luồng tự chạy với biên nhận trong PostgreSQL.

1. Bật `MARKETING_SIMULATED_DISPATCH_ENABLED=true` trên Marketing. Worker kiểm tra lịch mỗi 1.000 ms theo mặc định. Môi trường test có thể đổi bằng `MARKETING_SIMULATED_DISPATCH_POLL_MS`.
2. Duyệt revision, rồi gọi `POST /api/v1/admin/marketing/campaigns/{campaignId}/revisions/{revisionId}/executions` với `channel`, `expectedVersion`, `dispatchMode: SIMULATED` và Idempotency-Key. Dùng quyền MARKETING_EXECUTION_MANAGE đúng scope. Chế độ mặc định là MANUAL.
3. Worker dùng đồng hồ PostgreSQL, khóa Campaign và kiểm lại revision hiện hành, approval và trạng thái thu hồi. Từ lúc bắt đầu kỳ, worker gửi đến kênh giả lập và chỉ ghi ACTIVE khi có biên nhận. Biên nhận giả lập dùng execution ID làm khóa duy nhất và được commit riêng, nên worker thử lại cùng thao tác sau mất phản hồi mà chỉ có một lần gửi.
4. Execution chưa gửi khi đã hết kỳ chuyển CANCELLED. Nếu biên nhận đã ghi trước khi hết kỳ, worker khôi phục lịch sử thực thi mà không gửi lại. Thu hồi trước khi có biên nhận hủy execution. Thu hồi sau khi có biên nhận đưa execution cần xử lý về STOP_PENDING theo luồng hiện có. Các action sau ACTIVE vẫn dùng quy trình vận hành của Marketing.
5. GET executions và GET history cho biết chế độ, trạng thái và bằng chứng `simulated:<executionId>`. Lịch sử tự động dùng actor hệ thống `00000000-0000-4000-8000-000000000014`. Chế độ này chỉ tạo biên nhận test trong PostgreSQL.

## Kiểm chứng ngày 2026-12-04

Bộ test Spring MVC với PostgreSQL thật gọi API schedule. Revision chưa duyệt trả 409. Sau khi duyệt, API trả SCHEDULED, chưa có biên nhận và action START thủ công trả 409 đối với execution SIMULATED đang chờ.

Scheduler thực chạy và tạo biên nhận sau giờ bắt đầu 66 ms trong lượt test này. Test giả lập mất phản hồi sau khi biên nhận đã commit. Worker gọi đúng hai lần cùng execution ID. PostgreSQL vẫn có một biên nhận, API trả ACTIVE version 2, và lịch sử chỉ có một lần SCHEDULED → ACTIVE. Bộ test Marketing và Redocly lint Admin draft đều đạt.
