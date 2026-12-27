import {
  BadRequestException,
  ConflictException,
  ForbiddenException,
  Injectable,
  NotFoundException,
  UnauthorizedException,
} from '@nestjs/common';
import { ConfigService } from '@nestjs/config';
import { AccessLevel, MediaFile, MediaPurpose, MediaStatus, UploadSession } from '@prisma/client';
import * as crypto from 'crypto';
import * as path from 'path';
import 'multer';
import { PrismaService } from '../../prisma/prisma.service';
import { AuthenticatedUser, hasGlobalPermission, hasPermission } from '../auth/authenticated-user';
import { KafkaService } from '../kafka/kafka.service';
import { ImageOptimizerService } from '../optimizer/image-optimizer.service';
import { StorageService } from '../storage/storage.service';
import { AuditEventWriter } from './audit-event.writer';
import { CreateUploadSessionDto } from './dto/create-session.dto';

const ALLOWED_MIME_TYPES_BY_PURPOSE: Record<MediaPurpose, Set<string>> = {
  CATALOG_PRODUCT: new Set(['image/jpeg', 'image/png', 'image/webp']),
  CATALOG_CATEGORY: new Set(['image/jpeg', 'image/png', 'image/webp']),
  AVATAR: new Set(['image/jpeg', 'image/png', 'image/webp']),
  OCOP_CERTIFICATE: new Set(['application/pdf', 'image/jpeg', 'image/png', 'image/webp']),
  SHIPPING_VIDEO: new Set(['video/mp4', 'video/quicktime', 'video/webm']),
  B2B_DOCUMENT: new Set(['application/pdf', 'image/jpeg', 'image/png', 'image/webp']),
  REFUND_EVIDENCE: new Set(['image/jpeg', 'image/png', 'image/webp', 'video/mp4']),
  CONTENT_ARTICLE: new Set(['image/jpeg', 'image/png', 'image/webp']),
};

const ENTITY_PREFIX_BY_PURPOSE: Record<MediaPurpose, string> = {
  CATALOG_PRODUCT: 'products',
  CATALOG_CATEGORY: 'categories',
  AVATAR: 'avatars',
  OCOP_CERTIFICATE: 'certificates',
  SHIPPING_VIDEO: 'videos',
  B2B_DOCUMENT: 'b2b-licenses',
  REFUND_EVIDENCE: 'refunds',
  CONTENT_ARTICLE: 'content-articles',
};

@Injectable()
export class MediaService {
  constructor(
    private readonly prisma: PrismaService,
    private readonly storage: StorageService,
    private readonly kafka: KafkaService,
    private readonly optimizer: ImageOptimizerService,
    private readonly config: ConfigService,
    private readonly audit: AuditEventWriter,
  ) {}

  private resolveTargetBucket(purpose: MediaPurpose): {
    bucket: string;
    accessLevel: AccessLevel;
  } {
    switch (purpose) {
      case MediaPurpose.CATALOG_PRODUCT:
      case MediaPurpose.CATALOG_CATEGORY:
        // Ảnh chưa được Catalog Moderator duyệt phải giữ trong vùng private
        return {
          bucket: this.config.get<string>('minio.buckets.private') || 'om-private',
          accessLevel: AccessLevel.PRIVATE_RESTRICTED,
        };
      case MediaPurpose.AVATAR:
        return {
          bucket: this.config.get<string>('minio.buckets.catalog') || 'om-catalog',
          accessLevel: AccessLevel.PUBLIC_READ,
        };
      case MediaPurpose.OCOP_CERTIFICATE:
        return {
          bucket: this.config.get<string>('minio.buckets.traceability') || 'om-traceability',
          accessLevel: AccessLevel.PUBLIC_READ,
        };
      case MediaPurpose.CONTENT_ARTICLE:
        // Public-read so published articles can embed a stable view-url.
        // Upload/manage is restricted by content permissions.
        return {
          bucket: this.config.get<string>('minio.buckets.catalog') || 'om-catalog',
          accessLevel: AccessLevel.PUBLIC_READ,
        };
      case MediaPurpose.SHIPPING_VIDEO:
        return {
          bucket: this.config.get<string>('minio.buckets.fulfillment') || 'om-fulfillment',
          accessLevel: AccessLevel.PRIVATE_RESTRICTED,
        };
      case MediaPurpose.B2B_DOCUMENT:
      case MediaPurpose.REFUND_EVIDENCE:
      default:
        return {
          bucket: this.config.get<string>('minio.buckets.documents') || 'om-documents',
          accessLevel: AccessLevel.PRIVATE_RESTRICTED,
        };
    }
  }

