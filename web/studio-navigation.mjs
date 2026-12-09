// Predictable keyboard navigation for the editor; independent of rendering.
export const inspectorTabs=Object.freeze(["appearance","content","schedule"]);
export function tabForKey(current,key,tabs=inspectorTabs){
 const i=tabs.indexOf(current);if(i<0||!tabs.length)return null;
 switch(key){
  case "ArrowLeft":return tabs[(i+tabs.length-1)%tabs.length];
  case "ArrowRight":return tabs[(i+1)%tabs.length];
  case "Home":return tabs[0];
  case "End":return tabs[tabs.length-1];
  default:return null;
 }
}
export function sceneForKey(ids,current,key){
 const index=ids.indexOf(current);if(index<0||!ids.length)return null;
 switch(key){
  case "ArrowUp":case "ArrowLeft":return ids[Math.max(0,index-1)];
  case "ArrowDown":case "ArrowRight":return ids[Math.min(ids.length-1,index+1)];
  case "Home":return ids[0];
  case "End":return ids[ids.length-1];
  default:return null;
 }
}
export function saveShortcut(event){
 return !event.defaultPrevented&&!event.repeat&&!event.altKey&&!event.shiftKey&&
  !!(event.ctrlKey||event.metaKey)&&String(event.key).toLowerCase()==="s";
}
export const sceneTypes=Object.freeze({gallery:"Photo gallery",agenda:"Optional agenda",weather:"Seven-day forecast",ambient:"Ambient art",generative:"Daily art",seasonal:"Seasonal art",astronomy:"Astronomy",museum:"Personal museum",custom:"Widget composition"});
