import test from "node:test";
import assert from "node:assert/strict";
import {compositionPreset,validComposition,moveWidget,newWidget,compositionFile} from "./widget-studio.mjs";
test("presets, spans, duplicate and overlap rejection, no implicit calendar",()=>{
 const p=compositionPreset();assert.ok(validComposition(p));assert.ok(p.every(w=>w.kind!=="calendar"));
 assert.equal(moveWidget(p,"note",1,0,2,1),null);
 assert.equal(moveWidget(p,"note",0,0,5,1),null);
 assert.equal(validComposition([...p,p[0]]),false);
 assert.equal(newWidget(p),null);
 const smaller=moveWidget(p,"note",0,0,1,1);assert.ok(smaller);
 const next=newWidget(smaller,"calendar");assert.ok(validComposition(next));assert.equal(next.at(-1).x,1);assert.equal(next.at(-1).kind,"calendar");
});
test("portable input rejects extra fields, invalid text, bad kind, and oversized data",()=>{
 const widgets=compositionPreset("minimal");
 assert.deepEqual(compositionFile(JSON.stringify({version:1,widgets})),widgets);
 assert.throws(()=>compositionFile(JSON.stringify({version:1,widgets,extra:true})));
 assert.throws(()=>compositionFile(" ".repeat(8193)));
 assert.equal(validComposition([{...widgets[0],body:"bad\u0000"}]),false);
 assert.equal(validComposition([{...widgets[0],kind:"url"}]),false);
});
