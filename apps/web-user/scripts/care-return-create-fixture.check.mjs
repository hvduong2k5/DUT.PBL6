import assert from "node:assert/strict";
import { once } from "node:events";
import test from "node:test";
import { createCustomerReturnFixture, fixtureOrder } from "./care-return-create-fixture.mjs";

const web = "http://127.0.0.1:3000";
async function start(t, scenario) {
  const server = createCustomerReturnFixture(web, scenario); server.listen(0, "127.0.0.1"); await once(server, "listening");
  t.after(() => { server.closeAllConnections(); return new Promise(resolve => server.close(resolve)); });
  const base = `http://127.0.0.1:${server.address().port}`;
  const response = await fetch(base + "/fixture/start", { redirect: "manual" });
  assert.equal(response.status, 302); assert.equal(response.headers.get("location"), web + "/care/returns/create");
  assert.match(response.headers.get("set-cookie"), /HttpOnly; SameSite=Lax; Path=\/api; Max-Age=600/u);
  const headers = { cookie: response.headers.get("set-cookie").split(";", 1)[0] };
  const read = path => fetch(base + path, { headers });
  const body = JSON.stringify({ order_id: fixtureOrder, requested_resolution: "RETURN_AND_REFUND", reason_code: "DAMAGED", customer_note: "Synthetic private draft", lines: [{ order_line_id: "line-1", quantity: 1 }], evidence_file_ids: [] });
  const key = "original-fixture-intake-key-1234";
  const post = (command = body, retryKey = key, origin = web) => fetch(base + "/api/v1/care-returns-api/returns/intakes", { method: "POST", headers: { ...headers, origin, "content-type": "application/json", "idempotency-key": retryKey }, body: command });
  const diagnostics = () => fetch(base + "/fixture/receipts").then(r => r.json());
  return { read, post, diagnostics, base, body, key };
}

test("customer fixture is named-scenario, numeric-loopback only", () => {
  for (const origin of ["https://127.0.0.1:3000", "http://localhost:3000", "http://127.0.0.1", "http://127.0.0.1:3000/path", "http://u:p@127.0.0.1:3000", "http://127.0.0.1:3000/?x=1", "https://production.example"]) assert.throws(() => createCustomerReturnFixture(origin));
  assert.throws(() => createCustomerReturnFixture(web, "arbitrary-mode"));
});
test("synthetic customer preparation is read-only and history is not remote proof", async t => {
  const f = await start(t, "success");
  const session = await (await f.read("/api/v1/public/auth/session")).json(); assert.equal(session.data.authenticated, true);
  const me = await (await f.read("/api/v1/users/me")).json(); assert.equal(me.data.principalType, "CUSTOMER");
  const profile = await (await f.read("/api/v1/customer-api/profile")).json(); assert.equal(profile.user_id, me.data.principalId);
  const history = await (await f.read(`/api/v1/care-returns-api/returns/orders/${fixtureOrder}/intakes`)).json(); assert.deepEqual(history.data.items, []); assert.equal(history.data.order_admission_state, "NOT_QUERIED");
  const options = await (await f.read(`/api/v1/care-returns-api/returns/orders/${fixtureOrder}/intake-options`)).json(); assert.equal(options.data.lines[0].order_reported_available_quantity, 2);
  assert.equal((await f.diagnostics()).effects, 0);
});
test("lost acknowledgement replay is byte/key identical and diagnostics omit originals", async t => {
  const f = await start(t, "lost-ack");
  assert.equal((await f.post(f.body, f.key, "https://foreign.test")).status, 403);
  assert.equal((await f.post()).status, 503);
  assert.equal((await f.post()).status, 200);
  const data = await f.diagnostics(); assert.equal(data.attempts, 2); assert.equal(data.effects, 1); assert.equal(data.identical_replay, true); assert.equal(data.trusted_headers_only, true);
  const raw = JSON.stringify(data); assert.ok(!raw.includes("Synthetic private draft")); assert.ok(!raw.includes(f.key)); assert.ok(!raw.includes(fixtureOrder));
  assert.equal((await f.post(f.body.replace("Synthetic private draft", "Changed"))).status, 409);
  assert.equal((await f.diagnostics()).effects, 1); assert.equal((await f.diagnostics()).identical_replay, false);
});
test("success, uncertain, retained and expired modes remain explicit", async t => {
  const success = await start(t, "success"); assert.equal((await success.post()).status, 201); assert.equal((await success.post()).status, 200);
  const uncertain = await start(t, "uncertain"); assert.equal((await uncertain.post()).status, 503); assert.equal((await uncertain.post()).status, 503); assert.equal((await uncertain.diagnostics()).effects, 1);
  const retained = await start(t, "retained"); const history = await (await retained.read(`/api/v1/care-returns-api/returns/orders/${fixtureOrder}/intakes`)).json(); assert.equal(history.data.items[0].local_state, "CANCELLED_LOCAL"); assert.equal((await retained.post()).status, 409); assert.equal((await retained.diagnostics()).effects, 0);
  await fetch(success.base + "/fixture/expire", { redirect: "manual" }); assert.equal((await success.read("/api/v1/public/auth/session")).status, 401); assert.equal((await success.post()).status, 401);
});
