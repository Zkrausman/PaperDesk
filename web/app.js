import { HEIGHT, WIDTH, quantizeRGBA } from "/quantize.mjs";

import { pageAtElapsed, photoAtElapsed } from "/rotation.mjs";
import { calendarStatusText, calendarFrameKey } from "/calendar-status.mjs";

import { dailyFrameKey } from "/daily-frame.mjs";
import { skyStatusText, skyFrameKey } from "/sky-status.mjs";
import { weatherStatusText, weatherFrameKey } from "/weather-status.mjs";

const $ = (selector) => document.querySelector(selector);
const titleInput = $("#page-title");
const frame = $("#frame");
const toast = $("#toast");
const swatches = $("#swatches");
const widgetList = $("#widget-list");
const pageList = $("#page-list");
const simPanel = $("#simulator-result");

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
let anchor = 0;
let anchorIndex = 0;
let frameReady = false;
let library = {photos:[],calendar:{available:false},weather:{available:false},office:{version:1,configured:false,weatherProvider:"manual"},skySettings:{version:1,enabled:false,observation:"21:00"},skyStatus:{}};
let photoIndex=0;
const photoStates=new Map();
let importing=false;
let frameType="";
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
function paintPhotoList(scene) {
 const list=$("#photo-list"); list.replaceChildren();
 if (!library.photos.length) {list.textContent="No photos imported yet.";return;}
 const selected=scene.photoIds||[];const ordered=[...selected.map(id=>library.photos.find(p=>p.id===id)).filter(Boolean),...library.photos.filter(p=>!selected.includes(p.id))];
 ordered.forEach(photo=>{const row=document.createElement("div");row.className="layout-slot photo-row";const label=document.createElement("label");const check=document.createElement("input");check.type="checkbox";check.checked=selected.includes(photo.id);const thumb=document.createElement("img");thumb.src=`/api/photos/${photo.id}/thumbnail`;thumb.alt="Local photo thumbnail";thumb.loading="lazy";label.append(thumb);const name=document.createElement("span");name.textContent=`${photo.id.slice(0,8)} · ${photo.width}×${photo.height}`;label.append(check,name);row.append(label);
 check.addEventListener("change",()=>{photoSettings(scene);if(check.checked)scene.photoIds.push(photo.id);else scene.photoIds=scene.photoIds.filter(id=>id!==photo.id);changed();resetPhoto();paintPhotoList(scene);requestRender();});
 const i=selected.indexOf(photo.id);if(i>=0){for(const [delta,glyph] of [[-1,"↑"],[1,"↓"]]){const b=document.createElement("button");b.type="button";b.textContent=glyph;b.disabled=i+delta<0||i+delta>=selected.length;b.setAttribute("aria-label",`Move photo ${i+1} ${delta<0?"earlier":"later"}`);b.addEventListener("click",()=>{[scene.photoIds[i],scene.photoIds[i+delta]]=[scene.photoIds[i+delta],scene.photoIds[i]];changed();resetPhoto();paintPhotoList(scene);requestRender();});row.append(b);}}list.append(row);});
}
function paintContent(scene) {
 const gallery=scene.kind==="gallery";$("#office-controls").hidden=!["weather","astronomy"].includes(scene.kind);if(!$("#office-controls").hidden)paintOffice();$("#photo-controls").hidden=!gallery;$("#calendar-controls").hidden=scene.kind!=="agenda";
 $("#weather-controls").hidden=scene.kind!=="weather";$("#ambient-controls").hidden=scene.kind!=="ambient";$("#generative-controls").hidden=scene.kind!=="generative";$("#astronomy-controls").hidden=scene.kind!=="astronomy";$("#museum-controls").hidden=scene.kind!=="museum";
 if(scene.kind==="museum"){$("#museum-work").value=scene.museumWork;$("#museum-caption").checked=!!scene.museumCaption;}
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
async function importPhotos(){if(importing||!workspace)return;const files=[...$("#photo-files").files];if(!files.length)return announce("Choose JPEG or PNG files first.");if(files.length>32||files.some(file=>file.size>8*1024*1024))return announce("Choose at most 32 files, each ≤8 MiB.");const page=activeScene();importing=true;$("#photo-import").disabled=true;let added=0;try{for(const file of files){const info=await upload("/api/photos",file);photoSettings(page);if(!page.photoIds.includes(info.id)){page.photoIds.push(info.id);added++;photoStates.delete(page.id);changed();}}announce(`Imported ${added} selected photos.`);}catch(error){announce(`Imported ${added}; ${error.message}`);}finally{try{await loadContent();}catch(error){announce(error.message);}importing=false;$("#photo-import").disabled=false;$("#photo-files").value="";resetPhoto();paintContent(activeScene());requestRender();}}
async function importCalendar(){if(importing||!workspace||library.calendar.source==="subscription")return;const file=$("#calendar-file").files[0];if(!file)return announce("Choose an ICS file first.");if(file.size>1024*1024)return announce("ICS must be at most 1 MiB.");const zone=$("#calendar-zone").value.trim();const page=activeScene();importing=true;$("#calendar-import").disabled=true;try{library.calendar=await upload(`/api/calendar?zone=${encodeURIComponent(zone)}`,file);calendarEpoch++;page.useCalendar=true;changed();announce("Calendar snapshot imported locally.");}catch(error){announce(error.message);}finally{importing=false;$("#calendar-import").disabled=false;$("#calendar-file").value="";paintContent(activeScene());requestRender();}}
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
   const key=calendarFrameKey(activeScene(),status,new Date());
   if(key!==null&&(key!==agendaRefreshKey||!frameReady)){agendaRefreshKey=key;requestRender();}
 }catch{if(!importing&&epoch===calendarEpoch)$("#calendar-status").textContent="Calendar status unavailable · last preview may be out of date.";}
 finally{calendarPollActive=false;}
}
setInterval(checkCalendarStatus,60000);

