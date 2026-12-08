import { test } from "node:test";
import assert from "node:assert/strict";
import {weatherStatusText,weatherFrameKey} from "./weather-status.mjs";
test("weather status distinguishes unknown, stale, synthetic and empty",()=>{
 assert.match(weatherStatusText({available:false}),/No local forecast/);
 assert.match(weatherStatusText({available:true,place:"Synthetic coast",synthetic:true,stale:true,empty:true,issuedAt:"2026-12-08T08:00:00Z"}),/SYNTHETIC DEMO · STALE · NO DAILY DATA · Issued 2026-12-08 08:00 UTC/);
});
test("weather frame invalidates only on revision, freshness, unit or scene",()=>{
 const scene={id:"weather",kind:"weather",weatherUnit:"C"};
 const status={available:true,revision:"1",stale:false};
 const key=weatherFrameKey(scene,status);
 assert.equal(key,weatherFrameKey(scene,{...status,place:"changed metadata"}));
 assert.notEqual(key,weatherFrameKey(scene,{...status,revision:"2"}));
 assert.notEqual(key,weatherFrameKey(scene,{...status,stale:true}));
 assert.notEqual(key,weatherFrameKey({...scene,weatherUnit:"F"},status));
 assert.equal(null,weatherFrameKey({kind:"ambient"},status));
});
