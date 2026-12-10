import test from "node:test";
import assert from "node:assert/strict";
import {setupFailureMessage,setupFailureMessageFromError,startupFailureMessage,setupResultCurrent} from "./setup-readiness.mjs";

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
