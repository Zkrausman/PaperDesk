import test from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {inflateSync} from "node:zlib";

const read=(name)=>readFileSync(new URL("../public/icons/"+name,import.meta.url));
const carbon=[32,31,33,255],amber=[255,208,91,255];
const same=(a,b)=>a.every((v,i)=>v===b[i]);

// Generator uses deterministic unfiltered RGBA PNGs. Decode full pixel data
// rather than trusting dimensions or the maskable manifest declaration.
function decodePNG(bytes){
  assert.deepEqual([...bytes.subarray(0,8)],[137,80,78,71,13,10,26,10]);
  let pos=8,width,height,data=[];
  while(pos+12<=bytes.length){
    const n=bytes.readUInt32BE(pos),tag=bytes.subarray(pos+4,pos+8).toString();
    assert.ok(pos+12+n<=bytes.length);
    const payload=bytes.subarray(pos+8,pos+8+n);
    if(tag==="IHDR"){width=payload.readUInt32BE(0);height=payload.readUInt32BE(4);assert.deepEqual([...payload.subarray(8)],[8,6,0,0,0]);}
    if(tag==="IDAT")data.push(payload);
    pos+=12+n;if(tag==="IEND")break;
  }
  assert.equal(pos,bytes.length);assert.ok(width>0&&height>0);
  const raw=inflateSync(Buffer.concat(data)),stride=width*4+1;
  assert.equal(raw.length,stride*height);
  for(let y=0;y<height;y++)assert.equal(raw[y*stride],0);
  const at=(x,y)=>[...raw.subarray(y*stride+1+x*4,y*stride+5+x*4)];
  return {width,height,at};
}

test("SVG master is original, local and the classic copy and theme-aware glyph share geometry",()=>{
  const master=read("paperdesk.svg").toString();
  assert.match(master,/viewBox="0 0 512 512"/);
  assert.match(master,/#201f21/);assert.match(master,/#ffd05b/);
  assert.doesNotMatch(master,/<script|<image|href=|url\(/i);
  assert.deepEqual(readFileSync(new URL("../../web/paperdesk.svg",import.meta.url)),read("paperdesk.svg"));
  const app=readFileSync(new URL("../src/App.tsx",import.meta.url),"utf8");
  const geometry=s=>[...s.matchAll(/<rect (x="\d+" y="\d+" width="\d+" height="\d+" rx="\d+")/g)].map(m=>m[1]);
  const header=app.match(/className="pd-logo"[\s\S]*?<\/svg>/)?.[0]||"";
  assert.deepEqual(geometry(header),geometry(master).slice(1));
});

test("normal PNG variants retain rounded corners and PWA maskable mark stays in the 40% safe circle",()=>{
  for(const [name,size] of [["icon-192.png",192],["icon-256.png",256],["icon-512.png",512]]){
    const img=decodePNG(read(name));
    assert.equal(img.width,size);assert.equal(img.height,size);
    assert.equal(img.at(0,0)[3],0);
    assert.ok(same(img.at(Math.round(size*.32),Math.round(size*.42)),amber));
  }
  const mask=decodePNG(read("maskable-512.png"));
  assert.equal(mask.width,512);assert.equal(mask.height,512);
  let marked=0;
  for(let y=0;y<512;y++)for(let x=0;x<512;x++){
    const c=mask.at(x,y);
    assert.equal(c[3],255,"maskable background must be opaque");
    if(!same(c,carbon)){
      marked++;
      assert.ok(Math.hypot(x+.5-256,y+.5-256)<=204.8,"mark outside safe circle");
    }
  }
  assert.ok(marked>25000,"maskable mark should remain substantial");
  const touch=decodePNG(read("touch-180.png"));
  assert.equal(touch.width,180);assert.equal(touch.height,180);
  for(let y=0;y<180;y++)for(let x=0;x<180;x++)assert.equal(touch.at(x,y)[3],255);
});

test("multi-resolution ICO embeds exact-sized PNGs and has a crisp optically hinted 16px mark",()=>{
  const ico=read("favicon.ico");
  assert.equal(ico.readUInt16LE(0),0);assert.equal(ico.readUInt16LE(2),1);
  assert.equal(ico.readUInt16LE(4),6);
  let next=6+16*6;
  [16,32,48,64,128,256].forEach((size,i)=>{
    const at=6+i*16;
    assert.equal(ico[at]||256,size);assert.equal(ico[at+1]||256,size);
    assert.equal(ico.readUInt16LE(at+6),32);
    const bytes=ico.readUInt32LE(at+8),offset=ico.readUInt32LE(at+12);
    assert.equal(offset,next);next=offset+bytes;
    const img=decodePNG(ico.subarray(offset,next));
    assert.equal(img.width,size);assert.equal(img.height,size);
    if(size===16){
      for(const [x,y] of [[3,4],[2,7],[4,6],[9,6],[9,8],[12,11]])assert.ok(same(img.at(x,y),amber),`16px amber geometry ${x},${y}`);
      for(const [x,y] of [[3,7],[8,6],[9,7],[9,10]])assert.ok(same(img.at(x,y),carbon),`16px negative space ${x},${y}`);
    }
  });
  assert.equal(next,ico.length);
  assert.deepEqual(readFileSync(new URL("../../web/favicon.ico",import.meta.url)),ico);
});

test("both editor entries declare local favicon assets and PWA retains its required install icons",()=>{
  const modern=readFileSync(new URL("../index.html",import.meta.url),"utf8"),classic=readFileSync(new URL("../../web/index.html",import.meta.url),"utf8");
  assert.match(modern,/rel="icon" type="image\/svg\+xml" href="\/studio-next\/icons\/paperdesk.svg"/);
  assert.match(modern,/rel="icon" type="image\/x-icon" href="\/studio-next\/icons\/favicon.ico"/);
  assert.match(modern,/rel="apple-touch-icon" sizes="180x180" href="\/studio-next\/icons\/touch-180.png"/);
  assert.match(classic,/rel="icon" type="image\/svg\+xml" href="\/paperdesk.svg"/);
  assert.match(classic,/rel="icon" type="image\/x-icon" href="\/favicon.ico"/);
  const manifest=JSON.parse(readFileSync(new URL("../public/manifest.webmanifest",import.meta.url),"utf8"));
  assert.deepEqual(manifest.icons.map(({src,sizes,purpose})=>[src,sizes,purpose]),[
    ["/studio-next/icons/icon-192.png","192x192","any"],
    ["/studio-next/icons/icon-512.png","512x512","any"],
    ["/studio-next/icons/maskable-512.png","512x512","maskable"]
  ]);
  const vite=readFileSync(new URL("../vite.config.ts",import.meta.url),"utf8");
  for(const icon of ["paperdesk.svg","favicon.ico","touch-180.png","icon-256.png","icon-192.png","icon-512.png","maskable-512.png"])assert.ok(vite.includes(`"icons/${icon}"`));
});
