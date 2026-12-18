# N1 acceptance evidence

Ngày chạy: 2026-12-18 (Asia/Saigon). Branch `codex/notification-service`.
Môi trường: Windows, Go 1.27.1 windows/amd64; PostgreSQL 16 sẵn có trên
`127.0.0.1:5432`. Mọi database dùng để test đều là database tạm và đã bị xóa sau
khi chạy; không có credential nào được ghi vào tài liệu này.

## T1 — môi trường kiểm thử

- [x] Dùng PostgreSQL disposable thay cho Docker: tạo database riêng
  `notification_acceptance_<random>`, chạy migration rồi xóa database đó.
- [x] Không sửa Docker/WSL của máy, không dùng volume hay stack khác.
- [x] Không dùng port `15417`; PostgreSQL hiện có được dùng với schema/database riêng.
- [x] Password truyền qua environment khi chạy, không đưa vào Markdown/Git/log.
- [x] Test integration tự tạo schema random `notification_test_<random>` và chỉ
  xóa schema do nó tạo.

## T2 — test PostgreSQL đã viết

Lệnh (credential lấy từ environment, không ghi lại):

```powershell
$env:NOTIFICATION_TEST_DATABASE_URL = 'postgres://<user>:<password>@127.0.0.1:5432/<disposable-db>?sslmode=disable'
$env:NOTIFICATION_REQUIRE_INTEGRATION = '1'
go test -count=1 -v ./tests/integration
```

Kết quả: `TestPostgresIntake` **PASS**, bao phủ các trường hợp trong
[TESTING_TASKS](../TESTING_TASKS.md) T2:

- [x] Migration trên schema mới, chạy lại không thay đổi dữ liệu.
- [x] 50 request đồng thời cùng key/body chỉ tạo một request và một original.
- [x] Key khác nhưng cùng business intent trả request cũ.
- [x] Cùng key với context thay đổi, hoặc key mới cùng intent nhưng fingerprint
  khác, đều trả conflict.
- [x] Producer khác nhận not found.
- [x] Chỉ một request và một audit obligation sau các request trùng.
- [x] Lỗi audit làm rollback toàn bộ intake.
- [x] Sửa checksum migration bị từ chối.
- [x] Cleanup chỉ xóa schema do test tạo.

## T3 — nghiệm thu runtime

Binary thật được build và chạy trên database tạm, sau đó khởi động lại:

- [x] `notification -migrate` rồi chạy binary; `/health/ready` trả 200.
- [x] POST intake trả 202 `WAITING_CONTEXT`; GET đúng request đã persisted.
- [x] Restart process, retry cùng `Idempotency-Key`: cùng request ID,
  `duplicate=true`, không tạo request mới.
- [x] POST thiếu Authorization trả 401.
- [x] `/metrics` không chứa token, context payload, idempotency key hay request ID
  trong label.
- [ ] DB outage/recovery: **NOT RUN** vì PostgreSQL đang là hạ tầng dùng chung,
  không được dừng để test; chưa có harness bật/tắt riêng connection của database tạm.
- [ ] Fault injection cho commit outcome không rõ: **NOT RUN**; cần thêm điểm inject
  ở tầng transaction.
- [ ] Graceful shutdown khi đang có request: **NOT RUN** trên Windows vì khó gửi
  Ctrl+C/Ctrl+Break từ PowerShell; code dùng `signal.NotifyContext` + `srv.Shutdown`.

## Static checks

- `go test -race -count=1 ./...`: PASS (integration được chạy riêng như trên).
- `go vet ./...`, `go build ./...`: PASS.
- `gofmt -l`: sạch sau khi chuẩn hóa LF.
- `python scripts/verify-contracts.py`: PASS với `jsonschema 4.26.0`.

## Kết luận

N1 có **DB acceptance PASS** và runtime intake/restart/idempotency PASS. Ba mục
runtime còn lại (outage, fault injection, graceful shutdown) vẫn NOT RUN; N1 chỉ
được đánh dấu ACCEPTED khi các mục đó có evidence hoặc được owner chấp nhận là
ngoài scope.
