import {test} from "node:test";
import assert from "node:assert/strict";
import {validateTheme,contrastRatio,effectiveTheme,deleteThemeReference,editorAppearance,themeFile} from "./theme-studio.mjs";
const midnight={id:"midnight",name:"Midnight",background:"#20201E",text:"#F7F5EF",accent:"#F0C84B",secondary:"#588469"};
const custom={...midnight,id:"custom-ink",name:"Ink"};
test("strict physical palette and minimum contrast",()=>{
 assert.equal(validateTheme(midnight),null);
 assert.ok(contrastRatio(midnight.text,midnight.background)>14);
 assert.match(validateTheme({...midnight,text:midnight.background}),/4.5/);
 assert.match(validateTheme({...midnight,accent:"#ABCDEF"}),/six display inks/);
 assert.match(validateTheme({...midnight,secondary:midnight.background}),/3:1/);
});
test("workspace inheritance and explicit original preserve reference semantics",()=>{
 assert.deepEqual(effectiveTheme({},midnight.id,[midnight],[custom]),midnight);
 assert.deepEqual(effectiveTheme({themeId:custom.id},midnight.id,[midnight],[custom]),custom);
 assert.equal(effectiveTheme({themeId:"original"},midnight.id,[midnight],[custom]),null);
});
test("deleting a custom theme clears default and page references, not other pages",()=>{
 const result=deleteThemeReference(custom.id,custom.id,[{id:"a",themeId:custom.id},{id:"b",themeId:"midnight"}],[custom]);
 assert.deepEqual(result,{themeDefault:"original",scenes:[{id:"a",themeId:""},{id:"b",themeId:"midnight"}],themes:[]});
 assert.equal(deleteThemeReference("midnight","original",[],[custom]),null);
});
test("portable theme JSON contains only roles; editor dark is a separate preference",()=>{
 const before=themeFile({...custom,private:"not exported"});
 assert.equal(JSON.parse(before).theme.private,undefined);
 assert.equal(editorAppearance("dark"),"dark");assert.equal(editorAppearance("invalid"),"light");
 assert.equal(themeFile(custom),before);
});
