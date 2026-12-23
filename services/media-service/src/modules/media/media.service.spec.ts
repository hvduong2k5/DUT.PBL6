import { ConfigService } from '@nestjs/config';
import { AccessLevel, MediaPurpose, MediaStatus } from '@prisma/client';
import { AuthenticatedUser } from '../auth/authenticated-user';
import { AuditEventWriter } from './audit-event.writer';
import { MediaService } from './media.service';

const staffUser: AuthenticatedUser = {
  id: 'staff-1',
  roles: [],
  permissions: ['CATALOG_MANAGE#GLOBAL'],
};
const customerUser: AuthenticatedUser = { id: 'customer-1', roles: [], permissions: [] };

describe('MediaService', () => {
  let service: MediaService;
  let prismaMock: any;
  let storageMock: any;
  let kafkaMock: any;
  let optimizerMock: any;
  let configMock: any;

  beforeEach(() => {
    prismaMock = {
      mediaFile: {
        create: jest.fn(),
        findUnique: jest.fn(),
        update: jest.fn(),
      },
      uploadSession: {
        create: jest.fn(),
        findUnique: jest.fn(),
        findFirst: jest.fn().mockResolvedValue(null),
        update: jest.fn(),
      },
      auditOutbox: {
        findFirst: jest.fn().mockResolvedValue(null),
        create: jest.fn().mockResolvedValue({}),
      },
      $transaction: jest.fn(async (arg: any) =>
        Array.isArray(arg) ? Promise.all(arg) : arg(prismaMock),
      ),
    };

    storageMock = {
      getPresignedPutUrl: jest.fn().mockResolvedValue('http://localhost:9000/presigned-put'),
      getPresignedGetUrl: jest.fn().mockResolvedValue('http://localhost:9000/presigned-get'),
      headObject: jest.fn().mockResolvedValue({ contentLength: 2048 }),
      copyObject: jest.fn().mockResolvedValue(undefined),
    };

    kafkaMock = {
      emitEvent: jest.fn().mockResolvedValue(undefined),
    };

    optimizerMock = {
      processFile: jest.fn().mockResolvedValue(undefined),
    };

    configMock = {
      get: jest.fn((key: string) => {
        const map: Record<string, any> = {
          'minio.buckets.private': 'om-private',
          'minio.buckets.catalog': 'om-catalog',
          'minio.buckets.traceability': 'om-traceability',
          'minio.buckets.fulfillment': 'om-fulfillment',
          'minio.buckets.documents': 'om-documents',
          presignedPutExpirySeconds: 900,
          presignedGetExpirySeconds: 900,
        };
        return map[key];
      }),
    };

    service = new MediaService(
      prismaMock,
      storageMock,
      kafkaMock,
      optimizerMock,
      configMock as unknown as ConfigService,
      new AuditEventWriter(),
    );
  });

  it('generates objectKey following {entity-type}/{YYYY}/{MM}/{DD}/{uuid}.{ext}', () => {
    const key = service.generateObjectKey(
      MediaPurpose.CATALOG_PRODUCT,
      'anh me xung.jpg',
      '9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d',
    );
    expect(key).toMatch(/^products\/\d{4}\/\d{2}\/\d{2}\/9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d\.jpg$/);
  });

  it('routes unapproved CATALOG_PRODUCT uploads to private bucket om-private', async () => {
    prismaMock.mediaFile.create.mockResolvedValue({});
    prismaMock.uploadSession.create.mockResolvedValue({});

    const res = await service.createUploadSession(
      {
        purpose: MediaPurpose.CATALOG_PRODUCT,
        fileName: 'candy.jpg',
        mediaType: 'image/jpeg',
        sizeBytes: 2048,
      },
      staffUser,
    );

    expect(res.bucket).toBe('om-private');
    expect(prismaMock.mediaFile.create).toHaveBeenCalledWith(
      expect.objectContaining({
        data: expect.objectContaining({
          bucketName: 'om-private',
          accessLevel: AccessLevel.PRIVATE_RESTRICTED,
          status: MediaStatus.AWAITING_UPLOAD,
        }),
      }),
    );
  });

  it('transitions session to PROCESSING on complete and emits file.uploaded.v1', async () => {
    const mockFile = {
      id: 'file-1',
      uploaderId: 'staff-1',
      objectKey: 'products/2026/11/25/file-1.jpg',
      bucketName: 'om-private',
      fileName: 'candy.jpg',
      mediaType: 'image/jpeg',
      sizeBytes: BigInt(2048),
      sha256Checksum: null,
      purpose: MediaPurpose.CATALOG_PRODUCT,
      accessLevel: AccessLevel.PRIVATE_RESTRICTED,
      status: MediaStatus.PROCESSING,
      variantsMeta: {},
      createdAt: new Date(),
      updatedAt: new Date(),
    };

    prismaMock.uploadSession.findUnique.mockResolvedValue({
      id: 'sess_1',
      fileId: 'file-1',
      status: 'ACTIVE',
      file: { ...mockFile, status: MediaStatus.AWAITING_UPLOAD },
    });
    prismaMock.mediaFile.update.mockResolvedValue(mockFile);
    prismaMock.uploadSession.update.mockResolvedValue({ id: 'sess_1', status: 'COMPLETED' });

    const res = await service.completeUploadSession('sess_1', staffUser);
    expect(res.status).toBe(MediaStatus.PROCESSING);
    expect(kafkaMock.emitEvent).toHaveBeenCalledWith(
      'vn.omama.media.file.uploaded.v1',
      mockFile.objectKey,
      expect.objectContaining({ fileId: 'file-1' }),
    );
  });

  it('promotes approved media from om-private to om-catalog on publishMedia', async () => {
    prismaMock.mediaFile.findUnique.mockResolvedValue({
      id: 'file-1',
      objectKey: 'products/2026/11/25/file-1.jpg',
      bucketName: 'om-private',
      variantsMeta: {
        webp: 'products/2026/11/25/file-1.webp',
        thumb_150: 'products/2026/11/25/file-1_150.webp',
      },
    });
    prismaMock.mediaFile.update.mockResolvedValue({});

    const res = await service.publishMedia('file-1');
    expect(res.success).toBe(true);
    expect(storageMock.copyObject).toHaveBeenCalledTimes(3);
    expect(prismaMock.mediaFile.update).toHaveBeenCalledWith(
      expect.objectContaining({
        data: {
          bucketName: 'om-catalog',
          accessLevel: AccessLevel.PUBLIC_READ,
        },
      }),
    );
  });

  it('rejects CATALOG_PRODUCT upload session from a customer without CATALOG_MANAGE (403)', async () => {
    const err = await service
      .createUploadSession(
        {
          purpose: MediaPurpose.CATALOG_PRODUCT,
          fileName: 'candy.jpg',
          mediaType: 'image/jpeg',
          sizeBytes: 2048,
        },
        customerUser,
      )
      .catch((e) => e);
    expect(err.getStatus()).toBe(403);
    expect(prismaMock.mediaFile.create).not.toHaveBeenCalled();
  });

  it('allows REFUND_EVIDENCE upload session for any authenticated customer', async () => {
    prismaMock.mediaFile.create.mockResolvedValue({});
    prismaMock.uploadSession.create.mockResolvedValue({});

    const res = await service.createUploadSession(
      {
        purpose: MediaPurpose.REFUND_EVIDENCE,
        fileName: 'package.jpg',
        mediaType: 'image/jpeg',
        sizeBytes: 1024,
      },
      customerUser,
    );

    expect(res.bucket).toBe('om-documents');
  });

  it('rejects complete from a user who is neither owner nor media staff (403)', async () => {
    prismaMock.uploadSession.findUnique.mockResolvedValue({
      id: 'sess_1',
      fileId: 'file-1',
      status: 'ACTIVE',
      file: { id: 'file-1', uploaderId: 'staff-1', purpose: MediaPurpose.CATALOG_PRODUCT },
    });

    const err = await service
      .completeUploadSession('sess_1', customerUser)
      .catch((e) => e);
    expect(err.getStatus()).toBe(403);
  });

  const readyFile = (overrides: Record<string, unknown> = {}) => ({
    id: 'file-9',
    uploaderId: 'customer-1',
    objectKey: 'refunds/2026/12/08/file-9.jpg',
    bucketName: 'om-documents',
    fileName: 'package.jpg',
    mediaType: 'image/jpeg',
    sizeBytes: BigInt(1024),
    sha256Checksum: null,
    purpose: MediaPurpose.REFUND_EVIDENCE,
    accessLevel: AccessLevel.PRIVATE_RESTRICTED,
    status: MediaStatus.READY,
    variantsMeta: {},
    createdAt: new Date(),
    updatedAt: new Date(),
    ...overrides,
  });

  it('issues view-url to the owner of a private file', async () => {
    prismaMock.mediaFile.findUnique.mockResolvedValue(readyFile());
    const res = await service.getAccessUrl('file-9', 'inline', 900, customerUser);
    expect(res.fileId).toBe('file-9');
  });

  it('rejects view-url for a private file requested by another customer (403)', async () => {
    prismaMock.mediaFile.findUnique.mockResolvedValue(readyFile());
    const other: AuthenticatedUser = { id: 'customer-2', roles: [], permissions: [] };
    const err = await service
      .getAccessUrl('file-9', 'attachment', 900, other)
      .catch((e) => e);
    expect(err.getStatus()).toBe(403);
  });

  it('allows anonymous view-url only for READY PUBLIC_READ files', async () => {
    prismaMock.mediaFile.findUnique.mockResolvedValue(
      readyFile({ accessLevel: AccessLevel.PUBLIC_READ }),
    );
    const res = await service.getAccessUrl('file-9', 'inline', 900, undefined);
    expect(res.fileId).toBe('file-9');
  });

  it('rejects anonymous access to a private file (401)', async () => {
    prismaMock.mediaFile.findUnique.mockResolvedValue(readyFile());
    const err = await service
      .getAccessUrl('file-9', 'inline', 900, undefined)
      .catch((e) => e);
    expect(err.getStatus()).toBe(401);
  });

  it('allows owner soft-delete and rejects delete by another customer (403)', async () => {
    prismaMock.mediaFile.findUnique.mockResolvedValue(readyFile());
    prismaMock.mediaFile.update.mockResolvedValue(
      readyFile({ status: MediaStatus.ARCHIVED }),
    );

    const res = await service.softDelete('file-9', customerUser);
    expect(res.status).toBe(MediaStatus.ARCHIVED);

    const other: AuthenticatedUser = { id: 'customer-2', roles: [], permissions: [] };
    const err = await service.softDelete('file-9', other).catch((e) => e);
    expect(err.getStatus()).toBe(403);
  });

  it('replays upload-session creation for the same Idempotency-Key and payload', async () => {
    const file = readyFile({ status: MediaStatus.AWAITING_UPLOAD });
    prismaMock.uploadSession.findFirst.mockResolvedValue({
      id: 'sess_existing',
      fileId: 'file-9',
      uploadUrl: 'http://localhost:9000/presigned-put',
      expiresAt: new Date(),
      file,
    });

    const res = await service.createUploadSession(
      {
        purpose: MediaPurpose.REFUND_EVIDENCE,
        fileName: 'package.jpg',
        mediaType: 'image/jpeg',
        sizeBytes: 1024,
      },
      customerUser,
      'idem-key-1',
    );

    expect(res.uploadSessionId).toBe('sess_existing');
    expect(prismaMock.mediaFile.create).not.toHaveBeenCalled();
  });

  it('rejects Idempotency-Key reuse with a different payload (409)', async () => {
    const file = readyFile({ status: MediaStatus.AWAITING_UPLOAD });
    prismaMock.uploadSession.findFirst.mockResolvedValue({
      id: 'sess_existing',
      fileId: 'file-9',
      uploadUrl: 'http://localhost:9000/presigned-put',
      expiresAt: new Date(),
      file,
    });

    const err = await service
      .createUploadSession(
        {
          purpose: MediaPurpose.REFUND_EVIDENCE,
          fileName: 'other.jpg',
          mediaType: 'image/jpeg',
          sizeBytes: 1024,
        },
        customerUser,
        'idem-key-1',
      )
      .catch((e) => e);
    expect(err.getStatus()).toBe(409);
  });

  it('does not let CATALOG_MANAGE open refund evidence owned by someone else (403)', async () => {
    prismaMock.mediaFile.findUnique.mockResolvedValue(
      readyFile({ uploaderId: 'customer-1', purpose: MediaPurpose.REFUND_EVIDENCE }),
    );
    const err = await service
      .getAccessUrl('file-9', 'inline', 900, staffUser)
      .catch((e) => e);
    expect(err.getStatus()).toBe(403);
  });

  it('requires GLOBAL scope for cross-owner catalog access (403 scoped, 200 global)', async () => {
    prismaMock.mediaFile.findUnique.mockResolvedValue(
      readyFile({ uploaderId: 'staff-2', purpose: MediaPurpose.CATALOG_PRODUCT }),
    );
    const scoped: AuthenticatedUser = {
      id: 'staff-3',
      roles: [],
      permissions: ['CATALOG_MANAGE#WAREHOUSE-HUE'],
    };
    const scopedErr = await service
      .getAccessUrl('file-9', 'inline', 900, scoped)
      .catch((e) => e);
    expect(scopedErr.getStatus()).toBe(403);

    const res = await service.getAccessUrl('file-9', 'inline', 900, staffUser);
    expect(res.fileId).toBe('file-9');
  });

  it('does not authorize by ADMIN role name alone', async () => {
    prismaMock.mediaFile.findUnique.mockResolvedValue(readyFile());
    const adminOnly: AuthenticatedUser = { id: 'admin-1', roles: ['ADMIN'], permissions: [] };
    const err = await service
      .getAccessUrl('file-9', 'inline', 900, adminOnly)
      .catch((e) => e);
    expect(err.getStatus()).toBe(403);
  });

  it('accepts WebP for B2B_DOCUMENT uploads (matches the B2B form)', async () => {
    prismaMock.mediaFile.create.mockResolvedValue({});
    prismaMock.uploadSession.create.mockResolvedValue({});
    const res = await service.createUploadSession(
      {
        purpose: MediaPurpose.B2B_DOCUMENT,
        fileName: 'logo.webp',
        mediaType: 'image/webp',
        sizeBytes: 2048,
      },
      customerUser,
    );
    expect(res.bucket).toBe('om-documents');
  });
});
