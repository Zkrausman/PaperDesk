// Local editor-only Relay preferences. Never put these values into a
// workspace, display theme, renderer payload, device package or receipt.
export const appearanceKey="paperdesk.relay.preferences.v1";
export const relayPresets={
  Carbon:{surface:"#201f21",accent:"#ffd05b"},
  Phosphor:{surface:"#151a17",accent:"#c0f583"},
  Ember:{surface:"#211918",accent:"#ff997c"},
  Ultraviolet:{surface:"#201c2a",accent:"#cbb2ff"},
  Glacier:{surface:"#152027",accent:"#85d9f7"},
  Parchment:{surface:"#fffbef",accent:"#794600"},
  Porcelain:{surface:"#f5faff",accent:"#195794"},
} as const;
export type RelayPreset=keyof typeof relayPresets;
export type RelayAppearance={preset:RelayPreset|"Custom";surface:string;accent:string;compact:boolean};
export const relayDefault:Readonly<RelayAppearance>={preset:"Carbon",...relayPresets.Carbon,compact:false};
export const relayTokens={
  canvas:"#0e1110",text:"#f2f3ed",muted:"#b3bbb4",
  muiCanvas:"#0d100f",muiText:"#f3f4ed",muiMuted:"#bcc3bb",
  pending:{text:"#ffdc95",surface:"#3b301d"},
  passed:{text:"#a6e8c2",surface:"#203329"},
  historical:{text:"#d4c9ee",surface:"#322c3d"},
  // Product-specific failure state, intentionally not classified as history.
  failed:{text:"#ffb6a5",surface:"#432821"},
} as const;

export const relayLightTokens={
  canvas:"#eef0ed",text:"#202420",muted:"#505a53",
  muiCanvas:"#eef0ed",muiText:"#202420",muiMuted:"#505a53",
} as const;
export type RelayMode="dark"|"light";

export const validHex=(v:unknown):v is string=>typeof v==="string"&&/^#[0-9a-f]{6}$/i.test(v);
export function luminance(hex:string):number{
  if(!validHex(hex))return NaN;
  const rgb=[1,3,5].map(i=>parseInt(hex.slice(i,i+2),16)/255).map(x=>x<=.04045?x/12.92:((x+.055)/1.055)**2.4);
  return .2126*rgb[0]+.7152*rgb[1]+.0722*rgb[2];
}
export function accentContrast(surface:string,accent:string):number{
  const background=luminance(surface),foreground=luminance(accent);
  return (Math.max(background,foreground)+.05)/(Math.min(background,foreground)+.05);
}
export function validRelayColors(surface:unknown,accent:unknown):boolean{
  if(!validHex(surface)||!validHex(accent))return false;
  const bg=luminance(surface);
  return (bg<.075||bg>=.65)&&accentContrast(surface,accent)>=4.5;
}
export function surfaceMode(surface:string):RelayMode{return luminance(surface)>=.65?"light":"dark";}
export function relayChrome(surface:string){
  const mode=surfaceMode(surface),light=mode==="light";
  return {mode,...(light?relayLightTokens:relayTokens),headerLabel:light?"#202420":"#ffffff",shade:light?"black":"white",mixPercent:light?22:18};
}
// Material UI's color utilities require concrete hex; CSS uses the exact
// approved color-mix expression (18% white in dark, 22% black in light).
export function relayRuleHex(surface:string):string{
  if(!validHex(surface))return "#484749";
  const light=surfaceMode(surface)==="light";
  return "#"+[1,3,5].map(i=>Math.round(parseInt(surface.slice(i,i+2),16)*(light ? .78 : .82)+(light ? 0 : 255*.18)).toString(16).padStart(2,"0")).join("");
}
// Inherited by the main shell and portaled dialogs without inline styles.
export function relayStyleVariables(prefs:RelayAppearance){
  const chrome=relayChrome(prefs.surface);
  return {
    "--pd-selected-surface":prefs.surface,"--pd-selected-accent":prefs.accent,
    "--pd-selected-mode":chrome.mode,"--pd-selected-canvas":chrome.canvas,"--pd-selected-text":chrome.text,
    "--pd-selected-muted":chrome.muted,"--pd-selected-muted-surface":chrome.muiMuted,
    "--pd-selected-header-label":chrome.headerLabel,"--pd-selected-shade":chrome.shade,
    "--pd-selected-rule":`color-mix(in srgb, ${prefs.surface}, ${chrome.shade} ${chrome.mixPercent}%)`,
    "--pd-selected-row":prefs.compact?"8px":"16px",
  };
}
export function isPreset(value:unknown):value is RelayPreset{
  return typeof value==="string"&&Object.prototype.hasOwnProperty.call(relayPresets,value);
}
function normalize(raw:unknown):RelayAppearance|null{
  if(!raw||typeof raw!=="object")return null;
  const v=raw as Partial<RelayAppearance>;
  if(typeof v.compact!=="boolean"||!validHex(v.surface)||!validHex(v.accent)||!validRelayColors(v.surface,v.accent))return null;
  const surface=v.surface.toLowerCase(),accent=v.accent.toLowerCase();
  if(v.preset==="Custom")return {preset:"Custom",surface,accent,compact:v.compact};
  // A named preset is exactly the approved immutable color pair. A
  // different valid pair must be explicitly stored as Custom instead.
  if(!isPreset(v.preset)||relayPresets[v.preset].surface!==surface||relayPresets[v.preset].accent!==accent)return null;
  return {preset:v.preset,surface,accent,compact:v.compact};
}
type PreferenceReader={getItem:(key:string)=>string|null};
type PreferenceWriter={setItem:(key:string,value:string)=>void};
export function readRelayAppearance(storage:PreferenceReader):{prefs:RelayAppearance;persistent:boolean}{
  try{
    const raw=storage.getItem(appearanceKey);
    if(raw===null)return {prefs:{...relayDefault},persistent:true};
    try{return {prefs:normalize(JSON.parse(raw))||{...relayDefault},persistent:true};}
    catch{return {prefs:{...relayDefault},persistent:true};}
  }catch{return {prefs:{...relayDefault},persistent:false};}
}
export function writeRelayAppearance(storage:PreferenceWriter,prefs:RelayAppearance):boolean{
  const clean=normalize(prefs);
  if(!clean)return false;
  try{storage.setItem(appearanceKey,JSON.stringify(clean));return true;}catch{return false;}
}
export function choosePreset(prefs:RelayAppearance,preset:RelayPreset):RelayAppearance{
  return {preset,...relayPresets[preset],compact:prefs.compact};
}
export function chooseCustom(prefs:RelayAppearance,surface:string,accent:string):RelayAppearance|null{
  if(!validRelayColors(surface,accent))return null;
  return {preset:"Custom",surface:surface.toLowerCase(),accent:accent.toLowerCase(),compact:prefs.compact};
}
export function chooseDensity(prefs:RelayAppearance,compact:boolean):RelayAppearance{return {...prefs,compact};}

export const studioDestinations=[
  {id:"workspace",label:"Workspace",glyph:"⊞"},
  {id:"themes",label:"Display themes",glyph:"◒"},
  {id:"week",label:"Week plan",glyph:"▦"},
  {id:"device",label:"Device lab",glyph:"◫"},
  {id:"settings",label:"Settings",glyph:"⚙"},
] as const;
export type StudioView=typeof studioDestinations[number]["id"];
export function canNavigateStudio(current:StudioView,target:StudioView,ready:boolean,locked:boolean,themeDirty:boolean):boolean{
  if(current===target)return !locked;
  if(locked||themeDirty)return false;
  return target==="workspace"||target==="settings"||ready;
}
