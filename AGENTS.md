# Agent Rules — DUT.PBL6 (Repository-wide)

## Git Branch & PR Workflow (MANDATORY)

**NEVER commit or push directly on `dev` or `main`.** Every code or documentation change MUST follow this workflow:
1. Sync with `origin/dev` (`git fetch origin dev`) and create a dedicated feature/fix branch from `origin/dev` (e.g., `feat/<scope>-<short-desc>` or `fix/<scope>-<short-desc>`).
2. Implement, verify, and commit changes on that branch following the Commit Message Convention below (commit messages 100% English).
3. Push the branch to `origin` and open a Pull Request targeting `dev`.

## Commit Message Convention (MANDATORY)

**All commit messages MUST be written in 100% English.** No Vietnamese text in commit subject or body.

### Format
```
<type>(<scope>): <short description in English>

- Detail of change 1
- Detail of change 2
- ./gradlew test --offline: PASS
```

### Types
| Type | Meaning |
|------|---------|
| `feat` | New feature |
| `fix` | Bug fix |
| `refactor` | Refactor without behavior change |
| `docs` | Documentation only |
| `chore` | Build, config, maintenance |
| `build` | Build system changes |
| `ci` | CI/CD changes |
| `test` | Adding or updating tests |
| `style` | Formatting, missing semicolons, etc. |
| `perf` | Performance improvement |

### Rules
- Each commit must do **one thing** only (one type, one scope).
- Do not squash unrelated changes into one commit.
- Commit message must be clear. Do not use vague words like "fix", "update", "done".
- Subject line: `<type>(<scope>): <short description>` — English only.
- Body bullets: English only.

### Examples (correct)
```
feat(catalog): add PATCH product and SKU admin endpoints

- Implement PATCH /products/{id} with full content update including story
- Implement PATCH /skus/{id} for variant attributes and sale status
- skuCode is immutable; price changes go through /prices endpoint
- Add unit tests for service and controller layers
- ./gradlew test --offline: PASS
```

```
fix(catalog): escape XML comparison operators in ProductMapper.xml

- Replace raw '<' and '>' with '&lt;' and '&gt;' in MyBatis mapper XML
- Fix SAXParseException causing Spring context startup failure
- ./gradlew test --offline: PASS
```

## Flyway Migration Rules (MANDATORY FOR ALL SERVICES)

Applies to every service using Flyway (`src/main/resources/db/migration/` or `migrations/`). Flyway stores a checksum of each applied migration in `flyway_schema_history`; editing an applied file breaks validation and prevents the service from starting.

1. **Applied migrations are immutable.** Once a migration is merged to `dev`/`main` or applied in any shared environment (dev/staging/prod), NEVER edit, rename, delete, or reorder it — not even comments, whitespace, or seed descriptions. Any content change changes the checksum and fails startup with `Migration checksum mismatch`. Incident: PR #284 edited identity-service `V7` after it was applied (database `-966965660` vs resolved `-433257870`), so identity-service could not start.
2. **Every later change is a new migration.** Ship it as `V<next>__<snake_case_description>.sql` where `<next>` is the highest existing version for that service + 1. NEVER reuse a version, duplicate a version across branches, or fill a retired/gap number. Before naming, list the migration directory and check in-flight branches/PRs for collisions; if a collision appears after rebase, renumber your NEW file before merge.
3. **Sole exception:** a migration that exists only locally — never committed, pushed to a shared branch, or applied in a shared environment — may still be edited. The moment it is pushed or applied anywhere shared, it becomes immutable.
4. **Never use `flyway repair` to bless an edited applied migration.** Repair only rewrites the stored checksum; the edited SQL does NOT re-run on databases that applied the old version, so the intended data silently never arrives while history looks clean. Correct fix: restore the file to the applied content (e.g. `git show <applied-commit>:<path>`) and deliver the change as a new migration. `repair` is a last resort only: database backup first, maintainer approval, documented in the PR/runbook, and the resulting data state verified manually.
5. **Seed/data migrations must be idempotent.** Use `INSERT ... ON CONFLICT DO NOTHING` (or `DO UPDATE` for deliberate corrections) and `INSERT ... SELECT ... ON CONFLICT DO NOTHING` for grants, so a re-run or a partially seeded database converges instead of failing. Respect unique constraints beyond the primary key (e.g. identity `iam_permissions` has `UNIQUE(resource_code, action_code)`).
6. **One migration, one purpose.** Keep each file focused on a single schema or seed change. A fresh database applies migrations in version order, so a new migration must stand on the previously applied history — never on edits to it.
7. **Pre-commit verification (must be stated in the PR description):** `git diff origin/dev --stat` over migration paths must show ONLY added files — zero modifications or deletions of existing migrations. Sole exception: a PR that restores a wrongly edited applied migration to its applied content (checksum repair) while moving the intended change into a new migration; call this out explicitly in the PR. List the new migration versions, and run the service tests / Flyway validation on a fresh database where feasible. Never claim a check passed if it was not run.

