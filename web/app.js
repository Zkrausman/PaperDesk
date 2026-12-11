import {defaultCycle,cyclePhase,cycleDefault,cycleStatus,resetDeletedCycle} from "/theme-cycle.mjs";
import {inspectorTabs,tabForKey,sceneForKey,saveShortcut,sceneTypes} from "/studio-navigation.mjs";
import {isArtFrameKind,defaultArtFrame,weekMinutes,weekMonday} from "/gallery-design.mjs";
import { normalizeCuration,toggleFavorite,albumNameOK,collectionIDs } from "/photo-curation.mjs";
import { minimumCheckMs,timeMinutes,formatMinutes,canSelectAdaptive,validAdaptive,afterPageRemoved } from "/adaptive-scenes.mjs";
import { compositionPreset,validComposition,moveWidget,newWidget,compositionFile } from "/widget-studio.mjs";
import { VirtualDevice } from "/virtual-device.mjs";
import {setupFailureMessage,startupFailureMessage,setupBackupState,setupBackupDownloadedMessage,setupResultCurrent} from "/setup-readiness.mjs";
import {setupSteps,deviceCompatibility,compatibilityMessage,canPreviewRestore,canConfirmRestore,restorePreviewRequest,maxBackupBytes} from "/setup-wizard.mjs";
import { HEIGHT, WIDTH, quantizeRGBA } from "/quantize.mjs";

import { pageAtElapsed, photoAtElapsed } from "/rotation.mjs";
import { calendarStatusText, calendarFrameKey } from "/calendar-status.mjs";

import { dailyFrameKey,museumSelectionKey,seasonalFrameKey } from "/daily-frame.mjs";
import { skyStatusText, skyFrameKey } from "/sky-status.mjs";
import {roles,originalTheme,maxCustomThemes,validateTheme,contrastRatio,effectiveTheme,deleteThemeReference,editorAppearance,themeFile} from "/theme-studio.mjs";
import { weatherStatusText, weatherFrameKey } from "/weather-status.mjs";

const $ = (selector) => document.querySelector(selector);
const titleInput = $("#page-title");
const frame = $("#frame");
const toast = $("#toast");
const swatches = $("#swatches");
const widgetList = $("#widget-list");
const pageList = $("#page-list");
const simPanel = $("#simulator-result");
const restoreDialog = $("#restore-dialog");

let config;
let scenes = [];
let activeId = "agenda";
let renderVersion = 0;
let imageURL = "";
let toastTimer;
let workspace;
let dirty = false;
let saving = false;
let rotationTimer;
let adaptiveGeneration=0,adaptiveLastChange=0,adaptiveLastCheck=-Infinity,adaptiveBusy=false;
let anchor = 0;
let anchorIndex = 0;
let frameReady = false;
let virtualDevice = new VirtualDevice();
let virtualOffering = false;
const virtualURLs=new Set();
let library = {photos:[],calendar:{available:false},weather:{available:false},office:{version:1,configured:false,weatherProvider:"manual"},skySettings:{version:1,enabled:false,observation:"21:00"},skyStatus:{}};
let photoIndex=0;
let photoCuration=normalizeCuration(null),photoFilter="all";
const photoStates=new Map();
let importing=false;
let frameType="";
let themePresets=[],customThemes=[],workspaceTheme=originalTheme;
let themeSchedule=null,cycleDraft=defaultCycle(originalTheme),cyclePreview="auto",cycleState=null,cycleEpoch=0,cycleBusy=false;
let themeDraft=null,themePreviewVersion=0,themePreviewTimer,themePreviewURL="",studioOpen=false,studioResumeRotation=false;
function photoSettings(scene) {scene.photoIds ||= []; scene.photoFit ||= "cover"; scene.photoDither ||= "ordered"; scene.photoIntervalMinutes ||= 30;}
function resetPhoto(index=0) {photoIndex=index;photoStates.set(activeId,{anchor:performance.now(),index});paintPhotoPosition();}
function syncPhoto() {
 const scene=activeScene(),ids=scene?.photoIds||[];
 if(!ids.length){photoIndex=0;paintPhotoPosition();return;}
 let state=photoStates.get(activeId);
 if(!state||state.index>=ids.length){resetPhoto();return;}
 const id=photoAtElapsed({pageIds:ids,intervalMinutes:scene.photoIntervalMinutes},Math.max(0,performance.now()-state.anchor),state.index);
 photoIndex=ids.indexOf(id);paintPhotoPosition();
}
function paintPhotoPosition() {const ids=activeScene()?.photoIds||[];$("#photo-position").textContent=ids.length?`${photoIndex+1} of ${ids.length}`:"Sample postcards";$("#photo-next").disabled=ids.length<2;}
function selectedAlbum(){return photoFilter.startsWith("album:")?photoCuration.albums.find(a=>a.id===photoFilter.slice(6)):null;}
function paintPhotoCollections(scene){
 const filter=$("#photo-collection-filter");filter.replaceChildren();
 const options=[["all","All photos"],["favorites",`Favorites · ${photoCuration.favorites.length}`],...photoCuration.albums.map(a=>["album:"+a.id,a.name+" · "+a.photoIds.length])];
 options.forEach(([value,label])=>{const o=document.createElement("option");o.value=value;o.textContent=label;filter.append(o);});
 if(!options.some(o=>o[0]===photoFilter))photoFilter="all";filter.value=photoFilter;
 const album=selectedAlbum();$("#photo-album-name").value=album?.name||"";
 for(const id of ["photo-album-rename","photo-album-save","photo-album-remove"])$("#"+id).disabled=!album;
 $("#photo-album-new").disabled=photoCuration.albums.length>=12;
 const ids=collectionIDs(photoCuration,photoFilter,library.photos.map(p=>p.id));
 $("#photo-use-collection").disabled=photoFilter==="all"||ids.length===0;
 $("#photo-collection-status").textContent=`${ids.length} available · ${(scene.photoIds||[]).length} in this page's rotation`;
 return ids;
}
function paintPhotoList(scene) {
 const list=$("#photo-list");list.replaceChildren();const ids=paintPhotoCollections(scene);
 if(!ids.length){list.textContent=library.photos.length?"This collection is empty.":"No photos imported yet.";return;}
 const selected=scene.photoIds||[];const order=[...selected.filter(id=>ids.includes(id)),...ids.filter(id=>!selected.includes(id))];
 for(const id of order){
  const photo=library.photos.find(p=>p.id===id);if(!photo)continue;
  const row=document.createElement("div");row.className="layout-slot photo-row";
  const label=document.createElement("label");const check=document.createElement("input");check.type="checkbox";check.checked=selected.includes(photo.id);
  check.setAttribute("aria-label",`Include photo ${photo.id.slice(0,8)} in rotation`);
  const thumb=document.createElement("img");thumb.src=`/api/photos/${photo.id}/thumbnail`;thumb.alt="Local six-ink photo thumbnail";thumb.loading="lazy";
  const name=document.createElement("span");name.textContent=`${photo.id.slice(0,8)} · ${photo.width}×${photo.height}`;
  label.append(thumb,check,name);row.append(label);
  check.addEventListener("change",()=>{photoSettings(scene);if(check.checked)scene.photoIds.push(photo.id);else scene.photoIds=scene.photoIds.filter(id=>id!==photo.id);changed();resetPhoto();paintPhotoList(scene);paintArtFrame(scene);requestRender();});
  const favorite=document.createElement("button");favorite.type="button";favorite.className="photo-favorite";const isFavorite=photoCuration.favorites.includes(photo.id);
  favorite.textContent=isFavorite?"★":"☆";favorite.setAttribute("aria-pressed",String(isFavorite));favorite.setAttribute("aria-label",`${isFavorite?"Remove":"Add"} favorite ${photo.id.slice(0,8)}`);
  favorite.addEventListener("click",()=>{try{photoCuration=toggleFavorite(photoCuration,photo.id);markSettingsChanged();paintPhotoList(scene);}catch(error){announce(error.message);}});row.append(favorite);
  const index=selected.indexOf(photo.id);
  if(index>=0)for(const [delta,glyph] of [[-1,"↑"],[1,"↓"]]){
   const b=document.createElement("button");b.type="button";b.textContent=glyph;b.disabled=index+delta<0||index+delta>=selected.length;
   b.setAttribute("aria-label",`Move photo ${index+1} ${delta<0?"earlier":"later"}`);b.addEventListener("click",()=>{[scene.photoIds[index],scene.photoIds[index+delta]]=[scene.photoIds[index+delta],scene.photoIds[index]];changed();resetPhoto();paintPhotoList(scene);paintArtFrame(scene);requestRender();});row.append(b);
  }
  list.append(row);
 }
}
function photoAlbumAction(action){
 const scene=activeScene();if(scene?.kind!=="gallery")return;
 const name=$("#photo-album-name").value.trim(),album=selectedAlbum(),ids=[...(scene.photoIds||[])];
 if(action==="create"){
  if(photoCuration.albums.length>=12||!albumNameOK(photoCuration,name))return announce("Enter a unique album name of up to 32 characters.");
  let n=1;while(photoCuration.albums.some(a=>a.id===`album-${n}`))n++;
  const next={id:`album-${n}`,name,photoIds:ids};photoCuration.albums.push(next);photoFilter="album:"+next.id;
 }else if(album){
  if(action==="rename"){if(!albumNameOK(photoCuration,name,album.id))return announce("Enter a unique album name.");album.name=name;}
  if(action==="save")album.photoIds=ids;
  if(action==="remove"){if(!confirm("Remove this album? The photos remain in the library."))return;photoCuration.albums=photoCuration.albums.filter(a=>a.id!==album.id);photoFilter="all";}
 }else return;
 markSettingsChanged();paintPhotoList(scene);announce("Collection updated · save workspace to keep.");
}
function customDataScene(scene,kind) {
 if(scene?.kind==="custom"&&scene.composition?.some(w=>w.kind===kind))return {...scene,kind:kind==="weather"?"weather":"agenda",weatherUnit:"F",useCalendar:kind==="calendar"};
 return scene;
}
function customCalendarKey(scene,status){return calendarFrameKey(customDataScene(scene,"calendar"),status,new Date());}
function customWeatherKey(scene,status){
 const key=weatherFrameKey(customDataScene(scene,"weather"),status);if(!key||scene?.kind!=="custom"||!status?.zone)return key;
 try{return JSON.stringify([key,new Intl.DateTimeFormat("en-CA",{timeZone:status.zone,year:"numeric",month:"2-digit",day:"2-digit"}).format(new Date())]);}catch{return key;}
}
let museumEpoch=0,museumCatalog=null,museumSelectedKey=null,museumWeatherPolling=false;
async function paintMuseum(scene,refresh=false){
 const version=++museumEpoch;const selection=scene.museumWork,collection=scene.museumCollection||"all";
 $("#museum-work").value=selection;$("#museum-collection").value=collection;$("#museum-collection").disabled=selection!=="daily";
 $("#museum-context").checked=!!scene.museumContext;$("#museum-caption").checked=!!scene.museumCaption;$("#museum-caption").disabled=!!scene.museumContext;
 $("#museum-status").textContent="Checking local verified cache…";
 const query=new URLSearchParams({work:selection,collection,caption:!!scene.museumCaption,context:!!scene.museumContext});
 try{
  const response=await fetch("/api/museum?"+query,{cache:"no-store"});if(!response.ok)throw Error("Museum unavailable");
  const result=await response.json();if(version!==museumEpoch||activeId!==scene.id)return;
  museumCatalog=result.catalog;
  const select=$("#museum-work");select.replaceChildren();
  for(const [id,title] of [["daily","Daily selection (UTC)"],...museumCatalog.map(w=>[w.id,w.artist+" · "+w.title])]){const o=document.createElement("option");o.value=id;o.textContent=title;select.append(o);}
  if(!Array.from(select.options).some(o=>o.value===selection)){const o=document.createElement("option");o.value=selection;o.textContent="Saved artwork (unavailable)";select.append(o);}select.value=selection;
  const w=result.selected;$("#museum-selected-title").textContent=w?.title||"No verified artwork";
  $("#museum-selected-artist").textContent=w?`${w.artist} · ${w.date} · ${w.era} · ${w.medium}`:"";
  $("#museum-selected-context").textContent=w?.context||"The local museum cache does not contain an available selection.";
  $("#museum-selected-credit").textContent=w?w.credit+" · "+w.institution+" · "+w.rights:"";
  const link=$("#museum-source");link.hidden=!w||!(/^(https:\/\/www\.metmuseum\.org\/art\/collection\/search\/\d+|https:\/\/www\.loc\.gov\/item\/\d+\/)$/.test(w.source));
  if(!link.hidden)link.href=w.source;else link.removeAttribute("href");
  $("#museum-status").textContent=(result.fallback?"Offline fallback · "+(w?"verified alternate artwork":"no verified art available"):"Verified bundled artwork · offline ready")+(result.selectionReason?" · "+result.selectionReason:"");
  const key=museumSelectionKey(scene,result),previous=museumSelectedKey;museumSelectedKey=key;
  if(refresh&&previous!==null&&key!==previous)requestRender();
 }catch(error){if(version===museumEpoch&&activeId===scene.id){$("#museum-selected-title").textContent="Local museum unavailable";for(const id of ["museum-selected-artist","museum-selected-context","museum-selected-credit"])$("#"+id).textContent="";$("#museum-source").hidden=true;$("#museum-status").textContent="Could not verify the local cache.";}}
}
let seasonalEpoch=0,seasonalKey=null,seasonalPolling=false;
async function paintSeasonal(scene,refresh=false){
 const version=++seasonalEpoch;
 $("#seasonal-mode").value=scene.seasonalMode||"auto";$("#seasonal-caption").checked=!!scene.museumCaption;
 try {
  const query=new URLSearchParams({mode:scene.seasonalMode||"auto",caption:String(!!scene.museumCaption)});
  const response=await fetch("/api/seasonal?"+query,{cache:"no-store"});if(!response.ok)throw Error("Seasonal art unavailable");
  const state=await response.json();if(version!==seasonalEpoch||scene.id!==activeId)return;
  $("#seasonal-status").textContent=[state.season==="unknown"?"Mixed seasonal selection":state.season,state.date,state.hemisphere,state.reason,state.fallback?"Verified fallback":""].filter(Boolean).join(" · ");
  const w=state.selected;$("#seasonal-title").textContent=w?.title||"No verified artwork";
  $("#seasonal-artist").textContent=w?w.artist+" · "+w.date:"";$("#seasonal-credit").textContent=w?w.credit+" · "+w.institution+" · "+w.rights:"";
  const link=$("#seasonal-source");link.hidden=!w||!/^https:\/\/www\.metmuseum\.org\/art\/collection\/search\/\d+$/.test(w.source);if(!link.hidden)link.href=w.source;else link.removeAttribute("href");
  const key=seasonalFrameKey(scene,state),previous=seasonalKey;seasonalKey=key;
  if(refresh&&previous!==null&&previous!==key)requestRender();
 }catch{if(version===seasonalEpoch&&scene.id===activeId){$("#seasonal-status").textContent="Local artwork unavailable · preview may be out of date.";$("#seasonal-title").textContent="No verified artwork";$("#seasonal-artist").textContent="";$("#seasonal-credit").textContent="";$("#seasonal-source").hidden=true;}}
}
function paintContent(scene) {
 const gallery=scene.kind==="gallery";$("#office-controls").hidden=!["weather","astronomy","seasonal"].includes(scene.kind);if(!$("#office-controls").hidden)paintOffice();$("#photo-controls").hidden=!gallery;$("#calendar-controls").hidden=scene.kind!=="agenda";
 $("#weather-controls").hidden=scene.kind!=="weather";$("#ambient-controls").hidden=scene.kind!=="ambient";$("#generative-controls").hidden=scene.kind!=="generative";$("#astronomy-controls").hidden=scene.kind!=="astronomy";$("#museum-controls").hidden=scene.kind!=="museum";
 $("#seasonal-controls").hidden=scene.kind!=="seasonal";if(scene.kind==="seasonal")paintSeasonal(scene);
 if(scene.kind==="museum")paintMuseum(scene);
 if(scene.kind==="astronomy"){paintSkyView(scene);paintSkyLocation(scene); $("#sky-latitude").value=scene.skyLatitude??"";$("#sky-longitude").value=scene.skyLongitude??"";$("#sky-zone").value=scene.skyZone||"";$("#sky-date").value=scene.skyDate||"";}
 if(scene.kind==="generative"){$("#edition-style").value=scene.artStyle;$("#edition-date").value=scene.artDate||"";}
 if(scene.kind==="weather"){$("#weather-unit").value=scene.weatherUnit;paintWeatherStatus();}
 if(scene.kind==="ambient")$("#art-style").value=scene.artStyle;
 if(gallery){$("#photo-fit").value=scene.photoFit||"cover";$("#photo-dither").value=scene.photoDither||"ordered";$("#photo-interval").value=scene.photoIntervalMinutes||30;paintPhotoList(scene);paintPhotoPosition();}
 else if(scene.kind==="agenda") {$("#use-calendar").checked=!!scene.useCalendar;$("#calendar-date").value=scene.calendarDate||"";paintCalendarStatus();}
}
let calendarEpoch=0;
let calendarPollActive=false;
let agendaRefreshKey=null;
function paintCalendarStatus(){
 const c=library.calendar;
 const subscription=c.source==="subscription";
 $("#calendar-manual").hidden=subscription;
 $("#calendar-status").textContent=calendarStatusText(c);
 $("#calendar-source-note").textContent=subscription?"Local ICS selected at startup; automatic read-only checks. No account connection. Recurrence support: daily and weekly.":"Snapshot only · reimport to update. Recurrence support: daily and weekly.";
}
async function loadContent(){const response=await fetch("/api/content",{cache:"no-store"});const data=await response.json();if(!response.ok)throw new Error(data.error);library=data; calendarEpoch++; if(library.calendar.zone)$("#calendar-zone").value=library.calendar.zone;}
async function upload(path,file){const response=await fetch(path,{method:"POST",headers:{"Content-Type":"application/octet-stream"},body:file});const result=await response.json();if(!response.ok)throw new Error(result.error);return result;}
async function importPhotos(){if(importing||!workspace)return;const files=[...$("#photo-files").files];if(!files.length)return announce("Choose JPEG or PNG files first.");if(files.length>32||files.some(file=>file.size>8*1024*1024))return announce("Choose at most 32 files, each ≤8 MiB.");const page=activeScene();importing=true;$("#photo-import").disabled=true;let added=0;try{for(const file of files){const info=await upload("/api/photos",file);photoSettings(page);if(!page.photoIds.includes(info.id)){page.photoIds.push(info.id);added++;photoStates.delete(page.id);changed();}}announce(`Imported ${added} selected photos.`);}catch(error){announce(`Imported ${added}; ${error.message}`);}finally{try{await loadContent();}catch(error){announce(error.message);}importing=false;$("#photo-import").disabled=false;$("#photo-files").value="";resetPhoto();paintContent(activeScene());paintArtFrame(activeScene());requestRender();}}
async function importCalendar(){if(importing||!workspace||library.calendar.source==="subscription")return;const file=$("#calendar-file").files[0];if(!file)return announce("Choose an ICS file first.");if(file.size>1024*1024)return announce("ICS must be at most 1 MiB.");const zone=$("#calendar-zone").value.trim();const page=activeScene();importing=true;$("#calendar-import").disabled=true;try{library.calendar=await upload(`/api/calendar?zone=${encodeURIComponent(zone)}`,file);calendarEpoch++;page.useCalendar=true;changed();announce("Calendar snapshot imported locally.");}catch(error){announce(error.message);}finally{importing=false;$("#calendar-import").disabled=false;$("#calendar-file").value="";paintContent(activeScene());paintArtFrame(activeScene());requestRender();}}
setInterval(()=>{if(!workspace||importing)return;const scene=activeScene();const ids=scene?.photoIds||[];if(ids.length>1){const previous=photoIndex;syncPhoto();if(photoIndex!==previous)requestRender();}},1000);
async function checkCalendarStatus(){
 if(!workspace||importing||calendarPollActive)return;
 calendarPollActive=true;const epoch=calendarEpoch;
 try{
   const response=await fetch("/api/calendar/status",{cache:"no-store"});
   const status=await response.json();if(!response.ok)throw new Error("Calendar status unavailable");
   if(importing||epoch!==calendarEpoch)return;
   library.calendar=status;
   paintCalendarStatus();
   const key=customCalendarKey(activeScene(),status);
   if(key!==null&&(key!==agendaRefreshKey||!frameReady)){agendaRefreshKey=key;requestRender();}
 }catch{if(!importing&&epoch===calendarEpoch)$("#calendar-status").textContent="Calendar status unavailable · last preview may be out of date.";}
 finally{calendarPollActive=false;}
}
setInterval(checkCalendarStatus,60000);

