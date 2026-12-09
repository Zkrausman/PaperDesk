import {compositionPreset} from "../../web/widget-studio.mjs";
import {defaultArtFrame,isArtFrameKind} from "../../web/gallery-design.mjs";
import {afterPageRemoved,validAdaptive} from "../../web/adaptive-scenes.mjs";
import {deleteThemeReference,validateTheme,maxCustomThemes} from "../../web/theme-studio.mjs";
import {resetDeletedCycle} from "../../web/theme-cycle.mjs";
import {pageAtElapsed,photoAtElapsed} from "../../web/rotation.mjs";
export const WORKSPACE_VERSION=15;
export const ORIGINAL_THEME = "original";
export const WIDTH = 800;
export const HEIGHT = 480;

export type SceneKind = "agenda"|"gallery"|"weather"|"ambient"|"generative"|"astronomy"|"museum"|"custom"|"seasonal";
export const sceneKinds:SceneKind[]=["weather","ambient","generative","seasonal","astronomy","museum","gallery","agenda","custom"];
export interface ArtFrame extends Record<string,unknown>{mat:number;border:number;matInk:string;borderInk:string;fit:"contain"|"cover";themeInks?:boolean}
export interface AdaptiveRule extends Record<string,unknown>{pageId:string;mode:"time"|"daylight"|"dark";days:number;start:number;end:number}
export interface AdaptiveSchedule extends Record<string,unknown>{zone:string;fallback:string;rules:AdaptiveRule[]}
export interface Scene extends Record<string, unknown> {
  id: string;
  kind: string;
  title: string;
  themeId?: string;
  showHeader?: boolean;
  showFooter?: boolean;
  photoIds?: string[];
  accent?: string;
  widgets?: string[];
  template?: string;
  photoFit?: string;
  photoDither?: string;
  photoIntervalMinutes?: number;
  useCalendar?: boolean;
  calendarDate?: string;
  weatherUnit?: string;
  artStyle?: string;
  artDate?: string;
  seasonalMode?: string;
  skyView?: string;
  skyLatitude?: number|null;
  skyLongitude?: number|null;
  skyZone?: string;
  skyDate?: string;
  museumWork?: string;
  museumCollection?: string;
  museumCaption?: boolean;
  museumContext?: boolean;
  artFrame?: ArtFrame|null;
  composition?: unknown[];
}
export interface Rotation extends Record<string, unknown> {
  pageIds: string[];
  intervalMinutes: number;
  enabled: boolean;
  adaptive?: AdaptiveSchedule|null;
}
export interface ThemeSchedule extends Record<string, unknown> {
  enabled: boolean;
  dayTheme: string;
  nightTheme: string;
}
export interface DisplayTheme extends Record<string, unknown> {
  id: string;
  name: string;
  background: string;
  text: string;
  accent: string;
  secondary: string;
}
export interface Workspace extends Record<string, unknown> {
  version: number;
  revision: number;
  scenes: Scene[];
  rotation: Rotation;
  themeDefault: string;
  themeSchedule?: ThemeSchedule | null;
  themes?: DisplayTheme[];
}
export interface DeviceProfile {
  name: string;
  width: number;
  height: number;
  flashMiB: number;
  psramMiB: number;
  palette: {name: string; hex: string}[];
}
export interface Config {device: DeviceProfile}
export type SolarPhase = "day" | "night";
export type DisplayMode = "auto" | SolarPhase;

export function assertWorkspace(value: unknown): Workspace {
  if (typeof value !== "object" || value === null) throw new Error("Workspace unavailable");
  const w=value as Workspace;
  if (!Number.isSafeInteger(w.revision) || w.revision < 0 || w.version!==WORKSPACE_VERSION ||
      !Array.isArray(w.scenes) || w.scenes.length === 0 || w.scenes.length>8 || !w.rotation || !Array.isArray(w.rotation.pageIds) ||
      w.scenes.some(s=>!s || typeof s.id!=="string" || !/^[a-z0-9-]{1,48}$/.test(s.id) || typeof s.title!=="string" || !titleValid(s.title) || !sceneKinds.includes(s.kind as SceneKind)) ||
      !intervalValid(w.rotation.intervalMinutes) || typeof w.rotation.enabled!=="boolean" ||
      w.rotation.pageIds.length!==w.scenes.length || new Set(w.rotation.pageIds).size!==w.scenes.length ||
      w.rotation.pageIds.some(id=>!w.scenes.some(s=>s.id===id)) || typeof w.themeDefault!=="string" ||
      (w.rotation.adaptive!=null&&!validAdaptive(w.rotation.adaptive,w.rotation.pageIds))) {
    throw new Error("Workspace format unavailable; open the classic editor");
  }
  return w;
}

export type ScenePatch=Partial<Scene>;
export function patchScene(w:Workspace,id:string,patch:ScenePatch):Workspace{
  return {...w,scenes:w.scenes.map(s=>s.id===id?{...s,...patch,id:s.id,kind:s.kind}:s)};
}

