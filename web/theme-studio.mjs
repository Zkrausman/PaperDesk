export const inks=["#20201E","#F7F5EF","#D85045","#F0C84B","#588469","#39769B"];
export const roles=["background","text","accent","secondary"];
export const originalTheme="original";
export const maxCustomThemes=12;
const lum=ink=>{
 const values=[1,3,5].map(i=>parseInt(ink.slice(i,i+2),16)/255).map(v=>v<=.04045?v/12.92:((v+.055)/1.055)**2.4);
 return values[0]*.2126+values[1]*.7152+values[2]*.0722;
};
export function contrastRatio(a,b){const x=lum(a),y=lum(b);return (Math.max(x,y)+.05)/(Math.min(x,y)+.05);}
export function validateTheme(t){
 if(!t||!/^[a-z][a-z0-9-]{0,47}$/.test(t.id)||t.id===originalTheme)return "Invalid theme identifier.";
 if(typeof t.name!=="string"||!t.name.trim()||t.name.trim()!==t.name||[...t.name].length>40||/[\u0000-\u001f\u007f-\u009f\ufffe\uffff]/u.test(t.name))return "Name must contain 1–40 printable characters.";
 if(roles.some(role=>!inks.includes(String(t[role]).toUpperCase())))return "Choose only the six display inks.";
 if(contrastRatio(t.text,t.background)<4.5)return "Text/background needs at least 4.5:1 contrast.";
 if(contrastRatio(t.accent,t.background)<3)return "Accent/background needs at least 3:1 contrast.";
 if(contrastRatio(t.secondary,t.background)<3)return "Secondary/background needs at least 3:1 contrast.";
 return null;
}
export function effectiveTheme(scene,workspaceDefault,presets,custom){
 const id=scene?.themeId||workspaceDefault||originalTheme;
 if(id===originalTheme)return null;
 return [...presets,...custom].find(t=>t.id===id)||null;
}
export function deleteThemeReference(id,workspaceDefault,scenes,custom){
 if(!custom.some(t=>t.id===id))return null;
 return {themeDefault:workspaceDefault===id?originalTheme:workspaceDefault,scenes:scenes.map(s=>s.themeId===id?{...s,themeId:""}:s),themes:custom.filter(t=>t.id!==id)};
}
export function editorAppearance(value){return value==="dark"?"dark":"light";}
export function themeFile(t){const error=validateTheme(t);if(error)throw Error(error);return JSON.stringify({version:1,theme:Object.fromEntries(["id","name",...roles].map(k=>[k,t[k]]))},null,2)+"\n";}
