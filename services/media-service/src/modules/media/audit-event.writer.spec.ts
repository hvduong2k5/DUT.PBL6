import * as fs from 'fs';
import * as path from 'path';
import {
  AUDIT_EVENT_TYPE,
  AUDIT_EVENT_TOPIC,
  AUDIT_ZERO_HASH,
  AuditEntry,
  AuditEventWriter,
} from './audit-event.writer';

const sharedSchemaPath = path.resolve(
  process.cwd(),
  '../../packages/events/schemas/audit/v1/audit_record.event.json',
);

function loadSharedAuditSchema(): Record<string, any> {
  return JSON.parse(fs.readFileSync(sharedSchemaPath, 'utf8'));
}

/** Walks required/properties/type/enum/pattern from the shared JSON schema. */
function validateAgainstSchema(value: any, schema: Record<string, any>, pointer: string): void {
  if (Array.isArray(schema.enum) && !schema.enum.includes(value)) {
    throw new Error(`${pointer}: ${JSON.stringify(value)} is not one of ${schema.enum}`);
  }
  if (schema.type) {
    const actual = Array.isArray(value) ? 'array' : value === null ? 'null' : typeof value;
    const expected = schema.type === 'integer' ? 'number' : schema.type;
    if (actual !== expected || (schema.type === 'integer' && !Number.isInteger(value))) {
      throw new Error(`${pointer}: ${actual} does not have type ${schema.type}`);
    }
  }
  if (schema.pattern && typeof value === 'string' && !new RegExp(schema.pattern).test(value)) {
    throw new Error(`${pointer}: ${value} does not match ${schema.pattern}`);
  }
  if (value === null || typeof value !== 'object' || Array.isArray(value)) {
    return;
  }
  for (const name of schema.required ?? []) {
    if (!(name in value)) {
      throw new Error(`${pointer}: missing required property ${name}`);
    }
  }
  for (const [name, child] of Object.entries(schema.properties ?? {})) {
    if (name in value) {
      validateAgainstSchema(value[name], child as Record<string, any>, `${pointer}.${name}`);
    }
  }
}

function auditEntry(overrides: Partial<AuditEntry> = {}): AuditEntry {
  return {
    entityType: 'MEDIA_FILE',
    entityId: 'file-1',
    actorId: '11111111-1111-1111-1111-111111111111',
    action: 'UPLOAD_SESSION_CREATED',
    details: {
      upload_session_id: 'sess_1',
      purpose: 'CATALOG_PRODUCT',
      access_level: 'PRIVATE_RESTRICTED',
      size_bytes: 2048,
    },
    ...overrides,
  };
}

function fakeTx(previous: any = null) {
  return {
    auditOutbox: {
      findFirst: jest.fn().mockResolvedValue(previous),
      create: jest.fn().mockResolvedValue({}),
    },
  } as any;
}

describe('AuditEventWriter', () => {
  it('matches the shared schema and redacts PII and signed URLs', async () => {
    const tx = fakeTx();
    await new AuditEventWriter().record(
      tx,
      auditEntry({
        details: {
          upload_session_id: 'sess_1',
          purpose: 'REFUND_EVIDENCE',
          file_name: 'customer-package.jpg',
          customer_name: 'Nguyen Van A',
          email: 'customer@example.com',
          phone: '0909123456',
          address: '123 Secret Street',
          view_url: 'https://minio.local/om-private/file-1?X-Amz-Signature=secret',
          size_bytes: 1024,
        },
      }),
    );

    const created = tx.auditOutbox.create.mock.calls[0][0].data;
    expect(created.eventType).toBe(AUDIT_EVENT_TYPE);
    expect(created.topic).toBe(AUDIT_EVENT_TOPIC);
    expect(created.aggregateId).toBe('file-1');
    validateAgainstSchema(created.payload, loadSharedAuditSchema(), '$');

    const serialized = JSON.stringify(created.payload);
    for (const pii of [
      'customer-package.jpg',
      'Nguyen Van A',
      'customer@example.com',
      '0909123456',
      '123 Secret Street',
      'X-Amz-Signature',
    ]) {
      expect(serialized).not.toContain(pii);
    }
    expect(created.payload.data.after_state.purpose).toBe('REFUND_EVIDENCE');
    expect(created.payload.data.after_state.size_bytes).toBe(1024);
  });

  it('continues the per-entity SHA-256 chain', async () => {
    const writer = new AuditEventWriter();
    const firstTx = fakeTx();
    await writer.record(firstTx, auditEntry());
    const first = firstTx.auditOutbox.create.mock.calls[0][0].data.payload;
    expect(first.data.sequence).toBe(1);
    expect(first.data.prev_entity_hash).toBe(AUDIT_ZERO_HASH);

    const secondTx = fakeTx({ payload: first });
    await writer.record(secondTx, auditEntry({ action: 'UPLOAD_SESSION_COMPLETED' }));
    const second = secondTx.auditOutbox.create.mock.calls[0][0].data.payload;
    expect(second.data.sequence).toBe(2);
    expect(second.data.prev_entity_hash).toBe(first.data.current_entity_hash);
    expect(second.data.current_entity_hash).not.toBe(first.data.current_entity_hash);
  });

  it('propagates an outbox failure so the caller transaction rolls back', async () => {
    const tx = fakeTx();
    tx.auditOutbox.create.mockRejectedValue(new Error('outbox unavailable'));
    await expect(new AuditEventWriter().record(tx, auditEntry())).rejects.toThrow(
      'outbox unavailable',
    );
  });

  it('rejects an entry without an entity or action', async () => {
    await expect(
      new AuditEventWriter().record(fakeTx(), auditEntry({ action: '' })),
    ).rejects.toThrow('entityId and action are required');
  });
});
