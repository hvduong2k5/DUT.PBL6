import { randomUUID } from 'node:crypto';
import { Controller, Get, HttpCode, HttpStatus, ServiceUnavailableException } from '@nestjs/common';
import { PrismaService } from './prisma.service';

@Controller('health')
export class MediaHealthController {
  constructor(private readonly prisma: PrismaService) {}

  @Get('ready')
  @HttpCode(HttpStatus.NO_CONTENT)
  async ready(): Promise<void> {
    try {
      await this.prisma.$queryRaw`SELECT 1`;
    } catch {
      throw new ServiceUnavailableException({
        code: 'MEDIA_DATABASE_UNAVAILABLE',
        message: 'Media database unavailable',
        requestId: randomUUID(),
      });
    }
  }
}
