import {useEffect,useState} from "react";
import {Box,Button,Checkbox,Divider,FormControlLabel,Stack,Switch,TextField,Typography} from "@mui/material";
import {SelectField,IntervalField,DateField,type Option,options} from "./controls.tsx";
import {fitArtToDisplay,makeArtFrame,sceneDefaultsForPhotos,type Scene,type ScenePatch,type DeviceProfile,type DisplayTheme,type ArtFrame} from "./model.ts";
import {isArtFrameKind} from "../../web/gallery-design.mjs";
import {weatherStatusText} from "../../web/weather-status.mjs";
import {calendarStatusText} from "../../web/calendar-status.mjs";
import {skyStatusText} from "../../web/sky-status.mjs";
import {compositionPreset} from "../../web/widget-studio.mjs";
import type {ArtStatus,CachedContent} from "./hooks.ts";

function Note({children}:{children:React.ReactNode}){return <Typography variant="caption" color="text.secondary" component="p">{children}</Typography>;}
function Toggle({label,value,onChange,disabled}:{label:string;value:boolean;onChange:(value:boolean)=>void;disabled?:boolean}){
  return <FormControlLabel control={<Switch checked={value} disabled={disabled} onChange={e=>onChange(e.target.checked)}/>} label={label}/>;
}
const collectionOptions:Option[]=[{value:"all",label:"All classic works"},{value:"japan",label:"Japanese woodblock"},{value:"europe",label:"European painting"},{value:"america",label:"American landscape"},{value:"woodblock",label:"Weather in Woodblock"},{value:"natural",label:"Natural history"},{value:"botanical",label:"Botanical illustrations"},{value:"birds",label:"Audubon birds"},{value:"astronomical",label:"Historical star plates"}];

export function ArtFrameControls({scene,device,effective,edit,disabled}:{scene:Scene;device:DeviceProfile;effective?:DisplayTheme;edit:(patch:ScenePatch)=>void;disabled:boolean}){
  if(!isArtFrameKind(scene.kind))return null;
  const frame=makeArtFrame(scene);
  const sample=scene.kind==="gallery"&&!scene.photoIds?.length;
  const inks=device.palette.map(i=>({value:i.hex.toUpperCase(),label:i.name}));
  const alter=(patch:Partial<ArtFrame>)=>edit({artFrame:{...frame,...patch}});
  return <Stack spacing={1.5}>
    <Box className="pd-section-heading"><Typography variant="h2" component="h3">Gallery framing</Typography><Button size="small" variant="outlined" disabled={disabled||sample} onClick={()=>edit(fitArtToDisplay(scene))}>Fit to display</Button></Box>
    <Toggle label="Customize mat and frame" value={!!scene.artFrame} disabled={disabled||sample} onChange={value=>edit({artFrame:value?frame:null})}/>
    {scene.artFrame&&<>
      <Toggle label="Follow display theme inks" value={!!frame.themeInks} disabled={disabled||sample} onChange={themeInks=>alter({themeInks})}/>
      <label className="pd-range-control"><span>Mat width <b>{frame.mat} px</b></span><input type="range" aria-label="Mat width" min={0} max={64} step={1} value={frame.mat} disabled={disabled||sample} onChange={e=>alter({mat:Number(e.target.value)})}/></label>
      <SelectField label="Frame rule" value={String(frame.border)} items={[{value:"0",label:"None"},{value:"2",label:"Fine · 2 px"},{value:"6",label:"Bold · 6 px"}]} disabled={disabled||sample} onChange={v=>alter({border:Number(v)})}/>
      <SelectField label="Mat ink" value={(frame.themeInks&&effective?effective.background:frame.matInk).toUpperCase()} disabled={disabled||sample||!!frame.themeInks} items={inks} onChange={matInk=>alter({matInk})}/>
      <SelectField label="Frame ink" value={(frame.themeInks&&effective?effective.text:frame.borderInk).toUpperCase()} disabled={disabled||sample||!!frame.themeInks} items={inks} onChange={borderInk=>alter({borderInk})}/>
      <SelectField label="Art fit" value={frame.fit} items={[{value:"contain",label:"Keep entire composition"},{value:"cover",label:"Fill frame · crop"}]} disabled={disabled||sample||["gallery","museum","seasonal"].includes(scene.kind)} onChange={fit=>alter({fit:fit as "contain"|"cover"})}/>
    </>}
    <Note>{sample?"Select photos in Content first; sample postcards keep their original layout.":["museum","seasonal"].includes(scene.kind)?"Museum artwork remains whole and keeps its authentic inks.":scene.kind==="gallery"?"Photo fit and dithering live in Content; source photos stay unchanged.":"Artwork retains its original colors; only the surround follows the display theme."}</Note>
  </Stack>;
}

