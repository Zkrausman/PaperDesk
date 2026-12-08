// Bounded 4×2 native layout; the Go server independently validates it.
export const kinds=["text","metric","art","weather","calendar"];
export const fonts=["serif","sans","mono"];
const idPattern=/^[a-z][a-z0-9-]{0,47}$/;
const textOK=(s,max)=>typeof s==="string"&&Array.from(s).length<=max&&!/[\u0000-\u001f\u007f-\u009f\ufffe\uffff]/u.test(s);
export function validComposition(items) {
 if(!Array.isArray(items)||items.length<1||items.length>8)return false;
 const ids=new Set(),cells=new Set();
 for(const w of items){
  if(!w||Object.keys(w).some(k=>!["id","kind","title","body","font","x","y","w","h"].includes(k))||!idPattern.test(w.id)||ids.has(w.id)||!kinds.includes(w.kind)||!fonts.includes(w.font)||!textOK(w.title,36)||!w.title.trim()||!textOK(w.body??"",120))return false;
  if(w.kind==="metric"&&(!(w.body||"").trim()||Array.from(w.body).length>16))return false;
  if(["calendar","weather"].includes(w.kind)&&w.body)return false;
  if(![w.x,w.y,w.w,w.h].every(Number.isInteger)||w.x<0||w.y<0||w.w<1||w.h<1||w.x+w.w>4||w.y+w.h>2)return false;
  ids.add(w.id);
  for(let y=w.y;y<w.y+w.h;y++)for(let x=w.x;x<w.x+w.w;x++){let key=y*4+x;if(cells.has(key))return false;cells.add(key);}
 }
 return true;
}
export function moveWidget(items,id,x,y,w,h){
 const next=items.map(item=>item.id===id?{...item,x,y,w,h}:{...item});
 return items.some(item=>item.id===id)&&validComposition(next)?next:null;
}
export function firstFree(items){for(let y=0;y<2;y++)for(let x=0;x<4;x++)if(!items.some(w=>x>=w.x&&x<w.x+w.w&&y>=w.y&&y<w.y+w.h))return{x,y};return null;}
export function newWidget(items,kind="text"){
 const pos=firstFree(items);if(!pos||!kinds.includes(kind))return null;
 let i=1;while(items.some(w=>w.id===`widget-${i}`))i++;
 return [...items,{id:`widget-${i}`,kind,title:{text:"NOTE",metric:"METRIC",art:"FORM STUDY",weather:"OUTLOOK",calendar:"LOCAL AGENDA"}[kind],body:kind==="metric"?"01":kind==="text"?"Something worth remembering.":"",font:"serif",...pos,w:1,h:1}];
}
export function compositionPreset(name="focus"){
 if(name==="minimal")return[{id:"note",kind:"text",title:"NOTE",body:"Make room for the important things.",font:"serif",x:0,y:0,w:4,h:2}];
 return [
  {id:"note",kind:"text",title:"TODAY'S INTENTION",body:"Do fewer things, with greater care.",font:"serif",x:0,y:0,w:2,h:1},
  {id:"metric",kind:"metric",title:"FOCUS",body:"03",font:"mono",x:2,y:0,w:1,h:1},
  {id:"art",kind:"art",title:"FORM STUDY",font:"sans",x:3,y:0,w:1,h:1},
  {id:"weather",kind:"weather",title:"OUTLOOK",font:"serif",x:0,y:1,w:2,h:1},
  {id:"thought",kind:"text",title:"MAKE SPACE",body:"Time for quiet work.",font:"sans",x:2,y:1,w:2,h:1}
 ];
}
export function compositionFile(raw){
 if(typeof raw!=="string"||new TextEncoder().encode(raw).length>8192)throw Error("Composition file must be at most 8 KiB.");
 const data=JSON.parse(raw);
 if(!data||Object.keys(data).sort().join(",")!=="version,widgets"||data.version!==1||!validComposition(data.widgets))throw Error("Invalid composition file.");
 return data.widgets;
}