let dailyRefreshKey=null;
setInterval(async()=>{if(!workspace)return;const scene=activeScene(),key=activeDailyKey(scene);
 if(key!==null&&key!==dailyRefreshKey){if(scene.kind==="museum")paintMuseum(scene);requestRender();}
 else if(scene?.kind==="seasonal"&&!seasonalPolling){seasonalPolling=true;try{await paintSeasonal(scene,true);}finally{seasonalPolling=false;}}
 else if(scene?.kind==="museum"&&scene.museumWork==="daily"&&scene.museumCollection==="woodblock"&&!museumWeatherPolling){
  museumWeatherPolling=true;try{await paintMuseum(scene,true);}finally{museumWeatherPolling=false;}
 }
},60000);
let weatherRefreshKey=null,weatherEpoch=0,weatherPollActive=false;
function paintWeatherStatus(){ $("#weather-status").textContent=weatherStatusText(library.weather);$("#weather-manual").hidden=library.office?.weatherProvider==="nws"; }
function activeDailyKey(s){
 if(s?.kind==="astronomy"&&s.skyView==="tonight")return skyFrameKey(s,library.skyStatus);
 return dailyFrameKey(s,new Date(),library.office);
}
function paintSkyView(scene){
 const tonight=scene.skyView==="tonight";
 $("#sky-view").value=tonight?"tonight":"approximate";$("#sky-tonight-controls").hidden=!tonight;$("#sky-approximate-controls").hidden=tonight;
 if(tonight){
 const settings=library.skySettings||{version:1,enabled:false,observation:"21:00"};
 $("#sky-observation").value=settings.observation||"21:00";$("#sky-pin-date").value=settings.date||"";
 $("#sky-online").checked=!!settings.enabled;$("#sky-contact").value="";
 $("#sky-contact").placeholder=settings.contactSaved?"Contact saved · leave blank to keep":"Authorized contact email";
 $("#sky-contact-note").textContent=settings.contactSaved?"Contact saved privately. Blank keeps it. Sent only to NASA/JPL in User-Agent.":"NASA/JPL requires an authorized application contact. Sent only to JPL in User-Agent.";
 paintSkyProviderStatus();
 }
}
function paintSkyProviderStatus(){ $("#sky-provider-status").textContent=skyStatusText(library.skyStatus); }
let skySaving=false,skyPolling=false,skyEpoch=0;
async function fetchSkyStatus(){const r=await fetch("/api/sky/status",{cache:"no-store"});if(!r.ok)throw new Error("Sky status unavailable");return r.json();}
async function saveSkySettings(clear=false){
 if(!workspace||skySaving||officeSaving)return;
 const enabled=clear?false:$("#sky-online").checked;
 const settings={version:1,enabled,observation:$("#sky-observation").value||"21:00",date:$("#sky-pin-date").value||"",contact:clear?"":$("#sky-contact").value.trim(),clearContact:clear};
 if(enabled&&!settings.contact&&!library.skySettings?.contactSaved)return announce("An authorized JPL contact email is required.");
 skySaving=true;skyEpoch++;$("#sky-settings-save").disabled=true;$("#sky-contact-clear").disabled=true;
 try{
 const r=await fetch("/api/sky/settings",{method:"PUT",headers:{"Content-Type":"application/json"},body:JSON.stringify(settings)});
 const result=await r.json();if(!r.ok)throw new Error(result.error||"Sky settings save failed");
 library.skySettings=result;$("#sky-contact").value="";
 try{library.skyStatus=await fetchSkyStatus();}catch{library.skyStatus={enabled:result.enabled};}
 if(activeScene()?.kind==="astronomy")paintSkyView(activeScene());
 requestRender();announce(clear?"Official sky disabled and contact cleared.":"Sky settings saved.");
 }catch(e){announce(e.message);}
 finally{skySaving=false;skyEpoch++;$("#sky-settings-save").disabled=false;$("#sky-contact-clear").disabled=false;}
}
async function checkSkyStatus(){
 if(!workspace||skySaving||officeSaving||skyPolling||activeScene()?.kind!=="astronomy"||activeScene()?.skyView!=="tonight")return;
 skyPolling=true;const epoch=skyEpoch;
 try{const status=await fetchSkyStatus();if(skySaving||officeSaving||epoch!==skyEpoch)return;
 library.skyStatus=status;paintSkyProviderStatus();
 const key=activeDailyKey(activeScene());if(key!==dailyRefreshKey||!frameReady)requestRender();
 }catch{$("#sky-provider-status").textContent="Sky status unavailable · last preview may be out of date.";}
 finally{skyPolling=false;}
}
setInterval(checkSkyStatus,60000);
function paintSkyLocation(scene){
 const p=library.office;
 $("#sky-location-status").textContent=scene.skyLatitude!=null?"Using page-specific override.":p?.configured?`Using shared location · ${p.city} · ${p.zone}`:"Shared location not set; sunrise/sunset unavailable.";
}
function paintOffice(){
 const p=library.office||{weatherProvider:"manual"};
 $("#office-city").value=p.city||"";$("#office-zip").value=p.postalCode||"";
 $("#office-lat").value=p.configured?p.latitude:"";$("#office-lon").value=p.configured?p.longitude:"";$("#office-zone").value=p.zone||"";
 $("#office-provider").value=p.weatherProvider||"manual";
 $("#office-status").textContent=p.configured?`Saved locally · ${p.city} · ${p.zone}`:"No location saved.";
}
let officeSaving=false;
async function saveOffice(clear=false){
 if(!workspace||importing||officeSaving)return;
 let p={version:1,configured:false,latitude:0,longitude:0,weatherProvider:"manual"};
 if(!clear){
  const city=$("#office-city").value.trim(),postalCode=$("#office-zip").value.trim(),latRaw=$("#office-lat").value,lonRaw=$("#office-lon").value,zone=$("#office-zone").value.trim();
  const latitude=Number(latRaw),longitude=Number(lonRaw);
  if(!city||!latRaw||!lonRaw||!zone||zone==="Local"||!Number.isFinite(latitude)||!Number.isFinite(longitude)||Math.abs(latitude)>90||Math.abs(longitude)>180||(postalCode&&!/^\d{5}$/.test(postalCode)))return announce("Enter city, explicit coordinates, valid timezone, and optional five-digit ZIP.");
  try{new Intl.DateTimeFormat("en",{timeZone:zone});}catch{return announce("Enter a valid IANA timezone.");}
  p={version:1,configured:true,city,postalCode,latitude,longitude,zone,weatherProvider:$("#office-provider").value};
 }
 officeSaving=true;weatherEpoch++;$("#office-save").disabled=true;$("#office-clear").disabled=true;
 try{
  const response=await fetch("/api/office",{method:"PUT",headers:{"Content-Type":"application/json"},body:JSON.stringify(p)});
  const saved=await response.json();if(!response.ok)throw new Error(saved.error||"Location save failed");
  library.office=saved;paintOffice();
  if(activeScene()?.kind==="astronomy"){paintSkyLocation(activeScene());try{library.skyStatus=await fetchSkyStatus();paintSkyProviderStatus();}catch{}}
  try{const st=await fetch("/api/weather/status",{cache:"no-store"});if(st.ok)library.weather=await st.json();else throw new Error("Unavailable");}catch{library.weather={provider:saved.weatherProvider,place:saved.city,available:false};}
  paintWeatherStatus();if(activeScene()?.kind==="seasonal")paintSeasonal(activeScene());if(cycleEnabled())await refreshThemeCycle(false);requestRender();announce(clear?"Office location cleared; live weather off.":"Office location saved.");
 }catch(e){announce(e.message);}finally{officeSaving=false;weatherEpoch++;$("#office-save").disabled=false;$("#office-clear").disabled=false;}
}
async function importWeather(){
 if(importing||!workspace)return;
 const file=$("#weather-file").files[0];
 if(!file)return announce("Choose a local forecast JSON first.");
 if(file.size>32768)return announce("Forecast must be at most 32 KiB.");
 importing=true;$("#weather-import").disabled=true;weatherEpoch++;
 try{library.weather=await upload("/api/weather",file);announce("Local forecast imported.");}
 catch(e){announce(e.message);}
 finally{weatherEpoch++;importing=false;$("#weather-import").disabled=false;$("#weather-file").value="";paintWeatherStatus();requestRender();}
}
async function checkWeatherStatus(){
 if(!workspace||importing||officeSaving||weatherPollActive)return;
 if(!["weather","astronomy"].includes(activeScene()?.kind)&&customDataScene(activeScene(),"weather")?.kind!=="weather")return;
 weatherPollActive=true;const epoch=weatherEpoch;
 try{
 const profileResponse=await fetch("/api/office",{cache:"no-store"});
 if(!profileResponse.ok)throw new Error("Office location unavailable");
 const profile=await profileResponse.json();
 if(importing||officeSaving||epoch!==weatherEpoch)return;
 const changedProfile=JSON.stringify(library.office)!==JSON.stringify(profile);library.office=profile;
 if(changedProfile){paintOffice();if(activeScene()?.kind==="astronomy"){paintSkyLocation(activeScene());requestRender();}}
 if(customDataScene(activeScene(),"weather")?.kind!=="weather")return;
 const response=await fetch("/api/weather/status",{cache:"no-store"});
 if(!response.ok)throw new Error("Forecast status unavailable");
 const status=await response.json();
 if(importing||officeSaving||epoch!==weatherEpoch)return;
 library.weather=status;paintWeatherStatus();
 const key=customWeatherKey(activeScene(),status);
 if(key!==null&&(key!==weatherRefreshKey||!frameReady))requestRender();
 }catch{if(!importing&&epoch===weatherEpoch)$("#weather-status").textContent="Forecast status unavailable · last preview may be out of date.";}
 finally{weatherPollActive=false;}
}
setInterval(checkWeatherStatus,60000);

