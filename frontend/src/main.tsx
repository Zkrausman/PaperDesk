import {createRoot} from "react-dom/client";
import createCache from "@emotion/cache";
import {CacheProvider} from "@emotion/react";
import App from "./App.tsx";

const nonce = document.querySelector<HTMLMetaElement>('meta[name="paperdesk-style-nonce"]')?.content;
const cache = createCache({key:"paperdesk", ...(nonce && nonce!=="PAPERDESK_STYLE_NONCE"?{nonce}:{})});
const root=document.getElementById("root");
if(!root)throw new Error("Missing local studio root");
createRoot(root).render(<CacheProvider value={cache}><App/></CacheProvider>);