## Contract Docs
- Admin catalog API contract: `docs/03_api_specs/admin-stable.openapi.yaml`
- Admin state matrix: `docs/03_api_specs/admin-api-state-matrix.md`
- Do not create new catalog doc files outside `docs/03_api_specs/`.
- Internal service-to-service communication (Checkout, Traceability) uses gRPC `packages/proto/catalog/v1/catalog.proto`. Internal REST adapters are fully decommissioned.
- Keep `docs/03_api_specs/catalog-checkout.openapi.yaml` as a retired compatibility marker with no HTTP operations. The current MVP registry points to the canonical proto; retaining the filename does not reactivate REST.

## Frontend API Contract Handoff

Thư mục và file hợp đồng nằm ở `docs/03_api_specs/`. Không được tạo thêm file doc catalog ngoài thư mục này.

### Files
| File | Mô tả |
|------|-------|
| `customer-stable.openapi.yaml` | Customer API đã sẵn sàng triển khai (implementation-ready). |
| `customer-draft-planned.openapi.yaml` | Khả năng Customer đề xuất, còn chờ quyết định sản phẩm, bảo mật, lưu trữ hoặc quy trình làm việc. |
| `admin-stable.openapi.yaml` | API nhân viên đã sẵn sàng (employee session, management-read, approved workbench API). Phải được giữ lại (referenced by `packages/contracts/mvp/registry.yaml`). |
| `admin-draft-planned.openapi.yaml` | Đề xuất biến thể nhân viên chưa ổn định về chính sách (employee mutations not yet policy-stable). |
| `customer-api-state-matrix.md` | Bao phủ trạng thái bắt buộc của Customer (success/loading/empty/error/auth). |
| `admin-api-state-matrix.md` | Bao phủ trạng thái bắt buộc của Admin (success/loading/empty/error/auth). |

### Quy tắc bắt buộc: Mọi thay đổi REST API phải cập nhật contract
Bất kỳ thay đổi nào liên quan đến REST API đều phải được phản ánh vào contract trước hoặc song song với việc implement code:
- Thêm endpoint mới → phải thêm vào file `.openapi.yaml` tương ứng (stable hoặc draft-planned).
- Sửa endpoint (path, method, query parameter, request body, response schema, status code, error code) → phải cập nhật lại file `.openapi.yaml` đó.
- Xóa endpoint → phải đánh dấu xóa hoặc xóa khỏi file contract, đồng thời cập nhật state matrix.
- Thay đổi phân quyền, permission, scope, auth requirement → phải cập nhật cả `.openapi.yaml` và `.md` state matrix.
- Thay đổi trạng thái giao diện (success/loading/empty/error/auth) → phải cập nhật file `*-api-state-matrix.md` tương ứng.
- **Không được implement code REST API mà bỏ qua cập nhật contract.** Nếu thay đổi là breaking change đối với `stable`, yêu cầu thay đổi phiên bản hợp đồng (contract version change).

### Quy tắc vòng đời (Lifecycle)
- **stable**: Backend có thể triển khai ngay; thay đổi phá vỡ (breaking change) yêu cầu thay đổi phiên bản hợp đồng.
- **draft**: Hình dạng endpoint đủ cụ thể để đánh giá, nhưng ít nhất một quyết định chính sách hoặc quy trình làm việc đã đặt tên vẫn chưa được giải quyết.
- **planned**: Khả năng được yêu cầu bởi backlog, nhưng hình dạng endpoint và/hoặc quy trình làm việc vẫn có thể thay đổi lớn.
- Các file `draft-planned` không được import bởi các file `stable`.
- Việc chuyển một operation sang `stable` yêu cầu: quyết định rõ ràng, quy tắc phân quyền đã hoàn thành, ví dụ cho mọi trạng thái áp dụng, và contract tests.

