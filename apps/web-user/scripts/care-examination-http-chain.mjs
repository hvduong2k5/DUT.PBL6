// CARE-RETURN-056: actual Next -> Spring Identity -> PostgreSQL-backed Care HTTP.
// Fixture session/token issuer, Order/Shipping facts and examination event input;
// not a browser, live IdP, Inventory producer or financial acceptance test.
import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import { once } from "node:events";
import { readFile } from "node:fs/promises";
import net from "node:net";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root=path.resolve(path.dirname(fileURLToPath(import.meta.url)),"..");
assert.ok(process.env.CARE_EXAMINATION_CHAIN_DIR,"Use the isolated runner, not production credentials");
const fixture=JSON.parse(await readFile(path.join(process.env.CARE_EXAMINATION_CHAIN_DIR,"care-ready.json"),"utf8"));
const identity=process.env.CARE_CHAIN_IDENTITY, control=process.env.CARE_CHAIN_CONTROL;
for(const origin of [identity,control,fixture.care])assert.equal(new URL(origin).hostname,"127.0.0.1");
const pause=ms=>new Promise(resolve=>setTimeout(resolve,ms));
const request=(url,init={})=>fetch(url,{...init,redirect:"manual",signal:AbortSignal.timeout(20000)});
const care=async mode=>{const response=await request(fixture.care+"/fixture/control?mode="+mode,{method:"POST",headers:{"X-Fixture-Key":fixture.key}});assert.equal(response.status,200);return response.json();};
const mode=async value=>assert.equal((await request(control+"/control?"+value,{method:"POST",headers:{"X-Fixture-Key":fixture.key}})).status,204);
async function stop(child){
  if(!child||child.exitCode!==null||child.signalCode!==null)return;
  if(process.platform==="win32"){
    const result=spawnSync("taskkill.exe",["/PID",String(child.pid),"/T","/F"],{windowsHide:true,stdio:"pipe"});
    if(result.status!==0&&child.exitCode===null)throw Error(`Could not stop owned Next pid ${child.pid}: ${result.stderr?.toString()??result.error?.message}`);
  }
  else {try{process.kill(-child.pid,"SIGTERM");}catch(error){if(error.code!=="ESRCH")throw error;}}
  await Promise.race([once(child,"exit"),pause(5000)]);
  if(child.exitCode===null&&child.signalCode===null){if(process.platform!=="win32")process.kill(-child.pid,"SIGKILL");await Promise.race([once(child,"exit"),pause(2000)]);}
}
async function web(authMode,enabled,run){
  const probe=net.createServer();probe.listen(0,"127.0.0.1");await once(probe,"listening");
  const origin=`http://127.0.0.1:${probe.address().port}`;await new Promise(resolve=>probe.close(resolve));
  let log="";
  const child=spawn(process.execPath,[path.join(root,"node_modules/next/dist/bin/next"),"start","--hostname","127.0.0.1","--port",new URL(origin).port],{
    cwd:root,windowsHide:true,detached:process.platform!=="win32",stdio:["ignore","pipe","pipe"],
    env:{...process.env,NODE_ENV:"production",WEB_AUTH_MODE:authMode,WEB_PUBLIC_URL:origin,WEB_OIDC_ALLOW_LOCAL_HTTP:"true",IDENTITY_UPSTREAM_URL:identity+"/api/v1",NEXT_PUBLIC_API_URL:identity+"/api/v1",ADMIN_CARE_RETURNS_ENABLED:"true",ADMIN_CARE_EXAMINATION_READ_ENABLED:String(enabled),NEXT_TELEMETRY_DISABLED:"1"},
  });
  console.log(`Owned Next pid ${child.pid}; mode=${authMode}, enabled=${enabled}`);
  child.stdout.on("data",v=>{log=(log+v).slice(-4000);});child.stderr.on("data",v=>{log=(log+v).slice(-4000);});
  try{
    let ready=false;
    const api=origin+`/api/admin/care-returns/cases/${fixture.caseID}/examination`;
    for(let n=0;n<120;n++){
      if(child.exitCode!==null)throw Error("Owned Next exited: "+log);
      try{const response=await request(api);if(response.status===(enabled?401:404)){ready=true;break;}}catch{/* Startup only; no business retry. */}
      await pause(250);
    }
    assert.ok(ready,"Next readiness failed: "+log);
    const cookie=authMode==="identity-bff"?`OMAMA_SESSION=${process.env.CARE_CHAIN_SESSION}`:"oma_access_token=view";
    const read=async(status,suffix="",headers={},method="GET")=>{
      const response=await request(api+suffix,{method,headers:{cookie:cookie+"; unrelated=private",Authorization:"Bearer forged","X-User-Id":fixture.caseID,"X-Internal-Token":"forged",Traceparent:"forged",...headers}});
      assert.equal(response.status,status,`Unexpected response for ${authMode} ${method} ${suffix}`);
      assert.equal(response.headers.get("cache-control"),"no-store");
      assert.equal(response.headers.get("set-cookie"),null);assert.equal(response.headers.get("location"),null);
      const body=await response.json();
      if(status!==200){assert.equal(typeof body.code,"string");assert.equal(typeof body.requestId,"string");assert.equal(body.data,undefined);}
      return body;
    };
    await run(read,api,cookie);
  }catch(error){console.error(error);throw error;}finally{await stop(child);}
}

