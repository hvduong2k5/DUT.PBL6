# MS-11 — Runbook vận hành

## Đối soát Order v3 trên VPS

Thư mục `scripts/analytics-order-coverage/` chứa công cụ đối soát cho một môi trường Coolify. Chỉ dùng với nguồn Order v3 đã giữ đầy đủ lịch sử từ đầu, không có dữ liệu nhập ngoài luồng và một nhật ký đã khởi tạo từ offset 0. Xác nhận lại tên container theo môi trường. Tác vụ cần quyền Docker trên máy chủ. Giữ thư mục thực thi chỉ cho root.

1. Đặt `run.sh`, `source.sql` và `reconcile.py` trong `/opt/pbl6/order-coverage`. Chạy `./run.sh` để kiểm tra trong giao dịch rollback. Lưu bản sao bảng xác nhận và con trỏ đang phục vụ trước khi triển khai lần đầu.
2. Kiểm tra bằng chứng Order gồm toàn bộ đơn thuộc cohort, sự kiện đặt đơn, chuỗi xuất bản, trạng thái gửi, phiên bản, thời điểm và mã sự kiện. So khớp từng mốc với nhật ký Analytics, topic và checkpoint của tất cả phân vùng. Dừng khi còn cách biệt hoặc bản ghi bị cách ly. Không suy ra mốc PAID từ trạng thái tiền hiện tại.
3. `./run.sh --apply` xác nhận từng ngày đã đóng trong tối đa 90 ngày, bắt đầu từ tuần khởi tạo nguồn. Các ngày trước lần phát sinh đầu tiên trong tuần khởi tạo chỉ có giá trị 0 khi đã chứng minh toàn bộ vòng đời cohort. Cập nhật đồng thời các ngày, sau đó gọi builder. Kiểm tra các thẻ đơn hàng và thời điểm nguồn tại Dashboard. Nhật ký `proofs.jsonl` chỉ chứa thông tin đối soát tổng hợp.
4. Cài `pbl6-order-coverage.{service,timer}` trong `/etc/systemd/system`, chạy `systemctl daemon-reload` rồi `systemctl enable --now pbl6-order-coverage.timer`. Kiểm tra lịch ba lần mỗi ngày theo giờ Việt Nam. Nếu lỗi, xem trạng thái service, đối chiếu nguồn và chạy lại. Không gia hạn bằng chứng cũ bằng cách sửa thời gian.
5. Dừng lịch bằng `systemctl disable --now pbl6-order-coverage.timer`. Nếu có sai lệch, cô lập generation và áp dụng quy trình khôi phục dưới đây. Không xóa lịch sử xác nhận hoặc sửa trực tiếp số của Dashboard.

## Nhật ký đọc Dashboard

Kiểm tra migration PostgreSQL `005_audit_outbox.sql` của chính image đang chạy. Sao lưu trước khi nâng cấp. API cần SELECT và INSERT trên bảng này, worker cần thêm UPDATE. Nếu không ghi được nhật ký thì API trả 503. Không bỏ qua bước ghi nhật ký.

Trên VPS chưa có worker chuyên trách, đặt `relay.sh` ở cùng thư mục với `run.sh`, cho phép root thực thi. Kiểm tra topic `audit.events.v1` đã tồn tại. Cài `pbl6-analytics-audit.{service,timer}` như trên và bật `pbl6-analytics-audit.timer`. Mỗi lượt chuyển tối đa 10 bản ghi, sau đó chờ 30 giây. Chỉ xác nhận PUBLISHED sau khi Kafka phản hồi thành công. Kiểm tra số bản ghi theo status và tuổi bản ghi PENDING lâu nhất. Điều tra FAILED và backlog tăng liên tục. Khi chuyển sang worker chuyên trách, dừng và vô hiệu hóa timer này. Kafka có thể nhận lại cùng sự kiện nếu tiến trình dừng sau khi gửi nhưng trước khi lưu trạng thái.

## Tín hiệu và xử lý

| Triệu chứng | Kiểm tra | Hành động |
| --- | --- | --- |
| Card stale, lag thấp | `sourceAsOf`, heartbeat/coverage, tuổi generation, trạng thái producer | Xác nhận kỳ/cohort còn dữ liệu. Giữ badge theo chất lượng và báo source owner nếu dữ liệu nguồn đứng. |
| Lag tăng | Lag theo partition, tuổi cursor, lease errors, Kafka/SQL latency | Dừng replay nền nếu tranh tài nguyên. Khôi phục DB/broker rồi resume từ SQL cursor. |
| Quarantine tăng hoặc offset gap | Reason, topic identity, epoch, log range, schema pin | Giữ tọa độ và digest. Xin fixture/correction từ owner, re-drive qua repair pipeline và đối chiếu coverage. |
| Count hoặc drill-down sai | Scope, snapshot ID, version, period, dedup, manifest, parity | Cô lập generation lỗi, chuyển về generation đã kiểm hoặc tắt card. Dựng lại từ source cutoffs đã xác nhận. |
| Query timeout hoặc lỗi ClickHouse | Query p95, memory/time limit, read replica và bảng theo generation | Giảm tải rebuild và ưu tiên query budget. Nếu không có generation hợp lệ, trả 503. |
| Finance/Customer/Inventory unavailable | Source gate, metric approval, scope và permissions | Xác minh với owner. Mở lại sau khi có evidence, đối soát và kiểm quyền. |
| Privacy hoặc quyền sai | Actor, scope, policy version, export/audit IDs | Thu hồi route/quyền/snapshot/export liên quan. Vô hiệu cache; xử lý theo quy trình incident với Identity và Data owner. |

## Dựng lại sau sự cố

1. Tạm dừng builder/promotion lỗi, ghi `snapshotId`, release, pipeline, SQL backup timestamp và cursor vector.
2. Đối chiếu topic identity/log range với cursor sau restore. Nếu dữ liệu nguồn không còn đủ, dùng export có revision hoặc ghi coverage gap cho phạm vi không thể chứng minh.
3. Dựng generation cách ly, so count/digest/card totals với owner và kiểm read visibility. Xác nhận các quarantine liên quan đã được giải quyết trước khi phục hồi trạng thái fresh.
4. Chuyển serving pointer có audit. Kiểm Dashboard và drill-down, rồi mở worker theo [rollout](../05_deployment/analytics_service_deployment.md).

Mục tiêu freshness, thời gian giữ dữ liệu và RTO/RPO cần Data Team và Platform xác nhận ở pilot. Dùng labels theo source/cohort/reason, tránh đưa order ID, customer ID và payload vào metric labels. Log vận hành dùng correlation ID và metadata đã lọc.
