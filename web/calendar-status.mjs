// Refresh metadata is displayed in the editor only. Frame invalidation depends
// on content revision, selected civil day and stale state, not on unchanged
// successful check timestamps.
const problemLabels={
  'source-unavailable':'local file unavailable',
  'source-too-large':'file exceeds 1 MiB',
  'source-not-regular':'file is not a regular file',
  'source-changed-during-read':'file changed during read',
  'invalid-ics':'invalid or unsupported ICS',
  'snapshot-save-failed':'could not save verified snapshot',
};
function checkedTime(value){if(!value)return null;const d=new Date(value);return Number.isFinite(d.getTime())?`${d.toISOString().slice(0,16).replace('T',' ')} UTC`:null;}
export function calendarStatusText(status){
  if(!status)return 'Calendar status unavailable.';
  if(status.source!=='subscription')return status.available?`${status.stale?'STALE · reimport to update':'Imported snapshot'} · ${status.events} events · ${status.zone}`:'No calendar imported. Sample content is still available.';
  const problem=problemLabels[status.refreshProblem];
  let label=status.available?(status.stale?'STALE · last good snapshot':'Subscribed local file'):'Waiting for a verified local ICS snapshot';
  if(problem)label+=` · ${problem}`;
  if(status.available)label+=` · ${status.events} events · ${status.zone}`;
  const last=checkedTime(status.lastSuccessfulRefresh);
  if(last)label+=` · ${status.lastSuccessFromSaved?'Last saved verification':'Last successful check'} ${last}`;
  else label+=' · No successful check yet';
  return label;
}
function localDay(now,zone){
  const parts=new Intl.DateTimeFormat('en-CA',{timeZone:zone,year:'numeric',month:'2-digit',day:'2-digit'}).formatToParts(now);
  const get=type=>parts.find(p=>p.type===type)?.value;
  return `${get('year')}-${get('month')}-${get('day')}`;
}
export function calendarFrameKey(scene,status,now=new Date()){
  if(!scene?.useCalendar)return null;
  if(!status?.available)return JSON.stringify([scene.id,status?.source||'',false]);
  let day;try{day=scene.calendarDate||localDay(now,status.zone);}catch{return null;}
  return JSON.stringify([scene.id,status.source||'manual',status.revision||0,status.importedAt,day,status.zone,!!status.stale]);
}