function AstronomyOverride({scene,edit,disabled}:{scene:Scene;edit:(patch:ScenePatch)=>void;disabled:boolean}){
  const [lat,setLat]=useState(scene.skyLatitude==null?"":String(scene.skyLatitude));
  const [lon,setLon]=useState(scene.skyLongitude==null?"":String(scene.skyLongitude));
  const [zone,setZone]=useState(scene.skyZone||"");
  const [error,setError]=useState("");
  useEffect(()=>{setLat(scene.skyLatitude==null?"":String(scene.skyLatitude));setLon(scene.skyLongitude==null?"":String(scene.skyLongitude));setZone(scene.skyZone||"");setError("");},[scene.id,scene.skyLatitude,scene.skyLongitude,scene.skyZone]);
  function apply(){
    const a=Number(lat),b=Number(lon);
    if(!lat.trim()||!lon.trim()||!Number.isFinite(a)||!Number.isFinite(b)||a < -90||a>90||b< -180||b>180||!zone.trim()||zone==="Local"||zone.startsWith("/")||zone.length>80){setError("Enter valid latitude, longitude and an explicit IANA timezone.");return;}
    try{new Intl.DateTimeFormat("en",{timeZone:zone});}catch{setError("Choose an explicit IANA timezone.");return;}
    edit({skyLatitude:a,skyLongitude:b,skyZone:zone});setError("");
  }
  return <Stack spacing={1.5}>
    <Typography component="h3" variant="subtitle2">Optional page-specific location</Typography>
    <TextField size="small" type="number" label="Latitude" value={lat} disabled={disabled} onChange={e=>setLat(e.target.value)}/>
    <TextField size="small" type="number" label="Longitude" value={lon} disabled={disabled} onChange={e=>setLon(e.target.value)}/>
    <TextField size="small" label="IANA timezone" value={zone} disabled={disabled} onChange={e=>setZone(e.target.value)}/>
    <Stack direction="row" spacing={1}><Button variant="outlined" disabled={disabled} onClick={apply}>Apply location</Button><Button disabled={disabled} onClick={()=>edit({skyLatitude:null,skyLongitude:null,skyZone:""})}>Use shared</Button></Stack>
    {error&&<Typography color="error" role="status" variant="caption">{error}</Typography>}
    <DateField label="Sky date" value={scene.skyDate||""} disabled={disabled} onChange={skyDate=>edit({skyDate})}/>
  </Stack>;
}

function AgendaControls({scene,edit,disabled,content}:{scene:Scene;edit:(patch:ScenePatch)=>void;disabled:boolean;content:CachedContent|null}){
  const selected=scene.widgets||[];
  const labels:Record<string,string>={agenda:"Agenda",calendar:"Calendar",gallery:"Gallery"};
  function toggle(id:string,include:boolean){
    const next=include?[...selected,id]:selected.filter(x=>x!==id);
    if(next.length>0&&next.length<=3)edit({widgets:next});
  }
  function move(id:string,delta:number){const from=selected.indexOf(id),to=from+delta;if(to<0||to>=selected.length)return;const next=[...selected];[next[from],next[to]]=[next[to],next[from]];edit({widgets:next,template:scene.template||"classic"});}
  return <>
    <SelectField label="Agenda layout" value={scene.template||""} items={[{value:"",label:"Original positions"},{value:"classic",label:"Feature left"},{value:"mirror",label:"Feature right"},{value:"columns",label:"Equal columns"}]} disabled={disabled} onChange={template=>edit({template})}/>
    <Typography variant="subtitle2">Included widgets</Typography>
    {Object.keys(labels).map(id=><FormControlLabel key={id} control={<Checkbox checked={selected.includes(id)} disabled={disabled||selected.length===1&&selected.includes(id)} onChange={e=>toggle(id,e.target.checked)}/>} label={labels[id]}/>)}
    <Box className="pd-ordered-list">{selected.map((id,i)=><Box key={id} className="pd-list-row"><Typography variant="body2">{i+1} · {labels[id]||id}</Typography><Stack direction="row"><Button size="small" aria-label={`Move ${labels[id]} earlier`} disabled={disabled||i===0} onClick={()=>move(id,-1)}>↑</Button><Button size="small" aria-label={`Move ${labels[id]} later`} disabled={disabled||i===selected.length-1} onClick={()=>move(id,1)}>↓</Button></Stack></Box>)}</Box>
    <Divider/>
    <Toggle label="Use local calendar on this page" value={!!scene.useCalendar} disabled={disabled||!content?.calendar?.available&&!scene.useCalendar} onChange={useCalendar=>edit({useCalendar})}/>
    <DateField label="Calendar date" value={scene.calendarDate||""} disabled={disabled} onChange={calendarDate=>edit({calendarDate})}/>
    <Note>{calendarStatusText(content?.calendar)} · Manage subscription and imports in classic editor.</Note>
  </>;
}