### Quy tắc chung (Shared rules)
- Tất cả lỗi sử dụng Error envelope chung với stable code, safe message, và requestId.
- Empty collections trả về 200 với empty arrays và zero totals.
- 401 nghĩa là authentication là absent hoặc invalid; 403 nghĩa là identity là known nhưng permission, capability, ownership, hoặc scope là insufficient.
- Admin authorization là permission-and-scope based. Role names là assignment bundles và không được dùng làm chỉ duy nhất authorization check.
- `Idempotency-Key` là required bởi implementation policy cho retryable create/action operations even where an older client has not supplied it yet.
- Upload proposals dùng direct-to-object-storage sessions; business APIs nhận immutable fileId references, không nhận binary bodies hoặc arbitrary URLs.

### Xác thực hợp đồng (Validation)
Chạy các lệnh sau để kiểm tra:
```powershell
npx @redocly/cli lint .\docs\03_api_specs\customer-stable.openapi.yaml
npx @redocly/cli lint .\docs\03_api_specs\customer-draft-planned.openapi.yaml
npx @redocly/cli lint .\docs\03_api_specs\admin-stable.openapi.yaml
npx @redocly/cli lint .\docs\03_api_specs\admin-draft-planned.openapi.yaml
```

### Sản phẩm tạo ra tự động (Generated artifacts)
Các sản phẩm tạo ra có thể được làm mới bằng `node scripts/generate-frontend-api-contracts.mjs` sau khi có thay đổi hợp đồng được phê duyệt. Không được chỉnh sửa generated rows hoặc inferred stable response examples nếu không cập nhật cũng theo generator.

## Docker & Containerization Convention (MANDATORY FOR ALL SERVICES)

Quy định bắt buộc về Docker và đóng gói container áp dụng cho tất cả các microservices trong hệ thống (`catalog-service`, `identity-service`, `keycloak-service`, v.v.):
- **Không dùng Docker Compose cho từng service riêng lẻ:** Các service không duy trì file `docker-compose.yml` nội bộ để chạy hoặc deploy ứng dụng. Dịch vụ chạy trực tiếp bằng Docker command hoặc qua quản lý hạ tầng tập trung.
- **Mỗi service bắt buộc có đúng 2 file Dockerfile:**
  1. **`Dockerfile` (Development / Local):**
     - Dùng cho môi trường phát triển cục bộ và test nhanh.
     - Sử dụng base image runtime nhẹ (ví dụ `eclipse-temurin:21-jre-alpine`).
     - Đóng gói từ artifact đã build sẵn (ví dụ: `COPY build/libs/*-service-*.jar app.jar`), chạy với user không đặc quyền (`appuser:appgroup`), expose port cần thiết và cấu hình JVM nhẹ.
  2. **`Dockerfile.coolify` (Production / Git-based Coolify Deployment):**
     - Dùng cho hệ thống CI/CD tự động và triển khai Git-based trên Coolify production.
     - Sử dụng multi-stage build độc lập (Stage 1: build từ mã nguồn gốc bằng build image như `gradle:9.2.0-jdk21`; Stage 2: copy artifact sang minimal JRE runtime).
     - Build context đặt tại repository root (`.`) nếu service tham chiếu tới shared proto hoặc contracts (`packages/proto`).
- **File `.dockerignore`:** Bắt buộc có trong thư mục của service để loại bỏ các thư mục tạm (`.gradle`, `build/classes`, `.git`, `.idea`, file `.env` chứa bí mật) giúp tăng tốc độ nạp build context.

## Catalog Service Specific Rules
See `services/catalog-service/CATALOG_SERVICE_AGENT_RULES.md`.

## Identity Service Specific Rules
See `services/identity-service/IDENTITY_SERVICE_AGENT_RULES.md`.


## Keycloak Service Specific Rules
See `services/keycloak-service/KEYCLOAK_SERVICE_AGENT_RULES.md`.