let dailyRefreshKey=null;
setInterval(()=>{if(!workspace)return;const key=activeDailyKey(activeScene());if(key!==null && key!==dailyRefreshKey)requestRender();},60000);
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
  paintWeatherStatus();requestRender();announce(clear?"Office location cleared; live weather off.":"Office location saved.");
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
 if(!["weather","astronomy"].includes(activeScene()?.kind))return;
 weatherPollActive=true;const epoch=weatherEpoch;
 try{
 const profileResponse=await fetch("/api/office",{cache:"no-store"});
 if(!profileResponse.ok)throw new Error("Office location unavailable");
 const profile=await profileResponse.json();
 if(importing||officeSaving||epoch!==weatherEpoch)return;
 const changedProfile=JSON.stringify(library.office)!==JSON.stringify(profile);library.office=profile;
 if(changedProfile){paintOffice();if(activeScene()?.kind==="astronomy"){paintSkyLocation(activeScene());requestRender();}}
 if(activeScene()?.kind!=="weather")return;
 const response=await fetch("/api/weather/status",{cache:"no-store"});
 if(!response.ok)throw new Error("Forecast status unavailable");
 const status=await response.json();
 if(importing||officeSaving||epoch!==weatherEpoch)return;
 library.weather=status;paintWeatherStatus();
 const key=weatherFrameKey(activeScene(),status);
 if(key!==null&&(key!==weatherRefreshKey||!frameReady))requestRender();
 }catch{if(!importing&&epoch===weatherEpoch)$("#weather-status").textContent="Forecast status unavailable · last preview may be out of date.";}
 finally{weatherPollActive=false;}
}
setInterval(checkWeatherStatus,60000);

