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
export const startupFailureMessage = "PaperDesk could not load its local profile. Check that the host process is running at its printed loopback address, then reload. If the terminal reports an invalid or unreadable workspace or profile, back it up before correcting the configuration; do not delete it.";

export function setupResultCurrent(request, current, result) {
  return request.sceneId === current.sceneId && request.version === current.version &&
    Array.isArray(result?.steps) && result.steps.length === 4 &&
    result.steps.every(step => typeof step === "string") && result.physicalFlashAttempted === false;
}
