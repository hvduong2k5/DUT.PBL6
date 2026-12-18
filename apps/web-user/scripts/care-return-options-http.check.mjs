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

test("Customer Return production Next relays keep reads and admitted writes gated and private", { timeout: 120000 }, async t => {
  const probe = net.createServer(); probe.listen(0, "127.0.0.1"); await once(probe, "listening");
  const port = probe.address().port; await new Promise(resolve => probe.close(resolve));
  const web = `http://127.0.0.1:${port}`;
  let mode = "owner"; let calls = 0; let writes = 0; let child;
  const command = `{\n "order_id":"${id}","requested_resolution":"RETURN_AND_REFUND","reason_code":"DAMAGED","customer_note":"giữ nguyên","lines":[{"order_line_id":"line-1","quantity":1}],"evidence_file_ids":[]}\n`;
  const retryKey = "original-http-intake-key-123456";
  const receipt = { data: { contract_version: "care-return-intake-receipt.v1", case_id: session, order_id: id, created_at: "2026-12-04T00:00:00.123456Z" } };
  const fixture = createServer(async (request, response) => {
    if (request.method !== "GET") writes++;
    const target = new URL(request.url, "http://fixture.internal");
    if (target.pathname === "/api/v1/care-returns-api/returns/intakes") {
      calls++; assert.equal(request.method, "POST"); assert.equal(request.headers.cookie, `OMAMA_SESSION=${session}`);
      assert.equal(request.headers["idempotency-key"], retryKey); assert.equal(request.headers.origin, web);
      for (const name of ["authorization", "x-user-id", "x-internal-token"]) assert.equal(request.headers[name], undefined);
      const chunks = []; for await (const chunk of request) chunks.push(chunk);
      assert.deepEqual(Buffer.concat(chunks), Buffer.from(command));
      response.writeHead(mode === "lost-ack" ? 503 : mode === "replay" ? 200 : 201, { "Content-Type": "application/json", "Set-Cookie": "private-cookie", "Retry-After": "5" });
      response.end(JSON.stringify(mode === "lost-ack" ? { code: "PRIVATE_STATE", message: "do-not-expose" } : mode === "private" ? { data: { ...receipt.data, private_address: "do-not-expose" } } : receipt)); return;
    }
    const prefix = `/api/v1/care-returns-api/returns/orders/${id}/`;
    const history = target.pathname === prefix + "intakes";
    if (target.pathname !== prefix + "intake-options" && !history) { response.writeHead(404); response.end(); return; }
    calls++;
    assert.equal(request.method, "GET"); assert.equal(request.headers.cookie, `OMAMA_SESSION=${session}`);
    for (const name of ["authorization", "x-user-id", "x-internal-token", "idempotency-key"]) assert.equal(request.headers[name], undefined);
    const intakeId = number => `00000000-0000-4000-8000-${number.toString(16).padStart(12, "0")}`;
    const after = target.searchParams.get("after_intake_id");
    if (after) assert.equal(after, intakeId(50));
    const items = after || mode === "foreign" ? [] : Array.from({ length: 50 }, (_, i) => ({ intake_id: intakeId(i + 1), created_at: new Date().toISOString(), local_state: i === 1 ? "CASE_COMMITTED" : i === 2 ? "CANCELLED_LOCAL" : "PENDING_LOCAL", ...(i === 1 ? { case_id: intakeId(2) } : {}) }));
    const historyData = { contract_version: "care-customer-intakes.v1", order_id: id, observed_at: new Date().toISOString(), order_admission_state: "NOT_QUERIED", items, has_more: items.length === 50, ...(items.length === 50 ? { next_after_intake_id: intakeId(50) } : {}) };
    const body = { data: history ? historyData : { contract_version: "care-return-options.v1", order_id: id, captured_at: new Date().toISOString(), eligibility_expires_at: new Date(Date.now() + 600000).toISOString(), resolution: "RETURN_AND_REFUND", max_requested_lines: 50, max_evidence_files: 6, lines: [] } };
    if (mode === "private") body.data.private_address = "do-not-expose";
    response.writeHead(mode === "foreign" && !history ? 404 : 200, { "Content-Type": "application/json" });
    response.end(JSON.stringify(mode === "foreign" && !history ? { code: "PRIVATE_ORDER_STATE", message: "do-not-expose" } : body));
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
      env: { ...process.env, NODE_ENV: "production", WEB_AUTH_MODE: "identity-bff", WEB_PUBLIC_URL: web, WEB_OIDC_ALLOW_LOCAL_HTTP: "true", IDENTITY_UPSTREAM_URL: upstream, CARE_RETURNS_ENABLED: "true", CARE_RETURN_OPTIONS_ENABLED: String(enabled), CARE_RETURN_INTAKE_HISTORY_ENABLED: String(enabled), CARE_RETURN_CREATE_ENABLED: String(enabled), CARE_RETURN_CREATE_FORM_ENABLED: String(enabled), NEXT_TELEMETRY_DISABLED: "1" }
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
  const form = await read(web + "/care/returns/create"); assert.equal(form.status, 200); const formHtml = await form.text(); assert.ok(formHtml.includes("Tạo yêu cầu trả hàng mới")); assert.ok(formHtml.includes("mất khóa")); assert.ok(!formHtml.includes("original-http-intake-key"));
  const headers = { cookie: `OMAMA_SESSION=${session}; unrelated=not-forwarded`, authorization: "Bearer forged", "x-user-id": id, "x-internal-token": "forged" };
  const owner = await read(api, { headers }); assert.equal(owner.status, 200); assert.equal(owner.headers.get("cache-control"), "no-store"); assert.deepEqual((await owner.json()).data.lines, []);
  const historyApi = web + `/api/care-returns/returns/orders/${id}/intakes`;
  const history = await read(historyApi, { headers }); assert.equal(history.status, 200); assert.equal(history.headers.get("cache-control"), "no-store");
  const first = (await history.json()).data; assert.equal(first.items.length, 50); assert.equal(first.order_admission_state, "NOT_QUERIED");
  const nextPage = await read(historyApi + `?after_intake_id=${first.next_after_intake_id}`, { headers }); assert.equal(nextPage.status, 200); assert.deepEqual((await nextPage.json()).data.items, []);
  const before = calls;
  assert.equal((await read(api + "?customer_id=forged", { headers })).status, 400);
  assert.equal((await read(api, { method: "POST", headers })).status, 404);
  assert.equal((await read(historyApi + "?customer_id=forged", { headers })).status, 400);
  assert.equal((await read(historyApi, { method: "POST", headers })).status, 404);
  assert.equal(calls, before);
  mode = "foreign"; const foreign = await read(api, { headers }); assert.equal(foreign.status, 404); assert.ok(!(await foreign.text()).includes("do-not-expose"));
  const emptyHistory = await read(historyApi, { headers }); assert.equal(emptyHistory.status, 200); assert.deepEqual((await emptyHistory.json()).data.items, []);
  mode = "private"; const invalid = await read(api, { headers }); assert.equal(invalid.status, 502); assert.ok(!(await invalid.text()).includes("do-not-expose"));
  const invalidHistory = await read(historyApi, { headers }); assert.equal(invalidHistory.status, 502); assert.ok(!(await invalidHistory.text()).includes("do-not-expose"));
  assert.equal(writes, 0);
  const createApi = web + "/api/care-returns/returns/intakes";
  const create = (url = createApi, extra = {}) => read(url, { method: "POST", headers: { ...headers, origin: web, "content-type": "application/json", "idempotency-key": retryKey, ...extra }, body: command });
  const beforeCreate = calls;
  assert.equal((await create(createApi + "?customer_id=forged")).status, 400);
  assert.equal((await create(createApi, { origin: "https://foreign.test" })).status, 403);
  assert.equal(calls, beforeCreate);
  mode = "owner"; const created = await create(); assert.equal(created.status, 201); assert.deepEqual(await created.json(), receipt); assert.equal(created.headers.get("set-cookie"), null); assert.equal(created.headers.get("cache-control"), "no-store");
  mode = "lost-ack"; const uncertain = await create(); assert.equal(uncertain.status, 503); assert.ok(!(await uncertain.text()).includes("do-not-expose"));
  mode = "replay"; const replay = await create(); assert.equal(replay.status, 200); assert.deepEqual(await replay.json(), receipt);
  mode = "private"; const privateReceipt = await create(); assert.equal(privateReceipt.status, 502); assert.ok(!(await privateReceipt.text()).includes("do-not-expose"));
  assert.equal(calls, beforeCreate + 4); assert.equal(writes, 4);
  await stop(child); child = undefined;
  await start(false);
  assert.equal((await read(api, { headers })).status, 404);
  assert.equal((await read(web + "/care/returns/prepare", { headers })).status, 404);
  assert.equal((await read(historyApi, { headers })).status, 404);
  assert.equal((await read(web + "/care/returns/intakes", { headers })).status, 404);
  assert.equal((await read(web + "/care/returns/create", { headers })).status, 404);
  const beforeDisabled = calls;
  assert.equal((await create()).status, 404); assert.equal(calls, beforeDisabled);
  assert.equal(writes, 4);
});
