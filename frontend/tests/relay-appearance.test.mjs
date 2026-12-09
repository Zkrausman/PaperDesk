import test from "node:test";
import assert from "node:assert/strict";
import {createHash} from "node:crypto";
import {readFileSync} from "node:fs";
import {appearanceKey,relayDefault,relayPresets,relayTokens,readRelayAppearance,writeRelayAppearance,choosePreset,chooseCustom,chooseDensity,validRelayColors,luminance,accentContrast,relayRuleHex,canNavigateStudio,studioDestinations} from "../src/relayAppearance.ts";
import {relayEditorTheme} from "../src/relayTheme.ts";
import {renderPayload} from "../src/model.ts";

const expected={
  Carbon:{surface:"#201f21",accent:"#ffd05b"},
  Phosphor:{surface:"#151a17",accent:"#c0f583"},
  Ember:{surface:"#211918",accent:"#ff997c"},
  Ultraviolet:{surface:"#201c2a",accent:"#cbb2ff"},
  Glacier:{surface:"#152027",accent:"#85d9f7"}
};
const memory=(initial=null)=>{let raw=initial;return {getItem(key){assert.equal(key,appearanceKey);return raw;},setItem(key,v){assert.equal(key,appearanceKey);raw=v;}}};
test("approved Relay presets, Carbon defaults, stable status roles and Material UI tokens",()=>{
  assert.deepEqual(relayPresets,expected);
  assert.deepEqual(relayDefault,{preset:"Carbon",...expected.Carbon,compact:false});
  for(const [name,pair] of Object.entries(expected)){
    assert.ok(validRelayColors(pair.surface,pair.accent),name);
    const theme=relayEditorTheme(choosePreset(relayDefault,name));
    assert.equal(theme.palette.mode,"dark");
    assert.equal(theme.palette.primary.main,pair.accent);
    assert.equal(theme.palette.primary.contrastText,pair.surface);
    assert.equal(theme.palette.background.paper,pair.surface);
    assert.equal(theme.palette.background.default,"#0d100f");
    assert.equal(theme.palette.divider,relayRuleHex(pair.surface));
    assert.equal(theme.shape.borderRadius,6);
    assert.match(theme.typography.fontFamily,/\bInter\b/);
    assert.match(theme.typography.h1.fontFamily,/Space Grotesk/);
    assert.match(theme.typography.overline.fontFamily,/JetBrains Mono/);
    assert.equal(theme.components.MuiDialog.styleOverrides.paper.backgroundImage,"none");
  }
  assert.equal(relayRuleHex(expected.Carbon.surface),"#484749");
  assert.equal(relayTokens.canvas,"#0e1110");
  assert.deepEqual(relayTokens.pending,{text:"#ffdc95",surface:"#3b301d"});
  assert.deepEqual(relayTokens.passed,{text:"#a6e8c2",surface:"#203329"});
  assert.deepEqual(relayTokens.historical,{text:"#d4c9ee",surface:"#322c3d"});
  for(const role of ["pending","passed","historical","failed"])assert.ok(accentContrast(relayTokens[role].surface,relayTokens[role].text)>=4.5);
});

test("one versioned browser preference record, invalid data defaults and storage failures remain session-only",()=>{
  assert.equal(appearanceKey,"paperdesk.relay.preferences.v1");
  assert.deepEqual(readRelayAppearance(memory()),{prefs:relayDefault,persistent:true});
  for(const raw of ["not JSON","{}","null",JSON.stringify({preset:"Unknown",surface:"#000000",accent:"#ffffff",compact:false}),
    JSON.stringify({preset:"Carbon",surface:"#000000",accent:"#ffffff",compact:false}),
    JSON.stringify({preset:"Custom",surface:"#FFFFFF",accent:"#FFFFFF",compact:true}),
    JSON.stringify({preset:"Carbon",...expected.Carbon,compact:"true"})]){
    assert.deepEqual(readRelayAppearance(memory(raw)),{prefs:relayDefault,persistent:true});
  }
  const s=memory();
  const selected=chooseDensity(choosePreset(relayDefault,"Glacier"),true);
  assert.equal(writeRelayAppearance(s,selected),true);
  assert.deepEqual(readRelayAppearance(s),{prefs:selected,persistent:true});
  const custom=chooseCustom(selected,"#111111","#FFFFFF");
  assert.equal(writeRelayAppearance(s,custom),true);
  assert.deepEqual(readRelayAppearance(s).prefs,{preset:"Custom",surface:"#111111",accent:"#ffffff",compact:true});
  assert.equal(writeRelayAppearance(s,{...custom,accent:"not a color"}),false);
  assert.deepEqual(readRelayAppearance(s).prefs,custom);
  assert.deepEqual(readRelayAppearance({getItem(){throw Error("denied")}}),{prefs:relayDefault,persistent:false});
  assert.equal(writeRelayAppearance({setItem(){throw Error("quota")}},selected),false);
  // Reset is an explicit new default record rather than clearing or changing
  // any unrelated browser or workspace keys.
  assert.equal(writeRelayAppearance(s,{...relayDefault}),true);
  assert.deepEqual(readRelayAppearance(s).prefs,relayDefault);
});

