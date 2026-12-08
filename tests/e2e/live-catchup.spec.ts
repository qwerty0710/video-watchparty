import {test,expect} from "@playwright/test";
const base=process.env.PLAYWRIGHT_BASE_URL || "http://localhost:8081";
const key=process.env.OPERATOR_KEY;
test("a stale live guest reloads and follows the host without changing host playback",async({page,browser})=>{
 test.skip(!key,"Operator key and isolated validation stack required");
 test.setTimeout(75000);
 const headers={"X-Demo-Operator-Key":key!,Origin:base};
 expect((await page.request.post(base+"/api/v1/demo/operator/scenario",{headers,data:{name:"clean-start",confirmReset:true}})).ok()).toBeTruthy();
 await page.request.post(base+"/api/v1/demo/operator/sessions/new",{headers,data:{accountAlias:"hostA"}});
 const created=await page.request.post(base+"/api/v1/parties",{headers:{Origin:base,"Idempotency-Key":crypto.randomUUID()},data:{inviteeEmails:["guest.a@example.test"],initialContentId:"sample-live-1"}});
 expect(created.status()).toBe(201);
 const room=await created.json();
 let hostSnapshot:any;
 page.on("websocket",socket=>socket.on("framereceived",frame=>{
  try{const e=JSON.parse(String(frame.payload));if(e.type==="party.authority" || e.type==="playback.snapshot")hostSnapshot=e.payload.snapshot || e.payload;}catch{}
 }));
 await page.goto(base+"/party/"+room.partyId);
 await expect(page.locator(".host-controls")).toContainText("READY",{timeout:25000});
 const initial=await page.locator("video").evaluate((v:HTMLVideoElement)=>v.currentTime);
 await expect.poll(async()=>{
  const play=page.getByRole("button",{name:"Play for everyone"});
  if(await play.isVisible() && (await page.locator(".host-controls").textContent())?.includes("READY"))await play.click();
  const video=await page.locator("video").evaluate((v:HTMLVideoElement)=>({time:v.currentTime,paused:v.paused}));
  return !video.paused && video.time>initial+3;
 },{timeout:20000,intervals:[500]}).toBe(true);
 const state=async()=>{
  const r=await page.request.get(base+"/api/v1/demo/operator/state",{headers});
  expect(r.ok()).toBeTruthy();return (await r.json()).parties.find((p:{partyId:string})=>p.partyId===room.partyId);
 };
 const before=await state();
 const guestContext=await browser.newContext({baseURL:base});
 let poisoned=false;
 const forbidden:string[]=[];
 try{
  await guestContext.request.post(base+"/api/v1/demo/operator/sessions/new",{headers,data:{accountAlias:"guestA"}});
  const guest=await guestContext.newPage();
  guest.on("websocket",socket=>socket.on("framesent",frame=>{
   try{const e=JSON.parse(String(frame.payload));if(e.type==="host.media" || e.type==="playback.command")forbidden.push(e.type);}catch{}
  }));
  await guest.route("**/media/sample-live-1/index.m3u8?*",async route=>{
   if(poisoned){await route.continue();return}
   const response=await route.fetch();
   if(!response.ok()){await route.fulfill({response});return}
   const original=await response.text();
   const body=original.replace(/#EXT-X-PROGRAM-DATE-TIME:([^\r\n]+)/g,(_,stamp:string)=>
    "#EXT-X-PROGRAM-DATE-TIME:"+new Date(Date.parse(stamp)-180000).toISOString());
   poisoned=true;
   await route.fulfill({response,body});
  });
  await guest.goto(room.invitations[0].url);
  await guest.getByRole("button",{name:"Open invitation"}).click();
  await expect(guest.locator(".chat-panel")).toBeVisible();
  let last="";
  await expect.poll(async()=>{
   const host=await page.locator("video").evaluate((v:HTMLVideoElement)=>({program:Date.parse(v.dataset.playheadProgramTime || ""),paused:v.paused}));
   const viewer=await guest.locator("video").evaluate((v:HTMLVideoElement)=>({program:Date.parse(v.dataset.playheadProgramTime || ""),paused:v.paused}));
   const status=JSON.stringify({host,viewer,canonical:hostSnapshot && {program:hostSnapshot.anchorProgramTime,anchor:hostSnapshot.anchoredAt,server:hostSnapshot.serverTime,state:hostSnapshot.state},gate:(await guest.getByTestId("playback-gate").allTextContents()).join(" "),hostGate:(await page.getByTestId("playback-gate").allTextContents()).join(" ")});
   if(status!==last){console.log("LIVE_SYNC",status);last=status;}
   return !host.paused && !viewer.paused && Number.isFinite(viewer.program) && Math.abs(host.program-viewer.program)<2000;
  },{timeout:30000,intervals:[250,500,1000]}).toBe(true);
  expect(poisoned).toBe(true);
  expect(forbidden).toEqual([]);
  const after=await state();
  expect(after.state).toBe("PLAYING");
  expect(after.sequence).toBe(before.sequence);
  expect(after.hostEpoch).toBe(before.hostEpoch);
  await guest.getByLabel("Chat message").fill("Caught up without interrupting host");
  await guest.getByRole("button",{name:"Send message"}).click();
  await expect(page.getByText("Caught up without interrupting host",{exact:true})).toBeVisible();
 }finally{await guestContext.close();}
});
