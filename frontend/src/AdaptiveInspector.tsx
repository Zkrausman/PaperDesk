import {useEffect,useRef,useState} from "react";
import {Box,Button,Checkbox,FormControlLabel,Stack,Switch,TextField,Typography} from "@mui/material";
import {SelectField} from "./controls.tsx";
import {checkedAdaptive,defaultAdaptive,updateRule} from "./parity.ts";
import {formatMinutes,timeMinutes} from "../../web/adaptive-scenes.mjs";
import {requestJSON} from "./api.ts";
import type {AdaptiveSchedule,AdaptiveRule,Workspace} from "./model.ts";

export default function AdaptiveInspector({workspace,activeId,officeConfigured,disabled,onChange}:{workspace:Workspace;activeId:string;officeConfigured:boolean;disabled:boolean;onChange:(schedule:AdaptiveSchedule|null)=>void}){
  const schedule=workspace.rotation.adaptive;
  const ids=workspace.rotation.pageIds;
  const options=ids.map(id=>({value:id,label:workspace.scenes.find(s=>s.id===id)?.title||id}));
  const [zone,setZone]=useState(schedule?.zone||"");
  const [status,setStatus]=useState("");
  const [testing,setTesting]=useState(false);
  const testRequest=useRef<AbortController|null>(null);
  const testKey=JSON.stringify([schedule,ids]);
  useEffect(()=>{testRequest.current?.abort();testRequest.current=null;setTesting(false);return ()=>testRequest.current?.abort();},[testKey]);
  useEffect(()=>setZone(schedule?.zone||""),[schedule?.zone]);
  function commit(next:AdaptiveSchedule){try{onChange(checkedAdaptive(next,ids));setStatus("Adaptive schedule staged.");}catch(e){setStatus(e instanceof Error?e.message:"Invalid adaptive schedule.");}}
  function rule(index:number,patch:Partial<AdaptiveRule>){if(!schedule)return;try{onChange(updateRule(schedule,index,patch,ids));setStatus("Rule staged.");}catch(e){setStatus(e instanceof Error?e.message:"Invalid rule.");}}
  function reorder(i:number,direction:number){if(!schedule)return;const to=i+direction;if(to<0||to>=schedule.rules.length)return;const next=[...schedule.rules];[next[i],next[to]]=[next[to],next[i]];commit({...schedule,rules:next});}
  async function test(){
    if(!schedule||testing)return;const controller=new AbortController();testRequest.current=controller;setTesting(true);
    try{
      const value=await requestJSON("/api/adaptive-preview",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({schedule,pageIds:ids}),signal:controller.signal}) as {pageId?:string;rule?:number;daylight?:string;reason?:string};
      if(controller.signal.aborted)return;
      setStatus(`${workspace.scenes.find(s=>s.id===value.pageId)?.title||"No candidate"} · ${value.rule!==undefined&&value.rule>=0?"rule "+(value.rule+1):"fallback"} · ${value.daylight||"unknown daylight"} · local evaluation only`);
    }catch{if(!controller.signal.aborted)setStatus("Adaptive evaluation unavailable; no preview page was changed.");}finally{if(testRequest.current===controller){testRequest.current=null;setTesting(false);}}
  }
  return <Stack spacing={1.5}>
    <FormControlLabel control={<Switch checked={!!schedule} disabled={disabled} onChange={e=>{if(e.target.checked)onChange(defaultAdaptive(ids,activeId,officeConfigured?"office":"UTC"));else onChange(null);}}/>} label="Use adaptive scenes"/>
    {schedule&&<>
      <TextField size="small" label="Rule timezone (office or IANA)" value={zone} disabled={disabled} onChange={e=>setZone(e.target.value)} onBlur={()=>{if(zone!==schedule.zone){commit({...schedule,zone:zone.trim()});setZone(schedule.zone);}}}/>
      <SelectField label="Fallback scene" value={schedule.fallback} items={options} disabled={disabled} onChange={fallback=>commit({...schedule,fallback})}/>
      {schedule.rules.map((r,i)=><Box key={i} className="pd-adaptive-rule">
        <Box className="pd-section-heading"><Typography variant="subtitle2">Rule {i+1}</Typography><Stack direction="row"><Button size="small" aria-label={`Move rule ${i+1} earlier`} disabled={disabled||i===0} onClick={()=>reorder(i,-1)}>↑</Button><Button size="small" aria-label={`Move rule ${i+1} later`} disabled={disabled||i===schedule.rules.length-1} onClick={()=>reorder(i,1)}>↓</Button><Button size="small" aria-label={`Remove rule ${i+1}`} color="error" disabled={disabled||schedule.rules.length===1} onClick={()=>commit({...schedule,rules:schedule.rules.filter((_,j)=>i!==j)})}>×</Button></Stack></Box>
        <SelectField label={`Rule ${i+1} scene`} value={r.pageId} items={options} disabled={disabled} onChange={pageId=>rule(i,{pageId})}/>
        <SelectField label={`Rule ${i+1} condition`} value={r.mode} items={[{value:"time",label:"Local time window"},{value:"daylight",label:"Sun above horizon"},{value:"dark",label:"Sun below horizon"}]} disabled={disabled} onChange={mode=>rule(i,{mode:mode as AdaptiveRule["mode"],start:mode==="time"?540:0,end:mode==="time"?1020:0})}/>
        {r.mode==="time"&&<Box className="pd-two-fields">{(["start","end"] as const).map(key=><TextField key={key} size="small" type="time" label={key==="start"?"Start":"End"} value={formatMinutes(r[key])} disabled={disabled} slotProps={{inputLabel:{shrink:true}}} onChange={e=>{const n=timeMinutes(e.target.value);if(n!==null)rule(i,{[key]:n});}}/>)}</Box>}
        <Box className="pd-weekdays">{["Sun","Mon","Tue","Wed","Thu","Fri","Sat"].map((day,j)=><label key={day}><Checkbox size="small" checked={!!(r.days&(1<<j))} disabled={disabled} slotProps={{input:{"aria-label":`Rule ${i+1} ${day}`}}} onChange={e=>rule(i,{days:e.target.checked?r.days|(1<<j):r.days&~(1<<j)})}/>{day}</label>)}</Box>
      </Box>)}
      <Button variant="outlined" disabled={disabled||schedule.rules.length>=8} onClick={()=>commit({...schedule,rules:[...schedule.rules,{pageId:activeId,mode:"time",days:127,start:540,end:1020}]})}>＋ Add rule</Button>
      <Button disabled={testing||disabled} onClick={()=>void test()}>Test now · no display change</Button>
    </>}
    <Typography variant="caption" role="status" color="text.secondary">{status||"First matching rule wins. Overnight windows start on the selected day; missing daylight uses fallback."}</Typography>
  </Stack>;
}
