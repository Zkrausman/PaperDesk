import test from "node:test";import assert from "node:assert/strict";import {timeMinutes,formatMinutes,canSelectAdaptive,validAdaptive,afterPageRemoved} from "./adaptive-scenes.mjs";
test("adaptive cadence cannot be bypassed by an earlier candidate",()=>{
 assert.equal(canSelectAdaptive(1000,300999,5),false);assert.equal(canSelectAdaptive(1000,301000,5),true);assert.equal(canSelectAdaptive(1000,1,5),false);assert.equal(canSelectAdaptive(0,999999,4),false);
 assert.equal(timeMinutes("23:59"),1439);assert.equal(timeMinutes("24:00"),null);assert.equal(formatMinutes(540),"09:00");
});
test("ordered adaptive rules validate bounds and page deletion has a fallback",()=>{
 const a={zone:"UTC",fallback:"a",rules:[{pageId:"b",mode:"time",days:62,start:1320,end:360}]};
 assert.ok(validAdaptive(a,["a","b"]));assert.equal(validAdaptive({...a,zone:"unknown"},["a","b"]),false);
 assert.equal(validAdaptive({...a,rules:[{...a.rules[0],end:1320}]},["a","b"]),false);
 const next=afterPageRemoved(a,["a"]);assert.ok(validAdaptive(next,["a"]));assert.equal(next.rules[0].pageId,"a");
});
