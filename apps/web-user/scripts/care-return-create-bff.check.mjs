// Actual production Next handlers with the manual fixture; no DOM interaction.
import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import { once } from "node:events";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { fixtureOrder } from "./care-return-create-fixture.mjs";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const pause = ms => new Promise(resolve => setTimeout(resolve, ms));
for (const scenario of ["lost-ack", "uncertain", "retained"]) {
  test(`Customer Return fixture through production Next: ${scenario}`, { timeout: 90000 }, async t => {
    let logs = ""; let nextPID;
    const child = spawn(process.execPath, [path.join(root, "scripts/care-return-create-browser.mjs"), "--scenario=" + scenario], {
      cwd: root, windowsHide: true, detached: process.platform !== "win32", stdio: ["ignore", "pipe", "pipe"], env: { ...process.env, CARE_BROWSER_FIXTURE: "true" }
    });
    child.stdout.on("data", value => { logs = (logs + value).slice(-6000); }); child.stderr.on("data", value => { logs = (logs + value).slice(-6000); });
    t.after(async () => {
      if (child.exitCode !== null || child.signalCode !== null) return;
      if (process.platform === "win32") {
        // The runner is a direct child; /T stops only its owned process tree.
        const result = spawnSync("taskkill.exe", ["/PID", String(child.pid), "/T", "/F"], { windowsHide: true, stdio: "pipe" });
        assert.equal(result.status, 0, "Failed to stop exact owned fixture/Next tree");
      } else { process.kill(-child.pid, "SIGTERM"); }
      await Promise.race([once(child, "exit"), pause(6000)]);
      assert.ok(child.exitCode !== null || child.signalCode !== null, "Owned fixture runner did not stop");
    });
    let fixture; let web;
    for (let i = 0; i < 120; i++) {
      t.signal.throwIfAborted();
      assert.equal(child.exitCode, null, `Owned fixture exited: ${logs}`);
      const match = logs.match(/Synthetic customer Return fixture: (http:\/\/127\.0\.0\.1:\d+)\/fixture[\s\S]*Web: (http:\/\/127\.0\.0\.1:\d+)\/care\/returns\/create[^\n]*owned Next PID: (\d+)/u);
      if (match) { [, fixture, web, nextPID] = match; break; }
      await pause(150);
    }
    assert.ok(fixture && web && nextPID, `Fixture did not become ready: ${logs}`);
    const request = (url, init = {}) => fetch(url, { ...init, redirect: "manual", signal: AbortSignal.any([t.signal, AbortSignal.timeout(10000)]) });
    const start = await request(fixture + "/fixture/start");
    const cookie = start.headers.get("set-cookie").split(";", 1)[0];
    const headers = { cookie };
    const me = await request(web + "/api/auth/me", { headers });
    assert.equal(me.status, 200); const identity = await me.json(); assert.equal(identity.customerAccess, true); assert.equal(identity.principal.principalType, "CUSTOMER");
    const page = await request(web + "/care/returns/create", { headers }); assert.equal(page.status, 200); assert.ok((await page.text()).includes("Tạo yêu cầu trả hàng mới"));
    const history = await request(web + `/api/care-returns/returns/orders/${fixtureOrder}/intakes`, { headers });
    assert.equal(history.status, 200); const data = (await history.json()).data; assert.equal(data.order_admission_state, "NOT_QUERIED");
    if (scenario === "retained") { assert.equal(data.items[0].local_state, "CANCELLED_LOCAL"); }
    else { assert.deepEqual(data.items, []); }
    const options = await request(web + `/api/care-returns/returns/orders/${fixtureOrder}/intake-options`, { headers });
    assert.equal(options.status, 200); assert.equal((await options.json()).data.lines[0].order_reported_available_quantity, 2);
    const body = JSON.stringify({ order_id: fixtureOrder, requested_resolution: "RETURN_AND_REFUND", reason_code: "DAMAGED", customer_note: "Synthetic HTTP original", lines: [{ order_line_id: "line-1", quantity: 1 }], evidence_file_ids: [] });
    const key = "original-bff-fixture-key-123456";
    const send = (origin = web) => request(web + "/api/care-returns/returns/intakes", { method: "POST", headers: { ...headers, origin, "content-type": "application/json", "idempotency-key": key }, body });
    assert.equal((await send("https://foreign.test")).status, 403);
    const first = await send(); assert.equal(first.status, scenario === "retained" ? 409 : 503); assert.equal(first.headers.get("cache-control"), "no-store");
    if (scenario !== "retained") { const replay = await send(); assert.equal(replay.status, scenario === "lost-ack" ? 200 : 503); }
    const diagnostics = await (await request(fixture + "/fixture/receipts")).json();
    assert.equal(diagnostics.attempts, scenario === "retained" ? 0 : 2); assert.equal(diagnostics.effects, scenario === "retained" ? 0 : 1); assert.equal(diagnostics.identical_replay, true); assert.equal(diagnostics.trusted_headers_only, true);
    assert.ok(!JSON.stringify(diagnostics).includes(key));
  });
}
