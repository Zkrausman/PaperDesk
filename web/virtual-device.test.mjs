import test from "node:test";
import assert from "node:assert/strict";
import {VirtualDevice,policy} from "./virtual-device.mjs";
const frame=id=>({id,label:id});
test("boot hold, immutable in-flight frame, full-only cooldown and latest wins",()=>{
 const d=new VirtualDevice();d.offer(frame("A"));d.advance(299);assert.equal(d.starts,0);
 d.advance(1);assert.equal(d.busy.frame.id,"A");
 d.offer(frame("B"));d.wake();d.offer(frame("C"));d.wake();
 assert.equal(d.busy.frame.id,"A");assert.equal(d.pending.id,"C");
 d.advance(30);assert.equal(d.last.id,"A");assert.equal(d.writes,1);
 d.advance(299);assert.equal(d.starts,1);d.advance(1);assert.equal(d.busy.frame.id,"C");
 d.advance(30);assert.equal(d.last.id,"C");assert.equal(d.writes,2);
});
test("offline retains last-good, retries, reconnect and duplicate suppression",()=>{
 const d=new VirtualDevice();d.offer(frame("A"));d.advance(330);
 d.wifi(false);d.offer(frame("B"));d.wake();d.advance(300);assert.equal(d.last.id,"A");assert.equal(d.starts,1);assert.ok(d.errors>0);
 d.wifi(true);d.wake();assert.equal(d.busy.frame.id,"B");d.advance(30);assert.equal(d.last.id,"B");
 d.advance(1000);assert.equal(d.starts,2);
});
test("simulated feed-poll age remains stale offline and refreshes only after a successful poll",()=>{
 const d=new VirtualDevice();assert.equal(d.lastFeedPoll,null);
 d.offer(frame("A"));assert.equal(d.lastFeedPoll,0);
 d.wifi(false);d.advance(policy.poll);assert.equal(d.now-d.lastFeedPoll,policy.poll);
 d.wifi(true);d.wake();assert.equal(d.lastFeedPoll,d.now);
 d.advance(policy.full);d.wifi(false);d.reboot();assert.equal(d.lastFeedPoll,null);
});
test("offline daily maintenance has no extra cache write; fault does not commit",()=>{
 const d=new VirtualDevice();d.offer(frame("A"));d.advance(330);d.wifi(false);
 d.advance(policy.maintenance);assert.equal(d.busy.maintenance,true);d.advance(30);
 assert.equal(d.maintenances,1);assert.equal(d.writes,1);
 d.toggleStuck();d.advance(policy.maintenance);d.advance(policy.timeout);
 assert.ok(d.fault);assert.equal(d.last.id,"A");assert.equal(d.fulls,2);
 d.advance(600);assert.equal(d.starts,3);d.reboot();assert.equal(d.last.id,"A");assert.equal(d.fault,false);
});
test("battery and simulated time are bounded; rejected frames never replace host",()=>{
 const d=new VirtualDevice();assert.throws(()=>d.offer({id:"",label:"bad"}));assert.throws(()=>d.advance(Infinity));
 d.offer(frame("A"));d.advance(330);assert.ok(d.charge<100&&d.charge>=0);
 d.recharge();assert.equal(d.charge,100);
});
