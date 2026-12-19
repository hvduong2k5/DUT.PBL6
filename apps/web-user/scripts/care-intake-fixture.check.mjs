import assert from "node:assert/strict";
import { once } from "node:events";
import test from "node:test";
import { createCareIntakeFixture, fixtureIntake } from "./care-intake-browser-fixture.mjs";

test("fixture refuses non-loopback or credential-bearing Web origins", () => {
  for (const origin of ["https://production.example", "http://localhost:3000", "http://127.0.0.1/path", "http://u:p@127.0.0.1", "http://127.0.0.1/?token=test"]) assert.throws(() => createCareIntakeFixture(origin));
});
test("synthetic fixture deduplicates exact retry and exposes only safe receipts", async t => {
  const server = createCareIntakeFixture("http://127.0.0.1:3000");
  server.listen(0, "127.0.0.1"); await once(server, "listening");
  t.after(() => { server.closeAllConnections(); return new Promise(resolve => server.close(resolve)); });
  const base = `http://127.0.0.1:${server.address().port}`;
  const start = await fetch(base+"/fixture/start?mode=staff", { redirect: "manual" });
  assert.equal(start.status, 302); assert.match(start.headers.get("set-cookie"), /HttpOnly; SameSite=Lax; Path=\/api; Max-Age=600/u);
  const cookie = start.headers.get("set-cookie").split(";", 1)[0];
  const init = { method: "POST", headers: { cookie, origin: "http://127.0.0.1:3000", "content-type": "application/json", "idempotency-key": "synthetic-immutable-key-01" }, body: JSON.stringify({ reason: "Synthetic private reason" }) };
  const url = base+`/api/v1/admin/care-returns-api/intakes/${fixtureIntake}/cancellation`;
  assert.equal((await fetch(url, init)).status, 503);
  assert.equal((await fetch(url, init)).status, 202);
  assert.equal((await fetch(url, { ...init, body: JSON.stringify({ reason: "Changed" }) })).status, 409);
  assert.equal((await fetch(url+"/retry", init)).status, 409);
  const receipts = await (await fetch(base+"/fixture/receipts")).text();
  assert.deepEqual(JSON.parse(receipts), { calls: 2, identical_replay: true, trusted_headers_only: true, effects: 1, status: "PENDING" });
  assert.ok(!receipts.includes("Synthetic private reason")); assert.ok(!receipts.includes("synthetic-immutable-key-01"));
  await fetch(base+"/fixture/confirm", { redirect: "manual" });
  assert.equal((await fetch(url, init)).status, 200);
});
test("test output configuration cannot change production or ordinary development", async () => {
  const savedMode = process.env.NODE_ENV; const savedFlag = process.env.CARE_BROWSER_FIXTURE;
  try {
    for (const [mode, flag, isolated] of [["production", "true", false], ["development", "false", false], ["development", "true", true]]) {
      process.env.NODE_ENV = mode; process.env.CARE_BROWSER_FIXTURE = flag;
      const config = (await import(`../next.config.mjs?care-fixture-${mode}-${flag}`)).default;
      assert.equal(config.distDir, isolated ? ".next/care-intake-http-test" : undefined);
      assert.equal(config.typescript?.tsconfigPath, isolated ? ".next/care-intake-http-tsconfig.json" : undefined);
    }
  } finally {
    if (savedMode === undefined) delete process.env.NODE_ENV; else process.env.NODE_ENV = savedMode;
    if (savedFlag === undefined) delete process.env.CARE_BROWSER_FIXTURE; else process.env.CARE_BROWSER_FIXTURE = savedFlag;
  }
});
test("fixture enforces view-only, exact cookie identity and reviewed revision", async t => {
  const server = createCareIntakeFixture("http://127.0.0.1:3000");
  server.listen(0, "127.0.0.1"); await once(server, "listening");
  t.after(() => { server.closeAllConnections(); return new Promise(resolve => server.close(resolve)); });
  const base = `http://127.0.0.1:${server.address().port}`;
  const start = async mode => (await fetch(base+`/fixture/start?mode=${mode}&scenario=review`, { redirect: "manual" })).headers.get("set-cookie").split(";", 1)[0];
  const view = await start("view");
  const url = base+`/api/v1/admin/care-returns-api/intakes/${fixtureIntake}/cancellation`;
  const init = { method: "POST", headers: { cookie: view, origin: "http://127.0.0.1:3000", "content-type": "application/json", "idempotency-key": "synthetic-review-key-01" }, body: JSON.stringify({ reason: "Reviewed", expected_revision: 9 }) };
  assert.equal((await fetch(url+"/retry", init)).status, 403);
  assert.equal((await fetch(url, { headers: { cookie: view+"-forged" } })).status, 401);
  const staff = await start("staff"); init.headers.cookie = staff;
  assert.equal((await fetch(url+"/retry", { ...init, body: JSON.stringify({ reason: "Reviewed", expected_revision: 8 }) })).status, 409);
  assert.equal((await fetch(url+"/retry", init)).status, 202);
  assert.equal((await fetch(base+"/fixture/receipts").then(r => r.json())).effects, 1);
});