  /**
   * Upload authorization by purpose (HTTP; the guard already proved a valid
   * token). Creation has no existing resource to scope against, so any scope
   * of the matching grant is accepted; cross-owner access below is stricter.
   */
  private assertCanUpload(user: AuthenticatedUser, purpose: MediaPurpose): void {
    switch (purpose) {
      case MediaPurpose.CATALOG_PRODUCT:
      case MediaPurpose.CATALOG_CATEGORY:
      case MediaPurpose.OCOP_CERTIFICATE:
        if (!hasPermission(user, 'CATALOG_MANAGE')) {
          throw new ForbiddenException(`Purpose '${purpose}' requires CATALOG_MANAGE`);
        }
        return;
      case MediaPurpose.CONTENT_ARTICLE:
        if (!hasPermission(user, 'CONTENT_ARTICLE_CREATE') && !hasPermission(user, 'CONTENT_ARTICLE_EDIT')) {
          throw new ForbiddenException(`Purpose '${purpose}' requires CONTENT_ARTICLE_CREATE or CONTENT_ARTICLE_EDIT`);
        }
        return;
      case MediaPurpose.SHIPPING_VIDEO:
        if (!hasPermission(user, 'FULFILLMENT_MEDIA_UPLOAD')) {
          throw new ForbiddenException(`Purpose '${purpose}' requires FULFILLMENT_MEDIA_UPLOAD`);
        }
        return;
      default:
        // B2B_DOCUMENT, REFUND_EVIDENCE, AVATAR: any authenticated user.
        return;
    }
  }

  /**
   * Staff grant required to read a file owned by someone else, by purpose.
   * null means staff have no HTTP path: refund evidence and B2B documents are
   * served to staff through their owning business service (order/care gRPC).
   */
  private staffReadPermission(purpose: MediaPurpose): string | null {
    switch (purpose) {
      case MediaPurpose.CATALOG_PRODUCT:
      case MediaPurpose.CATALOG_CATEGORY:
      case MediaPurpose.OCOP_CERTIFICATE:
        return 'CATALOG_MANAGE';
      case MediaPurpose.CONTENT_ARTICLE:
        return 'CONTENT_ARTICLE_VIEW';
      case MediaPurpose.SHIPPING_VIDEO:
        return 'FULFILLMENT_MEDIA_VIEW';
      default:
        return null;
    }
  }

  /** Staff grant required to complete/archive a file owned by someone else. */
  private staffManagePermission(purpose: MediaPurpose): string | null {
    switch (purpose) {
      case MediaPurpose.CATALOG_PRODUCT:
      case MediaPurpose.CATALOG_CATEGORY:
      case MediaPurpose.OCOP_CERTIFICATE:
        return 'CATALOG_MANAGE';
      case MediaPurpose.CONTENT_ARTICLE:
        return 'CONTENT_ARTICLE_EDIT';
      case MediaPurpose.SHIPPING_VIDEO:
        return 'FULFILLMENT_MEDIA_UPLOAD';
      default:
        return null;
    }
  }

  /**
   * Read authorization: READY + PUBLIC_READ files are world-readable
   * (anonymous allowed on the @Public view-url route); everything else needs
   * the owner, an AUTHENTICATED_READ file, or a purpose-matching grant with
   * GLOBAL scope. Role names alone never authorize.
   */
  private assertCanRead(file: MediaFile, actor?: AuthenticatedUser): void {
    if (actor?.internal) return;
    if (file.accessLevel === AccessLevel.PUBLIC_READ && file.status === MediaStatus.READY) {
      return;
    }
    if (!actor) {
      throw new UnauthorizedException('Access token is required');
    }
    if (file.uploaderId === actor.id) return;
    if (file.accessLevel === AccessLevel.AUTHENTICATED_READ) return;
    const permission = this.staffReadPermission(file.purpose);
    if (permission && hasGlobalPermission(actor, permission)) return;
    throw new ForbiddenException('You are not allowed to access this media file');
  }

