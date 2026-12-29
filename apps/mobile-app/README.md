# DUT.PBL6 Mobile App

Ứng dụng Flutter dành cho khách hàng của DUT.PBL6 / Ô Mạ, bao gồm duyệt sản phẩm, giỏ hàng, thanh toán, đơn hàng, tài khoản, địa chỉ và thông báo.

## Yêu cầu

- Flutter `3.44.9` (stable) và Dart `3.12.2` — phiên bản đã dùng để kiểm tra dự án.
- Android Studio và Android SDK để chạy/build Android.
- Android Emulator hoặc thiết bị Android thật đã bật chế độ gỡ lỗi USB.
- Kiểm tra môi trường bằng:

```bash
flutter doctor
flutter devices
```

Windows không thể build ứng dụng iOS. Muốn build/test iOS cần macOS, Xcode và cấu hình signing phù hợp.

## Vị trí dự án

Từ thư mục gốc repository:

```text
apps/mobile-app
```

- Tên thư mục trên filesystem: `mobile-app`
- Tên package Dart trong `pubspec.yaml`: `mobile_app`

Không đổi import Dart từ `package:mobile_app/...` thành `mobile-app`.

## Cài đặt dependencies

```bash
cd apps/mobile-app
flutter pub get
```

## Chạy ứng dụng

Cách đơn giản nhất (mặc định an toàn về local mock):

```bash
flutter run
```

Nếu không truyền `DATA_SOURCE`, hoặc truyền giá trị không hợp lệ, app tự dùng `mock`. App **không cần backend hoặc Mockoon** để mở và kiểm thử các luồng chính.

Chọn thiết bị cụ thể:

```bash
flutter devices
flutter run -d <device-id>
```

Không hard-code ID thiết bị cá nhân vào source hoặc tài liệu.

## Android Emulator và localhost

Trong Android Emulator, `localhost` trỏ tới chính máy ảo Android, không phải máy Windows đang chạy server. Để truy cập một server trên máy host từ Android Emulator, dùng `10.0.2.2` thay cho `localhost`.

Ví dụ, Prism chạy trên cổng `4010` của máy host sẽ được emulator nhìn thấy tại `http://10.0.2.2:4010`.

Với thiết bị Android thật, `10.0.2.2` không áp dụng; dùng địa chỉ IP LAN của máy chạy server và bảo đảm firewall/network cho phép kết nối.

## Chế độ dữ liệu

Runtime được chọn tập trung bằng ba compile-time define:

- `DATA_SOURCE`: `mock`, `mockoon`, hoặc `backend`. Thiếu/rỗng/không hợp lệ đều fallback về `mock`.
- `APP_ENV`: `mock` (mặc định), `development`, hoặc `production`.
- `API_BASE_URL`: ghi đè base URL nếu giá trị không rỗng.

Các profile không chứa secret nằm trong thư mục `config/`. Chạy local mock:

```bash
flutter run --dart-define-from-file=config/mock.json
```

Chạy Mockoon từ Android Emulator (Mockoon trên Windows tại cổng `4010`):

```bash
flutter run --dart-define-from-file=config/mockoon.json
```

Chạy Mockoon trên web:

```bash
flutter run -d chrome \
  --dart-define-from-file=config/mockoon.json \
  --dart-define=API_BASE_URL=http://localhost:4010
```

Chạy Mockoon từ thiết bị Android thật:

```bash
flutter run \
  --dart-define-from-file=config/mockoon.json \
  --dart-define=API_BASE_URL=http://<WINDOWS_LAN_IP>:4010
```

Chạy với backend thật:

```bash
flutter run \
  --dart-define-from-file=config/backend.json \
  --dart-define=API_BASE_URL=<REAL_API_GATEWAY>
```

Build dùng API thật (gateway production theo `docs/06_operations/mvp_delivery.md`, đăng nhập Keycloak qua Identity):

```bash
flutter build apk --release --dart-define-from-file=config/real-api.json
```

`config/real-api.json` bật `DATA_SOURCE=backend`, `AUTH_MODE=identity` và URL Gateway/Identity. Mock (`config/mock.json`, mặc định khi không truyền define) chỉ dùng cho test và làm UI local.

Chạy với gateway đang triển khai của nhóm:

```bash
flutter run --dart-define-from-file=config/team-gateway.json
```

Ngày 2026-12-23, `api.omama.vn` trong `config/real-api.json` không phân giải được tên miền; gateway và Keycloak đang chạy là hai host trong `config/team-gateway.json`.

