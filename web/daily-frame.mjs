export function dailyFrameKey(scene,now,office) {
  if(scene?.kind==="museum"){
    return JSON.stringify([scene.id,scene.museumWork,scene.museumCollection||"all",!!scene.museumContext,!!scene.museumCaption,scene.accent,scene.museumWork==="daily"?now.toISOString().slice(0,10):null]);
  }
  if(scene?.kind==="astronomy"){
    const shared=scene.skyLatitude==null&&office?.configured;
    const zone=shared?office.zone:scene.skyZone;
    let date=scene.skyDate;
    if(!date){try{
      const parts=new Intl.DateTimeFormat("en-CA",{timeZone:zone||"UTC",year:"numeric",month:"2-digit",day:"2-digit"}).formatToParts(now);
      date=["year","month","day"].map(t=>parts.find(p=>p.type===t)?.value).join("-");
    }catch{return null;}}
    return JSON.stringify([scene.id,shared?office.latitude:scene.skyLatitude,shared?office.longitude:scene.skyLongitude,zone,shared?office.city:null,date]);
  }
  if(scene?.kind!=="generative")return null;
  return JSON.stringify([scene.id,scene.artStyle,scene.accent,scene.artDate||now.toISOString().slice(0,10)]);
}

// Only visual identity changes require a fresh preview. A changed explanatory
// weather reason alone is metadata, not another display frame.
export function museumSelectionKey(scene,result){
 return JSON.stringify([scene.id,scene.museumWork,scene.museumCollection||"all",!!scene.museumContext,!!scene.museumCaption,!!scene.showHeader,!!scene.showFooter,scene.artFrame||null,result.selected?.id||null,!!result.fallback]);
}

export function seasonalFrameKey(scene,state){
 return JSON.stringify([scene.id,scene.seasonalMode||"auto",!!scene.museumCaption,scene.accent,!!scene.showHeader,!!scene.showFooter,scene.artFrame||null,state.selected?.id||null,!!state.fallback]);
}
