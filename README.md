# HỆ SINH THÁI THƯƠNG MẠI ĐIỆN TỬ ĐA KÊNH & HỖ TRỢ QUYẾT ĐỊNH CHIẾN LƯỢC CHO NÔNG ĐẶC SẢN OCOP HUẾ (MÈ XỬNG O MẠ)

> **MVP contracts:** [hướng dẫn chung](packages/contracts/mvp/README.md) · [owner/consumer/tasks](packages/contracts/mvp/registry.yaml) · [migration](packages/contracts/mvp/MIGRATION.md). Integration target; chưa phải nghiệm thu luồng service thật.

> **Dự án PBL / Đồ án Chuyên ngành Công nghệ Thông tin**  
> **Kiến trúc Hệ thống**: Phân tán Microservices + Event-Driven Architecture (EDA) + Polyglot Persistence (SQL + NoSQL) + Full Observability Stack.

---

## I. CẤU TRÚC THƯ MỤC CHUẨN MONOREPO (DIRECTORY STRUCTURE)

Dự án được tổ chức theo cấu trúc **Monorepo** chuẩn mực công nghiệp, phân tách độc lập giữa các ứng dụng khách (Apps), các dịch vụ nghiệp vụ (Microservices), các gói thư viện dùng chung (Packages), hạ tầng DevOps (Infra) và tài liệu kỹ thuật (Docs):

```
.
├── .github/                       # Quy trình tự động hóa CI/CD
│   └── workflows/
│       ├── ci.yml                 # Pipeline tự động: Linting, Unit Test, Contract Test
│       └── deploy.yml             # Pipeline tự động: Build Docker image & Auto-deploy
│
├── apps/                          # Tầng Trình diễn (Client Applications)
│   ├── web-user/                  # Unified Web: storefront Customer + không gian Employee tách layout (Next.js 16)
│   └── mobile-app/                # Ứng dụng Di động Khách hàng (Flutter / React Native)
│
├── services/                      # Tầng Dịch vụ Nghiệp vụ (Microservices - Domain-Driven Design)
│   ├── api-gateway/               # API Gateway & BFF (Dynamic Routing, Auth Guard, Rate Limiting, Circuit Breaker)
│   ├── auth-service/              # Identity & Phân quyền RBAC (JWT, Refresh Token Redis, Argon2)
│   ├── catalog-service/           # Quản lý Danh mục, Sản phẩm OCOP, Biến thể SKU, Media MinIO S3
│   ├── order-service/             # Quản lý Giỏ hàng, Vòng đời Đơn hàng, SAGA Orchestrator
│   ├── payment-service/           # Cổng thanh toán VietQR động, Webhook listener, Idempotency Handler
│   ├── inventory-service/         # Quản lý Kho phân tán, Khóa chống over-selling (Redis Redlock)
│   ├── shipping-service/          # Tích hợp Giao vận 3PL (GHN/GHTK Mock API), Tracking thời gian thực
│   ├── notification-service/      # Cụm WebSocket Realtime (Socket.io), Firebase FCM Push Notification
│   └── analytics-service/         # BI & Strategic DSS, NoSQL Clickstream Tracking, Phân tích RFM & Dự báo
│
├── packages/                      # Thư viện & Module dùng chung trong toàn bộ Monorepo
│   ├── common/                    # Shared DTOs, Base Exceptions, Middleware, Logger tập trung
│   ├── events/                    # Định nghĩa cấu trúc Sự kiện cho Message Broker (Event Schemas)
│   └── proto/                     # Protocol Buffers / gRPC specs cho giao tiếp liên dịch vụ
│
├── infra/                         # Hạ tầng, DevOps, Containerization & Giám sát
│   ├── docker/
│   │   ├── docker-compose.infra.yml      # Cụm Middleware cục bộ (Postgres, Mongo, Redis, RabbitMQ, MinIO)
│   │   ├── docker-compose.monitoring.yml # Cụm Giám sát (Prometheus, Grafana, Jaeger, Loki)
│   │   └── docker-compose.yml            # Toàn bộ hệ sinh thái chạy trên Docker
│   ├── k8s/                       # Kubernetes Manifests / Helm charts
│   ├── nginx/                     # Cấu hình Ingress Reverse Proxy & SSL Termination
│   ├── monitoring/                # Cấu hình Prometheus, Grafana Dashboards, Loki Logging
│   └── scripts/                   # Scripts khởi tạo CSDL đa dịch vụ & Seed dữ liệu giả lập (1.000 orders)
│
├── docs/                          # Hồ sơ Tài liệu Kỹ thuật Chuẩn mực Học thuật
│   ├── 01_requirements/          # Product Backlog, Sprint Planning, Use Cases, NFR/FR, Epics
│   ├── 02_architecture/          # Tài liệu Thiết kế Kiến trúc SAD, SAGA Sequences, ERD chuẩn 3NF
│   ├── 03_api_specs/             # OpenAPI / Swagger Specifications & Event Protocols
│   ├── 04_testing/               # Kế hoạch Kiểm thử, Test Suites, Báo cáo Load Test k6
│   └── 05_deployment/            # Hướng dẫn Cài đặt, Triển khai & Vận hành Hệ thống
│
└── README.md                      # Hướng dẫn tổng quan dự án
```

