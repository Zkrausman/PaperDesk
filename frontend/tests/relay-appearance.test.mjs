import test from "node:test";
import assert from "node:assert/strict";
import {createHash} from "node:crypto";
import {readFileSync} from "node:fs";
import {appearanceKey,relayDefault,relayPresets,relayTokens,relayLightTokens,surfaceMode,relayStyleVariables,readRelayAppearance,writeRelayAppearance,choosePreset,chooseCustom,chooseDensity,validRelayColors,luminance,accentContrast,relayRuleHex,canNavigateStudio,studioDestinations} from "../src/relayAppearance.ts";
import {relayEditorTheme} from "../src/relayTheme.ts";
import {renderPayload} from "../src/model.ts";

const expected={
  Carbon:{surface:"#201f21",accent:"#ffd05b"},
  Phosphor:{surface:"#151a17",accent:"#c0f583"},
  Ember:{surface:"#211918",accent:"#ff997c"},
  Ultraviolet:{surface:"#201c2a",accent:"#cbb2ff"},
  Glacier:{surface:"#152027",accent:"#85d9f7"},
  Parchment:{surface:"#fffbef",accent:"#794600"},
  Porcelain:{surface:"#f5faff",accent:"#195794"}
};
const memory=(initial=null)=>{let raw=initial;return {getItem(key){assert.equal(key,appearanceKey);return raw;},setItem(key,v){assert.equal(key,appearanceKey);raw=v;}}};
test("approved Relay presets, Carbon defaults, accessible contrast and Material UI tokens",()=>{
  assert.deepEqual(relayPresets,expected);
  assert.deepEqual(relayDefault,{preset:"Carbon",...expected.Carbon,compact:false});
  for(const [name,pair] of Object.entries(expected)){
    assert.ok(validRelayColors(pair.surface,pair.accent),name);
    const prefs=choosePreset(relayDefault,name),theme=relayEditorTheme(prefs),variables=relayStyleVariables(prefs);
    const light=name==="Parchment"||name==="Porcelain";
    assert.equal(theme.palette.mode,light?"light":"dark");
    assert.equal(theme.palette.primary.main,pair.accent);
    assert.equal(theme.palette.primary.contrastText,pair.surface);
    assert.equal(theme.palette.background.paper,pair.surface);
    assert.equal(theme.palette.background.default,light?"#eef0ed":"#0d100f");
    assert.equal(theme.palette.text.primary,light?"#202420":"#f3f4ed");
    assert.equal(theme.palette.text.secondary,light?"#505a53":"#bcc3bb");
    assert.equal(surfaceMode(pair.surface),light?"light":"dark");
    assert.ok(accentContrast(pair.surface,pair.accent)>=4.5,`accent and focus indicator: ${name}`);
    for(const background of [pair.surface,theme.palette.background.default,variables["--pd-selected-canvas"]]){
      for(const foreground of [theme.palette.text.primary,theme.palette.text.secondary]){
        assert.ok(accentContrast(background,foreground)>=4.5,`${name} text ${foreground} on ${background}`);
      }
    }
    for(const role of ["success","warning","error"]){
      assert.ok(accentContrast(pair.surface,theme.palette[role].main)>=4.5,`semantic ${role} on theme surface: ${name}`);
      assert.ok(accentContrast(theme.palette[role].main,theme.palette[role].contrastText)>=4.5,`semantic ${role} foreground: ${name}`);
    }
    assert.equal(theme.palette.divider,relayRuleHex(pair.surface));
    assert.equal(theme.shape.borderRadius,6);
    assert.match(theme.typography.fontFamily,/\bInter\b/);
    assert.match(theme.typography.h1.fontFamily,/Space Grotesk/);
    assert.match(theme.typography.overline.fontFamily,/JetBrains Mono/);
    assert.equal(theme.components.MuiDialog.styleOverrides.paper.backgroundImage,"none");
  }
  assert.equal(relayRuleHex(expected.Carbon.surface),"#484749");
  assert.equal(relayRuleHex(expected.Parchment.surface),"#c7c4ba");
  assert.equal(relayRuleHex(expected.Porcelain.surface),"#bfc3c7");
  assert.equal(relayTokens.canvas,"#0e1110");
  assert.deepEqual(relayLightTokens,{canvas:"#eef0ed",text:"#202420",muted:"#505a53",muiCanvas:"#eef0ed",muiText:"#202420",muiMuted:"#505a53"});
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
  for(const name of ["Parchment","Porcelain"]){
    const chosen=choosePreset(custom,name);
    assert.equal(writeRelayAppearance(s,chosen),true);
    assert.deepEqual(readRelayAppearance(s).prefs,chosen);
    assert.equal(chosen.compact,true);
    assert.deepEqual(Object.keys(JSON.parse(s.getItem(appearanceKey))).sort(),["accent","compact","preset","surface"]);
  }
  const lightCustom=chooseCustom(custom,"#FCFCFC","#242424");
  assert.equal(writeRelayAppearance(s,lightCustom),true);
  assert.deepEqual(readRelayAppearance(s).prefs,lightCustom);
  assert.deepEqual(readRelayAppearance({getItem(){throw Error("denied")}}),{prefs:relayDefault,persistent:false});
  assert.equal(writeRelayAppearance({setItem(){throw Error("quota")}},selected),false);
  // Reset is an explicit new default record rather than clearing or changing
  // any unrelated browser or workspace keys.
  assert.equal(writeRelayAppearance(s,{...relayDefault}),true);
  assert.deepEqual(readRelayAppearance(s).prefs,relayDefault);
});

