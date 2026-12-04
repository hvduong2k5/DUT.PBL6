# MS-14 · Đồng bộ KPI từ file export định kỳ

Pilot dùng export theo ngày của một tài khoản quảng cáo. Job phía nguồn tạo CSV UTF-8 với bốn cột campaign_id,date,impressions,clicks và metadata batch gồm timezone, phiên bản export và tài khoản. Phiên bản export phải tăng khi nguồn đính chính. Dùng timezone đúng như execution. Khi hai timezone khác nhau, yêu cầu nguồn xuất lại theo đúng timezone vì dữ liệu ngày không đủ để đổi ranh giới ngày.

Script normalize_kpi_export.py lọc campaign được chọn, tạo key theo nguồn, tài khoản và campaign ngoài, rồi xuất định dạng CSV mà MS-14 đang nhận. Script giữ tổng tuyệt đối của ngày, phát hiện ngày trùng trong campaign, chặn số không hợp lệ và chia đầu vào theo lô tối đa 31 ngày bằng cách yêu cầu job nguồn cấp file theo kỳ. Job có thể gọi script bằng lịch riêng và chuyển kết quả vào PUT metrics/csv qua Kong. Mỗi lô giữ nguyên version và bytes khi retry. Lần nhập thử đầu tiên do operator xác nhận execution đích. Lần chạy sau kiểm GET metrics/source để xác nhận mapping trước khi ghi.

Runner dùng danh tính IAM có quyền theo DEPARTMENT. Môi trường triển khai quản lý lịch chạy. Runner ghi mã batch và trạng thái theo từng execution, giữ checkpoint sau khi được 200, retry lỗi mạng/503 với backoff, và ghi nhận lỗi 409/422 để đối soát. Chạy lại file đã thành công dùng cùng source_version. Phiên bản thay thế phải do nguồn công bố. Khi xử lý nhiều bản export, runner chạy theo thứ tự version của từng execution. Tải export qua API provider và thông tin xác thực của tài khoản sẽ được triển khai khi có nguồn thật.

Ví dụ chạy cho export đã chuẩn hóa từ tài khoản demo. Trên Windows, dùng Python có dữ liệu timezone IANA và ghi stdout ra file bằng PowerShell 7.

```powershell
python services/marketing-service/scripts/normalize_kpi_export.py export.csv --source ads --account demo --campaign spring --version 2 --export-timezone Asia/Ho_Chi_Minh --execution-timezone Asia/Ho_Chi_Minh > ms14-kpi.csv
```

Chỉ gửi file sang API sau khi script thoát với mã 0.

## Chạy một lô qua Kong

Runner sync_kpi_export.py dùng bearer staff do môi trường cấp qua MARKETING_KPI_BEARER_TOKEN. Cần cả MARKETING_KPI_VIEW để kiểm nguồn và MARKETING_CHANNEL_MANAGE để nhập, theo scope execution. Token dùng trong bộ nhớ. Runner dùng route bearer của Marketing qua Kong, chỉ chấp nhận HTTPS hoặc HTTP loopback và từ chối redirect. Runner yêu cầu operator đã tạo mapping CSV đúng trước lần chạy định kỳ đầu tiên.

```powershell
python services/marketing-service/scripts/sync_kpi_export.py ms14-kpi.csv --gateway http://127.0.0.1:8000 --checkpoint kpi-sync.sqlite --campaign <uuid> --revision <uuid> --execution <uuid>
```

Runner giữ nguyên bytes trong tối đa ba lần thử khi gặp lỗi kết nối hoặc HTTP 502/503/504. Các lỗi còn lại trả mã thoát 2 với status và mã lỗi an toàn. Runner lưu checkpoint SQLite theo origin, Campaign, revision, execution và phiên bản export. Chỉ lưu IMPORTED khi HTTP 200 trả đúng các snapshot đã gửi. Replay cùng version và SHA-256 trả ALREADY_IMPORTED. Cùng version khác bytes và version cũ chưa nhập đều bị chặn. Lỗi mapping, lỗi 409/422 và lỗi mạng hết lượt retry lưu FAILED để chạy lại đúng lô hoặc đối soát. Export sửa bytes phải dùng version mới. Scheduler bên ngoài cấp token mới và cung cấp file theo thứ tự version. API provider thật và lịch triển khai do môi trường cấu hình.

Giữ file checkpoint trên ổ cục bộ bền vững, ngoài thư mục Git, và dùng cùng đường dẫn qua mọi lần chạy cho cùng gateway. SQLite cấp một khóa ghi cho mỗi file trong lúc gọi API, vì vậy scheduler chạy một runner tại một thời điểm trên mỗi checkpoint. Nếu process dừng sau khi Kong đã ghi nhưng trước khi SQLite commit, chạy lại đúng file. Marketing API sẽ trả snapshot hiện tại mà không ghi trùng. Các lần chạy FAILED không làm tăng version đã nhập thành công.

