import {test,expect,type BrowserContext} from '@playwright/test';
const base=process.env.PLAYWRIGHT_BASE_URL || 'http://localhost:8081';
const key=process.env.OPERATOR_KEY;
async function operator(context:BrowserContext,path:string,body:unknown){
 const response=await context.request.post(base+'/api/v1/demo/operator'+path,{headers:{'X-Demo-Operator-Key':key!,Origin:new URL(base).origin},data:body});
 expect(response.ok()).toBeTruthy();return response;
}
test.describe('creator management',()=>{
 test.skip(!key,'OPERATOR_KEY is required for synthetic fixture setup');
 test.beforeEach(async({context})=>{await operator(context,'/scenario',{name:'clean-start',confirmReset:true});await operator(context,'/sessions/new',{accountAlias:'hostA'});});
 test('creator recovers the private roster and reissues the same invitation',async({page,context,browser})=>{
  const response=await context.request.post(base+'/api/v1/parties',{headers:{Origin:new URL(base).origin,'Idempotency-Key':crypto.randomUUID()},data:{inviteeEmails:['guest.a@example.test'],initialContentId:'sample-vod-1'}});
  expect(response.status()).toBe(201);const created=await response.json();
  await page.goto('/');await expect(page.getByRole('heading',{name:'Your active parties'})).toBeVisible();
  await page.getByRole('link',{name:'Manage invitations'}).click();
  await expect(page.getByText('guest.a@example.test',{exact:true})).toBeVisible();
  const reissue=page.waitForResponse(r=>r.url().endsWith('/reissue')&&r.request().method()==='POST');
  await page.getByRole('button',{name:'Reissue link'}).click();expect((await reissue).status()).toBe(202);
  await expect(page.getByLabel('Replacement invitation link')).toHaveValue(/\/invite\//);
  const guest=await browser.newContext({baseURL:base});try{
   await operator(guest,'/sessions/new',{accountAlias:'guestA'});
   const denied=await guest.request.get(base+'/api/v1/parties/'+created.partyId+'/invitations');expect(denied.status()).toBe(404);
   const roster=await context.request.get(base+'/api/v1/parties/'+created.partyId+'/invitations');expect((await roster.json()).items).toHaveLength(1);
  }finally{await guest.close();}
 });
 test('cancelling an unused party releases creation eligibility',async({context,page})=>{
  const created=await context.request.post(base+'/api/v1/parties',{headers:{Origin:new URL(base).origin,'Idempotency-Key':crypto.randomUUID()},data:{inviteeEmails:['guest.a@example.test']}});expect(created.status()).toBe(201);
  await page.goto('/');await page.getByRole('link',{name:'Manage invitations'}).click();page.once('dialog',dialog=>dialog.accept());
  await page.getByRole('button',{name:'Cancel unused room'}).click();
  await expect(page).toHaveURL(base+'/');await expect(page.getByText('No active parties yet.')).toBeVisible();
  const replacement=await context.request.post(base+'/api/v1/parties',{headers:{Origin:new URL(base).origin,'Idempotency-Key':crypto.randomUUID()},data:{inviteeEmails:['guest.a@example.test']}});expect(replacement.status()).toBe(201);
 });
});