---

## II. BẢN ĐỒ CÔNG NGHỆ (TECH STACK REFERENCE)

| Phân hệ / Tầng | Công nghệ Sử dụng | Ghi chú & Mục đích |
| :--- | :--- | :--- |
| **Unified Web** | **Next.js 16 (App Router)**, React, TypeScript | Cùng một ứng dụng triển khai nhưng tách tuyệt đối layout và quyền Customer/Employee; storefront có SSR/SEO, Employee có dashboard/workbench theo permission. |
| **Ứng Dụng Di Động** | **Flutter** (Dart) / React Native | Đồng bộ giỏ hàng, quét QR thanh toán, nhận thông báo đẩy Firebase FCM. |
| **API Gateway & BFF** | Node.js (NestJS/Express) hoặc Spring Cloud Gateway | Định tuyến động, Centralized JWT Auth, Redis Rate Limiting, Circuit Breaker. |
| **Core Microservices** | Node.js (NestJS/TypeScript) / Python FastAPI / Java Spring | Áp dụng mô hình Layered MVC / Clean Architecture (Controller - Service - Repository). |
| **Cơ sở Dữ liệu Quan hệ** | **PostgreSQL 16** (Database-per-Service) | Đảm bảo tính nhất quán ACID tuyệt đối cho đơn hàng, tài khoản, kho, thanh toán. |
| **CSDL NoSQL Hành vi** | **MongoDB 7.0** (Document Store) | Ghi nhận nhật ký Clickstream, từ khóa tìm kiếm, chuỗi điều hướng sản phẩm. |
| **Bộ nhớ đệm & Khóa** | **Redis 7.2** | Quản lý Session, Cache gợi ý tức thì, Khóa phân tán **Redis Redlock**. |
| **Message Broker** | **RabbitMQ 3.13** (AMQP) / Apache Kafka | Trục truyền thông sự kiện bất đồng bộ & điều phối SAGA Pattern. |
| **Object Storage** | **MinIO S3 Compatible** / Cloudinary | Lưu trữ hình ảnh sản phẩm OCOP chất lượng cao, video làng nghề, hóa đơn. |
| **Hệ thống Giám sát** | **Prometheus + Grafana + Jaeger + Loki** | Full 3 trụ cột Observability: Metrics, Tracing (TraceID) và Centralized Logs. |

---

## III. HƯỚNG DẪN CÀI ĐẶT VÀ CHẠY (SETUP & RUN)

> Repo là monorepo microservices (web, app mobile và ~20 service phía sau). Chưa có một lệnh duy nhất chạy toàn bộ hệ thống từ clone mới: cần hạ tầng dùng chung, biến môi trường của từng service và thứ tự khởi động đúng. Tài liệu này là checklist đã đối chiếu với code hiện tại để một người khác clone repo về là chạy được từng phần.

Có hai mức chạy:

- **Chạy giao diện nhanh (không cần backend thật):** web chạy `npm run dev` để xem giao diện (các luồng dữ liệu sẽ báo lỗi kết nối nếu chưa có service phía sau); mobile chạy mặc định chế độ `mock`, không cần backend hay Mockoon (xem mục 3.8).
- **Chạy full stack local:** hạ tầng Docker → Keycloak/Identity → các service nghiệp vụ → API gateway (Kong) → web/mobile. Đây là cách nghiệm thu luồng thật.

### 3.1. Yêu cầu tiên quyết

