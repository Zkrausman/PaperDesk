import {useEffect,useState} from "react";
import {Button,Stack,TextField,Typography} from "@mui/material";
import {boundedFile,safeZone} from "./parity.ts";
import {uploadLocal,type RunLocal} from "./local.ts";
import type {CachedContent} from "./hooks.ts";
import type {ScenePatch} from "./model.ts";
import {calendarStatusText} from "../../web/calendar-status.mjs";

export function WeatherImport({content,disabled,runLocal,refresh}:{content:CachedContent|null;disabled:boolean;runLocal:RunLocal;refresh:()=>void}){
  const [file,setFile]=useState<File|null>(null),[status,setStatus]=useState("");
  if(!content?.office)return <Typography variant="caption">Local provider settings unavailable. Import is disabled until metadata loads.</Typography>;
  if(content?.office?.weatherProvider==="nws")return <Typography variant="caption">Select manual mode in the shared office settings to import a forecast.</Typography>;
  async function apply(){if(!boundedFile(file||undefined,32768)){setStatus("Choose a nonempty local forecast JSON up to 32 KiB.");return;}
    try{await runLocal(()=>uploadLocal("/api/weather",file!));setFile(null);refresh();setStatus("Local forecast imported.");}catch{refresh();setStatus("Forecast import failed. Verify the JSON format and manual provider mode.");}
  }
  return <Stack spacing={1}><label className="pd-import-label">Local forecast JSON (32 KiB)<input type="file" accept=".json,application/json" disabled={disabled} onChange={e=>{setFile(e.target.files?.[0]||null);e.target.value="";}}/></label>{file&&<Typography variant="caption">{file.size} bytes selected</Typography>}<Button variant="outlined" disabled={disabled||!file} onClick={()=>void apply()}>Import forecast</Button><Typography role="status" variant="caption">{status}</Typography></Stack>;
}

export function CalendarImport({content,disabled,runLocal,refresh,edit}:{content:CachedContent|null;disabled:boolean;runLocal:RunLocal;refresh:()=>void;edit:(patch:ScenePatch)=>void}){
  const savedZone=typeof content?.calendar?.zone==="string"?content.calendar.zone:"";
  const [zone,setZone]=useState(savedZone),[file,setFile]=useState<File|null>(null),[status,setStatus]=useState("");
  useEffect(()=>{if(savedZone)setZone(savedZone);},[savedZone]);
  const subscription=content?.calendar?.source==="subscription";
  disabled=disabled||!content?.calendar;
  async function apply(){const timezone=zone.trim();if(subscription||!boundedFile(file||undefined,1024*1024)||!safeZone(timezone)){setStatus("Choose a local ICS file up to 1 MiB and an explicit IANA timezone.");return;}
    try{await runLocal(()=>uploadLocal("/api/calendar?zone="+encodeURIComponent(timezone),file!));edit({useCalendar:true});setFile(null);refresh();setStatus("Local snapshot imported and selected for this page.");}catch{refresh();setStatus("Calendar import failed. Verify the snapshot and timezone; last-good data remains protected by the host.");}
  }
  return <Stack spacing={1}>
    {!content?.calendar?<Typography variant="caption">Calendar metadata unavailable. Import is disabled until metadata loads.</Typography>:subscription?<Typography variant="caption">Read-only local subscription is active. Manual import is disabled until host restart without subscription flags.</Typography>:<>
      <TextField size="small" label="Calendar IANA timezone" value={zone} disabled={disabled} autoComplete="off" onChange={e=>setZone(e.target.value)}/>
      <label className="pd-import-label">Local ICS file (1 MiB)<input type="file" accept=".ics,text/calendar" disabled={disabled} onChange={e=>{setFile(e.target.files?.[0]||null);e.target.value="";}}/></label>
      {file&&<Typography variant="caption">{file.size} bytes selected</Typography>}
      <Button variant="outlined" disabled={disabled||!file} onClick={()=>void apply()}>Replace calendar snapshot</Button>
    </>}
    <Typography variant="caption" role="status">{status||calendarStatusText(content?.calendar)}</Typography>
  </Stack>;
}
