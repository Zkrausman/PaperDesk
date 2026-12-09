import test from "node:test";
import assert from "node:assert/strict";
import {existsSync,readFileSync,readdirSync} from "node:fs";
import {createHash} from "node:crypto";
import {inflateSync} from "node:zlib";

const read=name=>readFileSync(new URL("../public/icons/"+name,import.meta.url));
const sha=bytes=>createHash("sha256").update(bytes).digest("hex");
const approved="34efa92fd8108d09909d87c9ea86a05b1121986571d745bab8bf714d392691cf";
// Golden hashes from the approved JPEG's full-square area conversions.
// The independent generator -check is also run in CI to compare every
// output byte from the unchanged source; no optical hint or crop.
const hashes={
  "icon-192.png":"19db283d28ffc16fbb90a80f4bcbd4bd25d3f1fe4b993866ab0e5ff7a841daf8",
  "icon-256.png":"d96d28ea384ae081281e7e597ed6a8a35a6ddad1cc660f6a2011b948685caaab",
  "icon-512.png":"15e4bcf15ff892d7a33e9cd1dab740701ed77d027d11270bf9f47bf877bbbf02",
  "touch-180.png":"7ba330e2b7b85a2397451df16ea465dfe1c459163dbe65001db8bcdab02b29e5",
  "favicon.ico":"db9eb0e986998107e295e0a48c9cb1072ca7d8885092eef46f92f07d83d311c5"
};

// Check actual PNG size and full scanline payload; JPEG artwork is opaque,
// so every output retains the original background (RGB, no alpha mask).
function checkPNG(bytes,size){
  assert.deepEqual([...bytes.subarray(0,8)],[137,80,78,71,13,10,26,10]);
  let pos=8,header=false,ended=false,data=[];
  while(pos+12<=bytes.length){
    const n=bytes.readUInt32BE(pos),tag=bytes.subarray(pos+4,pos+8).toString();
    assert.ok(pos+12+n<=bytes.length);
    const payload=bytes.subarray(pos+8,pos+8+n);
    if(tag==="IHDR"){
      assert.equal(payload.readUInt32BE(0),size);
      assert.equal(payload.readUInt32BE(4),size);
      assert.deepEqual([...payload.subarray(8)],[8,2,0,0,0]);
      header=true;
    }
    if(tag==="IDAT")data.push(payload);
    pos+=12+n;
    if(tag==="IEND"){ended=true;break;}
  }
  assert.ok(header&&ended);assert.equal(pos,bytes.length);
  const raw=inflateSync(Buffer.concat(data)),stride=size*3+1;
  assert.equal(raw.length,stride*size);
  for(let y=0;y<size;y++)assert.ok(raw[y*stride]<=4);
}

test("owner-approved JPEG is retained byte-for-byte and exact derived icons are present",()=>{
  const original=readFileSync(new URL("../artwork/paperdesk-approved.jpeg",import.meta.url));
  assert.equal(sha(original),approved);
  assert.deepEqual(readdirSync(new URL("../public/icons/",import.meta.url)).sort(),Object.keys(hashes).sort());
  for(const [name,hash] of Object.entries(hashes))assert.equal(sha(read(name)),hash,name);
  assert.deepEqual(readFileSync(new URL("../../web/paperdesk.png",import.meta.url)),read("icon-192.png"));
  assert.deepEqual(readFileSync(new URL("../../web/favicon.ico",import.meta.url)),read("favicon.ico"));
  assert.equal(existsSync(new URL("../../web/paperdesk.svg",import.meta.url)),false);
});

test("normal icon variants retain the full opaque square at all requested sizes",()=>{
  for(const [name,size] of [["icon-192.png",192],["icon-256.png",256],["icon-512.png",512],["touch-180.png",180]])checkPNG(read(name),size);
});

test("multi-resolution ICO contains proportional PNGs, not a traced small-size mark",()=>{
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
    const png=ico.subarray(offset,next);checkPNG(png,size);
    if(size===256)assert.deepEqual(png,read("icon-256.png"));
  });
  assert.equal(next,ico.length);
});

