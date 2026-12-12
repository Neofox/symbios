// Installed Chrome, same-origin Lab Vite proxy and one recorded local arm.
// Optional --runtime checks an already running private test runtime via /v1.
import assert from "node:assert/strict";
import { createReadStream, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { createInterface } from "node:readline";
import { parseArgs } from "node:util";
import { parse, type LabLineageEntry, type BlockPos, type LabVegetationSample } from "@symbios/contracts";
import { chromium, type Page } from "playwright-core";
import type { InstancedMesh } from "three";
import { sampleView } from "../render/field-overlay.ts";
import { sameSupport } from "../stream/field-session.ts";

const {values:{url,results,out,runtime}} = parseArgs({options:{
  url:{type:"string"},results:{type:"string"},out:{type:"string"},runtime:{type:"string"},
}});
assert(url && results && out, "Use --url URL --results DIR --out NEW_DIR");
mkdirSync(out);
const input = (name:string) => join(results,name);
const lines = (name:string) => createInterface({input:createReadStream(input(name)),crlfDelay:Infinity});
const report = parse("LabReport",JSON.parse(readFileSync(input("report.json"),"utf8")));
const recorded = report.vegetation!;
const start = parse("LabStart",await (await fetch(new URL("/v1/lab/start",url))).json());
assert.equal(start.runDigest,recorded.runDigest);
assert.equal(start.inputDigest,recorded.inputDigest);
assert.equal(start.bundleId,report.bundleId);
const trace: LabLineageEntry[] = [];
for await (const line of lines("lineage.jsonl")) trace.push(parse("LabLineageEntry",JSON.parse(line)));
const {caseId,arm} = report.experiment;
const initial = start.defaultSupport;
const visits = [{name:"opening",tick:0,bed:initial}];
const owners = new Map<string,string[]>();
const key = (p:BlockPos) => [p.x,p.y,p.z].join("/");
const byBed = new Map<string,{owner:string,tick:number}>();
let replacement = false, shade = false;
for await (const line of lines("owners.csv")) {
  const fields = line.split(",");
  if (fields[0]==="tick") continue;
  const [tick,owner,,stage,x,y,z] = fields as [string,string,string,string,string,string,string];
  const bed = {x:+x,y:+y,z:+z};
  const k = key(bed);
  if (caseId==="grove" && !recorded.inputs.regions[0]!.supports.some(p=>sameSupport(p,bed))) continue;
  const prev = byBed.get(k);
  if (prev && prev.owner !== owner && !replacement) {
    visits.push({name:"previous",tick:prev.tick,bed},{name:"replacement",tick:+tick,bed});
    replacement = true;
  }
  if (+fields[11]! > +fields[12]! && !shade) {
    visits.push({name:"shade",tick:+tick,bed});
    shade=true;
  }
  if ((sameSupport(bed,initial) || caseId==="grove") && !visits.some(v=>v.name===stage)) visits.push({name:stage,tick:+tick,bed});
  byBed.set(k,{owner,tick:+tick});
}
if (caseId==="competition" && arm==="shade") assert(shade, "No shaded plant in the recorded shade comparison");
if (caseId==="lineage") {
  const last = byBed.get(key(initial))!;
  const retirement = visits.find(v=>v.name==="withered");
  assert(retirement && visits.some(v=>v.name==="sprout"));
  if (arm==="seeded") assert(visits.some(v=>v.name==="fruiting"));
  if (arm==="dry") assert(trace.some(row=>row.transition==="drought"));
  visits.push({name:"absent",tick:last.tick+report.sampleEveryTicks,bed:initial});
  for (const e of trace) if (e.offspringId && e.support) {
    const name=visits.some(v=>v.name==="offspring")?"offspring-"+e.offspringId:"offspring";
    visits.push({name,tick:e.tick,bed:e.support});
  }
}
if (caseId==="geometry") {
  const upper=recorded.inputs.regions[0]!.supports.find(p=>p.y>initial.y)!;
  visits.push({name:"deck",tick:0,bed:upper},{name:"removed",tick:recorded.inputs.comparisonTicks.find(t=>t>recorded.inputs.commands[0]!.submitTick)!,bed:upper});
}
if (caseId==="grove") {
  assert(replacement,"No real replacement in the recorded gap");
  visits.push({name:"cleared",tick:recorded.inputs.comparisonTicks.find(t=>t>recorded.inputs.commands.at(-1)!.submitTick)!,bed:visits.find(v=>v.name==="replacement")!.bed});
}
visits.sort((a,b)=>a.tick-b.tick);
const wanted = new Set(visits.map(v=>v.tick));
// Replacement and offspring ticks are known only after the first pass.
// Retain exactly the pinned rows even in a multi-year arm.
const probes = new Set(visits.map(v=>v.tick+"/"+key(v.bed)));
for await(const line of lines("owners.csv")){
  const fields=line.split(",");
  const k=fields[0]+"/"+fields.slice(4,7).join("/");
  if (probes.has(k)) owners.set(k,fields);
}
const samples = new Map<number,LabVegetationSample>();
for await (const line of lines("samples.jsonl")) {
  const tick = Number(/^\{"tick":(\d+)/.exec(line)?.[1]);
  if (wanted.has(tick)) samples.set(tick,parse("LabVegetationSample",JSON.parse(line)));
}
assert.equal(samples.size,wanted.size);
const browser = await chromium.launch({channel:"chrome",headless:true});
const page = await browser.newPage({viewport:{width:1440,height:900}});
const errors:string[] = [];
page.on("pageerror",e=>errors.push(e.message));
const log:unknown[]=[];
async function ready(tick:number,bed:BlockPos) {
  await page.waitForFunction(({tick,bed})=>{
    const w=window.symbios, f=w?.scene.fieldFrame, b=f?.vegetation?.support;
    return w?.ready && f?.tick===tick && b?.x===bed.x && b.y===bed.y && b.z===bed.z &&
      document.querySelector<HTMLElement>("#scene-status")?.hidden &&
      document.querySelector("section[data-tick] svg") && !("destination" in w.transport && w.transport.destination!==undefined);
  },{tick,bed},{timeout:90000});
}
async function seek(tick:number) {
  await page.getByLabel("Target tick").fill(String(tick));
  await page.getByRole("button",{name:"Go",exact:true}).click();
}
async function inspect(v:typeof visits[number]) {
  const {tick,bed,name}=v;
  console.log(name,tick,key(bed));
  if (name==="deck") await page.getByText("Other layer",{exact:true}).click();
  else await page.evaluate(p=>{
    const t=window.symbios!.transport;
    if ("probe" in t) t.probe(p);
  },bed);
  if (caseId==="grove") await page.evaluate(view=>window.symbios!.scene.rig.go(view,true),sampleView(start,[],bed));
  if (await page.evaluate(()=>window.symbios!.driver.store.tick)!==tick) await seek(tick);
  await ready(tick,bed);
  const found=await page.evaluate(()=>{
    const w=window.symbios!, f=w.scene.fieldFrame!, id=f.vegetation!.ownerId;
    const owners:string[]=[];
    w.scene.vegetation!.group.traverseVisible(obj=>{
      const m=obj as InstancedMesh;
      if (m.isInstancedMesh && m.userData.primary) owners.push(...m.userData.owners.slice(0,m.count));
    });
    const summary=[...document.querySelectorAll(".ecology b")].map(b=>b.textContent);
    return {frame:f,epoch:w.driver.store.epoch,cursor:w.sync.status.eventCursor,summary,
      plant:id?w.sync.store!.plant(id):undefined,owners,
      inspector:document.querySelector(".tl")!.textContent,marker:document.querySelector("output")!.textContent};
  });
  const {frame,plant}=found;
  assert.equal(frame.eventCursor,found.cursor);
  assert.equal(frame.epoch,found.epoch);
  assert.equal(frame.bundleId,start.bundleId);
  assert.deepEqual(frame.lineage??[],trace.filter(e=>e.tick<=tick).slice(-256));
  const row=owners.get(tick+"/"+key(bed));
  assert.equal(frame.vegetation!.ownerId,row?.[1]);
  assert.equal(plant?.ownerId,row?.[1]);
  assert(found.inspector.includes(row?.[1]??"Empty bed"));
  if (row) {
    const p=frame.plants[0]!;
    assert.deepEqual(p.support,bed);
    assert.equal(p.ownerId,plant!.ownerId);
    assert.equal(plant!.stage,row[3]);
    assert.equal(found.owners.filter(x=>x===p.ownerId).length,1);
    assert.deepEqual([p.stage,p.ageMs,p.biomass,p.conditionPermille,p.lightPermille,p.effectiveLightPermille,
      p.waterRequestedMl,p.waterUptakeMl,p.competingWaterMl,p.nutrientsRequested,p.nutrientsTaken,p.competingNutrients,p.limitingFactor].map(String),
      [row[3],row[7],row[8],...row.slice(10,20)]);
    if (p.ageMs===0 && !start.blocks.plants.some(plant=>plant.ownerId===p.ownerId))
      assert(found.inspector.includes("Awaiting first root sample"));
    if (caseId==="lineage" && p.stage==="fruiting") assert(plant!.products.some(p=>p.fill==="full"));
  } else if (name==="absent") assert(!found.owners.includes(trace.find(r=>r.ownerId)!.ownerId!));
  if (name==="removed") assert.equal(frame.probe.status,"unknown");
  const pop=samples.get(tick)!.regions[0]!;
  const sp=await page.getByLabel("Biomass share species").inputValue();
  let mass=0,count=0,richness=0,share=0;
  for (const r of pop.species) {
    const live=r.stages.filter(s=>s.stage!=="withered"&&s.stage!=="seed");
    if (live.some(s=>s.count>0)) richness++;
    for(const s of live){mass+=s.biomass; count+=s.count; if(r.species===sp)share+=s.biomass}
  }
  const num=new Intl.NumberFormat("en-US",{maximumFractionDigits:2}).format;
  assert.deepEqual(found.summary,[num(mass),num(count),num(richness),mass?num(100*share/mass)+"%":"No mass"]);
  assert.equal(found.marker,"Sample · "+num(tick));
  await page.screenshot({path:join(out!,name+".png")});
  if (caseId==="grove" && name==="shade") {
    // Preserve the obstructed wide view. Fruiting stands on both sides
    // can hide an understory owner from a second direction as well.
    const view = sampleView(start,[],bed);
    for (const [suffix,yaw] of [["reverse",view.yaw+Math.PI],["west",-Math.PI/2],["east",Math.PI/2]] as const) {
      await page.evaluate(v=>window.symbios!.scene.rig.go(v,true),
        {...view,yaw,pitch:0.62,height:view.height*0.65});
      await ready(tick,bed);
      await page.screenshot({path:join(out!,"shade-"+suffix+".png")});
    }
  }
  log.push({name,tick,bed,plant,summary:found.summary,cursor:found.cursor,epoch:found.epoch});
}

// Count the displayed viewer as slot one. A fifth upgrade must be refused.
async function slots(p:Page){
  const params = new URLSearchParams({bundleId:start.bundleId,runDigest:recorded.runDigest,caseId,arm});
  const target = new URL("/v1/lab/fields?"+params,url);
  target.protocol="ws:";
  assert.deepEqual(await p.evaluate(async endpoint=>{
    const sockets:WebSocket[]=[];
    const opened:boolean[]=[];
    for(let i=0;i<4;i++)opened.push(await new Promise<boolean>(resolve=>{
      const ws=new WebSocket(endpoint);
      sockets.push(ws);
      ws.onopen=()=>resolve(true);
      ws.onerror=()=>resolve(false);
    }));
    for(const ws of sockets) ws.close();
    return opened;
  },target.href),[true,true,true,false]);
}

try {
  // Close the actual viewer socket without faking any stream messages.
  await page.addInitScript(() => {
    const active = new Set<WebSocket>();
    window.WebSocket = class extends WebSocket {
      constructor(url: string | URL, protocols?: string | string[]) {
        super(url, protocols);
        if (this.url.includes("/v1/lab/fields")) active.add(this);
        this.addEventListener("close", () => active.delete(this));
      }
    };
    window.addEventListener("disconnect-lab",()=>{for(const ws of active)ws.close();});
  });
  await page.goto(url);
  await ready(0,initial);
  await slots(page);
  const select = page.getByLabel("Biomass share species");
  const previous = await select.inputValue();
  await select.selectOption({index:0});
  const selected = await select.locator("option:checked").textContent();
  assert.deepEqual(await page.locator(".ecology .row > span").allTextContents(),[
    "Total biomass","Total plants","Species count",selected![0]!.toUpperCase()+selected!.slice(1)+" mass share",
  ]);
  await select.selectOption(previous);
  for (const visit of visits) await inspect(visit);
  const epoch=await page.evaluate(()=>window.symbios!.driver.store.epoch);
  const last=visits.at(-1)!;
  await page.getByLabel("Seek recorded sample").press("Home");
  await ready(0,last.bed);
  assert.notEqual(await page.evaluate(()=>window.symbios!.driver.store.epoch),epoch);
  // Pick the last sample through the plotted curve, then rewind again.
  const chart = page.locator(".ecology svg").first();
  await chart.evaluate(svg => {
    const box = svg.getBoundingClientRect();
    svg.dispatchEvent(new MouseEvent("click",{clientX:box.right}));
  });
  await ready(report.durationTicks,last.bed);
  if (caseId==="grove") {
    const view = sampleView(start,[],last.bed);
    await page.evaluate(v=>window.symbios!.scene.rig.go(v,true),{...view,height:view.height*3.8});
    await page.screenshot({path:join(out,"final-stand.png")});
  }
  await page.getByLabel("Seek recorded sample").press("Home");
  await ready(0,last.bed);
  await page.getByRole("button",{name:"Step",exact:true}).click();
  await ready(1,last.bed);
  await page.evaluate(()=>{window.dispatchEvent(new Event("disconnect-lab"));});
  await page.locator("#scene-status").filter({hasText:"Lab disconnected"}).waitFor();
  assert.equal(await page.evaluate(()=>window.symbios!.scene.fieldFrame),undefined);
  await page.getByText("Tools",{exact:true}).click();
  await page.getByText("Reconnect",{exact:true}).click();
  await ready(1,last.bed);
  await page.setViewportSize({width:390,height:844});
  const soil = page.locator(".tl details");
  if (await soil.count() && await soil.evaluate(d=>(d as HTMLDetailsElement).open)) await soil.locator("summary").click();
  await page.locator("details.ecology>summary").click();
  const mobile=visits.find(v=>v.name==="fruiting")??visits.find(v=>v.name==="sprout")??last;
  await inspect({...mobile,name:"mobile"});
  await page.locator(".tl .hint").last().scrollIntoViewIfNeeded();
  assert(await page.locator(".tl").evaluate(el=>{
    el.scrollTop=el.scrollHeight;
    const ok = Math.abs(el.scrollTop + el.clientHeight - el.scrollHeight) <= 1;
    el.scrollTop=0;
    return ok;
  }));
  await page.locator("details.ecology>summary").click();
  await page.screenshot({path:join(out,"mobile-charts.png")});
  if(runtime) {
    assert.equal((await fetch(new URL("/v1/lab/vegetation",runtime))).status,404);
    const live=new URL(url);
    live.searchParams.delete("stream");
    await page.setViewportSize({width:1440,height:900});
    await page.goto(live.href);
    await page.waitForFunction(()=>window.symbios?.ready&&window.symbios.mode==="live"&&window.symbios.driver.store.tick>0);
    await page.locator("#scene-status").waitFor({state:"hidden"});
    const plants=await page.evaluate(()=>window.symbios!.sync.store!.plants);
    assert(plants.length);
    assert(!JSON.stringify(plants).match(/cohorts|waterRequested|nutrientReserve|effectiveLight|lineage|limitingFactor/));
    assert.equal(await page.locator(".ecology").count(),0);
    await page.screenshot({path:join(out,"live.png")});
  }
  assert.deepEqual(errors,[]);
  writeFileSync(join(out,"proof.json"),JSON.stringify({run:recorded.runDigest,replacement,shade,log},null,2));
  console.log("Verified",visits.length,"visits",{replacement,shade});
} catch(error) {
  console.error(errors,await page.locator("body").innerText().catch(()=>""));
  await page.screenshot({path:join(out,"failure.png")}).catch(()=>{});
  throw error;
} finally { await browser.close(); }
