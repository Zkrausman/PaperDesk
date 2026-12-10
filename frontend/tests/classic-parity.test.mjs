import test from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {cycleDefault} from "../../web/theme-cycle.mjs";
import {effectiveTheme} from "../../web/theme-studio.mjs";
import {renderPayload} from "../src/model.ts";

// Independently use the same exported selection functions as the classic
// editor's activeTheme/renderThemePayload path, not a copy of the React path.
const scenes=JSON.parse(readFileSync(new URL("./scene-defaults.json",import.meta.url),"utf8"));
const day={id:"newspaper",name:"Newspaper",background:"#F7F5EF",text:"#20201E",accent:"#20201E",secondary:"#39769B"};
const night={id:"midnight",name:"Midnight",background:"#20201E",text:"#F7F5EF",accent:"#F0C84B",secondary:"#588469"};
const custom={...day,id:"custom-1",name:"Office"};

test("classic and Next Studio render identical requests across nine scene kinds and theme overrides",()=>{
  const presets=[day,night],themes=[custom];
  for(const scene of scenes){
    for(const themeDefault of ["original","custom-1"]){
      for(const enabled of [false,true]){
        const themeSchedule={enabled,dayTheme:"newspaper",nightTheme:"midnight"};
        const workspace={themeDefault,themeSchedule,themes};
        for(const mode of ["auto","day","night"]){
          for(const phase of ["day","night"]){
            for(const themeId of ["","original","custom-1","midnight"]){
              const draft={...scene,themeId};
              const selected=effectiveTheme(draft,cycleDefault(themeDefault,themeSchedule,mode,{phase}),presets,themes);
              const classic=selected?{scene:draft,theme:selected,photoIndex:0}:{scene:{...draft,themeId:"original"},photoIndex:0};
              assert.deepEqual(renderPayload(workspace,draft,presets,mode,phase,0),classic,JSON.stringify({kind:scene.kind,themeDefault,enabled,mode,phase,themeId}));
            }
          }
        }
      }
    }
  }
});

test("Next Studio save-key handling respects classic modifiers and repeat protection",async()=>{
  const {shouldSaveWorkspace}=await import("../src/navigation.ts");
  const {saveShortcut}=await import("../../web/studio-navigation.mjs");
  const events=[{key:"s",ctrlKey:true},{key:"S",metaKey:true},{key:"s"},{key:"s",ctrlKey:true,altKey:true},{key:"s",metaKey:true,shiftKey:true},{key:"s",ctrlKey:true,repeat:true},{key:"s",ctrlKey:true,defaultPrevented:true},{key:"p",ctrlKey:true}];
  for(const event of events)assert.equal(shouldSaveWorkspace(event),saveShortcut(event),JSON.stringify(event));
});

test("Next Studio scene focus and inspector selection follow keyboard ordering",async()=>{
  const {sceneKeyboardTarget,inspectorKeyboardTarget}=await import("../src/navigation.ts");
  const ids=["a","c","b"];
  assert.equal(sceneKeyboardTarget(ids,"c","ArrowUp"),"a");
  assert.equal(sceneKeyboardTarget(ids,"c","ArrowDown"),"b");
  assert.equal(sceneKeyboardTarget(ids,"b","Home"),"a");
  assert.equal(sceneKeyboardTarget(ids,"c","Enter"),null);
  assert.equal(inspectorKeyboardTarget("content","ArrowLeft"),"schedule");
  assert.equal(inspectorKeyboardTarget("schedule","ArrowRight"),"content");
  assert.equal(inspectorKeyboardTarget("appearance","Home"),"content");
  assert.equal(inspectorKeyboardTarget("appearance","End"),"schedule");
  assert.equal(inspectorKeyboardTarget("content","Tab"),null);
});