await web("identity-bff",false,async read=>{const before=await care("stats");await read(404);assert.deepEqual(await care("stats"),before);});
await web("identity-bff",true,async(read,api)=>{
  const initial=await care("stats");
  await read(401,"",{cookie:""});
  await read(401,"",{cookie:"OMAMA_SESSION=11111111-1111-4111-8111-111111111111"});
  await read(400,"?warehouse_id=spoof");await read(400,"",{"Idempotency-Key":"forbidden"});await read(404,"",{},"POST");
  await mode("branch");await read(403);await mode("global");
  await mode("no-view");await read(403);await mode("view");
  await mode("inactive");await read(403);await mode("active");
  await mode("off");await read(404);await mode("on");
  await care("off");await read(404);await care("on");
  assert.deepEqual(await care("stats"),initial,"denied/gated calls must not create read audits");
  const empty=await read(200);assert.equal(empty.data.observation,null);
  assert.equal((await care("stats")).audits,initial.audits+1);
  await care("observe");
  const observed=await read(200);assert.equal(observed.data.approved_scope.case_id,fixture.caseID);
  assert.equal(observed.data.observation.disposition,"QUARANTINE");assert.equal(observed.data.observation.status,"RECORDED_PENDING_DISPOSITION");
  assert.deepEqual(Object.keys(observed.data).sort(),["approved_scope","contract_version","observation","scope_hash"]);
  for(const field of ["reason","inspected_by","event_id","correlationid","traceparent","decided_by"])assert.ok(!JSON.stringify(observed).includes(`"${field}"`));
  const audits=(await care("stats")).audits;
  await care("audit-fail");await read(503);assert.equal((await care("stats")).audits,audits);await care("audit-ok");
  assert.deepEqual((await read(200)).data,observed.data);
  // A foreign well-formed case must not return the retained result.
  const missing=await request(api.replace(fixture.caseID,"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"),{headers:{cookie:`OMAMA_SESSION=${process.env.CARE_CHAIN_SESSION}`}});
  assert.equal(missing.status,404);assert.equal((await missing.json()).data,undefined);
  await mode("revoke");await read(401);
});
await web("oidc",true,async read=>{const result=await read(200);assert.equal(result.data.observation.disposition,"QUARANTINE");});
console.log("PASS: production Next -> actual Identity HTTP/session/IAM -> Care PostgreSQL router/audit, empty/observed, gates, scope, inactive/revoked access and audit failure; OIDC cookie path also verified");
