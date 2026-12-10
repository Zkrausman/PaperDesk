import test from "node:test";
import assert from "node:assert/strict";
import {boundedFile,addPhotoID,updateAlbum,setFavorite,availableCollection,officePayload,skyPayload,defaultAdaptive,checkedAdaptive,updateRule,setWidget,addCompositionWidget,moveCompositionWidget,deleteCompositionWidget,decodeComposition,exportComposition} from "../src/parity.ts";
const a="a".repeat(64),b="b".repeat(64);
const w={photoCuration:{favorites:[],albums:[]},other:{preserve:true}};
test("photo collection operations retain originals and enforce capacity/unique names",()=>{
  assert.ok(boundedFile({size:8*1024*1024},8*1024*1024));assert.ok(!boundedFile({size:0},10));
  assert.deepEqual(addPhotoID([a],a),[a]);assert.throws(()=>addPhotoID([],"bad"));
  const created=updateAlbum(w,"create","","Desk",[a,b,a]);
  assert.strictEqual(created.workspace.other,w.other);
  assert.deepEqual(availableCollection(created.workspace,"album:"+created.id,[b]),[b]);
  assert.throws(()=>updateAlbum(created.workspace,"create","","desk",[]));
  const favorite=setFavorite(created.workspace,a);assert.deepEqual(favorite.photoCuration.favorites,[a]);
  const removed=updateAlbum(favorite,"remove",created.id,"",[]);
  assert.deepEqual(removed.workspace.photoCuration.favorites,[a]);assert.equal(removed.workspace.photoCuration.albums.length,0);
});
test("provider inputs require explicit location and authorized contact, clear is offline",()=>{
  const profile={city:"Synthetic City",postalCode:"00000",lat:"0",lon:"0",zone:"UTC",provider:"manual"};
  assert.equal(officePayload(profile).latitude,0);
  assert.throws(()=>officePayload({...profile,lat:""}));assert.throws(()=>officePayload({...profile,zone:"Local"}));
  assert.deepEqual(officePayload(profile,true),{version:1,configured:false,latitude:0,longitude:0,weatherProvider:"manual"});
  const s={enabled:true,observation:"21:00",date:"",contact:""};
  assert.throws(()=>skyPayload(s,false));
  assert.equal(skyPayload(s,true).clearContact,false);
  assert.equal(skyPayload(s,true,true).enabled,false);
  assert.equal(skyPayload(s,true,true).clearContact,true);
});
test("ordered adaptive edits reject overlapping empty day/time and unknown refs",()=>{
  const s=defaultAdaptive(["a","b"],"a","UTC");
  assert.strictEqual(checkedAdaptive(s,["a","b"]),s);
  assert.deepEqual(updateRule(s,0,{pageId:"b"},["a","b"]).rules[0].pageId,"b");
  assert.throws(()=>updateRule(s,0,{days:0},["a","b"]));
  assert.throws(()=>updateRule(s,0,{end:540},["a","b"]));
});
test("widget edits, drag and keyboard placement share the bounded validator",()=>{
  const w=[{id:"note",kind:"text",title:"NOTE",body:"Quiet",font:"serif",x:0,y:0,w:2,h:1}];
  const withMetric=addCompositionWidget(w,"metric");
  assert.equal(withMetric.length,2);
  assert.throws(()=>moveCompositionWidget(withMetric,withMetric[1].id,0,0,1,1));
  assert.deepEqual(moveCompositionWidget(withMetric,withMetric[1].id,0,1,1,1)[1].y,1);
  assert.throws(()=>setWidget(w,"note",{title:""}));
  assert.throws(()=>deleteCompositionWidget(w,"note"));
  assert.deepEqual(decodeComposition(exportComposition(withMetric)),withMetric);
});

test("restore confirmation transmits exact previewed bytes and explicit receipt without retries", async()=>{
  const {confirmRestoreTransport}=await import("../src/local.ts");
  const original=globalThis.fetch, calls=[];
  const raw=new TextEncoder().encode('{ "scenes": [] }\n').buffer,receipt="ab".repeat(24);
  try{
    globalThis.fetch=async(path,init)=>{calls.push({path,init});return Response.json({applied:false},{status:409});};
    await assert.rejects(confirmRestoreTransport(raw,"invalid"));
    assert.equal(calls.length,0);
    const result=await confirmRestoreTransport(raw,receipt);
    assert.equal(result.status,409);assert.equal(result.ok,false);assert.equal(calls.length,1);
    assert.equal(calls[0].path,"/api/workspace/restore-confirm");
    assert.strictEqual(calls[0].init.body,raw);
    assert.equal(calls[0].init.headers["X-PaperDesk-Restore-Receipt"],receipt);
    assert.equal(calls[0].init.headers["X-PaperDesk-Restore-Confirm"],"restore");
    assert.equal(calls[0].init.cache,"no-store");
  }finally{globalThis.fetch=original;}
});

test("read-only cached metadata is not authority to mutate local content after a failed or pending refresh",async()=>{
  const {localContentDisabled}=await import("../src/parity.ts");
  // A previous profile and its status can remain visible while refresh fails.
  assert.equal(localContentDisabled(false,true),false);
  assert.equal(localContentDisabled(false,false),true);
  assert.equal(localContentDisabled(false,null),true);
  assert.equal(localContentDisabled(true,true),true);
  assert.equal(localContentDisabled(false,true),false); // later successful GET
});

test("a destructive confirmation cannot silently retarget when selection changes",async()=>{
  const {matchingConfirmation}=await import("../src/parity.ts");
  const pending={action:"delete",target:"note"};
  assert.equal(matchingConfirmation(pending,"delete","note"),true);
  assert.equal(matchingConfirmation(pending,"delete","metric"),false);
  assert.equal(matchingConfirmation(pending,"preset","note"),false);
  assert.equal(matchingConfirmation({action:"remove",target:"album-1"},"remove","album-2"),false);
  assert.equal(matchingConfirmation({action:"preset",target:"focus"},"preset","minimal"),false);
  assert.equal(matchingConfirmation(null,"delete","note"),false);
});