#### Bản kiểm thử nội bộ từ CI

Bản kiểm thử nội bộ do CI build: mỗi lần push vào `main` hoặc `release/**`, workflow `.github/workflows/mobile-cd.yml` chạy analyze, test rồi tải lên hai artifact, đều dùng `config/team-gateway.json`. Tên artifact gồm nhánh, SHA ngắn và phiên bản trong `pubspec.yaml`.

- `mobile-android-internal-test-*`: APK ký bằng debug key tạo riêng cho mỗi lần chạy, nên phải gỡ bản cũ trước khi cài bản mới.
- `mobile-ios-unsigned-internal-test-*`: IPA chưa ký, phải ký bằng chứng chỉ Apple của người thử mới cài được lên iPhone.

Cả hai không phải bản phát hành production, TestFlight hay App Store.

#### Tính năng theo contract API thật

Contract công khai chuẩn là `docs/03_api_specs/mvp-customer.openapi.yaml` (xem `packages/contracts/mvp/README.md`); route thật nằm trong `services/api-gateway/config/kong.yml`.

Ba cấu hình `backend.json`, `real-api.json` và `team-gateway.json` bật cùng một bộ tính năng: những gì gateway đã phục vụ thì `true`, phần còn thiếu thì `false`. `test/core/feature_config_test.dart` giữ ba file khớp với danh sách này. `mockoon.json` không bật tính năng nào; `mock.json` không cần cờ vì chế độ mock luôn mở toàn bộ.

Hỗ trợ khách hàng và đổi trả cần `AUTH_MODE=identity`. `backend.json` chưa đặt giá trị này, nên phải truyền thêm các define Identity khi muốn thử hai nhóm đó.

| Tính năng | API thật | Ở chế độ backend |
|---|---|---|
| Danh mục, sản phẩm, tìm kiếm | `/categories`, `/products`, `/products/search`, `/products/{id}`; `/products/variants/{sku}` (catalog có, runbook ghi) | Bật |
| Đăng nhập, tài khoản | Identity `/public/auth/*`, `/users/me`, `/profile`, `/customer/capabilities` | Bật (`AUTH_MODE=identity`) |
| Đổi mật khẩu (`/settings/password`) | Identity `PUT /users/me/password` (cần đăng nhập) | Bật (`AUTH_MODE=identity`) |
| Giỏ, báo giá, đặt đơn, thanh toán, đơn hàng, hủy | `/cart`, `/checkout/quote`, `/checkout`, `/checkout-operations/{id}`, `/orders/*` | Bật |
| Mua hàng không đăng nhập | `/guest-sessions`, cùng các route giỏ và đặt đơn ở trên, `/orders/{id}/guest-payment-access` | Bật |
| Địa chỉ | `/profile/addresses`, `/profile/addresses/{id}/default` | Bật |
| Thông báo | Chưa có contract | Danh sách trống, không dùng dữ liệu mẫu |
| Hỗ trợ khách hàng | Care qua Identity: `/care-api/tickets` (cần đăng nhập) | Bật trong cấu hình (`FEATURE_SUPPORT`) |
| Đổi trả & hậu mãi | Care qua Identity: `/care-returns-api/returns` (cần đăng nhập) | Bật trong cấu hình (`FEATURE_RETURNS`). Chưa có tải ảnh bằng chứng và xác nhận đã nhận hàng đổi |
| Ba màn đổi trả phụ: tạo, chuẩn bị, tra cứu yêu cầu | `/care-returns-api/returns/intakes`, `/returns/orders/{id}/intake-options`, `/returns/orders/{id}/intakes` (cần đăng nhập) | Bật trong cấu hình, xem bảng cờ bên dưới |
| Truy xuất nguồn gốc | `/api/v2/trace/{code}` (công khai) | Bật trong cấu hình (`FEATURE_TRACE`) |
| Gợi ý sản phẩm | `/ai/recommendations`, ảnh lấy từ `/products/{id}` | Bật trong cấu hình (`FEATURE_RECOMMENDATIONS`) |
| Trợ lý Gói Huế | `/ai/shopping/*` (SSE), `/ai/consent` | Bật trong cấu hình (`FEATURE_AI_CHAT`) |
| Bài viết | `/articles`, `/articles/{slug}`, ảnh lấy từ `/media/{fileId}/view-url` (công khai) | Bật trong cấu hình (`FEATURE_ARTICLES`) |
| Ưu đãi | `/promotions/vouchers` (công khai). Chưa có API kiểm tra mã nên app ẩn ô kiểm tra | Bật trong cấu hình (`FEATURE_PROMOTIONS`) |
| Áp mã khi đặt hàng | `voucher_code` trong `POST /checkout/quote` | Hiện ở màn báo giá khi chọn VietQR, xem mục bên dưới |
| Phương thức thanh toán | `payment_method` (`VIETQR`, `COD`) trong `POST /checkout/quote` và `POST /checkout` | Luôn hiện ở màn báo giá, xem mục bên dưới |
| Ví điểm | `/loyalty/points` (cần đăng nhập) | Bật trong cấu hình (`FEATURE_LOYALTY`) |

