// Real Next HTTP routes + synthetic upstream; deliberately not browser/Identity E2E.
import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import { once } from "node:events";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import net from "node:net";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { createCareIntakeFixture, fixtureIntake } from "./care-intake-browser-fixture.mjs";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const pause = ms => new Promise(resolve => setTimeout(resolve, ms));
async function stop(child) {
  if (!child || child.exitCode !== null || child.signalCode !== null) return;
  if (process.platform === "win32") {
    const result = spawnSync("taskkill.exe", ["/PID", String(child.pid), "/T", "/F"], { windowsHide: true, stdio: "pipe" });
    assert.equal(result.status, 0, "Failed to stop the exact owned Next test process tree");
  } else {
    try { process.kill(-child.pid, "SIGTERM"); } catch (error) { if (error.code !== "ESRCH") throw error; }
  }
  await Promise.race([once(child, "exit"), pause(5000)]);
  if (child.exitCode === null && child.signalCode === null) {
    if (process.platform !== "win32") process.kill(-child.pid, "SIGKILL");
    await Promise.race([once(child, "exit"), pause(2000)]);
  }
}

test("Care intake BFF uses actual Next routes with isolated session/fault providers", { timeout: 180000 }, async t => {
  const portProbe = net.createServer(); portProbe.listen(0, "127.0.0.1"); await once(portProbe, "listening");
  const web = `http://127.0.0.1:${portProbe.address().port}`;
  // Reserve the Web port while the fixture binds. Both can return 401 on the readiness route.
  const fixture = createCareIntakeFixture(web);
  try {
    fixture.listen(0, "127.0.0.1");
    await once(fixture, "listening");
  } finally {
    await new Promise(resolve => portProbe.close(resolve));
  }
  const upstream = `http://127.0.0.1:${fixture.address().port}`;
  const generated = path.join(root, "next-env.d.ts"); const original = await readFile(generated, "utf8");
  let child; let logs = "";
  t.after(async () => {
    try { await stop(child); }
    finally {
      fixture.closeAllConnections(); await new Promise(resolve => fixture.close(resolve));
      const current = await readFile(generated, "utf8");
      if (current !== original) {
        assert.ok(current.includes(".next/care-intake-http-test/"), "Refusing to overwrite an unrelated next-env edit");
        await writeFile(generated, original, "utf8");
      }
    }
  });
  assert.notEqual(web, upstream, "Next and the Care fixture must use distinct ports");
  const output = path.join(root, ".next", "care-intake-http-test");
  await mkdir(output, { recursive: true });
  await writeFile(path.join(root, ".next", "care-intake-http-tsconfig.json"), JSON.stringify({ extends: "../tsconfig.json", compilerOptions: { incremental: false }, include: ["../next-env.d.ts", "../src/**/*.ts", "../src/**/*.tsx"], exclude: ["../node_modules"] }), "utf8");
  child = spawn(process.execPath, [path.join(root, "node_modules/next/dist/bin/next"), "dev", "--hostname", "127.0.0.1", "--port", new URL(web).port], {
    cwd: root, windowsHide: true, detached: process.platform !== "win32", stdio: ["ignore", "pipe", "pipe"],
    env: { ...process.env, NODE_ENV: "development", CARE_BROWSER_FIXTURE: "true", WEB_AUTH_MODE: "identity-bff", WEB_PUBLIC_URL: web, WEB_OIDC_ALLOW_LOCAL_HTTP: "true", IDENTITY_UPSTREAM_URL: upstream+"/api/v1", NEXT_PUBLIC_API_URL: upstream+"/api/v1", CUSTOMER_CORE_UPSTREAM_URL: upstream+"/api/v1/customer-api", ADMIN_CARE_RETURNS_ENABLED: "true", ADMIN_CARE_INTAKE_CANCELLATIONS_ENABLED: "true", NEXT_TELEMETRY_DISABLED: "1", NEXT_PUBLIC_GA_MEASUREMENT_ID: "" },
  });
  child.stdout.on("data", value => { logs = (logs+value).slice(-6000); }); child.stderr.on("data", value => { logs = (logs+value).slice(-6000); });
  const api = web+`/api/admin/care-returns/intakes/${fixtureIntake}/cancellation`;
  const request = (url, init = {}) => fetch(url, { ...init, redirect: "manual", signal: AbortSignal.any([t.signal, AbortSignal.timeout(20000)]) });
  let ready = false;
  for (let attempt = 0; attempt < 120; attempt++) {
    t.signal.throwIfAborted();
    if (child.exitCode !== null) throw new Error(`Owned Next process exited before readiness: ${logs}`);
    try { const response = await request(api); if (response.status === 401) { ready = true; break; } } catch { /* Child is still compiling. */ }
    await pause(250);
  }
  assert.ok(ready, `Next BFF did not become ready: ${logs}`);
  const start = async (mode, scenario = "lost-ack") => {
    const response = await request(upstream+`/fixture/start?mode=${mode}&scenario=${scenario}`);
    assert.equal(response.status, 302);
    return response.headers.get("set-cookie").split(";", 1)[0];
  };
  const receipts = () => request(upstream+"/fixture/receipts").then(response => response.json());
  const command = (cookie, body, key = "care-intake-http-key-0001", origin = web) => ({ method: "POST", headers: { cookie: cookie ? cookie+"; unrelated=do-not-forward" : "", origin, "content-type": "application/json", "idempotency-key": key, authorization: "Bearer forged-browser-token", "x-internal-token": "forged-browser-token", "x-user-id": fixtureIntake }, body: JSON.stringify(body) });

  await t.test("requires the actual session/profile path and preserves uncertain retry identity", async () => {
    const cookie = await start("staff");
    const me = await request(web+"/api/auth/me", { headers: { cookie } }); assert.equal(me.status, 200); assert.equal((await me.json()).authenticated, true);
    assert.equal((await request(api, { headers: { cookie } })).status, 404);
    const init = command(cookie, { reason: "Synthetic retained reason" });
    const uncertain = await request(api, init); assert.equal(uncertain.status, 503); assert.equal(uncertain.headers.get("cache-control"), "no-store");
    assert.equal(uncertain.headers.get("retry-after"), "1");
    assert.equal((await receipts()).effects, 1);
    const replay = await request(api, init); assert.equal(replay.status, 202); assert.equal((await replay.json()).data.status, "PENDING"); assert.equal(replay.headers.get("set-cookie"), null);
    assert.deepEqual(await receipts(), { calls: 2, identical_replay: true, trusted_headers_only: true, effects: 1, status: "PENDING" });
    assert.equal((await request(api, command(cookie, { reason: "Changed reason" }))).status, 409);
    await request(upstream+"/fixture/confirm");
    const confirmed = await request(api, init); assert.equal(confirmed.status, 200); assert.equal((await confirmed.json()).data.status, "CONFIRMED");
  });
  await t.test("blocks foreign Origin, forged credentials, invalid query and body before upstream mutation", async () => {
    const cookie = await start("staff");
    assert.equal((await request(api, command(cookie, { reason: "Synthetic" }, undefined, "https://foreign.example"))).status, 403);
    const forged = command("", { reason: "Synthetic" }); assert.equal((await request(api, forged)).status, 401);
    assert.equal((await request(api+"?order_id=forged", { headers: { cookie } })).status, 400);
    assert.equal((await request(api, command(cookie, { reason: "Synthetic", actor_id: fixtureIntake }))).status, 400);
    assert.equal((await request(api, command(cookie, { reason: "Synthetic" }, "short"))).status, 400);
    assert.equal((await request(api+"/retry", command(cookie, { reason: "Missing revision" }))).status, 400);
    assert.equal((await receipts()).effects, 0);
  });
  await t.test("view-only sessions cannot mutate and expired sessions cannot read", async () => {
    const cookie = await start("view", "review");
    assert.equal((await request(api, { headers: { cookie } })).status, 200);
    assert.equal((await request(api+"/retry", command(cookie, { reason: "Reviewed", expected_revision: 9 }))).status, 403);
    assert.equal((await receipts()).effects, 0);
    await request(upstream+"/fixture/expire");
    assert.equal((await request(api, { headers: { cookie } })).status, 401);
  });
  await t.test("reviewed retry binds expected revision and preserves exact retry envelope", async () => {
    const cookie = await start("staff", "review");
    const snapshot = await (await request(api, { headers: { cookie } })).json(); assert.equal(snapshot.data.revision, 9);
    assert.equal((await request(api+"/retry", command(cookie, { reason: "Reviewed", expected_revision: 8 }))).status, 409);
    const init = command(cookie, { reason: "Reviewed", expected_revision: 9 });
    assert.equal((await request(api+"/retry", init)).status, 202); assert.equal((await request(api+"/retry", init)).status, 202);
    assert.deepEqual(await receipts(), { calls: 2, identical_replay: true, trusted_headers_only: true, effects: 1, status: "PENDING" });
  });
});
