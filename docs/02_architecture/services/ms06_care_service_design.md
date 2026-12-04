# MS-06 Care Service - Technical Design Baseline

> Status: **Accepted as implementation baseline for Care Service**  
> Updated: 2026-12-05
> Scope: architecture and implementation direction; no runtime implementation is implied by this document alone.
> Section 16 records the approved disposal workflow, 058-A foundation and default-off 058-B1 planning APIs; physical-completion/result transport remains unimplemented.

## 1. Purpose and source of truth

This document is the technical baseline for `MS-06 care-service`. Implementation, API contracts, database migrations, event schemas, tests, deployment manifests, and runbooks must be checked against it.

Companion documents:

- [Decision log and policy defaults](./ms06_care_service_decision_log.md)
- [Delivery plan and traceability](./ms06_care_service_delivery_plan.md)

Reference requirements:

- [`EPIC_14_Return_Refund.md`](../../01_requirements/epics/EPIC_14_Return_Refund.md)
- [`EPIC_15_Review_Rating.md`](../../01_requirements/epics/EPIC_15_Review_Rating.md)
- [`EPIC_16_Customer_Service.md`](../../01_requirements/epics/EPIC_16_Customer_Service.md)
- [`service_boundary.md`](../service_boundary.md)
- [`bounded_context.md`](../bounded_context.md)
- [`domain_design.md`](../domain_design.md)

When documents conflict, use this order until the repository establishes a global policy:

1. Accepted ADR/decision recorded in the decision log.
2. Approved requirement and business rule.
3. Versioned OpenAPI, Protobuf, and event schema implemented and verified by tests.
4. This technical design.
5. Older high-level diagrams and descriptive documents.
6. Draft/generated frontend contracts.

Draft frontend contracts currently express the desired `fileId` direction, but they are not authoritative until reviewed and committed.

## 2. Service identity and boundaries

| Item | Value |
| --- | --- |
| Service | `MS-06 care-service` |
| Bounded context | `BC-06 Customer Care & Review` |
| Domain type | Supporting Domain |
| HTTP port | `8006` |
| Database | PostgreSQL 16, private database `care_db` |
| Public transport | REST through API Gateway |
| Internal transport | gRPC clients and Kafka |
| Event topic | `care.events.v1` |

Care Service owns:

- support tickets, public messages, internal notes, assignments, priorities, and SLA milestones;
- return cases, return lines, customer evidence, review decisions, returned-goods projections, and refund-obligation projections;
- verified reviews, review versions, moderation, official replies, and rating aggregates;
- metadata for files uploaded for Care purposes;
- Care audit history, idempotency records, inbox records, and outbox events.

Care Service does not own:

- authentication, accounts, roles, or permission definitions;
- order, payment, shipment, inventory, or packing-video state;
- the physical refund execution;
- warehouse inspection or stock disposition;
- notification delivery;
- raw packing video;
- binary file contents stored in object storage.

There are no cross-service database reads or foreign keys. External IDs are soft references accompanied by the minimum immutable snapshot required for audit and display.

## 3. Delivery scope

### 3.1 MVP

The first release includes:

1. Service foundation: configuration, PostgreSQL, migrations, authentication context, authorization, standard errors, idempotency, inbox/outbox, health, logs, metrics, and traces.
2. Internal Media Module: upload session, upload verification, metadata, authorization, and short-lived access URL.
3. Registered-customer Ticket MVP: create, read, public conversation, attachments, and basic state tracking.
4. Agent operations and SLA after the customer flow is stable.
5. Return/refund workflow after the required Order, Inventory, Fulfillment, and Finance contracts are ratified.

### 3.2 Phase 2

- verified reviews, media, moderation, official reply, and rating aggregation;
- richer agent queue, multi-channel conversation, and reporting;
- packing-video investigation flow;
- advanced return shipping and exchange scenarios.

### 3.3 Explicitly excluded from MVP

- AI chatbot, automatic AI triage, or AI-generated replies;
- Elasticsearch;
- Temporal or another workflow engine;
- a separate Media microservice;
- Guest ticket creation without a verified OTP/proof session;
- Care executing refunds or changing inventory;
- Redis unless a measured requirement justifies it;
- exchange/replacement-order orchestration.

## 4. Technology baseline

