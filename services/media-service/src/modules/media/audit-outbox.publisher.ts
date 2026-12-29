import { Injectable, Logger, OnModuleDestroy, OnModuleInit } from '@nestjs/common';
import { PrismaService } from '../../prisma/prisma.service';
import { KafkaService } from '../kafka/kafka.service';

const POLL_INTERVAL_MS = 5000;
const BATCH_SIZE = 20;

/**
 * Delivers committed audit_outbox rows to audit.events.v1. The outbox row is
 * written in the business transaction; this publisher only moves committed
 * rows, so a failed publish is retried instead of losing the audit event.
 */
@Injectable()
export class AuditOutboxPublisher implements OnModuleInit, OnModuleDestroy {
  private readonly logger = new Logger(AuditOutboxPublisher.name);
  private timer?: NodeJS.Timeout;
  private running = false;

  constructor(
    private readonly prisma: PrismaService,
    private readonly kafka: KafkaService,
  ) {}

  onModuleInit(): void {
    this.timer = setInterval(() => void this.dispatchPending(), POLL_INTERVAL_MS);
    this.timer.unref?.();
  }

  onModuleDestroy(): void {
    if (this.timer) {
      clearInterval(this.timer);
    }
  }

  async dispatchPending(): Promise<number> {
    if (this.running) {
      return 0;
    }
    this.running = true;
    let published = 0;
    try {
      const rows = await this.prisma.auditOutbox.findMany({
        where: { status: 'PENDING' },
        orderBy: [{ createdAt: 'asc' }, { id: 'asc' }],
        take: BATCH_SIZE,
      });
      for (const row of rows) {
        try {
          await this.kafka.emitEvent(
            row.eventType,
            row.aggregateId,
            row.payload as Record<string, unknown>,
            row.topic,
          );
          await this.prisma.auditOutbox.update({
            where: { id: row.id },
            data: {
              status: 'PUBLISHED',
              publishedAt: new Date(),
              attempts: { increment: 1 },
              lastError: '',
            },
          });
          published += 1;
        } catch (error) {
          const message = error instanceof Error ? error.message : String(error);
          this.logger.warn(`audit outbox ${row.id} publish failed: ${message}`);
          await this.prisma.auditOutbox.update({
            where: { id: row.id },
            data: {
              attempts: { increment: 1 },
              lastError: message.slice(0, 2000),
            },
          });
        }
      }
    } finally {
      this.running = false;
    }
    return published;
  }
}
