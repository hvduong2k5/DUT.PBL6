import { Global, Module } from '@nestjs/common';
import { MediaHealthController } from './health.controller';
import { PrismaService } from './prisma.service';

@Global()
@Module({
  controllers: [MediaHealthController],
  providers: [PrismaService],
  exports: [PrismaService],
})
export class PrismaModule {}