  /**
   * Complete/delete authorization: owner, or a purpose-matching grant with
   * GLOBAL scope (never a role name alone).
   */
  private assertCanManage(file: MediaFile, actor: AuthenticatedUser): void {
    if (actor.internal) return;
    if (file.uploaderId === actor.id) return;
    const permission = this.staffManagePermission(file.purpose);
    if (permission && hasGlobalPermission(actor, permission)) return;
    throw new ForbiddenException('You are not allowed to modify this media file');
  }

  /**
   * Chuẩn hóa objectKey theo quy tắc: {entity-type}/{YYYY}/{MM}/{DD}/{uuid}.{ext}
   */
  generateObjectKey(purpose: MediaPurpose, fileName: string, fileId: string): string {
    const now = new Date();
    const yyyy = String(now.getUTCFullYear());
    const mm = String(now.getUTCMonth() + 1).padStart(2, '0');
    const dd = String(now.getUTCDate()).padStart(2, '0');
    const entityType = ENTITY_PREFIX_BY_PURPOSE[purpose] || 'misc';

    const rawExt = path.extname(fileName || '').toLowerCase().replace(/[^a-z0-9.]/g, '');
    const ext = rawExt && rawExt.length <= 10 ? rawExt : '.bin';

    return `${entityType}/${yyyy}/${mm}/${dd}/${fileId}${ext}`;
  }

  async createUploadSession(
    dto: CreateUploadSessionDto,
    user: AuthenticatedUser,
    idempotencyKey?: string,
  ) {
    this.assertCanUpload(user, dto.purpose);
    const allowedMimes = ALLOWED_MIME_TYPES_BY_PURPOSE[dto.purpose];
    if (!allowedMimes || !allowedMimes.has(dto.mediaType.toLowerCase())) {
      throw new BadRequestException(
        `Unsupported mediaType '${dto.mediaType}' for purpose '${dto.purpose}'`,
      );
    }

    const uploaderId = user.id;
    const key = idempotencyKey?.trim() || undefined;
    if (key) {
      const existing = await this.findSessionByIdempotencyKey(key);
      if (existing) {
        return this.toUploadSessionResponse(existing, dto, uploaderId);
      }
    }

    const fileId = crypto.randomUUID();
    const sessionId = `sess_${crypto.randomBytes(12).toString('hex')}`;
    const objectKey = this.generateObjectKey(dto.purpose, dto.fileName, fileId);
    const { bucket, accessLevel } = this.resolveTargetBucket(dto.purpose);
    const expirySeconds = this.config.get<number>('presignedPutExpirySeconds') || 900;
    const expiresAt = new Date(Date.now() + expirySeconds * 1000);

    const uploadUrl = await this.storage.getPresignedPutUrl(
      bucket,
      objectKey,
      dto.mediaType,
      expirySeconds,
    );

    try {
      await this.prisma.$transaction(async (tx) => {
        await tx.mediaFile.create({
          data: {
            id: fileId,
            objectKey,
            bucketName: bucket,
            fileName: dto.fileName,
            mediaType: dto.mediaType.toLowerCase(),
            sizeBytes: BigInt(dto.sizeBytes),
            sha256Checksum: dto.sha256 || null,
            purpose: dto.purpose,
            accessLevel,
            status: MediaStatus.AWAITING_UPLOAD,
            uploaderId,
          },
        });
        await tx.uploadSession.create({
          data: {
            id: sessionId,
            fileId,
            uploadUrl,
            expiresAt,
            status: 'ACTIVE',
            idempotencyKey: key ?? null,
          },
        });
        await this.audit.record(tx, {
          entityType: 'MEDIA_FILE',
          entityId: fileId,
          actorId: uploaderId,
          action: 'UPLOAD_SESSION_CREATED',
          requestId: key,
          details: {
            upload_session_id: sessionId,
            purpose: dto.purpose,
            access_level: accessLevel,
            media_type: dto.mediaType.toLowerCase(),
            size_bytes: dto.sizeBytes,
          },
        });
      });
    } catch (err) {
      // Concurrent retry with the same key: the unique constraint picks a winner.
      if (key && (err as { code?: string }).code === 'P2002') {
        const existing = await this.findSessionByIdempotencyKey(key);
        if (existing) {
          return this.toUploadSessionResponse(existing, dto, uploaderId);
        }
      }
      throw err;
    }

    return {
      uploadSessionId: sessionId,
      fileId,
      objectKey,
      bucket,
      uploadUrl,
      expiresAt: expiresAt.toISOString(),
      requiredHeaders: {
        'Content-Type': dto.mediaType,
      },
    };
  }

