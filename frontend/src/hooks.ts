import {useEffect,useRef,useState} from "react";
import {nativePNG} from "./native.ts";
import {intervalValid,nextPageAt,photoIndexAt,type Scene,type Rotation} from "./model.ts";
import {requestJSON} from "./api.ts";
import {canSelectAdaptive,minimumCheckMs} from "../../web/adaptive-scenes.mjs";
import {calendarFrameKey} from "../../web/calendar-status.mjs";
import {weatherFrameKey} from "../../web/weather-status.mjs";
import {skyFrameKey} from "../../web/sky-status.mjs";
import {dailyFrameKey,museumSelectionKey,seasonalFrameKey} from "../../web/daily-frame.mjs";

export function useNativeFrame(payload:unknown,enabled:boolean,refreshKey:string,endpoint:"/api/render-content"|"/api/theme-preview"="/api/render-content"){
  const key=JSON.stringify([payload,refreshKey,endpoint]);
  const [state,setState]=useState<{key:string;status:"loading"|"ready"|"error";frame:{url:string;blob:Blob;key:string}|null}>({key:"",status:"loading",frame:null});
  useEffect(()=>{
    const controller=new AbortController();let ownedURL:string|undefined;
    setState({key,status:"loading",frame:null});
    if(!payload||!enabled){setState({key,status:"error",frame:null});return ()=>controller.abort();}
    const timer=window.setTimeout(async()=>{
      try{
        const blob=await nativePNG(payload,controller.signal,endpoint);
        if(controller.signal.aborted)return;
        ownedURL=URL.createObjectURL(blob);
        setState({key,status:"ready",frame:{url:ownedURL,blob,key}});
      }catch{if(!controller.signal.aborted)setState({key,status:"error",frame:null});}
    },140);
    return ()=>{controller.abort();window.clearTimeout(timer);if(ownedURL)URL.revokeObjectURL(ownedURL);};
  },[key,enabled]);
  const matches=!!payload&&enabled&&state.key===key;
  return {frame:matches?state.frame:null,status:matches?state.status:enabled&&payload?"loading":"error",ready:matches&&state.status==="ready"&&state.frame?.key===key} as const;
}

export function usePreviewRotation(rotation:Rotation|undefined,activeId:string,running:boolean,anchorVersion:number,onSelect:(id:string)=>void){
  const active=useRef(activeId);active.current=activeId;
  const select=useRef(onSelect);select.current=onSelect;
  const [status,setStatus]=useState("Preview paused");
  const key=JSON.stringify(rotation||null);
  useEffect(()=>{
    if(!rotation?.enabled||!running||!intervalValid(rotation.intervalMinutes)||!rotation.pageIds.includes(active.current)){
      setStatus("Preview paused");return;
    }
    const controller=new AbortController();
    const anchor=performance.now();const anchorId=active.current;
    let lastChange=anchor,checking=false;
    if(!rotation.adaptive){
      setStatus("Timed local preview · skips missed slots");
      const tick=()=>{
        const id=nextPageAt(rotation,performance.now()-anchor,anchorId);
        if(id!==active.current){active.current=id;select.current(id);}
      };
      const timer=window.setInterval(tick,1000);
      return ()=>{controller.abort();window.clearInterval(timer);};
    }
    const schedule=rotation.adaptive;
    const check=async()=>{
      if(checking)return;checking=true;
      try{
        const value=await requestJSON("/api/adaptive-preview",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({schedule,pageIds:rotation.pageIds}),signal:controller.signal}) as {pageId?:string;reason?:string;daylight?:string;rule?:number};
        if(controller.signal.aborted)return;
        if(!value.pageId||!rotation.pageIds.includes(value.pageId)){setStatus("Adaptive candidate unavailable; holding preview");return;}
        let message=`Adaptive · ${value.rule!==undefined&&value.rule>=0?`rule ${value.rule+1}`:"fallback"} · ${value.daylight==="unknown"?"daylight location unavailable":value.daylight||"local evaluation"}`;
        if(value.pageId!==active.current){
          const now=performance.now();
          if(canSelectAdaptive(lastChange,now,rotation.intervalMinutes)){active.current=value.pageId;lastChange=now;select.current(value.pageId);message+=" · selected";}
          else message+=" · waiting for minimum interval";
        }
        setStatus(message);
      }catch{if(!controller.signal.aborted)setStatus("Adaptive evaluation unavailable; holding preview");}
      finally{checking=false;}
    };
    void check();const timer=window.setInterval(check,minimumCheckMs);
    return ()=>{controller.abort();window.clearInterval(timer);};
  },[key,running,anchorVersion]);
  return status;
}

