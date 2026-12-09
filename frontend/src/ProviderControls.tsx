import {useEffect,useState} from "react";
import {Box,Button,FormControlLabel,Stack,Switch,TextField,Typography} from "@mui/material";
import {DateField,SelectField} from "./controls.tsx";
import {officePayload,skyPayload,type OfficeView,type SkyView} from "./parity.ts";
import {putLocal,type RunLocal} from "./local.ts";
import type {CachedContent} from "./hooks.ts";
import {skyStatusText} from "../../web/sky-status.mjs";

type OfficeDraft={city:string;postalCode:string;lat:string;lon:string;zone:string;provider:string};
function fromOffice(p:OfficeView|undefined):OfficeDraft{return {city:p?.city||"",postalCode:p?.postalCode||"",lat:p?.configured?String(p.latitude):"",lon:p?.configured?String(p.longitude):"",zone:p?.zone||"",provider:p?.weatherProvider||"manual"};}
export function OfficeControls({content,disabled,runLocal,refresh}:{content:CachedContent|null;disabled:boolean;runLocal:RunLocal;refresh:()=>void}){
  const profile=content?.office as unknown as OfficeView|undefined;
  disabled=disabled||!profile;
  const [draft,setDraft]=useState(()=>fromOffice(profile));
  const [confirm,setConfirm]=useState<"save"|"clear"|"">("");
  const [status,setStatus]=useState("");
  const key=JSON.stringify(profile||null);
  useEffect(()=>{setDraft(fromOffice(profile));setConfirm("");},[key]);
  async function apply(clear:boolean){
    let payload:OfficeView;
    try{payload=officePayload(draft,clear);}catch(e){setStatus(e instanceof Error?e.message:"Invalid location.");return;}
    try{
      const saved=await runLocal(()=>putLocal("/api/office",payload)) as OfficeView;
      setDraft(fromOffice(saved));setConfirm("");refresh();
      setStatus(clear?"Shared location cleared; public forecast disabled.":"Shared location saved locally.");
    }catch{refresh();setStatus("Could not verify the office save. Check the refreshed profile before retrying.");}
  }
  const field=(key:keyof OfficeDraft,value:string)=>setDraft(d=>({...d,[key]:value}));
  return <details className="pd-disclosure"><summary>Shared office location & forecast provider</summary><Stack spacing={1.5} sx={{pt:1}}>
    <Typography variant="caption" color="text.secondary">{profile?.configured?`Saved locally · ${profile.city} · ${profile.zone}`:profile?"No shared location saved.":"Office profile unavailable; editing is disabled until local metadata loads."}</Typography>
    <TextField size="small" label="City display label" value={draft.city} disabled={disabled} autoComplete="off" onChange={e=>field("city",e.target.value)}/>
    <TextField size="small" label="Optional ZIP" value={draft.postalCode} disabled={disabled} autoComplete="off" onChange={e=>field("postalCode",e.target.value)} slotProps={{htmlInput:{maxLength:5,inputMode:"numeric"}}}/>
    <Box className="pd-two-fields"><TextField size="small" label="Latitude" type="number" value={draft.lat} disabled={disabled} onChange={e=>field("lat",e.target.value)}/><TextField size="small" label="Longitude" type="number" value={draft.lon} disabled={disabled} onChange={e=>field("lon",e.target.value)}/></Box>
    <TextField size="small" label="IANA timezone" value={draft.zone} disabled={disabled} autoComplete="off" placeholder="UTC" onChange={e=>field("zone",e.target.value)}/>
    <SelectField label="Weather provider" value={draft.provider} disabled={disabled} onChange={v=>field("provider",v)} items={[{value:"manual",label:"Manual local forecast (offline)"},{value:"nws",label:"Public US National Weather Service"}]}/>
    <Typography variant="caption" color="text.secondary">NWS opt-in sends rounded city-level coordinates to the fixed public forecast API only. No ZIP, city label, account or credentials are sent. No network request occurs just by editing these controls.</Typography>
    <Stack direction="row" spacing={1}><Button variant="contained" disabled={disabled} onClick={()=>draft.provider==="nws"?setConfirm("save"):void apply(false)}>Save location</Button><Button color="error" disabled={disabled} onClick={()=>setConfirm("clear")}>Clear / go offline</Button></Stack>
    {confirm&&<Box className="pd-inline-confirm"><Typography variant="body2">{confirm==="save"?"Enable public NWS forecasts for the selected city-level coordinates?":"Clear shared location and disable live weather?"}</Typography><Stack direction="row"><Button onClick={()=>setConfirm("")}>Cancel</Button><Button variant="contained" disabled={disabled} onClick={()=>void apply(confirm==="clear")}>Confirm</Button></Stack></Box>}
    <Typography role="status" variant="caption">{status}</Typography>
  </Stack></details>;
}

