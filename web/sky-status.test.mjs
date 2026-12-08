import {test} from "node:test";
import assert from "node:assert/strict";
import {skyStatusText,skyFrameKey} from "./sky-status.mjs";
test("sky status distinguishes unknown, stale, cached offline and exact observation",()=>{
 assert.match(skyStatusText({problem:"ambiguous-observation-time"}),/occurs twice/);
 const s={configured:true,city:"Example city",date:"2026-12-08",observation:"21:00",zone:"UTC",usno:"verified",jpl:"stale",jplProblem:"provider-rate-limited",jplVerified:"2026-12-08T12:00:00Z"};
 assert.match(skyStatusText(s),/JPL stale \(rate limited\).*verified 2026-12-08 12:00 UTC/);
 assert.match(skyStatusText({...s,jpl:"cached offline",jplProblem:undefined}),/cached offline/);
});
test("sky frame depends on exact observation key and data freshness but not check activity",()=>{
 const scene={id:"astronomy",kind:"astronomy",skyView:"tonight"};
 const s={revision:"a",jpl:"verified",usno:"verified",jplVerified:"2026-12-08T12:00:00Z"};
 assert.equal(skyFrameKey(scene,s),skyFrameKey(scene,{...s,checking:true}));
 assert.notEqual(skyFrameKey(scene,s),skyFrameKey(scene,{...s,revision:"b"}));
 assert.notEqual(skyFrameKey(scene,s),skyFrameKey(scene,{...s,jpl:"stale"}));
 assert.equal(skyFrameKey({...scene,skyView:"approximate"},s),null);
});
