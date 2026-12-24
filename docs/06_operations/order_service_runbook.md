# MS-04 — runbook sandbox 3.1

[Implementation](../02_architecture/services/order-service/08_implementation_and_acceptance.md) · [Cách chạy](../../services/order-service/README.md) · [Evidence](../04_testing/order-service/03_implementation_verification.md).

## 1. Health và nghĩa vụ

HTTP `/livez` kiểm process; `/readyz` kiểm khả năng durable DB write/read. Redis/Kafka/dependency down không xóa intent đã commit. Metrics `/metrics` gồm histogram acceptance/completion/payment-finalization và backlog count/oldest-age cho checkout, outbox, deferred inbox, refund UNKNOWN, reconciliation, manual review, SLA overdue.

Threshold sandbox đề xuất: oldest outbox >60s, refund UNKNOWN bất kỳ, checkout/manual review >60s, deferred inbox >5m, reconciliation mới. Chỉ gắn phase/outcome vào labels; tra cứu references trong DB/logs có quyền. Tracing exporter/HA/PITR chưa được kiểm chứng.

## 2. Triage

1. Lấy operation/order/job/refund reference, tránh raw token/PII.
2. Query PostgreSQL authoritative và status resource; kiểm stage, epoch, keys, provider cursor và remote terminal ledger.
3. UNKNOWN không được tự đổi FAILED. Query/retry đúng key; receipt thật phải được giữ cả khi Order cancelled/unmatched.
4. Chỉ Manager/Admin được resume recovery; giữ input/hash/planned ID/keys và ghi audit. Không sửa trạng thái hoặc tăng tồn bằng SQL.
5. Đóng incident khi local và remote nghĩa vụ terminal; nếu MANUAL_REVIEW thì giữ owner/deadline xử lý.

## 3. Các thao tác đã triển khai

| Trường hợp | API/protocol và hành động |
| --- | --- |
| Checkout MANUAL_REVIEW | `POST /internal/recovery/{operation_id}` với internal credential + Manager/Admin bearer; operation recovery yêu cầu ADMIN; restart cùng key/stage |
| Job MANUAL_REVIEW | cùng recovery endpoint với job ID; kiểm scoped Order; query terminal resource trước resume |
| Order hold | `POST /api/v1/admin/orders/{id}/hold`, If-Match, key; active=true |
| Unhold | cùng command active=false; chặn khi FINALIZE/CANCEL chưa terminal hoặc active Case; generation mới cho ready |
| Lost provider callback | statement reconciliation tự chạy; cursor advance sau receipt commit; không xóa cursor để “sửa” số tiền |
| Receipt mismatch/late/unmatched | giữ reconciliation case; Care/Manager phát approval, sau đó trusted `/internal/refunds` |
| Refund UNKNOWN | query `/provider/refunds/{operation_key}`; không tạo key mới; amount vẫn giữ budget |
| Cancellation paid | Customer tạo cancellation request; source Care approval qua `/internal/cancellations/approve`; refund approval độc lập |
| Event DEFERRED | giữ inbox payload/source/version; prerequisite đến rồi worker apply; kiểm resource association/signature trước replay |
| Outbox pending | khôi phục Kafka/topics/network rồi publisher retry stable ID; crash sau ACK có thể duplicate |

Simulator HTTP 18104 và Inventory RPC 19104 có query terminal outcome. Các control `/test/*` chỉ thuộc sandbox, không phải API admin production. Source event có signature và authority/resource/version checks. Replay cùng ID nhưng khác payload bị từ chối.

## 4. Restart và dữ liệu

```powershell
docker compose -f services/order-service/docker-compose.test.yml restart api
```

PostgreSQL và Kafka dùng volumes riêng; DB có migrations version lock. Stop stack bằng `docker compose ... down` giữ volumes. Không dùng `down -v` để giải quyết obligation UNKNOWN hoặc xóa evidence.

Forward migrations bảo toàn financial records/registry; down migration ban đầu chủ động từ chối destructive rollback. Snapshot/audit có immutable triggers. Audit HMAC chain local cần external anchoring để chứng minh privileged tail deletion.

## 5. Giới hạn nghiệm thu

Go tests chứng minh resume/replay/rollback/lease và simulator terminal protocol. Production provider, Identity, FEFO, OTP, MS-18 end-to-end và full PITR restore chưa có evidence. `APP_MODE=production` bị từ chối. Không áp tài khoản/secret sandbox vào môi trường nhận tiền thật.

## Packing handoff to Shipping

For the Wave 2 consumer, set `ORDER_SHIPPING_OWNS_PACKING_HANDOFF=true`
and provision a distinct `ORDER_SHIPPING_CALLER_TOKEN` for the Order snapshot
RPC. Set the same token as `SHIPPING_ORDER_INTERNAL_TOKEN` in Shipping, then
configure `SHIPPING_ORDER_GRPC_ENDPOINT`, `SHIPPING_ORDER_CA_FILE` and
`SHIPPING_ORDER_SERVER_NAME` and enable `SHIPPING_PACKING_V2_ENABLED`.
Order still verifies Fulfillment proof and persists the package association.
Shipping creates the shipment after Order returns the frozen eligible snapshot.
Drain existing shipment handoffs before switching creation ownership.


## Pre-merge COD history at Order 19–21

Stop rollout on a migration conflict. A deploy tag alone cannot establish
readiness. Check the running image, restart count and Order connectivity.
During separately authorized recovery, drain checkout and background writes.

1. Take a restricted backup and restore it without workers. Compare with a clean
   canonical installation. Check versions 1–18, including Promotion and Care.
2. Commit 961dd25e shipped COD, staff COD and loyalty at 19–21. Their SQL blobs
   match canonical 20–22. Compare actual types, constraints, indexes, functions,
   triggers, grants and COD records. Verify all Care 19 objects are absent,
   including the approval column and partial index. Stop on partial drift.
3. Run TestPreMergeCODRecoveryRehearsal on disposable PostgreSQL. It models
   adding only the missing Care objects and recognizing the existing loyalty
   schema in one locked transaction. It tests rollback and repeat startup.
   A synthetic fixture cannot prove production schema equivalence.
4. Review the exact forward reconciliation and rollback plan on the restored
   copy. Preserve an audit mapping from historical SQL to canonical versions.
   Never renumber or remove ledger rows, replay COD or loyalty DDL, bypass the
   startup guard or run the rehearsal on production.
5. Before reopening traffic check retained COD and approval records, immutability
   guards, privileges, readiness and Fulfillment connectivity. Reconcile jobs by
   original command key. Avoid replay of accepted tasks. If recovery fails,
   reconcile intervening writes before switching to a restored database with a
   compatible image.

### Read-only Order history check

From the repository root, use a restricted PostgreSQL reader with the Order
database selected and only its trusted schema in the search path. Replace
public below if the service uses a different schema.

```sh
PGOPTIONS='-c default_transaction_read_only=on -c search_path=public -c statement_timeout=5000 -c lock_timeout=1000' \
  psql -X -v ON_ERROR_STOP=1 -f services/order-service/migrations/testdata/order_history_check.sql
```

The single query reports missing versions, unexpected or repeated versions,
and missing or invalid object markers. It reads catalogs and the ledger only.
A missing 22 with missing Care 19 markers is consistent with the old collision.
Stop on any nonempty array or query error. Three empty arrays still require
the full comparison above, including function bodies, index predicates,
financial records, backup restore and application behavior. No result permits
automatic changes to schema or history.
