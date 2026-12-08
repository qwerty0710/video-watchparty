import { test, expect } from "@playwright/test";
const base=process.env.PLAYWRIGHT_BASE_URL || "http://localhost:8081";
const key=process.env.OPERATOR_KEY;
test.describe("analytics and service scenario controls",()=>{
 test.skip(!key,"OPERATOR_KEY and isolated validation stack required");
 test.beforeEach(async({page})=>{
  const reset=await page.request.post(base+"/api/v1/demo/operator/scenario",{
   headers:{"X-Demo-Operator-Key":key!,Origin:base},data:{name:"clean-start",confirmReset:true}});
  expect(reset.ok()).toBeTruthy();
  await page.goto(base+"/operator");
  await page.getByLabel("Local operator key").fill(key!);
  await page.getByRole("button",{name:"Unlock operator dashboard"}).click();
 });
 test("shows real analytics, simulated purchases, and protects access",async({page})=>{
  test.setTimeout(75000);
  await expect(page.getByRole("heading",{name:"Product analytics"})).toBeVisible();
  await expect(page.getByText("No confirmed viewing yet.")).toBeVisible();
  const denied=await page.request.get(base+"/api/v1/demo/operator/analytics");
  expect([403,404]).toContain(denied.status());
  await page.request.post(base+"/api/v1/demo/operator/sessions/new",{
   headers:{"X-Demo-Operator-Key":key!,Origin:base},data:{accountAlias:"guestA",role:"GUEST"}});
  const backlog=page.getByRole("article",{name:"Delayed analytics delivery"});
  await backlog.getByRole("button",{name:"Simulate"}).click();
  const purchase=await page.request.post(base+"/api/v1/demo/purchases",{
   headers:{Origin:base,"Idempotency-Key":"analytics-browser"},data:{idempotencyKey:"analytics-browser"}});
  expect(purchase.ok()).toBeTruthy();
  await expect.poll(async()=>{
   const r=await page.request.get(base+"/api/v1/demo/operator/analytics",{headers:{"X-Demo-Operator-Key":key!}});
   return r.ok() ? (await r.json()).pipeline.pendingAnalytics : 0;
  },{timeout:15000}).toBeGreaterThan(0);
  await expect(page.getByTestId("simulated-purchases")).toHaveText("0");
  await backlog.getByRole("button",{name:"Restore service"}).click();
  await expect(page.getByTestId("simulated-purchases")).toHaveText("1",{timeout:60000});
 });
 test("one click pauses and restores delivery; destructive fixtures require consent",async({page})=>{
  const card=page.getByRole("article",{name:"Delayed analytics delivery"});
  await card.getByRole("button",{name:"Simulate"}).click();
  await expect(card.getByText("Active",{exact:true})).toBeVisible();
  const state=await page.request.get(base+"/api/v1/demo/operator/state",{headers:{"X-Demo-Operator-Key":key!}});
  expect((await state.json()).faults.some((f:{name:string})=>f.name==="outbox.pause")).toBe(true);
  await card.getByRole("button",{name:"Restore service"}).click();
  await expect(card.getByRole("button",{name:"Simulate"})).toBeVisible();
  const expiry=page.getByRole("article",{name:"Expired room"});
  await expect(expiry.getByRole("button",{name:"Simulate"})).toBeDisabled();
  await page.getByLabel("Allow scenario reset (clears demo data and revokes sessions)").check();
  await expiry.getByRole("button",{name:"Simulate"}).click();
  await expect(page.getByRole("status").filter({hasText:"Expired room"})).toContainText("Simulation applied",{timeout:20000});
  const after=await page.request.get(base+"/api/v1/demo/operator/state",{headers:{"X-Demo-Operator-Key":key!}});
  const result=await after.json();
  expect(result.scenario).toBe("expiry");
  expect(result.parties.some((p:{status:string})=>p.status==="EXPIRED")).toBe(true);
 });
 test("analytics outage is visible and recovers",async({page})=>{
  await page.route("**/api/v1/demo/operator/analytics",route=>route.fulfill({status:503,contentType:"application/json",body:JSON.stringify({error:{code:"ANALYTICS_UNAVAILABLE",message:"analytics temporarily unavailable"}})}));
  await page.getByRole("button",{name:"Refresh analytics"}).click();
  await expect(page.getByText("Analytics unavailable.")).toBeVisible();
  await page.unroute("**/api/v1/demo/operator/analytics");
  await page.getByRole("button",{name:"Refresh analytics"}).click();
  await expect(page.getByText("No confirmed viewing yet.")).toBeVisible();
 });

 test("real Premium players populate viewing and overlap without quota debit",async({page,browser})=>{
  test.setTimeout(65000);
  await page.getByLabel("Allow scenario reset (clears demo data and revokes sessions)").check();
  const pending=page.waitForResponse(r=>r.url().endsWith("/demo/operator/scenario") && r.request().method()==="POST");
  await page.getByRole("article",{name:"Premium viewing measurement"}).getByRole("button",{name:"Simulate"}).click();
  const seeded=await (await pending).json();
  const login=async(context:typeof page.request,alias:string)=>{
   const r=await context.post(base+"/api/v1/demo/operator/sessions/new",{
    headers:{"X-Demo-Operator-Key":key!,Origin:base},data:{accountAlias:alias,role:alias==="hostA"?"HOST":"GUEST"}});
   expect(r.ok()).toBeTruthy();
  };
  await login(page.request,"hostA");
  const host=await page.context().newPage();
  const guestContext=await browser.newContext({baseURL:base});
  try{
   await login(guestContext.request,"premiumGuest");
   const guest=await guestContext.newPage();
   await host.goto(base+"/party/"+seeded.partyId);
   await guest.goto(base+"/party/"+seeded.partyId);
   await expect(host.locator(".host-controls")).toContainText("READY",{timeout:25000});
   await host.getByRole("button",{name:"Play for everyone"}).click();
   await expect.poll(()=>guest.locator("video").evaluate((v:HTMLVideoElement)=>v.currentTime),{timeout:20000}).toBeGreaterThan(8);
   await expect.poll(async()=>{
    const r=await page.request.get(base+"/api/v1/demo/operator/analytics",{headers:{"X-Demo-Operator-Key":key!}});
    if(!r.ok())return false;
    const report=await r.json();
    return report.summary.uniqueViewers===2 && report.summary.groupMs>0 && report.summary.confirmedMs>0 && report.summary.chargedMs===0;
   },{timeout:20000,intervals:[1000]}).toBe(true);
   await expect(page.getByRole("table",{name:"Content viewing · immutable title attribution"})).toBeVisible();
   await expect(page.locator(".analytics-table")).toContainText("Signal One");
   await page.locator(".analytics-section").screenshot({path:"artifacts/analytics-dashboard.png"});
   await page.setViewportSize({width:390,height:844});
   expect(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth)).toBe(true);
   await page.getByRole("heading",{name:"Service corner cases"}).scrollIntoViewIfNeeded();
   await page.screenshot({path:"artifacts/analytics-mobile.png"});
   await host.getByRole("button",{name:"Pause room"}).click();
  }finally{await host.close();await guestContext.close();}
 });
});
