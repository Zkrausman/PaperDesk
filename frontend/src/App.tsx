import {useCallback,useEffect,useMemo,useRef,useState,type KeyboardEvent as ReactKeyboardEvent} from "react";
import {Alert,AppBar,Box,Button,CssBaseline,Divider,FormControlLabel,Paper,Stack,Switch,TextField,ThemeProvider,Toolbar,Typography} from "@mui/material";
import {allThemes,createScene,removeScene,duplicateScene,sceneKinds,friendlyKind,moveScene,ORIGINAL_THEME,patchScene,renderPayload,setScheduleTheme,themeIdFor,titleValid,toggleSchedule,type DeviceProfile,type DisplayMode,type DisplayTheme,type Scene,type SceneKind,type ScenePatch,type Rotation,type SolarPhase,type Workspace} from "./model.ts";
import {loadStudio,localSolar,RequestFailure,saveStudio} from "./api.ts";
import {SelectField,Section,IntervalField} from "./controls.tsx";
import {PageInspector,ArtFrameControls} from "./PageInspector.tsx";
import ThemeStudio from "./ThemeStudio.tsx";
import AdaptiveInspector from "./AdaptiveInspector.tsx";
import WeekPlanner from "./WeekPlanner.tsx";
import DeviceLab from "./DeviceLab.tsx";
import type {RunLocal} from "./local.ts";
import {VirtualDevice} from "../../web/virtual-device.mjs";
import {useNativeFrame,usePreviewRotation,usePhotoRotation,useCachedContent,useArtStatus,contentFrameKey} from "./hooks.ts";
import {shouldSaveWorkspace,sceneKeyboardTarget,inspectorKeyboardTarget,inspectorOrder,type InspectorTab} from "./navigation.ts";
import {usePWA} from "./pwa.ts";
import {AppearanceDialog,AppearanceSettings,RelayGlobals,RelayStatus,useRelayAppearance} from "./RelayAppearance.tsx";
import {relayEditorTheme} from "./relayTheme.ts";
import {canNavigateStudio,studioDestinations,type StudioView} from "./relayAppearance.ts";
import "./studio.css";