function setSaveStatus(state,label){const status=$("#save-status");status.dataset.state=state;status.textContent=label;}
function changed() { dirty = true; frameReady = false; setSaveStatus("dirty","Unsaved changes");setRenderState("rendering","Updating");paintSetupBackup(); }
function markSettingsChanged() { dirty = true; setSaveStatus("dirty","Unsaved changes");paintSetupBackup(); }
function setRotationRunning(running) {
  clearInterval(rotationTimer); rotationTimer = undefined;
  const generation=++adaptiveGeneration;adaptiveLastChange=performance.now();adaptiveLastCheck=-Infinity;adaptiveBusy=false;
  $("#rotation-toggle").textContent = running ? "Pause" : "Start";
  $("#rotation-toggle").disabled = !config.rotation.enabled;
  if (!running || !config.rotation.enabled) return;
  anchor = performance.now(); anchorIndex = config.rotation.pageIds.indexOf(activeId);
  if(config.rotation.adaptive){
    rotationTimer=setInterval(()=>{if(performance.now()-adaptiveLastCheck>=minimumCheckMs)checkAdaptive(generation,true);},1000);
    checkAdaptive(generation,true);return;
  }
  rotationTimer = setInterval(() => {
    const id = pageAtElapsed(config.rotation, Math.max(0, performance.now()-anchor), anchorIndex);
    if (id !== activeId) selectPage(id, false);
  }, 1000);
}
function restartRotation() { if (rotationTimer !== undefined) setRotationRunning(true); }
function adaptivePageOptions(select,value){select.replaceChildren();for(const id of config.rotation.pageIds){const option=document.createElement("option");option.value=id;option.textContent=scenes.find(s=>s.id===id)?.title||id;select.append(option);}select.value=value;}
function paintAdaptive(){
 const a=config?.rotation?.adaptive;
 $("#adaptive-enabled").checked=!!a;$("#adaptive-controls").hidden=!a;if(!a)return;
 $("#adaptive-zone").value=a.zone;adaptivePageOptions($("#adaptive-fallback"),a.fallback);
 const root=$("#adaptive-rules");root.replaceChildren();
 for(const [i,rule] of a.rules.entries()){
  const div=document.createElement("div");div.className="adaptive-rule";
  const heading=document.createElement("div");heading.className="adaptive-rule-head";const label=document.createElement("strong");label.textContent=`RULE ${i+1}`;heading.append(label);
  for(const [delta,glyph] of [[-1,"↑"],[1,"↓"]]){const b=document.createElement("button");b.type="button";b.className="quiet-button";b.textContent=glyph;b.disabled=i+delta<0||i+delta>=a.rules.length;b.setAttribute("aria-label",`Move rule ${i+1} ${delta<0?"earlier":"later"}`);b.addEventListener("click",()=>{const next=structuredClone(a);[next.rules[i],next.rules[i+delta]]=[next.rules[i+delta],next.rules[i]];applyAdaptive(next);});heading.append(b);}
  const del=document.createElement("button");del.type="button";del.className="quiet-button";del.textContent="×";del.disabled=a.rules.length===1;del.setAttribute("aria-label",`Remove rule ${i+1}`);del.addEventListener("click",()=>{const next=structuredClone(a);next.rules.splice(i,1);applyAdaptive(next);});heading.append(del);div.append(heading);
  const page=document.createElement("select");page.className="select-input";page.setAttribute("aria-label",`Rule ${i+1} page`);adaptivePageOptions(page,rule.pageId);div.append(page);
  page.addEventListener("change",()=>changeRule(i,{pageId:page.value}));
  const mode=document.createElement("select");mode.className="select-input";mode.setAttribute("aria-label",`Rule ${i+1} mode`);
  for(const [value,text] of [["time","Fixed local time window"],["daylight","Sun above horizon"],["dark","Sun below horizon"]]){const option=document.createElement("option");option.value=value;option.textContent=text;mode.append(option);}mode.value=rule.mode;
  mode.addEventListener("change",()=>changeRule(i,{mode:mode.value,start:mode.value==="time"?540:0,end:mode.value==="time"?1020:0}));div.append(mode);
  if(rule.mode==="time"){
   const times=document.createElement("div");times.className="adaptive-times";
   for(const [key,text] of [["start","Start"],["end","End"]]){const l=document.createElement("label");l.textContent=text;const input=document.createElement("input");input.type="time";input.className="select-input";input.value=formatMinutes(rule[key]);input.addEventListener("change",()=>{const n=timeMinutes(input.value);if(n===null)return paintAdaptive();changeRule(i,{[key]:n});});l.append(input);times.append(l);}
   div.append(times);
  }
  const days=document.createElement("div");days.className="adaptive-days";
  for(const [day,name] of ["Sun","Mon","Tue","Wed","Thu","Fri","Sat"].entries()){
   const l=document.createElement("label");const c=document.createElement("input");c.type="checkbox";c.checked=!!(rule.days&(1<<day));c.addEventListener("change",()=>changeRule(i,{days:c.checked?rule.days|(1<<day):rule.days&~(1<<day)}));l.append(c,document.createTextNode(name));days.append(l);
  }div.append(days);root.append(div);
 }
 $("#adaptive-add").disabled=a.rules.length>=8;
}
function applyAdaptive(next){
 if(next&&!validAdaptive(next,config.rotation.pageIds)){announce("Invalid timezone, time window, page, or day selection.");paintAdaptive();return;}
 if(next)config.rotation.adaptive=next;else delete config.rotation.adaptive;
 markSettingsChanged();paintAdaptive();restartRotation();
}
function changeRule(index,patch){const next=structuredClone(config.rotation.adaptive);next.rules[index]={...next.rules[index],...patch};applyAdaptive(next);}
async function checkAdaptive(generation,automatic){
 if(!config.rotation.adaptive||automatic&&(adaptiveBusy||generation!==adaptiveGeneration))return;
 const schedule=structuredClone(config.rotation.adaptive),pageIds=[...config.rotation.pageIds];
 if(automatic){adaptiveBusy=true;adaptiveLastCheck=performance.now();}
 try{
  const response=await fetch("/api/adaptive-preview",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({schedule,pageIds})});
  const result=await response.json();if(!response.ok)throw Error(result.error||"Rule evaluation unavailable");
  if(generation!==adaptiveGeneration||JSON.stringify(config.rotation.adaptive)!==JSON.stringify(schedule)||!config.rotation.pageIds.includes(result.pageId))return;
  const title=scenes.find(s=>s.id===result.pageId)?.title||result.pageId;
  let line=`${title} · ${result.rule>=0?"rule "+(result.rule+1):"fallback"} · ${result.daylight==="unknown"?"daylight location unavailable":result.daylight}`;
  if(automatic&&result.pageId!==activeId){
   if(canSelectAdaptive(adaptiveLastChange,performance.now(),config.rotation.intervalMinutes)){adaptiveLastChange=performance.now();selectPage(result.pageId,false);line+=" · preview selected";}
   else line+=" · holding current page until interval";
  }
  $("#adaptive-status").textContent=line;
 }catch(error){if(generation===adaptiveGeneration)$("#adaptive-status").textContent="Rule check failed · holding current page.";}
 finally{if(automatic&&generation===adaptiveGeneration)adaptiveBusy=false;}
}

