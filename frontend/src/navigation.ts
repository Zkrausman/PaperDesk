import {saveShortcut,sceneForKey,tabForKey} from "../../web/studio-navigation.mjs";

export const inspectorOrder=["content","appearance","schedule"] as const;
export type InspectorTab=typeof inspectorOrder[number];
export const shouldSaveWorkspace=saveShortcut;
export function sceneKeyboardTarget(ids:string[],id:string,key:string):string|null{
  return sceneForKey(ids,id,key);
}
export function inspectorKeyboardTarget(tab:InspectorTab,key:string):InspectorTab|null{
  return tabForKey(tab,key,inspectorOrder) as InspectorTab|null;
}