Tính năng còn tắt vì thiếu backend (ẩn lối vào, link trực tiếp mở màn "Tính năng chưa khả dụng"):

| Tính năng | Backend còn thiếu | Cờ hiện tại |
|---|---|---|
| Đánh giá sản phẩm | `/api/v1/reviews`, `/api/v1/reviews/products/{id}`: có trong contract stable, chưa có route Gateway và chưa service nào xử lý | `FEATURE_REVIEWS=false` |
| Quà biếu doanh nghiệp | `/api/v1/b2b/context`, `/b2b/quote-requests`, `/b2b/quotes/{id}`, `/b2b/quotes/{id}/accept`: có trong contract stable, chưa có route Gateway và chưa service nào xử lý | `FEATURE_B2B=false` |
| Tra cứu đơn khách | `/api/v1/orders/guest-access/challenges` và `/{id}/verify`: Gateway chuyển `/api/v1/orders/*` tới Order nhưng Order chưa có handler | `FEATURE_GUEST_ORDER_LOOKUP=false` |

Ba màn đổi trả phụ dùng cờ tương ứng với web, để hai nền tảng bật/tắt giống nhau. Tắt cờ cha thì cờ con cũng tắt:

| Màn hình mobile | Cờ mobile | Cờ web | Cờ cha |
|---|---|---|---|
| `/after-sales` và các màn con | `FEATURE_RETURNS` | `CARE_RETURNS_ENABLED` | |
| `/after-sales/prepare` | `FEATURE_RETURN_OPTIONS` | `CARE_RETURN_OPTIONS_ENABLED` | `FEATURE_RETURNS` |
| `/after-sales/intakes` | `FEATURE_RETURN_INTAKE_HISTORY` | `CARE_RETURN_INTAKE_HISTORY_ENABLED` | `FEATURE_RETURNS` |
| `/after-sales/create` | `FEATURE_RETURN_CREATE` | `CARE_RETURN_CREATE_ENABLED` và `CARE_RETURN_CREATE_FORM_ENABLED` | hai cờ trên |
| Lựa chọn đổi cùng sản phẩm ở màn tạo | `FEATURE_RETURN_EXCHANGE` | `CARE_SAME_SKU_EXCHANGE_ENABLED` | `FEATURE_RETURN_CREATE` |

Khi backend mở một tính năng, bật bằng define tương ứng (không cần sửa code): `FEATURE_PROMOTIONS`, `FEATURE_LOYALTY`, `FEATURE_RETURNS`, `FEATURE_REVIEWS`, `FEATURE_SUPPORT`, `FEATURE_TRACE`, `FEATURE_B2B`, `FEATURE_GUEST_ORDER_LOOKUP`, `FEATURE_RECOMMENDATIONS`, `FEATURE_AI_CHAT`, `FEATURE_ARTICLES`, `FEATURE_RETURN_OPTIONS`, `FEATURE_RETURN_INTAKE_HISTORY`, `FEATURE_RETURN_CREATE`, `FEATURE_RETURN_EXCHANGE`, ví dụ `--dart-define=FEATURE_SUPPORT=true`. Danh sách nằm ở `lib/core/config/app_features.dart`.

Có thể dùng `--dart-define` trực tiếp thay cho file. `API_BASE_URL` luôn có ưu tiên cao nhất. Nếu không ghi đè, cấu hình mặc định nhận biết platform mà không dùng `dart:io`: Android Emulator dùng `10.0.2.2`; web/desktop dùng `localhost`. Mockoon dùng cổng `4010`, backend development dùng cổng `8000`, và backend production mặc định dùng `https://api.omama.vn`.

Mua hàng không đăng nhập:

