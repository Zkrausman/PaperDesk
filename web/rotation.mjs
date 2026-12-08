// Choose a page from elapsed preview time, independent of wall-clock timezone.
// Missed slots are skipped rather than replayed; this is never a device timer.
export function pageAtElapsed(rotation, elapsedMs, startIndex = 0) {return itemAtElapsed(rotation,elapsedMs,startIndex,8);}
export function photoAtElapsed(rotation,elapsedMs,startIndex=0) {return itemAtElapsed(rotation,elapsedMs,startIndex,32);}
function itemAtElapsed(rotation, elapsedMs, startIndex, maxItems) {
  const ids = rotation.pageIds;
  const interval = rotation.intervalMinutes;
  if (!Array.isArray(ids) || ids.length < 1 || ids.length > maxItems || new Set(ids).size !== ids.length || ids.some(id => typeof id !== 'string' || !id) || !Number.isInteger(interval) || interval < 5 || interval > 1440 || !Number.isFinite(elapsedMs) || elapsedMs < 0 || !Number.isInteger(startIndex) || startIndex < 0 || startIndex >= ids.length) throw new RangeError('Invalid rotation preview');
  return ids[(startIndex + Math.floor(elapsedMs / (interval * 60000))) % ids.length];
}
