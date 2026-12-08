import fs from 'node:fs/promises';
import path from 'node:path';
import assert from 'node:assert/strict';
import { chromium } from '@playwright/test';

// One scene definition produces native editable shapes and matching SVG/PNG previews.
const dir = path.resolve('docs/watch-party/diagrams');
const colors = {ink:'#172b4d', blue:'#eaf3ff', purple:'#f0edff', green:'#e9f6ed', amber:'#fff4da', gray:'#f3f5f8', orange:'#fff0e4'};
function scene(name,title,subtitle,height) {
  return {name,title,subtitle,width:1600,height,nodes:[],edges:[],texts:[],frames:[]};
}
function box(s,id,x,y,w,h,title,body,color='blue') {
  s.nodes.push({id,x,y,w,h,title,lines:body.split('\n'),fill:colors[color]});
}
function note(s,id,x,y,w,h,title,body) {box(s,id,x,y,w,h,title,body,'orange');}
function text(s,id,x,y,value,size=18,color=colors.ink) {s.texts.push({id,x,y,value,size,color});}
function edge(s,id,points,label,x,y,from=null,to=null) {s.edges.push({id,points,label,x,y,from,to});}
function frame(s,id,x,y,w,h,label) {s.frames.push({id,x,y,w,h,label});}

const h=scene('watch-party-high-level','Watch Party | implemented high-level design',
  '8 December 2026  /  one instance per service type  /  decision IDs map to document 24',1530);
box(h,'host',60,115,450,125,'Host browser','React / TypeScript / Shaka\nOnly host commands change shared playback.','blue');
box(h,'guest',575,115,450,125,'Guest browsers','Follow host program time; recover locally.\nChat, reactions and validated viewing reports.','blue');
box(h,'operator',1090,115,450,125,'Local operator browser','Exact-email Premium, fault scenarios,\nClickHouse aggregate dashboard.','orange');
frame(h,'private',45,320,1510,830,'Docker Compose private network | application authority stays internal');
box(h,'gateway',70,375,430,215,'Go gateway x1 | :8080','Public HTTP / JSON + WebSockets\nBuilt React assets + protected HLS files\nCore gRPC bridge; bounded socket queues\nRedis Pub/Sub + local hub fallback','blue');
box(h,'core',585,375,430,215,'Go transactional core x1','Private gRPC :9090; health :9091\nIdentity / party / host-device authority\nQuota + common viewing measurement\nSocial + media authorization','purple');
box(h,'worker',1100,375,430,215,'Go worker x1 | private :9092','SQL outbox publisher + Kafka consumers\nPrivate aggregate analytics HTTP\nSMTP / analytics / expiry / retention\nSQL receipts and generation checks','green');
edge(h,'client-gateway',[[285,240],[285,375]],'HTTP / WS',180,280,'host','gateway');
edge(h,'guest-gateway',[[800,240],[800,280],[455,280],[455,375]],'HTTP / WS',530,250,'guest','gateway');
edge(h,'operator-gateway',[[1315,240],[1315,305],[480,305],[480,375]],'Same public gateway; operator guard',865,278,'operator','gateway');
edge(h,'gateway-core',[[500,455],[585,455]],'gRPC',508,425,'gateway','core');
edge(h,'core-worker',[[1015,500],[1100,500]],'HTTP',1022,468,'core','worker');
box(h,'postgres',70,730,330,160,'PostgreSQL 17 x1','Authoritative state + ledger\nOutbox + encrypted mail intent\nCore + worker SQL clients','purple');
box(h,'redis',445,730,330,160,'Redis x1','Transient fan-out / presence\nRate limits; no durable authority\nSnapshot / history repairs gaps','gray');
box(h,'kafka',820,730,330,160,'Kafka KRaft x1','Durable queued event transport\nSingle broker / single partition\nAt-least-once publication','amber');
box(h,'clickhouse',1195,730,330,160,'ClickHouse x1','Validated product analytics\nPseudonymized events\nBounded aggregate queries','green');
edge(h,'sql',[[800,590],[800,645],[235,645],[235,730]],'Atomic authority + outbox',385,615,'core','postgres');
edge(h,'fanout',[[390,590],[390,685],[610,685],[610,730]],'Transient accepted-event fan-out',430,655,'gateway','redis');
edge(h,'queue',[[1230,590],[1230,675],[985,675],[985,730]],'Publish / consume',1005,643,'worker','kafka');
edge(h,'analytics',[[1360,590],[1360,730]],'Ingest / query',1370,640,'worker','clickhouse');
box(h,'media',70,965,430,145,'Media generator x1 + shared volume','FFmpeg synthetic VOD + rolling live HLS\nGateway reads volume; core authorizes\nNo video bytes on party WebSocket','blue');
box(h,'telemetry',585,965,430,145,'Operational telemetry','slog / OTel / Prometheus metrics\nOptional: Prometheus x1 + Grafana x1\nSeparate from product analytics','gray');
box(h,'mailpit',1100,965,430,145,'Mailpit x1','SMTP :1025; local inbox :8025\nEncrypted delivery intent kept separate\nEmail may retry after ambiguous success','green');
edge(h,'files',[[70,520],[25,520],[25,1035],[70,1035]],'HLS',5,910,'gateway','media');
edge(h,'mail',[[1530,520],[1575,520],[1575,1035],[1530,1035]],'SMTP',1530,918,'worker','mailpit');
text(h,'legend-title',60,1190,'Highlighted architecture choices',25);
note(h,'choices-a',60,1235,475,200,'C1-C4 | topology and authority','C1  Three Go processes; no replicas / K8s\nC2  Party + account share SQL transactions\nC3  Commit before accepted-event broadcast\nC4  Host alone controls the shared timeline');
note(h,'choices-b',565,1235,475,200,'C5-C8 | playback and delivery','C5  Guest DVR recovery stays local\nC6  Measure all; debit sponsored viewing only\nC7  Outbox -> Kafka -> per-sink receipts\nC8  ClickHouse aggregate-only dashboard');
note(h,'choices-c',1070,1235,475,200,'C9-C12 | privacy and boundaries','C9   Private mail and analytics separated\nC10  Guarded local operator controls\nC11  Content end keeps the room active\nC12  Modular code; local evidence only');
text(h,'footer',60,1480,'Only gateway exposes application ingress. Selected local dashboards bind loopback. No production capacity or commercial DRM claim.',17);