| Concern | Selection | Notes |
| --- | --- | --- |
| Language | Go | Use the repository-supported stable Go version. |
| Architecture | Clean/Hexagonal | Domain and use cases do not import transport or infrastructure packages. |
| HTTP | `go-chi/chi/v5` | Standard `net/http` middleware model. |
| Validation | `go-playground/validator/v10` plus domain validation | Transport validation never replaces invariants. |
| Database driver | `pgx/v5` | Native PostgreSQL pool and transactions. |
| SQL generation | `sqlc`, if consistent with the Profile Service baseline | Raw SQL remains reviewable. |
| Migration | Repository-standard migration tool | Migrations are owned by Care Service. |
| Messaging | `segmentio/kafka-go` | CloudEvents envelope, synchronous acknowledgements, bounded retries. |
| RPC | `grpc-go` and Protobuf | Care starts as a gRPC client; add a server only for a confirmed consumer. |
| Object storage | SeaweedFS S3-compatible local, S3-compatible production | Private bucket by default; configure internal and public signing endpoints separately. |
| Logging | Zerolog | Structured logs, PII-safe fields. |
| Metrics | Prometheus | Business and infrastructure metrics. |
| Tracing | OpenTelemetry | OTLP export; traces and metrics are required. |
| Tests | Testify and Testcontainers | PostgreSQL, Kafka, and S3-compatible storage integration tests. |

PostgreSQL replaces the MongoDB suggestion in older architecture documents. The reason is the service's need for transactional state transitions, unique and partial indexes, monetary constraints, optimistic concurrency, audit history, idempotency, and transactional outbox processing.

## 5. Target package layout

```text
services/care-service/
├── cmd/server/
├── config/
├── internal/
│   ├── domain/
│   ├── usecase/
│   ├── repository/
│   ├── transport/http/
│   ├── transport/grpcclient/
│   ├── infrastructure/postgres/
│   ├── infrastructure/kafka/
│   ├── infrastructure/storage/
│   ├── infrastructure/telemetry/
│   ├── infrastructure/auth/
│   ├── media/
│   ├── tickets/
│   ├── returns/
│   ├── reviews/
│   └── worker/
├── migrations/
├── tests/
├── Dockerfile
└── README.md
```

Dependency direction:

```text
HTTP/Kafka handler -> application use case -> domain port <- infrastructure adapter
```

Use cases depend on interfaces owned by the domain/application layer, not concrete PostgreSQL, Kafka, S3, or gRPC clients.

## 6. Internal Media Module

### 6.1 Ownership model

Media is an internal Care module, not a standalone microservice. Care owns metadata and business authorization; S3-compatible object storage owns binary objects.

```text
Care PostgreSQL: file ID, owner, purpose, object key, checksum, status, retention
S3-compatible object storage: image, video, PDF binary
```

Packing video is excluded. Care obtains a short-lived packing-video URL from Fulfillment using `GetPackingVideoUrl` after checking the actor's Care permission.

### 6.2 Upload flow

```text
1. Client -> Care: request upload session with purpose, name, MIME, size, checksum
2. Care: authorize, validate policy, create PENDING_UPLOAD media record
3. Care -> client: file_id and short-lived presigned upload URL
4. Client -> S3-compatible storage: upload binary directly
5. Client -> Care: complete upload session
6. Care -> storage: HEAD/stat object and verify size/checksum/type
7. Scanner: mark CLEAN or INFECTED/FAILED
8. Care: READY files may be attached to a ticket, return, or review
```

Business APIs receive `file_id`; they never accept arbitrary evidence URLs as authoritative input.

### 6.3 Media states

```text
PENDING_UPLOAD -> UPLOADED -> SCANNING -> READY -> ATTACHED
       |             |           |
       +-------------+-----------+-> REJECTED

unattached PENDING_UPLOAD/UPLOADED/SCANNING/READY/REJECTED -> EXPIRED -> DELETED
```

`ATTACHED` means the file has an immutable business reference. A file can have multiple authorized references only when its purpose policy explicitly permits it.
The original upload deadline cannot be renewed through idempotent replay. A cleanup worker
first commits the `EXPIRED` tombstone, then removes the object and marks the record `DELETED`;
failed object deletion remains retryable without ever selecting `ATTACHED` evidence.

### 6.4 Planned endpoints

