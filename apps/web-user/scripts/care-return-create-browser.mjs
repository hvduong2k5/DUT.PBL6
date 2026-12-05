// Opt-in manual browser runner; starts only owned loopback processes, no DB.
import { spawn, spawnSync } from "node:child_process";
import { once } from "node:events";
import { access } from "node:fs/promises";
import net from "node:net";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { createCustomerReturnFixture, createScenarios } from "./care-return-create-fixture.mjs";

if (process.env.CARE_BROWSER_FIXTURE !== "true") throw new Error("Explicit CARE_BROWSER_FIXTURE=true required; synthetic loopback tests only");
const scenario = process.argv[2]?.replace(/^--scenario=/u, "") ?? "lost-ack";
if (process.argv.length > 3 || !createScenarios.includes(scenario)) throw new Error("Use --scenario=success|lost-ack|uncertain|retained");
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
await access(path.join(root, ".next/BUILD_ID")); // Requires an existing production build.
const probe = net.createServer(); probe.listen(0, "127.0.0.1"); await once(probe, "listening");
const port = probe.address().port; await new Promise(resolve => probe.close(resolve));
const web = `http://127.0.0.1:${port}`;
const fixture = createCustomerReturnFixture(web, scenario); fixture.listen(0, "127.0.0.1"); await once(fixture, "listening");
const upstream = `http://127.0.0.1:${fixture.address().port}`;
let child; let stopping = false; let logs = "";
const pause = ms => new Promise(resolve => setTimeout(resolve, ms));
async function stop() {
  if (stopping) return; stopping = true;
  if (child && child.exitCode === null && child.signalCode === null) {
    if (process.platform === "win32") {
      const result = spawnSync("taskkill.exe", ["/PID", String(child.pid), "/T", "/F"], { windowsHide: true, stdio: "pipe" });
      if (result.status !== 0) { console.error("Unable to stop exact owned Next process tree"); process.exitCode = 1; }
    } else { try { process.kill(-child.pid, "SIGTERM"); } catch (error) { if (error.code !== "ESRCH") throw error; } }
    await Promise.race([once(child, "exit"), pause(5000)]);
  }
  fixture.closeAllConnections(); await new Promise(resolve => fixture.close(resolve));
}
for (const signal of ["SIGINT", "SIGTERM"]) process.once(signal, () => { void stop(); });
const expiry = setTimeout(() => { console.log("Synthetic fixture expired after 15 minutes"); void stop(); }, 900000);
expiry.unref();
try {
  child = spawn(process.execPath, [path.join(root, "node_modules/next/dist/bin/next"), "start", "--hostname", "127.0.0.1", "--port", String(port)], {
    cwd: root, windowsHide: true, detached: process.platform !== "win32", stdio: ["ignore", "pipe", "pipe"],
    env: { ...process.env, NODE_ENV: "production", WEB_AUTH_MODE: "identity-bff", WEB_PUBLIC_URL: web, WEB_OIDC_ALLOW_LOCAL_HTTP: "true", IDENTITY_UPSTREAM_URL: upstream + "/api/v1", CUSTOMER_CORE_UPSTREAM_URL: upstream + "/api/v1/customer-api", CUSTOMER_EXTENSIONS_UPSTREAM_URL: upstream + "/api/v1", API_GATEWAY_UPSTREAM_URL: upstream + "/api/v1", GUEST_ORDER_UPSTREAM_URL: upstream + "/api/v1", NEXT_PUBLIC_API_URL: upstream + "/api/v1", NEXT_PUBLIC_GA_MEASUREMENT_ID: "", CARE_RETURNS_ENABLED: "true", CARE_RETURN_OPTIONS_ENABLED: "true", CARE_RETURN_INTAKE_HISTORY_ENABLED: "true", CARE_RETURN_CREATE_ENABLED: "true", CARE_RETURN_CREATE_FORM_ENABLED: "true", NEXT_TELEMETRY_DISABLED: "1" }
  });
  child.stdout.on("data", value => { logs = (logs + value).slice(-3000); }); child.stderr.on("data", value => { logs = (logs + value).slice(-3000); });
  child.once("error", error => { console.error(error.message); process.exitCode = 1; void stop(); });
  let ready = false;
  for (let i = 0; i < 100 && !stopping; i++) {
    if (child.exitCode !== null) throw new Error(`Owned Next process exited: ${logs}`);
    try { const response = await fetch(web + "/care/returns/create", { signal: AbortSignal.timeout(5000) }); await response.body?.cancel(); if (response.status === 200) { ready = true; break; } } catch { /* Starting. */ }
    await pause(150);
  }
  if (!ready) throw new Error(`Next readiness failed: ${logs}`);
  console.log(`Synthetic customer Return fixture: ${upstream}/fixture`);
  console.log(`Web: ${web}/care/returns/create | scenario: ${scenario} | owned Next PID: ${child.pid}`);
  console.log("Use reason DAMAGED and quantity 1. No uploads supported. Stop with Ctrl+C; auto-expires in 15 minutes.");
  child.once("exit", () => { if (!stopping) { process.exitCode = 1; void stop(); } });
} catch (error) { await stop(); throw error; }
