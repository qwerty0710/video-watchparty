import {test,expect} from "@playwright/test";
const base=process.env.PLAYWRIGHT_BASE_URL || "http://localhost:8081";
const key=process.env.OPERATOR_KEY;
test("claimed invitation survives leave, reload, and signing in again",async({page,browser})=>{
 test.skip(!key,"Operator key and isolated validation stack required");
 const headers={"X-Demo-Operator-Key":key!,Origin:base};
 const op=async(request:typeof page.request,path:string,data:unknown)=>{
  const r=await request.post(base+"/api/v1/demo/operator"+path,{headers,data});
  expect(r.ok()).toBeTruthy();return r;
 };
 await op(page.request,"/scenario",{name:"clean-start",confirmReset:true});
 await op(page.request,"/sessions/new",{accountAlias:"hostA"});
 const response=await page.request.post(base+"/api/v1/parties",{headers:{Origin:base,"Idempotency-Key":crypto.randomUUID()},data:{inviteeEmails:["guest.a@example.test"],initialContentId:"sample-vod-1"}});
 expect(response.status()).toBe(201);
 const created=await response.json();
 const guest=await browser.newContext({baseURL:base});
 try{
  await op(guest.request,"/sessions/new",{accountAlias:"guestA"});
  const target=await guest.newPage();
  await target.goto(created.invitations[0].url);
  await target.getByRole("button",{name:"Open invitation"}).click();
  await expect(target.locator(".chat-panel")).toBeVisible();
  await target.getByRole("button",{name:"Leave room",exact:true}).click();
  await target.getByLabel("Room ID").fill(created.partyId);
  await target.getByRole("button",{name:"Join room"}).click();
  await expect(target.locator(".chat-panel")).toBeVisible();
  await target.reload();
  await expect(target.locator(".chat-panel")).toBeVisible();
  await target.getByRole("button",{name:"Leave room",exact:true}).click();
  await target.getByRole("button",{name:"Sign out"}).click();
  await op(guest.request,"/sessions/new",{accountAlias:"guestA"});
  await target.goto(base+"/party/"+created.partyId);
  await expect(target.locator(".chat-panel")).toBeVisible();
 }finally{await guest.close();}
});
