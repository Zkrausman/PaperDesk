import test from "node:test";
import assert from "node:assert/strict";
import {saveStudio,RequestFailure} from "../src/api.ts";
import {nativePNG} from "../src/native.ts";

const fixture={version:15,revision:4,themeDefault:"original",scenes:[{id:"a",kind:"museum",title:"Artwork",museumWork:"daily",futureField:{value:1}}],rotation:{pageIds:["a"],intervalMinutes:30,enabled:false},photoCuration:{favorites:["p"]}};

test("CAS save submits the complete workspace, retains revision, and reports conflict",async t=>{
  const original=globalThis.fetch;
  t.after(()=>{globalThis.fetch=original;});
  globalThis.fetch=async (url,init)=>{
    assert.equal(url,"/api/workspace");
    assert.equal(init.method,"PUT");
    assert.deepEqual(JSON.parse(init.body),fixture);
    return new Response(JSON.stringify({...fixture,revision:5}),{status:200,headers:{"Content-Type":"application/json"}});
  };
  assert.equal((await saveStudio(fixture)).revision,5);
  globalThis.fetch=async()=>new Response("private server diagnostic",{status:409});
  await assert.rejects(saveStudio(fixture),e=>e instanceof RequestFailure&&e.status===409&&!e.message.includes("private"));
});

test("native PNG response is returned byte for byte and wrong dimensions fail closed",async t=>{
  const originalFetch=globalThis.fetch,originalImage=globalThis.Image;
  t.after(()=>{globalThis.fetch=originalFetch;if(originalImage===undefined)delete globalThis.Image;else globalThis.Image=originalImage;});
  const exactBytes=new Uint8Array([137,80,78,71,13,10,26,10,1,2,3]);
  const payload={scene:fixture.scenes[0],photoIndex:0};
  globalThis.fetch=async (url,init)=>{
    assert.equal(url,"/api/render-content");
    assert.equal(init.method,"POST");
    assert.deepEqual(JSON.parse(init.body),payload);
    return new Response(exactBytes,{headers:{"Content-Type":"image/png"}});
  };
  // Decoder stand-in verifies the byte-preserving client branch, not real
  // browser image acceptance. Real server PNGs are checked by Go PDK1 tests.
  globalThis.Image=class {naturalWidth=800;naturalHeight=480;async decode(){}};
  const blob=await nativePNG(payload,new AbortController().signal);
  assert.deepEqual(new Uint8Array(await blob.arrayBuffer()),exactBytes);
  globalThis.Image=class {naturalWidth=801;naturalHeight=480;async decode(){}};
  await assert.rejects(nativePNG(payload,new AbortController().signal),/frame size/);
});

test("server SVG charset media type takes the canonical six-ink canvas path",async t=>{
  const originals={fetch:globalThis.fetch,Image:globalThis.Image,document:globalThis.document};
  t.after(()=>{for(const [key,value] of Object.entries(originals)){if(value===undefined)delete globalThis[key];else globalThis[key]=value;}});
  globalThis.fetch=async()=>new Response("<svg/>",{headers:{"Content-Type":"image/svg+xml; charset=utf-8"}});
  globalThis.Image=class {naturalWidth=800;naturalHeight=480;async decode(){}};
  const rgba=new Uint8ClampedArray(800*480*4);
  rgba.set([216,80,69,128]);
  let put;
  const canvas={width:0,height:0,getContext:()=>({drawImage(){},getImageData(){return {data:rgba};},putImageData(data){put=data;}}),toBlob(cb,type){assert.equal(type,"image/png");cb(new Blob(["fixture"],{type}));}};
  globalThis.document={createElement(tag){assert.equal(tag,"canvas");return canvas;}};
  const result=await nativePNG({scene:fixture.scenes[0],photoIndex:0},new AbortController().signal);
  assert.equal(result.type,"image/png");assert.equal(canvas.width,800);assert.equal(canvas.height,480);
  assert.deepEqual([...put.data.slice(0,4)],[216,80,69,255]);
});
