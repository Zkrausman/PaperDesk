import {test} from "node:test";
import assert from "node:assert/strict";
import {dailyFrameKey} from "./daily-frame.mjs";
test("daily art changes at UTC midnight, pinned art does not",()=>{
 const s={id:"daily",kind:"generative",artStyle:"woodblock",accent:"#588469"};
 const a=new Date("2026-12-08T00:00:00Z"), b=new Date("2026-12-08T23:59:59Z"), c=new Date("2026-12-09T00:00:00Z");
 assert.equal(dailyFrameKey(s,a),dailyFrameKey(s,b));
 assert.notEqual(dailyFrameKey(s,b),dailyFrameKey(s,c));
 assert.equal(dailyFrameKey({...s,artDate:"2026-01-01"},b),dailyFrameKey({...s,artDate:"2026-01-01"},c));
 assert.equal(dailyFrameKey({kind:"ambient"},a),null);
});
