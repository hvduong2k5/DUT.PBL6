import { ConfigService } from '@nestjs/config';
import { createServer, Server } from 'http';
import { AddressInfo } from 'net';
import { exportJWK, generateKeyPair, KeyLike, SignJWT } from 'jose';
import { UnauthorizedException } from '@nestjs/common';
import { JwtVerifierService } from './jwt-verifier.service';

const ISSUER = 'https://issuer.example/realms/omama';
const AUDIENCE = 'omama-api';

function configWith(map: Record<string, unknown>): ConfigService {
  return {
    get: (key: string) => map[key],
  } as unknown as ConfigService;
}

describe('JwtVerifierService', () => {
  let server: Server;
  let privateKey: KeyLike;
  let jwksUrl: string;

  beforeAll(async () => {
    const keyPair = await generateKeyPair('RS256');
    privateKey = keyPair.privateKey;
    const jwk = await exportJWK(keyPair.publicKey);
    jwk.kid = 'test-key';
    jwk.alg = 'RS256';
    jwk.use = 'sig';

    server = createServer((_req, res) => {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ keys: [jwk] }));
    });
    await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
    const { port } = server.address() as AddressInfo;
    jwksUrl = `http://127.0.0.1:${port}/jwks`;
  });

  afterAll(async () => {
    await new Promise<void>((resolve) => server.close(() => resolve()));
  });

  function verifier() {
    return new JwtVerifierService(
      configWith({
        'auth.enabled': true,
        'auth.jwksUrl': jwksUrl,
        'auth.issuer': ISSUER,
        'auth.audience': AUDIENCE,
        'auth.clockToleranceSeconds': 30,
      }),
    );
  }

  async function sign(claims: Record<string, unknown>, overrides: {
    issuer?: string;
    audience?: string;
    subject?: string;
  } = {}) {
    return new SignJWT(claims)
      .setProtectedHeader({ alg: 'RS256', kid: 'test-key' })
      .setIssuer(overrides.issuer ?? ISSUER)
      .setAudience(overrides.audience ?? AUDIENCE)
      .setSubject(overrides.subject ?? 'user-1')
      .setIssuedAt()
      .setExpirationTime('5m')
      .sign(privateKey);
  }

  it('verifies a valid token and extracts subject, roles and scoped grants', async () => {
    const token = await sign(
      {
        realm_access: { roles: ['employee'] },
        resource_access: { 'frontend-web': { roles: ['editor'] } },
        permission_grants: ['CATALOG_MANAGE#GLOBAL'],
      },
      { subject: 'staff-9' },
    );

    const user = await verifier().verify(token);
    expect(user.id).toBe('staff-9');
    expect(user.roles).toEqual(expect.arrayContaining(['employee', 'editor']));
    expect(user.permissions).toEqual(['CATALOG_MANAGE#GLOBAL']);
  });

  it('rejects a token with the wrong audience (401)', async () => {
    const token = await sign({}, { audience: 'someone-else' });
    await expect(verifier().verify(token)).rejects.toBeInstanceOf(UnauthorizedException);
  });

  it('rejects a token from the wrong issuer (401)', async () => {
    const token = await sign({}, { issuer: 'https://evil.example/realms/omama' });
    await expect(verifier().verify(token)).rejects.toBeInstanceOf(UnauthorizedException);
  });

  it('fails closed with 503 when JWKS is not configured', async () => {
    const unconfigured = new JwtVerifierService(
      configWith({ 'auth.enabled': true, 'auth.jwksUrl': '', 'auth.issuer': '' }),
    );
    const err = await unconfigured.verify('any-token').catch((e) => e);
    expect(err.getStatus()).toBe(503);
  });

  it('supports the explicit local-dev bypass when auth is disabled', async () => {
    const local = new JwtVerifierService(configWith({ 'auth.enabled': false }));
    const user = await local.verify('ignored');
    expect(user.id).toBe('local-dev-user');
    expect(user.roles).toContain('ADMIN');
  });
});
