import test from "node:test";
import assert from "node:assert/strict";
import {setupFailureMessage,setupFailureMessageFromError,startupFailureMessage,setupBackupState,setupBackupDownloadedMessage,setupResultCurrent} from "./setup-readiness.mjs";

test("setup errors provide fixed guidance for bad scenes, missing service and failure",()=>{
  assert.match(setupFailureMessage(422),/settings and local imports/);
  assert.match(setupFailureMessage(400),/retry Device lab/);
  assert.match(setupFailureMessage(404),/reload the editor/);
  assert.match(setupFailureMessage(503),/terminal/);
  assert.match(setupFailureMessage(undefined),/loopback address/);
  assert.match(setupFailureMessage(undefined),/No connection to the E1002/);
});
test("setup HTTP failures preserve actionable status without exposing response details",()=>{
  assert.match(setupFailureMessageFromError({status:422,body:"PRIVATE-EXAMPLE"}),/Review its settings and local imports/);
  assert.match(setupFailureMessageFromError({status:404}),/current PaperDesk host is running/);
  assert.match(setupFailureMessageFromError({status:503}),/Check its terminal/);
  const fallback=setupFailureMessageFromError(new Error("PRIVATE-EXAMPLE"));
  assert.match(fallback,/No connection to the E1002/);
  assert.ok(!fallback.includes("PRIVATE-EXAMPLE"));
});
test("untrusted error details never become setup guidance",()=>{
  const privateValue="PRIVATE-EXAMPLE-SECRET";
  for(const status of [privateValue,{status:503,error:privateValue},new Error(privateValue),null]){
    assert.ok(!setupFailureMessage(status).includes(privateValue));
    assert.match(setupFailureMessage(status),/local setup check/);
  }
  assert.match(startupFailureMessage,/back it up/);
  assert.match(startupFailureMessage,/do not delete it/);
});

test("setup result is rejected if preview changed or physical checks claimed",()=>{
  const request={sceneId:"weather",version:2};
  const result={steps:["one","two","three","four"],physicalFlashAttempted:false};
  assert.ok(setupResultCurrent(request,{...request},result));
  assert.ok(!setupResultCurrent(request,{...request,sceneId:"art"},result));
  assert.ok(!setupResultCurrent(request,{...request,version:3},result));
  assert.ok(!setupResultCurrent(request,request,{...result,physicalFlashAttempted:true}));
  assert.ok(!setupResultCurrent(request,request,{...result,steps:[]}));
});

test("first-run backup is labeled as a baseline until a workspace revision is saved",()=>{
  const fresh=setupBackupState({revision:0},false,false);
  assert.equal(fresh.label,"Download workspace baseline");
  assert.equal(fresh.disabled,false);
  assert.match(fresh.message,/revision 0/);
  assert.match(fresh.message,/unsaved browser edits are excluded/);
  assert.match(fresh.message,/Save the workspace to persist/);
  assert.match(setupBackupDownloadedMessage(0,false),/initial workspace baseline \(revision 0\)/);

  const edited=setupBackupState({revision:0},true,false);
  assert.match(setupBackupDownloadedMessage(0,true),/Unsaved browser edits were not included/);
  assert.equal(edited.label,"Download workspace baseline");
  assert.equal(edited.disabled,false);

  const saved=setupBackupState({revision:1},true,false);
  assert.equal(saved.label,"Download saved configuration");
  assert.match(saved.message,/Save edits first/);
  assert.match(setupBackupDownloadedMessage(1,true),/Unsaved edits are not included/);
  assert.match(setupBackupDownloadedMessage(1,false,2),/predates the latest save/);
  assert.match(setupBackupDownloadedMessage(1,true,2),/unsaved edits were also excluded/);
  assert.equal(setupBackupState({revision:1},false,true).disabled,true);
  assert.equal(setupBackupState(null,false,false).disabled,true);
});