const sceneTitles:Record<SceneKind,string>={agenda:"New dashboard",gallery:"New gallery",weather:"The week ahead",ambient:"Quiet horizon",generative:"Edition of the day",seasonal:"Seasonal Art",astronomy:"Tonight’s sky",museum:"Personal museum",custom:"A deliberate day"};
export function createScene(w:Workspace,kind:SceneKind):{workspace:Workspace;id:string}|null{
  if(w.scenes.length>=8||!sceneKinds.includes(kind))return null;
  let n=1;while(w.scenes.some(s=>s.id===`${kind}-${n}`))n++;
  const id=`${kind}-${n}`;
  const scene:Scene={id,kind,title:sceneTitles[kind],accent:"#39769B",widgets:kind==="agenda"?["agenda","calendar","gallery"]:[kind]};
  if(kind==="agenda")scene.template="classic";
  if(kind==="weather")scene.weatherUnit="F";
  if(kind==="ambient")scene.artStyle="horizon";
  if(kind==="generative")scene.artStyle="geometry";
  if(kind==="seasonal"){scene.seasonalMode="auto";scene.artFrame=defaultArtFrame() as ArtFrame;}
  if(kind==="museum"){scene.museumWork="daily";scene.museumCaption=true;scene.museumContext=true;}
  if(kind==="astronomy")scene.skyView="tonight";
  if(kind==="custom")scene.composition=compositionPreset();
  return {workspace:{...w,scenes:[...w.scenes,scene],rotation:{...w.rotation,pageIds:[...w.rotation.pageIds,id]}},id};
}

export function duplicateScene(w:Workspace,id:string):{workspace:Workspace;id:string}|null{
  const original=w.scenes.find(s=>s.id===id);
  if(!original||!sceneKinds.includes(original.kind as SceneKind))return null;
  const result=createScene(w,original.kind as SceneKind);if(!result)return null;
  const title=Array.from(original.title).slice(0,43).join("")+" copy";
  return {id:result.id,workspace:patchScene(result.workspace,result.id,{...structuredClone(original),title})};
}
export function removeScene(w:Workspace,id:string):{workspace:Workspace;id:string}|null{
  if(w.scenes.length<=1||!w.scenes.some(s=>s.id===id))return null;
  const index=w.rotation.pageIds.indexOf(id);
  const pageIds=w.rotation.pageIds.filter(pageId=>pageId!==id);
  const rotation:Rotation={...w.rotation,pageIds};
  if(rotation.adaptive)rotation.adaptive=afterPageRemoved(rotation.adaptive,pageIds) as AdaptiveSchedule;
  return {workspace:{...w,scenes:w.scenes.filter(s=>s.id!==id),rotation},id:pageIds[Math.min(index,pageIds.length-1)]};
}
export function intervalValid(n:number):boolean{return Number.isInteger(n)&&n>=5&&n<=1440;}
export function dateValid(date:string):boolean{
  if(date==="")return true;
  const match=/^(\d{4})-\d{2}-\d{2}$/.exec(date);if(!match||Number(match[1])<1970||Number(match[1])>2100)return false;
  const d=new Date(date+"T00:00:00Z");return Number.isFinite(d.getTime())&&d.toISOString().slice(0,10)===date;
}
export function sceneDefaultsForPhotos(scene:Scene):ScenePatch{
  return {photoIds:scene.photoIds||[],photoFit:scene.photoFit||"cover",photoDither:scene.photoDither||"ordered",photoIntervalMinutes:scene.photoIntervalMinutes||30};
}
export function makeArtFrame(scene:Scene):ArtFrame{
  return {...(scene.artFrame||defaultArtFrame())} as ArtFrame;
}
export function fitArtToDisplay(scene:Scene):ScenePatch{
  if(!isArtFrameKind(scene.kind)||scene.kind==="gallery"&&!scene.photoIds?.length)return {};
  const artFrame=defaultArtFrame() as ArtFrame;
  const patch:ScenePatch={artFrame,showHeader:false,showFooter:false};
  if(scene.kind==="gallery")Object.assign(patch,sceneDefaultsForPhotos(scene),{photoFit:"cover"});
  else if(scene.kind==="museum"||scene.kind==="seasonal"){patch.museumCaption=false;if(scene.kind==="museum")patch.museumContext=false;}
  else artFrame.fit="cover";
  return patch;
}
export function nextPageAt(rotation:Rotation,elapsed:number,anchorId:string):string{
  const anchor=rotation.pageIds.indexOf(anchorId);
  return pageAtElapsed(rotation,Math.max(0,elapsed),Math.max(0,anchor)) as string;
}
export function photoIndexAt(scene:Scene,elapsed:number,index:number):number{
  const ids=scene.photoIds||[];
  if(!ids.length)return 0;
  const id=photoAtElapsed({pageIds:ids,intervalMinutes:scene.photoIntervalMinutes??30},Math.max(0,elapsed),Math.min(index,ids.length-1));
  return ids.indexOf(id);
}
export function uniqueThemeName(w:Workspace,presets:DisplayTheme[],base:string):string{
  const names=new Set(allThemes(w,presets).map(t=>t.name.toLowerCase()));
  const safe=base.trim()||"Custom theme";
  let name=Array.from(safe).slice(0,40).join("");let n=2;
  while(names.has(name.toLowerCase())){const suffix=` ${n++}`;name=Array.from(safe).slice(0,40-suffix.length).join("")+suffix;}
  return name;
}
export function makeCustomTheme(w:Workspace,presets:DisplayTheme[],base:DisplayTheme,name:string):DisplayTheme|null{
  if((w.themes||[]).length>=maxCustomThemes)return null;
  let n=1;while((w.themes||[]).some(t=>t.id===`custom-${n}`))n++;
  return {...base,id:`custom-${n}`,name:uniqueThemeName(w,presets,name)};
}
export function stageTheme(w:Workspace,presets:DisplayTheme[],theme:DisplayTheme):{workspace?:Workspace;error?:string}{
  const problem=validateTheme(theme);
  if(problem)return {error:problem};
  if(!theme.id.startsWith("custom-"))return {error:"Create a custom theme first."};
  if(allThemes(w,presets).some(t=>t.id!==theme.id&&t.name.toLowerCase()===theme.name.toLowerCase()))return {error:"Choose a unique theme name."};
  const themes=w.themes||[],index=themes.findIndex(t=>t.id===theme.id);
  if(index<0&&themes.length>=maxCustomThemes)return {error:"Workspace supports up to 12 custom themes."};
  return {workspace:{...w,themes:index<0?[...themes,{...theme}]:themes.map(t=>t.id===theme.id?{...theme}:t)}};
}
export function removeTheme(w:Workspace,id:string):Workspace|null{
  const result=deleteThemeReference(id,w.themeDefault,w.scenes,w.themes||[]);
  if(!result)return null;
  return {...w,...result,themeSchedule:resetDeletedCycle(w.themeSchedule,id) as ThemeSchedule|null};
}

