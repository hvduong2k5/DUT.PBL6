import { Injectable } from '@nestjs/common';
import { Prisma } from '@prisma/client';
import * as crypto from 'crypto';

/** Shared AuditRecordEvent contract (packages/events/schemas/audit/v1). */
export const AUDIT_EVENT_TYPE = 'vn.omama.audit.record.v1';
export const AUDIT_EVENT_TOPIC = 'audit.events.v1';
export const AUDIT_EVENT_SOURCE = 'https://omama.vn/services/media-service';
export const AUDIT_AGGREGATE_TYPE = 'AUDIT';
export const AUDIT_ZERO_HASH = '0'.repeat(64);

/** One sensitive media operation exported to the Audit Plane. */
export interface AuditEntry {
  entityType: string;
  entityId: string;
  actorId: string;
  actorRole?: string;
  action: string;
  outcome?: 'SUCCESS' | 'DENIED' | 'FAILED';
  changeReason?: string;
  requestId?: string;
  /** Identifiers, enums and counts only. Never signed URLs or file content. */
  details?: Record<string, unknown>;
  occurredAt?: Date;
}

const PII_KEYS = new Set([
  'email',
  'mail',
  'phone',
  'phonenumber',
  'fullname',
  'name',
  'address',
  'subject',
  'idpsubject',
  'password',
  'token',
  'accesstoken',
  'refreshtoken',
  'secret',
  'signedurl',
  'url',
  'uploadurl',
  'viewurl',
  'downloadurl',
  'ipaddress',
  'ip',
]);

/**
 * Keeps identifiers, enums and counts while dropping personal data and any
 * URL from the exported audit projection.
 */
export function redactAuditValue(value: unknown, depth = 0): unknown {
  if (value === null || value === undefined || depth > 4) {
    return undefined;
  }
  if (typeof value === 'string') {
    if (value.trim() === '' || value.includes('@')) {
      return undefined;
    }
    if (/^https?:\/\//i.test(value)) {
      return undefined;
    }
    return value;
  }
  if (typeof value === 'number' || typeof value === 'boolean') {
    return value;
  }
  if (typeof value === 'bigint') {
    return Number(value);
  }
  if (value instanceof Date) {
    return value.toISOString();
  }
  if (Array.isArray(value)) {
    const out = value
      .map((item) => redactAuditValue(item, depth + 1))
      .filter((item) => item !== undefined);
    return out.length > 0 ? out : undefined;
  }
  if (typeof value === 'object') {
    const out: Record<string, unknown> = {};
    for (const [key, item] of Object.entries(value as Record<string, unknown>)) {
      const normalized = key.toLowerCase().replace(/[_-]/g, '');
      if (
        PII_KEYS.has(normalized) ||
        normalized.endsWith('name') ||
        normalized.endsWith('email') ||
        normalized.endsWith('phone') ||
        normalized.endsWith('address')
      ) {
        continue;
      }
      const sanitized = redactAuditValue(item, depth + 1);
      if (sanitized !== undefined) {
        out[key] = sanitized;
      }
    }
    return Object.keys(out).length > 0 ? out : undefined;
  }
  return undefined;
}

function traceparent(): string {
  return `00-${crypto.randomBytes(16).toString('hex')}-${crypto.randomBytes(8).toString('hex')}-01`;
}

function chainHash(
  prev: string,
  actor: string,
  action: string,
  entityId: string,
  sequence: number,
  at: Date,
  afterState: Record<string, unknown>,
): string {
  const canonical = JSON.stringify(afterState);
  return crypto
    .createHash('sha256')
    .update(
      `${prev}|${actor}|${action}|${entityId}|${sequence}|${at.toISOString()}|${canonical}`,
    )
    .digest('hex');
}

@Injectable()
export class AuditEventWriter {
  /**
   * Appends one AuditRecordEvent to audit_outbox using the caller's
   * transaction. Any later failure rolls the audit row back with the media
   * change; the writer never opens its own connection.
   */
  async record(tx: Prisma.TransactionClient, entry: AuditEntry): Promise<void> {
    if (!tx) {
      throw new Error('media audit: transaction is required');
    }
    if (!entry.entityId || !entry.action) {
      throw new Error('media audit: entityId and action are required');
    }
    const at = entry.occurredAt ?? new Date();
    const previous = await tx.auditOutbox.findFirst({
      where: { aggregateType: AUDIT_AGGREGATE_TYPE, aggregateId: entry.entityId },
      orderBy: [{ createdAt: 'desc' }, { id: 'desc' }],
    });
    let prevHash = AUDIT_ZERO_HASH;
    let sequence = 1;
    if (previous) {
      const previousData = (previous.payload as { data?: { sequence?: number; current_entity_hash?: string } })
        ?.data;
      if (previousData?.current_entity_hash) {
        prevHash = previousData.current_entity_hash;
        sequence = (previousData.sequence ?? 0) + 1;
      }
    }
    const afterState =
      (redactAuditValue(entry.details ?? {}) as Record<string, unknown> | undefined) ?? {};
    const currentHash = chainHash(
      prevHash,
      entry.actorId,
      entry.action,
      entry.entityId,
      sequence,
      at,
      afterState,
    );
    const actorRole =
      entry.actorRole ?? (/^[0-9a-f]{8}-[0-9a-f]{4}-/i.test(entry.actorId) ? 'STAFF' : 'SERVICE');
    const data: Record<string, unknown> = {
      actor_id: entry.actorId,
      actor_role: actorRole,
      ip_address: '',
      action: entry.action,
      entity_type: entry.entityType,
      entity_id: entry.entityId,
      before_state: {},
      after_state: afterState,
      outcome: entry.outcome ?? 'SUCCESS',
      sequence,
      prev_entity_hash: prevHash,
      current_entity_hash: currentHash,
    };
    if (entry.changeReason) {
      data.change_reason = entry.changeReason;
    }
    if (entry.requestId) {
      data.requestId = entry.requestId;
    }
    const event = {
      specversion: '1.0',
      id: crypto.randomUUID(),
      source: AUDIT_EVENT_SOURCE,
      type: AUDIT_EVENT_TYPE,
      subject: `entity:${entry.entityType.toLowerCase()}:${entry.entityId}`,
      time: at.toISOString(),
      datacontenttype: 'application/json',
      traceparent: traceparent(),
      data,
    };
    await tx.auditOutbox.create({
      data: {
        aggregateType: AUDIT_AGGREGATE_TYPE,
        aggregateId: entry.entityId,
        eventType: AUDIT_EVENT_TYPE,
        topic: AUDIT_EVENT_TOPIC,
        payload: event as Prisma.InputJsonValue,
      },
    });
  }
}
