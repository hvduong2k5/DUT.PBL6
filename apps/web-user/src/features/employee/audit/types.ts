export type AuditOutcome = "SUCCESS" | "DENIED" | "FAILED";

export interface AuditFilters {
  from?: string;
  to?: string;
  actor?: string;
  action?: string;
  outcome?: AuditOutcome;
  entityType?: string;
  entityId?: string;
  source?: string;
  requestId?: string;
}

export interface AuditEntrySummary {
  eventId: string;
  occurredAt: string;
  actorId: string;
  actorRole: string | null;
  action: string;
  outcome: AuditOutcome | null;
  entityType: string;
  entityId: string;
  source: string;
  requestId: string | null;
  changeReason: string | null;
  sequence: number | null;
}

export interface AuditEntryDetail extends AuditEntrySummary {
  specVersion: string;
  eventType: string;
  subject: string;
  receivedAt: string;
  traceparent: string | null;
  ipAddress: string | null;
  beforeState: Record<string, unknown> | null;
  afterState: Record<string, unknown> | null;
  prevEntityHash: string | null;
  currentEntityHash: string | null;
}

export interface AuditListResult {
  items: AuditEntrySummary[];
  limit: number;
  offset: number;
  hasMore: boolean;
}

export interface AuditIntegrityOk {
  ok: true;
}

export interface AuditIntegrityBroken {
  ok: false;
  brokenAtSequence: number;
  expectedPrevHash: string | null;
  actualPrevHash: string | null;
}

export type AuditIntegrityResult = AuditIntegrityOk | AuditIntegrityBroken;

export class AuditApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly requestId?: string
  ) {
    super(message);
    this.name = "AuditApiError";
  }
}
