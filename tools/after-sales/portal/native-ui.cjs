const { chromium } = require("playwright-core"),
  fs = require("fs"),
  crypto = require("crypto"),
  assert = require("assert/strict");
const accounts = JSON.parse(fs.readFileSync("/config/accounts.json", "utf8"));
const second = JSON.parse(fs.readFileSync("/config/qa-access.json", "utf8"));
const base = "https://pbl.npanhbao.dev";
const [code, mode] = process.argv.slice(2);
if (
  !/^QA-[0-9]{3}$/.test(code) ||
  !["exchange", "refund", "reject", "hold", "smoke"].includes(mode)
)
  throw Error("Provide an isolated order and scenario");
let browser,
  where = "",
  lastPage;
const pages = {},
  used = {};
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
function otp(key, tick) {
  const bits = [...key]
    .map((x) =>
      "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
        .indexOf(x)
        .toString(2)
        .padStart(5, "0"),
    )
    .join("");
  const msg = Buffer.alloc(8);
  msg.writeBigUInt64BE(BigInt(tick));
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
async function open(role) {
  where = role + " sign-in";
  const buyer = ["buyer", "other"].includes(role);
  if (!pages[role]) {
    const ctx = await browser.newContext({
      viewport: buyer
        ? { width: 390, height: 844 }
        : { width: 1380, height: 900 },
    });
    const p = await ctx.newPage();
    lastPage = p;
    p.setDefaultTimeout(32000);
    p.on("response", (r) => {
      const u = new URL(r.url());
      if (r.status() >= 400 && r.request().resourceType() === "document")
        console.log("document", r.status(), u.pathname.slice(0, 60));
    });
    await p.goto(base + "/hau-mai" + (buyer ? "" : "?view=staff"), {
      waitUntil: "domcontentloaded",
    });
    await p.locator("input[name=username]").waitFor();
    assert.equal(new URL(p.url()).origin, "https://auth-pbl6.hvduong.qzz.io");
    await p.fill("input[name=username]", accounts[role].username);
    await p.fill("input[name=password]", accounts[role].password);
    await p.locator("[name=login]").first().click();
    await p.waitForURL(
      (u) =>
        u.origin === base &&
        u.pathname === (buyer ? "/account/orders" : "/admin/care/returns"),
      { waitUntil: "domcontentloaded" },
    );
    console.log(role, "Keycloak callback OK");
    pages[role] = p;
    if (buyer) {
      if (role === "other") {
        await p.getByText("Chưa có đơn hàng để xử lý.").waitFor();
        console.log("foreign buyer empty");
        return p;
      }
      await p
        .locator('a[href="/care/returns?order=' + code + '"]')
        .first()
        .click();
      await p.waitForURL("**/care/returns?order=" + code, {
        waitUntil: "domcontentloaded",
      });
    } else {
      await p
        .locator('a[href="/admin/care/returns?order=' + code + '"]')
        .first()
        .click();
    }
  } else {
    await pages[role].goto(
      base +
        (buyer ? "/care/returns" : "/admin/care/returns") +
        "?order=" +
        code,
      { waitUntil: "domcontentloaded" },
    );
  }
  const p = pages[role];
  lastPage = p;
  await p.locator("[data-next]").waitFor();
  return p;
}
async function state(p) {
  return p.locator("[data-next]").getAttribute("data-next");
}
async function send(p, role, action, next) {
  where = role + " " + action;
  await p.fill("textarea[name=note]", "QA " + action + " • Kiểm tra hậu mãi");
  if (second[role].otp) {
    let tick = Math.floor(Date.now() / 30000);
    while (tick === used[role] || Date.now() % 30000 > 22000) {
      await sleep(1000);
      tick = Math.floor(Date.now() / 30000);
    }
    await p.fill("input[name=otp]", otp(second[role].otp, tick));
    used[role] = tick;
  }
  await p.locator('button[value="' + action + '"]').click();
  await p
    .locator('[data-next="' + next + '"],main p[role=alert]')
    .first()
    .waitFor();
  const actual = await state(p);
  console.log(action, actual, new URL(p.url()).searchParams.get("error") || "");
  assert.equal(actual, next);
}
async function run() {
  browser = await chromium.launch({
    executablePath: "/usr/bin/chromium",
    args: ["--no-sandbox", "--disable-dev-shm-usage"],
  });
  const p = await open("buyer");
  let stage = await state(p);
  console.log("initial", stage);
  if (mode === "smoke") return;
  if (stage === "create") {
    const other = await open("other");
    await other.goto(base + "/care/returns?order=" + code);
    await other
      .getByText("Không đọc được đơn hàng", { exact: false })
      .waitFor();
    console.log("wrong owner blocked");
    await other.context().close();
    lastPage = p;
    await p.selectOption(
      "select[name=kind]",
      mode === "refund" ? "refund" : "exchange",
    );
    await p.locator("input[type=number]").first().fill("2");
    if (mode === "exchange")
      await p.locator("input[type=number]").last().fill("1");
    await send(p, "buyer", "create", "review");
    stage = "review";
  }
  const seq = [
    ["review", "care", "review", "decide"],
    ["decide", "lead", "ask", "more"],
    ["more", "buyer", "more", "decide"],
    ["decide", "lead", "allow", "receive"],
    ["receive", "warehouse", "receive", "inspect"],
  ];
  if (mode === "refund")
    seq.push(
      ["inspect", "warehouse", "damaged", "approve"],
      ["approve", "approver", "approve", "accept"],
      ["accept", "accounting", "accept", "claim"],
      ["claim", "accounting", "claim", "start"],
      ["start", "accounting", "start", "issue"],
      ["issue", "control", "issue", "attach"],
      ["attach", "accounting", "attach", "verify"],
      ["verify", "control", "verify", "done"],
    );
  else if (mode === "reject")
    seq.splice(
      1,
      4,
      ["decide", "lead", "reject", "reject"],
      ["reject", "care", "close", "closed"],
    );
  else if (mode === "hold")
    seq.push(["inspect", "warehouse", "uncertain", "hold"]);
  else
    seq.push(
      ["inspect", "warehouse", "damaged", "pack"],
      ["pack", "warehouse", "pack", "dispatch"],
      ["dispatch", "warehouse", "dispatch", "confirm"],
      ["confirm", "buyer", "confirm", "exchanged"],
    );
  const start = seq.findIndex((x) => x[0] === stage);
  for (const [from, role, action, to] of seq.slice(
    start < 0 ? seq.length : start,
  )) {
    const page = await open(role);
    assert.equal(await state(page), from);
    if (action === "allow" && mode === "exchange")
      await page.locator('input[type=number][max="2"]').fill("1");
    if (action === "pack") {
      const denied = await open("accounting");
      assert.equal(await denied.locator("button[value=approve]").count(), 0);
      console.log("exchange excluded from finance");
    }
    let stale;
    if (action === "review") {
      stale = await page.context().newPage();
      await stale.goto(page.url());
      await stale.locator("button[value=review]").waitFor();
    }
    if (action === "dispatch") await open("buyer");
    if (action === "confirm") {
      assert.match(
        await page.locator("main").last().innerText(),
        /QA-[a-f0-9]{8}-/,
      );
    }
    await send(page, role, action, to);
    if (stale) {
      await stale.fill("textarea[name=note]", "QA stale review");
      await stale.locator("button[value=review]").click();
      await stale.waitForURL((u) => u.searchParams.get("error") === "409");
      await stale.close();
      console.log("stale submission blocked");
    }
    if (action === "dispatch") {
      await p.locator("[data-next=confirm]").waitFor({ timeout: 35000 });
      console.log("customer auto-refresh passed");
    }
  }
  const done = await open("buyer");
  assert.equal(await state(done), seq.at(-1)[3]);
  console.log("PASS", mode, code);
}
run()
  .catch(async (e) => {
    console.log("FAIL", where, e.name, e.stack?.match(/test.cjs:\d+/)?.[0]);
    try {
      console.log("path", new URL(lastPage.url()).pathname.slice(0, 65));
      for (const label of [
        "Đăng nhập",
        "Không đọc được",
        "chưa bật",
        "không hợp lệ",
        "không đúng",
        "Đơn hàng của tôi",
        "Yêu cầu",
        "Đổi trả",
        "Chưa thể xác minh",
        "Không có quyền",
        "Không tìm thấy",
        "Chưa có đơn hàng",
        "Please specify",
      ])
        if (await lastPage.getByText(label, { exact: false }).count())
          console.log("visible", label);
    } catch {}
    process.exitCode = 1;
  })
  .finally(async () => browser?.close());
