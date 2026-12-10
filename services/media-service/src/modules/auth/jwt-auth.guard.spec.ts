import { ExecutionContext, UnauthorizedException } from '@nestjs/common';
import { JwtAuthGuard } from './jwt-auth.guard';

function contextFor(headers: Record<string, string | undefined>) {
  const request: { headers: Record<string, string | undefined>; user?: unknown } = { headers };
  const context = {
    switchToHttp: () => ({ getRequest: () => request }),
    getHandler: () => ({}),
    getClass: () => ({}),
  } as unknown as ExecutionContext;
  return { context, request };
}

describe('JwtAuthGuard', () => {
  const user = { id: 'user-1', roles: [], permissions: [] };

  function guardWith(opts: { isPublic: boolean; verify: jest.Mock }) {
    const reflector = { getAllAndOverride: jest.fn().mockReturnValue(opts.isPublic) };
    return new JwtAuthGuard({ verify: opts.verify } as never, reflector as never);
  }

  it('rejects a protected route without an Authorization header (401)', async () => {
    const guard = guardWith({ isPublic: false, verify: jest.fn() });
    const { context } = contextFor({});
    await expect(guard.canActivate(context)).rejects.toBeInstanceOf(UnauthorizedException);
  });

  it('rejects a non-Bearer Authorization header (401)', async () => {
    const guard = guardWith({ isPublic: false, verify: jest.fn() });
    const { context } = contextFor({ authorization: 'Token abc' });
    await expect(guard.canActivate(context)).rejects.toBeInstanceOf(UnauthorizedException);
  });

  it('attaches the verified user on a protected route', async () => {
    const verify = jest.fn().mockResolvedValue(user);
    const guard = guardWith({ isPublic: false, verify });
    const { context, request } = contextFor({ authorization: 'Bearer good-token' });
    await expect(guard.canActivate(context)).resolves.toBe(true);
    expect(request.user).toEqual(user);
  });

  it('lets a public route through anonymously without a token', async () => {
    const guard = guardWith({ isPublic: true, verify: jest.fn() });
    const { context, request } = contextFor({});
    await expect(guard.canActivate(context)).resolves.toBe(true);
    expect(request.user).toBeUndefined();
  });

  it('lets a public route through anonymously when the token is invalid', async () => {
    const verify = jest.fn().mockRejectedValue(new UnauthorizedException('bad'));
    const guard = guardWith({ isPublic: true, verify });
    const { context, request } = contextFor({ authorization: 'Bearer bad-token' });
    await expect(guard.canActivate(context)).resolves.toBe(true);
    expect(request.user).toBeUndefined();
  });

  it('propagates verification failures on protected routes', async () => {
    const verify = jest.fn().mockRejectedValue(new UnauthorizedException('bad'));
    const guard = guardWith({ isPublic: false, verify });
    const { context } = contextFor({ authorization: 'Bearer bad-token' });
    await expect(guard.canActivate(context)).rejects.toBeInstanceOf(UnauthorizedException);
  });
});
