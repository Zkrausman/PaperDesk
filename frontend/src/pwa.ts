import {useEffect,useState} from "react";

interface InstallEvent extends Event {
  prompt:()=>Promise<void>;
  userChoice:Promise<{outcome:"accepted"|"dismissed"}>;
}
export function usePWA(){
  const [installPrompt,setInstallPrompt]=useState<InstallEvent|null>(null);
  const [status,setStatus]=useState("Install from a supported browser menu · trusted local host only");
  useEffect(()=>{
    const prompt=(event:Event)=>{event.preventDefault();setInstallPrompt(event as InstallEvent);setStatus("Installation available in this browser");};
    const installed=()=>{setInstallPrompt(null);setStatus("Standalone installation reported by browser");};
    window.addEventListener("beforeinstallprompt",prompt);
    window.addEventListener("appinstalled",installed);
    if(window.matchMedia("(display-mode: standalone)").matches)setStatus("Running in standalone mode");
    if(!window.isSecureContext)setStatus("Installation requires a secure context; use localhost or an authorized HTTPS host");
    else if(!("serviceWorker" in navigator))setStatus("Offline shell unsupported by this browser");
    else if(import.meta.env.PROD&&location.pathname.startsWith("/studio-next/")){
      navigator.serviceWorker.register("/studio-next/sw.js",{scope:"/studio-next/",updateViaCache:"none"}).catch(()=>setStatus("Offline shell unavailable; use the live local editor"));
    }
    return ()=>{window.removeEventListener("beforeinstallprompt",prompt);window.removeEventListener("appinstalled",installed);};
  },[]);
  async function install(){
    if(!installPrompt)return;
    const event=installPrompt;setInstallPrompt(null);
    try{await event.prompt();const result=await event.userChoice;setStatus(result.outcome==="accepted"?"Installation accepted by browser":"Installation dismissed");}
    catch{setStatus("Use the browser installation menu if supported");}
  }
  return {available:!!installPrompt,status,install};
}
