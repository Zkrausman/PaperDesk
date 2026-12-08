export function weatherStatusText(status) {
  if(!status?.available)return "No local forecast. Unknown values appear as dashes.";
  const time = new Date(status.issuedAt);
  const issued = Number.isFinite(time.getTime())?time.toISOString().slice(0,16).replace("T"," ")+" UTC":"unknown";
  return [status.place,status.synthetic?"SYNTHETIC DEMO":"Local forecast",status.stale?"STALE":null,status.empty?"NO DAILY DATA":null,"Issued "+issued].filter(Boolean).join(" · ");
}
export function weatherFrameKey(scene,status) {
  if(scene?.kind!=="weather")return null;
  return JSON.stringify([scene.id,scene.weatherUnit,!!status?.available,status?.revision||"",!!status?.stale]);
}