function paintLayout(scene) {
  const slots = $("#layout-slots"); slots.replaceChildren();
  $("#template").value = scene.template || "";
  $("#template").disabled = scene.kind !== "agenda";
  slots.dataset.layout = scene.template || "original"; slots.dataset.count = String(scene.widgets.length);
  if (scene.kind !== "agenda") { slots.textContent = `Full-page ${scene.kind}`; return; }
  const names = {agenda:"Agenda", calendar:"Calendar", gallery:"Gallery"};
  function move(from,to) {
    if (from === to || from < 0 || to < 0 || from >= scene.widgets.length || to >= scene.widgets.length) return;
    const [widget] = scene.widgets.splice(from,1); scene.widgets.splice(to,0,widget);
    if (!scene.template) scene.template = "classic";
    changed(); paintLayout(scene); requestRender();
  }
  scene.widgets.forEach((widget,index) => {
    const row = document.createElement("div"); row.className="layout-slot"; row.draggable=true;
    row.addEventListener("dragstart",e=>{e.dataTransfer.setData("text/plain",String(index));});
    row.addEventListener("dragover",e=>e.preventDefault());
    row.addEventListener("drop",e=>{e.preventDefault(); const raw=e.dataTransfer.getData("text/plain"); if (/^[0-2]$/.test(raw)) move(Number(raw),index);});
    const label=document.createElement("span"); label.textContent=`${index+1}. ${names[widget]}`; row.append(label);
    const controls=document.createElement("span");
    for (const [direction,glyph] of [[-1,"↑"],[1,"↓"]]) {const button=document.createElement("button"); button.type="button"; button.textContent=glyph; button.disabled=index+direction<0 || index+direction>=scene.widgets.length; button.setAttribute("aria-label",`Move ${names[widget]} ${direction<0?"earlier":"later"}`); button.addEventListener("click",()=>move(index,index+direction)); controls.append(button);}
    row.append(controls);slots.append(row);
  });
}
function allThemes(){return [...themePresets,...customThemes];}
function findTheme(id){return allThemes().find(t=>t.id===id);}
function themeOption(selector,value,text){const o=document.createElement("option");o.value=value;o.textContent=text;selector.append(o);}
function cycleEnabled(){return !!themeSchedule?.enabled;}
function activeTheme(scene){return effectiveTheme(scene,cycleDefault(workspaceTheme,themeSchedule,cyclePreview,cycleState),themePresets,customThemes);}
function paintCycleStatus(scene=activeScene(),updateFrame=false){
 const selected=activeTheme(scene);
 $("#cycle-status").textContent=cycleStatus(cycleState)+(cyclePreview==="auto"?"":" · "+cyclePhase(cyclePreview,cycleState)+" preview")+(scene?.themeId?" · page override":"");
 $("#page-theme-note").textContent=(selected?"Display preview uses "+selected.name+".":"Original display colors.")+" Editor appearance is separate.";if(updateFrame&&scene&&config)paintArtFrame(scene);
}
function paintThemeSelectors(scene=activeScene()){
 if(!scene)return;
 const page=$("#page-theme"),def=$("#workspace-theme"),day=$("#theme-day"),night=$("#theme-night");
 for(const select of [page,def,day,night])select.replaceChildren();
 themeOption(page,"",cycleEnabled()?"Inherit workspace day/night":"Inherit workspace default");
 for(const select of [page,def,day,night]){themeOption(select,originalTheme,"Original colors");for(const t of allThemes())themeOption(select,t.id,t.name);}
 page.value=scene.themeId||"";def.value=workspaceTheme;
 $("#theme-cycle-enabled").checked=cycleEnabled();$("#theme-cycle-settings").hidden=!cycleEnabled();
 day.value=(themeSchedule||cycleDraft).dayTheme;night.value=(themeSchedule||cycleDraft).nightTheme;
 $("#cycle-preview").value=cyclePreview;
 paintCycleStatus(scene,true);
}
function renderThemePayload(scene){
 const selected=activeTheme(scene);
 // Explicit original avoids an old saved workspace default or cycle when
 // previewing an unsaved switch; a supplied palette previews the draft.
 if(!selected)return {scene:{...scene,themeId:originalTheme}};
 return {scene,theme:selected};
}
async function refreshThemeCycle(render=true){
 if(!cycleEnabled())return;
 const version=++cycleEpoch;
 try{
  const response=await fetch("/api/theme-cycle",{cache:"no-store"});if(!response.ok)throw Error("Solar model unavailable");
  const value=await response.json();if(!["day","night"].includes(value.phase))throw Error("Solar model unavailable");
  if(version!==cycleEpoch||!cycleEnabled())return;
  const before=activeTheme(activeScene())?.id||originalTheme;cycleState=value;
  const after=activeTheme(activeScene())?.id||originalTheme;paintCycleStatus(undefined,before!==after);
  if(render&&before!==after&&!studioOpen){paintPages();requestRender();}
 }catch{
  if(version!==cycleEpoch||!cycleEnabled())return;
  const before=activeTheme(activeScene())?.id||originalTheme;
  cycleState={phase:"day",reason:"Solar status unavailable; day palette fallback"};paintCycleStatus(undefined,before!==(activeTheme(activeScene())?.id||originalTheme));
  if(render&&before!==(activeTheme(activeScene())?.id||originalTheme)&&!studioOpen){paintPages();requestRender();}
 }
}
$("#theme-cycle-enabled").addEventListener("change",async e=>{
 if(!workspace)return;
 if(e.target.checked){themeSchedule={...structuredClone(themeSchedule||cycleDraft),enabled:true};cyclePreview="auto";cycleState=null;}
 else{themeSchedule={...structuredClone(themeSchedule||cycleDraft),enabled:false};cycleDraft=structuredClone(themeSchedule);cyclePreview="auto";cycleState=null;++cycleEpoch;}
 changed();paintThemeSelectors();paintPages();if(cycleEnabled())await refreshThemeCycle(false);requestRender();
});
for(const [id,key] of [["theme-day","dayTheme"],["theme-night","nightTheme"]]){
 $("#"+id).addEventListener("change",e=>{
  if(!workspace||!cycleEnabled())return;
  themeSchedule[key]=e.target.value;cycleDraft=structuredClone(themeSchedule);changed();paintThemeSelectors();paintPages();requestRender();
 });
}
$("#cycle-preview").addEventListener("change",e=>{
 if(!workspace||!cycleEnabled())return;
 cyclePreview=e.target.value;paintCycleStatus(undefined,true);paintPages();requestRender();
});
setInterval(async()=>{if(!workspace||!cycleEnabled()||cycleBusy)return;cycleBusy=true;try{await refreshThemeCycle();}finally{cycleBusy=false;}},60000);
function editorMode(mode){
 mode=editorAppearance(mode);document.documentElement.dataset.editorTheme=mode;
 $("#editor-appearance").textContent=mode==="dark"?"Light editor":"Dark editor";$("#editor-appearance").setAttribute("aria-pressed",String(mode==="dark"));
 try{localStorage.setItem("paperdesk-editor-theme",mode);}catch{}
}
function initEditorMode(){let mode;try{mode=localStorage.getItem("paperdesk-editor-theme");}catch{}editorMode(mode);}
function freshThemeId(){let id;do{id=`custom-${Date.now().toString(36)}-${Math.random().toString(36).slice(2,8)}`;}while(findTheme(id));return id;}
function uniqueThemeName(base){const names=new Set(allThemes().map(t=>t.name.toLowerCase()));let value=base.slice(0,35),n=2;while(names.has(value.toLowerCase()))value=base.slice(0,35)+" "+n++;return value;}
function paintThemeLibrary(){
 const select=$("#theme-library");select.replaceChildren();
 for(const t of themePresets)themeOption(select,t.id,t.name+" · preset");
 for(const t of customThemes)themeOption(select,t.id,t.name+" · custom");
 if(themeDraft&&!findTheme(themeDraft.id))themeOption(select,themeDraft.id,themeDraft.name+" · draft");
 if(themeDraft)select.value=themeDraft.id;
 $("#theme-delete").disabled=!customThemes.some(x=>x.id===themeDraft?.id);
}
function paintThemeDraft(){
 if(!themeDraft)return;paintThemeLibrary();$("#theme-name").value=themeDraft.name;
 const root=$("#theme-roles");root.replaceChildren();
 const labels={background:"Paper",text:"Text",accent:"Accent",secondary:"Secondary"};
 for(const role of roles){
  const row=document.createElement("div");row.className="theme-role-row";
  const label=document.createElement("label");label.className="field-label";label.textContent=labels[role];label.htmlFor="theme-role-"+role;
  const input=document.createElement("select");input.className="select-input";input.id=label.htmlFor;
  for(const ink of config.device.palette)themeOption(input,ink.hex,ink.name+" · "+ink.hex);
  input.value=themeDraft[role];const chip=document.createElement("span");chip.className="theme-role-chip";chip.dataset.ink=themeDraft[role];
  input.addEventListener("change",()=>{ensureCustomDraft(false);themeDraft[role]=input.value;chip.dataset.ink=input.value;paintThemeLibrary();$("#theme-name").value=themeDraft.name;queueThemePreview();});
  row.append(label,input,chip);root.append(row);
 }
 $("#theme-current-page").textContent=`Active page: ${activeScene()?.title||"—"} · default: ${findTheme(workspaceTheme)?.name||"Original"}`;
 queueThemePreview();
}
function ensureCustomDraft(nameEdited){
 if(themeDraft&&!themeDraft.id.startsWith("custom-"))themeDraft={...themeDraft,id:freshThemeId(),name:nameEdited?themeDraft.name:uniqueThemeName(themeDraft.name+" custom")};
}
function queueThemePreview(){
 clearTimeout(themePreviewTimer);themePreviewVersion++;
 const problem=validateTheme(themeDraft);const el=$("#theme-contrast");
 if(problem){el.textContent=problem;el.classList.add("invalid");$("#theme-save").disabled=true;$("#theme-export").disabled=true;$("#theme-preview-status").textContent="Invalid palette; last valid frame retained.";return;}
 el.classList.remove("invalid");el.textContent=`Text ${contrastRatio(themeDraft.text,themeDraft.background).toFixed(2)}:1 · accent ${contrastRatio(themeDraft.accent,themeDraft.background).toFixed(2)}:1 · secondary ${contrastRatio(themeDraft.secondary,themeDraft.background).toFixed(2)}:1. Small text uses the readable ink fallback.`;
 $("#theme-save").disabled=!themeDraft.id.startsWith("custom-");$("#theme-export").disabled=false;
 themePreviewTimer=setTimeout(renderThemePreview,90);
}
async function renderThemePreview(){
 if(!studioOpen||!themeDraft||validateTheme(themeDraft))return;
 const version=++themePreviewVersion;$("#theme-preview-status").textContent="Rendering native frame…";
 try{
  const sample=$("#theme-sample").value;
  const response=await fetch("/api/theme-preview",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({theme:themeDraft,sample})});
  if(!response.ok)throw Error((await response.json()).error||"Native preview failed");
  const blob=await response.blob();if(version!==themePreviewVersion||!studioOpen)return;
  const url=URL.createObjectURL(blob);const old=themePreviewURL;themePreviewURL=url;
  const preview=$("#theme-preview");preview.onload=()=>{if(old)URL.revokeObjectURL(old);if(version===themePreviewVersion)$("#theme-preview-status").textContent="Native 800×480 frame · sample data only.";};
  preview.onerror=()=>{$("#theme-preview-status").textContent="Preview unavailable.";};preview.src=url;
 }catch(e){if(version===themePreviewVersion)$("#theme-preview-status").textContent=e.message;}
}
function openThemeStudio(){
 if(studioOpen||!workspace||!themePresets.length)return;
 studioOpen=true;studioResumeRotation=rotationTimer!==undefined;if(studioResumeRotation)setRotationRunning(false);
 $("#page-editor").hidden=true;$("#theme-studio").hidden=false;$("#setup-open").disabled=true;$("#theme-studio-open").disabled=true;
 const active=activeTheme(activeScene());
 themeDraft=structuredClone(active||themePresets[0]);paintThemeDraft();
 $("#theme-save-status").textContent=dirty?"Workspace has unsaved edits.":"Theme edits are saved with the workspace.";
}
function closeThemeStudio(){
 studioOpen=false;++themePreviewVersion;clearTimeout(themePreviewTimer);if(themePreviewURL){URL.revokeObjectURL(themePreviewURL);themePreviewURL="";}
 $("#theme-preview").removeAttribute("src");$("#theme-studio").hidden=true;$("#page-editor").hidden=false;$("#setup-open").disabled=false;$("#theme-studio-open").disabled=false;
 if(studioResumeRotation)setRotationRunning(true);studioResumeRotation=false;syncEditor();requestRender();
}
function createCustomTheme(copy=false){
 if(customThemes.length>=maxCustomThemes)return announce("Workspace supports 12 custom themes.");
 const base=copy?themeDraft:themePresets[0];
 themeDraft={...base,id:freshThemeId(),name:uniqueThemeName(copy?base.name+" copy":"Custom theme")};paintThemeDraft();
}
function saveThemeDraft(){
 if(!themeDraft?.id.startsWith("custom-"))return announce("Create or duplicate a custom theme first.");
 const problem=validateTheme(themeDraft);if(problem)return announce(problem);
 if(allThemes().some(t=>t.id!==themeDraft.id&&t.name.toLowerCase()===themeDraft.name.toLowerCase()))return announce("Choose a unique theme name.");
 const existing=customThemes.findIndex(t=>t.id===themeDraft.id);
 if(existing<0){if(customThemes.length>=maxCustomThemes)return announce("Workspace supports 12 custom themes.");customThemes.push(structuredClone(themeDraft));}
 else customThemes[existing]=structuredClone(themeDraft);
 markSettingsChanged();paintThemeSelectors();paintThemeDraft();$("#theme-save-status").textContent="Custom theme staged. Save workspace to persist.";requestRender();
}
function savedSelectedTheme(){
 const t=findTheme(themeDraft?.id);
 if(!t||JSON.stringify(t)!==JSON.stringify(themeDraft)){announce("Save the custom draft before applying it.");return null;}
 return t;
}
function applyThemeToPage(id){const scene=activeScene();if(!scene)return;scene.themeId=id;changed();paintThemeSelectors(scene);paintPages();requestRender();$("#theme-save-status").textContent="Page theme updated · save workspace.";}
function applyWorkspaceTheme(id){workspaceTheme=id;if(!themeSchedule)cycleDraft.dayTheme=id;changed();paintThemeSelectors();paintPages();requestRender();$("#theme-save-status").textContent="Workspace default updated · save workspace.";}
function deleteSelectedTheme(){
 const id=themeDraft?.id;const result=deleteThemeReference(id,workspaceTheme,scenes,customThemes);if(!result)return;
 workspaceTheme=result.themeDefault;scenes=result.scenes;customThemes=result.themes;themeSchedule=resetDeletedCycle(themeSchedule,id);cycleDraft=resetDeletedCycle(cycleDraft,id)||defaultCycle(workspaceTheme);
 changed();themeDraft=structuredClone(themePresets[0]);paintThemeSelectors();paintThemeDraft();paintPages();requestRender();$("#theme-save-status").textContent="Theme deleted from draft; references reset. Save workspace.";
}
async function importTheme(){
 const file=$("#theme-import").files[0];if(!file)return;
 if(file.size>4096){$("#theme-import").value="";return announce("Theme file exceeds 4 KiB.");}
 try{const incoming=await upload("/api/theme-import",file);themeDraft={...incoming,id:freshThemeId(),name:uniqueThemeName(incoming.name)};paintThemeDraft();announce("Imported as a new custom draft.");}
 catch(e){announce(e.message);}finally{$("#theme-import").value="";}
}
function exportTheme(){
 try{const data=themeFile(themeDraft);const url=URL.createObjectURL(new Blob([data],{type:"application/json"}));const a=document.createElement("a");a.href=url;a.download=`paperdesk-${themeDraft.id}.json`;a.click();setTimeout(()=>URL.revokeObjectURL(url),2000);}catch(e){announce(e.message);}
}
async function saveWorkspace() {
  if (saving || !workspace || restoreDialog.open) return;
  const doc={...workspace,scenes:structuredClone(scenes),rotation:structuredClone(config.rotation),themeDefault:workspaceTheme,themeSchedule:structuredClone(themeSchedule),themes:structuredClone(customThemes),photoCuration:structuredClone(photoCuration)};
  saving=true;setSaveStatus("saving","Saving…"); $("#save-workspace").disabled=true;$("#theme-workspace-save").disabled=true;paintSetupBackup();
  try {
    const response=await fetch("/api/workspace",{method:"PUT",headers:{"Content-Type":"application/json"},body:JSON.stringify(doc)});
    const result=await response.json(); if (!response.ok) throw new Error(result.error);
    workspace=result;
    $("#setup-open").textContent="Device lab";
    dirty=JSON.stringify(scenes)!==JSON.stringify(doc.scenes)||JSON.stringify(config.rotation)!==JSON.stringify(doc.rotation)||workspaceTheme!==doc.themeDefault||JSON.stringify(themeSchedule)!==JSON.stringify(doc.themeSchedule)||JSON.stringify(customThemes)!==JSON.stringify(doc.themes)||JSON.stringify(photoCuration)!==JSON.stringify(doc.photoCuration);
    setSaveStatus(dirty?"dirty":"saved",dirty?"Unsaved changes":"Saved locally");$("#theme-save-status").textContent=dirty?"Unsaved changes":"Workspace and themes saved locally";
  } catch(error) { setSaveStatus("failed","Save failed");$("#theme-save-status").textContent="Save failed";announce(error.message); }
  finally {saving=false;$("#save-workspace").disabled=false;$("#theme-workspace-save").disabled=false;paintSetupBackup();}
}
function addPage(kind) {
  if (scenes.length>=8) { announce("A workspace supports up to eight pages."); return; }
  let n=1; while(scenes.some(s=>s.id===`${kind}-${n}`)) n++;
  const id=`${kind}-${n}`; const titles={agenda:"New dashboard",gallery:"New gallery",weather:"The week ahead",ambient:"Quiet horizon",generative:"Edition of the day",seasonal:"Seasonal Art",astronomy:"Tonight’s sky",museum:"Personal museum",custom:"A deliberate day"}; const page={id,kind,title:titles[kind],accent:"#39769B",widgets:kind==="agenda"?["agenda","calendar","gallery"]:[kind]};
 if(kind==="seasonal"){page.seasonalMode="auto";page.artFrame=defaultArtFrame();}if(kind==="custom")page.composition=compositionPreset();if(kind==="weather")page.weatherUnit="F";if(kind==="ambient")page.artStyle="horizon";if(kind==="generative")page.artStyle="geometry";if(kind==="museum"){page.museumWork="daily";page.museumCaption=true;page.museumContext=true;}if(kind==="astronomy")page.skyView="tonight";
  if (kind==="agenda") page.template="classic";
  scenes.push(page); config.rotation.pageIds.push(id); changed(); $("#scene-add").open=false;setInspectorTab("content"); selectPage(id);focusScene(id,true);
}
function removePage() {
  if (scenes.length<=1) {announce("Keep at least one page.");return;}
  photoStates.delete(activeId); scenes=scenes.filter(s=>s.id!==activeId); config.rotation.pageIds=config.rotation.pageIds.filter(id=>id!==activeId); if(config.rotation.adaptive)config.rotation.adaptive=afterPageRemoved(config.rotation.adaptive,config.rotation.pageIds); changed(); selectPage(config.rotation.pageIds[0]);
}
function movePage(direction) {
  const ids=config.rotation.pageIds; const index=ids.indexOf(activeId), next=index+direction;
  if(next<0||next>=ids.length)return;
  [ids[index],ids[next]]=[ids[next],ids[index]]; markSettingsChanged(); paintPages(); restartRotation();
}
window.addEventListener("beforeunload",event=>{if(dirty){event.preventDefault();event.returnValue="";}});


function announce(message) {
  toast.textContent = message;
  toast.classList.add("visible");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => toast.classList.remove("visible"), 2400);
}

function activeScene() {
  return scenes.find((scene) => scene.id === activeId);
}