| Công cụ | Phiên bản dùng trong repo | Dùng cho |
|---|---|---|
| Git | bất kỳ bản mới | clone source |
| Docker Desktop + Compose v2 | mới | hạ tầng local, build image từng service |
| Node.js 22 LTS + npm | `@types/node` 22.x trong `apps/web-user`; Next.js 16 cần Node ≥ 20.9 | `apps/web-user`, `services/media-service` |
| JDK 21 | Gradle wrapper 9.2.0 đã commit kèm repo (`gradlew` tự tải bản phân phối) | `identity-service`, `catalog-service`, `marketing-service` |
| Go ≥ 1.25 | module cao nhất khai `go 1.25.0` (`inventory-service`, `traceability-service`); các module còn lại từ 1.22 | các service Go trong `services/` |
| Python 3.12+ và `uv` | `uv.lock` đã commit ở service Python | `ai-agent-service`, `analytics-service` |
| Flutter 3.44.9 / Dart 3.12.2 | đúng bản CI đang dùng (`mobile-mvp.yml`, `mobile-cd.yml`) | `apps/mobile-app` (build iOS cần macOS + Xcode; Windows không build được iOS) |

### 3.2. Clone source

```bash
git clone <repo-url>
cd DUT.PBL6
git checkout dev
```

Nhánh phát triển hằng ngày là `dev`; không commit trực tiếp lên `dev`/`main` (quy trình branch + PR trong `AGENTS.md`). Chỉ để chạy thử thì checkout `dev` là đủ.

### 3.3. Bước 1 — Hạ tầng local dùng chung

Từ thư mục gốc repo:

```bash
docker compose -f infra/docker/docker-compose.infra.yml up -d
docker compose -f infra/docker/docker-compose.infra.yml ps
```

Compose này gồm PostgreSQL, Redis, RabbitMQ, MinIO, Adminer (MongoDB nằm sau profile `clickstream`). Cổng mặc định:

- **PostgreSQL**: `localhost:5432` (`postgres` / `postgrespassword`)
- **Redis**: `localhost:6379` (mật khẩu `redispassword`)
- **RabbitMQ**: AMQP `localhost:5672`, giao diện quản trị `http://localhost:15672` (`rabbitmq` / `rabbitmqpassword`)
- **MinIO**: API `localhost:9000`, Console `http://localhost:9001` (`minioadmin` / `minioadminpassword`)
- **Adminer**: `http://localhost:8088` (Server: `postgres`)

PostgreSQL tự tạo sẵn mọi database theo service từ `infra/scripts/init-databases.sql` (chỉ chạy khi volume còn trống). Nếu volume đã khởi tạo từ trước khi script được bổ sung database, các database mới sẽ không tự xuất hiện: tạo tay bằng `CREATE DATABASE <tên>;` trong Adminer/psql, hoặc xoá volume local (`docker compose ... down -v` — chỉ dùng cho dữ liệu local dùng một lần).

Kafka không nằm trong compose hạ tầng trên: dùng `infra/kafka/docker-compose.yml` khi cần luồng sự kiện thật, hoặc compose dev riêng của từng service Python (`compose.dev.yml`).

### 3.4. Bước 2 — Biến môi trường

Quy ước chung:

- Mỗi service có `.env.example` riêng trong thư mục của service: copy thành `.env`, thay giá trị mẫu bằng giá trị local, **không bao giờ commit file `.env`**.
- Service chưa có `.env.example`: `analytics-service` (đọc cấu hình theo file/role, xem README của service), `notification-service` (xem README + `deploy/local/compose.yaml` của service), `api-gateway` (dùng `services/api-gateway/.env.example`).
- Giá trị mẫu trong repo khớp hạ tầng local ở mục 3.3 (`postgrespassword`, cổng mặc định). Khi chạy bằng Docker trên Coolify, giá trị thật khai ở từng Resource, không nằm trong repo.

`apps/web-user` có ba file mẫu, copy đúng loại môi trường rồi đổi giá trị:

- `.env.example` — mặc định local/Mockoon.
- `.env.identity.example` — đăng nhập nhân viên qua Identity BFF.
- `.env.oidc.example` — đăng nhập qua OIDC/Keycloak.

Đặt tên file đích là `.env.local` trong `apps/web-user`. Các upstream quan trọng nhất:

- `IDENTITY_UPSTREAM_URL` — Identity service (mặc định mẫu `http://127.0.0.1:8016/api/v1`).
- `MEDIA_SERVICE_UPSTREAM_URL` — media-service phía web gọi tới. Chạy native đặt `http://127.0.0.1:8007` (cổng HTTP mặc định của media-service); chạy trong mạng Docker đặt `http://media-svc:8022` và đặt `HTTP_PORT=8022` cho media-service. Thiếu/sai biến này làm thư viện ảnh admin lỗi 503.
- `API_GATEWAY_UPSTREAM_URL` / `CUSTOMER_CORE_UPSTREAM_URL` — gateway cho các luồng mua hàng phía khách.

