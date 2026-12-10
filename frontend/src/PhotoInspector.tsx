import {useEffect,useState} from "react";
import {Box,Button,Checkbox,Stack,TextField,Typography} from "@mui/material";
import {SelectField,IntervalField} from "./controls.tsx";
import {sceneDefaultsForPhotos,type Scene,type ScenePatch,type Workspace} from "./model.ts";
import {addPhotoID,availableCollection,boundedFile,normalizedCuration,photoId,setFavorite,updateAlbum,matchingConfirmation,type SelectionConfirmation} from "./parity.ts";
import {uploadLocal,type RunLocal} from "./local.ts";
import type {CachedContent} from "./hooks.ts";

export default function PhotoInspector({scene,workspace,edit,onWorkspace,disabled,content,photoIndex,onNext,runLocal,refresh}:{scene:Scene;workspace:Workspace;edit:(patch:ScenePatch)=>void;onWorkspace:(w:Workspace)=>void;disabled:boolean;content:CachedContent|null;photoIndex:number;onNext:()=>void;runLocal:RunLocal;refresh:()=>void}){
  const ids=scene.photoIds||[],library=(content?.photos||[]).filter(p=>photoId(p.id)),curation=normalizedCuration(workspace);
  const [files,setFiles]=useState<File[]>([]),[filter,setFilter]=useState("all"),[name,setName]=useState(""),[confirm,setConfirm]=useState<SelectionConfirmation|null>(null),[status,setStatus]=useState("");
  const album=curation.albums.find(a=>filter==="album:"+a.id);
  useEffect(()=>{setName(album?.name||"");},[album?.id,album?.name]);
  const collection=availableCollection(workspace,filter,library.map(p=>p.id));
  const visible=filter==="all"?[...ids,...collection.filter(id=>!ids.includes(id))]:[...ids.filter(id=>collection.includes(id)),...collection.filter(id=>!ids.includes(id))];
  const update=(patch:ScenePatch)=>edit({...sceneDefaultsForPhotos(scene),...patch});
  function toggle(id:string,on:boolean){try{update({photoIds:on?addPhotoID(ids,id):ids.filter(x=>x!==id)});}catch{setStatus("Gallery supports up to 32 selected photos.");}}
  function move(id:string,direction:number){const from=ids.indexOf(id),to=from+direction;if(to<0||to>=ids.length)return;const next=[...ids];[next[from],next[to]]=[next[to],next[from]];update({photoIds:next});}
  async function importPhotos(){
    if(!files.length||files.length>32||files.some(f=>!boundedFile(f,8*1024*1024))){setStatus("Choose 1–32 nonempty JPEG/PNG files, each at most 8 MiB.");return;}
    let next=[...ids],imported=0;
    try{
      await runLocal(async()=>{
        for(const file of files){
          if(next.length>=32)throw Error("Gallery full");
          const result=await uploadLocal("/api/photos",file) as {id?:string};
          if(!photoId(result.id))throw Error("Invalid response");
          const updated=addPhotoID(next,result.id);
          if(updated.length!==next.length){next=updated;imported++;update({photoIds:next});}
        }
      });
      setStatus(`Imported and selected ${imported} new photos.`);
    }catch{setStatus(`Selected ${imported} photos before import stopped. Check file format, capacity and local host; previously imported files remain.`);}
    finally{setFiles([]);refresh();}
  }
  function albumAction(action:"create"|"rename"|"save"|"remove"){
    try{
      const result=updateAlbum(workspace,action,album?.id||"",name,ids);
      onWorkspace(result.workspace);setFilter(result.id?"album:"+result.id:"all");setConfirm(null);setStatus("Collection staged · save workspace.");
    }catch(e){setStatus(e instanceof Error?e.message:"Invalid album.");}
  }
  return <Stack spacing={1.5}>
    <label className="pd-import-label">Import local JPEG/PNG photos (up to 8 MiB each)<input type="file" accept="image/jpeg,image/png" multiple disabled={disabled} onChange={e=>{setFiles([...e.target.files||[]]);e.target.value="";}}/></label>
    {files.length>0&&<Typography variant="caption">{files.length} file(s) selected · {files.reduce((sum,f)=>sum+f.size,0)} bytes</Typography>}
    <Button variant="contained" disabled={disabled||!files.length} onClick={()=>void importPhotos()}>Import and select photos</Button>
    <SelectField label="Collection" value={filter} items={[{value:"all",label:"All local photos"},{value:"favorites",label:`Favorites · ${curation.favorites.length}`},...curation.albums.map(a=>({value:"album:"+a.id,label:`${a.name} · ${a.photoIds.length}`}))]} disabled={disabled} onChange={value=>{setConfirm(null);setFilter(value);}}/>
    <Button variant="outlined" disabled={disabled||filter==="all"||!collection.length} onClick={()=>update({photoIds:collection})}>Use collection in page rotation</Button>
    <Typography variant="caption">{collection.length} available · {ids.length} selected. Files remain private and unchanged.</Typography>
    <Box className="pd-photo-list">{visible.map(id=>{
      const exists=library.some(p=>p.id===id),selected=ids.includes(id),i=ids.indexOf(id),favorite=curation.favorites.includes(id);
      return <Box key={id} className="pd-photo-row">
        {exists?<img src={`/api/photos/${id}/thumbnail`} alt="Local six-ink thumbnail" loading="lazy"/>:<span className="pd-photo-missing">Unavailable</span>}
        <Checkbox checked={selected} disabled={disabled||!selected&&ids.length>=32} slotProps={{input:{"aria-label":`Include photo ${id.slice(0,8)}`}}} onChange={e=>toggle(id,e.target.checked)}/>
        <Typography variant="caption">{id.slice(0,8)}{!exists?" · missing":""}</Typography>
        <Stack direction="row"><Button size="small" aria-label={`${favorite?"Remove":"Add"} favorite ${id.slice(0,8)}`} aria-pressed={favorite} disabled={disabled||!exists} onClick={()=>{try{onWorkspace(setFavorite(workspace,id));}catch(e){setStatus(e instanceof Error?e.message:"Favorites full.");}}}>{favorite?"★":"☆"}</Button>
        {selected&&<><Button size="small" aria-label={`Move photo ${i+1} earlier`} disabled={disabled||i===0} onClick={()=>move(id,-1)}>↑</Button><Button size="small" aria-label={`Move photo ${i+1} later`} disabled={disabled||i===ids.length-1} onClick={()=>move(id,1)}>↓</Button></>}</Stack>
      </Box>;
    })}</Box>
    <TextField size="small" label="Album name" value={name} disabled={disabled} onChange={e=>setName(e.target.value)}/>
    <Stack direction="row" sx={{flexWrap:"wrap",gap:.5}}><Button disabled={disabled||curation.albums.length>=12} onClick={()=>albumAction("create")}>Create from page</Button><Button disabled={disabled||!album} onClick={()=>albumAction("rename")}>Rename</Button><Button disabled={disabled||!album} onClick={()=>albumAction("save")}>Save page selection</Button><Button color="error" disabled={disabled||!album} onClick={()=>album&&setConfirm({action:"remove",target:album.id})}>Remove album</Button></Stack>
    {matchingConfirmation(confirm,"remove",album?.id)&&album&&<Box className="pd-inline-confirm"><Typography>Remove album “{album.name}”? Photos remain in the library.</Typography><Stack direction="row"><Button onClick={()=>setConfirm(null)}>Cancel</Button><Button color="error" disabled={disabled} onClick={()=>{if(matchingConfirmation(confirm,"remove",album?.id))albumAction("remove");}}>Confirm</Button></Stack></Box>}
    <SelectField label="Photo fit" value={scene.photoFit||"cover"} items={[{value:"cover",label:"Center crop · fill"},{value:"smart",label:"Smart crop · contrast focus"},{value:"contain",label:"Keep entire photo"}]} disabled={disabled} onChange={photoFit=>update({photoFit})}/>
    <SelectField label="Dither" value={scene.photoDither||"ordered"} items={[{value:"ordered",label:"Ordered"},{value:"diffusion",label:"Error diffusion"},{value:"none",label:"Nearest ink"}]} disabled={disabled} onChange={photoDither=>update({photoDither})}/>
    <IntervalField label="Photo interval" value={scene.photoIntervalMinutes||30} disabled={disabled} onChange={photoIntervalMinutes=>update({photoIntervalMinutes})}/>
    <Box className="pd-section-heading"><Typography variant="subtitle2">{ids.length?`Photo ${photoIndex+1} of ${ids.length}`:"Sample postcards"}</Typography><Button size="small" disabled={ids.length<2} onClick={onNext}>Next photo</Button></Box>
    <Typography role="status" variant="caption" color="text.secondary">{status}</Typography>
  </Stack>;
}