test("custom colors use six-digit sRGB, surface threshold and 4.5:1 accent contrast; density independent",()=>{
  for(const [surface,accent] of [["#ffffff","#aaaaaa"],["#b0b0b0","#000000"],["#505050","#ffffff"],["#000000","#555555"],["#123","#ffffff"],["#000000","rgb(1,2,3)"],["#000000","url(example)"]]){
    assert.equal(validRelayColors(surface,accent),false);
    assert.equal(chooseCustom(relayDefault,surface,accent),null);
  }
  assert.ok(luminance("#505050")>=.075);
  assert.ok(luminance("#4b4b4b")<.075);
  assert.equal(validRelayColors("#4b4b4b","#ffffff"),true);
  assert.ok(accentContrast("#000000","#777777")>=4.5);
  assert.equal(validRelayColors("#ffffff","#000000"),true);
  assert.ok(accentContrast("#ffffff","#000000")>=4.5);
  assert.equal(validRelayColors("#d9d9d9","#000000"),true);
  assert.ok(luminance("#d3d3d3")>=.65);
  assert.ok(luminance("#d2d2d2")<.65);
  assert.equal(validRelayColors("#d3d3d3","#000000"),true);
  assert.equal(validRelayColors("#d2d2d2","#000000"),false);
  assert.equal(validRelayColors("#d0d0d0","#000000"),false);
  const compact=chooseDensity(relayDefault,true);
  const custom=chooseCustom(compact,"#0A0A0A","#E9E9E9");
  assert.deepEqual(custom,{preset:"Custom",surface:"#0a0a0a",accent:"#e9e9e9",compact:true});
  assert.equal(choosePreset(custom,"Phosphor").compact,true);
  assert.equal(chooseDensity(custom,false).accent,custom.accent);
  assert.equal(relayEditorTheme(custom).palette.primary.main,custom.accent);
  const light=chooseCustom(compact,"#F9F9F9","#111111");
  assert.deepEqual(light,{preset:"Custom",surface:"#f9f9f9",accent:"#111111",compact:true});
  assert.equal(relayEditorTheme(light).palette.mode,"light");
  assert.equal(choosePreset(light,"Carbon").compact,true);
  assert.equal(relayDefault.compact,false);
});

test("native document and portal chrome derive from the same selected surface",()=>{
  const dark=relayStyleVariables(relayDefault);
  const parchment=relayStyleVariables(choosePreset(relayDefault,"Parchment"));
  const porcelain=relayStyleVariables(choosePreset(relayDefault,"Porcelain"));
  assert.equal(dark["--pd-selected-mode"],"dark");
  assert.equal(dark["--pd-selected-canvas"],"#0e1110");
  assert.equal(dark["--pd-selected-rule"],"color-mix(in srgb, #201f21, white 18%)");
  assert.equal(dark["--pd-selected-header-label"],"#ffffff");
  for(const [vars,surface,accent] of [[parchment,"#fffbef","#794600"],[porcelain,"#f5faff","#195794"]]){
    assert.equal(vars["--pd-selected-mode"],"light");
    assert.equal(vars["--pd-selected-canvas"],"#eef0ed");
    assert.equal(vars["--pd-selected-text"],"#202420");
    assert.equal(vars["--pd-selected-muted"],"#505a53");
    assert.equal(vars["--pd-selected-muted-surface"],"#505a53");
    assert.equal(vars["--pd-selected-rule"],`color-mix(in srgb, ${surface}, black 22%)`);
    assert.equal(vars["--pd-selected-header-label"],"#202420");
    assert.equal(vars["--pd-selected-surface"],surface);
    assert.equal(vars["--pd-selected-accent"],accent);
  }
  const css=readFileSync(new URL("../src/studio.css",import.meta.url),"utf8");
  assert.ok(css.includes("color-scheme:var(--pd-selected-mode,dark)"));
  assert.ok(css.includes("--pd-header-label:var(--pd-selected-header-label,#fff)"));
  assert.ok(css.includes("--pd-rule:var(--pd-selected-rule"));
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