export function SkyProviderControls({content,disabled,runLocal,refresh}:{content:CachedContent|null;disabled:boolean;runLocal:RunLocal;refresh:()=>void}){
  const saved=content?.skySettings as unknown as SkyView|undefined;
  disabled=disabled||!saved;
  const [enabled,setEnabled]=useState(!!saved?.enabled),[observation,setObservation]=useState(saved?.observation||"21:00"),[date,setDate]=useState(saved?.date||""),[contact,setContact]=useState("");
  const [confirm,setConfirm]=useState<"save"|"clear"|"">(""),[status,setStatus]=useState("");
  const [contactSaved,setContactSaved]=useState(!!saved?.contactSaved);
  const key=JSON.stringify(saved||null);
  useEffect(()=>{setEnabled(!!saved?.enabled);setObservation(saved?.observation||"21:00");setDate(saved?.date||"");setContactSaved(!!saved?.contactSaved);setContact("");setConfirm("");},[key]);
  async function apply(clear:boolean){
    let payload;
    try{payload=skyPayload({enabled,observation,date,contact},contactSaved,clear);}catch(e){setStatus(e instanceof Error?e.message:"Invalid sky settings.");return;}
    try{
      const result=await runLocal(()=>putLocal("/api/sky/settings",payload)) as SkyView;
      setEnabled(!!result.enabled);setObservation(result.observation);setDate(result.date||"");setContactSaved(!!result.contactSaved);setContact("");setConfirm("");refresh();
      setStatus(clear?"Official sky data disabled; contact cleared.":"Private sky settings saved locally.");
    }catch{setContact("");refresh();setStatus("Could not verify the sky settings save. Check refreshed settings before retrying.");}
  }
  return <Stack spacing={1.5}>
    {!saved&&<Typography variant="caption">Saved sky settings unavailable. Editing is disabled until local metadata loads.</Typography>}
    <TextField size="small" type="time" label="Observation time (local)" value={observation} disabled={disabled} slotProps={{inputLabel:{shrink:true}}} onChange={e=>setObservation(e.target.value)}/>
    <DateField label="Pin observation date" value={date} disabled={disabled} onChange={setDate}/>
    <FormControlLabel control={<Switch checked={enabled} disabled={disabled} onChange={e=>setEnabled(e.target.checked)}/>} label="Enable official USNO / JPL data"/>
    <TextField size="small" label="Authorized JPL contact email" type="email" value={contact} disabled={disabled} autoComplete="off" placeholder={contactSaved?"Contact saved · blank keeps it":"Enter authorized contact"} onChange={e=>setContact(e.target.value)}/>
    <Typography variant="caption" color="text.secondary">The server saves contact privately and sends it only to NASA/JPL in the User-Agent when authorized. USNO/JPL use selected city-level coordinates and observation details. The saved address is never returned to the editor.</Typography>
    <Stack direction="row" spacing={1}><Button variant="contained" disabled={disabled} onClick={()=>enabled?setConfirm("save"):void apply(false)}>Save sky settings</Button><Button color="error" disabled={disabled} onClick={()=>setConfirm("clear")}>Disable & clear contact</Button></Stack>
    {confirm&&<Box className="pd-inline-confirm"><Typography variant="body2">{confirm==="save"?"Authorize official sky queries with the selected city-level location and contact?":"Disable official queries and clear saved contact?"}</Typography><Stack direction="row"><Button onClick={()=>setConfirm("")}>Cancel</Button><Button variant="contained" disabled={disabled} onClick={()=>void apply(confirm==="clear")}>Confirm</Button></Stack></Box>}
    <Typography variant="caption" role="status">{status||skyStatusText(content?.skyStatus)}</Typography>
  </Stack>;
}