let inspectorTab="content";
function setInspectorTab(name,focus=false){
 if(!inspectorTabs.includes(name))return;
 const changedTab=inspectorTab!==name;inspectorTab=name;
 for(const tab of inspectorTabs){
  const active=tab===name,button=$("#tab-"+tab);
  button.setAttribute("aria-selected",String(active));button.tabIndex=active?0:-1;
  $("#panel-"+tab).hidden=!active;
 }
 if(changedTab)document.querySelector(".inspector-scroll").scrollTop=0;
 if(focus)$("#tab-"+name).focus();
}
for(const tab of inspectorTabs){
 const button=$("#tab-"+tab);
 button.addEventListener("click",()=>setInspectorTab(tab));
 button.addEventListener("keydown",e=>{const target=tabForKey(tab,e.key);if(target){e.preventDefault();setInspectorTab(target,true);}});
}
function focusScene(id,show=false){
 const button=[...pageList.children].find(button=>button.dataset.sceneId===id);if(!button)return;
 button.focus({preventScroll:true});if(show)button.scrollIntoView({block:"nearest",inline:"nearest"});
}
pageList.addEventListener("keydown",e=>{
 const current=e.target.closest("[data-scene-id]")?.dataset.sceneId;if(!workspace||!current)return;
 const id=sceneForKey(config.rotation.pageIds,current,e.key);if(id){e.preventDefault();focusScene(id,true);}
});
window.addEventListener("keydown",e=>{if(workspace&&saveShortcut(e)){e.preventDefault();saveWorkspace();}});
function syncInspectorHeader(scene){
 $("#inspector-scene-title").textContent=scene.title.trim()||"Untitled scene";
 $("#inspector-scene-type").textContent=sceneTypes[scene.kind]||"Scene";
 $("#agenda-layout").hidden=scene.kind!=="agenda";
}
function paintPages() {
  const focused=pageList.contains(document.activeElement)?document.activeElement.closest("[data-scene-id]")?.dataset.sceneId:null;
  pageList.replaceChildren();
  $("#page-count").textContent = String(scenes.length).padStart(2,"0");
  for (const id of config.rotation.pageIds) {
    const scene=scenes.find(s=>s.id===id);
    const button = document.createElement("button");
    button.type = "button";
    button.className = "page-card";button.dataset.sceneId=scene.id;
    button.setAttribute("aria-current", scene.id === activeId ? "page" : "false");
    button.setAttribute("aria-label", `Edit ${scene.title}`);
    const thumb = document.createElement("span");
    thumb.className = `page-thumb ${["gallery","ambient","generative","seasonal","museum"].includes(scene.kind) ? "gallery" : ""}`;
    thumb.dataset.ink=(activeTheme(scene)?.accent||scene.accent).toUpperCase();
    const copy = document.createElement("span");
    const cardTitle = document.createElement("span");
    cardTitle.className = "page-card-title";
    cardTitle.textContent = scene.title;
    const cardMeta = document.createElement("span");
    cardMeta.className = "page-card-meta";
    cardMeta.textContent = sceneTypes[scene.kind];
    copy.append(cardTitle, cardMeta);
    const arrow = document.createElement("span");
    arrow.className = "page-arrow";
    arrow.setAttribute("aria-hidden", "true");
    arrow.textContent = "›";
    button.append(thumb, copy, arrow);
    button.addEventListener("click", () => selectPage(scene.id));
    pageList.append(button);
  }
  const index=config.rotation.pageIds.indexOf(activeId);
  $("#move-page-up").disabled=index<=0;$("#move-page-down").disabled=index<0||index>=config.rotation.pageIds.length-1;
  $("#delete-page").disabled=scenes.length<=1;
  for(const button of $("#scene-add").querySelectorAll("button"))button.disabled=scenes.length>=8;
  if(focused)focusScene(focused);
}

function paintSwatches(scene) {
  swatches.replaceChildren();
  for (const ink of config.device.palette) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "swatch";
    button.dataset.ink = ink.hex.toUpperCase();
    button.setAttribute("aria-label", `${ink.name} accent`);
    button.setAttribute("aria-pressed", String(scene.accent.toUpperCase() === ink.hex.toUpperCase()));
    button.disabled = ink.name === "Black" || ink.name === "White";
    if (button.disabled) button.title = `${ink.name} is reserved for text and paper`;
    button.addEventListener("click", () => {
      const current = activeScene();
      current.accent = ink.hex;
      changed();
      paintSwatches(current);
      paintPages();
      requestRender();
    });
    swatches.append(button);
  }
}

const customSelections=new Map();
function customSelected(scene){return scene.composition?.find(w=>w.id===customSelections.get(scene.id))||scene.composition?.[0];}
function updateCustom(scene,items,message){
 if(!validComposition(items)){announce("Cards must fit the grid without overlapping and contain valid text.");return false;}
 scene.composition=items;changed();paintWidgetStudio(scene);requestRender();
 if(message)$("#custom-status").textContent=message;
 return true;
}
function paintWidgetStudio(scene){
 const panel=$("#widget-studio");panel.hidden=scene.kind!=="custom";if(panel.hidden)return;
 const grid=$("#custom-grid"),items=scene.composition||[],selected=customSelected(scene);
 grid.replaceChildren();
 for(let y=0;y<2;y++)for(let x=0;x<4;x++){
  if(items.some(w=>x>=w.x&&x<w.x+w.w&&y>=w.y&&y<w.y+w.h))continue;
  const cell=document.createElement("button");cell.type="button";cell.className="custom-empty";cell.dataset.x=x;cell.dataset.y=y;cell.textContent="+";cell.setAttribute("aria-label",`Empty column ${x+1}, row ${y+1}; move selected card here`);
  const move=(id)=>{const item=items.find(w=>w.id===id);if(!item)return;const next=moveWidget(items,id,x,y,item.w,item.h);if(next)updateCustom(scene,next,"Card moved.");else announce("That card cannot fit here.");};
  cell.addEventListener("click",()=>selected&&move(selected.id));cell.addEventListener("dragover",event=>event.preventDefault());
  cell.addEventListener("drop",event=>{event.preventDefault();move(event.dataTransfer.getData("text/plain"));});grid.append(cell);
 }
 for(const item of items){
  const b=document.createElement("button");b.type="button";b.className="custom-card";b.dataset.x=item.x;b.dataset.y=item.y;b.dataset.w=item.w;b.dataset.h=item.h;
  b.draggable=true;b.setAttribute("aria-pressed",String(selected?.id===item.id));
  const kind=document.createElement("small");kind.textContent=item.kind;const title=document.createElement("strong");title.textContent=item.title;b.append(kind,title);
  b.addEventListener("click",()=>{customSelections.set(scene.id,item.id);paintWidgetStudio(scene);});
  b.addEventListener("dragstart",event=>event.dataTransfer.setData("text/plain",item.id));grid.append(b);
 }
 $("#custom-properties").hidden=!selected;$("#custom-add").disabled=items.length>=8;
 if(!selected)return;
 $("#custom-title").value=selected.title;$("#custom-body").value=selected.body||"";$("#custom-font").value=selected.font;
 const manual=["text","metric"].includes(selected.kind);$("#custom-body").hidden=!manual;$("#custom-body-label").hidden=!manual;
 $("#custom-body").maxLength=selected.kind==="metric"?16:120;
 $("#custom-x").value=selected.x+1;$("#custom-y").value=selected.y+1;$("#custom-w").value=selected.w;$("#custom-h").value=selected.h;
 $("#custom-remove").disabled=items.length<=1;
}
function editSelectedCustom(key,value){const scene=activeScene();if(scene?.kind!=="custom")return;const selected=customSelected(scene);if(!selected)return;
 const items=scene.composition.map(w=>w.id===selected.id?{...w,[key]:value}:w);
 if(!updateCustom(scene,items))paintWidgetStudio(scene);
}
function duplicateCustom(){const scene=activeScene();if(scene?.kind!=="custom"||scenes.length>=8)return announce("A workspace supports up to eight pages.");
 let n=1;while(scenes.some(s=>s.id===`custom-${n}`))n++;
 const copy=structuredClone(scene);copy.id=`custom-${n}`;copy.title=Array.from(copy.title).slice(0,42).join("")+" copy";scenes.push(copy);config.rotation.pageIds.push(copy.id);changed();selectPage(copy.id);}
async function importCustomFile(file){if(!file||file.size>8192)return announce("Composition file must be at most 8 KiB.");const id=activeId;
 try{const items=compositionFile(await file.text());if(id!==activeId||activeScene()?.kind!=="custom")return;if(confirm("Replace current composition with the imported layout?"))updateCustom(activeScene(),items,"Imported layout staged; save workspace.");}
 catch(error){announce(error.message);}finally{$("#custom-import").value="";}}
function exportCustomFile(){const s=activeScene();if(s?.kind!=="custom")return;const blob=new Blob([JSON.stringify({version:1,widgets:s.composition},null,2)],{type:"application/json"});
 const url=URL.createObjectURL(blob),link=document.createElement("a");link.href=url;link.download="paperdesk-composition.json";link.click();setTimeout(()=>URL.revokeObjectURL(url),1000);}
function paintWidgets(scene) {
  widgetList.replaceChildren();
  if(scene.kind!=="agenda" && scene.kind!=="gallery"){widgetList.textContent="Full-page design";return;}
  const labels = [
    ["agenda", "Agenda"],
    ["calendar", "Calendar"],
    ["gallery", "Gallery"],
  ];
  for (const [id, label] of labels) {
    const wrapper = document.createElement("label");
    wrapper.className = "widget-option";
    const input = document.createElement("input");
    input.type = "checkbox";
    input.checked = scene.widgets.includes(id);
    input.disabled = scene.kind === "gallery";
    if (input.disabled) wrapper.classList.add("disabled");
    input.setAttribute("aria-label", `${label} widget`);
    input.addEventListener("change", () => {
      const selected = activeScene();
      const next = new Set(selected.widgets);
      if (input.checked) next.add(id);
      else next.delete(id);
      if (next.size === 0) {
        input.checked = true;
        announce("Keep at least one widget on the page.");
        return;
      }
      selected.widgets = [...next];
      changed(); paintLayout(selected);
      paintPages();
      requestRender();
    });
    const text = document.createElement("span");
    text.textContent = label;
    wrapper.append(input, text);
    widgetList.append(wrapper);
  }
}

function selectPage(id, reset = true) {
  if (!scenes.some((scene) => scene.id === id)) return;
  const different=activeId!==id;activeId = id;
  if(reset&&different)document.querySelector(".inspector-scroll").scrollTop=0;
  syncPhoto();
  syncEditor();
  requestRender();
  if(reset) restartRotation();
}

function syncEditor() {
  const scene = activeScene();
  if (!scene) return;
  titleInput.value = scene.title;syncInspectorHeader(scene);
 $("#show-header").checked=!!scene.showHeader;$("#show-footer").checked=!!scene.showFooter;
  $("#preview-title").textContent = scene.title;
  paintPages();
  paintSwatches(scene);
  paintThemeSelectors(scene);
  paintWidgets(scene);
  paintLayout(scene);
  paintContent(scene);
  paintArtFrame(scene);
  paintWidgetStudio(scene);
  paintAdaptive();
}

function paintArtFrame(scene){
 const panel=$("#gallery-design");panel.hidden=!isArtFrameKind(scene.kind);if(panel.hidden)return;
 const frame=scene.artFrame||defaultArtFrame(), sample=scene.kind==="gallery"&&!scene.photoIds?.length;
 $("#art-frame-enabled").checked=!!scene.artFrame;$("#art-frame-settings").hidden=!scene.artFrame;
 $("#art-fullscreen").disabled=sample;$("#art-mat").value=frame.mat;$("#art-mat-value").value=frame.mat;
 $("#art-border").value=frame.border;$("#art-theme-inks").checked=!!frame.themeInks;
 for(const [id,key] of [["art-mat-ink","matInk"],["art-border-ink","borderInk"]]){
  const input=$("#"+id);input.replaceChildren();for(const ink of config.device.palette)themeOption(input,ink.hex,ink.name);const theme=frame.themeInks?activeTheme(scene):null;const ink=theme?(key==="matInk"?theme.background:theme.text):frame[key];input.value=ink.toUpperCase();input.disabled=!!frame.themeInks;
 }
 $("#art-frame-fit").value=frame.fit;$("#art-frame-fit").disabled=["gallery","museum","seasonal"].includes(scene.kind);
 $("#art-frame-note").textContent=sample?"Import and select photos to frame them; sample postcards retain their original layout.":["museum","seasonal"].includes(scene.kind)?"Museum framing preserves the entire artwork; aspect ratios may leave a mat. Captions remain optional.":scene.kind==="gallery"?"Photo fit and dithering are controlled under gallery settings. Source photo stays unchanged.":"Artwork inks stay exact; the surround may follow the theme or stay fixed. Cover may crop the composition.";
}
let artMatTimer;
$("#art-frame-enabled").addEventListener("change",e=>{
 const scene=activeScene();if(!scene||!isArtFrameKind(scene.kind))return;
 if(e.target.checked)scene.artFrame=defaultArtFrame();else delete scene.artFrame;
 changed();paintArtFrame(scene);requestRender();
});
$("#art-fullscreen").addEventListener("click",()=>{
 const scene=activeScene();if(!scene||!isArtFrameKind(scene.kind))return;
 scene.artFrame=defaultArtFrame();delete scene.showHeader;delete scene.showFooter;
 if(scene.kind==="gallery"){scene.photoFit="cover";}
 else if(["museum","seasonal"].includes(scene.kind)){scene.museumCaption=false;if(scene.kind==="museum")scene.museumContext=false;}
 else scene.artFrame.fit="cover";
 changed();syncEditor();requestRender();
});
$("#art-theme-inks").addEventListener("change",e=>{
 const scene=activeScene();if(!scene?.artFrame)return;
 scene.artFrame.themeInks=e.target.checked;changed();paintArtFrame(scene);requestRender();
});
for(const [id,key,number] of [["art-border","border",true],["art-mat-ink","matInk"],["art-border-ink","borderInk"],["art-frame-fit","fit"]]){
 $("#"+id).addEventListener("change",e=>{
  const scene=activeScene();if(!scene?.artFrame)return;
  scene.artFrame[key]=number?Number(e.target.value):e.target.value;changed();requestRender();
 });
}
$("#art-mat").addEventListener("input",e=>{
 const scene=activeScene();if(!scene?.artFrame)return;
 scene.artFrame.mat=Number(e.target.value);$("#art-mat-value").value=scene.artFrame.mat;
 changed();++renderVersion;clearTimeout(artMatTimer);artMatTimer=setTimeout(()=>{if(activeId===scene.id)requestRender();},120);
});
let weekRun=null,weekURLs=[];
function resetWeek(){if(weekRun)weekRun.abort();weekRun=null;for(const url of weekURLs)URL.revokeObjectURL(url);weekURLs=[];$("#week-grid").replaceChildren();}
function paintWeekControls(){
 const choice=$("#week-anchor").value;$("#week-anchor").replaceChildren();
 for(const id of config.rotation.pageIds){const page=scenes.find(s=>s.id===id);if(page)themeOption($("#week-anchor"),id,page.title);}
 $("#week-anchor").value=config.rotation.pageIds.includes(choice)?choice:activeId;
 const adaptive=config.rotation.adaptive;
 $("#week-zone").disabled=!!adaptive;if(adaptive)$("#week-zone").value=adaptive.zone;
}
async function buildWeek(){
 if(!workspace)return;resetWeek();paintWeekControls();const run=new AbortController();weekRun=run;
 const status=$("#week-status"),grid=$("#week-grid");status.textContent="Building schedule and native thumbnails…";
 try{
  const data={rotation:structuredClone(config.rotation),startDate:$("#week-start").value,zone:$("#week-zone").value.trim(),anchorPage:$("#week-anchor").value,minutes:weekMinutes([1,2,3].map(i=>$("#week-time-"+i).value))};
  const draft=new Map(scenes.map(s=>[s.id,renderThemePayload(structuredClone(s))]));
  const response=await fetch("/api/week-preview",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(data),signal:run.signal});
  const plan=await response.json();if(run.signal.aborted)return;if(!response.ok)throw Error(plan.error||"Week preview unavailable.");
  const cells=new Map();
  for(const day of plan.days){
   const column=document.createElement("article");column.className="week-day";
   const heading=document.createElement("h3");heading.textContent=day.date;column.append(heading);
   for(const slot of day.slots){
    const cell=document.createElement("div");cell.className="week-slot";
    const stamp=document.createElement("small");stamp.textContent=slot.time+(slot.repeated?" · first occurrence":"");cell.append(stamp);
    const label=document.createElement("strong");label.textContent=draft.get(slot.pageId)?.scene.title||"No sample";cell.append(label);
    const reason=document.createElement("small");reason.textContent=slot.reason;
    if(slot.pageId){const img=document.createElement("img");img.alt=label.textContent+" · current representative preview";cell.append(img);if(!cells.has(slot.pageId))cells.set(slot.pageId,[]);cells.get(slot.pageId).push(img);}
    cell.append(reason);column.append(cell);
   }grid.append(column);
  }
  let failed=0;
  for(const [id,images] of cells){
   const result=await fetch("/api/render-content",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({...draft.get(id),photoIndex:0}),signal:run.signal});
   if(!result.ok){failed++;for(const img of images)img.replaceWith(Object.assign(document.createElement("small"),{textContent:"Preview unavailable"}));continue;}
   const blob=await result.blob();if(run.signal.aborted)return;
   const url=URL.createObjectURL(blob);weekURLs.push(url);for(const img of images)img.src=url;
  }
  if(!run.signal.aborted)status.textContent=plan.zone+(plan.zoneFallback?" · office timezone unavailable; UTC used":"")+" · "+(plan.adaptive?"Adaptive cadence":"Interval schedule")+" · "+(failed?failed+" preview(s) unavailable":"Representative current page visuals")+(data.rotation.enabled?"":" · rotation currently paused; hypothetical board");
 }catch(error){if(!run.signal.aborted)status.textContent=error.message;}
}
$("#week-open").addEventListener("click",()=>{
 if(!workspace)return;$("#week-panel").hidden=false;revealPanel($("#week-panel"));$("#week-start").value=weekMonday();$("#week-zone").value=library.office.configured?"office":"UTC";paintWeekControls();buildWeek();
});
$("#week-close").addEventListener("click",()=>{resetWeek();$("#week-panel").hidden=true;$("#week-open").focus({preventScroll:true});});
$("#week-build").addEventListener("click",buildWeek);

