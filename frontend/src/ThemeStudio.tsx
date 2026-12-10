import {useEffect,useMemo,useState} from "react";
import {Box,Button,Divider,Paper,Stack,TextField,Typography} from "@mui/material";
import {SelectField} from "./controls.tsx";
import {allThemes,makeCustomTheme,removeTheme,stageTheme,patchScene,type DeviceProfile,type DisplayTheme,type Workspace} from "./model.ts";
import {contrastRatio,roles,themeFile,validateTheme} from "../../web/theme-studio.mjs";
import {useNativeFrame} from "./hooks.ts";

const samples=[{value:"dashboard",label:"Dashboard"},{value:"weather",label:"Weather"},{value:"sky",label:"Astronomy"},{value:"museum",label:"Museum"},{value:"seasonal",label:"Seasonal art"},{value:"ambient",label:"Ambient art"},{value:"generative",label:"Daily art"},{value:"gallery",label:"Gallery"},{value:"custom",label:"Custom widgets"}];
type Role="background"|"text"|"accent"|"secondary";
const labels:Record<Role,string>={background:"Paper / background",text:"Text / primary",accent:"Accent",secondary:"Secondary"};

export default function ThemeStudio({workspace,presets,device,activeId,disabled,onWorkspace,onClose,onDraftChange}:{workspace:Workspace;presets:DisplayTheme[];device:DeviceProfile;activeId:string;disabled:boolean;onWorkspace:(workspace:Workspace)=>void;onClose:()=>void;onDraftChange:(dirty:boolean)=>void}){
  const themes=allThemes(workspace,presets);
  const [draft,setDraft]=useState<DisplayTheme>(()=>({...presets[0]}));
  const [sample,setSample]=useState("dashboard");
  const [status,setStatus]=useState("");
  const [pendingChoice,setPendingChoice]=useState<DisplayTheme|null>(null);
  const [pendingClose,setPendingClose]=useState(false);
  const [deleteConfirm,setDeleteConfirm]=useState(false);
  const [importing,setImporting]=useState(false);
  const staged=themes.find(t=>t.id===draft.id);
  const changed=JSON.stringify(staged)!==JSON.stringify(draft);
  const custom=draft.id.startsWith("custom-");
  const error=validateTheme(draft);
  const payload=useMemo(()=>({theme:draft,sample}),[draft,sample]);
  const preview=useNativeFrame(payload,!error,"theme","/api/theme-preview");
  useEffect(()=>{onDraftChange(changed||importing);},[changed,importing,onDraftChange]);
  useEffect(()=>()=>onDraftChange(false),[onDraftChange]);
  function select(t:DisplayTheme){
    if(changed){setPendingChoice(t);setPendingClose(false);return;}
    setDraft({...t});setDeleteConfirm(false);setStatus("");
  }
  function make(copy:boolean){
    const base=copy?draft:presets[0];
    const theme=makeCustomTheme(workspace,presets,base,copy?base.name+" copy":"Custom theme");
    if(!theme){setStatus("Workspace supports 12 custom themes.");return;}
    if(changed){setPendingChoice(theme);setPendingClose(false);return;}
    setDraft(theme);setDeleteConfirm(false);setStatus("New theme draft · edit and stage before saving.");
  }
  function stage(){
    const result=stageTheme(workspace,presets,draft);
    if(!result.workspace){setStatus(result.error||"Could not stage theme.");return;}
    onWorkspace(result.workspace);setStatus("Theme staged. Save workspace to persist.");
  }
  function apply(to:"page"|"workspace"){
    if(!staged||changed)return;
    onWorkspace(to==="page"?patchScene(workspace,activeId,{themeId:draft.id}):{...workspace,themeDefault:draft.id});
    setStatus(to==="page"?"Applied to selected scene · save workspace":"Applied as workspace default · save workspace");
  }
  function remove(){
    const next=removeTheme(workspace,draft.id);
    if(!next)return;
    onWorkspace(next);setDraft({...presets[0]});setDeleteConfirm(false);
    setStatus("Theme removed from draft; page, default and day/night references repaired.");
  }
  async function importFile(file:File|undefined){
    if(!file||disabled||importing)return;
    if(file.size===0||file.size>4096){setStatus("Choose a theme JSON file up to 4 KiB.");return;}
    if(changed){setStatus("Stage or discard your current theme draft before importing.");return;}
    setImporting(true);
    try{
      const response=await fetch("/api/theme-import",{method:"POST",headers:{"Content-Type":"application/octet-stream"},body:file});
      if(!response.ok)throw new Error("Invalid theme");
      const incoming=await response.json() as DisplayTheme;
      const theme=makeCustomTheme(workspace,presets,incoming,incoming.name);
      if(!theme)throw new Error("Theme capacity");
      setDraft(theme);setStatus("Imported as a new custom draft. Stage it before saving.");
    }catch{setStatus("Could not import the theme. Verify the private 4 KiB file and available theme slots.");}
    finally{setImporting(false);}
  }
  function exportTheme(){
    try{const url=URL.createObjectURL(new Blob([themeFile(draft)],{type:"application/json"}));const a=document.createElement("a");a.href=url;a.download=`paperdesk-${draft.id}.json`;a.click();window.setTimeout(()=>URL.revokeObjectURL(url),2000);}
    catch{setStatus("Fix the theme validation errors before exporting.");}
  }
  function close(){if(changed){setPendingClose(true);setPendingChoice(null);}else onClose();}
  const inkClass=(ink:string)=>device.palette.findIndex(i=>i.hex.toUpperCase()===ink.toUpperCase());
  return <Box component="section" className="pd-theme-workspace">
    <Box className="pd-theme-library">
      <Typography variant="overline" color="text.secondary">Physical display palette</Typography>
      <Typography component="h1" className="pd-editorial-title">Theme Studio</Typography>
      <Typography color="text.secondary" variant="body2">Six pigments. Endless combinations. Select a palette or compose one of your own.</Typography>
      <Stack className="pd-theme-choices" spacing={1} sx={{mt:2}}>
        {themes.map(t=><Button key={t.id} className="pd-theme-choice" variant={t.id===draft.id?"contained":"text"} aria-pressed={t.id===draft.id} disabled={disabled||importing} onClick={()=>select(t)}>
          <span className="pd-theme-mini">{(roles as Role[]).map(r=><span key={r} className={`pd-ink ink-${inkClass(t[r])}`}/>)}</span><span>{t.name}</span>
        </Button>)}
      </Stack>
      <Divider sx={{my:2}}/>
      <Stack spacing={1}><Button variant="outlined" disabled={disabled||importing} onClick={()=>make(false)}>New custom theme</Button><Button disabled={disabled||importing} onClick={()=>make(true)}>Duplicate selected</Button><label className="pd-import-label">Import theme (4 KiB)<input type="file" accept=".json,application/json" disabled={disabled||importing} onChange={e=>{const file=e.target.files?.[0];e.target.value="";void importFile(file);}}/></label></Stack>
    </Box>
    <Box className="pd-theme-art">
      <Box className="pd-preview-head"><Box><Typography variant="overline" color="text.secondary">Native sample</Typography><Typography className="pd-editorial-title" component="h2">{draft.name||"Untitled theme"}</Typography></Box><Button onClick={close} disabled={disabled||importing}>Back to scenes</Button></Box>
      <Box className="pd-frame pd-theme-frame">{preview.ready&&preview.frame?<img src={preview.frame.url} alt={`Native six-ink sample of ${draft.name}`}/>:<Typography className="pd-preview-message" align="center" role="status">{error?"Choose readable ink roles to render":preview.status==="error"?"Local sample unavailable":"Preparing native theme sample…"}</Typography>}</Box>
      <Box className="pd-theme-sample-control"><SelectField label="Sample layout" value={sample} items={samples} onChange={setSample}/><Typography variant="caption" color="text.secondary">800 × 480 · synthetic samples / verified art · no physical refresh</Typography></Box>
      {(pendingChoice||pendingClose)&&<Box className="pd-inline-confirm" role="status"><Typography>Discard the unstaged theme draft?</Typography><Stack direction="row" spacing={1}><Button onClick={()=>{setPendingChoice(null);setPendingClose(false);}}>Keep editing</Button><Button color="warning" variant="contained" onClick={()=>{if(pendingClose){onClose();return;}if(pendingChoice)setDraft({...pendingChoice});setPendingChoice(null);setDeleteConfirm(false);}}>Discard draft</Button></Stack></Box>}
    </Box>
    <Paper className="pd-theme-inspector" component="aside" aria-label="Theme role inspector">
      <Stack spacing={2}>
        <Box><Typography variant="overline" color="text.secondary">{custom?"Custom palette":"Read-only preset"}</Typography><Typography variant="h2">Ink roles</Typography></Box>
        <TextField label="Theme name" value={draft.name} disabled={!custom||disabled||importing} onChange={e=>setDraft(t=>({...t,name:e.target.value}))} helperText="1–40 printable characters"/>
        {(roles as Role[]).map(role=><Box key={role}><Typography variant="subtitle2">{labels[role]}</Typography><Box className="pd-ink-choices" role="group" aria-label={labels[role]}>{device.palette.map((ink,i)=><button type="button" key={ink.name} className={`pd-ink-choice ink-${i}`} title={ink.name} aria-label={`${labels[role]}: ${ink.name}`} aria-pressed={draft[role].toUpperCase()===ink.hex.toUpperCase()} disabled={!custom||disabled||importing} onClick={()=>setDraft(t=>({...t,[role]:ink.hex.toUpperCase()}))}/>)}</Box></Box>)}
        <Box className="pd-contrast"><Typography variant="caption">Text {contrastRatio(draft.text,draft.background).toFixed(1)}:1 · Accent {contrastRatio(draft.accent,draft.background).toFixed(1)}:1 · Secondary {contrastRatio(draft.secondary,draft.background).toFixed(1)}:1</Typography><Typography variant="caption" color={error?"error":"success.main"} role="status">{error||"Contrast targets met"}</Typography></Box>
        <Button variant="contained" disabled={disabled||importing||!custom||!!error||!changed} onClick={stage}>Stage custom theme</Button>
        <Stack direction="row" spacing={1}><Button disabled={!staged||changed||disabled||importing} onClick={()=>apply("page")}>Apply to scene</Button><Button disabled={!staged||changed||disabled||importing} onClick={()=>apply("workspace")}>Set default</Button></Stack>
        <Stack direction="row" spacing={1}><Button disabled={!!error||importing} onClick={exportTheme}>Export JSON</Button><Button disabled={!staged||!changed||disabled} onClick={()=>{if(staged)setDraft({...staged});}}>Reset draft</Button></Stack>
        {custom&&staged&&<><Button color="error" disabled={disabled||importing||changed} onClick={()=>setDeleteConfirm(true)}>Delete custom theme</Button>{deleteConfirm&&<Box className="pd-inline-confirm"><Typography variant="body2">Remove this palette and reset every page, default and day/night reference?</Typography><Stack direction="row" spacing={1}><Button onClick={()=>setDeleteConfirm(false)}>Cancel</Button><Button color="error" variant="contained" disabled={disabled||importing} onClick={remove}>Confirm delete</Button></Stack></Box>}</>}
        <Typography variant="caption" role="status" color="text.secondary">{status|| (changed?"Unstaged theme draft":"Ready · physical palette only")}</Typography>
      </Stack>
    </Paper>
  </Box>;
}