function PhotoControls({scene,edit,disabled,content,photoIndex,onNext}:{scene:Scene;edit:(patch:ScenePatch)=>void;disabled:boolean;content:CachedContent|null;photoIndex:number;onNext:()=>void}){
  const ids=scene.photoIds||[],library=(content?.photos||[]).filter(p=>/^[a-f0-9]{64}$/.test(p.id));
  const update=(patch:ScenePatch)=>edit({...sceneDefaultsForPhotos(scene),...patch});
  function toggle(id:string,on:boolean){
    const next=on?[...ids,id]:ids.filter(x=>x!==id);
    if(next.length<=32)update({photoIds:next});
  }
  function move(id:string,direction:number){const from=ids.indexOf(id),to=from+direction;if(to<0||to>=ids.length)return;const next=[...ids];[next[from],next[to]]=[next[to],next[from]];update({photoIds:next});}
  return <>
    <SelectField label="Photo fit" value={scene.photoFit||"cover"} items={[{value:"cover",label:"Center crop · fill"},{value:"smart",label:"Smart crop · contrast focus"},{value:"contain",label:"Keep entire photo"}]} disabled={disabled} onChange={photoFit=>update({photoFit})}/>
    <SelectField label="Dither" value={scene.photoDither||"ordered"} items={[{value:"ordered",label:"Ordered"},{value:"diffusion",label:"Error diffusion"},{value:"none",label:"Nearest ink"}]} disabled={disabled} onChange={photoDither=>update({photoDither})}/>
    <IntervalField label="Photo interval" value={scene.photoIntervalMinutes||30} disabled={disabled} onChange={photoIntervalMinutes=>update({photoIntervalMinutes})}/>
    <Box className="pd-section-heading"><Typography variant="subtitle2">{ids.length?`Photo ${photoIndex+1} of ${ids.length}`:"Sample postcards"}</Typography><Button size="small" disabled={ids.length<2} onClick={onNext}>Next photo</Button></Box>
    <Typography variant="subtitle2">Existing local photos</Typography>
    <Box className="pd-photo-list">{[...ids,...library.map(p=>p.id).filter(id=>!ids.includes(id))].map(id=>{
      const exists=library.some(p=>p.id===id),selected=ids.includes(id),i=ids.indexOf(id);
      return <Box key={id} className="pd-photo-row">
        {exists?<img src={`/api/photos/${id}/thumbnail`} alt="Local six-ink thumbnail" loading="lazy"/>:<span className="pd-photo-missing">Unavailable</span>}
        <Checkbox checked={selected} disabled={disabled||!selected&&ids.length>=32} slotProps={{input:{"aria-label":`Include photo ${id.slice(0,8)}`}}} onChange={e=>toggle(id,e.target.checked)}/>
        <Typography variant="caption">{id.slice(0,8)}{!exists?" · missing":""}</Typography>
        {selected&&<Stack direction="row"><Button size="small" aria-label={`Move photo ${i+1} earlier`} disabled={disabled||i===0} onClick={()=>move(id,-1)}>↑</Button><Button size="small" aria-label={`Move photo ${i+1} later`} disabled={disabled||i===ids.length-1} onClick={()=>move(id,1)}>↓</Button></Stack>}
      </Box>;
    })}</Box>
    <Note>Import files, albums and favorites are still in the classic editor. Existing files are never modified.</Note>
  </>;
}

