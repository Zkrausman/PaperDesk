import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
const html=fs.readFileSync(new URL("./index.html",import.meta.url),"utf8");
const app=fs.readFileSync(new URL("./app.js",import.meta.url),"utf8");
const css=fs.readFileSync(new URL("./studio.css",import.meta.url),"utf8");
test("every static JavaScript control is present with unique identifiers",()=>{
 const matches=[...html.matchAll(/\bid="([\w-]+)"/g)].map(m=>m[1]);
 assert.equal(new Set(matches).size,matches.length);
 const ids=new Set(matches);
 for(const id of [...app.matchAll(/\$\("#([a-z][a-z0-9-]+)"\)/g)].map(m=>m[1]))assert.ok(ids.has(id),id);
 for(const id of [...html.matchAll(/\bfor="([\w-]+)"/g)].map(m=>m[1]))assert.ok(ids.has(id),id);
 assert.ok(ids.has("save-workspace"));assert.ok(ids.has("focus-preview"));assert.ok(ids.has("week-panel"));
});
test("one active inspector tab, three paired ARIA sections and native presentation dialog",()=>{
 const tabs=[...html.matchAll(/<button[^>]*id="tab-(appearance|content|schedule)"[^>]*role="tab"[^>]*aria-controls="panel-\1"[^>]*aria-selected="(true|false)"[^>]*>/g)];
 assert.equal(tabs.length,3);
 for(const [,name,selected] of tabs){
  const pattern=new RegExp('<section id="panel-'+name+'" role="tabpanel" aria-labelledby="tab-'+name+'"[^>]*>');
  const panel=html.match(pattern)?.[0];assert.ok(panel,name);assert.equal(panel.includes(" hidden"),selected==="false");
 }
 assert.equal(tabs.filter(t=>t[2]==="true").length,1);
 assert.match(html,/<dialog id="focus-preview"[^>]*aria-labelledby="focus-title"/);
 assert.match(app,/focusDialog\.showModal\(\)/);
 assert.match(app,/focusDialog\.addEventListener\("close"/);
});
test("layout uses native 5:3 view and explicit full viewport, tablet and narrow breakpoints",()=>{
 assert.match(css,/\.device-screen\{[^}]*aspect-ratio:5 \/ 3/);
 assert.match(css,/\.focus-canvas img\{[^}]*object-fit:contain/);
 assert.match(css,/@media\(min-width:1050px\)/);
 assert.match(css,/@media\(max-width:1049px\)/);
 assert.match(css,/@media\(max-width:720px\)/);
 assert.match(css,/@media\(prefers-reduced-motion:reduce\)/);
});
