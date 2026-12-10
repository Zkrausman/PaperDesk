import {useEffect,useRef,useState} from "react";
import {Box,Button,Stack,TextField,Typography} from "@mui/material";
import {DateField,SelectField} from "./controls.tsx";
import {weekMonday,weekMinutes} from "../../web/gallery-design.mjs";
import {requestJSON} from "./api.ts";
import {nativePNG} from "./native.ts";
import {renderPayload,type Workspace,type DisplayTheme,type DisplayMode,type SolarPhase} from "./model.ts";

interface Slot{time:string;pageId?:string;reason:string;repeated?:boolean}
interface WeekPlan{days:{date:string;slots:Slot[]}[];zone:string;zoneFallback?:boolean;adaptive?:boolean}
export default function WeekPlanner({workspace,presets,activeId,officeConfigured,phase,displayMode,onClose}:{workspace:Workspace;presets:DisplayTheme[];activeId:string;officeConfigured:boolean;phase:SolarPhase;displayMode:DisplayMode;onClose:()=>void}){
  const [start,setStart]=useState(weekMonday()),[zone,setZone]=useState(workspace.rotation.adaptive?.zone||(officeConfigured?"office":"UTC")),[anchor,setAnchor]=useState(activeId);
  const [times,setTimes]=useState(["07:00","12:00","20:00"]),[plan,setPlan]=useState<WeekPlan|null>(null),[images,setImages]=useState<Record<string,string>>({}),[status,setStatus]=useState("Choose sample times for the weekly board.");
  const request=useRef<AbortController|null>(null),urls=useRef<string[]>([]);
  function changed(){clear();setStatus("Inputs changed · build a new weekly board.");}
  function clear(){request.current?.abort();request.current=null;for(const url of urls.current)URL.revokeObjectURL(url);urls.current=[];setImages({});setPlan(null);}
  useEffect(()=>()=>{request.current?.abort();for(const url of urls.current)URL.revokeObjectURL(url);},[]);
  async function build(){
    let minutes:number[];
    try{minutes=weekMinutes(times);}catch(e){setStatus(e instanceof Error?e.message:"Choose valid sample times.");return;}
    clear();const controller=new AbortController();request.current=controller;setStatus("Building schedule and representative native thumbnails…");
    try{
      const response=await requestJSON("/api/week-preview",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({rotation:workspace.rotation,startDate:start,zone:workspace.rotation.adaptive?.zone||zone.trim(),anchorPage:anchor,minutes}),signal:controller.signal}) as WeekPlan;
      if(controller.signal.aborted)return;setPlan(response);
      const ids=[...new Set(response.days.flatMap(day=>day.slots.map(slot=>slot.pageId).filter((id):id is string=>!!id)))];
      let failed=0;
      for(const id of ids){
        const scene=workspace.scenes.find(s=>s.id===id);if(!scene){failed++;continue;}
        try{
          const blob=await nativePNG(renderPayload(workspace,scene,presets,displayMode,phase,0),controller.signal);
          if(controller.signal.aborted)return;
          const url=URL.createObjectURL(blob);urls.current.push(url);setImages(current=>({...current,[id]:url}));
        }catch{if(controller.signal.aborted)return;failed++;}
      }
      if(!controller.signal.aborted)setStatus(`${response.zone}${response.zoneFallback?" · office timezone unavailable; UTC used":""} · ${response.adaptive?"adaptive cadence":"interval schedule"} · ${failed?`${failed} thumbnails unavailable`:"representative current page visuals"}${workspace.rotation.enabled?"":" · rotation paused; hypothetical board"}`);
    }catch{if(!controller.signal.aborted)setStatus("Week preview unavailable. Check date, timezone, schedule and local host.");}
  }
  const sceneTitle=(id:string|undefined)=>workspace.scenes.find(s=>s.id===id)?.title||"No sample";
  useEffect(()=>{void build();},[]);
  return <Box component="section" className="pd-week-workspace">
    <Box className="pd-preview-head"><Box><Typography variant="overline" color="text.secondary">Schedule · representative visuals</Typography><Typography component="h1" className="pd-editorial-title">Week plan</Typography></Box><Button variant="outlined" onClick={onClose}>Back to scenes</Button></Box>
    <Box className="pd-week-controls">
      <DateField label="Week starting" value={start} onChange={value=>{changed();setStart(value);}}/>
      <TextField size="small" label="Timezone" value={workspace.rotation.adaptive?.zone||zone} disabled={!!workspace.rotation.adaptive} onChange={e=>{changed();setZone(e.target.value);}}/>
      <SelectField label="Anchor scene" value={anchor} items={workspace.rotation.pageIds.map(id=>({value:id,label:sceneTitle(id)}))} onChange={value=>{changed();setAnchor(value);}}/>
      {times.map((time,i)=><TextField key={i} size="small" type="time" label={`Sample ${i+1}`} value={time} slotProps={{inputLabel:{shrink:true}}} onChange={e=>{changed();setTimes(current=>current.map((v,j)=>j===i?e.target.value:v));}}/>)}
      <Button variant="contained" onClick={()=>void build()}>Build weekly board</Button>
    </Box>
    <Typography role="status" color="text.secondary" variant="body2">{status}</Typography>
    {plan&&<Box className="pd-week-board">{plan.days.map(day=><Box key={day.date} component="article" className="pd-week-day"><Typography component="h2" variant="subtitle1">{day.date}</Typography>{day.slots.map((slot,i)=><Box key={i} className="pd-week-slot"><Typography variant="caption">{slot.time}{slot.repeated?" · first occurrence":""}</Typography><Typography variant="body2">{sceneTitle(slot.pageId)}</Typography>{slot.pageId&&images[slot.pageId]?<img src={images[slot.pageId]} alt={sceneTitle(slot.pageId)+" representative current preview"}/>:slot.pageId?<Typography variant="caption">Thumbnail pending or unavailable</Typography>:null}<Typography variant="caption" color="text.secondary">{slot.reason}</Typography></Box>)}</Box>)}</Box>}
    <Typography variant="caption" color="text.secondary">The thumbnails depict current representative content, not future forecasts, sky readings or display operation.</Typography>
  </Box>;
}