const focusDialog=$("#focus-preview"),focusFrame=$("#focus-frame"),focusFeedback=$("#focus-feedback");
$("#download").disabled=true;
function syncFocusPreview(){
 if(!focusDialog.open)return;
 const scene=activeScene();$("#focus-title").textContent=scene?.title.trim()||"Scene preview";
 if(frameReady&&imageURL&&frame.complete){
  focusFrame.alt=frame.alt;
  if(focusFrame.getAttribute("src")!==imageURL)focusFrame.src=imageURL;
  focusFrame.hidden=false;focusFeedback.hidden=true;
 }else{
  focusFrame.hidden=true;focusFrame.removeAttribute("src");focusFeedback.hidden=false;
  focusFeedback.textContent=$("#preview-feedback").textContent||"Preparing native preview…";
 }
}
function setRenderState(state,label){
 $("#render-state").dataset.state=state;$("#render-state-text").textContent=label;
 $("#download").disabled=state!=="ready";syncFocusPreview();
}
$("#focus-open").addEventListener("click",()=>{
 if(!workspace)return;
 if(typeof focusDialog.showModal!=="function"){announce("Presentation mode requires a browser with local dialog support.");return;}
 if(!focusDialog.open){focusDialog.showModal();syncFocusPreview();}
});
$("#focus-close").addEventListener("click",()=>focusDialog.close());
focusDialog.addEventListener("close",()=>{focusFrame.removeAttribute("src");focusFrame.hidden=true;$("#focus-open").focus({preventScroll:true});});
function revealPanel(panel){panel.focus({preventScroll:true});panel.scrollIntoView({behavior:matchMedia("(prefers-reduced-motion: reduce)").matches?"auto":"smooth",block:"nearest"});}
async function requestRender() {
  const version = ++renderVersion;
  if(!simPanel.hidden)invalidateSetupPreview();
  frameReady=false;
  $("#preview-feedback").textContent="Rendering local preview…";setRenderState("rendering","Rendering");
  const scene = structuredClone(activeScene());
  agendaRefreshKey=customCalendarKey(scene,library.calendar);
  weatherRefreshKey=customWeatherKey(scene,library.weather);
  dailyRefreshKey=activeDailyKey(scene);
  if (!scene || scene.title.trim() === "") {
    $("#preview-feedback").textContent="Add a page title to render this frame.";setRenderState("error","Title needed");
    return;
  }
  try {
    const response = await fetch("/api/render-content", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({...renderThemePayload(scene),photoIndex:scene.photoIds?.length?photoIndex:0}),
    });
    if (!response.ok) {
      const problem = await response.json();
      throw new Error(problem.error || "The preview could not be rendered.");
    }
    const svg = await response.blob();
    if (version !== renderVersion) return;
    frameType=svg.type;
    const nextURL = URL.createObjectURL(svg);
    const previousURL = imageURL;
    imageURL = nextURL;
    frame.onload = () => {
      if (previousURL) URL.revokeObjectURL(previousURL);
      if(version===renderVersion) {frameReady=true;$("#preview-feedback").textContent="";setRenderState("ready","Ready");}
    };
    frame.onerror = () => {if(version!==renderVersion)return;frameReady=false;$("#preview-feedback").textContent="Preview image could not be opened.";setRenderState("error","Preview unavailable");announce("The preview image could not be opened.");};
    frame.src = nextURL;
    frame.alt = `${scene.title}, an 800 by 480 E1002 six-color preview`;
    $("#preview-title").textContent = scene.title;
    $("#refresh-fact").textContent = `Seeed documents about 25–30 seconds typical; cold first refreshes can take much longer.`;
  } catch (error) {
    if (version === renderVersion) {$("#preview-feedback").textContent=`Preview unavailable · ${error.message}`;frame.removeAttribute("src");if(imageURL)URL.revokeObjectURL(imageURL);imageURL="";setRenderState("error","Unavailable");announce(error.message);}
  }
}

function parseHex(hex) {
  const value = hex.replace("#", "");
  return [0, 2, 4].map((offset) => Number.parseInt(value.slice(offset, offset + 2), 16));
}

function quantizerPalette() {
  return config.device.palette.map((ink) => ({ ...ink, rgb: parseHex(ink.hex) }));
}

async function downloadFrame() {
  if (!imageURL || !frameReady || !frame.complete) {
    announce("Wait for the preview frame to finish rendering.");
    return;
  }
  try {
    const pageId=activeId;
    if(frameType==="image/png"){const link=document.createElement("a");link.href=imageURL;link.download=`paperdesk-${pageId}-800x480.png`;link.click();announce("Downloaded an exact-size, six-color PNG.");return;}
    const source = new Image();
    source.src = imageURL;
    await source.decode();
    const canvas = document.createElement("canvas");
    canvas.width = WIDTH;
    canvas.height = HEIGHT;
    const context = canvas.getContext("2d", { willReadFrequently: true });
    context.drawImage(source, 0, 0, WIDTH, HEIGHT);
    const pixels = context.getImageData(0, 0, WIDTH, HEIGHT);
    pixels.data.set(quantizeRGBA(pixels.data, WIDTH, HEIGHT, quantizerPalette()));
    context.putImageData(pixels, 0, 0);
    const blob = await new Promise((resolve, reject) => canvas.toBlob((result) => result ? resolve(result) : reject(new Error("PNG export failed.")), "image/png"));
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = `paperdesk-${pageId}-800x480.png`;
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 1500);
    announce("Downloaded an exact-size, six-color PNG.");
  } catch (error) {
    announce(error.message);
  }
}

