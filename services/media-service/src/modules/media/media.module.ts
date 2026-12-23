import { Module } from '@nestjs/common';
import { AuthModule } from '../auth/auth.module';
import { KafkaModule } from '../kafka/kafka.module';
import { OptimizerModule } from '../optimizer/optimizer.module';
import { StorageModule } from '../storage/storage.module';
import { AuditEventWriter } from './audit-event.writer';
import { AuditOutboxPublisher } from './audit-outbox.publisher';
import { MediaController } from './media.controller';
import { MediaService } from './media.service';

@Module({
  imports: [StorageModule, KafkaModule, OptimizerModule, AuthModule],
  controllers: [MediaController],
  providers: [MediaService, AuditEventWriter, AuditOutboxPublisher],
  exports: [MediaService],
})
export class MediaModule {}