  private async findSessionByIdempotencyKey(key: string) {
    return this.prisma.uploadSession.findFirst({
      where: { idempotencyKey: key },
      include: { file: true },
    });
  }

  private toUploadSessionResponse(
    session: UploadSession & { file: MediaFile },
    dto: CreateUploadSessionDto,
    uploaderId: string,
  ) {
    const samePayload =
      session.file.uploaderId === uploaderId &&
      session.file.purpose === dto.purpose &&
      session.file.fileName === dto.fileName &&
      session.file.mediaType === dto.mediaType.toLowerCase() &&
      session.file.sizeBytes === BigInt(dto.sizeBytes);
    if (!samePayload) {
      throw new ConflictException('Idempotency-Key was already used with a different payload');
    }
    return {
      uploadSessionId: session.id,
      fileId: session.fileId,
      objectKey: session.file.objectKey,
      bucket: session.file.bucketName,
      uploadUrl: session.uploadUrl,
      expiresAt: session.expiresAt.toISOString(),
      requiredHeaders: {
        'Content-Type': session.file.mediaType,
      },
    };
  }

  async completeUploadSession(sessionId: string, user: AuthenticatedUser) {
    const session = await this.prisma.uploadSession.findUnique({
      where: { id: sessionId },
      include: { file: true },
    });
    if (!session) {
      throw new NotFoundException(`Upload session '${sessionId}' not found`);
    }
    this.assertCanManage(session.file, user);
    if (session.status === 'COMPLETED') {
      return this.serializeMedia(session.file);
    }

    const head = await this.storage.headObject(session.file.bucketName, session.file.objectKey);
    if (!head) {
      throw new BadRequestException(
        `Object '${session.file.objectKey}' has not been uploaded to storage yet`,
      );
    }

    if (head.contentLength <= 0 || head.contentLength !== Number(session.file.sizeBytes)) {
      throw new BadRequestException(
        `Uploaded size mismatch: expected ${session.file.sizeBytes} bytes, got ${head.contentLength} bytes`,
      );
    }

    const updatedFile = await this.prisma.$transaction(async (tx) => {
      const file = await tx.mediaFile.update({
        where: { id: session.fileId },
        data: { status: MediaStatus.PROCESSING },
      });
      await tx.uploadSession.update({
        where: { id: sessionId },
        data: { status: 'COMPLETED' },
      });
      await this.audit.record(tx, {
        entityType: 'MEDIA_FILE',
        entityId: file.id,
        actorId: user.id,
        action: 'UPLOAD_SESSION_COMPLETED',
        details: {
          upload_session_id: sessionId,
          purpose: file.purpose,
          access_level: file.accessLevel,
          from_status: MediaStatus.AWAITING_UPLOAD,
          to_status: MediaStatus.PROCESSING,
        },
      });
      return file;
    });

    await this.kafka.emitEvent('vn.omama.media.file.uploaded.v1', updatedFile.objectKey, {
      fileId: updatedFile.id,
      objectKey: updatedFile.objectKey,
      bucket: updatedFile.bucketName,
      purpose: updatedFile.purpose,
      mediaType: updatedFile.mediaType,
      sizeBytes: Number(updatedFile.sizeBytes),
    });

    // Trigger async sharp worker (non-blocking HTTP response)
    setImmediate(() => {
      this.optimizer.processFile(updatedFile.id).catch(() => undefined);
    });

    return this.serializeMedia(updatedFile);
  }

