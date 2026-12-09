import test from "node:test";
import assert from "node:assert/strict";
import {isArtFrameKind,defaultArtFrame,weekMonday,weekMinutes} from "./gallery-design.mjs";
test("art frames are opt-in for art kinds and native inks",()=>{
 assert.equal(isArtFrameKind("seasonal"),true);assert.equal(isArtFrameKind("weather"),false);
 const f=defaultArtFrame();assert.equal(f.mat,0);assert.equal(f.fit,"contain");assert.equal(f.matInk,"#F7F5EF");assert.equal(f.themeInks,true);f.mat=40;assert.equal(defaultArtFrame().mat,0);
});
test("weekly planner sorts unique valid times and finds local Monday",()=>{
 assert.deepEqual(weekMinutes(["20:00","","08:00"]),[480,1200]);
 for(const invalid of [["08:00","08:00"],["24:00"],[],["5:30"]])assert.throws(()=>weekMinutes(invalid));
 assert.equal(weekMonday(new Date(2026,11,8)),"2026-12-07");
});