let setupCheckPending = false, setupStep=0;
let restorePending=null, restorePreviewBusy=false, restoreSending=false, restoreMustReload=false, priorConfigJSON="";
function paintCompatibility(){
  if(!config)return;
  const values={};
  for(const key of ["model","panel","inks","flash","psram"])values[key]=$("#setup-"+key).value;
  const report=deviceCompatibility(values,config.device);
  const list=$("#setup-compatibility");list.replaceChildren();
  const labels={model:"Model",panel:"Panel",inks:"Native colors",flash:"Flash MiB",psram:"PSRAM MiB"};
  for(const row of report.rows){
    const item=document.createElement("li");
    item.textContent=`${labels[row.key]} · expected ${row.expected} · ${row.state==="match"?"reported match":row.state==="mismatch"?"reported mismatch":"unverified"}`;
    list.append(item);
  }
  $("#setup-compat-status").textContent=compatibilityMessage(report.state);
}
function paintSetupWizard(){
  $("#setup-step-label").textContent=`Step ${setupStep+1} of ${setupSteps.length} · ${setupSteps[setupStep]}`;
  $("#setup-progress").value=setupStep+1;
  for(const section of document.querySelectorAll("[data-setup-step]"))section.hidden=Number(section.dataset.setupStep)!==setupStep;
  $("#setup-back").disabled=setupStep===0;
  $("#setup-next").textContent=setupStep===setupSteps.length-1?"Done":"Next";
  paintCompatibility();paintSetupBackup();
}
function paintSetupBackup(){
  const state=setupBackupState(workspace,dirty,saving);
  const button=$("#setup-backup"),note=$("#setup-backup-status");
  if(!button||!note)return;
  button.textContent=state.label;button.disabled=state.disabled;note.textContent=state.message;
}
function closeSetupWizard(){simPanel.hidden=true;$("#setup-open").focus({preventScroll:true});}
function invalidateSetupPreview(){
  $("#sim-steps").replaceChildren();
  $("#setup-preview-status").textContent="Preview changed. Check the current scene again.";
}
async function runSetupSimulator() {
  const scene = activeScene();
  if (!workspace || !scene) return announce(startupFailureMessage);
  const wasHidden=simPanel.hidden;
  simPanel.hidden=false;
  paintSetupWizard();paintVirtual();
  if(wasHidden&&!$("#page-editor").hidden)revealPanel(simPanel);
  if (setupCheckPending) return;
  setupCheckPending = true;
  $("#sim-steps").replaceChildren();$("#setup-preview-status").textContent="Checking local scene…";
  $("#setup-recheck").disabled=true;
  const checked = {sceneId:activeId,version:renderVersion};
  let status;
  try {
    const response = await fetch("/api/setup-simulation", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ sceneId:checked.sceneId,...renderThemePayload(structuredClone(scene)),photoIndex:scene.photoIds?.length?photoIndex:0}),
    });
    status = response.status;
    if (!response.ok) throw new Error("setup check failed");
    const result = await response.json();
    if (!setupResultCurrent(checked,{sceneId:activeId,version:renderVersion},result)) {
      if (checked.sceneId!==activeId || checked.version!==renderVersion) return invalidateSetupPreview();
      throw new Error("invalid setup response");
    }
    const list = $("#sim-steps");
    list.replaceChildren();
    for (const step of result.steps) {
      const item = document.createElement("li");
      item.textContent = step;
      list.append(item);
    }
    $("#setup-preview-status").textContent="Local scene validated. Physical device remains unchecked.";
  } catch (_error) {
    $("#setup-preview-status").textContent=setupFailureMessage(status);
    // Keep the wizard available for recovery and other setup steps even
    // when the selected scene cannot be rendered.
  } finally {setupCheckPending = false;$("#setup-recheck").disabled=false;}
}
function downloadConfig(blob,name){
  const url=URL.createObjectURL(blob),link=document.createElement("a");
  link.href=url;link.download=name;link.click();setTimeout(()=>URL.revokeObjectURL(url),2000);
}
async function exportConfig(){
  if(!workspace||saving)return;
  try{
    const response=await fetch("/api/workspace/backup",{cache:"no-store"});
    if(!response.ok)throw new Error("backup unavailable");
    const blob=await response.blob(),snapshot=JSON.parse(await blob.text());
    if(!Number.isSafeInteger(snapshot.revision)||snapshot.revision<0)throw new Error("invalid backup revision");
    downloadConfig(blob,"paperdesk-workspace.json");
    $("#setup-backup-status").textContent=setupBackupDownloadedMessage(snapshot.revision,dirty,workspace?.revision);
  }catch{$("#setup-backup-status").textContent="Could not download the workspace backup. Keep the host running and try again.";}
}
function renderRestoreSummary(target,summary){
  target.replaceChildren();
  const add=text=>{const li=document.createElement("li");li.textContent=text;target.append(li);};
  for(const page of summary.pages)add(`${page.title} · ${page.kind}`);
  add(`Theme: ${summary.themeDefault}; ${summary.customThemes} custom`);
  add(`Rotation: ${summary.rotationEnabled?"enabled":"off"} · ${summary.intervalMinutes} min${summary.adaptive?" · adaptive":""}`);
  add(`Day/night: ${summary.dayNight?"enabled":"off"}`);
  add(`${summary.photoReferences} photo references · ${summary.calendarPages} calendar pages`);
}
function paintRestoreConfirm(){
  $("#restore-confirm").disabled=!canConfirmRestore({receipt:restorePending?.preview.receipt,confirmed:$("#restore-ack").checked,dirty,saving,restoring:restoreSending||restoreMustReload,previewPending:restorePreviewBusy});
}
async function renderReplacementFrame(pending){
  const canvas=$("#restore-frame");
  canvas.hidden=true;$("#restore-frame-status").textContent="Rendering local replacement preview…";
  try{
    const payload=restorePreviewRequest(pending.preview.incoming,themePresets,originalTheme);
    const response=await fetch("/api/render-content",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(payload)});
    if(!response.ok)throw new Error("preview unavailable");
    const blob=await response.blob(),url=URL.createObjectURL(blob);
    try{
      const img=new Image();img.src=url;await img.decode();
      if(restorePending!==pending||!restoreDialog.open)return;
      if(img.naturalWidth!==WIDTH||img.naturalHeight!==HEIGHT)throw new Error("bad frame");
      const ctx=canvas.getContext("2d",{willReadFrequently:true});
      ctx.clearRect(0,0,WIDTH,HEIGHT);ctx.drawImage(img,0,0,WIDTH,HEIGHT);
      const pixels=ctx.getImageData(0,0,WIDTH,HEIGHT);pixels.data.set(quantizeRGBA(pixels.data,WIDTH,HEIGHT,quantizerPalette()));ctx.putImageData(pixels,0,0);
      canvas.hidden=false;$("#restore-frame-status").textContent="800 × 480 · exact six-ink preview. Uses currently available local imports and the replacement day/default palette.";
    } finally {URL.revokeObjectURL(url);}
  }catch{
    if(restorePending===pending&&restoreDialog.open)$("#restore-frame-status").textContent="Image preview unavailable. The configuration comparison is valid, but imported content may be missing. Restore only if you understand this limitation.";
  }finally{
    if(restorePending===pending){restorePreviewBusy=false;paintRestoreConfirm();}
  }
}
async function previewConfigRestore(file){
  const note=$("#setup-backup-status");
  if(!file)return;
  if(!canPreviewRestore({fileSize:file.size,dirty,saving,restoring:restoreSending||restorePreviewBusy||restoreDialog.open})){
    note.textContent=dirty||saving?"Save your edits before restoring a backup.":`Select a valid workspace JSON file from 1 to ${maxBackupBytes/1024} KiB.`;
    return;
  }
  if(typeof restoreDialog.showModal!=="function"){note.textContent="This browser does not support the restore review dialog.";return;}
  restorePreviewBusy=true;note.textContent="Validating backup locally…";
  const baseRevision=workspace.revision;
  try{
    const raw=await file.arrayBuffer();
    const response=await fetch("/api/workspace/restore-preview",{method:"POST",headers:{"Content-Type":"application/json"},body:raw});
    if(!response.ok)throw new Error("backup not valid");
    const preview=await response.json();
    if(dirty||saving||workspace.revision!==baseRevision||simPanel.hidden||$("#page-editor").hidden){note.textContent="The editor changed while checking the backup. Open Device lab and preview the file again.";restorePreviewBusy=false;return;}
    if(!preview.incoming||!preview.current||!preview.replacement||!/^[a-f0-9]{48}$/.test(preview.receipt))throw new Error("invalid preview");
    restorePending={raw,preview};priorConfigJSON="";restoreMustReload=false;
    renderRestoreSummary($("#restore-current"),preview.current);renderRestoreSummary($("#restore-replacement"),preview.replacement);
    $("#restore-json").textContent=JSON.stringify(preview.incoming,null,2);
    $("#restore-status").textContent="Review the saved configuration and replacement. No saved settings have changed.";
    $("#restore-review").hidden=false;$("#restore-result").hidden=true;
    $("#restore-ack").checked=false;$("#restore-ack").disabled=false;
    $("#restore-cancel").hidden=false;$("#restore-cancel").disabled=false;
    $("#restore-confirm").hidden=false;$("#restore-reload").hidden=true;
    restoreDialog.showModal();paintRestoreConfirm();
    note.textContent="Backup validated. Replacement requires confirmation.";
    await renderReplacementFrame(restorePending);
  }catch{
    restorePreviewBusy=false;restorePending=null;note.textContent="Backup could not be validated. Choose a supported workspace JSON file; no configuration was replaced.";
  }
}
async function confirmConfigRestore(){
  if(!canConfirmRestore({receipt:restorePending?.preview.receipt,confirmed:$("#restore-ack").checked,dirty,saving,restoring:restoreSending||restoreMustReload,previewPending:restorePreviewBusy}))return;
  const pending=restorePending;
  restoreSending=true;paintRestoreConfirm();$("#restore-cancel").disabled=true;$("#restore-ack").disabled=true;
  $("#restore-status").textContent="Creating private recovery copy and restoring configuration…";
  try{
    const response=await fetch("/api/workspace/restore-confirm",{method:"POST",headers:{"Content-Type":"application/json","X-PaperDesk-Restore-Receipt":pending.preview.receipt,"X-PaperDesk-Restore-Confirm":"restore"},body:pending.raw});
    const result=await response.json();
    if(!response.ok&&response.status===500&&result.applied===false&&result.error==="could not create the pre-restore recovery file; saved workspace was not replaced"){
      $("#restore-status").textContent="Could not create a recovery copy. Saved configuration was not replaced. Check private workspace directory permissions, then cancel and preview again.";
      restorePending=null;$("#restore-cancel").disabled=false;return;
    }
    if(!response.ok&&response.status<500){
      $("#restore-status").textContent=response.status===409?"Saved configuration changed or preview expired. Cancel and preview again.":"Restore was rejected. Cancel and check the backup.";
      restorePending=null;$("#restore-cancel").disabled=false;return;
    }
    // Any successful or ambiguous replacement requires a fresh load so
    // the old browser draft cannot overwrite the restored saved state.
    priorConfigJSON=typeof result.previousJSON==="string"?result.previousJSON:"";
    const recovery=typeof result.recoveryFile==="string"&&/^paperdesk-before-restore-[a-zA-Z0-9]+\.json$/.test(result.recoveryFile)?result.recoveryFile:"";
    finishRestoreDialog(response.ok&&result.applied===true,recovery);
  }catch{finishRestoreDialog(false,"");}
  finally{restoreSending=false;paintRestoreConfirm();}
}
function finishRestoreDialog(success,recovery){
  restoreMustReload=true;restorePending=null;
  $("#restore-status").textContent=success?"Configuration restored. Reload the editor to use the saved workspace.":"Restore could not be fully verified. Reload the saved workspace before continuing; do not repeat blindly.";
  $("#restore-review").hidden=true;$("#restore-result").hidden=false;
  $("#restore-recovery-note").textContent=recovery?`Previous saved configuration: ${recovery} (beside the workspace file). Keep it private; preview it to undo.`:"Check the workspace directory for a pre-restore recovery file if necessary.";
  $("#restore-download-prior").hidden=!priorConfigJSON;
  $("#restore-cancel").hidden=true;$("#restore-confirm").hidden=true;$("#restore-reload").hidden=false;
  $("#restore-reload").focus();
}
$("#setup-back").addEventListener("click",()=>{setupStep=Math.max(0,setupStep-1);paintSetupWizard();});
$("#setup-next").addEventListener("click",()=>{if(setupStep===setupSteps.length-1)return closeSetupWizard();setupStep++;paintSetupWizard();});
for(const key of ["model","panel","inks","flash","psram"])$("#setup-"+key).addEventListener("change",paintCompatibility);
$("#setup-recheck").addEventListener("click",runSetupSimulator);
$("#setup-download").addEventListener("click",downloadFrame);
$("#setup-backup").addEventListener("click",exportConfig);
$("#setup-restore-file").addEventListener("change",e=>{const file=e.target.files[0];e.target.value="";previewConfigRestore(file);});
$("#restore-ack").addEventListener("change",paintRestoreConfirm);
$("#restore-confirm").addEventListener("click",confirmConfigRestore);
$("#restore-cancel").addEventListener("click",()=>{if(!restoreSending&&!restoreMustReload)restoreDialog.close();});
restoreDialog.addEventListener("cancel",e=>{if(restoreSending||restoreMustReload)e.preventDefault();});
restoreDialog.addEventListener("close",()=>{restorePending=null;restorePreviewBusy=false;priorConfigJSON="";$("#restore-json").textContent="";$("#restore-current").replaceChildren();$("#restore-replacement").replaceChildren();$("#restore-frame").hidden=true;$("#setup-restore-file").focus({preventScroll:true});});
$("#restore-download-prior").addEventListener("click",()=>{if(priorConfigJSON)downloadConfig(new Blob([priorConfigJSON],{type:"application/json"}),"paperdesk-before-restore.json");});
$("#restore-reload").addEventListener("click",()=>location.reload());

function virtualTime(seconds) {
 const n=Math.max(0,Math.floor(seconds));return `${Math.floor(n/3600)}h ${String(Math.floor(n%3600/60)).padStart(2,"0")}m ${String(n%60).padStart(2,"0")}s`;
}
function paintVirtual(){
 const d=virtualDevice;
 $("#virtual-state").textContent=d.state;
 $("#virtual-time").textContent=virtualTime(d.now);
 $("#virtual-battery").textContent=`${d.charge.toFixed(1)}%`;
 $("#virtual-battery-meter").value=d.charge;
 $("#virtual-wifi").textContent=d.online?"Connected":"Offline";
 $("#virtual-feed-age").textContent=d.lastFeedPoll===null?"Never this boot":`${virtualTime(d.now-d.lastFeedPoll)} ago`;
 $("#virtual-network").textContent=d.online?"Disconnect Wi-Fi":"Restore Wi-Fi";
 $("#virtual-cooldown").textContent=d.fault?"Fault latched":d.busy?"After completion + 5 min":virtualTime(d.sleepUntil-d.now);
 $("#virtual-count").textContent=`${d.fulls} / ${d.writes}`;
 $("#virtual-pending").textContent=d.pending?.label||"None";
 $("#virtual-stuck").disabled=!!d.busy;
 $("#virtual-stuck").textContent=d.stuck?"Restore normal BUSY":"Simulate BUSY timeout";
 $("#virtual-reboot").disabled=!!d.busy&&!d.fault;
 $("#virtual-offer").disabled=virtualOffering;
 const img=$("#virtual-frame");img.hidden=!d.last;$("#virtual-blank").hidden=!!d.last;
 if(d.last && img.getAttribute("src")!==d.last.url)img.src=d.last.url;
 const retained=new Set([d.host?.url,d.last?.url,d.pending?.url,d.busy?.frame.url]);
 for(const url of virtualURLs)if(!retained.has(url)){URL.revokeObjectURL(url);virtualURLs.delete(url);}
 $("#virtual-panel-label").textContent=d.busy?`Refresh in progress · ${d.busy.frame.label} · showing last confirmed frame`:d.last?`Last verified frame · ${d.last.label}`:"Panel untouched · no last-good frame";
 const log=$("#virtual-log");log.replaceChildren();
 for(const event of d.events){const li=document.createElement("li"),time=document.createElement("time");time.textContent=virtualTime(event.time);li.append(time,document.createTextNode(event.message));log.append(li);}
}
async function offerVirtualFrame(){
 if(virtualOffering||!imageURL||!frameReady||!frame.complete){announce("Wait for the current preview to finish.");return;}
 virtualOffering=true;paintVirtual();
 const version=renderVersion,sourceURL=imageURL,label=activeScene().title;
 try{
   const source=new Image();source.src=sourceURL;await source.decode();
   if(version!==renderVersion)throw new Error("Page changed; offer the latest frame again.");
   const canvas=document.createElement("canvas");canvas.width=WIDTH;canvas.height=HEIGHT;
   const context=canvas.getContext("2d",{willReadFrequently:true});context.drawImage(source,0,0,WIDTH,HEIGHT);
   const pixels=context.getImageData(0,0,WIDTH,HEIGHT);const exact=quantizeRGBA(pixels.data,WIDTH,HEIGHT,quantizerPalette());pixels.data.set(exact);context.putImageData(pixels,0,0);
   const digest=new Uint8Array(await crypto.subtle.digest("SHA-256",exact));
   if(version!==renderVersion)throw new Error("Page changed; offer the latest frame again.");
   const blob=await new Promise((resolve,reject)=>canvas.toBlob(b=>b?resolve(b):reject(new Error("Frame export failed")),"image/png"));
   if(version!==renderVersion)throw new Error("Page changed; offer the latest frame again.");
   const url=URL.createObjectURL(blob);virtualURLs.add(url);
   virtualDevice.offer({id:Array.from(digest,x=>x.toString(16).padStart(2,"0")).join(""),label,url});
 }catch(error){announce(error.message);}
 finally{virtualOffering=false;paintVirtual();}
}
function virtualAction(action){try{action();paintVirtual();}catch(error){announce(error.message);}}

function setActiveIndex(index) {
  const ids = config.rotation.pageIds;
  const next = ids[(index + ids.length) % ids.length];
  selectPage(next);
}

async function start() {
  try {
    const response = await fetch("/api/config", { cache: "no-store" });
    if (!response.ok) throw new Error("Device profile unavailable");
    config = await response.json();
    const saved=await fetch("/api/workspace",{cache:"no-store"});
    if(!saved.ok) throw new Error("Workspace unavailable");
    workspace=await saved.json();photoCuration=normalizeCuration(workspace.photoCuration);
 const themeResponse=await fetch("/api/themes",{cache:"no-store"});if(!themeResponse.ok)throw Error("Theme library unavailable");themePresets=await themeResponse.json();customThemes=structuredClone(workspace.themes||[]);workspaceTheme=workspace.themeDefault||originalTheme;themeSchedule=workspace.themeSchedule?structuredClone(workspace.themeSchedule):null;cycleDraft=structuredClone(themeSchedule||defaultCycle(workspaceTheme));
    try { await loadContent(); } catch(error) { announce(`Local imports unavailable: ${error.message}`); }
    scenes=structuredClone(workspace.scenes); config.rotation=structuredClone(workspace.rotation);
    activeId=config.rotation.pageIds[0];
    if(cycleEnabled())await refreshThemeCycle(false);
    setSaveStatus(workspace.revision?"saved":"dirty",workspace.revision?"Saved locally":"Not saved");
    $("#setup-open").textContent=workspace.revision?"Device lab":"Start setup";
    paintSetupBackup();
    $("#rotation-enabled").checked=config.rotation.enabled;
    setRotationRunning(config.rotation.enabled);
    $("#page-count").textContent = String(scenes.length).padStart(2, "0");
    $("#interval").value = String(config.rotation.intervalMinutes);
    const strip = $("#palette-strip");
    for (const ink of config.device.palette) {
      const chip = document.createElement("span");
      chip.className = "palette-chip";
      chip.dataset.ink = ink.hex.toUpperCase();
      chip.title = ink.name;
      strip.append(chip);
    }
    resetPhoto();
    syncEditor();
    await requestRender();
  } catch (_error) {
    setSaveStatus("failed","Load failed");setRenderState("error","Unavailable");announce(startupFailureMessage);
  }
}

