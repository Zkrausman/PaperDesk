import test from "node:test";
import assert from "node:assert/strict";
import {deviceCompatibility,compatibilityMessage,canPreviewRestore,canConfirmRestore,restorePreviewRequest,maxBackupBytes} from "./setup-wizard.mjs";
const profile={width:800,height:480,palette:Array(6),flashMiB:32,psramMiB:8};
test("operator compatibility distinguishes unknown, matching and unsupported boards",()=>{
  assert.equal(deviceCompatibility({},profile).state,"unknown");
  assert.equal(deviceCompatibility({model:"E1004"},profile).state,"mismatch");
  const reported={model:"E1002",panel:"800×480",inks:"6",flash:"32",psram:"8"};
  assert.equal(deviceCompatibility(reported,profile).state,"match");
  assert.equal(deviceCompatibility({...reported,flash:"16"},profile).state,"mismatch");
  assert.match(compatibilityMessage("match"),/not device detection/);
  assert.match(compatibilityMessage("mismatch"),/Stop before flashing/);
});
test("bounded restore files and explicit confirmation reject unsaved or concurrent changes",()=>{
  const ready={fileSize:500,dirty:false,saving:false,restoring:false};
  assert.ok(canPreviewRestore(ready));
  assert.ok(!canPreviewRestore({...ready,fileSize:maxBackupBytes+1}));
  assert.ok(!canPreviewRestore({...ready,fileSize:0}));
  assert.ok(!canPreviewRestore({...ready,dirty:true}));
  const confirm={receipt:"a".repeat(48),confirmed:true,dirty:false,saving:false,restoring:false,previewPending:false};
  assert.ok(canConfirmRestore(confirm));
  for(const field of ["dirty","saving","restoring","previewPending"])assert.ok(!canConfirmRestore({...confirm,[field]:true}));
  assert.ok(!canConfirmRestore({...confirm,confirmed:false}));
  assert.ok(!canConfirmRestore({...confirm,receipt:"bad"}));
});
test("replacement preview resolves imported custom themes and day palette, not old workspace",()=>{
  const custom={id:"custom-theme",name:"My palette"};
  const incoming={rotation:{pageIds:["first","other"]},scenes:[{id:"other",themeId:"original"},{id:"first",themeId:""}],themes:[custom],themeDefault:"original",themeSchedule:{enabled:true,dayTheme:"custom-theme"}};
  const payload=restorePreviewRequest(incoming,[],"original");
  assert.equal(payload.scene.id,"first");assert.deepEqual(payload.theme,custom);
  incoming.scenes[1].themeId="original";
  assert.deepEqual(restorePreviewRequest(incoming,[],"original"),{scene:{id:"first",themeId:"original"},photoIndex:0});
});
