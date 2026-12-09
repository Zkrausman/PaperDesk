// Explicit operator-entered compatibility, never a USB/Wi-Fi device probe.
export const setupSteps = Object.freeze(["Identify device","Preview","Feed setup","Configuration backup","First refresh"]);
export const maxBackupBytes = 64 * 1024;

export function deviceCompatibility(input, profile) {
  const expected = {
    model: "E1002", panel: `${profile.width}×${profile.height}`, inks: String(profile.palette.length),
    flash: String(profile.flashMiB), psram: String(profile.psramMiB),
  };
  const rows = Object.entries(expected).map(([key, value])=>{
    const reported = input[key] || "";
    return {key,expected:value,reported,state:!reported?"unknown":reported===value?"match":"mismatch"};
  });
  const state=rows.some(r=>r.state==="mismatch")?"mismatch":rows.some(r=>r.state==="unknown")?"unknown":"match";
  return {state,rows};
}

export function compatibilityMessage(state) {
  if(state==="mismatch")return "Reported hardware differs from the E1002 profile. Stop before flashing; verify the model and board specifications.";
  if(state==="match")return "Reported values match the E1002 profile. This is a manual compatibility comparison, not device detection or hardware verification.";
  return "Compatibility has not been established. Check the label and hardware specifications; leave unknown values blank.";
}

export function canPreviewRestore({fileSize,dirty,saving,restoring}) {
  return Number.isInteger(fileSize) && fileSize>0 && fileSize<=maxBackupBytes && !dirty && !saving && !restoring;
}

export function canConfirmRestore({receipt,confirmed,dirty,saving,restoring,previewPending}) {
  return typeof receipt==="string" && /^[a-f0-9]{48}$/.test(receipt) && confirmed===true && !dirty && !saving && !restoring && !previewPending;
}

export function restorePreviewRequest(workspace,presets,originalTheme) {
  const pageId=workspace.rotation.pageIds[0];
  const scene=workspace.scenes.find(s=>s.id===pageId);
  if(!scene)throw new Error("No first page");
  // The preview uses the replacement workspace's day/default theme, not
  // the currently saved workspace's cycle or custom themes.
  const themeId=scene.themeId || (workspace.themeSchedule?.enabled?workspace.themeSchedule.dayTheme:workspace.themeDefault) || originalTheme;
  if(themeId===originalTheme)return {scene:{...scene,themeId:originalTheme},photoIndex:0};
  const theme=[...(workspace.themes||[]),...presets].find(t=>t.id===themeId);
  if(!theme)throw new Error("Theme unavailable");
  return {scene,theme,photoIndex:0};
}
