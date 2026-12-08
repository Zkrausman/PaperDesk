import test from 'node:test';
import assert from 'node:assert/strict';
import { calendarFrameKey, calendarStatusText } from './calendar-status.mjs';

const scene={id:'agenda',useCalendar:true};
const initial={source:'subscription',available:true,stale:false,revision:1,events:4,zone:'America/New_York',importedAt:'2026-12-08T16:00:00Z',lastSuccessfulRefresh:'2026-12-08T16:00:00Z'};
const now=new Date('2026-12-08T17:00:00Z');
test('unchanged successful check updates metadata but not frame key',()=>{
 const checked={...initial,lastSuccessfulRefresh:'2026-12-08T16:05:00Z'};
 assert.equal(calendarFrameKey(scene,initial,now),calendarFrameKey(scene,checked,now));
 assert.match(calendarStatusText(checked),/Last successful check 2026-12-08 16:05 UTC/);
});
test('content revision, stale state, availability and local day invalidate frames',()=>{
 const key=calendarFrameKey(scene,initial,now);
 for(const changed of [{...initial,revision:2},{...initial,stale:true},{source:'subscription',available:false}])assert.notEqual(calendarFrameKey(scene,changed,now),key);
 assert.notEqual(calendarFrameKey(scene,initial,new Date('2026-12-09T05:00:00Z')),key);
 assert.equal(calendarFrameKey(scene,initial,new Date('2026-12-09T04:59:59Z')),key);
 assert.equal(calendarFrameKey({...scene,calendarDate:'2026-12-08'},initial,new Date('2026-12-09T05:00:00Z')),key);
 assert.equal(calendarFrameKey({...scene,useCalendar:false},initial,now),null);
});
test('stale and saved-only verification are explicit without path or raw error',()=>{
 const stale={...initial,stale:true,refreshProblem:'source-unavailable',lastSuccessFromSaved:true};
 assert.match(calendarStatusText(stale),/STALE · last good snapshot · local file unavailable/);
 assert.match(calendarStatusText(stale),/Last saved verification/);
 assert.match(calendarStatusText({source:'subscription',available:false,refreshProblem:'invalid-ics'}),/Waiting for a verified local ICS snapshot · invalid or unsupported ICS · No successful check yet/);
 assert.doesNotMatch(calendarStatusText({...initial,refreshProblem:'/private/path.ics'}),/private\/path/);
});
test('manual snapshot behavior remains intact',()=>{
 assert.match(calendarStatusText({source:'manual',available:true,events:3,zone:'UTC',stale:true}),/STALE · reimport to update/);
 assert.equal(calendarStatusText({source:'manual',available:false}),'No calendar imported. Sample content is still available.');
});
