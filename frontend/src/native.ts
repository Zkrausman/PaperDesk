// Reuse the legacy canonical quantizer, not a new palette or renderer.
import {quantizeRGBA} from "../../web/quantize.mjs";
import {WIDTH,HEIGHT} from "./model.ts";

export async function nativePNG(payload:unknown,signal:AbortSignal,endpoint:"/api/render-content"|"/api/theme-preview"="/api/render-content"):Promise<Blob> {
  const response=await fetch(endpoint,{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(payload),signal});
  if(!response.ok)throw new Error("Local render unavailable");
  const blob=await response.blob();
  const mediaType=blob.type.split(";",1)[0].trim().toLowerCase();
  if(mediaType!=="image/png" && mediaType!=="image/svg+xml")throw new Error("Unexpected render format");
  const url=URL.createObjectURL(blob);
  try {
    const image=new Image();image.src=url;await image.decode();
    if(signal.aborted)throw new DOMException("Preview replaced","AbortError");
    if(image.naturalWidth!==WIDTH||image.naturalHeight!==HEIGHT)throw new Error("Unexpected frame size");
    // Server-generated native PNGs already meet the strict six-ink contract.
    // Preserve their bytes exactly, like the classic editor's download path.
    if(mediaType==="image/png")return blob;
    const canvas=document.createElement("canvas");canvas.width=WIDTH;canvas.height=HEIGHT;
    const ctx=canvas.getContext("2d",{willReadFrequently:true});if(!ctx)throw new Error("Canvas unavailable");
    ctx.drawImage(image,0,0,WIDTH,HEIGHT);
    const rgba=ctx.getImageData(0,0,WIDTH,HEIGHT);
    rgba.data.set(quantizeRGBA(rgba.data,WIDTH,HEIGHT));ctx.putImageData(rgba,0,0);
    return await new Promise<Blob>((resolve,reject)=>canvas.toBlob(out=>out?resolve(out):reject(new Error("PNG unavailable")),"image/png"));
  } finally {URL.revokeObjectURL(url);}
}

// Virtual-device frame identity is the canonical RGBA pixel digest, not PNG
// encoding metadata. The bytes are in-memory only and never sent to hardware.
export async function nativeFrameDigest(blob:Blob):Promise<string>{
  const url=URL.createObjectURL(blob);
  try{
    const img=new Image();img.src=url;await img.decode();
    if(img.naturalWidth!==WIDTH||img.naturalHeight!==HEIGHT)throw Error("Invalid native frame size");
    const canvas=document.createElement("canvas");canvas.width=WIDTH;canvas.height=HEIGHT;
    const ctx=canvas.getContext("2d",{willReadFrequently:true});if(!ctx)throw Error("Canvas unavailable");
    ctx.drawImage(img,0,0,WIDTH,HEIGHT);
    const exact=quantizeRGBA(ctx.getImageData(0,0,WIDTH,HEIGHT).data,WIDTH,HEIGHT);
    const digest=new Uint8Array(await crypto.subtle.digest("SHA-256",exact));
    return [...digest].map(x=>x.toString(16).padStart(2,"0")).join("");
  }finally{URL.revokeObjectURL(url);}
}
