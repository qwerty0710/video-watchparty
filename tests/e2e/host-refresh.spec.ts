import {test,expect} from "@playwright/test";
const base=process.env.PLAYWRIGHT_BASE_URL || "http://localhost:8081";
const key=process.env.OPERATOR_KEY;
test("sponsored guest resumes after host refresh without stale device or allowance stall",async({page,browser})=>{
 test.skip(!key,"Operator key and isolated stack required");
 test.setTimeout(65000);
 const headers={"X-Demo-Operator-Key":key!,Origin:base};
 expect((await page.request.post(base+"/api/v1/demo/operator/scenario",{headers,data:{name:"clean-start",confirmReset:true}})).ok()).toBeTruthy();
 await page.request.post(base+"/api/v1/demo/operator/sessions/new",{headers,data:{accountAlias:"hostA"}});
 const response=await page.request.post(base+"/api/v1/parties",{headers:{Origin:base,"Idempotency-Key":crypto.randomUUID()},data:{inviteeEmails:["guest.a@example.test"],initialContentId:"sample-vod-1"}});
 expect(response.status()).toBe(201);
 const room=await response.json();
 const guestContext=await browser.newContext({baseURL:base});
 const errors:string[]=[];
 try{
  await guestContext.request.post(base+"/api/v1/demo/operator/sessions/new",{headers,data:{accountAlias:"guestA"}});
  const guest=await guestContext.newPage();
  guest.on("response",async response=>{
   if(response.status()>=400 && response.url().includes("/permits")){
    const body=await response.json().catch(()=>({}));
    if(body.error?.code==="STALE_DEVICE")errors.push(body.error.code);
   }
  });
  await page.goto(base+"/party/"+room.partyId);
  await guest.goto(room.invitations[0].url);
  await guest.getByRole("button",{name:"Open invitation"}).click();
  await expect(page.locator(".host-controls")).toContainText("READY",{timeout:25000});
  await page.getByRole("button",{name:"Play for everyone"}).click();
  await expect.poll(()=>guest.locator("video").evaluate((v:HTMLVideoElement)=>v.currentTime),{timeout:15000}).toBeGreaterThan(2);
  await page.reload();
  await expect(page.locator(".host-controls")).toContainText("READY",{timeout:25000});
  await expect.poll(()=>guest.locator("video").evaluate((v:HTMLVideoElement)=>v.paused),{timeout:12000}).toBe(true);
  const paused=await guest.locator("video").evaluate((v:HTMLVideoElement)=>v.currentTime);
  await page.getByRole("button",{name:"Play for everyone"}).click();
  await expect.poll(()=>guest.locator("video").evaluate((v:HTMLVideoElement)=>v.currentTime),{timeout:22000}).toBeGreaterThan(paused+8);
  expect(errors).toEqual([]);
  await guest.getByLabel("Chat message").fill("Still here after host refresh");
  await guest.getByRole("button",{name:"Send message"}).click();
  await expect(page.getByText("Still here after host refresh",{exact:true})).toBeVisible();
 }finally{await guestContext.close();}
});
