import {useCallback,useEffect,useMemo,useRef,useState,type ReactNode} from "react";
import {Alert,AppBar,Box,Button,Chip,CssBaseline,Divider,FormControl,FormControlLabel,InputLabel,NativeSelect,Paper,Stack,Switch,TextField,ThemeProvider,Toolbar,Typography,createTheme} from "@mui/material";
import {allThemes,friendlyKind,moveScene,ORIGINAL_THEME,patchScene,renderPayload,setScheduleTheme,themeIdFor,titleValid,toggleSchedule,type DeviceProfile,type DisplayMode,type DisplayTheme,type Scene,type SolarPhase,type Workspace} from "./model.ts";
import {loadStudio,localSolar,RequestFailure,saveStudio} from "./api.ts";
import {nativePNG} from "./native.ts";
import "./studio.css";

type EditorMode="light"|"dark";
const preferenceKey="paperdesk-editor-theme";
function readMode():EditorMode { try{return localStorage.getItem(preferenceKey)==="dark"?"dark":"light";}catch{return "light";} }
function editorTheme(mode:EditorMode) {
  const dark=mode==="dark";
  return createTheme({
    palette:{mode,primary:{main:dark?"#adc9c2":"#315751"},secondary:{main:dark?"#e6bb82":"#865b32"},background:{default:dark?"#141b1b":"#f0eee8",paper:dark?"#202a29":"#faf8f2"},text:{primary:dark?"#f3f0e8":"#24312f",secondary:dark?"#adbcb7":"#596a64"},divider:dark?"#3e4c48":"#d4dbd2"},
    shape:{borderRadius:14},
    typography:{fontFamily:'Inter, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif',h1:{fontSize:"1.75rem",fontWeight:650,letterSpacing:"-.045em"},h2:{fontSize:"1.3rem",fontWeight:650},button:{textTransform:"none",fontWeight:600}},
    components:{MuiButton:{defaultProps:{disableElevation:true,disableRipple:true}},MuiPaper:{defaultProps:{variant:"outlined"}}}
  });
}

function SelectField({label,value,onChange,items,disabled=false}:{label:string;value:string;onChange:(value:string)=>void;items:{value:string;label:string}[];disabled?:boolean}){
  return <FormControl fullWidth variant="standard" disabled={disabled}>
    <InputLabel shrink>{label}</InputLabel>
    <NativeSelect value={value} onChange={event=>onChange(event.target.value)} inputProps={{"aria-label":label}}>
      {items.map(item=><option key={item.value} value={item.value}>{item.label}</option>)}
    </NativeSelect>
  </FormControl>;
}

function Section({eyebrow,title,children}:{eyebrow?:string;title:string;children:ReactNode}){
  return <Stack spacing={1.6}>
    <Box>{eyebrow&&<Typography variant="overline" color="text.secondary">{eyebrow}</Typography>}<Typography component="h2" variant="h2">{title}</Typography></Box>
    {children}
  </Stack>
}

