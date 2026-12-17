import {
  Body,
  Controller,
  Delete,
  Get,
  Headers,
  Param,
  Post,
  Query,
  UploadedFile,
  UseGuards,
  UseInterceptors,
} from '@nestjs/common';
import { FileInterceptor } from '@nestjs/platform-express';
import { MediaPurpose } from '@prisma/client';
import 'multer';
import { AuthenticatedUser } from '../auth/authenticated-user';
import { CurrentUser } from '../auth/current-user.decorator';
import { JwtAuthGuard } from '../auth/jwt-auth.guard';
import { Public } from '../auth/public.decorator';
import { CreateUploadSessionDto } from './dto/create-session.dto';
import { MediaService } from './media.service';

@UseGuards(JwtAuthGuard)
@Controller('api/v1/media')
export class MediaController {
  constructor(private readonly mediaService: MediaService) {}

  @Post('upload-sessions')
  createUploadSession(
    @Body() dto: CreateUploadSessionDto,
    @CurrentUser() user: AuthenticatedUser,
    @Headers('idempotency-key') idempotencyKey?: string,
  ) {
    return this.mediaService.createUploadSession(dto, user, idempotencyKey);
  }

  @Post('upload-sessions/:id/complete')
  completeUploadSession(
    @Param('id') sessionId: string,
    @CurrentUser() user: AuthenticatedUser,
  ) {
    return this.mediaService.completeUploadSession(sessionId, user);
  }

  @Get(':fileId')
  getFile(@Param('fileId') fileId: string, @CurrentUser() user: AuthenticatedUser) {
    return this.mediaService.getFile(fileId, user);
  }

  /**
   * Public only for READY + PUBLIC_READ files; the guard lets anonymous
   * requests through and MediaService enforces the file-level rule (401/403).
   */
  @Public()
  @Get(':fileId/view-url')
  getViewUrl(
    @Param('fileId') fileId: string,
    @CurrentUser() user: AuthenticatedUser | undefined,
    @Query('expirySeconds') expirySeconds?: string,
  ) {
    return this.mediaService.getAccessUrl(
      fileId,
      'inline',
      expirySeconds ? parseInt(expirySeconds, 10) : 900,
      user,
    );
  }

  @Get(':fileId/download-url')
  getDownloadUrl(
    @Param('fileId') fileId: string,
    @CurrentUser() user: AuthenticatedUser,
    @Query('expirySeconds') expirySeconds?: string,
  ) {
    return this.mediaService.getAccessUrl(
      fileId,
      'attachment',
      expirySeconds ? parseInt(expirySeconds, 10) : 900,
      user,
    );
  }

  @Post('direct-upload')
  @UseInterceptors(FileInterceptor('file'))
  directUpload(
    @UploadedFile() file: Express.Multer.File,
    @Body('purpose') purpose: MediaPurpose = MediaPurpose.CATALOG_PRODUCT,
    @CurrentUser() user: AuthenticatedUser,
  ) {
    return this.mediaService.directUpload(file, purpose, user);
  }

  @Delete(':fileId')
  softDelete(@Param('fileId') fileId: string, @CurrentUser() user: AuthenticatedUser) {
    return this.mediaService.softDelete(fileId, user);
  }
}
