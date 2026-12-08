import {test} from "node:test";
import assert from "node:assert/strict";
import {dailyFrameKey,museumSelectionKey,seasonalFrameKey} from "./daily-frame.mjs";
test("daily art changes at UTC midnight, pinned art does not",()=>{
 const s={id:"daily",kind:"generative",artStyle:"woodblock",accent:"#588469"};
 const a=new Date("2026-12-08T00:00:00Z"), b=new Date("2026-12-08T23:59:59Z"), c=new Date("2026-12-09T00:00:00Z");
 assert.equal(dailyFrameKey(s,a),dailyFrameKey(s,b));
 assert.notEqual(dailyFrameKey(s,b),dailyFrameKey(s,c));
 assert.equal(dailyFrameKey({...s,artDate:"2026-01-01"},b),dailyFrameKey({...s,artDate:"2026-01-01"},c));
 assert.equal(dailyFrameKey({kind:"ambient"},a),null);
});
test("astronomy uses selected civil zone, not browser or UTC date",()=>{
 const s={id:"sky",kind:"astronomy",skyZone:"America/New_York",skyLatitude:0,skyLongitude:0};
 const a=new Date("2026-12-08T23:50:00Z"),b=new Date("2026-12-09T00:01:00Z"),c=new Date("2026-12-09T05:00:00Z");
 assert.equal(dailyFrameKey(s,a),dailyFrameKey(s,b));
 assert.notEqual(dailyFrameKey(s,b),dailyFrameKey(s,c));
 assert.equal(dailyFrameKey({...s,skyDate:"2026-01-01"},b),dailyFrameKey({...s,skyDate:"2026-01-01"},c));
});
test("museum fixed selection remains stable while daily selection advances",()=>{
 const s={id:"museum",kind:"museum",museumWork:"daily",museumCaption:true,accent:"#588469"};
 const a=new Date("2026-12-08T23:59:59Z"),b=new Date("2026-12-09T00:00:00Z");
 assert.notEqual(dailyFrameKey(s,a),dailyFrameKey(s,b));
 assert.equal(dailyFrameKey({...s,museumWork:"great-wave"},a),dailyFrameKey({...s,museumWork:"great-wave"},b));
 assert.notEqual(dailyFrameKey(s,a),dailyFrameKey({...s,museumCaption:false},a));
});
test("shared location affects astronomy's day and city, explicit overrides are independent",()=>{
 const s={id:"sky",kind:"astronomy"};
 const a=new Date("2026-12-09T00:10:00Z"), b=new Date("2026-12-09T05:01:00Z");
 const p={configured:true,latitude:10.12,longitude:-20.57,city:"Demo Harbor",zone:"America/New_York"};
 assert.notEqual(dailyFrameKey(s,a,p),dailyFrameKey(s,b,p));
 assert.notEqual(dailyFrameKey(s,a,p),dailyFrameKey(s,a,{...p,city:"Another city"}));
 const override={...s,skyLatitude:0,skyLongitude:0,skyZone:"UTC"};
 assert.equal(dailyFrameKey(override,a,p),dailyFrameKey(override,a,{...p,latitude:20,city:"Another city"}));
});

test("museum curator layout and daily collection are separate native frame inputs",()=>{
 const d=new Date("2026-12-08T12:00:00Z"),s={id:"museum",kind:"museum",museumWork:"daily",museumCaption:true,accent:"#39769B"};
 const key=dailyFrameKey(s,d);assert.notEqual(dailyFrameKey({...s,museumContext:true},d),key);assert.notEqual(dailyFrameKey({...s,museumCollection:"japan"},d),key);
});

test("woodblock polling keys only visible artwork and fallback",()=>{
 const scene={id:"museum",museumWork:"daily",museumCollection:"woodblock",museumContext:true};
 const a={selected:{id:"ejiri"},fallback:false,selectionReason:"wind"};
 assert.equal(museumSelectionKey(scene,a),museumSelectionKey(scene,{...a,selectionReason:"updated forecast"}));
 assert.notEqual(museumSelectionKey(scene,a),museumSelectionKey(scene,{...a,selected:{id:"red-fuji"}}));
});

test("seasonal identity follows verified artwork rather than metadata",()=>{
 const scene={id:"seasonal",accent:"#39769B",seasonalMode:"auto"};
 const state={date:"2026-12-08",season:"winter",selected:{id:"hira-snow"},fallback:false};
 assert.equal(seasonalFrameKey(scene,state),seasonalFrameKey(scene,{...state,date:"2026-12-09",reason:"updated"}));
 assert.notEqual(seasonalFrameKey(scene,state),seasonalFrameKey(scene,{...state,selected:{id:"kanbara-snow"}}));
 assert.notEqual(seasonalFrameKey({...scene,museumCaption:true},state),seasonalFrameKey(scene,state));
});
