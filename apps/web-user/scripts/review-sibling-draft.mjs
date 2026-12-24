import assert from "node:assert/strict";
import { build } from "esbuild";
import { chromium } from "playwright-core";

const bundle = await build({
  stdin: { contents: 'import {createRoot} from "react-dom/client";import {OrderReviews} from "./customer";const root=createRoot(document.querySelector("main"));window.showOrder=id=>root.render(<OrderReviews orderId={id} lines={[]}/>);window.showOrder("one");',resolveDir:process.cwd(),loader:"tsx"},
  bundle:true,write:false,outdir:"dist",jsx:"automatic",define:{"process.env.NODE_ENV":'"production"'}
});
const js = bundle.outputFiles.find(f=>f.path.endsWith(".js")).text;
const browser = await chromium.launch({executablePath:process.env.CHROME,headless:true});
try {
  for (const mode of ["refresh","outage","forbidden","expired","missing","switch"]) {
    const page = await browser.newPage();
    page.setDefaultTimeout(5000);
    const lines = ["first","second"].map(id=>({order_line_id:id,sku_code:id,review:null}));
    const keys=[];
    let reads=0;
    await page.route("**/*",async route=>{
      const req=route.request(), path=new URL(req.url()).pathname;
      if(path==="/")return route.fulfill({contentType:"text/html", body:"<main></main>"});
      if(path==="/api/reviews/orders/two")return route.fulfill({json:{lines:lines.map(l=>({...l,review:null}))}});
      if(path==="/api/reviews/orders/one"){
        reads++;
        if(reads===2 && mode!=="refresh")return route.fulfill({status:mode==="outage"?503:mode==="expired"?401:mode==="missing"?404:403,json:{}});
        return route.fulfill({json:{lines}});
      }
      if(path==="/api/reviews/submissions"){
        const body=req.postDataJSON();
        if(body.order_line_id==="second"){
          keys.push(req.headers()["idempotency-key"]);
          return route.fulfill({status:503,json:{}});
        }
        lines[0].review={id:"accepted",version:1,stars:5,comment:"",created:new Date().toISOString(),photos:[]};
        return route.fulfill({json:{}});
      }
      return route.abort();
    });
    await page.goto("http://127.0.0.1/");
    await page.addScriptTag({content:js});
    const first=page.locator("article").nth(0), second=page.locator("article").nth(1);
    for(const [item,stars] of [[first,5],[second,4]]){
      await item.getByText("Viết đánh giá").click();
      await item.getByLabel(stars+" sao").check();
    }
    await second.locator("textarea").fill("Giữ bản nháp này");
    await second.getByText("Gửi đánh giá").click();
    await second.getByRole("alert").waitFor();
    await second.locator("input[type=file]").setInputFiles({name:"sample.png",mimeType:"image/png",buffer:Buffer.from([1])});
    if(mode==="switch"){
      await page.evaluate(()=>window.showOrder("two"));
      await page.getByText("Viết đánh giá").nth(1).waitFor();
      assert.equal(await page.locator("textarea").count(),0);
      await second.getByText("Viết đánh giá").click();
      assert.equal(await second.locator("textarea").inputValue(),"");
      assert.equal(await second.locator("input:checked,img").count(),0);
      console.log("PASS",mode);
      await page.close();
      continue;
    }
    await first.getByText("Gửi đánh giá").click();
    if(mode==="missing"){
      await page.locator("section").waitFor({state:"detached"});
      assert.equal(await page.locator("textarea").count(),0);
      console.log("PASS",mode);
      await page.close();
      continue;
    }
    if(mode!=="refresh"){
      await page.getByText("Thử lại",{exact:true}).waitFor();
      assert.equal(await page.locator("textarea:visible").count(),0);
      await page.getByText("Thử lại",{exact:true}).click();
    }
    await first.getByText("Sửa đánh giá").waitFor();
    if(mode==="forbidden" || mode==="expired"){
      assert.equal(await page.locator("textarea").count(),0);
    } else {
      assert.equal(await second.locator("textarea").count(),1,"draft unmounted on sibling save");
      assert.equal(await second.locator("textarea").inputValue(),"Giữ bản nháp này");
      assert.ok(await second.getByLabel("4 sao").isChecked());
      await second.getByLabel("Bỏ ảnh sample.png").click();
      await second.getByText("Gửi đánh giá").click();
      await second.getByRole("alert").waitFor();
      assert.ok(keys[0] && keys.length===2 && keys[0]===keys[1]);
    }
    console.log("PASS",mode);
    await page.close();
  }
} finally { await browser.close(); }