### 3.5. Cổng mặc định của service khi chạy native

Cổng container trên Coolify/Kong (định nghĩa trong `services/api-gateway/config/kong.yml`) có thể khác cổng mặc định khi chạy native nếu môi trường đặt lại cổng. Bảng dưới đây ghi cả hai nơi dễ nhầm:

| Service | Cổng trong Kong (Coolify) | Ghi chú native |
|---|---|---|
| content-service | 8010 | `HTTP_PORT=8010` trong `.env.example` |
| analytics-service | 8011 | pilot local bind `18011` qua `compose.test.yml` |
| catalog-service | 8012 (`grpc://…:8012`) | mặc định HTTP 8006, gRPC 9005 (`SERVER_PORT`/`GRPC_PORT`) |
| fulfillment-service | 8013 | xem `.env.example` của service |
| order-service | 8014 | mặc định `MARKETING_PORT` của marketing cũng là 8014 — chạy native cùng máy phải đổi một trong hai (ví dụ `MARKETING_PORT=8025`) |
| shipping-service | 8015 | xem `SHIPPING_HTTP_ADDRESS` trong `.env.example` |
| identity-service | 8016 | `server.port: 8016` |
| audit-service | 8019 | PostgREST đọc dữ liệu ở cổng riêng (`PGRST_SERVER_PORT=3000` trong `.env.example`); đã kiến trúc 8018 trong tài liệu thiết kế |
| ai-agent-service | 8018 trong Kong | code thật nghe ở **8019** (`__main__.py` hardcode, `compose.dev.yml` map 8019) — đang lệch với Kong, muốn qua gateway phải thống nhất một cổng |
| traceability-service | 8020 | xem `.env.example` |
| inventory-service | 8021 | xem `.env.example` |
| media-service | 8022 | mặc định native `HTTP_PORT=8007`, gRPC 9007 |
| procurement-service | 8023 | xem `.env.example` |
| promotion-service | 8024 | xem `.env.example` |
| profile-service | 8080 | gRPC 50051 |
| care-service | — (chưa có route Kong riêng trong bảng trên) | HTTP 8006 trong cấu hình service |
| keycloak-service | — | 8080 (cổng Keycloak) |
| marketing-service | — (chưa có route Kong) | `MARKETING_PORT` mặc định 8014 |
| notification-service | — (chưa có route Kong) | xem README của service |

### 3.6. Bước 3 — Chạy từng loại service

#### Web (`apps/web-user`, Next.js)

```bash
cd apps/web-user
npm ci            # cài đúng lockfile đã commit; dùng npm install khi muốn cập nhật lockfile
npm run dev       # http://localhost:3000
npm run lint
npm run typecheck
npm test
npm run build
```

#### Mobile (`apps/mobile-app`, Flutter)

```bash
cd apps/mobile-app
flutter pub get
flutter run                                  # mặc định dữ liệu mock, không cần backend
flutter test
flutter analyze
```

Chạy với backend/gateway thật bằng cấu hình đóng gói sẵn trong `apps/mobile-app/config/`:

```bash
flutter run --dart-define-from-file=config/team-gateway.json
flutter run --dart-define-from-file=config/backend.json
```

Android Emulator không dùng được `localhost` để gọi máy host: dùng `10.0.2.2` (hoặc override `API_BASE_URL`). Chi tiết flag tính năng (`FEATURE_*`) và các chế độ `mock`/`mockoon`/`backend` nằm trong `apps/mobile-app/README.md`.

#### Java/Gradle (`identity-service`, `catalog-service`, `marketing-service`)

```bash
cd services/<service-name>
.\gradlew.bat bootRun     # Windows
./gradlew bootRun         # Linux/macOS
.\gradlew.bat test        # chạy kiểm thử
```

Migration Flyway nằm trong `src/main/resources/db/migration/`, tự áp khi service khởi động. Không sửa migration đã áp dụng ở môi trường chung — thay đổi mới là migration mới (quy tắc đầy đủ trong `AGENTS.md`).

#### Go (đa số service nghiệp vụ)

Mỗi service Go có điểm vào tại `cmd/server/main.go` (notification: `cmd/notification/main.go`). Nhiều service có thêm `cmd/migrate` — chạy migrate trước khi chạy server nếu dịch vụ yêu cầu:

