# MS-06 Care - Refund Flow Design (CARE-RETURN-060..065)

> Status: **Proposed, implementation in progress**
> Supersedes the open question in `CARE-RETURN-012`. Care and Order are owned by the same
> team for this work, so both sides are specified here and shipped in separate commits.

## 1. Decision

Care decides *whether and how much*. Order owns *money*. Care never stores bank details and
never executes or confirms a refund by itself.

Order already has a complete manual-refund pipeline (receipt budget, FINANCE approval with
beneficiary, executor claim/start, evidence, maker-checker). The original hook that read
approvals from Care (`SEPAY_CARE_URL`) was never deployed. Instead of turning Care into an
approval authority that would have to hold beneficiary data, Care files a **refund request**
and Order's FINANCE staff turn it into the existing approval.

```text
Care decision (manager)  ->  refund_obligation PENDING_APPROVAL
Inventory examination    ->  observation projected in Care        (goods received + examined)
Care worker              ->  POST Order /internal/care/refund-requests   (obligation REQUESTED)
Order FINANCE            ->  existing approval (beneficiary) -> accept -> execute -> verify
Care worker              ->  GET  Order /internal/care/refund-requests/{id}  (poll)
                              REQUESTED -> PROCESSING -> SUCCEEDED | FAILED
```

## 2. Obligation lifecycle (Care, `refund_obligations`)

| Status | Meaning | Entered when |
| --- | --- | --- |
| `NOT_REQUIRED` | Approved amount is 0 | Decision with zero approved total |
| `PENDING_APPROVAL` | Waiting for the physical return to be examined | Decision with `return_required=true` and amount > 0 |
| `APPROVED` | Eligible to be requested from Order | Refund-without-return decision, or examination observation exists |
| `REQUESTED` | Order accepted the request (idempotent by obligation id) | Request worker succeeded |
| `PROCESSING` | An Order approval/refund obligation exists, money not yet verified sent | Poll saw `APPROVAL_CREATED` / `IN_PROGRESS` |
| `SUCCEEDED` | Order reports `FULFILLED` (verified sent) | Poll |
| `FAILED` | Order reports `CANCELLED` or rejects permanently | Poll / permanent 4xx |

Rules:
- One obligation per decision (`uq_refund_obligation_decision`), amount never above the
  decision's authoritative ceiling.
- Examination observation gates release only; Care does not shrink the amount from damaged
  quantities in this slice. FINANCE sees the amount and examination when approving.
- `refund_status_history` records every transition with actor/event id and reason.
- Care state `SUCCEEDED` is set only from Order's canonical result, never locally.

## 3. Order contract (new, internal, token protected)

`POST /internal/care/refund-requests` - header `X-Internal-Token` (dedicated Care refund
token), `X-Idempotency-Key` = obligation id. Body: `request_id`, `case_id`, `decision_id`,
`order_id`, `amount_minor`, `currency` (`VND`). Same key + same body replays; same key +
different body -> 409. Order validates: order exists, paid through exactly one receipt,
`amount_minor` within the receipt's remaining refundable budget. Creates no money movement.

`GET /internal/care/refund-requests/{request_id}` -> `state` in
`REQUESTED | APPROVAL_CREATED | IN_PROGRESS | FULFILLED | CANCELLED`, plus `refund_id`
when one exists. The state is derived from Order's own approval/refund rows.

FINANCE links an approval to a request by passing `care_request_id` to the existing
approval creation; Order rejects the link if receipt or amount differ from the request.

## 4. Slices

1. Care: obligation creation, gating, history, tests (this branch, first commit).
2. Order: migration, request intake/read, approval link, tests, contract docs.
3. Care: Order client, request worker, poll worker, recovery from lost responses.
4. Care: staff read API, Identity relay, Web panel; metrics and runbook.

Out of scope: partial refund by damaged quantity, refund to a different method, guest
orders, executing refunds from Care.
