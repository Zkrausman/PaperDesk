import {assertWorkspace, type Config, type DisplayTheme, type Workspace, type SolarPhase} from "./model.ts";

export class RequestFailure extends Error {
  status: number;
  constructor(status: number) { super("Local request unsuccessful"); this.status=status; }
}

export async function requestJSON(url:string, init:RequestInit={}):Promise<unknown> {
  const response=await fetch(url,{cache:"no-store",...init});
  if(!response.ok)throw new RequestFailure(response.status);
  return response.json();
}

export async function loadStudio(signal:AbortSignal) {
  const [config,workspace,themes]=await Promise.all([
    requestJSON("/api/config",{signal}),requestJSON("/api/workspace",{signal}),requestJSON("/api/themes",{signal})
  ]);
  const device=(config as Config)?.device;
  if(!device || device.width!==800 || device.height!==480 || !Array.isArray(device.palette)||device.palette.length!==6||!Array.isArray(themes))throw new Error("Profile unavailable");
  return {device,workspace:assertWorkspace(workspace),presets:themes as DisplayTheme[]};
}
export async function saveStudio(workspace:Workspace):Promise<Workspace> {
  const result=await requestJSON("/api/workspace",{method:"PUT",headers:{"Content-Type":"application/json"},body:JSON.stringify(workspace)});
  return assertWorkspace(result);
}
export async function localSolar(signal:AbortSignal):Promise<{phase:SolarPhase; reason:string}> {
  const result=await requestJSON("/api/theme-cycle",{signal}) as {phase?:string;reason?:string};
  if(result.phase!=="day"&&result.phase!=="night")throw new Error("Solar state unavailable");
  return {phase:result.phase,reason:typeof result.reason==="string"?result.reason:"Local solar status"};
}
