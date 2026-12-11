// Fixed messages: never display raw transport exceptions, paths, credentials
// or arbitrary server bodies in the setup diagnostics.
export function setupFailureMessage(status) {
  if (status === 400 || status === 422) return "Setup preview could not validate this page. Review its settings and local imports, render it again, then retry Device lab.";
  if (status === 404) return "Setup preview is unavailable. Confirm the current PaperDesk host is running and reload the editor.";
  if (Number.isInteger(status) && status >= 500) return "The local host could not complete setup preview. Check its terminal, keep your saved workspace intact, and retry.";
  return "Could not complete the local setup check. Keep PaperDesk running, open its printed loopback address, and retry. No connection to the E1002 was tested.";
}
export function setupFailureMessageFromError(error) {
  const status = error && typeof error === "object" ? error.status : undefined;
  return setupFailureMessage(status);
}

export function setupBackupState(workspace, dirty, saving) {
  const revision = workspace?.revision;
  if (!Number.isSafeInteger(revision) || revision < 0) {
    return {
      label: "Download saved configuration",
      disabled: true,
      message: "The workspace is not available yet. Keep the editor open and retry after it loads.",
    };
  }
  if (saving) {
    return {
      label: revision === 0 ? "Download workspace baseline" : "Download saved configuration",
      disabled: true,
      message: "Workspace save is in progress. Wait for it to finish before downloading a backup.",
    };
  }
  if (revision === 0) {
    return {
      label: "Download workspace baseline",
      disabled: false,
      message: "Initial workspace baseline · revision 0. The download contains host workspace state only; unsaved browser edits are excluded. Save the workspace to persist your setup.",
    };
  }
  return {
    label: "Download saved configuration",
    disabled: false,
    message: dirty
      ? "A download contains the last saved workspace only. Save edits first if they should be included; keep the backup private."
      : "Download the saved pages, themes, schedules and photo references. Keep the backup private.",
  };
}

export function setupBackupDownloadedMessage(revision, dirty, currentRevision = revision) {
  if (Number.isSafeInteger(currentRevision) && currentRevision !== revision) {
    return `Downloaded workspace revision ${revision}; the current revision is ${currentRevision}. This backup predates the latest save${dirty ? "; unsaved edits were also excluded" : ""}. Keep it private.`;
  }
  if (revision === 0) {
    return dirty
      ? "Downloaded the initial workspace baseline (revision 0). Unsaved browser edits were not included; save the workspace to persist your setup."
      : "Downloaded the initial workspace baseline (revision 0). Save after editing to persist changes on this host.";
  }
  return dirty
    ? "Downloaded the last saved configuration only. Unsaved edits are not included. Keep it private."
    : "Saved configuration downloaded. Keep it private.";
}
export const startupFailureMessage = "PaperDesk could not load its local profile. Check that the host process is running at its printed loopback address, then reload. If the terminal reports an invalid or unreadable workspace or profile, back it up before correcting the configuration; do not delete it.";

export function setupResultCurrent(request, current, result) {
  return request.sceneId === current.sceneId && request.version === current.version &&
    Array.isArray(result?.steps) && result.steps.length === 4 &&
    result.steps.every(step => typeof step === "string") && result.physicalFlashAttempted === false;
}
