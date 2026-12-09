export const ORIGINAL_THEME = "original";
export const WIDTH = 800;
export const HEIGHT = 480;

export interface Scene extends Record<string, unknown> {
  id: string;
  kind: string;
  title: string;
  themeId?: string;
  showHeader?: boolean;
  showFooter?: boolean;
  photoIds?: string[];
}
export interface Rotation extends Record<string, unknown> {
  pageIds: string[];
  intervalMinutes: number;
  enabled: boolean;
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
  palette: {name: string; hex: string}[];
}
export interface Config {device: DeviceProfile}
export type SolarPhase = "day" | "night";
export type DisplayMode = "auto" | SolarPhase;

export function assertWorkspace(value: unknown): Workspace {
  if (typeof value !== "object" || value === null) throw new Error("Workspace unavailable");
  const w=value as Workspace;
  if (!Number.isSafeInteger(w.revision) || w.revision < 0 || !Number.isInteger(w.version) ||
      !Array.isArray(w.scenes) || w.scenes.length === 0 || !w.rotation || !Array.isArray(w.rotation.pageIds) ||
      w.scenes.some(s=>typeof s.id!=="string" || typeof s.title!=="string" || typeof s.kind!=="string") ||
      w.rotation.pageIds.length!==w.scenes.length || new Set(w.rotation.pageIds).size!==w.scenes.length ||
      w.rotation.pageIds.some(id=>!w.scenes.some(s=>s.id===id)) || typeof w.themeDefault!=="string") {
    throw new Error("Workspace format unavailable; open the classic editor");
  }
  return w;
}

export function patchScene(w: Workspace, id: string, patch: Partial<Pick<Scene,"title"|"themeId"|"showHeader"|"showFooter">>): Workspace {
  return {...w,scenes:w.scenes.map(s=>s.id===id?{...s,...patch}:s)};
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

export function renderPayload(w: Workspace,scene: Scene,presets: DisplayTheme[],mode: DisplayMode,solarPhase: SolarPhase) {
  const id=themeIdFor(w,scene,mode,solarPhase);
  if(id===ORIGINAL_THEME)return {scene:{...scene,themeId:ORIGINAL_THEME},photoIndex:0};
  const theme=allThemes(w,presets).find(t=>t.id===id);
  if(!theme)throw new Error("Selected theme unavailable; review configuration in the classic editor");
  return {scene,theme,photoIndex:0};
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
