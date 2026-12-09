import test from "node:test";
import assert from "node:assert/strict";
import {defaultCycle,cyclePhase,cycleDefault,cycleStatus,resetDeletedCycle} from "./theme-cycle.mjs";
test("live solar phase and manual preview choose independent palettes without modifying workspace",()=>{
 const schedule={enabled:true,dayTheme:"newspaper",nightTheme:"midnight"};
 assert.deepEqual(defaultCycle("newspaper"),{...schedule,enabled:false});
 assert.equal(cycleDefault("original",null,"night",{phase:"night"}),"original");
 assert.equal(cycleDefault("original",schedule,"auto",{phase:"night"}),"midnight");
 assert.equal(cycleDefault("original",schedule,"auto",null),"newspaper");
 assert.equal(cycleDefault("original",schedule,"day",{phase:"night"}),"newspaper");
 assert.equal(cycleDefault("original",schedule,"night",{phase:"day"}),"midnight");
 assert.equal(cyclePhase("auto",{phase:"invalid"}),"day");
 assert.deepEqual(schedule,{enabled:true,dayTheme:"newspaper",nightTheme:"midnight"});
 assert.equal(cycleDefault("bauhaus",{...schedule,enabled:false},"night",{phase:"night"}),"bauhaus");
});
test("solar status uses server local timestamps, DST offset included, fallback explicit",()=>{
 assert.match(cycleStatus(null),/day fallback/);
 assert.equal(cycleStatus({phase:"night",date:"2026-11-01",zone:"America/New_York",reason:"Local modeled sunrise and sunset",sunrise:"2026-11-01T06:25:00-05:00",sunset:"2026-11-01T16:55:00-05:00"}),"Night · 2026-11-01 · America/New_York · Local modeled sunrise and sunset · Rise 06:25 · Set 16:55");
 assert.deepEqual(resetDeletedCycle({dayTheme:"custom-a",nightTheme:"custom-a"},"custom-a"),{dayTheme:"original",nightTheme:"midnight"});
 assert.equal(resetDeletedCycle(null,"custom-a"),null);
});