export function usePhotoRotation(scene:Scene|undefined){
  const [index,setIndex]=useState(0);
  const anchors=useRef(new Map<string,{key:string;anchor:number;index:number}>());
  const ids=scene?.photoIds||[];
  const key=JSON.stringify([scene?.id,ids,scene?.photoIntervalMinutes]);
  const current=scene?anchors.current.get(scene.id):undefined;
  const displayed=scene&&current?.key===key?photoIndexAt(scene,performance.now()-current.anchor,current.index):0;
  useEffect(()=>{
    if(!scene||!ids.length){setIndex(0);return;}
    let state=anchors.current.get(scene.id);
    if(!state||state.key!==key){state={key,anchor:performance.now(),index:0};anchors.current.set(scene.id,state);}
    const tick=()=>{
      const latest=anchors.current.get(scene.id);
      if(latest?.key===key)setIndex(photoIndexAt(scene,performance.now()-latest.anchor,latest.index));
    };
    tick();const timer=window.setInterval(tick,1000);
    return ()=>window.clearInterval(timer);
  },[key]);
  function next(){
    if(!scene||ids.length<2)return;
    const nextIndex=(displayed+1)%ids.length;
    anchors.current.set(scene.id,{key,anchor:performance.now(),index:nextIndex});setIndex(nextIndex);
  }
  return {index:displayed,next,total:ids.length};
}

export interface PhotoInfo {id:string;width?:number;height?:number}
export interface CachedContent {
  photos?:PhotoInfo[];
  calendar?:Record<string,unknown>;
  weather?:Record<string,unknown>;
  office?:Record<string,unknown>;
  skyStatus?:Record<string,unknown>;
  skySettings?:Record<string,unknown>;
}
export interface MuseumInfo {id:string;title:string;artist:string;date?:string;context?:string;credit?:string;institution?:string;rights?:string;collection?:string;source?:string}
export interface ArtStatus {catalog?:MuseumInfo[];selected?:MuseumInfo;fallback?:boolean;selectionReason?:string;season?:string;reason?:string;date?:string;hemisphere?:string}
export function useCachedContent(){
  const [content,setContent]=useState<CachedContent|null>(null);
  const [available,setAvailable]=useState<boolean|null>(null);
  const [asOf,setAsOf]=useState(()=>new Date());
  const [revision,refreshNow]=useState(0);
  useEffect(()=>{
    const controller=new AbortController();let busy=false;
    const poll=async()=>{
      if(busy)return;busy=true;
      try{
        const result=await requestJSON("/api/content",{signal:controller.signal}) as CachedContent;
        if(!controller.signal.aborted){setContent(result);setAsOf(new Date());setAvailable(true);}
      }catch{if(!controller.signal.aborted){setAsOf(new Date());setAvailable(false);}}
      finally{busy=false;}
    };
    void poll();const timer=window.setInterval(poll,60000);
    return ()=>{controller.abort();window.clearInterval(timer);};
  },[revision]);
  return {content,available,asOf,revision,refresh:()=>{setAvailable(null);refreshNow(n=>n+1);}};
}
export function useArtStatus(scene:Scene|undefined,revision=0){
  const [result,setResult]=useState<{key:string;value:ArtStatus}|null>(null);
  const [failed,setFailed]=useState(false);
  const kind=scene?.kind;
  const key=JSON.stringify([scene?.id,kind,scene?.museumWork,scene?.museumCollection,scene?.museumCaption,scene?.museumContext,scene?.seasonalMode,revision]);
  useEffect(()=>{
    if(!scene||kind!=="museum"&&kind!=="seasonal")return;
    const controller=new AbortController();let busy=false;
    const query=kind==="museum"
      ?new URLSearchParams({work:scene.museumWork||"daily",collection:scene.museumCollection||"all",caption:String(!!scene.museumCaption),context:String(!!scene.museumContext)})
      :new URLSearchParams({mode:scene.seasonalMode||"auto",caption:String(!!scene.museumCaption)});
    const poll=async()=>{
      if(busy)return;busy=true;
      try{
        const value=await requestJSON(`/api/${kind}?${query}`,{signal:controller.signal}) as ArtStatus;
        if(!controller.signal.aborted){setResult({key,value});setFailed(false);}
      }catch{if(!controller.signal.aborted)setFailed(true);}
      finally{busy=false;}
    };
    setFailed(false);void poll();const timer=window.setInterval(poll,60000);
    return ()=>{controller.abort();window.clearInterval(timer);};
  },[key]);
  return {value:result?.key===key?result.value:null,failed};
}

export function contentFrameKey(scene:Scene|undefined,content:CachedContent|null,asOf:Date,art:ArtStatus|null){
  if(!scene)return "";
  const calendarScene=scene.kind==="custom"&&scene.composition?.some(w=>typeof w==="object"&&w!==null&&"kind" in w&&w.kind==="calendar")?{...scene,kind:"agenda",useCalendar:true}:scene;
  const weatherScene=scene.kind==="custom"&&scene.composition?.some(w=>typeof w==="object"&&w!==null&&"kind" in w&&w.kind==="weather")?{...scene,kind:"weather",weatherUnit:"F"}:scene;
  return JSON.stringify([
    calendarFrameKey(calendarScene,content?.calendar,asOf),
    weatherFrameKey(weatherScene,content?.weather),
    skyFrameKey(scene,content?.skyStatus),
    dailyFrameKey(scene,asOf,content?.office),
    scene.kind==="museum"&&art?museumSelectionKey(scene,art):null,
    scene.kind==="seasonal"&&art?seasonalFrameKey(scene,art):null
  ]);
}
