import test from "node:test";
import assert from "node:assert/strict";
import {createScene,removeScene,sceneKinds,stageTheme,removeTheme,makeCustomTheme,fitArtToDisplay,photoIndexAt,nextPageAt,dateValid,patchScene} from "../src/model.ts";
const initial={version:15,revision:7,scenes:[{id:"a",kind:"ambient",title:"Quiet"}],rotation:{pageIds:["a"],intervalMinutes:5,enabled:true,fullRefreshOnly:true,physicalUpdatesEnabled:false,adaptive:{zone:"UTC",fallback:"a",rules:[{pageId:"a",mode:"time",days:127,start:540,end:1020}]}},themeDefault:"original",extra:{unchanged:true}};
test("every scene kind creates schema-compatible defaults without changing unrelated fields",()=>{
  for(const kind of sceneKinds){
    const result=createScene(initial,kind);
    assert.ok(result);const scene=result.workspace.scenes[1];
    assert.equal(scene.kind,kind);assert.equal(scene.id,kind+"-1");
    assert.deepEqual(result.workspace.rotation.pageIds,["a",scene.id]);
    assert.strictEqual(result.workspace.extra,initial.extra);assert.strictEqual(result.workspace.rotation.adaptive,initial.rotation.adaptive);
  }
  let w=initial;
  for(let i=0;i<7;i++)w=createScene(w,"ambient").workspace;
  assert.equal(createScene(w,"weather"),null);
  assert.equal(removeScene(initial,"a"),null);
  const removed=removeScene(w,"a");
  assert.equal(removed.id,"ambient-1");
  assert.equal(removed.workspace.rotation.adaptive.fallback,"ambient-1");
  assert.equal(removed.workspace.rotation.adaptive.rules[0].pageId,"ambient-1");
  assert.equal(removed.workspace.scenes.length,7);
  assert.strictEqual(removed.workspace.extra,initial.extra);
  const patched=patchScene(initial,"a",{id:"bad",kind:"bad",title:"Renamed"});
  assert.equal(patched.scenes[0].id,"a");assert.equal(patched.scenes[0].kind,"ambient");
});
test("native framing never crops museum/seasonal art and does not remove gallery settings",()=>{
  const museum=fitArtToDisplay({id:"m",kind:"museum",title:"Art",museumCaption:true,museumContext:true,showHeader:true});
  assert.equal(museum.artFrame.fit,"contain");assert.equal(museum.museumCaption,false);assert.equal(museum.museumContext,false);
  assert.deepEqual(fitArtToDisplay({kind:"gallery",photoIds:[]}),{});
  const photo=fitArtToDisplay({kind:"gallery",photoIds:["p"],photoDither:"diffusion",photoIntervalMinutes:15});
  assert.equal(photo.photoFit,"cover");assert.equal(photo.photoDither,"diffusion");assert.equal(photo.photoIntervalMinutes,15);
  assert.equal(fitArtToDisplay({kind:"ambient"}).artFrame.fit,"cover");
});
test("monotonic preview rotation coalesces missed slots and photo rotation keeps an anchor",()=>{
  const rot={pageIds:["a","b","c"],intervalMinutes:5};
  assert.equal(nextPageAt(rot,0,"b"),"b");
  assert.equal(nextPageAt(rot,300000,"b"),"c");
  assert.equal(nextPageAt(rot,3*300000+7,"b"),"b");
  assert.equal(photoIndexAt({photoIds:["p","q","r"],photoIntervalMinutes:5},600000,1),0);
  assert.equal(photoIndexAt({photoIds:[]},600000,1),0);
  assert.ok(dateValid("2028-02-29"));assert.ok(!dateValid("2027-02-29"));assert.ok(!dateValid("2101-01-01"));
});
test("theme staging validates palette/name and deletion repairs all references",()=>{
  const preset={id:"newspaper",name:"Newspaper",background:"#F7F5EF",text:"#20201E",accent:"#20201E",secondary:"#39769B"};
  const custom=makeCustomTheme(initial,[preset],preset,"Newspaper");assert.equal(custom.id,"custom-1");assert.equal(custom.name,"Newspaper 2");
  assert.ok(stageTheme(initial,[preset],{...custom,name:"Newspaper"}).error);
  assert.ok(stageTheme(initial,[preset],{...custom,text:custom.background}).error);
  let w=stageTheme(initial,[preset],custom).workspace;
  w={...w,themeDefault:custom.id,themeSchedule:{enabled:true,dayTheme:custom.id,nightTheme:custom.id},scenes:[{...w.scenes[0],themeId:custom.id}]};
  const deleted=removeTheme(w,custom.id);
  assert.equal(deleted.themeDefault,"original");assert.equal(deleted.scenes[0].themeId,"");
  assert.deepEqual(deleted.themeSchedule,{enabled:true,dayTheme:"original",nightTheme:"midnight"});
  assert.equal(deleted.themes.length,0);
});

test("scene defaults match the host integration fixture",async()=>{
  const {readFileSync}=await import("node:fs");
  const expected=JSON.parse(readFileSync(new URL("scene-defaults.json",import.meta.url),"utf8"));
  const empty={...initial,scenes:[],rotation:{...initial.rotation,pageIds:[]}};
  assert.deepEqual(sceneKinds.map(kind=>createScene(empty,kind).workspace.scenes[0]),expected);
});