```http
POST   /api/v1/media/upload-sessions
POST   /api/v1/media/upload-sessions/{file_id}/complete
GET    /api/v1/media/{file_id}/access
DELETE /api/v1/media/{file_id}
```

The delete endpoint removes an unattached upload or requests deletion. It must not physically remove evidence under retention or legal hold.

### 6.5 Access URLs

Private objects remain private. After authorization, Care returns a signed download URL with a short TTL. Do not persist signed URLs, log their full query string, or return raw bucket/object credentials.

Cloudinary may be added later behind the storage interface. Even then, the public business contract remains `file_id`; provider asset IDs and delivery URLs remain adapter details.

## 7. Ticket domain

### 7.1 Aggregate and entities

- `SupportTicket` aggregate root;
- `TicketMessage` for customer-visible conversation;
- `TicketInternalNote` stored separately from public messages;
- `TicketAssignment` and assignment history;
- `TicketSLAMilestone` for first response and resolution;
- media references using Care `file_id`.

### 7.2 State machine

```text
NEW -> TRIAGED -> ASSIGNED -> IN_PROGRESS
                            -> WAITING_CUSTOMER
                            -> WAITING_INTERNAL
WAITING_* -> IN_PROGRESS
IN_PROGRESS/WAITING_* -> RESOLVED -> CLOSED
RESOLVED -> IN_PROGRESS (reopen within policy window)
```

Every transition has an actor, reason, timestamp, previous state, new state, and optimistic version.

### 7.3 Core invariants

- A customer sees only tickets they own.
- Internal notes are never returned through customer DTOs or notification payloads.
- Assignment and transition permissions are evaluated independently.
- Linking an order requires proof of ownership from the Order contract.
- Snapshots have `captured_at` and never impersonate current source state.
- Create/message/action requests are idempotent.
- Concurrent assignment or status updates use compare-and-swap/version checks.

## 8. Return and refund domain

### 8.1 Separate lifecycles

Do not use one status for the entire workflow.

Return case:

```text
REQUESTED -> NEEDS_INFORMATION -> REVIEWING -> APPROVED | PARTIALLY_APPROVED | REJECTED
APPROVED/PARTIALLY_APPROVED -> IN_FULFILLMENT -> COMPLETED
REJECTED/COMPLETED -> CLOSED
```

Returned goods:

```text
NOT_REQUIRED | AWAITING_CUSTOMER_SHIPMENT -> IN_TRANSIT -> RECEIVED -> INSPECTED
```

Refund obligation:

```text
NOT_REQUIRED | PENDING_APPROVAL -> APPROVED -> REQUESTED -> PROCESSING
PROCESSING -> SUCCEEDED | FAILED
FAILED -> REQUESTED (controlled retry)
```

Warehouse disposition is owned by Inventory and projected into Care:

```text
QUARANTINE | DISPOSE | RETURN_TO_VENDOR | RESTOCKABLE
```

Returned food is never made sellable automatically. Inventory must explicitly decide disposition; the default is quarantine.

### 8.2 Core invariants

- A return references immutable `order_line_id`, not only SKU.
- Requested quantity cannot exceed purchased quantity minus active/completed return quantities.
- Refund cannot exceed the authoritative refundable ceiling supplied by Order/Payment.
- Care stores the approved amount but does not calculate discount, tax, loyalty, or multi-capture allocation independently.
- Approval, returned goods, refund execution, payment, shipment, and order are distinct histories.
- Sales Manager permission is required for refund approval.
- Every financial decision has immutable audit evidence.
- Redelivery of commands/events must not create duplicate cases, inspections, stock changes, or refunds.

## 9. Review domain

Review is Phase 2.

### 9.1 Aggregate and entities

- `Review` aggregate root;
- `ReviewVersion` for customer edits;
- `ReviewMedia` for independently moderated media;
- `ReviewReply` for official response;
- `ReviewModerationDecision`;
- rebuildable `ProductRatingAggregate`.

### 9.2 Lifecycle

```text
ELIGIBLE_ORDER_LINE -> PUBLISHED -> HIDDEN_POLICY -> PUBLISHED (restored)
```

Media may remain hidden while the review text is public. A hidden review does not contribute to public rating aggregates.

### 9.3 Core invariants

