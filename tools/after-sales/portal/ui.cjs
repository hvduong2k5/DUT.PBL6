const { chromium } = require("playwright-core");
const crypto = require("crypto"),
  assert = require("assert/strict");
const users = require("/config/qa-access.json");
const url = "https://pbl.npanhbao.dev/hau-mai/";
const code = process.argv[2] || "QA-001",
  mode = process.argv[3] || "full";
function otp(key) {
  const bits = [...key]
    .map((x) =>
      "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
        .indexOf(x)
        .toString(2)
        .padStart(5, "0"),
    )
    .join("");
  const msg = Buffer.alloc(8);
  msg.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000)));
  const dig = crypto
    .createHmac(
      "sha1",
      Buffer.from(bits.match(/.{8}/g).map((x) => parseInt(x, 2))),
    )
    .update(msg)
    .digest();
  return String(
    (dig.readUInt32BE(dig[19] & 15) & 0x7fffffff) % 1000000,
  ).padStart(6, "0");
}
let browser,
  where = "start";
const pages = {};
async function open(role) {
  where = role + " login";
  if (!pages[role]) {
    const page = await (
      await browser.newContext({
        viewport:
          role === "buyer"
            ? { width: 390, height: 844 }
            : { width: 1280, height: 860 },
      })
    ).newPage();
    page.setDefaultTimeout(22000);
    await page.goto(url);
    await page.selectOption("select[name=role]", role);
    await page.fill("[name=password]", users[role].password);
    if (users[role].otp) await page.fill("[name=otp]", otp(users[role].otp));
    await Promise.all([
      page.waitForNavigation(),
      page.click("button[value=login]"),
    ]);
    assert.equal(await page.locator("[value=logout]").count(), 1);
    pages[role] = page;
  }
  const p = pages[role];
  const resp = await p.goto(url + "?order=" + code);
  if (role === "other") {
    assert.equal(resp.status(), 404);
    console.log("ownership 404");
    return;
  }
  assert.equal(resp.status(), 200);
  return p;
}
async function check(p, state) {
  where = "expect " + state;
  const actual = await p.locator("[data-next]").getAttribute("data-next");
  console.log(code, state, actual);
  assert.equal(actual, state);
  assert(
    await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
  );
}
async function send(p, action, expected = 303) {
  where = "action " + action;
  await p.fill("textarea", "QA " + action + " – Kiểm tra xử lý hàng lỗi.");
  const [res] = await Promise.all([
    p.waitForResponse((r) => r.request().method() === "POST"),
    p.click("button[value=" + action + "]"),
  ]);
  console.log(action, res.status());
  assert.equal(res.status(), expected);
  await p.waitForLoadState();
}
async function run() {
  browser = await chromium.launch({
    executablePath: "/usr/bin/chromium",
    args: ["--no-sandbox", "--disable-dev-shm-usage"],
  });
  const buyer = await open("buyer");
  const seq = [
    ["review", "care", "review"],
    ["decide", "lead", "ask"],
    ["more", "buyer", "more"],
    ["decide", "lead", "allow"],
    ["receive", "warehouse", "receive"],
    ["inspect", "warehouse", "damaged"],
    ["approve", "approver", "approve"],
    ["accept", "accounting", "accept"],
    ["claim", "accounting", "claim"],
    ["start", "accounting", "start"],
    ["issue", "control", "issue"],
    ["attach", "accounting", "attach"],
    ["verify", "control", "verify"],
  ];
  let state = await buyer.locator("[data-next]").getAttribute("data-next");
  if (state === "create") {
    await open("other");
    await check(buyer, "create");
    await send(buyer, "create", 422);
    await buyer.locator("input[type=number]").first().fill("2");

    if (mode === "multi")
      await buyer.locator("input[type=number]").last().fill("1");
    await send(buyer, "create");
    state = "review";
  }
  if (mode === "reject")
    seq.splice(
      1,
      seq.length,
      ["decide", "lead", "reject"],
      ["reject", "care", "close"],
    );
  if (mode === "hold")
    seq.splice(5, seq.length, ["inspect", "warehouse", "uncertain"]);
  if (mode === "multi") seq[5] = ["inspect", "warehouse", "intact"];
  if (mode === "only") seq.splice(3, 3, ["decide", "exception", "waive"]);
  if (state === "pickup") seq.unshift(["pickup", "care", "pickup"]);
  let start = seq.findIndex((x) => x[0] === state);
  if (start === -1) start = seq.length;
  for (const [step, role, action] of seq.slice(start)) {
    let p = await open(role);
    await check(p, step);
    if (action === "allow" && mode === "partial")
      await p.locator("input[type=number]").first().fill("1");
    if (step === "review" || step === "verify") {
      if (step === "verify" && mode === "multi") await open("buyer");
      const stale = await p.context().newPage();
      await stale.goto(p.url());
      await send(p, action);
      await send(stale, action, 409);
      await stale.close();
    } else await send(p, action);
    if (action === "ask") await check(await open("buyer"), "more");
  }
  if (mode === "multi") {
    where = "automatic status update";
    await buyer.locator('[data-next="done"]').waitFor({ timeout: 40000 });
    console.log("automatic update PASS");
  }
  await check(
    await open("buyer"),
    { reject: "closed", hold: "hold" }[mode] || "done",
  );
  if (!["reject", "hold"].includes(mode))
    assert(
      (await buyer.locator(".money").textContent()).includes(
        mode === "partial"
          ? "75.000"
          : mode === "multi"
            ? "200.000"
            : "150.000",
      ),
    );
  console.log("PASS", code, mode);
}
run()
  .catch((e) => {
    console.log("FAIL", where, e.name, e.stack?.match(/ui.cjs:\d+/)?.[0]);
    process.exitCode = 1;
  })
  .finally(async () => browser?.close());
