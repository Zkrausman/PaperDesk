import test from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import vm from "node:vm";

const source=readFileSync(new URL("../sw-source.js",import.meta.url),"utf8");
const paths=["/studio-next/offline.html","/studio-next/manifest.webmanifest","/studio-next/icons/icon-192.png","/studio-next/assets/main-abc.js"];
function harness(){
  const listeners={},added=[],deleted=[],fetches=[],matches=[];
  let rejectNetwork=false;
  const cache={addAll:async files=>added.push(...files),match:async path=>{matches.push(path);return {static:path};}};
  const caches={open:async()=>cache,keys:async()=>["unrelated-cache","paperdesk-next-static-old","paperdesk-next-static-fixture"],delete:async name=>{deleted.push(name);return true;}};
  const self={location:{origin:"https://local.test"},addEventListener:(name,listener)=>listeners[name]=listener};
  const fetch=async request=>{fetches.push(request.url);if(rejectNetwork)throw Error("offline");return {network:request.url};};
  vm.runInNewContext(source.replace("__PAPERDESK_VERSION__","fixture").replace("__PAPERDESK_ASSETS__",JSON.stringify(paths)),{self,caches,fetch,URL,Response});
  function event(name,request){let promise;listeners[name]({request,waitUntil:p=>promise=p,respondWith:p=>promise=p});return promise;}
  return {event,added,deleted,fetches,matches,offline:()=>rejectNetwork=true};
}
test("versioned precache contains exact static allowlist and activation deletes only old PaperDesk caches",async()=>{
  const h=harness();await h.event("install");assert.deepEqual(h.added,paths);
  await h.event("activate");assert.deepEqual(h.deleted,["paperdesk-next-static-old"]);
  assert.ok(!source.includes("cache.put"));
});
test("private API/photos/writes are never intercepted or queued",()=>{
  const h=harness();for(const req of [
    {method:"GET",url:"https://local.test/api/workspace"},
    {method:"GET",url:"https://local.test/api/photos/fixture/thumbnail"},
    {method:"PUT",url:"https://local.test/api/workspace"},
    {method:"POST",url:"https://local.test/api/render-content"},
    {method:"GET",url:"https://local.test/studio-next/assets/private-unlisted.js"},
    {method:"GET",url:"https://local.test/studio-next/assets/main-abc.js?private=1"},
    {method:"GET",url:"https://other.test/studio-next/assets/main-abc.js"},
    {method:"POST",url:"https://local.test/studio-next/assets/main-abc.js"}
  ])assert.equal(h.event("fetch",req),undefined);
  assert.equal(h.fetches.length,0);assert.equal(h.matches.length,0);
});
test("live nonce-bearing shell is network-only; offline fallback is static",async()=>{
  const h=harness();const request={method:"GET",mode:"navigate",url:"https://local.test/studio-next/"};
  assert.deepEqual(await h.event("fetch",request),{network:request.url});
  assert.equal(h.matches.length,0);
  h.offline();assert.deepEqual(await h.event("fetch",request),{static:"/studio-next/offline.html"});
  assert.deepEqual(await h.event("fetch",{method:"GET",url:"https://local.test/studio-next/assets/main-abc.js"}),{static:"/studio-next/assets/main-abc.js"});
});
test("manifest declares scoped standalone app with original icons at exact sizes",()=>{
  const m=JSON.parse(readFileSync(new URL("../public/manifest.webmanifest",import.meta.url),"utf8"));
  assert.equal(m.start_url,"/studio-next/");assert.equal(m.scope,"/studio-next/");assert.equal(m.display,"standalone");
  for(const icon of m.icons){
    const b=readFileSync(new URL("../public/"+icon.src.replace("/studio-next/",""),import.meta.url));
    assert.equal(b.subarray(1,4).toString(),"PNG");
    const size=Number(icon.sizes.split("x")[0]);
    assert.equal(b.readUInt32BE(16),size);assert.equal(b.readUInt32BE(20),size);
  }
});