- Eligibility comes from an Order-owned eligibility contract, not a client-supplied flag.
- Rating is an integer from 1 to 5.
- One review exists per customer and immutable order line.
- Edits create a version and do not reset the edit window.
- `verified` is derived and cannot be edited by customers or staff.
- Public DTOs never expose order ID, contact data, or full customer identity.
- Moderation and official replies use optimistic concurrency and audit history.

## 10. Persistence model

Planned table groups:

| Module | Tables |
| --- | --- |
| Platform | `idempotency_records`, `inbox_events`, `outbox_events`, `audit_logs` |
| Media | `media_files`, `media_references`, `media_scan_results` |
| Ticket | `support_tickets`, `ticket_messages`, `ticket_internal_notes`, `ticket_assignments`, `ticket_status_history`, `ticket_sla_milestones` |
| Return | `return_cases`, `return_case_lines`, `return_evidence`, `return_decisions`, `return_decision_lines`, `return_status_history`, `returned_goods_tracking`, `refund_obligations`, `refund_status_history` |
| Review | `reviews`, `review_versions`, `review_media`, `review_replies`, `review_moderation`, `product_rating_aggregates`, `review_eligibility_projection` |

Persistence rules:

- UUID v7-compatible IDs generated by the application;
- `TIMESTAMPTZ` in UTC;
- money stored as integer minor units plus ISO currency code, never floating point;
- external IDs stored as strings/UUIDs without cross-database foreign keys;
- database check constraints for finite states and rating range;
- unique/partial indexes for active-return and review uniqueness rules;
- `version` columns for optimistic concurrency;
- no hard deletion of audit, decisions, messages, or evidence references;
- JSONB only for bounded snapshots or provider-specific metadata, not as a substitute for the domain model.

## 11. Planned HTTP surface

Exact OpenAPI is produced during the contract phase. The target surface is:

Customer:

```http
POST /api/v1/media/upload-sessions
POST /api/v1/media/upload-sessions/{id}/complete
GET  /api/v1/media/{file_id}/access

POST /api/v1/tickets
GET  /api/v1/tickets
GET  /api/v1/tickets/{ticket_id}
POST /api/v1/tickets/{ticket_id}/messages

POST /api/v1/returns
GET  /api/v1/returns
GET  /api/v1/returns/{return_id}
POST /api/v1/returns/{return_id}/supplements

POST  /api/v1/reviews
GET   /api/v1/reviews/products/{product_id}
PATCH /api/v1/reviews/{review_id}
```

Staff/admin:

```http
GET  /api/v1/admin/tickets
GET  /api/v1/admin/tickets/{ticket_id}
POST /api/v1/admin/tickets/{ticket_id}/assign
POST /api/v1/admin/tickets/{ticket_id}/transitions
POST /api/v1/admin/tickets/{ticket_id}/messages
POST /api/v1/admin/tickets/{ticket_id}/internal-notes

GET  /api/v1/admin/returns
GET  /api/v1/admin/returns/{return_id}
POST /api/v1/admin/returns/{return_id}/request-information
POST /api/v1/admin/returns/{return_id}/decisions
POST /api/v1/admin/returns/{return_id}/packing-video-access

GET  /api/v1/admin/reviews
POST /api/v1/admin/reviews/{review_id}/moderation
POST /api/v1/admin/reviews/{review_id}/reply
```

All retryable create/action endpoints require `Idempotency-Key`. Customer identity and permissions come from trusted gateway/JWT context, never request-body role fields.

## 12. Integration contracts

### 12.1 Synchronous dependencies

Order must expose a Care-oriented query/eligibility contract containing:

- order ownership result;
- immutable order line ID;
- product/SKU snapshot and purchased quantity;
- delivered/completed/eligibility timestamp;
- active/returned quantities;
- paid amount and maximum refundable amount per line;
- currency and original payment reference;
- return/review eligibility result and machine-readable rejection reasons.

Fulfillment provides `GetPackingVideoUrl` with short TTL. Authorization identity should be passed in trusted metadata; Care must not assert a role supplied by the browser.

Profile may be queried only for the minimum customer display data permitted for the use case. Care should prefer identity claims or a snapshot supplied by the owning service when possible.

### 12.2 Asynchronous dependencies

Care publishes planned CloudEvents to `care.events.v1`, including:

- ticket created/status changed/assigned and metadata-only SLA near-breach/breached alerts;
- return requested/approved/rejected;
- returned-goods inspection requested when the integration contract assigns that command to Care;
- refund obligation requested;
- review submitted/updated/moderated.

