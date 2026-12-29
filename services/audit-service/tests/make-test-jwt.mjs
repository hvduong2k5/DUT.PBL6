#!/usr/bin/env node
// Emits a short-lived HS256 JWT for the CI-only PostgREST audit E2E.
// This is a throwaway test credential, not a production secret: the same
// test-only value is passed to PostgREST as PGRST_JWT_SECRET in the workflow.
import { createHmac } from "node:crypto";

const secret = process.env.AUDIT_TEST_JWT_SECRET ?? "audit-ci-hs256-test-only-secret-0123456789";
const now = Math.floor(Date.now() / 1000);
const header = { alg: "HS256", typ: "JWT" };
const payload = { pg_role: "audit_reader", aud: "omama-api", iss: "https://audit-ci.invalid", iat: now, exp: now + 600 };
const encode = (value) => Buffer.from(JSON.stringify(value)).toString("base64url");
const signingInput = `${encode(header)}.${encode(payload)}`;
const signature = createHmac("sha256", secret).update(signingInput).digest("base64url");
process.stdout.write(`${signingInput}.${signature}`);