```bash
cd services/<service-name>
go mod download
go run ./cmd/migrate   # chỉ với service có thư mục này
go run ./cmd/server
```

#### Python (`ai-agent-service`, `analytics-service`)

Cách nhanh và đúng môi trường là dùng compose dev đã kèm theo service:

```bash
docker compose -f services/ai-agent-service/compose.dev.yml up --build
docker compose -f services/analytics-service/compose.test.yml up -d --build api
```

Chạy tay bằng `uv` theo `pyproject.toml`/`uv.lock` của từng service khi cần gỡ lỗi sâu; xem README riêng của từng service trước khi bật ra ngoài pilot.

#### Node/NestJS (`media-service`)

```bash
cd services/media-service
npm ci
npx prisma generate
npx prisma migrate deploy
npm run start:dev
```

Mặc định native: HTTP 8007, gRPC 9007 (`HTTP_PORT`/`GRPC_PORT`). Migration nằm trong `prisma/migrations/`, không sửa migration đã áp dụng.

#### API gateway (Kong)

```bash
docker compose -f services/api-gateway/docker-compose.yml up -d
```

Cổng proxy `8000`, cổng quản trị Kong bind loopback `8001`. Route hiện hành nằm trong `services/api-gateway/config/kong.yml`; không chép đè file này lên Kong đang chạy thật, vì cấu hình sống trên môi trường có thể đã lệch (đặc biệt cổng ai-agent 8018 như ghi ở mục 3.5).

### 3.7. Chạy bằng Docker từng service

Mỗi service có thể có hai Dockerfile (quy ước trong `AGENTS.md`):

- `Dockerfile` — local/dev, đóng gói từ artifact đã build sẵn (ví dụ JAR trong `build/libs` với service Java) trên nền JRE nhẹ.
- `Dockerfile.coolify` — production trên Coolify, build đa tầng từ mã nguồn ngay trong image; build context đặt ở thư mục gốc repo khi service tham chiếu `packages/proto`.

Ví dụ mẫu:

```bash
docker build -f services/<service>/Dockerfile -t om-<service>:local services/<service>
docker run --rm --env-file services/<service>/.env -p <host-port>:<container-port> om-<service>:local
```

Một số service nặng về cấu hình ngoài (analytics theo role file, audit gồm Redpanda Connect + PostgREST) nên đọc README/compose riêng của service thay vì áp mẫu trên.

### 3.8. Thứ tự khởi động khuyến nghị và kiểm tra nhanh

1. **Hạ tầng** (mục 3.3), thêm Kafka khi cần luồng sự kiện.
2. **Keycloak + Identity** — nền xác thực và phân quyền; thiếu hai thành phần này mọi luồng đăng nhập đều lỗi.
3. **Service cốt lõi theo luồng cần test:** tối thiểu catalog, media, profile, order, promotion, shipping, content cho luồng mua hàng + bài viết; fulfillment/inventory/procurement/care/traceability khi test vận hành.
4. **API gateway** (Kong) nếu web/mobile gọi qua gateway thay vì gọi thẳng service.
5. **Web** (`http://localhost:3000`) và/hoặc **mobile**.

Kiểm tra nhanh sau khi lên:

- Web mở được trang chủ, đăng nhập khách/nhân viên chạy (đúng loại tài khoản của môi trường).
- Từng service log khởi động không lỗi migrate/kết nối DB; gọi thử endpoint sức khoẻ của service qua cổng đã ánh xạ.
- Qua gateway: thử một route của luồng cần test (ví dụ danh sách sản phẩm, bài viết `/api/v1/articles` trên content-service).
- Thư viện ảnh admin: upload thử một ảnh, xác nhận không còn lỗi 503 của media (đúng `MEDIA_SERVICE_UPSTREAM_URL`).
- Sau khi seed quyền mới (migration permission phía Identity), đăng nhập lại để token nhận quyền mới nhất — token cũ giữ danh sách quyền cũ đến khi hết hạn.

### 3.9. Kiểm thử

```bash
# Web
cd apps/web-user && npm run lint && npm run typecheck && npm test

# Mobile
cd apps/mobile-app && flutter analyze && flutter test

# Java
cd services/<service-name> && .\gradlew.bat test

# Go / Python / Node: lệnh test trong thư mục service (go test ./... / pytest / npm test)
```

CI trên GitHub chạy các kiểm thử tương ứng theo đường dẫn thay đổi (workflow `mobile-mvp.yml` cho mobile; job build APK/IPA nội bộ chạy khi merge vào `main`/`release/**` theo `mobile-cd.yml` sau khi workflow đã nằm trên các nhánh đó).

