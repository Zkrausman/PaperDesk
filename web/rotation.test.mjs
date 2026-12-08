import test from 'node:test';
import assert from 'node:assert/strict';
import { pageAtElapsed } from './rotation.mjs';
const rotation={pageIds:['a','b','c'],intervalMinutes:5};
test('schedule uses deterministic boundaries, wraps and skips missed slots',()=>{
 assert.equal(pageAtElapsed(rotation,0),'a');
 assert.equal(pageAtElapsed(rotation,299999),'a');
 assert.equal(pageAtElapsed(rotation,300000),'b');
 assert.equal(pageAtElapsed(rotation,600000),'c');
 assert.equal(pageAtElapsed(rotation,900000),'a');
 assert.equal(pageAtElapsed(rotation,1800000,2),'c');
});
test('schedule rejects invalid intervals, duplicate pages and simulated elapsed times',()=>{
 for(const value of [-1,NaN,Infinity])assert.throws(()=>pageAtElapsed(rotation,value));
 assert.throws(()=>pageAtElapsed({...rotation,intervalMinutes:4},0));
 assert.throws(()=>pageAtElapsed({...rotation,pageIds:['a','a']},0));
 assert.throws(()=>pageAtElapsed(rotation,0,3));
});

import { photoAtElapsed } from './rotation.mjs';
test('photo rotation supports 32 entries and skips slots while page is hidden',()=>{
 const photoIds=Array.from({length:32},(_,i)=>`photo-${i}`);
 const model={pageIds:photoIds,intervalMinutes:5};
 assert.equal(photoAtElapsed(model,31*300000),'photo-31');
 assert.equal(photoAtElapsed(model,32*300000),'photo-0');
 assert.equal(photoAtElapsed(model,300000,31),'photo-0');
 assert.throws(()=>pageAtElapsed(model,0));
 assert.throws(()=>photoAtElapsed({...model,pageIds:[...photoIds,'too-many']},0));
});
