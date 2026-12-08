import {test,expect} from "@playwright/test";
const base=process.env.PLAYWRIGHT_BASE_URL || "http://localhost:8081";
const key=process.env.OPERATOR_KEY;
test("content end keeps the host lease, guest chat, and next-title controls active",async({page,browser})=>{
 test.skip(!key,"Operator key and isolated stack required");
 test.setTimeout(65000);
 const headers={"X-Demo-Operator-Key":key!,Origin:base};
 expect((await page.request.post(base+"/api/v1/demo/operator/scenario",{headers,data:{name:"clean-start",confirmReset:true}})).ok()).toBeTruthy();
 await page.request.post(base+"/api/v1/demo/operator/sessions/new",{headers,data:{accountAlias:"hostA"}});
 const created=await page.request.post(base+"/api/v1/parties",{headers:{Origin:base,"Idempotency-Key":crypto.randomUUID()},data:{inviteeEmails:["guest.a@example.test"],initialContentId:"sample-vod-1"}});
 expect(created.status()).toBe(201);const room=await created.json();
 let finished=false,renewals=0;
 page.on("websocket",socket=>socket.on("framereceived",frame=>{
  try{const event=JSON.parse(String(frame.payload));if(finished && event.type==="lease.renewed")renewals++;}catch{}
 }));
 const guestContext=await browser.newContext({baseURL:base});
 try{
  await guestContext.request.post(base+"/api/v1/demo/operator/sessions/new",{headers,data:{accountAlias:"guestA"}});
  const guest=await guestContext.newPage();
  await page.goto(base+"/party/"+room.partyId);
  await guest.goto(room.invitations[0].url);
  await guest.getByRole("button",{name:"Open invitation"}).click();
  await expect(page.locator(".host-controls")).toContainText("READY",{timeout:25000});
  await page.getByRole("spinbutton",{name:"Seek seconds"}).fill("118");
  await page.getByRole("button",{name:"Seek seconds",exact:true}).click();
  await expect.poll(()=>page.locator("video").evaluate((v:HTMLVideoElement)=>v.currentTime)).toBeGreaterThan(117);
  await expect(page.locator(".host-controls")).toContainText("READY",{timeout:15000});
  await page.getByRole("button",{name:"Play for everyone"}).click();
  await expect.poll(()=>page.locator("video").evaluate((v:HTMLVideoElement)=>v.currentTime),{timeout:10000}).toBeGreaterThanOrEqual(119.9);
  await expect(page.getByRole("button",{name:"Play for everyone"})).toBeVisible({timeout:10000});
  finished=true;
  await expect.poll(()=>renewals,{timeout:15000,intervals:[500]}).toBeGreaterThanOrEqual(5);
  await expect(page.getByText("This device is no longer active",{exact:true})).toHaveCount(0);
  await guest.getByLabel("Chat message").fill("Chat survives content ending");
  await guest.getByRole("button",{name:"Send message"}).click();
  await expect(page.getByText("Chat survives content ending",{exact:true})).toBeVisible();
  await page.getByLabel("Change content").selectOption("sample-vod-2");
  await expect(page.locator(".host-controls")).toContainText("READY",{timeout:20000});
  await expect(page.getByRole("heading",{name:"Signal Two",exact:true})).toBeVisible();
 }finally{await guestContext.close();}
});