function changed() { dirty = true; frameReady = false; $("#save-status").textContent = "Unsaved changes"; }
function markSettingsChanged() { dirty = true; $("#save-status").textContent = "Unsaved changes"; }
function setRotationRunning(running) {
  clearInterval(rotationTimer); rotationTimer = undefined;
  $("#rotation-toggle").textContent = running ? "Pause" : "Start";
  $("#rotation-toggle").disabled = !config.rotation.enabled;
  if (!running || !config.rotation.enabled) return;
  anchor = performance.now(); anchorIndex = config.rotation.pageIds.indexOf(activeId);
  rotationTimer = setInterval(() => {
    const id = pageAtElapsed(config.rotation, Math.max(0, performance.now()-anchor), anchorIndex);
    if (id !== activeId) selectPage(id, false);
  }, 1000);
}
function restartRotation() { if (rotationTimer !== undefined) setRotationRunning(true); }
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
async function saveWorkspace() {
  if (saving || !workspace) return;
  const doc={...workspace,scenes:structuredClone(scenes),rotation:structuredClone(config.rotation)};
  saving=true; $("#save-workspace").disabled=true;
  try {
    const response=await fetch("/api/workspace",{method:"PUT",headers:{"Content-Type":"application/json"},body:JSON.stringify(doc)});
    const result=await response.json(); if (!response.ok) throw new Error(result.error);
    workspace=result;
    dirty=JSON.stringify(scenes)!==JSON.stringify(doc.scenes)||JSON.stringify(config.rotation)!==JSON.stringify(doc.rotation);
    $("#save-status").textContent=dirty?"Unsaved changes":"Saved locally";
  } catch(error) { $("#save-status").textContent="Save failed"; announce(error.message); }
  finally {saving=false;$("#save-workspace").disabled=false;}
}
function addPage(kind) {
  if (scenes.length>=8) { announce("A workspace supports up to eight pages."); return; }
  let n=1; while(scenes.some(s=>s.id===`${kind}-${n}`)) n++;
  const id=`${kind}-${n}`; const titles={agenda:"New dashboard",gallery:"New gallery",weather:"The week ahead",ambient:"Quiet horizon",generative:"Edition of the day",astronomy:"Tonight’s sky",museum:"Personal museum"}; const page={id,kind,title:titles[kind],accent:"#39769B",widgets:kind==="agenda"?["agenda","calendar","gallery"]:[kind]};
 if(kind==="weather")page.weatherUnit="F";if(kind==="ambient")page.artStyle="horizon";if(kind==="generative")page.artStyle="geometry";if(kind==="museum"){page.museumWork="daily";page.museumCaption=true;}if(kind==="astronomy")page.skyView="tonight";
  if (kind==="agenda") page.template="classic";
  scenes.push(page); config.rotation.pageIds.push(id); changed(); selectPage(id); paintPages();
}
function removePage() {
  if (scenes.length<=1) {announce("Keep at least one page.");return;}
  photoStates.delete(activeId); scenes=scenes.filter(s=>s.id!==activeId); config.rotation.pageIds=config.rotation.pageIds.filter(id=>id!==activeId); changed(); selectPage(config.rotation.pageIds[0]);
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

function paintPages() {
  pageList.replaceChildren();
  $("#page-count").textContent = String(scenes.length).padStart(2,"0");
  for (const id of config.rotation.pageIds) {
    const scene=scenes.find(s=>s.id===id);
    const button = document.createElement("button");
    button.type = "button";
    button.className = "page-card";
    button.setAttribute("aria-current", scene.id === activeId ? "page" : "false");
    button.setAttribute("aria-label", `Edit ${scene.title}`);
    const thumb = document.createElement("span");
    thumb.className = `page-thumb ${["gallery","ambient","generative","museum"].includes(scene.kind) ? "gallery" : ""}`;
    thumb.dataset.ink = scene.accent.toUpperCase();
    const copy = document.createElement("span");
    const cardTitle = document.createElement("span");
    cardTitle.className = "page-card-title";
    cardTitle.textContent = scene.title;
    const cardMeta = document.createElement("span");
    cardMeta.className = "page-card-meta";
    cardMeta.textContent = ({gallery:"Photo gallery",agenda:"Optional agenda",weather:"Seven-day forecast",ambient:"Ambient art",generative:"Daily art",astronomy:"Astronomy",museum:"Personal museum"})[scene.kind];
    copy.append(cardTitle, cardMeta);
    const arrow = document.createElement("span");
    arrow.className = "page-arrow";
    arrow.setAttribute("aria-hidden", "true");
    arrow.textContent = "›";
    button.append(thumb, copy, arrow);
    button.addEventListener("click", () => selectPage(scene.id));
    pageList.append(button);
  }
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
  activeId = id;
  syncPhoto();
  syncEditor();
  requestRender();
  simPanel.hidden = true;
  if(reset) restartRotation();
}

function syncEditor() {
  const scene = activeScene();
  if (!scene) return;
  titleInput.value = scene.title;
  $("#preview-title").textContent = scene.title;
  paintPages();
  paintSwatches(scene);
  paintWidgets(scene);
  paintLayout(scene);
  paintContent(scene);
}

async function requestRender() {
  const version = ++renderVersion;
  frameReady=false;
  $("#preview-feedback").textContent="Rendering local preview…";
  const scene = structuredClone(activeScene());
  agendaRefreshKey=calendarFrameKey(scene,library.calendar,new Date());
  weatherRefreshKey=weatherFrameKey(scene,library.weather);
  dailyRefreshKey=activeDailyKey(scene);
  if (!scene || scene.title.trim() === "") {
    $("#preview-feedback").textContent="Add a page title to render this frame.";
    return;
  }
  try {
    const response = await fetch("/api/render-content", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({scene,photoIndex:scene.photoIds?.length?photoIndex:0}),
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
      if(version===renderVersion) {frameReady=true;$("#preview-feedback").textContent="";}
    };
    frame.onerror = () => {$("#preview-feedback").textContent="Preview image could not be opened.";announce("The preview image could not be opened.");};
    frame.src = nextURL;
    frame.alt = `${scene.title}, an 800 by 480 E1002 six-color preview`;
    $("#preview-title").textContent = scene.title;
    $("#refresh-fact").textContent = `Seeed documents about 25–30 seconds typical; cold first refreshes can take much longer.`;
  } catch (error) {
    if (version === renderVersion) {$("#preview-feedback").textContent=`Preview unavailable · ${error.message}`;frame.removeAttribute("src");if(imageURL)URL.revokeObjectURL(imageURL);imageURL="";announce(error.message);}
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

async function runSetupSimulator() {
  if (!workspace) return;
  try {
    const response = await fetch("/api/setup-simulation", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ sceneId: activeId, scene: activeScene(), photoIndex: activeScene().photoIds?.length?photoIndex:0 }),
    });
    const result = await response.json();
    if (!response.ok) throw new Error(result.error || "Setup simulation failed.");
    const list = $("#sim-steps");
    list.replaceChildren();
    for (const step of result.steps) {
      const item = document.createElement("li");
      item.textContent = step;
      list.append(item);
    }
    simPanel.hidden = false;
    simPanel.scrollIntoView({ behavior: "smooth", block: "nearest" });
  } catch (error) {
    announce(error.message);
  }
}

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
    workspace=await saved.json();
    try { await loadContent(); } catch(error) { announce(`Local imports unavailable: ${error.message}`); }
    scenes=structuredClone(workspace.scenes); config.rotation=structuredClone(workspace.rotation);
    activeId=config.rotation.pageIds[0];
    $("#save-status").textContent=workspace.revision?"Saved locally":"Default workspace · save to keep";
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
    announce("PaperDesk could not load its local profile.");
  }
}