test("custom colors use six-digit sRGB, surface threshold and 4.5:1 accent contrast; density independent",()=>{
  for(const [surface,accent] of [["#ffffff","#000000"],["#505050","#ffffff"],["#000000","#555555"],["#123","#ffffff"],["#000000","rgb(1,2,3)"],["#000000","url(example)"]]){
    assert.equal(validRelayColors(surface,accent),false);
    assert.equal(chooseCustom(relayDefault,surface,accent),null);
  }
  assert.ok(luminance("#505050")>=.075);
  assert.ok(luminance("#4b4b4b")<.075);
  assert.equal(validRelayColors("#4b4b4b","#ffffff"),true);
  assert.ok(accentContrast("#000000","#777777")>=4.5);
  const compact=chooseDensity(relayDefault,true);
  const custom=chooseCustom(compact,"#0A0A0A","#E9E9E9");
  assert.deepEqual(custom,{preset:"Custom",surface:"#0a0a0a",accent:"#e9e9e9",compact:true});
  assert.equal(choosePreset(custom,"Phosphor").compact,true);
  assert.equal(chooseDensity(custom,false).accent,custom.accent);
  assert.equal(relayEditorTheme(custom).palette.primary.main,custom.accent);
  assert.equal(relayDefault.compact,false);
});

test("navigation preserves workspace guards and does not depend on appearance",()=>{
  assert.deepEqual(studioDestinations.map(x=>x.id),["workspace","themes","week","device","settings"]);
  for(const target of ["themes","week","device","settings"]){
    assert.equal(canNavigateStudio("workspace",target,true,false,false),true);
    assert.equal(canNavigateStudio("workspace",target,true,true,false),false);
    if(target!=="themes")assert.equal(canNavigateStudio("themes",target,true,false,true),false);
  }
  assert.equal(canNavigateStudio("workspace","settings",false,false,false),true);
  assert.equal(canNavigateStudio("workspace","themes",false,false,false),false);
  assert.equal(canNavigateStudio("settings","workspace",false,false,false),true);
});

test("editor color changes do not mutate the physical scene, day/night or render request",()=>{
  const scene={id:"weather-1",kind:"weather",title:"Local forecast",themeId:""};
  const day={id:"newspaper",name:"Newspaper"},night={id:"midnight",name:"Midnight"};
  const workspace={themeDefault:"original",themes:[],themeSchedule:{enabled:true,dayTheme:"newspaper",nightTheme:"midnight"},scenes:[scene]};
  const before=JSON.stringify(workspace);
  const payloads=["day","night"].map(phase=>renderPayload(workspace,scene,[day,night],"auto",phase));
  const s=memory();
  for(const name of Object.keys(relayPresets)){
    assert.ok(writeRelayAppearance(s,choosePreset(relayDefault,name)));
    assert.deepEqual(["day","night"].map(phase=>renderPayload(workspace,scene,[day,night],"auto",phase)),payloads);
    assert.equal(JSON.stringify(workspace),before);
  }
  assert.equal(payloads[0].theme.id,"newspaper");
  assert.equal(payloads[1].theme.id,"midnight");
});

test("the three self-hosted approved font assets match handoff hashes and OFL notices",()=>{
  const hashes={
    inter:"3100e775e8616cd2611beecfa23a4263d7037586789b43f035236a2e6fbd4c62",
    "space-grotesk":"0640890476fc1198ab4de571fb658de443c4d85b66466ec09534a8737ab1ce9d",
    "jetbrains-mono":"18be452724bfdc236c074ca94a249a7f41a86752c7d04ab258ce9ed5651f6a7e",
  };
  const css=readFileSync(new URL("../src/studio.css",import.meta.url),"utf8");
  for(const [file,hash] of Object.entries(hashes)){
    const bytes=readFileSync(new URL("../src/fonts/"+file+".woff2",import.meta.url));
    assert.equal(bytes.subarray(0,4).toString(),"wOF2");
    assert.equal(createHash("sha256").update(bytes).digest("hex"),hash);
    const notice=readFileSync(new URL("../public/assets/font-licenses/"+file+".txt",import.meta.url),"utf8");
    assert.match(notice,/SIL Open Font License, Version 1\.1/);
    assert.ok(css.includes('./fonts/'+file+'.woff2'));
  }
  assert.doesNotMatch(css,/url\(\s*["']?https?:/);
  const manifest=JSON.parse(readFileSync(new URL("../public/manifest.webmanifest",import.meta.url),"utf8"));
  assert.equal(manifest.background_color,relayTokens.canvas);
  assert.equal(manifest.theme_color,expected.Carbon.surface);
});