Care consumes, subject to ratified schemas:

- order delivery/completion and eligibility-relevant events;
- shipment failure/delivery events;
- returned-goods inspection results from Inventory/Fulfillment;
- refund processed/failed results from the refund-executing service.

Every producer write uses a transactional outbox. Every consumer uses an inbox/processed-event record and idempotent state transition. Poison messages use bounded retries and DLQ; replay procedures belong in the runbook.

The existing `ReturnTicketApprovedEvent` lacks line-level approved quantities and refund ceiling/amount details. It must be versioned before implementation relies on it.

## 13. Security and privacy

- Authorize by permission and resource scope, not role name alone.
- Verify customer ownership for every ticket, return, review, and media reference.
- Use private object buckets and short-lived signed URLs.
- Enforce upload purpose, content type, actual detected type, size, checksum, scan result, and ownership.
- Do not log tokens, signed URL query strings, bank account details, full addresses, or evidence contents.
- Separate public messages from internal notes in storage, repository methods, DTOs, and tests.
- Record access to packing video and sensitive evidence.
- Encrypt sensitive provider/payment references where required by the platform policy.
- Retention and legal hold override user-requested deletion.

## 14. Reliability and observability

Required endpoints:

```http
GET /health/live
GET /health/ready
GET /metrics
```

Required telemetry fields:

- request ID, trace ID, correlation ID;
- actor ID where permitted;
- aggregate type and ID;
- event ID/type;
- operation, duration, result, and stable error code.

Required business metrics include:

- ticket backlog and SLA breaches;
- return decision latency;
- refund pending/failed counts;
- media upload/scan failures;
- outbox backlog and Kafka consumer lag;
- review moderation backlog when Phase 2 is enabled.

The SLA alert worker polls only incomplete, unpaused milestones on non-terminal tickets.
It atomically records `near_breach_alerted_at` or `breach_alerted_at` with a metadata-only
outbox event while holding a row lock. This makes repeated polls and concurrent service
instances duplicate-safe; Notification remains responsible for delivering staff alerts.

## 15. Conformance rule

Any implementation that changes a boundary, lifecycle, ownership rule, public contract, event responsibility, persistence technology, or security policy must update the decision log first. Code and contracts must reference the relevant decision/work-item IDs in pull-request descriptions and tests.

## 16. Post-examination disposition workflow - CARE-RETURN-057/058

Status: **Workflow approved; CARE-RETURN-058-A/B1 implemented locally**, 2026-12-05.
Inventory migration 000014 adds private immutable disposal evidence and startup
verification. 058-B1 adds default-off native planning/decision APIs and dedicated
permission catalogue, without grants. No completion API, publisher, Care projection,
stock write or financial rule is added. Candidate peer fields below are not a
ratified wire contract. See the decision register before 058-B2/C.

### 16.1 Verified starting point and integration gap

| Existing capability | Current meaning | Not provided |
| --- | --- | --- |
| Inventory return registration/custody | Exact Care approval scope, warehouse, received retail-unit counts and immutable receipt | Sellable stock, batch allocation or disposition authority |
| Inventory examination | Immutable counts partitioning that receipt into intact/damaged/undetermined; `RECORDED_PENDING_DISPOSITION`, `QUARANTINE` | Food-safety approval, execution of disposal or refund eligibility |
| Inventory examination outbox and Care inbox | Retained factual examination event, scoped projection and audited employee reads | A disposition producer, disposition journal/consumer or completed-disposal evidence |
| Existing `inventory-qc-release` | DB-operator-authorized release of a real quarantined batch, verified dates/version/warehouse, stock-related guards | An employee Return workflow or mapping from returned retail units to that batch |
| Care `returned_goods_tracking` legacy schema | Contains disposition labels including DISPOSE/RETURN_TO_VENDOR/RESTOCKABLE | Authorization or integration merely because an enum value exists |

Evidence: Inventory `internal/returninspection/{goods,examination,examination_store}.go`
and `internal/qc/release.go`; Care migration 000003 and examination read/projection.
Returned units have not been added to sellable inventory by these paths. Do not
deduct them a second time from storefront stock when recording physical disposal.
Matching SKU alone cannot prove original lot, custody chain, expiry or safety.

### 16.2 Approved additive MVP, not automatic approval

