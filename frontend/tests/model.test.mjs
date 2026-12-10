import test from "node:test";
import assert from "node:assert/strict";
import {assertWorkspace,patchScene,moveScene,renderPayload,themeIdFor,toggleSchedule,setScheduleTheme,titleValid} from "../src/model.ts";
const scene={id:"a",kind:"gallery",title:"Quiet",photoIds:["p"],photoDither:"ordered",customFutureField:{x:7}};
const other={id:"b",kind:"museum",title:"Art",museumWork:"daily"};
const workspace={version:15,revision:7,scenes:[scene,other],rotation:{pageIds:["a","b"],intervalMinutes:30,enabled:false,adaptive:{zone:"UTC",fallback:"a",rules:[{pageId:"a",mode:"time",days:127,start:540,end:1020}]}},themeDefault:"original",photoCuration:{albums:[{id:"private-fixture"}]},themes:[{id:"custom-ink",name:"Ink",background:"#F7F5EF",text:"#20201E",accent:"#39769B",secondary:"#588469"}]};
const presets=[{id:"midnight",name:"Midnight"}];
test("common edits preserve unowned content and configuration exactly",()=>{
  const edited=patchScene(workspace,"a",{title:"Updated",showHeader:true});
  assert.deepEqual(edited.scenes[0],{...scene,title:"Updated",showHeader:true});
  assert.strictEqual(edited.scenes[1],other);
  assert.strictEqual(edited.photoCuration,workspace.photoCuration);
  assert.strictEqual(edited.rotation,workspace.rotation);
  assert.equal(edited.revision,7);
  assert.deepEqual(moveScene(edited,"a",1).rotation,{...workspace.rotation,pageIds:["b","a"]});
  assert.strictEqual(moveScene(edited,"a",-1),edited);
});
test("unsaved theme and day/night overrides are explicit in local render requests",()=>{
  const auto=setScheduleTheme(toggleSchedule(workspace,true),"dayTheme","custom-ink");
  assert.equal(themeIdFor(auto,scene,"auto","day"),"custom-ink");
  assert.equal(themeIdFor(auto,scene,"auto","night"),"midnight");
  assert.equal(renderPayload(auto,scene,presets,"day","night").theme.id,"custom-ink");
  assert.equal(renderPayload(auto,scene,presets,"night","day").theme.id,"midnight");
  assert.deepEqual(renderPayload(auto,{...scene,themeId:"original"},presets,"night","night").scene.themeId,"original");
  assert.equal(renderPayload(workspace,scene,presets,"auto","night").scene.themeId,"original");
  assert.equal(auto.themeDefault,workspace.themeDefault);
});
test("workspace loading refuses malformed rotation and unsafe numeric revision",()=>{
  assert.strictEqual(assertWorkspace(workspace),workspace);
  for(const broken of [{...workspace,revision:Number.MAX_SAFE_INTEGER+1},{...workspace,rotation:{...workspace.rotation,pageIds:["a","a"]}},{...workspace,scene:undefined,scenes:[]}])assert.throws(()=>assertWorkspace(broken));
  assert.ok(titleValid("A".repeat(48)));
  assert.ok(!titleValid("A".repeat(49)));
  assert.ok(!titleValid(" "));
  assert.ok(!titleValid("control\u0000"));
});

test("host schema gate rejects future workspaces and invalid rotation before opening editor",()=>{
  const valid={...workspace,rotation:{pageIds:["a","b"],intervalMinutes:30,enabled:false}};
  const nine=Array.from({length:9},(_,i)=>({...scene,id:"gallery-"+i}));
  const invalid=[
    {...valid,version:16},
    {...valid,version:0},
    {...valid,scenes:nine,rotation:{...valid.rotation,pageIds:nine.map(s=>s.id)}},
    {...valid,rotation:{...valid.rotation,intervalMinutes:4}},
    {...valid,rotation:{...valid.rotation,enabled:"false"}},
    {...valid,rotation:{...valid.rotation,adaptive:{zone:"UTC",fallback:"a",rules:[]}}},
    {...valid,scenes:[{...scene,kind:"not-supported"},other]},
  ];
  for(const [i,value] of invalid.entries())assert.throws(()=>assertWorkspace(value),undefined,"invalid host response "+i);
  assert.strictEqual(assertWorkspace(valid),valid);
});
