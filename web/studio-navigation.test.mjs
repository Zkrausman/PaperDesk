import test from "node:test";
import assert from "node:assert/strict";
import {inspectorTabs,tabForKey,sceneForKey,saveShortcut,sceneTypes} from "./studio-navigation.mjs";
test("inspector tabs wrap with arrows and use Home/End",()=>{
 assert.deepEqual(inspectorTabs,["appearance","content","schedule"]);
 assert.equal(tabForKey("appearance","ArrowLeft"),"schedule");
 assert.equal(tabForKey("schedule","ArrowRight"),"appearance");
 assert.equal(tabForKey("content","Home"),"appearance");
 assert.equal(tabForKey("appearance","End"),"schedule");
 assert.equal(tabForKey("content","Tab"),null);
 assert.equal(tabForKey("missing","ArrowRight"),null);
});
test("scene keyboard navigation follows saved order without selecting another scene",()=>{
 const ids=["weather-2","seasonal-1","custom-3"];
 assert.equal(sceneForKey(ids,"seasonal-1","ArrowUp"),"weather-2");
 assert.equal(sceneForKey(ids,"weather-2","ArrowLeft"),"weather-2");
 assert.equal(sceneForKey(ids,"seasonal-1","ArrowRight"),"custom-3");
 assert.equal(sceneForKey(ids,"custom-3","Home"),"weather-2");
 assert.equal(sceneForKey(ids,"weather-2","End"),"custom-3");
 assert.equal(sceneForKey(ids,"seasonal-1","Enter"),null);
 assert.equal(sceneForKey(ids,"deleted","ArrowRight"),null);
});
test("save shortcut works on Windows/Linux and Mac without catching unrelated keyboard actions",()=>{
 assert.equal(saveShortcut({key:"s",ctrlKey:true}),true);
 assert.equal(saveShortcut({key:"S",metaKey:true}),true);
 for(const ev of [{key:"s"},{key:"s",ctrlKey:true,altKey:true},{key:"s",metaKey:true,shiftKey:true},{key:"s",ctrlKey:true,repeat:true},{key:"s",ctrlKey:true,defaultPrevented:true},{key:"p",ctrlKey:true}])assert.equal(saveShortcut(ev),false);
 assert.equal(Object.keys(sceneTypes).length,9);
});