test("both editor entries use the same unmodified logo and PWA declares only normal icons",()=>{
  const modern=readFileSync(new URL("../index.html",import.meta.url),"utf8");
  const classic=readFileSync(new URL("../../web/index.html",import.meta.url),"utf8");
  const app=readFileSync(new URL("../src/App.tsx",import.meta.url),"utf8");
  const modernCSS=readFileSync(new URL("../src/studio.css",import.meta.url),"utf8");
  const classicCSS=readFileSync(new URL("../../web/styles.css",import.meta.url),"utf8");
  assert.match(modern,/rel="icon" type="image\/png" sizes="192x192" href="\/studio-next\/icons\/icon-192\.png"/);
  assert.match(modern,/rel="icon" type="image\/x-icon" href="\/studio-next\/icons\/favicon\.ico"/);
  assert.match(modern,/rel="apple-touch-icon" sizes="180x180" href="\/studio-next\/icons\/touch-180\.png"/);
  assert.match(classic,/rel="icon" type="image\/png" sizes="192x192" href="\/paperdesk\.png"/);
  assert.match(classic,/rel="icon" type="image\/x-icon" href="\/favicon\.ico"/);
  assert.match(app,/<img className="pd-logo" src="\/studio-next\/icons\/icon-192\.png" alt=""/);
  assert.match(classic,/<img class="brand-mark" src="\/paperdesk\.png"[^>]*alt=""/);
  for(const [css,selector] of [[modernCSS,"pd-logo"],[classicCSS,"brand-mark"]]){
    const rule=css.match(new RegExp("\\."+selector+"\\s*\\{([^}]+)\\}"))?.[1]||"";
    assert.match(rule,/object-fit\s*:\s*contain/);
    assert.doesNotMatch(rule,/border-radius|filter\s*:|background\s*:|transform\s*:|clip-path|mask/);
  }
  const manifest=JSON.parse(readFileSync(new URL("../public/manifest.webmanifest",import.meta.url),"utf8"));
  assert.deepEqual(manifest.icons.map(({src,sizes,purpose})=>[src,sizes,purpose]),[
    ["/studio-next/icons/icon-192.png","192x192","any"],
    ["/studio-next/icons/icon-512.png","512x512","any"]
  ]);
  const vite=readFileSync(new URL("../vite.config.ts",import.meta.url),"utf8");
  for(const icon of Object.keys(hashes))assert.ok(vite.includes(`"icons/${icon}"`));
  assert.doesNotMatch(modern+classic+vite,/maskable-512|paperdesk\.svg/);
  const release=readFileSync(new URL("../../tools/build_host_release.py",import.meta.url),"utf8");
  for(const icon of ["PaperDesk.ico","PaperDesk-256.png","PaperDesk-512.png"])assert.ok(release.includes(icon));
  assert.doesNotMatch(release,/PaperDesk\.svg|maskable-512/);
});

test("header logo boxes enlarge proportionally without changing the approved artwork",()=>{
  const app=readFileSync(new URL("../src/App.tsx",import.meta.url),"utf8");
  const classic=readFileSync(new URL("../../web/index.html",import.meta.url),"utf8");
  const modernCSS=readFileSync(new URL("../src/studio.css",import.meta.url),"utf8");
  const classicCSS=readFileSync(new URL("../../web/styles.css",import.meta.url),"utf8");
  const classicStudio=readFileSync(new URL("../../web/studio.css",import.meta.url),"utf8");
  assert.match(app,/<img className="pd-logo"[^>]*width="56" height="56"/);
  assert.match(classic,/<img class="brand-mark"[^>]*width="48" height="48"/);
  assert.match(modernCSS,/\.pd-logo\{display:block;width:56px;height:56px;object-fit:contain;flex:none\}/);
  assert.match(modernCSS,/@media\(max-width:840px\)\{[\s\S]*?\.pd-logo\{width:48px;height:48px\}/);
  assert.match(modernCSS,/@media\(max-width:620px\)\{[\s\S]*?\.pd-logo\{width:40px;height:40px\}/);
  assert.match(classicCSS,/\.brand-mark\s*\{[^}]*width: 48px; height: 48px; object-fit: contain/);
  assert.match(classicStudio,/@media\(max-width:1049px\)\{[\s\S]*?\.brand-mark\{width:42px;height:42px;\}/);
  assert.match(classicStudio,/@media\(max-width:720px\)\{[\s\S]*?\.brand-mark\{width:36px;height:36px;\}/);
});
