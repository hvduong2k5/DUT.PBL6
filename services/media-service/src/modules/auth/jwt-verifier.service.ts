import {
  Injectable,
  Logger,
  ServiceUnavailableException,
  UnauthorizedException,
} from '@nestjs/common';
import { ConfigService } from '@nestjs/config';
import { createRemoteJWKSet, jwtVerify, JWTPayload } from 'jose';
import { AuthenticatedUser } from './authenticated-user';

function stringList(value: unknown): string[] {
  if (!Array.isArray(value)) return [];
  return value.filter((v): v is string => typeof v === 'string');
}

function rolesFromPayload(payload: JWTPayload): string[] {
  const roles = new Set<string>(stringList(payload.roles));
  const realmAccess = payload.realm_access as { roles?: unknown } | undefined;
  for (const role of stringList(realmAccess?.roles)) roles.add(role);

  const resourceAccess = payload.resource_access as
    | Record<string, { roles?: unknown }>
    | undefined;
  if (resourceAccess) {
    for (const client of Object.values(resourceAccess)) {
      for (const role of stringList(client?.roles)) roles.add(role);
    }
  }
  return [...roles];
}

/**
 * Verifies Keycloak access tokens locally against the realm JWKS (RS256),
 * mirroring identity-service: exact issuer, audience `omama-api` by default,
 * typ Bearer is enforced by the guard's scheme check, 30s clock tolerance.
 *
 * Fail-closed behaviour:
 * - Auth enabled but JWKS URL / issuer not configured -> 503 (misconfiguration
 *   must be loud, never silently anonymous).
 * - Auth explicitly disabled (`MEDIA_AUTH_ENABLED=false`, local dev only)
 *   -> synthetic local admin user; never set this behind Kong in production.
 */
@Injectable()
export class JwtVerifierService {
  private readonly logger = new Logger(JwtVerifierService.name);
  private jwks: ReturnType<typeof createRemoteJWKSet> | null = null;

  constructor(private readonly config: ConfigService) {}

  get enabled(): boolean {
    return this.config.get<boolean>('auth.enabled') ?? true;
  }

  async verify(token: string): Promise<AuthenticatedUser> {
    if (!this.enabled) {
      return { id: 'local-dev-user', roles: ['ADMIN'], permissions: ['*'] };
    }

    const jwksUrl = this.config.get<string>('auth.jwksUrl');
    const issuer = this.config.get<string>('auth.issuer');
    const audience = this.config.get<string>('auth.audience');
    if (!jwksUrl || !issuer) {
      throw new ServiceUnavailableException('Media auth is not configured');
    }

    this.jwks ??= createRemoteJWKSet(new URL(jwksUrl), {
      cacheMaxAge: 600_000,
      timeoutDuration: 5_000,
    });

    let payload: JWTPayload;
    try {
      ({ payload } = await jwtVerify(token, this.jwks, {
        issuer,
        audience: audience || undefined,
        algorithms: ['RS256'],
        clockTolerance: this.config.get<number>('auth.clockToleranceSeconds') ?? 30,
        requiredClaims: ['sub', 'exp', 'iat'],
      }));
    } catch (err) {
      this.logger.debug(`JWT verification failed: ${err instanceof Error ? err.message : String(err)}`);
      throw new UnauthorizedException('Invalid access token');
    }

    const subject = payload.sub;
    if (!subject) {
      throw new UnauthorizedException('Invalid access token');
    }

    return {
      id: subject,
      roles: rolesFromPayload(payload),
      permissions: [
        ...new Set([
          ...stringList(payload.permission_grants),
          ...stringList(payload.permissions),
        ]),
      ],
    };
  }
}