titleInput.addEventListener("input", () => {
  const scene = activeScene();
  if (!scene) return;
  scene.title = titleInput.value;
  changed();
  ++renderVersion;
  paintPages();
  clearTimeout(titleInput.renderTimer);
  titleInput.renderTimer = setTimeout(requestRender, 180);
});

$("#download").addEventListener("click", downloadFrame);
$("#setup-open").addEventListener("click", runSetupSimulator);
$("#sim-close").addEventListener("click", () => { simPanel.hidden = true; });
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
$("#office-save").addEventListener("click",()=>saveOffice());
$("#office-clear").addEventListener("click",()=>saveOffice(true));
$("#new-weather").addEventListener("click",()=>{if(workspace)addPage("weather");});
$("#new-ambient").addEventListener("click",()=>{if(workspace)addPage("ambient");});
$("#weather-import").addEventListener("click",importWeather);
$("#weather-unit").addEventListener("change",e=>{const s=activeScene();if(s?.kind==="weather"){s.weatherUnit=e.target.value;changed();requestRender();}});
$("#art-style").addEventListener("change",e=>{const s=activeScene();if(s?.kind==="ambient"){s.artStyle=e.target.value;changed();requestRender();}});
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
$("#museum-work").addEventListener("change",e=>{const s=activeScene();if(s?.kind==="museum"){s.museumWork=e.target.value;changed();requestRender();}});
$("#museum-caption").addEventListener("change",e=>{const s=activeScene();if(s?.kind==="museum"){s.museumCaption=e.target.checked;changed();requestRender();}});
$("#new-gallery").addEventListener("click",()=>{if(workspace)addPage("gallery");});
$("#delete-page").addEventListener("click",()=>{if(workspace)removePage();});
$("#move-page-up").addEventListener("click",()=>{if(workspace)movePage(-1);});
$("#move-page-down").addEventListener("click",()=>{if(workspace)movePage(1);});
$("#template").addEventListener("change",e=>{if(!workspace)return; const scene=activeScene(); scene.template=e.target.value; changed(); paintLayout(scene); requestRender();});
$("#rotation-enabled").addEventListener("change",e=>{if(!workspace)return; config.rotation.enabled=e.target.checked; markSettingsChanged(); setRotationRunning(config.rotation.enabled);});
$("#rotation-toggle").addEventListener("click",()=>{if(workspace)setRotationRunning(rotationTimer===undefined);});
$("#photo-import").addEventListener("click",importPhotos);
$("#calendar-import").addEventListener("click",importCalendar);
$("#photo-next").addEventListener("click",()=>{const ids=activeScene()?.photoIds||[];if(ids.length>1){resetPhoto((photoIndex+1)%ids.length);requestRender();}});
for(const [selector,key] of [["#photo-fit","photoFit"],["#photo-dither","photoDither"],["#photo-interval","photoIntervalMinutes"]])$(selector).addEventListener("change",e=>{const scene=activeScene();if(!scene||scene.kind!=="gallery")return;photoSettings(scene);let value=e.target.value;if(key==="photoIntervalMinutes"){value=Number(value);if(!Number.isInteger(value)||value<5||value>1440){e.target.value=scene[key];return announce("Choose a whole number from 5 through 1440.");}}scene[key]=value;changed();resetPhoto();requestRender();});
$("#use-calendar").addEventListener("change",e=>{const scene=activeScene();if(!scene)return;if(e.target.checked&&!library.calendar.available){e.target.checked=false;return announce(library.calendar.source==="subscription"?"Wait for the first verified local snapshot.":"Import an ICS file first.");}scene.useCalendar=e.target.checked;changed();requestRender();});
$("#calendar-date").addEventListener("change",e=>{const scene=activeScene();if(!scene)return;scene.calendarDate=e.target.value;changed();requestRender();});
start();