  async getFile(fileId: string, actor?: AuthenticatedUser) {
    const file = await this.findByIdOrThrow(fileId);
    this.assertCanRead(file, actor);
    await this.recordAccessAudit(file, actor, 'view+download');
    const expirySeconds = this.config.get<number>('presignedGetExpirySeconds') || 900;
    const viewUrl = await this.storage.getPresignedGetUrl(
      file.bucketName,
      file.objectKey,
      'inline',
      file.fileName,
      expirySeconds,
    );
    const downloadUrl = await this.storage.getPresignedGetUrl(
      file.bucketName,
      file.objectKey,
      'attachment',
      file.fileName,
      expirySeconds,
    );

    return {
      ...this.serializeMedia(file),
      viewUrl,
      downloadUrl,
    };
  }

  async getAccessUrl(
    fileId: string,
    disposition: 'inline' | 'attachment',
    expirySeconds = 900,
    actor?: AuthenticatedUser,
  ) {
    const file = await this.findByIdOrThrow(fileId);
    this.assertCanRead(file, actor);
    await this.recordAccessAudit(file, actor, disposition);
    const ttl = expirySeconds > 0 ? Math.min(expirySeconds, 3600) : 900;
    const url = await this.storage.getPresignedGetUrl(
      file.bucketName,
      file.objectKey,
      disposition,
      file.fileName,
      ttl,
    );
    return {
      fileId: file.id,
      url,
      disposition,
      expiresAt: new Date(Date.now() + ttl * 1000).toISOString(),
    };
  }

  async directUpload(file: Express.Multer.File, purpose: MediaPurpose, user: AuthenticatedUser) {
    this.assertCanUpload(user, purpose);
    if (!file) {
      throw new BadRequestException('File is required');
    }
    const allowedMimes = ALLOWED_MIME_TYPES_BY_PURPOSE[purpose];
    if (!allowedMimes || !allowedMimes.has(file.mimetype.toLowerCase())) {
      throw new BadRequestException(`Unsupported mediaType '${file.mimetype}'`);
    }
    const uploaderId = user.id;

    const fileId = crypto.randomUUID();
    const objectKey = this.generateObjectKey(purpose, file.originalname, fileId);
    const { bucket, accessLevel } = this.resolveTargetBucket(purpose);
    const sha256 = crypto.createHash('sha256').update(file.buffer).digest('hex');

    await this.storage.putObjectBuffer(bucket, objectKey, file.buffer, file.mimetype);

    const record = await this.prisma.mediaFile.create({
      data: {
        id: fileId,
        objectKey,
        bucketName: bucket,
        fileName: file.originalname,
        mediaType: file.mimetype.toLowerCase(),
        sizeBytes: BigInt(file.size),
        sha256Checksum: sha256,
        purpose,
        accessLevel,
        status: MediaStatus.PROCESSING,
        uploaderId,
      },
    });

    await this.optimizer.processFile(record.id);
    const updated = await this.findByIdOrThrow(record.id);
    return this.serializeMedia(updated);
  }

  async softDelete(fileId: string, user: AuthenticatedUser) {
    const file = await this.findByIdOrThrow(fileId);
    this.assertCanManage(file, user);
    const updated = await this.prisma.$transaction(async (tx) => {
      const archived = await tx.mediaFile.update({
        where: { id: fileId },
        data: { status: MediaStatus.ARCHIVED },
      });
      await this.audit.record(tx, {
        entityType: 'MEDIA_FILE',
        entityId: fileId,
        actorId: user.id,
        action: 'MEDIA_FILE_ARCHIVED',
        details: {
          purpose: file.purpose,
          access_level: file.accessLevel,
          from_status: file.status,
          to_status: MediaStatus.ARCHIVED,
        },
      });
      return archived;
    });
    return this.serializeMedia(updated);
  }

