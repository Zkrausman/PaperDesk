import {useEffect,useMemo,useRef,useState} from "react";
import {Box,Button,Checkbox,FormControlLabel,Stack,Typography} from "@mui/material";
import {SelectField} from "./controls.tsx";
import {useNativeFrame} from "./hooks.ts";
import {nativeFrameDigest} from "./native.ts";
import {downloadLocal,confirmRestoreTransport,type RunLocal} from "./local.ts";
import {requestJSON} from "./api.ts";
import {assertWorkspace,renderPayload,ORIGINAL_THEME,type Workspace,type Scene,type DeviceProfile,type DisplayTheme,type DisplayMode,type SolarPhase} from "./model.ts";
import {setupFailureMessageFromError} from "../../web/setup-readiness.mjs";
import {setupSteps,maxBackupBytes,deviceCompatibility,compatibilityMessage,canPreviewRestore,canConfirmRestore,restorePreviewRequest} from "../../web/setup-wizard.mjs";
import {VirtualDevice} from "../../web/virtual-device.mjs";

interface Summary{pages:{id:string;title:string;kind:string}[];themeDefault:string;customThemes:number;intervalMinutes:number;rotationEnabled:boolean;adaptive:boolean;dayNight:boolean;photoReferences:number;calendarPages:number}
interface RestorePreview{receipt:string;current:Summary;replacement:Summary;incoming:Workspace}
interface RestoreResult{applied?:boolean;previousJSON?:string;recoveryFile?:string;error?:string}
const recoveryFilePattern=/^paperdesk-before-restore-[a-zA-Z0-9]+\.json$/;