Keep the original custody/examination evidence unchanged. Add a separate Inventory
handling journal for the exact inspection and warehouse. Approved sequence:

1. Record a handling **proposal**; it has no physical or stock effect.
2. A different manager-authorized employee approves or rejects that proposal.
   Approval alone never records completed disposal.
3. After approval and physical execution, warehouse staff records a completion
   attestation with record/reference, reason, actor and timestamps. Attachments
   are not mandatory; this is audited human evidence, not independently verified
   destruction. The inactive foundation currently restricts completion to the
   original proposer; reassignment is not implemented and must be reviewed before
   supporting another executor.
4. Later publish only Inventory's committed factual result. Care displays its source,
   scope, revision, quantities and timestamp without claiming independent proof.

No sellable restock, rework, vendor return, warehouse transfer, inventory batch
creation, price/cost allocation or stock-ledger adjustment in this slice. An
entirely held record remains pending handling, not a completed return. A disposal
proposal/approval must never be presented as goods already destroyed.

### 16.3 Recorded product decisions

| Gate | Recommended proposal | Alternatives and impact | Current status |
| --- | --- | --- | --- |
| D57-A: scope | Additive Inventory quarantine/physical-disposition capability; no sellable restock in this proposed slice | Restock would require a separate batch/safety/stock-owner contract, not reuse of batch QC | User authorizes planning and implementing the Inventory addition; no restock expansion requested |
| D57-B: authority | Warehouse worker proposes disposal; a different manager-authorized employee approves/rejects; warehouse separately attests physical completion | This is post-examination handling, not another customer Return approval | Accepted by user on 2026-12-05; native planning/decision authorization implemented in B1, completion remains B2 |
| D57-C: evidence | Employee attestation with retained record/reference, actor, reason and occurrence time; attachments not mandatory | Arbitrary URLs or an unverified file ID are never proof; verified attachments can be a separate additive slice | Accepted by user on 2026-12-05; private journal implemented, authenticated runtime not implemented |
| D57-D: development/release approval | User explicitly authorizes additive Inventory development in this branch | This does not authorize changes to existing QC/stock policy, deployment or physical acceptance | Development authorized; inactive foundation implemented; production acceptance remains separate |

The customer's Return request and Care's approval are distinct from warehouse
handling. The accepted maker/checker control applies to the disposal proposal,
not a second person creating the customer's Return. Manager/worker are assignment
bundles, not authorization checks: a Care approver does not inherit Inventory
disposal authority. Dedicated permissions and exact warehouse checks are required
before exposing commands. Actor IDs stored by SQL are not authentication.

Intact is not a safety verdict. No examination category is relabelled. An explicit
proposal may select physically received units, including undetermined ones, but
never shortages. Only separately approved and attested execution counts as disposed;
remaining quantities stay quarantined, not implicitly refundable or safe.

### 16.4 Candidate invariants for an approved implementation

- Inventory owns the handling command, physical-result journal and publisher.
  Care cannot submit a restock/disposal instruction under its service read token.
- Bind request, goods receipt, inspection ID/revision, case, immutable decision
  ID/version, order, reverse shipment, scope hash and exact warehouse. Lock the
  current retained scope/receipt/examination while committing a new handling fact.
- Use a separate immutable proposal ID and confirmation/result ID. A proposal is
  not a result. Record expected aggregate revision and authenticated actor; reject
  stale scope, wrong warehouse or changed immutable examination evidence.
- Quantities remain integer retail units, per unique case_line_id, at most int32,
  with the complete original line set including zeros. Do not reuse kg/gram/raw
  material conversions from Procurement.
- Recommended result model is a **cumulative snapshot**, not a quantity delta:
  `disposed_quantity + quarantined_quantity = received_quantity` for every line,
  bounded by the immutable examination/receipt. Missing physical units are not
  invented. Disposed counts may not decrease in later revisions; contradictory
  corrections require an explicit reviewed exception procedure, not row edits.
- Quantity categories must be reconciled against the inspection. Do not relabel
  original intact/damaged/undetermined counts or dispose unspecified units merely
  to make totals balance. If per-category disposition allocation is required by
  Inventory, ratify that representation before stabilizing a schema.
- Serialize by inspection/warehouse and actor/key command namespace. Normalize
  before hashing; matching retry returns the frozen original result only after
  current authorization. Changed command/actor/key ownership conflicts; no TTL on
  evidence needed to prove replay. A timeout is not proof of no physical action.
