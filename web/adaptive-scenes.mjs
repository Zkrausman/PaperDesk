export const minimumCheckMs=60000;
export function timeMinutes(value){if(typeof value!=="string"||!/^([01]\d|2[0-3]):[0-5]\d$/.test(value))return null;const [h,m]=value.split(":").map(Number);return h*60+m;}
export function formatMinutes(value){return `${String(Math.floor(value/60)).padStart(2,"0")}:${String(value%60).padStart(2,"0")}`;}
export function canSelectAdaptive(lastChange,now,intervalMinutes){
 return Number.isFinite(lastChange)&&Number.isFinite(now)&&Number.isInteger(intervalMinutes)&&intervalMinutes>=5&&intervalMinutes<=1440&&now-lastChange>=intervalMinutes*60000;
}
export function validAdaptive(a,ids){
 if(!a||typeof a.zone!=="string"||a.zone.length>80||!ids.includes(a.fallback)||!Array.isArray(a.rules)||a.rules.length<1||a.rules.length>8)return false;
 if(a.zone!=="office"){if(!a.zone||a.zone==="Local"||a.zone.startsWith("/"))return false;try{new Intl.DateTimeFormat("en",{timeZone:a.zone});}catch{return false;}}
 return a.rules.every(r=>ids.includes(r.pageId)&&Number.isInteger(r.days)&&r.days>=1&&r.days<=127&&(["daylight","dark"].includes(r.mode)?r.start===0&&r.end===0:r.mode==="time"&&Number.isInteger(r.start)&&Number.isInteger(r.end)&&r.start>=0&&r.end>=0&&r.start<1440&&r.end<1440&&r.start!==r.end));
}
export function afterPageRemoved(a,ids){
 if(!a)return undefined;
 const fallback=ids.includes(a.fallback)?a.fallback:ids[0];
 const rules=a.rules.filter(r=>ids.includes(r.pageId));
 return {...a,fallback,rules:rules.length?rules:[{pageId:fallback,mode:"time",days:127,start:540,end:1020}]};
}
