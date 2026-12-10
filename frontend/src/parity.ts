import {normalizeCuration,albumNameOK,toggleFavorite,collectionIDs} from "../../web/photo-curation.mjs";
import {validAdaptive} from "../../web/adaptive-scenes.mjs";
import {validComposition,moveWidget,newWidget,compositionFile} from "../../web/widget-studio.mjs";
import {dateValid,type AdaptiveSchedule,type AdaptiveRule,type Workspace} from "./model.ts";

export interface Widget {id:string;kind:string;title:string;body?:string;font:string;x:number;y:number;w:number;h:number}
export interface Album {id:string;name:string;photoIds:string[]}
export interface Curation {favorites:string[];albums:Album[]}
export interface OfficeView {version:1;configured:boolean;city?:string;postalCode?:string;latitude:number;longitude:number;zone?:string;weatherProvider:"manual"|"nws"}
export interface SkyView {version:1;enabled:boolean;observation:string;date?:string;contactSaved:boolean}
export const photoId=(id:unknown):id is string=>typeof id==="string"&&/^[a-f0-9]{64}$/.test(id);

// Shared mutation gate: status text alone is not enough to protect local settings.
export function localContentDisabled(disabled:boolean,metadataAvailable:boolean|null){return disabled||metadataAvailable!==true;}
export interface SelectionConfirmation {action:"delete"|"preset"|"remove";target:string}
export function matchingConfirmation(pending:SelectionConfirmation|null,action:SelectionConfirmation["action"],target:string|undefined){
  return !!target&&pending?.action===action&&pending.target===target;
}
export function boundedFile(file:{size:number}|undefined,max:number){return !!file&&Number.isInteger(file.size)&&file.size>0&&file.size<=max;}
export function addPhotoID(ids:string[],id:string):string[]{
  if(!photoId(id))throw new Error("Invalid imported photo identifier.");
  if(ids.includes(id))return ids;
  if(ids.length>=32)throw new Error("Page photo limit reached.");
  return [...ids,id];
}
export function normalizedCuration(w:Workspace):Curation{return normalizeCuration(w.photoCuration) as Curation;}
export function setFavorite(w:Workspace,id:string):Workspace{return {...w,photoCuration:toggleFavorite(normalizedCuration(w),id)};}
export function availableCollection(w:Workspace,filter:string,available:string[]):string[]{return collectionIDs(normalizedCuration(w),filter,available);}
export function updateAlbum(w:Workspace,action:"create"|"rename"|"save"|"remove",albumID:string,name:string,ids:string[]):{workspace:Workspace;id:string}{
  const next=normalizedCuration(w),selected=next.albums.find(a=>a.id===albumID);
  const clean=name.trim(),photos=[...new Set(ids.filter(photoId))].slice(0,32);
  if(action==="create"){
    if(next.albums.length>=12||!albumNameOK(next,clean))throw Error("Enter a unique album name, 1–32 characters, within the 12 album limit.");
    let n=1;while(next.albums.some(a=>a.id===`album-${n}`))n++;
    const id=`album-${n}`;next.albums.push({id,name:clean,photoIds:photos});return {workspace:{...w,photoCuration:next},id};
  }
  if(!selected)throw Error("Select an album first.");
  if(action==="rename"){if(!albumNameOK(next,clean,selected.id))throw Error("Enter a unique album name.");selected.name=clean;}
  if(action==="save")selected.photoIds=photos;
  if(action==="remove")next.albums=next.albums.filter(a=>a.id!==selected.id);
  return {workspace:{...w,photoCuration:next},id:action==="remove"?"":selected.id};
}

export function safeZone(zone:string){if(!zone||zone==="Local"||zone.startsWith("/")||zone.length>80)return false;try{new Intl.DateTimeFormat("en",{timeZone:zone});return true;}catch{return false;}}
export function officePayload(draft:{city:string;postalCode:string;lat:string;lon:string;zone:string;provider:string},clear=false):OfficeView{
  if(clear)return {version:1,configured:false,latitude:0,longitude:0,weatherProvider:"manual"};
  const city=draft.city.trim(),postalCode=draft.postalCode.trim(),zone=draft.zone.trim();
  const latitude=Number(draft.lat),longitude=Number(draft.lon);
  if(!city||Array.from(city).length>32||/[\p{Cc}\ufffe\uffff]/u.test(city)||!draft.lat.trim()||!draft.lon.trim()||!Number.isFinite(latitude)||!Number.isFinite(longitude)||Math.abs(latitude)>90||Math.abs(longitude)>180||
    postalCode!==""&&!/^\d{5}$/.test(postalCode)||!safeZone(zone)||!(["manual","nws"].includes(draft.provider)))throw Error("Enter city, explicit valid coordinates, IANA timezone, optional five-digit ZIP and provider.");
  return {version:1,configured:true,city,postalCode,latitude,longitude,zone,weatherProvider:draft.provider as "manual"|"nws"};
}
export function skyPayload(draft:{enabled:boolean;observation:string;date:string;contact:string},contactSaved:boolean,clear=false){
  const contact=clear?"":draft.contact.trim();
  if(!/^([01]\d|2[0-3]):[0-5]\d$/.test(draft.observation)||!dateValid(draft.date))throw Error("Enter a valid local observation time and date.");
  if(!clear&&draft.enabled&&!contact&&!contactSaved)throw Error("An authorized JPL contact email is required.");
  return {version:1,enabled:clear?false:draft.enabled,observation:draft.observation,date:draft.date,contact,clearContact:clear};
}
export function defaultAdaptive(ids:string[],active:string,zone:string):AdaptiveSchedule{
  const fallback=ids.includes(active)?active:ids[0];
  return {zone,fallback,rules:[{pageId:fallback,mode:"time",days:127,start:540,end:1020}]};
}
export function checkedAdaptive(value:AdaptiveSchedule,ids:string[]):AdaptiveSchedule{
  if(!validAdaptive(value,ids))throw Error("Invalid timezone, time window, page or weekday selection.");
  return value;
}
export function updateRule(schedule:AdaptiveSchedule,index:number,patch:Partial<AdaptiveRule>,ids:string[]):AdaptiveSchedule{
  return checkedAdaptive({...schedule,rules:schedule.rules.map((r,i)=>i===index?{...r,...patch}:r)},ids);
}
export function setWidget(items:Widget[],id:string,patch:Partial<Widget>):Widget[]{
  const next=items.map(w=>w.id===id?{...w,...patch,id:w.id,kind:w.kind}:w);
  if(!validComposition(next))throw Error("Invalid widget text, layout or overlap.");
  return next;
}
export function moveCompositionWidget(items:Widget[],id:string,x:number,y:number,w:number,h:number):Widget[]{
  const next=moveWidget(items,id,x,y,w,h);
  if(!next)throw Error("Position is outside the display grid or overlaps another widget.");
  return next as Widget[];
}
export function addCompositionWidget(items:Widget[],kind:string):Widget[]{
  const next=newWidget(items,kind);
  if(!next||!validComposition(next))throw Error("No free widget position remains.");
  return next as Widget[];
}
export function deleteCompositionWidget(items:Widget[],id:string):Widget[]{
  const next=items.filter(w=>w.id!==id);
  if(!validComposition(next))throw Error("Keep at least one valid widget.");
  return next;
}
export function decodeComposition(raw:string):Widget[]{return compositionFile(raw) as Widget[];}
export function exportComposition(items:Widget[]):string{
  if(!validComposition(items))throw Error("Invalid composition.");
  return JSON.stringify({version:1,widgets:items},null,2)+"\n";
}