### 3.10. Khắc phục lỗi thường gặp

| Triệu chứng | Nguyên nhân quen thuộc | Cách xử lý |
|---|---|---|
| `Unable to access jarfile ... gradle-wrapper.jar` | Thiếu file wrapper trong thư mục service | Đã sửa cho identity-service; kiểm tra service Java còn lại có đủ `gradle/wrapper/gradle-wrapper.jar` |
| Migrate báo `syntax error at or near` tại ký tự lạ đầu file, mã Prisma P3018 | File `.sql` có UTF-8 BOM | Viết lại file dạng UTF-8 không BOM; DB đã ghi nhận migration lỗi thì `prisma migrate resolve --rolled-back <tên>` trước khi deploy lại |
| Thư viện ảnh admin trả 503 `MEDIA_UPSTREAM_UNAVAILABLE` | Sai/thiếu `MEDIA_SERVICE_UPSTREAM_URL` ở web | Trỏ đúng cổng media đang chạy (native 8007, Docker/Coolify 8022) |
| Đăng nhập rồi vẫn bị chặn quyền ở một màn hình | Token phát hành trước khi seed quyền mới | Đăng nhập lại; với role được bảo vệ (SUPER_ADMIN) chạy sync permission phía Identity trước |
| Service không tự tạo được database khi migrate | Volume Postgres đã khởi tạo trước khi script init được bổ sung database | Tạo database bằng tay (mục 3.3) hoặc xoá volume local |
| Hai service native tranh một cổng (ví dụ marketing và order cùng mặc định 8014) | Cổng mặc định trùng khi chạy tay cùng máy | Đặt lại cổng cho một service bằng biến môi trường cổng của service đó |
| AI chat/đề xuất qua gateway không tới được ai-agent | Kong đang trỏ 8018 còn app nghe 8019 | Thống nhất cổng thật của ai-agent với upstream trong Kong trước khi test luồng AI qua gateway |
| Luồng giao vận báo lỗi upstream dù đăng nhập đúng | Web gọi upstream mũi shipping chưa đúng địa chỉ/route | Kiểm tra `IDENTITY_UPSTREAM_URL`/`ADMIN_API_UPSTREAM_URL` và route `/api/v1/admin/shipping-api/*` của Identity |
| Bài viết không hiện trên web | Chưa có route content-service trên Kong của môi trường, hoặc content-service chưa chạy | Chạy content-service (cổng 8010) và áp route `/api/v1/articles` trên Kong của môi trường đó |

### 3.11. Lưu ý quan trọng

- **Không sửa migration đã áp dụng** (cả Flyway lẫn Prisma). Thay đổi mới luôn là migration mới; ngoại lệ duy nhất là file migration chứa BOM không thể áp dụng được ở bất kỳ đâu (đã ghi trong PR sửa lỗi BOM của media-service).
- **Không commit secret** (`.env`, token, mật khẩu, keystore). File mẫu `.env.example` chỉ chứa giá trị local dùng một lần.
- Một số tính năng phụ thuộc cấu hình ngoài code (route Kong, biến môi trường trên Coolify, JWKS/Keycloak URL, cổng upstream). Thiếu cấu hình sẽ gây lỗi 401/403/503 trên giao diện dù code đã có.
- Mobile build APK/IPA tự động trên CI chỉ kích hoạt khi workflow nằm trên `main`/`release/**`; xem kiểm tra nhanh ở mục 3.9.

## IV. TÀI LIỆU THAM KHẢO CHÍNH

- 📄 [Danh mục API/contract](./docs/03_api_specs/README.md): Điểm vào hợp đồng REST/gRPC/Kafka và quy tắc stable/draft.
- 📄 [Bộ tài liệu truy xuất theo lô](./docs/03_api_specs/traceability-workflow-README.md): EPIC 19, đặc tả Traceability, contract/handoff theo owner, kiểm thử và review rủi ro; target0.2.2-draft, chưa nghiệm thu runtime.
- 📄 [01_Product_Backlog.md](./docs/01_requirements/01_Product_Backlog.md): Bản đồ User Story, Actor, Business Rules.
- 📄 [02_Sprint_Planning.md](./docs/01_requirements/02_Sprint_Planning.md): Kế hoạch 12 tuần, MVP, DoD & Quản trị rủi ro.
- 📄 [use_case_specification.md](./docs/01_requirements/use_case_specification.md): Đặc tả tương tác hệ thống.
