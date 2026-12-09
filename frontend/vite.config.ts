import {defineConfig,type Plugin} from "vite";
import react from "@vitejs/plugin-react";
import {fileURLToPath,URL} from "node:url";
import {readFileSync} from "node:fs";
import {createHash} from "node:crypto";

const staticFiles=["manifest.webmanifest","offline.html","offline.css","icons/icon-192.png","icons/icon-512.png","icons/maskable-512.png","icons/paperdesk.svg","icons/favicon.ico","icons/touch-180.png","icons/icon-256.png","assets/font-licenses/inter.txt","assets/font-licenses/space-grotesk.txt","assets/font-licenses/jetbrains-mono.txt"];
function staticShell():Plugin{
  return {
    name:"paperdesk-private-offline-shell",
    apply:"build",
    generateBundle(_options,bundle){
      const assets=Object.keys(bundle).filter(name=>name.startsWith("assets/")).sort();
      const worker=readFileSync(new URL("sw-source.js",import.meta.url),"utf8");
      const hash=createHash("sha256").update(worker).update(JSON.stringify(assets));
      for(const name of assets){const item=bundle[name];hash.update(name).update(item.type==="asset"?item.source:item.code);}
      for(const name of staticFiles)hash.update(readFileSync(new URL("public/"+name,import.meta.url)));
      const version=hash.digest("hex").slice(0,24);
      const files=[...new Set([...staticFiles,...assets])].map(name=>"/studio-next/"+name);
      const source=worker.replace("__PAPERDESK_VERSION__",version).replace("__PAPERDESK_ASSETS__",JSON.stringify(files));
      this.emitFile({type:"asset",fileName:"sw.js",source});
    }
  };
}
export default defineConfig({
  base:"/studio-next/",
  plugins:[react(),staticShell()],
  server:{
    host:"127.0.0.1",strictPort:true,
    fs:{allow:[fileURLToPath(new URL("..",import.meta.url))]},
    proxy:{"/api":"http://127.0.0.1:8080"}
  },
  build:{outDir:"dist",emptyOutDir:true,sourcemap:false}
});