for(const [id,key] of [["show-header","showHeader"],["show-footer","showFooter"]]){
 $("#"+id).addEventListener("change",e=>{if(!workspace)return;const s=activeScene();if(!s)return;if(e.target.checked)s[key]=true;else delete s[key];changed();requestRender();});
}
titleInput.addEventListener("input", () => {
  const scene = activeScene();
  if (!scene) return;
  scene.title = titleInput.value;syncInspectorHeader(scene);
  changed();
  ++renderVersion;
  paintPages();
  clearTimeout(titleInput.renderTimer);
  titleInput.renderTimer = setTimeout(requestRender, 180);
});

$("#download").addEventListener("click", downloadFrame);
$("#setup-open").addEventListener("click", runSetupSimulator);
$("#sim-close").addEventListener("click", closeSetupWizard);
$("#virtual-offer").addEventListener("click",offerVirtualFrame);
$("#virtual-wake").addEventListener("click",()=>virtualAction(()=>virtualDevice.wake()));
$("#virtual-network").addEventListener("click",()=>virtualAction(()=>virtualDevice.wifi(!virtualDevice.online)));
for(const [id,seconds] of [["virtual-30",30],["virtual-300",300],["virtual-day",86400]])$("#"+id).addEventListener("click",()=>virtualAction(()=>virtualDevice.advance(seconds)));
$("#virtual-stuck").addEventListener("click",()=>virtualAction(()=>virtualDevice.toggleStuck()));
$("#virtual-charge").addEventListener("click",()=>virtualAction(()=>virtualDevice.recharge()));
$("#virtual-reboot").addEventListener("click",()=>virtualAction(()=>virtualDevice.reboot()));
$("#advance").addEventListener("click", () => {
  if (!workspace) return;
  const ids = config.rotation.pageIds;
  setActiveIndex((ids.indexOf(activeId) + 1) % ids.length);
});
$("#interval").addEventListener("change", (event) => {
  const interval = Number(event.target.value);
  if (!workspace) return;
  if (!Number.isInteger(interval) || interval < config.rotation.minimumIntervalMinutes || interval > 1440) {
    event.target.value = String(config.rotation.intervalMinutes);
    announce(`Choose a whole number of minutes from ${config.rotation.minimumIntervalMinutes} through 1440.`);
    return;
  }
  config.rotation.intervalMinutes = interval;
  markSettingsChanged(); restartRotation();
  announce(`Rotation model set to every ${interval} minutes. Preview follows the rotation setting.`);
});

$("#save-workspace").addEventListener("click",saveWorkspace);
$("#new-agenda").addEventListener("click",()=>{if(workspace)addPage("agenda");});
$("#new-custom").addEventListener("click",()=>{if(workspace)addPage("custom");});
$("#custom-add").addEventListener("click",()=>{const s=activeScene();if(s?.kind!=="custom")return;const next=newWidget(s.composition,$("#custom-add-kind").value);if(!next)return announce("No free cell; resize or remove a card first.");customSelections.set(s.id,next.at(-1).id);updateCustom(s,next);});
for(const [id,key] of [["custom-title","title"],["custom-body","body"],["custom-font","font"]])$("#"+id).addEventListener("change",e=>editSelectedCustom(key,key==="body"?e.target.value.replace(/\s+/g," ").trim():e.target.value));
$("#custom-position").addEventListener("click",()=>{const s=activeScene();if(s?.kind!=="custom")return;const item=customSelected(s);const next=moveWidget(s.composition,item.id,Number($("#custom-x").value)-1,Number($("#custom-y").value)-1,Number($("#custom-w").value),Number($("#custom-h").value));if(next)updateCustom(s,next);else announce("Card overlaps another card or is outside the grid.");});
$("#custom-remove").addEventListener("click",()=>{const s=activeScene();if(s?.kind==="custom"&&s.composition.length>1)updateCustom(s,s.composition.filter(w=>w.id!==customSelected(s).id));});
$("#custom-apply-preset").addEventListener("click",()=>{const s=activeScene();if(s?.kind==="custom"&&confirm("Replace the current card composition?"))updateCustom(s,compositionPreset($("#custom-preset").value));});
$("#custom-duplicate").addEventListener("click",duplicateCustom);
$("#custom-export").addEventListener("click",exportCustomFile);
$("#custom-import").addEventListener("change",e=>importCustomFile(e.target.files[0]));
$("#office-save").addEventListener("click",()=>saveOffice());
$("#office-clear").addEventListener("click",()=>saveOffice(true));
$("#new-weather").addEventListener("click",()=>{if(workspace)addPage("weather");});
$("#new-ambient").addEventListener("click",()=>{if(workspace)addPage("ambient");});
$("#weather-import").addEventListener("click",importWeather);
$("#weather-unit").addEventListener("change",e=>{const s=activeScene();if(s?.kind==="weather"){s.weatherUnit=e.target.value;changed();requestRender();}});
$("#art-style").addEventListener("change",e=>{const s=activeScene();if(s?.kind==="ambient"){s.artStyle=e.target.value;changed();requestRender();}});
$("#new-seasonal").addEventListener("click",()=>{if(workspace)addPage("seasonal");});
$("#seasonal-mode").addEventListener("change",e=>{const s=activeScene();if(s?.kind==="seasonal"){s.seasonalMode=e.target.value;changed();paintSeasonal(s);requestRender();}});
$("#seasonal-caption").addEventListener("change",e=>{const s=activeScene();if(s?.kind==="seasonal"){s.museumCaption=e.target.checked;changed();paintSeasonal(s);requestRender();}});
$("#new-generative").addEventListener("click",()=>{if(workspace)addPage("generative");});
$("#edition-style").addEventListener("change",e=>{const s=activeScene();if(s?.kind==="generative"){s.artStyle=e.target.value;changed();requestRender();}});
$("#edition-date").addEventListener("change",e=>{const s=activeScene();if(s?.kind==="generative"){s.artDate=e.target.value;changed();requestRender();}});
$("#new-astronomy").addEventListener("click",()=>{if(workspace)addPage("astronomy");});
$("#sky-view").addEventListener("change",e=>{const s=activeScene();if(s?.kind==="astronomy"){s.skyView=e.target.value;changed();paintSkyView(s);requestRender();}});
$("#sky-settings-save").addEventListener("click",()=>saveSkySettings());
$("#sky-contact-clear").addEventListener("click",()=>saveSkySettings(true));
$("#sky-apply").addEventListener("click",()=>{
 const s=activeScene();if(s?.kind!=="astronomy")return;
 const latRaw=$("#sky-latitude").value,lonRaw=$("#sky-longitude").value,zone=$("#sky-zone").value.trim();
 const lat=Number(latRaw),lon=Number(lonRaw);
 if(!latRaw||!lonRaw||!zone||!Number.isFinite(lat)||!Number.isFinite(lon)||Math.abs(lat)>90||Math.abs(lon)>180||zone==="Local")return announce("Enter explicit valid latitude, longitude and IANA timezone.");
 try{new Intl.DateTimeFormat("en",{timeZone:zone});}catch{return announce("Enter a valid IANA timezone.");}
 Object.assign(s,{skyLatitude:lat,skyLongitude:lon,skyZone:zone});paintSkyLocation(s);changed();requestRender();
});
$("#sky-clear").addEventListener("click",()=>{const s=activeScene();if(s?.kind==="astronomy"){delete s.skyLatitude;delete s.skyLongitude;delete s.skyZone;changed();paintContent(s);requestRender();}});
$("#sky-date").addEventListener("change",e=>{const s=activeScene();if(s?.kind==="astronomy"){s.skyDate=e.target.value;changed();requestRender();}});
$("#new-museum").addEventListener("click",()=>{if(workspace)addPage("museum");});
$("#museum-work").addEventListener("change",e=>{const s=activeScene();if(s?.kind==="museum"){s.museumWork=e.target.value;changed();paintMuseum(s);requestRender();}});
$("#museum-collection").addEventListener("change",e=>{const s=activeScene();if(s?.kind==="museum"){s.museumCollection=e.target.value;changed();paintMuseum(s);requestRender();}});
$("#museum-context").addEventListener("change",e=>{const s=activeScene();if(s?.kind==="museum"){s.museumContext=e.target.checked;changed();paintMuseum(s);requestRender();}});
$("#museum-caption").addEventListener("change",e=>{const s=activeScene();if(s?.kind==="museum"){s.museumCaption=e.target.checked;changed();paintMuseum(s);requestRender();}});
$("#new-gallery").addEventListener("click",()=>{if(workspace)addPage("gallery");});
$("#delete-page").addEventListener("click",()=>{if(workspace)removePage();});
$("#move-page-up").addEventListener("click",()=>{if(workspace)movePage(-1);});
$("#move-page-down").addEventListener("click",()=>{if(workspace)movePage(1);});
$("#template").addEventListener("change",e=>{if(!workspace)return; const scene=activeScene(); scene.template=e.target.value; changed(); paintLayout(scene); requestRender();});
$("#adaptive-enabled").addEventListener("change",e=>{if(!workspace)return;if(e.target.checked){applyAdaptive({zone:"office",fallback:config.rotation.pageIds[0],rules:[{pageId:activeId,mode:"daylight",days:127,start:0,end:0}]});}else applyAdaptive(undefined);});
$("#adaptive-zone").addEventListener("change",e=>{const a=config.rotation.adaptive;if(a)applyAdaptive({...a,zone:e.target.value.trim()});});
$("#adaptive-fallback").addEventListener("change",e=>{const a=config.rotation.adaptive;if(a)applyAdaptive({...a,fallback:e.target.value});});
$("#adaptive-add").addEventListener("click",()=>{const a=config.rotation.adaptive;if(a&&a.rules.length<8)applyAdaptive({...a,rules:[...a.rules,{pageId:activeId,mode:"time",days:127,start:540,end:1020}]});});
$("#adaptive-test").addEventListener("click",()=>{if(workspace)checkAdaptive(adaptiveGeneration,false);});
$("#rotation-enabled").addEventListener("change",e=>{if(!workspace)return; config.rotation.enabled=e.target.checked; markSettingsChanged(); setRotationRunning(config.rotation.enabled);});
$("#rotation-toggle").addEventListener("click",()=>{if(workspace)setRotationRunning(rotationTimer===undefined);});
$("#photo-import").addEventListener("click",importPhotos);
$("#calendar-import").addEventListener("click",importCalendar);
$("#photo-collection-filter").addEventListener("change",e=>{photoFilter=e.target.value;if(activeScene()?.kind==="gallery")paintPhotoList(activeScene());});
$("#photo-use-collection").addEventListener("click",()=>{const s=activeScene();if(s?.kind!=="gallery"||photoFilter==="all")return;const ids=collectionIDs(photoCuration,photoFilter,library.photos.map(p=>p.id));if(!ids.length)return;photoSettings(s);s.photoIds=ids;changed();resetPhoto();paintPhotoList(s);requestRender();});
for(const [id,action] of [["photo-album-new","create"],["photo-album-rename","rename"],["photo-album-save","save"],["photo-album-remove","remove"]])$("#"+id).addEventListener("click",()=>photoAlbumAction(action));
$("#photo-next").addEventListener("click",()=>{const ids=activeScene()?.photoIds||[];if(ids.length>1){resetPhoto((photoIndex+1)%ids.length);requestRender();}});
for(const [selector,key] of [["#photo-fit","photoFit"],["#photo-dither","photoDither"],["#photo-interval","photoIntervalMinutes"]])$(selector).addEventListener("change",e=>{const scene=activeScene();if(!scene||scene.kind!=="gallery")return;photoSettings(scene);let value=e.target.value;if(key==="photoIntervalMinutes"){value=Number(value);if(!Number.isInteger(value)||value<5||value>1440){e.target.value=scene[key];return announce("Choose a whole number from 5 through 1440.");}}scene[key]=value;changed();resetPhoto();requestRender();});
$("#use-calendar").addEventListener("change",e=>{const scene=activeScene();if(!scene)return;if(e.target.checked&&!library.calendar.available){e.target.checked=false;return announce(library.calendar.source==="subscription"?"Wait for the first verified local snapshot.":"Import an ICS file first.");}scene.useCalendar=e.target.checked;changed();requestRender();});
$("#calendar-date").addEventListener("change",e=>{const scene=activeScene();if(!scene)return;scene.calendarDate=e.target.value;changed();requestRender();});
$("#theme-studio-open").addEventListener("click",openThemeStudio);
$("#theme-studio-close").addEventListener("click",closeThemeStudio);
$("#editor-appearance").addEventListener("click",()=>editorMode(document.documentElement.dataset.editorTheme==="dark"?"light":"dark"));
$("#page-theme").addEventListener("change",e=>{if(workspace)applyThemeToPage(e.target.value);});
$("#workspace-theme").addEventListener("change",e=>{if(workspace)applyWorkspaceTheme(e.target.value);});
$("#theme-library").addEventListener("change",e=>{const t=findTheme(e.target.value);if(t){themeDraft=structuredClone(t);paintThemeDraft();}});
$("#theme-new").addEventListener("click",()=>createCustomTheme(false));$("#theme-copy").addEventListener("click",()=>createCustomTheme(true));
$("#theme-name").addEventListener("input",e=>{ensureCustomDraft(true);themeDraft.name=e.target.value;paintThemeLibrary();queueThemePreview();});
$("#theme-sample").addEventListener("change",queueThemePreview);$("#theme-save").addEventListener("click",saveThemeDraft);
$("#theme-delete").addEventListener("click",deleteSelectedTheme);
$("#theme-draft-reset").addEventListener("click",()=>{themeDraft=structuredClone(findTheme(themeDraft?.id)||themePresets[0]);paintThemeDraft();});
$("#theme-apply").addEventListener("click",()=>{const t=savedSelectedTheme();if(t)applyThemeToPage(t.id);});
$("#theme-default").addEventListener("click",()=>{const t=savedSelectedTheme();if(t)applyWorkspaceTheme(t.id);});
$("#theme-reset-page").addEventListener("click",()=>applyThemeToPage(""));
$("#theme-reset-default").addEventListener("click",()=>applyWorkspaceTheme(originalTheme));
$("#theme-workspace-save").addEventListener("click",saveWorkspace);
$("#theme-export").addEventListener("click",exportTheme);$("#theme-import").addEventListener("change",importTheme);
initEditorMode();
start();