Ca nghiệm thu cho Muse gồm lô đầu thành công, replay không gọi lại PUT, cùng version khác bytes, file cũ đến muộn, lỗi mapping được lưu FAILED, lỗi 503 thử lại cùng bytes, và mô phỏng dừng sau khi server ghi nhưng trước khi lưu checkpoint. Kiểm tra SQLite và số version trong PostgreSQL test ở từng ca.

## Chạy định kỳ từ thư mục export

Dùng một thư mục riêng cho mỗi execution. Chuẩn hóa file nguồn trước khi đưa vào thư mục. Ghi ra file tạm có đuôi `.tmp`, rồi đổi tên sang `.csv` trong cùng thư mục khi đã ghi xong. Runner đọc các file CSV đã công bố, sắp xếp theo version trong nội dung và in một dòng JSON cho mỗi lô. Thư mục rỗng chạy thành công mà không gọi API. Runner giữ nguyên file để đối soát.

```powershell
python services/marketing-service/scripts/sync_kpi_export.py --inbox kpi-inbox --gateway http://127.0.0.1:8000 --checkpoint kpi-sync.sqlite --campaign <uuid> --revision <uuid> --execution <uuid>
```

Cấu hình trình lập lịch chạy lệnh trên với token staff còn hạn trong biến môi trường và giữ cùng checkpoint. Runner dừng tại lỗi đầu tiên để các phiên bản sau chưa vượt qua lô lỗi. Sau khi xử lý lỗi, chạy lại cùng thư mục. Lô đã thành công sẽ được bỏ qua theo checkpoint. Thư mục chứa nhiều key hoặc hai nội dung khác nhau cho cùng version bị từ chối trước khi gọi API.

## Tự lấy số liệu từ API nguồn giả lập

Chạy mock_kpi_source.py với file snapshot JSON. Mock chỉ lắng nghe loopback và đọc lại file ở mỗi GET /kpi. Có thể thay file bằng thao tác đổi tên nguyên tử để mô phỏng nguồn công bố bản đính chính. Xem [contract nguồn giả lập](../../../03_api_specs/marketing-kpi-source-simulator.openapi.yaml).

```powershell
python services/marketing-service/scripts/mock_kpi_source.py snapshot.json --port 58090
```

Runner đọc ngay khi khởi động và đợi số giây cấu hình giữa các lượt. Khi triển khai bằng scheduler bên ngoài để mỗi lượt nhận token mới, chạy lệnh một lần với cùng SQLite checkpoint và bỏ tùy chọn poll-seconds.

```powershell
python services/marketing-service/scripts/sync_kpi_export.py --source-api http://127.0.0.1:58090/kpi --execution-timezone Asia/Ho_Chi_Minh --poll-seconds 60 --gateway http://127.0.0.1:8000 --checkpoint kpi-sync.sqlite --campaign <uuid> --revision <uuid> --execution <uuid>
```

Người vận hành bind externalExecutionKey vào execution trước qua lần nhập CSV đầu tiên. Runner kiểm timezone, sắp dòng theo ngày để tạo CSV nhất quán và dùng lại API nhập cùng checkpoint. Phiên bản đã nhập có cùng nội dung trả ALREADY_IMPORTED. Nếu nội dung thay đổi, nguồn phải tăng sourceVersion. Polling tiếp tục sau lỗi và thử lại ở chu kỳ tiếp theo. Token staff do môi trường cấp chỉ dùng cho API Marketing, còn API nguồn giả lập nhận GET công khai trên loopback.

### Nghiệm thu API nguồn giả lập ngày 2026-12-04

Chạy mock GET /kpi, runner poll mỗi giây, Marketing và PostgreSQL thật trên môi trường cô lập với Identity fixture. Runner gọi trực tiếp API REST Marketing. Dùng lịch sử execution test cho ngày đã khép lại và import v1 qua API để bind source key. Sau đó giữ nguyên tiến trình runner và chỉ thay file nguồn.

| Tình huống | Báo cáo và snapshot |
| --- | --- |
| Nguồn trả v2 với 80 click | Báo cáo 80% mục tiêu. PostgreSQL có một snapshot v2. |
| Runner tự poll lại cùng v2 | ALREADY_IMPORTED. Snapshot v2 vẫn chỉ có một dòng. |
| Nguồn đổi nội dung v2 hoặc trả sai timezone | Runner từ chối, KPI giữ 80%. |
| Nguồn công bố bản đính chính v3 với 110 click | Báo cáo cập nhật thành 110%. Snapshot mới nhất là v3. |
| Chạy lại v3 với SQLite mới để gửi lại qua REST | Marketing trả thành công và PostgreSQL vẫn chỉ có một snapshot v3. |

PostgreSQL cuối lượt giữ đúng một dòng cho mỗi version v1, v2 và v3. SQLite của runner dài hạn ghi IMPORTED cho v2 và v3. Redocly lint contract mock đạt, với cảnh báo thiếu khai báo license.
