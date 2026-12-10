import { CanActivate, ExecutionContext, Injectable, UnauthorizedException } from '@nestjs/common';
import { Reflector } from '@nestjs/core';
import { JwtVerifierService } from './jwt-verifier.service';
import { IS_PUBLIC_KEY } from './public.decorator';

interface MediaRequest {
  headers: Record<string, string | string[] | undefined>;
  user?: unknown;
}

function bearerToken(request: MediaRequest): string | null {
  const header = request.headers.authorization;
  if (typeof header !== 'string') return null;
  const match = /^Bearer\s+(\S+)$/i.exec(header.trim());
  return match ? match[1] : null;
}

/**
 * Replaces the former trust in a client-supplied `x-user-id` header
 * (which Kong strips) with real Keycloak JWT verification.
 * Public routes proceed anonymously and attach the user only when a valid
 * token happens to be presented; MediaService still enforces file access.
 */
@Injectable()
export class JwtAuthGuard implements CanActivate {
  constructor(
    private readonly verifier: JwtVerifierService,
    private readonly reflector: Reflector,
  ) {}

  async canActivate(context: ExecutionContext): Promise<boolean> {
    const request = context.switchToHttp().getRequest<MediaRequest>();
    const isPublic = this.reflector.getAllAndOverride<boolean>(IS_PUBLIC_KEY, [
      context.getHandler(),
      context.getClass(),
    ]);
    const token = bearerToken(request);

    if (isPublic) {
      if (token) {
        try {
          request.user = await this.verifier.verify(token);
        } catch {
          request.user = undefined;
        }
      }
      return true;
    }

    if (!token) {
      throw new UnauthorizedException('Access token is required');
    }
    request.user = await this.verifier.verify(token);
    return true;
  }
}