function NativePreview({doc,scene,presets,phase,displayMode,device,onNext}:{doc:Workspace;scene:Scene;presets:DisplayTheme[];phase:SolarPhase;displayMode:DisplayMode;device:DeviceProfile;onNext:()=>void}){
  const [frame,setFrame]=useState<{url:string;blob:Blob;key:string}|null>(null);
  const [status,setStatus]=useState<"loading"|"ready"|"error">("loading");
  const [epoch,refresh]=useState(0);
  const payload=useMemo(()=>{try{return renderPayload(doc,scene,presets,displayMode,phase);}catch{return null;}},[doc,scene,presets,displayMode,phase]);
  const key=useMemo(()=>JSON.stringify([payload,epoch]),[payload,epoch]);
  const [present,setPresent]=useState(false);
  const dialogRef=useRef<HTMLDialogElement>(null);
  const presentButton=useRef<HTMLButtonElement>(null);
  useEffect(()=>{
    const controller=new AbortController();let ownedURL:string|undefined;
    setStatus("loading");setFrame(null);
    if(!payload||!titleValid(scene.title)){setStatus("error");return ()=>controller.abort();}
    const timer=window.setTimeout(async()=>{
      try{
        const blob=await nativePNG(payload,controller.signal);
        if(controller.signal.aborted)return;
        ownedURL=URL.createObjectURL(blob);
        setFrame({url:ownedURL,blob,key});setStatus("ready");
      }catch{if(!controller.signal.aborted)setStatus("error");}
    },140);
    return ()=>{controller.abort();window.clearTimeout(timer);if(ownedURL)URL.revokeObjectURL(ownedURL);};
  },[key,payload,scene.title]);
  useEffect(()=>{
    const dialog=dialogRef.current;
    if(!dialog)return;
    if(present&&!dialog.open)dialog.showModal();
    if(!present&&dialog.open)dialog.close();
  },[present]);
  const ready=status==="ready" && frame?.key===key;
  function download(){
    if(!ready||!frame)return;
    const a=document.createElement("a");a.href=frame.url;a.download=`paperdesk-${scene.id}-800x480.png`;a.click();
  }
  return <Paper component="section" className="pd-preview" aria-label="Native display preview">
    <Stack spacing={2}>
      <Box className="pd-preview-head">
        <Box><Typography variant="overline" color="text.secondary">Live display preview</Typography><Typography component="h1" variant="h1">{scene.title||"Untitled scene"}</Typography></Box>
        <Chip label={ready?"Native frame ready":status==="error"?"Preview unavailable":"Rendering…"} color={ready?"success":status==="error"?"error":"default"} role="status"/>
      </Box>
      <Box className="pd-frame" aria-busy={!ready&&status!=="error"}>
        {ready&&frame?<img src={frame.url} alt={`${scene.title}, exact 800 by 480 six-ink display preview`}/>:<Stack className="pd-preview-message" spacing={1} role="status">
          {status!=="error"&&<span className="pd-spinner" aria-hidden="true"/>}
          <Typography color="text.secondary" align="center">{status==="error"?"Could not render the selected scene. Check its title and local content in the classic editor.":"Preparing native preview"}</Typography>
        </Stack>}
      </Box>
      <Box className="pd-preview-foot"><Typography variant="caption" color="text.secondary">{device.name} · 800 × 480 · Full refresh only</Typography><Box className="pd-inks" aria-label="Physical six-ink palette">{device.palette.map((ink,i)=><Box key={ink.name} title={ink.name} aria-label={ink.name} className={"pd-ink ink-"+i}/>)}</Box></Box>
      <Stack direction="row" sx={{flexWrap:"wrap",gap:1}}>
        <Button variant="contained" disabled={!ready} onClick={download}>Download PNG</Button>
        <Button variant="outlined" onClick={()=>refresh(n=>n+1)}>Refresh preview</Button>
        <Button ref={presentButton} variant="outlined" onClick={()=>setPresent(true)} aria-haspopup="dialog">Present</Button>
        <Button onClick={onNext}>Next scene</Button>
      </Stack>
      <Typography variant="caption" color="text.secondary">Native PNG bytes are preserved; SVG frames use the existing six-ink export quantizer. No panel refresh or device connection occurs.</Typography>
    </Stack>
    <dialog ref={dialogRef} className="pd-present" aria-label="Full-screen native preview" onCancel={()=>setPresent(false)} onClose={()=>{setPresent(false);presentButton.current?.focus();}}>
      <Box className="pd-present-content">
        <Box className="pd-preview-head"><Typography component="h2" variant="h2">{scene.title||"Untitled scene"}</Typography><Button onClick={()=>setPresent(false)} autoFocus>Exit presentation · Esc</Button></Box>
        <Box className="pd-frame">{ready&&frame?<img src={frame.url} alt={scene.title}/>:<Typography role="status">Native preview unavailable</Typography>}</Box>
        <Typography variant="caption" color="text.secondary">Native 800 × 480 · No physical device connection</Typography>
      </Box>
    </dialog>
  </Paper>;
}