export function moveScene(w: Workspace,id: string,direction: -1|1): Workspace {
  const ids=w.rotation.pageIds,from=ids.indexOf(id),to=from+direction;
  if(from<0||to<0||to>=ids.length)return w;
  const next=[...ids];[next[from],next[to]]=[next[to],next[from]];
  return {...w,rotation:{...w.rotation,pageIds:next}};
}

export function allThemes(w: Workspace,presets: DisplayTheme[]): DisplayTheme[] {
  return [...presets,...(w.themes||[])];
}

export function themeIdFor(w: Workspace,scene: Scene,mode: DisplayMode,solarPhase: SolarPhase): string {
  if(scene.themeId)return scene.themeId;
  const schedule=w.themeSchedule;
  if(schedule?.enabled)return (mode==="auto"?solarPhase:mode)==="night"?schedule.nightTheme:schedule.dayTheme;
  return w.themeDefault || ORIGINAL_THEME;
}

export function renderPayload(w: Workspace,scene: Scene,presets: DisplayTheme[],mode: DisplayMode,solarPhase: SolarPhase,photoIndex=0) {
  const id=themeIdFor(w,scene,mode,solarPhase);
  if(id===ORIGINAL_THEME)return {scene:{...scene,themeId:ORIGINAL_THEME},photoIndex};
  const theme=allThemes(w,presets).find(t=>t.id===id);
  if(!theme)throw new Error("Selected theme unavailable; review configuration in the classic editor");
  return {scene,theme,photoIndex};
}

export function toggleSchedule(w: Workspace,enabled: boolean): Workspace {
  const schedule=w.themeSchedule;
  return {...w,themeSchedule:{...(schedule||{}),enabled,dayTheme:schedule?.dayTheme||w.themeDefault,nightTheme:schedule?.nightTheme||"midnight"}};
}

export function setScheduleTheme(w: Workspace,field: "dayTheme"|"nightTheme",themeId: string): Workspace {
  const schedule=w.themeSchedule || {enabled:true,dayTheme:w.themeDefault,nightTheme:"midnight"};
  return {...w,themeSchedule:{...schedule,[field]:themeId}};
}

export function titleValid(title: string): boolean {
  return Array.from(title.trim()).length>0 && Array.from(title).length<=48 && !/[\p{Cc}\ufffe\uffff]/u.test(title);
}

export function friendlyKind(kind: string): string {
  return ({"agenda":"Agenda","gallery":"Photo gallery","weather":"Weather","ambient":"Ambient art","generative":"Daily art","astronomy":"Tonight’s sky","museum":"Personal museum","custom":"Widget studio","seasonal":"Seasonal artwork"} as Record<string,string>)[kind] || kind;
}
