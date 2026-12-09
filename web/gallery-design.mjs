export const isArtFrameKind=kind=>["gallery","museum","ambient","generative","seasonal"].includes(kind);
export const defaultArtFrame=()=>({mat:0,border:0,matInk:"#F7F5EF",borderInk:"#20201E",fit:"contain",themeInks:true});
export function weekMinutes(values){
 const minutes=values.filter(Boolean).map(value=>{
  if(!/^([01]\d|2[0-3]):[0-5]\d$/.test(value))throw Error("Choose valid sample times.");
  return Number(value.slice(0,2))*60+Number(value.slice(3));
 }).sort((a,b)=>a-b);
 if(minutes.length<1||minutes.length>3||new Set(minutes).size!==minutes.length)throw Error("Choose 1–3 distinct sample times.");
 return minutes;
}
export function weekMonday(now=new Date()){
 const date=new Date(Date.UTC(now.getFullYear(),now.getMonth(),now.getDate()));
 date.setUTCDate(date.getUTCDate()-(date.getUTCDay()+6)%7);
 return date.toISOString().slice(0,10);
}
