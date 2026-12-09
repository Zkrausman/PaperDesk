import {useState,useId,type ReactNode} from "react";
import {Box,Button,Dialog,DialogActions,DialogContent,DialogTitle,FormControlLabel,GlobalStyles,Stack,Switch,TextField,Typography} from "@mui/material";
import {accentContrast,chooseCustom,chooseDensity,choosePreset,relayDefault,relayPresets,surfaceMode,relayStyleVariables,validHex,validRelayColors,readRelayAppearance,writeRelayAppearance,type RelayAppearance,type RelayPreset} from "./relayAppearance.ts";

const storage={
  getItem:(key:string)=>globalThis.localStorage.getItem(key),
  setItem:(key:string,value:string)=>globalThis.localStorage.setItem(key,value),
};
export function useRelayAppearance(){
  const [prefs,setPrefsState]=useState(()=>readRelayAppearance(storage));
  function save(value:RelayAppearance){
    // The preference remains usable even if the browser refuses storage.
    const persistent=writeRelayAppearance(storage,value);
    setPrefsState({prefs:value,persistent});
  }
  return {...prefs,save};
}

// Emit inherited variables in a nonce-bearing Emotion stylesheet, not style
// attributes. Portaled dialogs inherit the same variables at document root.
export function RelayGlobals({prefs}:{prefs:RelayAppearance}){
  return <GlobalStyles styles={{
    ":root":relayStyleVariables(prefs),
    ".MuiDialog-paper :focus-visible":{outline:"3px solid "+prefs.accent,outlineOffset:"2px"},
  }}/>;
}

export type RelayStatusKind="pending"|"passed"|"historical"|"failed";
const glyph:Record<RelayStatusKind,string>={pending:"◷",passed:"✓",historical:"↺",failed:"!"};
export function RelayStatus({kind,children}:{kind:RelayStatusKind;children:ReactNode}){
  return <span className={"pd-status pd-status-"+kind} role="status"><span aria-hidden="true">{glyph[kind]}</span>{children}</span>;
}

function HexField({label,value,set}:{label:string;value:string;set:(v:string)=>void}){
  const id=useId();
  return <Box className="pd-color-field">
    <TextField id={id} size="small" fullWidth label={label+" hex"} value={value} onChange={e=>set(e.target.value)} error={!validHex(value)} slotProps={{htmlInput:{maxLength:7,autoComplete:"off",spellCheck:false}}}/>
    <input type="color" aria-label={label+" color picker"} value={validHex(value)?value:"#000000"} onChange={e=>set(e.target.value)}/>
  </Box>;
}
export function ThemePicker({prefs,save}:{prefs:RelayAppearance;save:(p:RelayAppearance)=>void}){
  const [editing,setEditing]=useState(false);
  const [surface,setSurface]=useState(prefs.surface),[accent,setAccent]=useState(prefs.accent);
  const valid=validRelayColors(surface,accent);
  const colorsValid=validHex(surface)&&validHex(accent);
  function startEdit(){setSurface(prefs.surface);setAccent(prefs.accent);setEditing(true);}
  return <Stack spacing={2}>
    {(["dark","light"] as const).map(mode=><Box className="pd-scheme-group" key={mode} role="group" aria-label={mode==="dark"?"Dark schemes":"Light schemes"}>
      <Typography variant="subtitle2" component="h3">{mode==="dark"?"Dark":"Light"}</Typography>
      <Box className="pd-relay-picker">
        {(Object.entries(relayPresets) as [RelayPreset,{surface:string;accent:string}][]).filter(([,pair])=>surfaceMode(pair.surface)===mode).map(([name,pair])=><button key={name} type="button" className="pd-palette-tile" aria-pressed={prefs.preset===name} onClick={()=>{setEditing(false);save(choosePreset(prefs,name));}}>
          <Box className="pd-palette-sample" sx={{backgroundColor:pair.surface,color:pair.accent}}><span>Aa</span><i aria-hidden="true"/></Box>
          <span>{name}</span>
        </button>)}
      </Box>
    </Box>)}
    <Box className="pd-setting-row">
      <Box><Typography variant="h3">Custom theme{prefs.preset==="Custom"?" · active":""}</Typography><Typography variant="body2" color="text.secondary">Choose your own dark or light surface and readable accent.</Typography></Box>
      <Button variant="outlined" onClick={startEdit} disabled={editing}>Edit colors</Button>
    </Box>
    {editing&&<Box className="pd-custom-editor">
      <Box className="pd-custom-fields"><HexField label="Surface" value={surface} set={setSurface}/><HexField label="Accent" value={accent} set={setAccent}/></Box>
      <Box className="pd-custom-preview" sx={{backgroundColor:colorsValid?surface:prefs.surface,color:colorsValid?accent:prefs.accent}}>
        <Typography variant="h3">Workspace preview</Typography><Typography variant="caption" component="div">Selected scene · local preview</Typography>
      </Box>
      <Typography variant="body2" role="status" aria-live="polite" color={valid?"success.main":"text.secondary"}>{valid?`Accent/surface contrast ${accentContrast(surface,accent).toFixed(2)}:1 · ${surfaceMode(surface)}-theme target met.`:"Use two six-digit hex colors, a dark or light surface, and an accent with at least 4.5:1 contrast."}</Typography>
      <Stack direction="row" spacing={1}><Button onClick={()=>setEditing(false)}>Cancel</Button><Button variant="contained" disabled={!valid} onClick={()=>{const next=chooseCustom(prefs,surface,accent);if(next){setEditing(false);save(next);}}}>Apply theme</Button></Stack>
    </Box>}
  </Stack>;
}