export function PageInspector({scene,edit,disabled,content,art,artFailed,photoIndex,onNextPhoto}:{scene:Scene;edit:(patch:ScenePatch)=>void;disabled:boolean;content:CachedContent|null;art:ArtStatus|null;artFailed:boolean;photoIndex:number;onNextPhoto:()=>void}){
  const [presetConfirm,setPresetConfirm]=useState("");
  useEffect(()=>setPresetConfirm(""),[scene.id]);
  switch(scene.kind){
    case "weather":return <><SelectField label="Temperature units" value={scene.weatherUnit||"F"} items={[{value:"F",label:"Fahrenheit"},{value:"C",label:"Celsius"}]} disabled={disabled} onChange={weatherUnit=>edit({weatherUnit})}/><Note>{weatherStatusText(content?.weather)}</Note><Note>Shared office location, NWS opt-in and local forecast import remain in classic editor.</Note></>;
    case "ambient":return <><SelectField label="Original artwork" value={scene.artStyle||"horizon"} items={[{value:"horizon",label:"Quiet horizon"},{value:"grove",label:"Autumn grove"}]} disabled={disabled} onChange={artStyle=>edit({artStyle})}/><Note>Original six-ink procedural artwork · no network needed.</Note></>;
    case "generative":return <><SelectField label="Daily artwork style" value={scene.artStyle||"geometry"} items={[{value:"geometry",label:"Geometric print"},{value:"woodblock",label:"Woodblock-inspired landscape"}]} disabled={disabled} onChange={artStyle=>edit({artStyle})}/><DateField label="Edition date" value={scene.artDate||""} disabled={disabled} onChange={artDate=>edit({artDate})}/><Note>Blank date follows the current UTC day.</Note></>;
    case "seasonal":return <><SelectField label="Season" value={scene.seasonalMode||"auto"} items={[{value:"auto",label:"Auto · shared location"},...options(["winter","spring","summer","autumn"])]} disabled={disabled} onChange={seasonalMode=>edit({seasonalMode})}/><Toggle label="Show artwork caption" value={!!scene.museumCaption} disabled={disabled} onChange={museumCaption=>edit({museumCaption})}/><ArtDetails art={art} failed={artFailed}/></>;
    case "museum":{
      const works=[{value:"daily",label:"Daily selection (UTC)"},...(art?.catalog||[]).map(w=>({value:w.id,label:`${w.artist} · ${w.title}`}))];
      const work=scene.museumWork||"daily";if(!works.some(w=>w.value===work))works.push({value:work,label:"Saved artwork · awaiting catalog"});
      return <><SelectField label="Artwork" value={work} items={works} disabled={disabled} onChange={museumWork=>edit({museumWork})}/><SelectField label="Daily collection" value={scene.museumCollection||"all"} items={collectionOptions} disabled={disabled||work!=="daily"} onChange={museumCollection=>edit({museumCollection})}/><Toggle label="Artwork attribution caption" value={!!scene.museumCaption} disabled={disabled||!!scene.museumContext} onChange={museumCaption=>edit({museumCaption})}/><Toggle label="Museum context card" value={!!scene.museumContext} disabled={disabled} onChange={museumContext=>edit({museumContext})}/><ArtDetails art={art} failed={artFailed}/></>;
    }
    case "astronomy":return <><SelectField label="Astronomy view" value={scene.skyView||"approximate"} items={[{value:"tonight",label:"Tonight’s sky · official + catalog"},{value:"approximate",label:"Sun and moon · approximate"}]} disabled={disabled} onChange={skyView=>edit({skyView})}/>{scene.skyView==="tonight"?<Note>{skyStatusText(content?.skyStatus)} · Change official observation time and provider consent in classic editor.</Note>:<AstronomyOverride scene={scene} disabled={disabled} edit={edit}/>}</>;
    case "agenda":return <AgendaControls scene={scene} edit={edit} disabled={disabled} content={content}/>;
    case "gallery":return <PhotoControls scene={scene} edit={edit} disabled={disabled} content={content} photoIndex={photoIndex} onNext={onNextPhoto}/>;
    case "custom":return <><Typography variant="subtitle2">Saved composition · {scene.composition?.length||0} widgets</Typography><Box className="pd-ordered-list">{(scene.composition||[]).map((value,i)=>{const item=value as {title?:string;kind?:string};return <Box key={i} className="pd-list-row"><Typography variant="body2">{item.title||"Widget"}</Typography><Typography variant="caption">{item.kind}</Typography></Box>;})}</Box><Note>Full drag/drop composition and per-widget settings remain available in classic editor.</Note><Stack direction="row" spacing={1}><Button variant="outlined" disabled={disabled} onClick={()=>setPresetConfirm("focus")}>Focus preset</Button><Button variant="outlined" disabled={disabled} onClick={()=>setPresetConfirm("minimal")}>Minimal</Button></Stack>{presetConfirm&&<><Typography variant="caption">Replace the selected scene’s composition with the {presetConfirm} preset? Existing widgets will be replaced in the draft.</Typography><Stack direction="row" spacing={1}><Button onClick={()=>setPresetConfirm("")}>Cancel</Button><Button color="warning" disabled={disabled} onClick={()=>{edit({composition:compositionPreset(presetConfirm)});setPresetConfirm("");}}>Confirm preset</Button></Stack></>}</>;
    default:return <Note>This page type remains available in classic editor.</Note>;
  }
}
function ArtDetails({art,failed}:{art:ArtStatus|null;failed:boolean}){
  const w=art?.selected;
  return <Box className="pd-art-detail"><Typography component="h3" variant="subtitle2">{w?.title||"Waiting for verified local artwork"}</Typography>{w&&<><Note>{[w.artist,w.date,w.institution,w.rights].filter(Boolean).join(" · ")}</Note>{w.credit&&<Note>{w.credit}</Note>}{w.context&&<Typography variant="body2">{w.context}</Typography>}</>}<Note>{failed?"Local artwork status unavailable":art?.fallback?"Verified alternate artwork · offline fallback":art?.selectionReason||art?.reason||"Verified local collection · no remote image fetch"}</Note></Box>;
}
