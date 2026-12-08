import {test,expect,type Page} from "@playwright/test";
const base=process.env.PLAYWRIGHT_BASE_URL || "http://localhost:8081";
const key=process.env.OPERATOR_KEY;
test("guest typing and chat preserve both room screens and playback",async({page,browser})=>{
 test.skip(!key,"Isolated validation stack and OPERATOR_KEY required");
 test.setTimeout(60000);
 const errors:string[]=[];
 const observe=(target:Page,label:string)=>{
  target.on("pageerror",error=>{errors.push(label+": "+error.message);console.log("BROWSER ERROR",label,error.message)});
 };
 observe(page,"host");
 const headers={"X-Demo-Operator-Key":key!,Origin:base};
 expect((await page.request.post(base+"/api/v1/demo/operator/scenario",{headers,data:{name:"clean-start",confirmReset:true}})).ok()).toBeTruthy();
 await page.request.post(base+"/api/v1/demo/operator/sessions/new",{headers,data:{accountAlias:"hostA"}});
 const created=await page.request.post(base+"/api/v1/parties",{headers:{Origin:base,"Idempotency-Key":crypto.randomUUID()},data:{inviteeEmails:["guest.a@example.test"],initialContentId:"sample-vod-1"}});
 expect(created.status()).toBe(201);
 const room=await created.json();
 const guestContext=await browser.newContext({baseURL:base});
 try{
  await guestContext.request.post(base+"/api/v1/demo/operator/sessions/new",{headers,data:{accountAlias:"guestA"}});
  const guest=await guestContext.newPage();observe(guest,"guest");
  await page.goto(base+"/party/"+room.partyId);
  await guest.goto(room.invitations[0].url);
  await guest.getByRole("button",{name:"Open invitation"}).click();
  await expect(guest.locator(".chat-panel")).toBeVisible();
  await expect(page.locator(".host-controls")).toContainText("READY",{timeout:25000});
  await page.getByRole("button",{name:"Play for everyone"}).click();
  await expect.poll(()=>guest.locator("video").evaluate((v:HTMLVideoElement)=>v.currentTime),{timeout:20000}).toBeGreaterThan(1);
  const message=guest.getByLabel("Chat message");
  await message.pressSequentially("Hello from a guest",{delay:30});
  await expect(page.locator("main.room-page")).toBeVisible();
  await expect(guest.locator("main.room-page")).toBeVisible();
  expect(errors).toEqual([]);
  await guest.getByRole("button",{name:"Send message"}).click();
  for(const target of [page,guest]){
   await expect(target.getByText("Hello from a guest",{exact:true})).toBeVisible();
   await expect(target.locator("main.room-page")).toBeVisible();
  }
  const position=await guest.locator("video").evaluate((v:HTMLVideoElement)=>v.currentTime);
  await message.fill("Second guest message");
  await message.press("Enter");
  for(const target of [page,guest])await expect(target.getByText("Second guest message",{exact:true})).toBeVisible();
  for(const target of [page,guest]){
   const first=target.locator(".chat-message").filter({hasText:"Hello from a guest"}).locator(".chat-avatar");
   const second=target.locator(".chat-message").filter({hasText:"Second guest message"}).locator(".chat-avatar");
   await expect(second).toHaveAttribute("class",(await first.getAttribute("class"))!);
   const participant=target.locator(".people-list > div").filter({hasText:"guestA"}).locator(".person-avatar");
   const color=(element:Element)=>Array.from(element.classList).find(name=>name.startsWith("color-"));
   expect(await participant.evaluate(color)).toBe(await first.evaluate(color));
  }
  await expect.poll(()=>guest.locator("video").evaluate((v:HTMLVideoElement)=>v.currentTime),{timeout:15000}).toBeGreaterThan(position+1);
  await page.getByRole("button",{name:"Pause room"}).click();
  await page.getByLabel("Chat message").fill("Reply from the host");
  await page.getByRole("button",{name:"Send message"}).click();
  await expect(guest.getByText("Reply from the host",{exact:true})).toBeVisible();
  const avatarBefore=await guest.locator(".chat-message").filter({hasText:"Hello from a guest"}).locator(".chat-avatar").getAttribute("class");
  await guest.reload();
  await expect(guest.getByText("Second guest message",{exact:true})).toBeVisible();
  await expect(guest.locator(".chat-message").filter({hasText:"Hello from a guest"}).locator(".chat-avatar")).toHaveAttribute("class",avatarBefore!);
  expect(errors).toEqual([]);
 }finally{await guestContext.close();}
});
