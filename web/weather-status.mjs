const problemLabels={
 "nws-unavailable":"provider unavailable",
 "nws-rate-limited":"provider rate limited",
 "nws-invalid-data":"invalid provider response",
 "nws-timezone-mismatch":"provider timezone differs from selected zone",
 "nws-cache-save-failed":"could not save verified snapshot",
};
const timeLabel=value=>{
 if(!value)return "unknown";
 const t=new Date(value);return Number.isFinite(t.getTime())?t.toISOString().slice(0,16).replace("T"," ")+" UTC":"unknown";
};
export function weatherStatusText(status) {
  if(status?.provider==="nws"){
    const fields=[status.place,"NWS public forecast",status.available?(status.stale?"STALE · last good forecast":"Verified forecast"):"Waiting for forecast · unknown values"];
    if(status.available&&status.empty)fields.push("NO DAILY DATA");
    if(Object.hasOwn(problemLabels,status.problem))fields.push(problemLabels[status.problem]);
    if(status.issuedAt)fields.push("Issued "+timeLabel(status.issuedAt));
    if(status.lastSuccessfulRefresh)fields.push((status.lastSuccessFromSaved?"Last saved check ":"Last successful check ")+timeLabel(status.lastSuccessfulRefresh));
    if(status.checking)fields.push("Checking NWS");
    if(status.nextAttempt)fields.push("Next check "+timeLabel(status.nextAttempt));
    return fields.filter(Boolean).join(" · ");
  }
  if(!status?.available)return "No local forecast. Unknown values appear as dashes.";
  return [status.place,status.synthetic?"SYNTHETIC DEMO":"Local forecast",status.stale?"STALE":null,status.empty?"NO DAILY DATA":null,"Issued "+timeLabel(status.issuedAt)].filter(Boolean).join(" · ");
}
export function weatherFrameKey(scene,status) {
  if(scene?.kind!=="weather")return null;
  return JSON.stringify([scene.id,scene.weatherUnit,status?.provider||"manual",!!status?.available,status?.revision||"",!!status?.stale,status?.provider==="nws"?status.place:null,status?.problem||""]);
}