export default function App(){
  const [mode,setMode]=useState<EditorMode>(readMode);
  const theme=useMemo(()=>editorTheme(mode),[mode]);
  const [device,setDevice]=useState<DeviceProfile|null>(null);
  const [presets,setPresets]=useState<DisplayTheme[]>([]);
  const [saved,setSaved]=useState<Workspace|null>(null);
  const [draft,setDraft]=useState<Workspace|null>(null);
  const [activeId,setActiveId]=useState("");
  const [state,setState]=useState<"loading"|"ready"|"error">("loading");
  const [saveError,setSaveError]=useState("");
  const [saving,setSaving]=useState(false);
  const savingRef=useRef(false);
  const [previewMode,setPreviewMode]=useState<DisplayMode>("auto");
  const [solar,setSolar]=useState<{phase:SolarPhase;reason:string}>({phase:"day",reason:"Local solar status not yet checked; day fallback"});
  const [reloadEpoch,reload]=useState(0);
  useEffect(()=>{try{localStorage.setItem(preferenceKey,mode);}catch{}},[mode]);
  useEffect(()=>{
    const controller=new AbortController();
    setState("loading");
    loadStudio(controller.signal).then(result=>{
      if(controller.signal.aborted)return;
      setDevice(result.device);setPresets(result.presets);setSaved(result.workspace);setDraft(result.workspace);
      setActiveId(result.workspace.rotation.pageIds[0]);setSaveError("");setState("ready");
    }).catch(()=>{if(!controller.signal.aborted)setState("error");});
    return ()=>controller.abort();
  },[reloadEpoch]);
  const scheduled=draft?.themeSchedule?.enabled===true;
  useEffect(()=>{
    if(!scheduled)return;
    const controller=new AbortController();
    const check=async()=>{try{const result=await localSolar(controller.signal);if(!controller.signal.aborted)setSolar(result);}catch{if(!controller.signal.aborted)setSolar({phase:"day",reason:"Local solar status unavailable; using day fallback"});}};
    void check();const timer=window.setInterval(check,60000);
    return ()=>{controller.abort();window.clearInterval(timer);};
  },[scheduled]);
  const dirty=draft!==null&&saved!==null&&JSON.stringify(draft)!==JSON.stringify(saved);
  const valid=draft?.scenes.every(scene=>titleValid(scene.title))===true;
  const save=useCallback(async()=>{
    if(!draft||!dirty||!valid||savingRef.current)return;
    savingRef.current=true;setSaving(true);setSaveError("");
    try{
      const result=await saveStudio(draft);
      setSaved(result);setDraft(result);
    }catch(error){
      setSaveError(error instanceof RequestFailure&&error.status===409?"Saved workspace changed elsewhere. Your edits remain here. Export or review them before reloading the classic editor.":"Could not save the workspace. Your draft remains here; check the local host and try again.");
    }finally{savingRef.current=false;setSaving(false);}
  },[draft,dirty,valid]);
  useEffect(()=>{
    const key=(event:KeyboardEvent)=>{if((event.ctrlKey||event.metaKey)&&event.key.toLowerCase()==="s"){event.preventDefault();void save();}};
    const unload=(event:BeforeUnloadEvent)=>{if(dirty||savingRef.current){event.preventDefault();event.returnValue="";}};
    window.addEventListener("keydown",key);window.addEventListener("beforeunload",unload);
    return ()=>{window.removeEventListener("keydown",key);window.removeEventListener("beforeunload",unload);};
  },[save,dirty]);
  const scene=draft?.scenes.find(s=>s.id===activeId);
  function edit(patch:Partial<Pick<Scene,"title"|"themeId"|"showHeader"|"showFooter">>){
    if(savingRef.current)return;setDraft(w=>w?patchScene(w,activeId,patch):w);
  }
  function move(dir:-1|1){if(!savingRef.current)setDraft(w=>w?moveScene(w,activeId,dir):w);}
  function downloadDraft(){
    if(!draft)return;
    const url=URL.createObjectURL(new Blob([JSON.stringify(draft,null,2)],{type:"application/json"}));
    const a=document.createElement("a");a.href=url;a.download="paperdesk-unsaved-draft.json";a.click();window.setTimeout(()=>URL.revokeObjectURL(url),2000);
  }
  function next(){if(!draft)return;const ids=draft.rotation.pageIds;setActiveId(ids[(ids.indexOf(activeId)+1)%ids.length]);}
  const range=draft?allThemes(draft,presets):[];
  const options=[{value:ORIGINAL_THEME,label:"Original display inks"},...range.map(t=>({value:t.id,label:t.name}))];
  const idx=draft?.rotation.pageIds.indexOf(activeId)??-1;
  return <ThemeProvider theme={theme}><CssBaseline/><Box className="pd-shell">
    <AppBar position="static" color="transparent" elevation={0} className="pd-topbar">
      <Toolbar className="pd-toolbar">
        <Box className="pd-brand"><Box className="pd-logo" aria-hidden="true">P</Box><Box><Typography variant="h2">PaperDesk</Typography><Typography variant="caption" color="text.secondary">NEXT STUDIO · LOCAL PREVIEW</Typography></Box></Box>
        <Box className="pd-top-actions">
          <Chip size="small" label={saving?"Saving…":dirty?"Unsaved changes":state==="ready"?"Saved workspace":"Local workspace"} color={dirty?"warning":"default"} role="status"/>
          <Button onClick={()=>setMode(m=>m==="dark"?"light":"dark")} aria-pressed={mode==="dark"}>{mode==="dark"?"Light editor":"Dark editor"}</Button>
          <Button href="/" variant="outlined">Classic editor · all tools</Button>
          <Button onClick={()=>void save()} variant="contained" disabled={!dirty||!valid||saving}>Save workspace</Button>
        </Box>
      </Toolbar>
    </AppBar>
    {state==="loading"?<Box className="pd-centered"><span className="pd-spinner" aria-hidden="true"/><Typography role="status">Loading local workspace…</Typography></Box>:state==="error"||!draft||!scene||!device?
      <Box className="pd-centered"><Alert severity="error">The local editor could not load its configuration. Check the host and your saved workspace; do not delete private files.</Alert><Button onClick={()=>reload(n=>n+1)}>Retry</Button><Button href="/">Open classic editor</Button></Box>:
      <Box component="main" className="pd-workspace">
        <Paper component="nav" className="pd-sidebar" aria-label="Scenes">
          <Stack spacing={2}>
            <Section eyebrow="Workspace" title="Scenes">
              <Typography variant="body2" color="text.secondary">Select and arrange any saved scene.</Typography>
              <Stack spacing={1}>
                {draft.rotation.pageIds.map((id,i)=>{
                  const item=draft.scenes.find(s=>s.id===id)!;
                  return <Button key={id} onClick={()=>setActiveId(id)} fullWidth variant={id===activeId?"contained":"outlined"} aria-pressed={id===activeId} className="pd-scene">
                    <Box className="pd-scene-number">{String(i+1).padStart(2,"0")}</Box>
                    <Box className="pd-scene-text"><Typography variant="body2" sx={{fontWeight:650}}>{item.title||"Untitled"}</Typography><Typography variant="caption">{friendlyKind(item.kind)}</Typography></Box>
                  </Button>;
                })}
              </Stack>
            </Section>
            <Divider/>
            <Stack direction="row" sx={{gap:1}}><Button disabled={idx<=0||saving} onClick={()=>move(-1)} variant="outlined">Earlier</Button><Button disabled={idx>=draft.rotation.pageIds.length-1||saving} onClick={()=>move(1)} variant="outlined">Later</Button></Stack>
            <Alert severity="info">This migration slice edits existing scenes. Use the classic editor for adding scenes, widgets, gallery, calendar, weather, setup and restore.</Alert>
          </Stack>
        </Paper>
        <NativePreview doc={draft} scene={scene} presets={presets} phase={solar.phase} displayMode={previewMode} device={device} onNext={next}/>
        <Paper component="aside" className="pd-inspector" aria-label="Scene and display configuration">
          <Stack spacing={2.5}>
            <Section eyebrow={friendlyKind(scene.kind)} title="Scene appearance">
              <TextField fullWidth label="Page title" value={scene.title} onChange={e=>edit({title:e.target.value})} disabled={saving} error={!titleValid(scene.title)} helperText="1–48 characters"/>
              <FormControlLabel control={<Switch checked={!!scene.showHeader} onChange={e=>edit({showHeader:e.target.checked})} disabled={saving}/>} label="Show header"/>
              <FormControlLabel control={<Switch checked={!!scene.showFooter} onChange={e=>edit({showFooter:e.target.checked})} disabled={saving}/>} label="Show footer"/>
              <SelectField label="Page display theme" value={scene.themeId||""} items={[{value:"",label:"Inherit workspace"},...options]} disabled={saving} onChange={value=>edit({themeId:value})}/>
            </Section>
            <Divider/>
            <Section eyebrow="Physical display · separate from editor mode" title="Workspace theme">
              <SelectField label="Default display theme" value={draft.themeDefault} items={options} disabled={saving} onChange={value=>{if(!savingRef.current)setDraft(w=>w?{...w,themeDefault:value}:w);}}/>
              <FormControlLabel control={<Switch checked={scheduled} disabled={saving} onChange={e=>{if(!savingRef.current)setDraft(w=>w?toggleSchedule(w,e.target.checked):w);}}/>} label="Automatic sunset-to-sunrise theme"/>
              {scheduled&&<>
                <SelectField label="Day palette" value={draft.themeSchedule?.dayTheme||draft.themeDefault} items={options} disabled={saving} onChange={value=>{if(!savingRef.current)setDraft(w=>w?setScheduleTheme(w,"dayTheme",value):w);}}/>
                <SelectField label="Night palette" value={draft.themeSchedule?.nightTheme||"midnight"} items={options} disabled={saving} onChange={value=>{if(!savingRef.current)setDraft(w=>w?setScheduleTheme(w,"nightTheme",value):w);}}/>
                <SelectField label="Display preview phase" value={previewMode} items={[{value:"auto",label:"Auto · local daylight"},{value:"day",label:"Preview day"},{value:"night",label:"Preview night"}]} onChange={value=>setPreviewMode(value as DisplayMode)}/>
                <Typography variant="caption" color="text.secondary" role="status">{solar.reason} · {solar.phase}</Typography>
              </>}
              <Typography variant="body2" color="text.secondary">Effective palette: {options.find(o=>o.value===themeIdFor(draft,scene,previewMode,solar.phase))?.label||"Unknown"}</Typography>
            </Section>
            {saveError&&<Alert severity="error">{saveError}</Alert>}
            {dirty&&<Button variant="outlined" onClick={downloadDraft}>Download private unsaved draft</Button>}
            <Typography variant="caption" color="text.secondary">Editor light/dark changes only this UI. The physical refresh policy and all existing data remain unchanged.</Typography>
          </Stack>
        </Paper>
      </Box>}
    <Box component="footer" className="pd-footer"><Typography variant="caption" color="text.secondary">Incremental migration · Classic editor remains the complete workspace</Typography><Typography variant="caption" color="text.secondary">Local-only · No hardware connection</Typography></Box>
  </Box></ThemeProvider>;
}
