import {createTheme} from "@mui/material/styles";
import {relayTokens,relayChrome,relayRuleHex,type RelayAppearance} from "./relayAppearance.ts";

const heading={fontFamily:'"Space Grotesk", system-ui, sans-serif',lineHeight:1.06,letterSpacing:"-.045em"};
export function relayEditorTheme(prefs:RelayAppearance){
  const chrome=relayChrome(prefs.surface),light=chrome.mode==="light";
  // The status pills always use the approved text/surface pairs. Semantic
  // control foregrounds use the darker member on light panels for contrast.
  const semantic=(role:{text:string;surface:string})=>light?{main:role.surface,contrastText:role.text}:{main:role.text,contrastText:role.surface};
  return createTheme({
    palette:{
      mode:chrome.mode,primary:{main:prefs.accent,contrastText:prefs.surface},
      background:{default:chrome.muiCanvas,paper:prefs.surface},
      text:{primary:chrome.muiText,secondary:chrome.muiMuted},
      success:semantic(relayTokens.passed),
      warning:semantic(relayTokens.pending),
      error:semantic(relayTokens.failed),
      divider:relayRuleHex(prefs.surface),
    },
    shape:{borderRadius:6},
    typography:{
      fontFamily:"Inter, system-ui, sans-serif",
      fontSize:15,body1:{fontSize:"15px",lineHeight:1.5},body2:{fontSize:"14px",lineHeight:1.5},
      h1:{...heading,fontWeight:650,fontSize:"clamp(38px, 4vw, 64px)"},
      h2:{...heading,fontWeight:650,fontSize:"26px"},h3:{...heading,fontWeight:600,fontSize:"19px"},
      subtitle1:{...heading,fontWeight:600,fontSize:"19px"},subtitle2:{fontWeight:650,fontSize:"14px"},
      caption:{fontSize:"12px",lineHeight:1.45},
      overline:{fontFamily:'"JetBrains Mono", monospace',fontSize:"11px",letterSpacing:".06em",lineHeight:1.6},
      button:{textTransform:"none",fontWeight:650},
    },
    components:{
      MuiButton:{defaultProps:{disableElevation:true,disableRipple:true},styleOverrides:{root:{"&.MuiButton-containedPrimary:hover":{backgroundColor:prefs.accent,color:prefs.surface,boxShadow:"inset 0 0 0 2px "+relayRuleHex(prefs.surface)}}}},
      MuiPaper:{defaultProps:{variant:"outlined"},styleOverrides:{root:{backgroundImage:"none"}}},
      MuiDialog:{styleOverrides:{paper:{backgroundImage:"none",border:"1px solid #657065"}}},
      MuiDialogTitle:{styleOverrides:{root:{...heading,fontSize:26,fontWeight:650}}},
      MuiNativeSelect:{styleOverrides:{select:{borderRadius:4}}},
      MuiCssBaseline:{styleOverrides:{body:{backgroundColor:chrome.canvas,color:chrome.text}}},
    }
  });
}