export function AppearanceDialog({open,onClose,prefs,save}:{open:boolean;onClose:()=>void;prefs:RelayAppearance;save:(p:RelayAppearance)=>void}){
  return <Dialog open={open} onClose={onClose} fullWidth maxWidth="sm" aria-labelledby="pd-appearance-title">
    <DialogTitle id="pd-appearance-title">Color scheme</DialogTitle>
    <DialogContent><Typography variant="body2" color="text.secondary" sx={{mb:2}}>Choose the editor appearance. Physical display inks and themes stay unchanged.</Typography>
      <ThemePicker key={open?"shown":"closed"} prefs={prefs} save={v=>{save(v);onClose();}}/>
    </DialogContent>
    <DialogActions><Button onClick={onClose}>Close</Button></DialogActions>
  </Dialog>;
}

export function AppearanceSettings({prefs,save,persistent}:{prefs:RelayAppearance;save:(p:RelayAppearance)=>void;persistent:boolean}){
  const [confirm,setConfirm]=useState(false);
  return <Box className="pd-settings-workspace">
    <Box><Typography variant="overline" color="text.secondary">PaperDesk / local preferences</Typography><Typography variant="h1" component="h1">Settings</Typography><Typography variant="body1" color="text.secondary">Choose how this studio looks and reads.</Typography></Box>
    <section className="pd-settings-panel">
      <Typography variant="h2" component="h2">Appearance</Typography><Typography variant="body2" color="text.secondary">Seven Relay presets or a custom light or dark theme. This changes only the editor.</Typography>
      <ThemePicker prefs={prefs} save={save}/>
    </section>
    <section className="pd-settings-panel">
      <Typography variant="h2" component="h2">Display</Typography>
      <Box className="pd-setting-row"><Box><Typography variant="h3">Compact rows</Typography><Typography variant="body2" color="text.secondary">Fit more scenes and records in the workspace.</Typography></Box>
        <FormControlLabel control={<Switch checked={prefs.compact} onChange={e=>save(chooseDensity(prefs,e.target.checked))} slotProps={{input:{"aria-label":"Compact rows"}}}/>} label={prefs.compact?"On":"Off"}/>
      </Box>
      <Typography variant="body2" color="text.secondary">The E1002 display theme, six-ink palette and sunrise/sunset behavior are configured separately in Display themes and scene Appearance.</Typography>
    </section>
    <Box className="pd-setting-row"><Typography variant="body2" color="text.secondary" role="status">{persistent?"Preferences are stored in this browser when local storage is available.":"Changes apply for this session. Browser storage is unavailable."}</Typography><Button variant="outlined" onClick={()=>setConfirm(true)}>Restore defaults</Button></Box>
    <Dialog open={confirm} onClose={()=>setConfirm(false)} aria-labelledby="pd-reset-title"><DialogTitle id="pd-reset-title">Restore default appearance?</DialogTitle><DialogContent>Use Carbon and standard row spacing. Your saved workspace and physical display settings will not change.</DialogContent><DialogActions><Button onClick={()=>setConfirm(false)}>Cancel</Button><Button variant="contained" onClick={()=>{save({...relayDefault});setConfirm(false);}}>Restore</Button></DialogActions></Dialog>
  </Box>;
}