- Journal, private audit, immutable result, outbox identity and initial delivery
  enrollment commit in one transaction. Publication acknowledgement never means
  Care applied the result or that a refund occurred.
- Hold/no-local-result is not proof that no warehouse action occurred. Source
  reconciliation is required before repeating an uncertain irreversible action.

### 16.5 Candidate peer result and Care ingestion

Do not publish or reserve a canonical event name/topic/version before ratification.
A future result should carry only these minimum categories:

| Category | Candidate fields/meaning |
| --- | --- |
| Envelope | Versioned event ID, Inventory source/type, case partition/subject, committed timestamp and valid correlation/trace context |
| Binding | request_id, goods_receipt_id, inspection_id, inspection_revision, case_id, decision_id/version, order_id, reverse_shipment_id, scope_hash, warehouse_id |
| Source result | disposition_record_id, aggregate revision and previous revision, occurrence/recorded timestamps, completed factual outcome distinct from a proposal |
| Quantity snapshot | Complete unique case_line_id set, cumulative disposed and remaining quarantined quantities, explicit unresolved categories if ratified |
| Exclusions | No staff identity, private reason, command/idempotency evidence, attachment URL, credentials, customer contact, payment reference, approved/refundable amount or stock write instruction |

The accepted employee attestation without mandatory verified files must be represented
truthfully in Inventory's private retained evidence. Care must not report
"system-verified destruction" from an operator attestation alone. The peer
projection should identify the nature of the source assertion if product needs
that distinction; do not invent an unsupported proof certificate.

Care must use a new separately gated durable inbox and projection, not overwrite
the examination observation or expand its v1 payload. Enforce exact source/scope,
size/privacy/closed-field bounds, canonical event identity/hash and event-ID
collision rejection. Same original event is idempotent; conflicting aliases are
retained for investigation. A cumulative snapshot is replaced after validation,
never added to the previous quantities. Enforce the agreed contiguous revision
chain; missing prerequisites/revision gaps remain pending with bounded retry and
safe reconciliation, not empty success or silent latest-wins skipping.

Commit inbox APPLIED, source projection and minimal system audit atomically.
Wrong/missing/stale scope, stock-release labels or financial claims are rejected,
not interpreted as a new case status. Staff display later needs independent
read permission, current employee checks and audited minimal reads. No attachment
or staff-private details leak into customer-facing responses.

### 16.6 Authority, contracts and rollout prerequisites

058-B1 implements these catalogue names without assigned grants:
`RETURN_GOODS_DISPOSITION_VIEW`, `RETURN_GOODS_DISPOSITION_PROPOSE`,
`RETURN_GOODS_DISPOSITION_APPROVE`. `RETURN_GOODS_DISPOSITION_COMPLETE` remains
an unimplemented candidate for 058-B2, not an assigned permission or exposed API.
Write checks must enforce the stored warehouse
and the chosen maker/checker rule. Current writes require exact WAREHOUSE, not
GLOBAL authority; any future expansion requires explicit owner approval.
Existing receive/inspect/VIEW permissions and ADMIN role
names must not automatically authorize destruction. Do not grant privileged writes
to every ADMIN or reuse the batch QC database role as an employee permission.

After approval, define native REST operations in admin-draft-planned and the admin
state matrix **before implementation**, then promote only when authority, evidence,
examples and contract tests are stable. Define versioned private peer schemas,
topic ACLs, retention/immutability, independent default-off producer/consumer/read
flags and reviewed migration allocations. Identity/Web allowlists must be added
explicitly; never widen an existing generic proxy regex. No such operation or
publisher is introduced by 057.

### 16.7 Independence from refund and acceptance checklist

This proposal does not change CARE-RETURN-007's inspection prerequisite or
CARE-RETURN-008's authoritative ceiling. It does **not** add a new rule requiring
physical destruction before a customer refund. Disposition alone does not create
a refund obligation, determine refundable quantity, close a case or certify
payment. Refund responsibility, reservation/amount/result and exception handling
remain subject to 060 and CARE-RETURN-012 ratification.

