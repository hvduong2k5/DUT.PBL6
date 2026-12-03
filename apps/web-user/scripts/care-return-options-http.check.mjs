// Actual production Next HTTP routes with a synthetic Identity upstream.
// Not browser interaction or live Identity/Care/Order E2E acceptance.
import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import { once } from "node:events";
import { createServer } from "node:http";
import net from "node:net";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const id = "11111111-1111-4111-8111-111111111111";
const session = "22222222-2222-4222-8222-222222222222";
const pause = ms => new Promise(resolve => setTimeout(resolve, ms));
async function stop(child) {
  if (!child || child.exitCode !== null || child.signalCode !== null) return;
  if (process.platform === "win32") {
    const stopped = spawnSync("taskkill.exe", ["/PID", String(child.pid), "/T", "/F"], { windowsHide: true, stdio: "pipe" });
    assert.equal(stopped.status, 0, "Failed to stop exact owned Next process tree");
  } else { try { process.kill(-child.pid, "SIGTERM"); } catch (error) { if (error.code !== "ESRCH") throw error; } }
  await Promise.race([once(child, "exit"), pause(5000)]);
}

test("Return preparation production Next routes are gated, private and read-only", { timeout: 120000 }, async t => {
  const probe = net.createServer(); probe.listen(0, "127.0.0.1"); await once(probe, "listening");
  const port = probe.address().port; await new Promise(resolve => probe.close(resolve));
  const web = `http://127.0.0.1:${port}`;
  let mode = "owner"; let calls = 0; let writes = 0; let child;
  const fixture = createServer((request, response) => {
    if (request.method !== "GET") writes++;
    const expected = `/api/v1/care-returns-api/returns/orders/${id}/intake-options`;
    if (request.url !== expected) { response.writeHead(404); response.end(); return; }
    calls++;
    assert.equal(request.method, "GET"); assert.equal(request.headers.cookie, `OMAMA_SESSION=${session}`);
    for (const name of ["authorization", "x-user-id", "x-internal-token", "idempotency-key"]) assert.equal(request.headers[name], undefined);
    const body = { data: { contract_version: "care-return-options.v1", order_id: id, captured_at: new Date().toISOString(), eligibility_expires_at: new Date(Date.now() + 600000).toISOString(), resolution: "RETURN_AND_REFUND", max_requested_lines: 50, max_evidence_files: 6, lines: [] } };
    if (mode === "private") body.data.private_address = "do-not-expose";
    response.writeHead(mode === "foreign" ? 404 : 200, { "Content-Type": "application/json" });
    response.end(JSON.stringify(mode === "foreign" ? { code: "PRIVATE_ORDER_STATE", message: "do-not-expose" } : body));
  });
  fixture.listen(0, "127.0.0.1"); await once(fixture, "listening");
  const upstream = `http://127.0.0.1:${fixture.address().port}/api/v1`;
  t.after(async () => { try { await stop(child); } finally { fixture.closeAllConnections(); await new Promise(resolve => fixture.close(resolve)); } });
  const api = web + `/api/care-returns/returns/orders/${id}/intake-options`;
  const read = (url = api, init = {}) => fetch(url, { ...init, redirect: "manual", signal: AbortSignal.any([t.signal, AbortSignal.timeout(10000)]) });
  async function start(enabled) {
    let logs = "";
    child = spawn(process.execPath, [path.join(root, "node_modules/next/dist/bin/next"), "start", "--hostname", "127.0.0.1", "--port", String(port)], {
      cwd: root, windowsHide: true, detached: process.platform !== "win32", stdio: ["ignore", "pipe", "pipe"],
      env: { ...process.env, NODE_ENV: "production", WEB_AUTH_MODE: "identity-bff", WEB_PUBLIC_URL: web, WEB_OIDC_ALLOW_LOCAL_HTTP: "true", IDENTITY_UPSTREAM_URL: upstream, CARE_RETURNS_ENABLED: "true", CARE_RETURN_OPTIONS_ENABLED: String(enabled), NEXT_TELEMETRY_DISABLED: "1" }
    });
    child.stdout.on("data", value => { logs = (logs + value).slice(-3000); }); child.stderr.on("data", value => { logs = (logs + value).slice(-3000); });
    for (let attempt = 0; attempt < 100; attempt++) {
      t.signal.throwIfAborted();
      if (child.exitCode !== null) throw new Error(`Owned Next process exited: ${logs}`);
      try { if ((await read()).status === (enabled ? 401 : 404)) return; } catch { /* Starting. */ }
      await pause(150);
    }
    throw new Error(`Next readiness timed out: ${logs}`);
  }
  await start(true);
  const headers = { cookie: `OMAMA_SESSION=${session}; unrelated=not-forwarded`, authorization: "Bearer forged", "x-user-id": id, "x-internal-token": "forged" };
  const owner = await read(api, { headers }); assert.equal(owner.status, 200); assert.equal(owner.headers.get("cache-control"), "no-store"); assert.deepEqual((await owner.json()).data.lines, []);
  const before = calls;
  assert.equal((await read(api + "?customer_id=forged", { headers })).status, 400);
  assert.equal((await read(api, { method: "POST", headers })).status, 404);
  assert.equal(calls, before);
  mode = "foreign"; const foreign = await read(api, { headers }); assert.equal(foreign.status, 404); assert.ok(!(await foreign.text()).includes("do-not-expose"));
  mode = "private"; const invalid = await read(api, { headers }); assert.equal(invalid.status, 502); assert.ok(!(await invalid.text()).includes("do-not-expose"));
  assert.equal(writes, 0);
  await stop(child); child = undefined;
  await start(false);
  assert.equal((await read(api, { headers })).status, 404);
  assert.equal((await read(web + "/care/returns/prepare", { headers })).status, 404);
  assert.equal(writes, 0);
});
