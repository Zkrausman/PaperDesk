import {requestJSON} from "./api.ts";
export type RunLocal = <T>(action:()=>Promise<T>)=>Promise<T>;
export async function uploadLocal(path:string,file:File):Promise<unknown>{
  return requestJSON(path,{method:"POST",headers:{"Content-Type":"application/octet-stream"},body:file});
}
export async function putLocal(path:string,value:unknown):Promise<unknown>{
  return requestJSON(path,{method:"PUT",headers:{"Content-Type":"application/json"},body:JSON.stringify(value)});
}
export function downloadLocal(blob:Blob,name:string){
  const url=URL.createObjectURL(blob),a=document.createElement("a");a.href=url;a.download=name;a.click();window.setTimeout(()=>URL.revokeObjectURL(url),2000);
}

// Never reserialize the previewed bytes; the server binds the one-time receipt
// to those exact bytes and the current saved revision.
export async function confirmRestoreTransport(raw:ArrayBuffer,receipt:string){
  if(!/^[a-f0-9]{48}$/.test(receipt))throw Error("Invalid restore receipt");
  const response=await fetch("/api/workspace/restore-confirm",{cache:"no-store",method:"POST",headers:{"Content-Type":"application/json","X-PaperDesk-Restore-Receipt":receipt,"X-PaperDesk-Restore-Confirm":"restore"},body:raw});
  return {status:response.status,ok:response.ok,value:await response.json()};
}