const d=scene('watch-party-data-flow','Watch Party | data-flow diagram',
  'Logical steps inside the same gateway, core and worker; boxes do not imply additional deployed services.',1815);
text(d,'online',60,115,'A  |  Transactional request and accepted-event delivery',25);
box(d,'browser',60,180,300,180,'1. Host / guest','Cookie + invitation/device proof\nControl / chat / interval reports\nClient input remains untrusted');
box(d,'ingress',450,180,300,180,'2. Gateway x1','Bounded HTTP / WS ingress\nExact Origin + connection proof\nInternal gRPC bridge');
box(d,'authority',840,180,300,180,'3. Core x1','Membership / expiry / epochs\nQuota and interval validation\nParty + account SQL transaction','purple');
box(d,'sqlstore',1230,180,310,180,'4. PostgreSQL','State + ledger + outbox\nPrivate notification intent\nCommit before acceptance','purple');
edge(d,'request',[[360,255],[450,255]],'HTTP/WS',365,220,'browser','ingress');
edge(d,'rpc',[[750,255],[840,255]],'gRPC',772,220,'ingress','authority');
edge(d,'commit',[[1140,255],[1230,255]],'SQL',1170,220,'authority','sqlstore');
edge(d,'accepted',[[990,360],[990,415],[600,415],[600,360]],'5. Accepted snapshot / event after commit',650,382,'authority','ingress');
edge(d,'delivered',[[450,305],[405,305],[405,415],[210,415],[210,360]],'6. WS delivery',235,382,'ingress','browser');
note(d,'redis-note',1050,395,490,105,'Redis is transient','Gateway fan-out + local fallback.\nSnapshots and history repair gaps.');
text(d,'playback',60,545,'B  |  Host authority, guest-local recovery and protected media',25);
box(d,'host-control',60,610,300,185,'Host browser','Controls + latest media report\nAuthority renewal ~1.5 seconds\nRefresh fences old host connection\nContent end still renews authority');
box(d,'canonical',450,610,300,185,'Core timeline / leases','Validate current host + epoch\nPersist canonical anchor/version\nGuest sessions survive host refresh\nOnly host maps shared live source','purple');
box(d,'guest-player',840,610,300,185,'Guest player','Follow accepted host program time\nDVR lag: local retry / reload / seek\nNo shared control commands\nMembership/permit gates still apply');
box(d,'protected',1230,610,310,185,'Protected HLS path','Guest -> gateway -> core auth\nGateway reads shared media files\nFFmpeg produces VOD/live fixtures\nSeparate from WS control traffic');
edge(d,'host-renew',[[360,685],[450,685]],'Renew',370,650,'host-control','canonical');
edge(d,'timeline',[[750,685],[840,685]],'Via gateway',752,650,'canonical','guest-player');
edge(d,'fetch',[[1140,685],[1230,685]],'HTTP HLS',1145,650,'guest-player','protected');
note(d,'measure',60,830,720,105,'All-viewer measurement','Premium + sponsored intervals use immutable title/billing sessions.\nOnly validated sponsored intervals debit the account allowance.');
note(d,'limits',810,830,730,105,'Recovery cannot grant authority','Guest trouble never pauses the host. Missing permission still stops playback.\nIf the host target itself is gone, only the host can change shared time.');
text(d,'async',60,995,'C  |  Durable asynchronous delivery and aggregate reads',25);
box(d,'outbox',60,1060,300,175,'PostgreSQL outbox','Domain event intent committed\nwith the original state change\nOriginal expiry + generation\nPrivate delivery payload separate','purple');
box(d,'publisher',450,1060,300,175,'Worker: publisher','Claim pending outbox records\nPublish with stable event ID\nMark delivered after Kafka ack\nCrash can replay publication','green');
box(d,'broker',840,1060,300,175,'Kafka KRaft','watchparty.events.v1\nAt-least-once queued transport\nIndependent consumer groups\nNo grant of playback authority','amber');
box(d,'consumers',1230,1060,310,175,'Worker: consumers','Same single Go worker process\nExpiry + generation checks\nPostgreSQL per-sink receipts\nSanitize / dedupe / retry','green');
edge(d,'claim',[[360,1130],[450,1130]],'Claim',377,1095,'outbox','publisher');
edge(d,'pub',[[750,1130],[840,1130]],'Publish',765,1095,'publisher','broker');
edge(d,'consume',[[1140,1130],[1230,1130]],'Consume',1147,1095,'broker','consumers');
box(d,'pg-receipts',60,1350,300,165,'SQL receipts / intent','Worker claims and sink receipts\nEncrypted notification payload\nNo globally atomic SMTP or\nSQL + ClickHouse transaction','purple');
box(d,'smtp',450,1350,300,165,'Mailpit SMTP','Private delivery only\nMay duplicate after ambiguous ack\nStable logical Message-ID\nNever sets admission / usedAt','green');
box(d,'ch',840,1350,300,165,'ClickHouse','Sanitized analytics events\nReplay/correction selection\nGeneration + expiry filters\nViewing / popularity / purchases','green');
box(d,'query',1230,1350,310,165,'Operator aggregate read','Browser -> gateway -> core\n-> private worker HTTP -> CH\nBounded query + guarded access\nBacklog / errors visible','orange');
edge(d,'notify',[[1325,1235],[1325,1280],[600,1280],[600,1350]],'Notification consumer -> SMTP; SQL receipt checks',660,1246,'consumers','smtp');
edge(d,'ingest',[[1450,1235],[1450,1315],[990,1315],[990,1350]],'Analytics consumer -> sanitized events',1015,1285,'consumers','ch');
edge(d,'query-ch',[[1230,1430],[1140,1430]],'Query',1155,1394,'query','ch');
edge(d,'consumer-sql',[[1540,1180],[1570,1180],[1570,1540],[210,1540],[210,1515]],'Consumer SQL receipts / private intent',70,1518,'consumers','pg-receipts');
text(d,'receipts-note',60,1560,'Consumer SQL reads/writes use the same PostgreSQL instance shown above. Sink receipts fence retries; analytics never authorizes playback.',18);
note(d,'pipeline-limit',60,1610,1480,115,'Failure boundaries','Database failure blocks new authority. Redis gaps repair from SQL. Kafka / ClickHouse / SMTP outages queue asynchronous work.\nQueries are bounded and eventual; local scenario buttons simulate failures, and their acknowledgement is not proof of a passing test.');
text(d,'d-footer',60,1770,'Decision rationale: document 24. Flow details and retry semantics: document 30. Production scale remains a separate validation obligation.',17);

