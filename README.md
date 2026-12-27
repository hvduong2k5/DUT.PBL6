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

> Repo là monorepo microservices. "Chạy từ đầu" cần hạ tầng + biến môi trường + nhiều service; không có 1 lệnh chạy toàn bộ hệ thống. Hướng dẫn dưới đây là checklist thực tế để chạy local/dev.

### 3.1. Yêu cầu tiên quyết

- **Git**
- **Docker Desktop** (Docker Compose v2) — dùng cho hạ tầng local và build image.
- **Node.js >= 18** (khuyến nghị bản LTS mới) + npm — cho `apps/web-user` và `services/media-service`.
- **Java 21 + Gradle wrapper** — cho service Java/Gradle (`identity-service`, `catalog-service`, `marketing-service`).
- **Go / Python** — cho các service Go/Python tương ứng (xem từng `services/*`).
- (Tuỳ chọn) **Postman/curl**, **psql**, trình duyệt.

### 3.2. Clone source

```bash
git clone <repo-url>
cd DUT.PBL6
```

### 3.3. Khởi động hạ tầng local (Postgres/Redis/RabbitMQ/MinIO/Adminer)

Từ thư mục gốc repo:

```bash
docker compose -f infra/docker/docker-compose.infra.yml up -d
```

Kiểm tra:

```bash
docker compose -f infra/docker/docker-compose.infra.yml ps
```

Cổng mặc định local (theo `infra/docker/docker-compose.infra.yml`):
- **PostgreSQL**: `localhost:5432` (`postgres` / `postgrespassword`)
- **Redis**: `localhost:6379` (password `redispassword`)
- **RabbitMQ AMQP**: `localhost:5672` | Management UI: `http://localhost:15672` (`rabbitmq` / `rabbitmqpassword`)
- **MinIO API**: `http://localhost:9000` | Console: `http://localhost:9001` (`minioadmin` / `minioadminpassword`)
- **Adminer**: `http://localhost:8088` (Server: `postgres`)

> `docker-compose.infra.yml` dùng cho local/dev. Triển khai production/Coolify dùng Dockerfile theo từng service (xem `infra/docker/README.md` và quy định trong `AGENTS.md`).

### 3.4. Biến môi trường

- Mỗi service có thể có `.env` / `.env.example` riêng. Không commit secret.
- Tối thiểu cần cấu hình DB/Redis/RabbitMQ/MinIO/Keycloak đúng với môi trường local.
- `apps/web-user` cần các upstream URL tới gateway/service tương ứng (ví dụ media, identity, order, shipping, analytics, content...). Nếu thiếu upstream (vd `MEDIA_SERVICE_UPSTREAM_URL`) các màn liên quan sẽ lỗi 503.

Ví dụ chạy web-user local:

```bash
cd apps/web-user
npm install
npm run dev
```

Mặc định Next.js chạy tại `http://localhost:3000`.

### 3.5. Chạy service theo loại

#### A. Frontend (`apps/web-user`, Next.js)

```bash
cd apps/web-user
npm install
npm run dev          # dev server
npm run lint         # lint
npm run typecheck    # typecheck (có thể cần deps đầy đủ)
npm run test         # unit tests
npm run build        # production build
```

#### B. Java/Gradle services (`identity-service`, `catalog-service`, `marketing-service`)

```bash
cd services/<service-name>
./gradlew bootRun          # Linux/macOS
.\gradlew.bat bootRun      # Windows
```

Test:

```bash
./gradlew test
```

> Migration Flyway nằm trong `src/main/resources/db/migration/`. Không sửa migration đã áp dụng; chỉ thêm migration mới.

#### C. Node/NestJS service (`media-service`)

```bash
cd services/media-service
npm install
npx prisma generate
npx prisma migrate deploy   # hoặc migrate dev cho local
npm run start:dev
```

#### D. Go/Python/khác (`content-service`, `order-service`, `shipping-service`, ...)

Xem `Dockerfile`, `README` (nếu có), và source trong `services/<service-name>/`. Chạy theo toolchain của service đó hoặc build Docker image.

### 3.6. Chạy bằng Docker (từng service)

Mỗi service có thể có:
- `Dockerfile` — local/dev (chạy từ artifact đã build sẵn).
- `Dockerfile.coolify` — production/Coolify (multi-stage build).

Ví dụ (pattern chung):

```bash
# build image
docker build -f services/<service>/Dockerfile -t om-<service>:local services/<service>

# run (cần truyền env phù hợp)
docker run --rm --env-file <env-file> -p <host>:<container> om-<service>:local
```

> Một số service cần build artifact trước khi dùng `Dockerfile` local (vd Java cần JAR trong `build/libs`). Với Coolify dùng `Dockerfile.coolify`.

### 3.7. Thứ tự chạy khuyến nghị (local từ đầu)

1. **Hạ tầng**: Postgres/Redis/RabbitMQ/MinIO (`infra/docker/docker-compose.infra.yml`).
2. **Keycloak/Identity**: `keycloak-service`, `identity-service` (auth/permission là nền tảng).
3. **Core services**: `catalog-service`, `media-service`, `profile-service`, `order-service`, `promotion-service`, `shipping-service`, `content-service`... tùy luồng cần test.
4. **Gateway**: `api-gateway` (Kong config trong `services/api-gateway/config/`).
5. **Frontend**: `apps/web-user`.

### 3.8. Kiểm tra nhanh

- Web-user: mở `http://localhost:3000`.
- DB migration: service Java/Flyway hoặc Prisma phải start/migrate thành công.
- API gateway/routes: kiểm tra route tương ứng (vd `/api/v1/articles` cho content-service sau khi có Kong route).
- Media: cần `MEDIA_SERVICE_UPSTREAM_URL` đúng để upload admin media.
- Auth: cần Keycloak + identity cấu hình đúng; sau khi seed permission mới phải sync/refresh token.

### 3.9. Lưu ý quan trọng

- **Không sửa migration đã áp dụng** (Flyway/Prisma migration đã chạy ở môi trường chung). Thay đổi mới = migration mới.
- **Không commit secret** (`.env`, token, password).
- Một số tính năng phụ thuộc cấu hình ngoài code (Kong routes, Coolify env, JWKS/Keycloak URL, upstream URL). Thiếu config sẽ gây lỗi 401/403/503 ở UI dù code đã có.
- Nếu pull code mới nhất để chạy full stack, nên kiểm tra thêm các PR hạ tầng còn mở và biến môi trường bắt buộc của từng service.

## IV. TÀI LIỆU THAM KHẢO CHÍNH

- 📄 [Danh mục API/contract](./docs/03_api_specs/README.md): Điểm vào hợp đồng REST/gRPC/Kafka và quy tắc stable/draft.
- 📄 [Bộ tài liệu truy xuất theo lô](./docs/03_api_specs/traceability-workflow-README.md): EPIC 19, đặc tả Traceability, contract/handoff theo owner, kiểm thử và review rủi ro; target0.2.2-draft, chưa nghiệm thu runtime.
- 📄 [01_Product_Backlog.md](./docs/01_requirements/01_Product_Backlog.md): Bản đồ User Story, Actor, Business Rules.
- 📄 [02_Sprint_Planning.md](./docs/01_requirements/02_Sprint_Planning.md): Kế hoạch 12 tuần, MVP, DoD & Quản trị rủi ro.
- 📄 [use_case_specification.md](./docs/01_requirements/use_case_specification.md): Đặc tả tương tác hệ thống.