function SummaryView({summary,label}:{summary:Summary;label:string}){
  return <section className="pd-restore-summary"><Typography variant="subtitle1" component="h3">{label}</Typography><ol>{summary.pages.map(p=><li key={p.id}>{p.title} · {p.kind}</li>)}</ol><Typography variant="body2">Theme · {summary.themeDefault} · {summary.customThemes} custom</Typography><Typography variant="body2">Rotation · {summary.rotationEnabled?"enabled":"off"} · {summary.intervalMinutes} min{summary.adaptive?" · adaptive":""}</Typography><Typography variant="body2">Day/night · {summary.dayNight?"enabled":"off"}</Typography><Typography variant="body2">{summary.photoReferences} photo references · {summary.calendarPages} calendar pages</Typography></section>;
}
function RestorePanel({dirty,busy,presets,runLocal,onRecoveryRequired}:{dirty:boolean;busy:boolean;presets:DisplayTheme[];runLocal:RunLocal;onRecoveryRequired:()=>void}){
  const [status,setStatus]=useState("Private saved configuration only. Save edits before choosing a restore file.");
  const [pending,setPending]=useState<{raw:ArrayBuffer;preview:RestorePreview}|null>(null);
  const [confirmed,setConfirmed]=useState(false),[sending,setSending]=useState(false),[reloadRequired,setReloadRequired]=useState(false);
  const [prior,setPrior]=useState(""),[recovery,setRecovery]=useState("");
  const payload=useMemo(()=>{try{return pending?restorePreviewRequest(pending.preview.incoming,presets,ORIGINAL_THEME):null;}catch{return null;}},[pending,presets]);
  const frame=useNativeFrame(payload,!!pending,pending?.preview.receipt||"");
  async function backup(){
    try{const result=await runLocal(async()=>{const r=await fetch("/api/workspace/backup",{cache:"no-store"});if(!r.ok)throw Error("Backup unavailable");return r.blob();});downloadLocal(result,"paperdesk-workspace.json");setStatus(dirty?"Downloaded saved configuration only. Unsaved changes are excluded.":"Saved configuration downloaded; keep it private.");}
    catch{setStatus("Could not download saved configuration. Verify the local host.");}
  }
  async function preview(file:File|undefined){
    if(!file||!canPreviewRestore({fileSize:file.size,dirty,saving:busy,restoring:sending||reloadRequired})){setStatus(dirty?"Save your workspace edits before restoring.":`Choose a valid workspace JSON file (1–${maxBackupBytes/1024} KiB).`);return;}
    setPending(null);setConfirmed(false);setStatus("Validating private backup locally…");
    try{
      const result=await runLocal(async()=>{
        const raw=await file.arrayBuffer();
        const response=await requestJSON("/api/workspace/restore-preview",{method:"POST",headers:{"Content-Type":"application/json"},body:raw}) as RestorePreview;
        if(!/^[a-f0-9]{48}$/.test(response.receipt)||!response.current||!response.replacement)throw Error("Invalid preview");
        response.incoming=assertWorkspace(response.incoming);
        return {raw,preview:response};
      });
      setPending(result);setStatus("Review the current and replacement settings. No saved configuration was changed.");
    }catch{setStatus("Backup could not be validated. Existing saved settings were not replaced.");}
  }
  function finish(success:boolean,result?:RestoreResult){
    setReloadRequired(true);onRecoveryRequired();setPending(null);setConfirmed(false);
    setPrior(typeof result?.previousJSON==="string"?result.previousJSON:"");
    setRecovery(typeof result?.recoveryFile==="string"&&recoveryFilePattern.test(result.recoveryFile)?result.recoveryFile:"");
    setStatus(success?"Configuration restored. Reload the saved workspace before continuing.":"Restore result could not be fully verified. Reload the saved workspace before continuing; do not repeat blindly.");
  }
  const canConfirm=!!pending&&canConfirmRestore({receipt:pending.preview.receipt,confirmed,dirty,saving:busy,restoring:sending||reloadRequired,previewPending:frame.status==="loading"});
  async function restore(){
    if(!pending||!canConfirm)return;
    setSending(true);setStatus("Creating private recovery copy and restoring configuration…");
    let attempted=false;
    try{
      const result=await runLocal(async()=>{
        attempted=true;
        return await confirmRestoreTransport(pending.raw,pending.preview.receipt) as {status:number;ok:boolean;value:RestoreResult};
      });
      if(result.ok&&result.value.applied===true){finish(true,result.value);return;}
      if(result.status<500||result.status===500&&result.value.applied===false&&result.value.error==="could not create the pre-restore recovery file; saved workspace was not replaced"){
        setPending(null);setConfirmed(false);
        setStatus(result.status===409?"Saved configuration changed or preview expired. Preview again.":result.status===500?"Could not create recovery copy. Check private workspace directory permissions; saved configuration was not replaced.":"Restore rejected. Preview the backup again.");return;
      }
      finish(false,result.value);
    }catch{if(attempted)finish(false);else setStatus("Finish the current local action before restoring.");}
    finally{setSending(false);}
  }
  return <Stack spacing={2}>
    {!reloadRequired&&<>
      <Typography variant="body2">Exports saved pages, themes, schedules and photo references only. Private workspace files can include page titles/location overrides; they do not contain credentials, shared provider configuration, actual imported files or caches.</Typography>
      <Stack direction="row" sx={{gap:1,flexWrap:"wrap"}}><Button variant="contained" disabled={busy||sending} onClick={()=>void backup()}>Download saved configuration</Button><label className="pd-import-label">Preview a backup<input type="file" accept=".json,application/json" disabled={busy||dirty||sending} onChange={e=>{const file=e.target.files?.[0];e.target.value="";void preview(file);}}/></label></Stack>
    </>}
    <Typography variant="body2" role="status">{status}</Typography>
    {pending&&!reloadRequired&&<Box className="pd-restore-review">
      <Box className="pd-restore-comparison"><SummaryView label="Currently saved" summary={pending.preview.current}/><SummaryView label="Replacement" summary={pending.preview.replacement}/></Box>
      <Typography component="h3" variant="subtitle1">Replacement first page · day/default palette</Typography>
      <Box className="pd-frame">{frame.ready&&frame.frame?<img src={frame.frame.url} alt="Replacement exact six-ink preview"/>:<Typography role="status">{frame.status==="error"?"Preview unavailable; imports may be missing. Review configuration before replacing.":"Rendering validated replacement…"}</Typography>}</Box>
      <details className="pd-disclosure"><summary>Inspect full replacement JSON (private)</summary><pre className="pd-restore-json">{JSON.stringify(pending.preview.incoming,null,2)}</pre></details>
      <Typography variant="caption">The same file bytes and saved revision must match the preview receipt. A unique recovery file is created beside the saved workspace before replacement. If preview is unavailable, restore only if you understand missing content will remain missing.</Typography>
      <FormControlLabel control={<Checkbox checked={confirmed} disabled={busy||sending} onChange={e=>setConfirmed(e.target.checked)}/>} label="I reviewed the replacement and explicitly want to replace the saved configuration."/>
      <Stack direction="row" spacing={1}><Button disabled={busy||sending} onClick={()=>{setPending(null);setConfirmed(false);setStatus("Preview cancelled. Saved workspace unchanged.");}}>Cancel</Button><Button color="warning" variant="contained" disabled={!canConfirm} onClick={()=>void restore()}>Confirm replacement</Button></Stack>
    </Box>}
    {reloadRequired&&<Stack spacing={1}>
      <Typography variant="caption">{recovery?`Previous saved configuration: ${recovery} beside your workspace. Keep it private; preview it to undo.`:"If necessary, inspect the workspace directory for a pre-restore recovery file."}</Typography>
      {prior&&<Button variant="outlined" onClick={()=>downloadLocal(new Blob([prior],{type:"application/json"}),"paperdesk-before-restore.json")}>Download prior configuration</Button>}
      <Button variant="contained" onClick={()=>location.reload()}>Reload saved workspace</Button>
    </Stack>}
  </Stack>;
}
function virtualTime(seconds:number){const n=Math.max(0,Math.floor(seconds));return `${Math.floor(n/3600)}h ${String(Math.floor(n%3600/60)).padStart(2,"0")}m ${String(n%60).padStart(2,"0")}s`;}
function VirtualLab({frame,label,device,urls}:{frame:{url:string;blob:Blob}|null;label:string;device:VirtualDevice;urls:Set<string>}){
  const [version,bump]=useState(0),[offering,setOffering]=useState(false),[status,setStatus]=useState("");
  const d=device;
  const currentFrame=useRef(frame);currentFrame.current=frame;
  const mounted=useRef(true);useEffect(()=>{mounted.current=true;return ()=>{mounted.current=false;};},[]);
  function repaint(){
    const retained=new Set([d.host?.url,d.last?.url,d.pending?.url,d.busy?.frame.url]);
    for(const url of urls)if(!retained.has(url)){URL.revokeObjectURL(url);urls.delete(url);}
    bump(v=>v+1);
  }
  function act(action:()=>void){try{action();repaint();}catch{setStatus("Virtual action unavailable in the current state.");}}
  async function offer(){
    if(!frame||offering)return;const captured=frame;setOffering(true);
    try{const id=await nativeFrameDigest(captured.blob);if(!mounted.current)return;if(currentFrame.current!==captured){setStatus("Preview changed; offer the latest frame again.");return;}
      const url=URL.createObjectURL(captured.blob);urls.add(url);d.offer({id,label,url});repaint();setStatus("Current native frame offered to the virtual device model.");
    }catch{setStatus("Could not prepare the native virtual frame.");}finally{setOffering(false);}
  }
  return <Box component="section" className="pd-virtual-lab">
    <Box className="pd-preview-head"><Box><Typography variant="overline" color="text.secondary">Accelerated device model · simulation only</Typography><Typography component="h2" className="pd-editorial-title">Virtual E1002</Typography></Box><Typography variant="body2" role="status">Simulated state · {d.state}</Typography></Box>
    <Box className="pd-virtual-grid"><Box className="pd-frame">{d.last?<img src={d.last.url} alt={`${d.last.label}, simulated last confirmed frame`}/>:<Typography>Panel untouched in simulation · no last-good frame</Typography>}</Box><Stack spacing={1}>
      <Typography>Virtual time · {virtualTime(d.now)}</Typography><label>Battery model · {d.charge.toFixed(1)}%<progress max={100} value={d.charge}/></label>
      <Typography>Simulated Wi-Fi · {d.online?"connected":"offline"}</Typography><Typography>Simulated cooldown · {d.fault?"fault latched":d.busy?"after completion + 5 min":virtualTime(d.sleepUntil-d.now)}</Typography><Typography>Simulated full completions / logical cache writes · {d.fulls} / {d.writes}</Typography><Typography>Simulated pending frame · {d.pending?.label||"None"}</Typography>
    </Stack></Box>
    <Typography variant="caption">{d.busy?`Simulated refresh in progress · ${d.busy.frame.label} · showing last confirmed frame`:d.last?`Last simulated confirmed frame · ${d.last.label}`:"No simulated confirmed frame"}</Typography>
    <Box className="pd-virtual-actions">
      <Button variant="contained" disabled={!frame||offering} onClick={()=>void offer()}>Offer current page to simulation</Button>
      <Button variant="outlined" onClick={()=>act(()=>d.wake())}>Simulated wake button · poll</Button>
      <Button variant="outlined" onClick={()=>act(()=>d.wifi(!d.online))}>{d.online?"Simulate Wi-Fi disconnect":"Simulate Wi-Fi restore"}</Button>
      <Button onClick={()=>act(()=>d.advance(30))}>+30 sec</Button><Button onClick={()=>act(()=>d.advance(300))}>+5 min</Button><Button onClick={()=>act(()=>d.advance(86400))}>+24 h</Button>
      <Button variant="outlined" disabled={!!d.busy} onClick={()=>act(()=>d.toggleStuck())}>{d.stuck?"Restore normal BUSY":"Simulate BUSY timeout"}</Button><Button onClick={()=>act(()=>d.recharge())}>Recharge model</Button><Button variant="outlined" disabled={!!d.busy&&!d.fault} onClick={()=>act(()=>d.reboot())}>Virtual reboot</Button>
    </Box>
    <Typography variant="caption" role="status">{status}</Typography>
    <Typography variant="subtitle2">Recent simulated events</Typography><ol className="pd-virtual-log" key={version}>{d.events.map((event:{time:number;message:string},i:number)=><li key={i}><time>{virtualTime(event.time)}</time> {event.message}</li>)}</ol>
    <Typography variant="caption" color="text.secondary">Illustrative 30-second refresh and arbitrary battery model. These are not physical measurements, buttons or device commands.</Typography>
  </Box>;
}
export default function DeviceLab({workspace,scene,device,presets,phase,displayMode,photoIndex,dirty,busy,runLocal,onClose,onRecoveryRequired,virtualDevice,virtualURLs}:{workspace:Workspace;scene:Scene;device:DeviceProfile;presets:DisplayTheme[];phase:SolarPhase;displayMode:DisplayMode;photoIndex:number;dirty:boolean;busy:boolean;runLocal:RunLocal;onClose:()=>void;onRecoveryRequired:()=>void;virtualDevice:VirtualDevice;virtualURLs:Set<string>}){
  const [step,setStep]=useState(0),[manual,setManual]=useState({model:"",panel:"",inks:"",flash:"",psram:""}),[check,setCheck]=useState<{steps:string[]}|null>(null),[checkStatus,setCheckStatus]=useState("Checking current local scene…"),[epoch,setEpoch]=useState(0),[blocked,setBlocked]=useState(false);
  const report=deviceCompatibility(manual,device);
  const payload=useMemo(()=>{try{return renderPayload(workspace,scene,presets,displayMode,phase,photoIndex);}catch{return null;}},[workspace,scene,presets,displayMode,phase,photoIndex]);
  const key=JSON.stringify(payload);
  const preview=useNativeFrame(payload,!!payload,"device-lab");
  useEffect(()=>{
    const controller=new AbortController();setCheck(null);setCheckStatus("Checking current local scene…");
    if(!payload){setCheckStatus("Scene unavailable; review its settings.");return;}
    requestJSON("/api/setup-simulation",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({sceneId:scene.id,...payload}),signal:controller.signal}).then(value=>{
      const result=value as {steps?:string[];physicalFlashAttempted?:boolean};
      if(!controller.signal.aborted&&Array.isArray(result.steps)&&result.steps.length===4&&result.physicalFlashAttempted===false){setCheck({steps:result.steps});setCheckStatus("Local scene validated; no physical device checked.");}
      else if(!controller.signal.aborted)setCheckStatus("Local setup response unavailable.");
    }).catch(error=>{if(!controller.signal.aborted)setCheckStatus(setupFailureMessageFromError(error));});
    return ()=>controller.abort();
  },[key,epoch]);
  const choices={model:["E1002","E1001","E1003","E1004","other"],panel:["800×480","other"],inks:["6","other"],flash:["32","16","other"],psram:["8","other"]};
  const labels={model:"Model",panel:"Resolution",inks:"Native colors",flash:"Flash MiB",psram:"PSRAM MiB"};
  function recoveryRequired(){setBlocked(true);onRecoveryRequired();}
  return <Box component="section" className="pd-device-workspace">
    <Box className="pd-preview-head"><Box><Typography variant="overline" color="text.secondary">Delivery day · local setup</Typography><Typography component="h1" className="pd-editorial-title">Set up your E1002</Typography></Box><Button variant="outlined" disabled={busy||blocked} onClick={onClose}>Back to scenes</Button></Box>
    <Box className="pd-device-grid">
      <Box className="pd-step-list" role="group" aria-label="Setup steps">{setupSteps.map((name,i)=><button key={name} type="button" aria-pressed={step===i} disabled={busy||blocked} onClick={()=>setStep(i)}><span>{String(i+1).padStart(2,"0")}</span>{name}</button>)}</Box>
      <Box className="pd-device-panel">
        <Typography variant="overline" color="text.secondary">STEP {step+1} OF {setupSteps.length}</Typography>
        <Typography component="h2" variant="h2">{setupSteps[step]}</Typography>
        <Stack spacing={2} sx={{mt:2}}>
          {step===0&&<>
            <Typography>Report specifications from the board label or vendor guide. Unknown values stay unchecked; this is not device detection.</Typography>
            <Box className="pd-compat-grid">{(Object.keys(choices) as (keyof typeof choices)[]).map(k=><SelectField key={k} label={labels[k]} value={manual[k]} items={[{value:"",label:"Unknown"},...choices[k].map(v=>({value:v,label:v}))]} onChange={value=>setManual(m=>({...m,[k]:value}))}/>)}</Box>
            <ul>{report.rows.map((r:{key:string;expected:string;state:string})=><li key={r.key}>{labels[r.key as keyof typeof labels]} · expected {r.expected} · {r.state}</li>)}</ul><Typography role="status">{compatibilityMessage(report.state)}</Typography>
          </>}
          {step===1&&<><Typography role="status">{checkStatus}</Typography>{check&&<ol>{check.steps.map((s,i)=><li key={i}>{s}</li>)}</ol>}<Box className="pd-frame">{preview.ready&&preview.frame?<img src={preview.frame.url} alt="Native scene preview"/>:<Typography>Native preview pending or unavailable</Typography>}</Box><Stack direction="row" spacing={1}><Button variant="outlined" onClick={()=>setEpoch(n=>n+1)}>Check again</Button><Button variant="contained" disabled={!preview.ready||!preview.frame} onClick={()=>preview.frame&&downloadLocal(preview.frame.blob,"paperdesk-"+scene.id+"-800x480.png")}>Download native PNG</Button></Stack></>}
          {step===2&&<><ol><li>Download and pack the exact PNG with pack-frame.</li><li>Run device-feed -check -frame desk.pdk for an offline input check.</li><li>For actual E1002 operation use the intended private LAN address and private token file. Never paste credentials here.</li></ol><Typography>Offline check validates format and inputs only—not Wi-Fi, address ownership, port availability, device token, USB or reachability. No feed listener or device is started by the wizard.</Typography></>}
          {step===3&&<RestorePanel dirty={dirty} busy={busy} presets={presets} runLocal={runLocal} onRecoveryRequired={recoveryRequired}/>}
          {step===4&&<><ol><li>Confirm E1002 model, back up stock firmware/settings, power off with panel idle and remove microSD.</li><li>Follow board-specific firmware guide only after explicit authorization. Keep cache formatting off.</li><li>Wait through five-minute boot hold; vendor full refresh ~25–30 seconds. Compare swatches and orientation, no overlap or partial update.</li><li>Stop for BUSY fault; never interrupt an active waveform. Only when safely idle, stop feed and use approved vendor recovery.</li></ol><Typography>See firmware/README.md for full physical checklist and rollback. Physical acceptance remains pending.</Typography></>}
          {!blocked&&<Stack direction="row" className="pd-setup-nav"><Button disabled={busy||step===0} onClick={()=>setStep(s=>s-1)}>Back</Button><Button variant="contained" disabled={busy} onClick={()=>step===4?onClose():setStep(s=>s+1)}>{step===4?"Done":"Next"}</Button></Stack>}
        </Stack>
      </Box>
    </Box>
    {!blocked&&<VirtualLab frame={preview.ready?preview.frame:null} label={scene.title} device={virtualDevice} urls={virtualURLs}/>}
    <Typography variant="caption" color="text.secondary">No physical device checks were performed. This setup and virtual lab never flash firmware.</Typography>
  </Box>;
}
