import {useEffect,useRef,useState} from "react";
import {Box,Button,Stack,TextField,Typography} from "@mui/material";
import {SelectField} from "./controls.tsx";
import {compositionPreset,kinds,fonts} from "../../web/widget-studio.mjs";
import {addCompositionWidget,boundedFile,decodeComposition,deleteCompositionWidget,exportComposition,moveCompositionWidget,setWidget,matchingConfirmation,type SelectionConfirmation,type Widget} from "./parity.ts";
import type {Scene,ScenePatch} from "./model.ts";

export default function WidgetComposer({scene,edit,disabled,onDuplicate,canDuplicate}:{scene:Scene;edit:(patch:ScenePatch)=>void;disabled:boolean;onDuplicate:()=>void;canDuplicate:boolean}){
  const items=(scene.composition||[]) as Widget[];
  const [selected,setSelected]=useState(items[0]?.id||"");
  const item=items.find(w=>w.id===selected)||items[0];
  const [name,setName]=useState(item?.title||""),[body,setBody]=useState(item?.body||"");
  const [position,setPosition]=useState({x:String((item?.x??0)+1),y:String((item?.y??0)+1),w:String(item?.w??1),h:String(item?.h??1)});
  const [kind,setKind]=useState("text"),[preset,setPreset]=useState("focus"),[confirm,setConfirm]=useState<SelectionConfirmation|{action:"import";widgets:Widget[]}|null>(null),[status,setStatus]=useState("");
  const importGeneration=useRef(0);
  const cancelConfirmation=()=>{importGeneration.current++;setConfirm(null);};
  function selectWidget(id:string){cancelConfirmation();setSelected(id);}
  function selectPreset(value:string){cancelConfirmation();setPreset(value);}
  function confirmSelection(action:"delete"|"preset",target:string){cancelConfirmation();setConfirm({action,target});}
  useEffect(()=>{if(!item)return;setName(item.title);setBody(item.body||"");setPosition({x:String(item.x+1),y:String(item.y+1),w:String(item.w),h:String(item.h)});},[item?.id,item?.title,item?.body,item?.x,item?.y,item?.w,item?.h]);
  function update(action:()=>Widget[],message:string){
    if(disabled)return false;
    cancelConfirmation();
    try{const next=action();edit({composition:next});if(!next.some(w=>w.id===selected))setSelected(next[0]?.id||"");setStatus(message);return true;}catch(e){setStatus(e instanceof Error?e.message:"Invalid composition.");return false;}
  }
  function move(id:string,x:number,y:number){
    const moving=items.find(w=>w.id===id);if(!moving)return;
    update(()=>moveCompositionWidget(items,id,x,y,moving.w,moving.h),"Widget moved.");
  }
  function exportFile(){
    try{const url=URL.createObjectURL(new Blob([exportComposition(items)],{type:"application/json"}));const a=document.createElement("a");a.href=url;a.download="paperdesk-composition.json";a.click();window.setTimeout(()=>URL.revokeObjectURL(url),2000);}catch{setStatus("Composition is invalid.");}
  }
  async function importFile(file:File|undefined){
    if(!file||disabled)return;
    cancelConfirmation();
    const generation=importGeneration.current;
    if(!boundedFile(file,8192)){setStatus("Choose a composition JSON file up to 8 KiB.");return;}
    try{const next=decodeComposition(await file.text());if(generation===importGeneration.current)setConfirm({action:"import",widgets:next});}
    catch{if(generation===importGeneration.current)setStatus("Invalid composition file; existing widgets retained.");}
  }
  const occupied=(x:number,y:number)=>items.some(w=>x>=w.x&&x<w.x+w.w&&y>=w.y&&y<w.y+w.h);
  function placeClass(x:number,y:number,w=1,h=1){return `pd-widget-pos x-${x} y-${y} w-${w} h-${h}`;}
  return <Stack spacing={1.5}>
    <Typography component="h3" variant="subtitle2">Composition · 4 × 2 grid</Typography>
    <Box className="pd-widget-grid" aria-label="Four columns by two rows widget layout">
      {Array.from({length:8},(_,i)=>{const x=i%4,y=Math.floor(i/4);return occupied(x,y)?null:<button key={i} type="button" className={`pd-widget-empty ${placeClass(x,y)}`} disabled={disabled||!item} aria-label={`Move selected widget to column ${x+1}, row ${y+1}`} onClick={()=>item&&move(item.id,x,y)} onDragOver={e=>e.preventDefault()} onDrop={e=>{e.preventDefault();move(e.dataTransfer.getData("text/plain"),x,y);}}>＋</button>;})}
      {items.map(w=><button type="button" key={w.id} className={`pd-widget-card ${placeClass(w.x,w.y,w.w,w.h)}`} aria-pressed={item?.id===w.id} disabled={disabled} draggable={!disabled} onClick={()=>selectWidget(w.id)} onDragStart={e=>{e.dataTransfer.setData("text/plain",w.id);e.dataTransfer.effectAllowed="move";}}><small>{w.kind}</small><b>{w.title}</b></button>)}
    </Box>
    <Typography variant="caption" color="text.secondary">Drag a card or select a card and tap an empty cell. Keyboard position fields below provide the same bounded placement.</Typography>
    <SelectField label="New widget type" value={kind} items={kinds.map(k=>({value:k,label:({text:"Text",metric:"Personal metric",art:"Geometric art",weather:"Weather",calendar:"Local calendar"} as Record<string,string>)[k]}))} disabled={disabled} onChange={setKind}/>
    <Button variant="outlined" disabled={disabled||items.length>=8} onClick={()=>update(()=>addCompositionWidget(items,kind),"Widget added.")}>＋ Add widget</Button>
    {item&&<>
      <TextField size="small" label="Card heading" value={name} disabled={disabled} slotProps={{htmlInput:{maxLength:72}}} onChange={e=>setName(e.target.value)} onBlur={()=>{if(name!==item.title&&!update(()=>setWidget(items,item.id,{title:name}),"Heading staged."))setName(item.title);}}/>
      {["text","metric"].includes(item.kind)&&<TextField size="small" multiline minRows={2} label={item.kind==="metric"?"Metric value":"Text"} value={body} disabled={disabled} slotProps={{htmlInput:{maxLength:item.kind==="metric"?32:240}}} onChange={e=>setBody(e.target.value)} onBlur={()=>{if(body!==(item.body||"")&&!update(()=>setWidget(items,item.id,{body:body.replace(/\s+/g," ").trim()}),"Text staged."))setBody(item.body||"");}}/>}
      <SelectField label="Typography" value={item.font} items={fonts.map(f=>({value:f,label:({serif:"Editorial serif",sans:"Modern sans",mono:"Monospaced"} as Record<string,string>)[f]}))} disabled={disabled} onChange={font=>update(()=>setWidget(items,item.id,{font}),"Typography staged.")}/>
      <Box className="pd-widget-positions">{(["x","y","w","h"] as const).map((key,i)=><TextField key={key} size="small" type="number" label={["Column","Row","Width","Height"][i]} value={position[key]} disabled={disabled} slotProps={{htmlInput:{min:1,max:key==="x"||key==="w"?4:2,step:1}}} onChange={e=>setPosition(p=>({...p,[key]:e.target.value}))}/>)}</Box>
      <Stack direction="row" spacing={1}><Button variant="outlined" disabled={disabled} onClick={()=>update(()=>moveCompositionWidget(items,item.id,Number(position.x)-1,Number(position.y)-1,Number(position.w),Number(position.h)),"Position staged.")}>Apply position</Button><Button color="error" disabled={disabled||items.length<=1} onClick={()=>confirmSelection("delete",item.id)}>Delete card</Button></Stack>
    </>}
    <Typography variant="subtitle2">Reusable compositions</Typography>
    <SelectField label="Preset" value={preset} items={[{value:"focus",label:"Focus edition"},{value:"minimal",label:"Minimal note"}]} onChange={selectPreset} disabled={disabled}/>
    <Stack direction="row" sx={{gap:1,flexWrap:"wrap"}}><Button variant="outlined" disabled={disabled} onClick={()=>confirmSelection("preset",preset)}>Replace with preset</Button><Button disabled={disabled||!canDuplicate} onClick={onDuplicate}>Duplicate page</Button><Button disabled={disabled} onClick={exportFile}>Export layout</Button></Stack>
    <label className="pd-import-label">Import layout (8 KiB)<input type="file" accept=".json,application/json" disabled={disabled} onChange={e=>{const file=e.target.files?.[0];e.target.value="";void importFile(file);}}/></label>
    {confirm&&<Box className="pd-inline-confirm"><Typography variant="body2">{confirm.action==="delete"?`Delete widget “${items.find(w=>w.id===confirm.target)?.title||confirm.target}”?`:confirm.action==="import"?"Replace composition with validated import?":`Replace composition with ${confirm.target==="focus"?"Focus edition":"Minimal note"} preset?`}</Typography><Stack direction="row"><Button onClick={cancelConfirmation}>Cancel</Button><Button color="warning" variant="contained" disabled={disabled||confirm.action==="delete"&&!matchingConfirmation(confirm,"delete",item?.id)||confirm.action==="preset"&&!matchingConfirmation(confirm,"preset",preset)} onClick={()=>{if(confirm.action==="delete"&&matchingConfirmation(confirm,"delete",item?.id))update(()=>deleteCompositionWidget(items,confirm.target),"Card removed.");else if(confirm.action==="preset"&&matchingConfirmation(confirm,"preset",preset))update(()=>compositionPreset(confirm.target),"Preset staged.");else if(confirm.action==="import")update(()=>confirm.widgets,"Composition imported.");cancelConfirmation();}}>Confirm</Button></Stack></Box>}
    <Typography variant="caption" role="status" color="text.secondary">{status||"Data widgets use the existing local renderer; layouts are saved with the workspace."}</Typography>
  </Stack>;
}