- Phiên khách do Order cấp khi thêm sản phẩm đầu tiên, sống tối đa 24 giờ và lưu trong secure storage. App dùng một `ApiClient` riêng cho phiên này, không gửi kèm token tài khoản.
- `/track-order` luôn mở được và liệt kê đơn đã đặt trên máy. Biểu mẫu tra cứu bằng mã đơn và mã xác minh chỉ hiện khi bật `FEATURE_GUEST_ORDER_LOOKUP`, vì Gateway chưa có route này.
- Khi đăng nhập, giỏ khách được gộp vào tài khoản qua `POST /cart` với `guest_token`. Order kết thúc phiên khách sau khi gộp, nên đơn khách cũ không mở được nữa trên app; danh sách vẫn giữ mã đơn.
- Khách chưa hủy được đơn trên app vì Order từ chối thao tác này.

Phương thức thanh toán:

- Màn báo giá có hai lựa chọn: chuyển khoản VietQR (mặc định) và thanh toán khi nhận hàng (COD). Báo giá gắn với phương thức, nên đổi phương thức thì app lấy báo giá mới.
- Đơn COD vào thẳng `CONFIRMED_COD`, không có bước thanh toán. Order chỉ cho hủy đơn đang chờ thanh toán, nên app không hiện nút hủy cho đơn COD.
- Khách vãng lai cần Order bật `GUEST_COD_CHECKOUT_ENABLED` hoặc `GUEST_VIETQR_CHECKOUT_ENABLED` cho từng phương thức. Khi bị từ chối (`GUEST_CHECKOUT_DISABLED`, `COD_NOT_AVAILABLE`), app hiện lý do và để khách chọn cách khác.

Áp mã ưu đãi:

- App chỉ gửi mã; Order và Promotion quyết định mức giảm và tổng tiền. App từ chối báo giá nếu các khoản không khớp tổng hoặc thiếu mã đã gửi.
- Order chỉ nhận mã của tài khoản đã đăng nhập và thanh toán VietQR. Khách vãng lai vẫn gửi mã được nhưng Order trả `INVALID_VOUCHER_INPUT`, app hiện lý do và nút đăng nhập.
- Order phải được cấu hình `ORDER_PROMOTION_GRPC` (xem `services/order-service/.env.example`). Nếu chưa, mọi mã đều nhận `VOUCHER_FEATURE_DISABLED`.
- Mã không tồn tại, hết hạn hoặc chưa đủ giá trị đơn đều nhận chung `VOUCHER_NOT_APPLICABLE`, nên app chỉ hiện được một thông báo chung.

`RepositoryFactory` trong `lib/app/app_dependencies.dart` là điểm duy nhất lựa chọn repository. `mockoon` và `backend` dùng cùng các lớp REST; chỉ URL/môi trường khác nhau.

| Feature | `mock` | `mockoon` / `backend` |
| --- | --- | --- |
| Catalog, Home, Search, Product Detail | `MockCatalogRepository` | `RestCatalogRepository` |
| Cart | `InMemoryCartRepository` | `RestCartRepository` |
| Checkout, Order Confirmation | `MockCheckoutRepository` | `MockCheckoutRepository` |
| Order History, Order Detail/Tracking | `MockOrdersRepository` | `RestOrdersRepository` |
| Addresses | `InMemoryAddressRepository` | `RestAddressRepository` |
| Login/Register/Session | `MockAuthRepository` | `RestAuthRepository` |
| Notifications | `LocalNotificationsRepository` | `LocalNotificationsRepository` |

Checkout vẫn local có chủ ý: model UI hiện chỉ có một chuỗi địa chỉ, chưa đủ các trường địa chỉ có cấu trúc mà OpenAPI bắt buộc. Notifications cũng giữ local vì hợp đồng không có endpoint tương ứng. Không có endpoint nào được tự suy đoán.

## Mockoon / OpenAPI mock

Mockoon không cần thiết cho runtime `mock`. Import hợp đồng OpenAPI vào Mockoon, chạy server host tại `http://localhost:4010`, rồi dùng các lệnh `mockoon` ở trên.

Nếu muốn dùng Prism thay thế, có thể khởi động thủ công:

```bash
npx --yes @stoplight/prism-cli mock <path-to-openapi_d2c.yaml> -p 4010
```

Sau đó dùng profile `mockoon` với URL thích hợp cho platform. Không đặt đường dẫn tuyệt đối riêng của máy cá nhân vào cấu hình dự án.

