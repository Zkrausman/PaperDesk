export function dailyFrameKey(scene,now) {
  if(scene?.kind==="museum"){
    return JSON.stringify([scene.id,scene.museumWork,!!scene.museumCaption,scene.accent,scene.museumWork==="daily"?now.toISOString().slice(0,10):null]);
  }
  if(scene?.kind==="astronomy"){
    let date=scene.skyDate;
    if(!date){try{
      const parts=new Intl.DateTimeFormat("en-CA",{timeZone:scene.skyZone||"UTC",year:"numeric",month:"2-digit",day:"2-digit"}).formatToParts(now);
      date=["year","month","day"].map(t=>parts.find(p=>p.type===t)?.value).join("-");
    }catch{return null;}}
    return JSON.stringify([scene.id,scene.skyLatitude,scene.skyLongitude,scene.skyZone,date]);
  }
  if(scene?.kind!=="generative")return null;
  return JSON.stringify([scene.id,scene.artStyle,scene.accent,scene.artDate||now.toISOString().slice(0,10)]);
}