The D57-B choice is recorded above; implement the missing Inventory producer/journal
separately from Care ingestion. Required
future tests include wrong warehouse/actor/scope, maker/checker policy, absent or
invalid evidence, concurrent confirmation, lost acknowledgement and exact replay,
quantity overflow/partial/undetermined cases, unchanged examination/stock/refund
state, atomic rollback on audit/outbox failure, event identity collisions,
revision gaps/out-of-order delivery and audited read privacy. Staging/physical
warehouse acceptance is separate from isolated contract tests.

### 16.8 Authorized development sequence and current checkpoint

1. **058-A - Inventory foundation:** allocate the next free migration after
   checking current dev/branch history; add an independent immutable handling
   journal, command evidence and audit. Bind current
   receipt/examination/warehouse and quantities transactionally. Do not change
   historical examination SQL, batches, stock balances or existing QC release.
2. **058-B - Native authority and contract:** define the accepted staff-command
   policy in shared API/state contracts before code, add dedicated permission
   catalogue entries without automatic privileged role grants, and expose only
   separately default-off authenticated scoped operations with original-command
   idempotency, optimistic version and safe errors. No runtime authority is granted
   simply by deploying the foundation.
3. **058-C - Source transport and Care projection:** stabilize a private factual
   result event, add separate gated outbox delivery and a durable Care inbox with
   exact binding, identity/hash dedupe, revision checks and atomic audit. Do not
   repurpose the examination v1 event or emit a refund command.
4. **059 - Workbenches:** extend warehouse handling and Care read-only visibility
   through explicit Identity/Web allowlists, using current sessions and dedicated
   permissions. A confirmation records an attested physical act; it does not
   physically destroy goods or prove the act independently.
5. **Acceptance:** isolated PG concurrency/replay/audit/outbox/quantity tests,
   producer-consumer contracts and HTTP chain, then separately authorized staging
   and warehouse acceptance. Keep production gates off until that acceptance.

**058-A implemented:** migration 000014 adds command/proposal/decision/completion/
audit tables, append-only and no-truncate guards, atomic audit enrollment, exact
receipt/examination/warehouse binding, sequential proposal revisions, actor/key
uniqueness and cumulative completed-quantity ceilings. Only one unresolved proposal
per inspection is permitted. Rejected proposals release the next revision.
Completion attests the whole approved proposal; a proposal may select a subset of
received units, but uncertain/partial physical execution must not be marked complete
or resubmitted blindly. No partial-completion/reassignment operation exists yet.

Startup Verify checks required columns, exact guard bodies and enabled trigger
attributes; the matching migration job must precede binary startup even while
features are inactive. Populated journals block rollback. PostgreSQL tests cover
concurrency, missing audit rollback, actor separation, quantities, tampering and
unchanged examination/stock/event state. No native repository/HTTP write port,
permission catalogue/grant, frozen API replay response, result outbox, publisher
or Care projection is implemented by this foundation. Those remain 058-B/C.
Future result/outbox enrollment must be atomic before enabling completion APIs
or publication. Proposal revisions include rejected plans and are **not** the
contiguous future peer-result revision chain.

These subdivisions add the missing Inventory side requested by the user; they do
not silently change another service's existing QC, stock or refund policy.

**058-B1 implemented:** native GET `/disposal`, POST `/disposal-proposals` and
POST `/disposal-proposals/{proposalID}/decision` under the existing pinned request
prefix, private listener and independent default-off flag. Shared stable contracts
and state matrix define minimal safe responses. VIEW is GLOBAL/exact WAREHOUSE;
PROPOSE/APPROVE writes are exact WAREHOUSE only. A different actor must decide.
JWT verification precedes both writes and replay; no live IAM introspection is
claimed. Identity V38 seeds catalogue only. New Inventory 000015 records immutable
read/replay audit; command, stage and original audit remain atomic in 000014.
Hash canonical sorted commands; serialize actor/key then request; require current
proposal revision for new writes. Replay returns the original frozen command
receipt, not latest mutable status. Read exposes bounded latest-plan/remaining
counts with internal proposal rationale for the scoped reviewer, without actor,
decision-reason/key/hash details. No rationale in command receipts/errors/peer events.
No completion route or
permission, generic proxy widening, UI, stock/refund effect or activation.

Next **058-B2** must implement physical-completion attestation together with an
atomic retained result/outbox contract before exposing execution. **058-C** then
provides gated source delivery and Care projection. Source proposal revisions
must not be mistaken for contiguous published result revisions.