Dữ liệu local/in-memory sẽ trở về trạng thái ban đầu khi app/process khởi động lại. Authentication trong mode `mock` không gọi API và không khôi phục session từ secure storage.

## Kiểm thử và chất lượng

Chạy test:

```bash
flutter test
```

Baseline gần nhất: **32/32 test pass**.

Phân tích tĩnh:

```bash
flutter analyze
```

Định dạng:

```bash
dart format .
```

Hai bản APK release cài song song được trên cùng một máy (khác mã ứng dụng và tên hiển thị):

```powershell
# "Gói Huế": gọi gateway thật của nhóm
flutter build apk --release --target-platform android-arm64 --dart-define-from-file=config/team-gateway.json

# "Gói Huế (mẫu)": dữ liệu mẫu, không cần server
flutter build apk --release --target-platform android-arm64 --dart-define-from-file=config/mock.json -P sampleBuild=true
```

Build APK debug:

```bash
flutter build apk --debug
```

APK được tạo tại:

```text
build/app/outputs/flutter-apk/app-debug.apk
```

## Checklist kiểm thử thủ công

- [ ] Home tải đúng và không overflow.
- [ ] Catalog, lọc danh mục và tìm kiếm.
- [ ] Product Detail, tăng/giảm số lượng và thêm vào giỏ.
- [ ] Thêm sản phẩm, đổi số lượng và xóa sản phẩm trong Cart.
- [ ] Empty Cart không hiển thị badge/tổng tiền/CTA thanh toán.
- [ ] Checkout validation, lựa chọn thanh toán và chống submit lặp.
- [ ] Đặt hàng và Order Confirmation.
- [ ] Order History, lọc trạng thái và empty state.
- [ ] Order Detail/Tracking timeline.
- [ ] Guest Account và điều hướng tới Login/Register.
- [ ] Login/Register: validation, loading, lỗi và đăng xuất.
- [ ] Address: thêm, sửa, xóa và đặt mặc định.
- [ ] Notifications và empty state nếu dùng repository rỗng.
- [ ] Loading, empty và error states khi có thể tái hiện.
- [ ] Offline/network behavior khi REST được nối vào runtime.
- [ ] Back navigation và Bottom Navigation.
- [ ] UI không overflow trên viewport rộng khoảng 390 px.

## Giới hạn hiện tại

- Runtime mặc định là `mock`; chọn `mockoon` hoặc `backend` sẽ chuyển các feature có hợp đồng sang REST qua `RepositoryFactory`.
- Checkout vẫn dùng local mock ở mọi mode vì model UI hiện chưa biểu diễn đầy đủ địa chỉ có cấu trúc bắt buộc bởi OpenAPI. Profile/account chưa có repository riêng để nối REST.
- Hợp đồng backend hiện không định nghĩa notifications endpoint, nên notifications cố ý dùng local repository; không tự bịa API.
- `ConnectivityCubit` và `AppOfflineBanner` đã tồn tại nhưng chưa được cung cấp/nối vào app shell; offline UX end-to-end chưa hoàn chỉnh.
- `TokenStore` dùng secure storage và REST Auth có lưu/xóa token, nhưng mock auth mặc định không persist/restore session. Automatic refresh-token retry khi gặp `401` chưa được triển khai.
- Ảnh sản phẩm hiện dùng icon placeholder; logo, ảnh sản phẩm và font Be Vietnam Pro/Noto Serif được duyệt chưa được bundle.
- Độ khớp pixel tuyệt đối với Figma vẫn cần kiểm tra trên thiết bị thật/emulator.

## Kiến trúc

Luồng chính:

```text
Widget
  → Cubit
  → Repository
  → RemoteDataSource (khi có)
  → Dio / ApiClient
```

`go_router` quản lý điều hướng; `flutter_bloc` quản lý state; Dio, error mapping, token storage, money units/nanos và theme/shared widgets nằm trong `lib/core`.
## Tích hợp MVP backend

Bật `DATA_SOURCE=backend` và `AUTH_MODE=identity` để dùng giỏ/báo giá/operation/đơn MVP thật. Xem [runbook và cấu hình](../../docs/06_operations/mvp_delivery.md). `flutter test` kiểm hồi quy; bài `test/live_mvp_contract_test.dart` chỉ chạy khi fixture cấp `MVP_LIVE_CONFIG`, không chứa tài khoản hay token trong Git.