function NativePreview({doc,scene,presets,phase,displayMode,device,photoIndex,refreshKey,onNext}:{doc:Workspace;scene:Scene;presets:DisplayTheme[];phase:SolarPhase;displayMode:DisplayMode;device:DeviceProfile;photoIndex:number;refreshKey:string;onNext:()=>void}){
  const [epoch,refresh]=useState(0);
  const payload=useMemo(()=>{try{return renderPayload(doc,scene,presets,displayMode,phase,photoIndex);}catch{return null;}},[doc,scene,presets,displayMode,phase,photoIndex]);
  const {frame,status,ready}=useNativeFrame(payload,titleValid(scene.title),JSON.stringify([refreshKey,epoch]));
  const [present,setPresent]=useState(false);
  const dialogRef=useRef<HTMLDialogElement>(null);
  const presentButton=useRef<HTMLButtonElement>(null);
  useEffect(()=>{
    const dialog=dialogRef.current;
    if(!dialog)return;
    if(present&&!dialog.open)dialog.showModal();
    if(!present&&dialog.open)dialog.close();
  },[present]);
  function download(){
    if(!ready||!frame)return;
    const a=document.createElement("a");a.href=frame.url;a.download=`paperdesk-${scene.id}-800x480.png`;a.click();
  }
  return <Paper component="section" className="pd-preview" aria-label="Native display preview">
    <Stack spacing={2}>
      <Box className="pd-preview-head">
        <Box><Typography variant="overline" color="text.secondary">Live display preview</Typography><Typography component="h1" className="pd-editorial-title">{scene.title||"Untitled scene"}</Typography></Box>
        <RelayStatus kind={ready?"passed":status==="error"?"failed":"pending"}>{ready?"Native frame ready":status==="error"?"Preview unavailable":"Rendering…"}</RelayStatus>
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
  const {prefs,save:saveAppearance,persistent}=useRelayAppearance();
  const theme=useMemo(()=>relayEditorTheme(prefs),[prefs]);
  const [appearanceOpen,setAppearanceOpen]=useState(false);
  const appearanceOpenRef=useRef(false);
  function openAppearance(){appearanceOpenRef.current=true;setAppearanceOpen(true);}
  function closeAppearance(){appearanceOpenRef.current=false;setAppearanceOpen(false);}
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
  const [view,setView]=useState<StudioView>("workspace"),[themeDirty,setThemeDirty]=useState(false);
  const [recoveryRequired,setRecoveryRequired]=useState(false);
  const themeOpen=view==="themes",weekOpen=view==="week",labOpen=view==="device";
  const [localBusy,setLocalBusy]=useState(false);
  const localBusyRef=useRef(false);
  const virtualDevice=useRef(new VirtualDevice());
  const virtualURLs=useRef(new Set<string>());
  useEffect(()=>()=>{for(const url of virtualURLs.current)URL.revokeObjectURL(url);virtualURLs.current.clear();},[]);
  const locked=saving||localBusy||recoveryRequired;
  const secondaryView=view!=="workspace";
  const runLocal:RunLocal=async action=>{
    if(localBusyRef.current||savingRef.current||recoveryRequired)throw Error("Another local action is in progress");
    localBusyRef.current=true;setLocalBusy(true);
    try{return await action();}finally{localBusyRef.current=false;setLocalBusy(false);}
  };
  const [running,setRunning]=useState(false),[anchorVersion,resetAnchor]=useState(0);
  const [inspector,setInspector]=useState<InspectorTab>("content");
  const [newKind,setNewKind]=useState<SceneKind>("weather");
  const [sceneToolsOpen,setSceneToolsOpen]=useState(false);
  const [deleteConfirm,setDeleteConfirm]=useState("");
  const cached=useCachedContent();
  const pwa=usePWA();
  useEffect(()=>{document.querySelector<HTMLMetaElement>('meta[name="theme-color"]')?.setAttribute("content",prefs.surface);},[prefs.surface]);
  useEffect(()=>{
    const controller=new AbortController();
    setState("loading");
    loadStudio(controller.signal).then(result=>{
      if(controller.signal.aborted)return;
      setDevice(result.device);setPresets(result.presets);setSaved(result.workspace);setDraft(result.workspace);
      setActiveId(result.workspace.rotation.pageIds[0]);setRunning(result.workspace.rotation.enabled);resetAnchor(n=>n+1);setSaveError("");setState("ready");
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
  },[scheduled,cached.revision]);
  const dirty=draft!==null&&saved!==null&&JSON.stringify(draft)!==JSON.stringify(saved);
  const valid=draft?.scenes.every(scene=>titleValid(scene.title))===true;
  const save=useCallback(async()=>{
    if(!draft||!dirty||!valid||savingRef.current||localBusyRef.current||themeDirty||recoveryRequired)return;
    savingRef.current=true;setSaving(true);setSaveError("");
    try{
      const result=await saveStudio(draft);
      setSaved(result);setDraft(result);
    }catch(error){
      setSaveError(error instanceof RequestFailure&&error.status===409?"Saved workspace changed elsewhere. Your edits remain here. Export or review them before reloading the classic editor.":"Could not save the workspace. Your draft remains here; check the local host and try again.");
    }finally{savingRef.current=false;setSaving(false);}
  },[draft,dirty,valid,themeDirty,recoveryRequired]);
  useEffect(()=>{
    const key=(event:KeyboardEvent)=>{if(!appearanceOpenRef.current&&view!=="settings"&&shouldSaveWorkspace(event)){event.preventDefault();void save();}};
    const unload=(event:BeforeUnloadEvent)=>{if(dirty||themeDirty||savingRef.current||localBusyRef.current){event.preventDefault();event.returnValue="";}};
    window.addEventListener("keydown",key);window.addEventListener("beforeunload",unload);
    return ()=>{window.removeEventListener("keydown",key);window.removeEventListener("beforeunload",unload);};
  },[save,dirty,themeDirty,view]);
  const scene=draft?.scenes.find(s=>s.id===activeId);
  const photo=usePhotoRotation(scene);
  const art=useArtStatus(scene,cached.revision);
  const rotationStatus=usePreviewRotation(draft?.rotation,activeId,running&&!secondaryView&&!appearanceOpen&&!localBusy&&!recoveryRequired,anchorVersion,id=>{if(!localBusyRef.current&&!appearanceOpenRef.current){setActiveId(id);setDeleteConfirm("");}});
  const refreshKey=contentFrameKey(scene,cached.content,cached.asOf,art.value);
  function selectManual(id:string){if(localBusyRef.current||recoveryRequired)return;setActiveId(id);setDeleteConfirm("");resetAnchor(n=>n+1);}
  function focusSceneByKey(event:ReactKeyboardEvent<HTMLButtonElement>,id:string){
    if(!draft||locked)return;
    const target=sceneKeyboardTarget(draft.rotation.pageIds,id,event.key);
    if(target===null)return;
    event.preventDefault();
    const button=Array.from(event.currentTarget.parentElement?.querySelectorAll<HTMLButtonElement>("button[data-scene-id]")||[]).find(b=>b.dataset.sceneId===target);
    button?.focus({preventScroll:true});button?.scrollIntoView({block:"nearest",inline:"nearest"});
  }
  function inspectorByKey(event:ReactKeyboardEvent<HTMLButtonElement>,tab:InspectorTab){
    if(locked)return;
    const target=inspectorKeyboardTarget(tab,event.key);
    if(target===null)return;
    event.preventDefault();setInspector(target);
    Array.from(event.currentTarget.parentElement?.querySelectorAll<HTMLButtonElement>("button[data-inspector-tab]")||[]).find(b=>b.dataset.inspectorTab===target)?.focus();
  }
  function edit(patch:ScenePatch){
    if(savingRef.current||recoveryRequired)return;setDraft(w=>w?patchScene(w,activeId,patch):w);
  }
  function move(dir:-1|1){if(!savingRef.current&&!localBusyRef.current&&!recoveryRequired)setDraft(w=>w?moveScene(w,activeId,dir):w);}
  function changeRotation(patch:Partial<Rotation>){if(!savingRef.current&&!localBusyRef.current&&!recoveryRequired)setDraft(w=>w?{...w,rotation:{...w.rotation,...patch}}:w);}
  function add(){
    if(!draft||savingRef.current||localBusyRef.current||recoveryRequired)return;const next=createScene(draft,newKind);if(!next)return;
    setDraft(next.workspace);selectManual(next.id);setInspector("content");
  }
  function remove(){
    if(!draft||savingRef.current||localBusyRef.current||recoveryRequired||deleteConfirm!==activeId)return;
    const next=removeScene(draft,activeId);if(next){setDraft(next.workspace);selectManual(next.id);}
  }
  function updateWorkspace(value:Workspace){if(!savingRef.current&&!recoveryRequired)setDraft(value);}
  function duplicate(){if(!draft||locked)return;const result=duplicateScene(draft,activeId);if(result){setDraft(result.workspace);selectManual(result.id);}}
  function closeSecondary(){if(localBusyRef.current||savingRef.current||recoveryRequired)return;setThemeDirty(false);setView("workspace");resetAnchor(n=>n+1);}
  function navigate(target:StudioView){
    if(!canNavigateStudio(view,target,state==="ready",locked||localBusyRef.current||savingRef.current,themeDirty)||target===view)return;
    setView(target);setThemeDirty(false);resetAnchor(n=>n+1);
  }
  function downloadDraft(){
    if(!draft)return;
    const url=URL.createObjectURL(new Blob([JSON.stringify(draft,null,2)],{type:"application/json"}));
    const a=document.createElement("a");a.href=url;a.download="paperdesk-unsaved-draft.json";a.click();window.setTimeout(()=>URL.revokeObjectURL(url),2000);
  }
  function next(){if(!draft)return;const ids=draft.rotation.pageIds;selectManual(ids[(ids.indexOf(activeId)+1)%ids.length]);}
  const range=draft?allThemes(draft,presets):[];
  const options=[{value:ORIGINAL_THEME,label:"Original display inks"},...range.map(t=>({value:t.id,label:t.name}))];
  const idx=draft?.rotation.pageIds.indexOf(activeId)??-1;
  const effective=draft&&scene?range.find(t=>t.id===themeIdFor(draft,scene,previewMode,solar.phase)):undefined;
  const workspaceStatus=recoveryRequired?"Reload required":localBusy?"Local operation…":saving?"Saving…":themeDirty?"Unstaged display theme":dirty?"Unsaved changes":state==="ready"?"Saved workspace":state==="error"?"Workspace unavailable":"Loading workspace";
  const statusKind=recoveryRequired||state==="error"?"failed":localBusy||saving||themeDirty||dirty||state==="loading"?"pending":"passed";
  return <ThemeProvider theme={theme}><CssBaseline/><RelayGlobals prefs={prefs}/><Box className={"pd-shell"+(prefs.compact?" compact":"")} data-preset={prefs.preset}>
    <AppBar position="static" color="transparent" elevation={0} className="pd-topbar" component="header">
      <a className="pd-skip" href="#pd-main">Skip to content</a>
      <Toolbar className="pd-toolbar">
        <Box className="pd-brand"><Box className="pd-logo" aria-hidden="true"><svg viewBox="0 0 512 512" width="34" height="34" aria-hidden="true" focusable="false">
          <rect x="82" y="150" width="348" height="212" rx="24" fill="currentColor"/>
          <rect x="110" y="178" width="292" height="156" rx="8" fill="var(--pd-accent)"/>
          <rect x="136" y="204" width="132" height="104" rx="6" fill="currentColor"/>
          <rect x="294" y="204" width="80" height="26" rx="5" fill="currentColor"/>
          <rect x="294" y="246" width="80" height="26" rx="5" fill="currentColor"/>
          <rect x="294" y="288" width="54" height="20" rx="5" fill="currentColor"/>
        </svg></Box><Box><Typography component="div" className="pd-wordmark">PaperDesk</Typography><Typography variant="caption" className="pd-brand-tag">NEXT STUDIO · LOCAL</Typography></Box></Box>
        <button type="button" className="pd-appearance-trigger" aria-label={"Editor color scheme: "+prefs.preset} aria-haspopup="dialog" aria-expanded={appearanceOpen} onClick={openAppearance}><i aria-hidden="true"/>{prefs.preset}</button>
        <Box className="pd-top-actions">
          <RelayStatus kind={statusKind}>{workspaceStatus}</RelayStatus>
          {pwa.available&&<Button onClick={()=>void pwa.install()}>Install app</Button>}
          {!recoveryRequired&&<Button href="/" disabled={localBusy||saving||themeDirty} variant="text">Classic tools</Button>}
          <Button onClick={()=>void save()} variant="contained" disabled={!dirty||!valid||locked||themeDirty}>Save workspace</Button>
        </Box>
      </Toolbar>
    </AppBar>
    <AppearanceDialog open={appearanceOpen} onClose={closeAppearance} prefs={prefs} save={saveAppearance}/>
    <Box className="pd-layout">
    <Box component="nav" className="pd-app-nav" aria-label="Application">
      {studioDestinations.map(destination=><button type="button" key={destination.id} aria-current={view===destination.id?"page":undefined}
        disabled={!canNavigateStudio(view,destination.id,state==="ready",locked,themeDirty)} onClick={()=>navigate(destination.id)}>
        <span className="pd-nav-glyph" aria-hidden="true">{destination.glyph}</span>{destination.id==="device"&&saved?.revision===0?"Start setup":destination.label}</button>)}
      <Box className="pd-nav-note"><Typography variant="caption">Local studio</Typography><Typography variant="caption">E1002 · 800×480</Typography></Box>
    </Box>
    <Box component="main" id="pd-main" tabIndex={-1} className="pd-main">
    {saveError&&<Alert className="pd-save-error" severity="error">{saveError}</Alert>}
    {view==="settings"?<AppearanceSettings prefs={prefs} save={saveAppearance} persistent={persistent}/>:state==="loading"?<Box className="pd-centered"><span className="pd-spinner" aria-hidden="true"/><Typography role="status">Loading local workspace…</Typography></Box>:state==="error"||!draft||!scene||!device?
      <Box className="pd-centered"><Alert severity="error">The local editor could not load its configuration. Check the host and your saved workspace; do not delete private files.</Alert><Button onClick={()=>reload(n=>n+1)}>Retry</Button><Button href="/">Open classic editor</Button></Box>:
      themeOpen?<ThemeStudio workspace={draft} presets={presets} device={device} activeId={activeId} disabled={locked} onWorkspace={updateWorkspace} onClose={closeSecondary} onDraftChange={setThemeDirty}/>:
      weekOpen?<WeekPlanner workspace={draft} presets={presets} activeId={activeId} officeConfigured={!!cached.content?.office?.configured} phase={solar.phase} displayMode={previewMode} onClose={closeSecondary}/>:
      labOpen?<DeviceLab workspace={draft} scene={scene} device={device} presets={presets} phase={solar.phase} displayMode={previewMode} photoIndex={photo.index} dirty={dirty} busy={locked} runLocal={runLocal} onClose={closeSecondary} onRecoveryRequired={()=>setRecoveryRequired(true)} virtualDevice={virtualDevice.current} virtualURLs={virtualURLs.current}/>:<Box component="section" className="pd-workspace">
        <Box component="nav" className="pd-sidebar" aria-label="Scenes">
          <Stack spacing={2}>
            <Section eyebrow="Workspace" title="Scenes">
              <Typography variant="body2" color="text.secondary">Arrange a collection of displays.</Typography>
              <Stack spacing={1} className="pd-scene-list">
                {draft.rotation.pageIds.map((id,i)=>{
                  const item=draft.scenes.find(s=>s.id===id)!;
                  return <Button key={id} data-scene-id={id} onKeyDown={event=>focusSceneByKey(event,id)} onClick={()=>selectManual(id)} disabled={locked} fullWidth variant={id===activeId?"contained":"text"} aria-pressed={id===activeId} className="pd-scene">
                    <Box className="pd-scene-number">{String(i+1).padStart(2,"0")}</Box>
                    <Box className="pd-scene-text"><Typography variant="body2" sx={{fontWeight:650}}>{item.title||"Untitled"}</Typography><Typography variant="caption">{friendlyKind(item.kind)}</Typography></Box>
                  </Button>;
                })}
              </Stack>
            </Section>
            <Divider/>
            <Button variant="outlined" className="pd-mobile-scene-tools-toggle" aria-expanded={sceneToolsOpen} aria-controls="pd-scene-tools" onClick={()=>setSceneToolsOpen(v=>!v)}>{sceneToolsOpen?"Hide scene tools":"Manage scenes"}</Button>
            <Stack spacing={1.5} id="pd-scene-tools" className="pd-scene-tools" data-open={sceneToolsOpen}>
            <Stack direction="row" sx={{gap:1}}><Button disabled={idx<=0||locked} onClick={()=>move(-1)} variant="outlined">Earlier</Button><Button disabled={idx>=draft.rotation.pageIds.length-1||locked} onClick={()=>move(1)} variant="outlined">Later</Button></Stack>
            <SelectField label="New scene type" value={newKind} items={sceneKinds.map(kind=>({value:kind,label:friendlyKind(kind)}))} disabled={locked||draft.scenes.length>=8} onChange={v=>setNewKind(v as SceneKind)}/>
            <Button variant="contained" disabled={locked||draft.scenes.length>=8} onClick={add}>＋ Add scene</Button>
            <Button color="error" disabled={locked||draft.scenes.length<=1} onClick={()=>setDeleteConfirm(activeId)}>Remove selected scene</Button>
            {deleteConfirm===activeId&&<Box className="pd-inline-confirm"><Typography variant="body2">Remove “{scene.title}” from the draft? Local files remain untouched.</Typography><Stack direction="row" spacing={1}><Button onClick={()=>setDeleteConfirm("")}>Cancel</Button><Button color="error" variant="contained" disabled={locked} onClick={remove}>Confirm</Button></Stack></Box>}
            </Stack>
            <Typography variant="caption" color="text.secondary">{draft.scenes.length} of 8 scenes · local configuration</Typography>
          </Stack>
        </Box>
        <NativePreview doc={draft} scene={scene} presets={presets} phase={solar.phase} displayMode={previewMode} device={device} photoIndex={photo.index} refreshKey={refreshKey} onNext={next}/>
        <Box component="aside" className="pd-inspector" aria-label="Scene and display configuration">
          <Box className="pd-inspector-head"><Typography variant="overline" color="text.secondary">Selected scene</Typography><Typography variant="h2" component="h2">{friendlyKind(scene.kind)}</Typography><Box className="pd-inspector-tabs" role="group" aria-label="Inspector sections">{inspectorOrder.map(tab=><Button key={tab} data-inspector-tab={tab} onKeyDown={event=>inspectorByKey(event,tab)} size="small" aria-pressed={inspector===tab} disabled={locked} variant={inspector===tab?"contained":"text"} onClick={()=>setInspector(tab)}>{tab[0].toUpperCase()+tab.slice(1)}</Button>)}</Box></Box>
          <Stack spacing={2.5}>
            <TextField fullWidth label="Page title" value={scene.title} onChange={e=>edit({title:e.target.value})} disabled={locked} error={!titleValid(scene.title)} helperText="1–48 characters"/>
            {inspector==="content"&&<Section title="Scene content"><PageInspector key={scene.id} scene={scene} workspace={draft} edit={edit} onWorkspace={updateWorkspace} disabled={locked} metadataAvailable={cached.available} content={cached.content} art={art.value} artFailed={art.failed} photoIndex={photo.index} onNextPhoto={photo.next} runLocal={runLocal} refresh={cached.refresh} onDuplicate={duplicate}/>{cached.available!==true&&<Typography variant="caption" color="text.secondary">{cached.available===false?"Local metadata unavailable; last verified values are read-only.":"Refreshing metadata; local content edits are temporarily disabled."}</Typography>}</Section>}
            {inspector==="appearance"&&<>
            <Section title="Scene appearance">
              <FormControlLabel control={<Switch checked={!!scene.showHeader} onChange={e=>edit({showHeader:e.target.checked})} disabled={locked}/>} label="Show header"/>
              <FormControlLabel control={<Switch checked={!!scene.showFooter} onChange={e=>edit({showFooter:e.target.checked})} disabled={locked}/>} label="Show footer"/>
              <SelectField label="Accent ink" value={(scene.accent||"#39769B").toUpperCase()} items={device.palette.slice(2).map(i=>({value:i.hex.toUpperCase(),label:i.name}))} disabled={locked} onChange={accent=>edit({accent})}/>
              <SelectField label="Page display theme" value={scene.themeId||""} items={[{value:"",label:"Inherit workspace"},...options]} disabled={locked} onChange={value=>edit({themeId:value})}/>
            </Section>
            <ArtFrameControls scene={scene} device={device} effective={effective} edit={edit} disabled={locked}/>
            <Divider/>
            <Section eyebrow="Physical display · separate from editor appearance" title="Workspace theme">
              <SelectField label="Default display theme" value={draft.themeDefault} items={options} disabled={locked} onChange={value=>{if(!savingRef.current)setDraft(w=>w?{...w,themeDefault:value}:w);}}/>
              <FormControlLabel control={<Switch checked={scheduled} disabled={locked} onChange={e=>{if(!savingRef.current)setDraft(w=>w?toggleSchedule(w,e.target.checked):w);}}/>} label="Automatic sunset-to-sunrise theme"/>
              {scheduled&&<>
                <SelectField label="Day palette" value={draft.themeSchedule?.dayTheme||draft.themeDefault} items={options} disabled={locked} onChange={value=>{if(!savingRef.current)setDraft(w=>w?setScheduleTheme(w,"dayTheme",value):w);}}/>
                <SelectField label="Night palette" value={draft.themeSchedule?.nightTheme||"midnight"} items={options} disabled={locked} onChange={value=>{if(!savingRef.current)setDraft(w=>w?setScheduleTheme(w,"nightTheme",value):w);}}/>
                <SelectField label="Display preview phase" value={previewMode} items={[{value:"auto",label:"Auto · local daylight"},{value:"day",label:"Preview day"},{value:"night",label:"Preview night"}]} onChange={value=>setPreviewMode(value as DisplayMode)}/>
                <Typography variant="caption" color="text.secondary" role="status">{solar.reason} · {solar.phase}</Typography>
              </>}
              <Typography variant="body2" color="text.secondary">Effective palette: {options.find(o=>o.value===themeIdFor(draft,scene,previewMode,solar.phase))?.label||"Unknown"}</Typography>
            </Section>
            </>}
            {inspector==="schedule"&&<Section title="Preview schedule">
              <FormControlLabel control={<Switch checked={draft.rotation.enabled} disabled={locked} onChange={e=>{changeRotation({enabled:e.target.checked});setRunning(e.target.checked);resetAnchor(n=>n+1);}}/>} label="Enable automatic preview rotation"/>
              <IntervalField label="Scene interval" value={draft.rotation.intervalMinutes} disabled={locked} onChange={intervalMinutes=>changeRotation({intervalMinutes})}/>
              <Button variant="outlined" disabled={!draft.rotation.enabled} onClick={()=>{setRunning(v=>!v);resetAnchor(n=>n+1);}}>{running?"Pause preview":"Start preview"}</Button>
              <Typography variant="body2" role="status">{rotationStatus}</Typography>
              <AdaptiveInspector workspace={draft} activeId={activeId} officeConfigured={!!cached.content?.office?.configured} disabled={locked} onChange={adaptive=>changeRotation({adaptive})}/>
              <Typography variant="caption" color="text.secondary">Missed slots coalesce; no physical feed publication or device refresh is performed.</Typography>
            </Section>}
            {dirty&&<Button variant="outlined" onClick={downloadDraft}>Download private unsaved draft</Button>}
            <Typography variant="caption" color="text.secondary">Relay editor appearance changes only this UI. The physical refresh policy and all existing data remain unchanged.</Typography>
          </Stack>
        </Box>
      </Box>}
    </Box></Box>
    <Box component="footer" className="pd-footer"><Typography variant="caption" color="text.secondary">Next Studio · Local-first display design</Typography><Typography variant="caption" color="text.secondary" role="status">{pwa.status} · no hardware connection</Typography></Box>
  </Box></ThemeProvider>;
}