const escape = value => String(value).replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;');
function render(s) {
  let seed=1;
  const elements=[];
  function base(id,type,x,y,w,h,fill='transparent') {
    return {id,type,x,y,width:w,height:h,angle:0,strokeColor:colors.ink,backgroundColor:fill,fillStyle:'solid',strokeWidth:1.5,strokeStyle:'solid',roughness:0,opacity:100,groupIds:[],frameId:null,roundness:null,seed:seed++,version:1,versionNonce:seed++,isDeleted:false,boundElements:[],updated:1,link:null,locked:false};
  }
  let svg='<svg xmlns="http://www.w3.org/2000/svg" width="'+s.width+'" height="'+s.height+'" viewBox="0 0 '+s.width+' '+s.height+'"><title>'+escape(s.title)+'</title><desc>'+escape(s.subtitle)+'</desc><defs><marker id="arrow" markerWidth="10" markerHeight="10" refX="8" refY="5" orient="auto"><path d="M0 0 L10 5 L0 10" fill="'+colors.ink+'"/></marker></defs><rect width="100%" height="100%" fill="#ffffff"/>';
  function drawText(id,x,y,value,size=18,weight=false,group=null) {
    const lines=value.split('\n');
    const width=Math.max(...lines.map(line=>line.length))*size*.56;
    const t={...base(id,'text',x,y,width,lines.length*size*1.25),strokeWidth:1,fontSize:size,fontFamily:2,text:value,originalText:value,textAlign:'left',verticalAlign:'top',baseline:size,containerId:null,autoResize:true,lineHeight:1.25};
    if(group)t.groupIds=[group];
    elements.push(t);
    svg+='<text data-group="'+(group||'')+'" x="'+x+'" y="'+y+'" font-family="Arial, sans-serif" font-size="'+size+'" font-weight="'+(weight?700:400)+'" fill="'+colors.ink+'">';
    lines.forEach((line,i)=>{svg+='<tspan x="'+x+'" dy="'+(i===0?size:i?size*1.25:0)+'">'+escape(line)+'</tspan>';});
    svg+='</text>';
  }
  drawText('title',60,30,s.title,34,true);
  drawText('subtitle',60,78,s.subtitle,18);
  for(const f of s.frames) {
    elements.push({...base(f.id,'rectangle',f.x,f.y,f.w,f.h),strokeStyle:'dashed',strokeColor:'#7b8798'});
    svg+='<rect x="'+f.x+'" y="'+f.y+'" width="'+f.w+'" height="'+f.h+'" rx="12" fill="none" stroke="#7b8798" stroke-dasharray="8 7"/>';
    drawText(f.id+'-label',f.x+550,f.y+12,f.label,18,true);
  }
  for(const n of s.nodes) {
    const group=n.id+'-group';
    elements.push({...base(n.id,'rectangle',n.x,n.y,n.w,n.h,n.fill),groupIds:[group],roundness:{type:3}});
    svg+='<rect x="'+n.x+'" y="'+n.y+'" width="'+n.w+'" height="'+n.h+'" rx="12" fill="'+n.fill+'" stroke="'+colors.ink+'" stroke-width="1.5"/>';
    drawText(n.id+'-title',n.x+17,n.y+15,n.title,21,true,group);
    drawText(n.id+'-body',n.x+17,n.y+54,n.lines.join('\n'),17,false,group);
  }
  for(const e of s.edges) {
    const [x,y]=e.points[0],xs=e.points.map(p=>p[0]),ys=e.points.map(p=>p[1]);
    const a={...base(e.id,'arrow',x,y,Math.max(...xs)-Math.min(...xs),Math.max(...ys)-Math.min(...ys)),points:e.points.map(p=>[p[0]-x,p[1]-y]),lastCommittedPoint:null,startBinding:e.from?{elementId:e.from,focus:0,gap:0}:null,endBinding:e.to?{elementId:e.to,focus:0,gap:0}:null,startArrowhead:null,endArrowhead:'arrow',elbowed:false};
    elements.push(a);
    for(const id of [e.from,e.to])if(id)elements.find(el=>el.id===id).boundElements.push({id:e.id,type:'arrow'});
    svg+='<polyline points="'+e.points.map(p=>p.join(',')).join(' ')+'" fill="none" stroke="'+colors.ink+'" stroke-width="1.8" marker-end="url(#arrow)"/>';
    const labelWidth=e.label.length*15*.55+12;
    elements.push({...base(e.id+'-bg','rectangle',e.x-5,e.y-2,labelWidth,24,'#ffffff'),strokeColor:'transparent',strokeWidth:0});
    svg+='<rect x="'+(e.x-5)+'" y="'+(e.y-2)+'" width="'+labelWidth+'" height="24" fill="#ffffff"/>';
    drawText(e.id+'-label',e.x,e.y,e.label,15);
  }
  for(const t of s.texts)drawText(t.id,t.x,t.y,t.value,t.size);
  svg+='</svg>';
  const ids=new Set(elements.map(el=>el.id));
  assert.equal(ids.size,elements.length,'Duplicate element IDs');
  for(const el of elements) {
    assert.ok(Number.isFinite(el.x)&&Number.isFinite(el.y)&&el.width>=0&&el.height>=0);
    if(el.type==='rectangle')assert.ok(el.x>=0&&el.y>=0&&el.x+el.width<=s.width&&el.y+el.height<=s.height,'Box outside canvas: '+el.id);
    for(const b of [el.startBinding,el.endBinding])if(b)assert.ok(ids.has(b.elementId),'Missing binding');
  }
  return {svg,excalidraw:JSON.stringify({type:'excalidraw',version:2,source:'Watch Party native diagram generator',elements,appState:{viewBackgroundColor:'#ffffff',gridSize:null},files:{}},null,2)};
}
await fs.mkdir(dir,{recursive:true});
const browser=await chromium.launch({headless:true});
try {
  for(const s of [h,d]) {
    const out=render(s);
    await fs.writeFile(path.join(dir,s.name+'.svg'),out.svg);
    await fs.writeFile(path.join(dir,s.name+'.excalidraw'),out.excalidraw);
    const page=await browser.newPage({viewport:{width:s.width,height:s.height},deviceScaleFactor:1});
    await page.setContent('<html><body style="margin:0">'+out.svg+'</body></html>');
    const overflow=await page.locator('svg text').evaluateAll(nodes=>nodes.filter(n=>{const b=n.getBBox();return b.x<0||b.y<0||b.x+b.width>1600;}).map(n=>n.textContent));
    assert.deepEqual(overflow,[],'Text outside canvas');
    const fit=await page.locator('svg text[data-group]').evaluateAll((nodes,boxes)=>nodes.filter(n=>{const box=boxes.find(b=>n.getAttribute('data-group')===b.id+'-group');if(!box)return false;const r=n.getBBox();return r.x<box.x||r.y<box.y||r.x+r.width>box.x+box.w-10||r.y+r.height>box.y+box.h-6;}).map(n=>n.textContent),s.nodes);
    assert.deepEqual(fit,[],'Text outside its box');
    await page.screenshot({path:path.join(dir,s.name+'.png'),fullPage:true});
    console.log(s.name+': validated '+JSON.parse(out.excalidraw).elements.length+' native elements; SVG and PNG rendered');
    await page.close();
  }
} finally {await browser.close();}