  async validateReference(fileId?: string, objectKey?: string, expectedPurpose?: string) {
    const file = fileId
      ? await this.prisma.mediaFile.findUnique({ where: { id: fileId } })
      : objectKey
        ? await this.prisma.mediaFile.findUnique({ where: { objectKey } })
        : null;

    if (!file) {
      return {
        isValid: false,
        status: 'NOT_FOUND',
        objectKey: objectKey || '',
        mimeType: '',
        sizeBytes: 0,
        sha256Checksum: '',
      };
    }

    const purposeMatches = !expectedPurpose || file.purpose === expectedPurpose;
    const isValid = purposeMatches && file.status === MediaStatus.READY;

    return {
      isValid,
      status: file.status,
      objectKey: file.objectKey,
      mimeType: file.mediaType,
      sizeBytes: Number(file.sizeBytes),
      sha256Checksum: file.sha256Checksum || '',
    };
  }

  async bindToEntity(
    fileId: string | undefined,
    objectKey: string | undefined,
    entityType: string,
    entityId: string,
  ): Promise<boolean> {
    const file = fileId
      ? await this.prisma.mediaFile.findUnique({ where: { id: fileId } })
      : objectKey
        ? await this.prisma.mediaFile.findUnique({ where: { objectKey } })
        : null;
    if (!file) {
      return false;
    }

    await this.prisma.mediaFile.update({
      where: { id: file.id },
      data: {
        boundEntityType: entityType,
        boundEntityId: entityId,
      },
    });
    return true;
  }

  async publishMedia(
    fileId?: string,
    objectKey?: string,
  ): Promise<{ success: boolean; publicObjectKey: string }> {
    const file = fileId
      ? await this.prisma.mediaFile.findUnique({ where: { id: fileId } })
      : objectKey
        ? await this.prisma.mediaFile.findUnique({ where: { objectKey } })
        : null;
    if (!file) {
      return { success: false, publicObjectKey: '' };
    }

    const publicBucket = this.config.get<string>('minio.buckets.catalog') || 'om-catalog';
    if (file.bucketName !== publicBucket) {
      const keysToCopy = new Set<string>([file.objectKey]);
      const variants = (file.variantsMeta as Record<string, string>) || {};
      Object.values(variants).forEach((k) => {
        if (k) keysToCopy.add(k);
      });

      for (const key of keysToCopy) {
        await this.storage.copyObject(file.bucketName, key, publicBucket, key);
      }

      await this.prisma.mediaFile.update({
        where: { id: file.id },
        data: {
          bucketName: publicBucket,
          accessLevel: AccessLevel.PUBLIC_READ,
        },
      });
    }

    return { success: true, publicObjectKey: file.objectKey };
  }

  private async findByIdOrThrow(fileId: string): Promise<MediaFile> {
    const file = await this.prisma.mediaFile.findUnique({ where: { id: fileId } });
    if (!file) {
      throw new NotFoundException(`Media file '${fileId}' not found`);
    }
    return file;
  }

  /**
   * Audits private view/download URL issuance. World-readable files are not
   * sensitive. The signed URL itself is never part of the audit projection.
   */
  private async recordAccessAudit(
    file: MediaFile,
    actor: AuthenticatedUser | undefined,
    disposition: string,
  ): Promise<void> {
    if (!actor || (file.accessLevel === AccessLevel.PUBLIC_READ && file.status === MediaStatus.READY)) {
      return;
    }
    await this.prisma.$transaction(async (tx) => {
      await this.audit.record(tx, {
        entityType: 'MEDIA_FILE',
        entityId: file.id,
        actorId: actor.id,
        action: 'MEDIA_ACCESS_URL_ISSUED',
        details: {
          purpose: file.purpose,
          access_level: file.accessLevel,
          status: file.status,
          disposition,
        },
      });
    });
  }

  private serializeMedia(file: MediaFile) {
    return {
      fileId: file.id,
      objectKey: file.objectKey,
      bucket: file.bucketName,
      fileName: file.fileName,
      mediaType: file.mediaType,
      sizeBytes: Number(file.sizeBytes),
      sha256Checksum: file.sha256Checksum,
      purpose: file.purpose,
      accessLevel: file.accessLevel,
      status: file.status,
      variantsMeta: file.variantsMeta,
      createdAt: file.createdAt.toISOString(),
      updatedAt: file.updatedAt.toISOString(),
    };
  }
}
