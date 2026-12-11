# Acceptance matrix

Use this matrix to plan a focused review of a PaperDesk change or release candidate. Prefer synthetic workspaces and explicitly selected test files. Keep source tests, browser observations, packaged-host checks, simulator results, and physical-device observations distinct.

| Area | Review | Evidence to record |
|---|---|---|
| Rendering | Scene types, themes, text, images, exact six-ink palette, PNG dimensions, and frame packing | Focused renderer tests; exact output dimensions, palette, and pack validation |
| Workspace | Create, save, reload, migrate, reject malformed data, and recover from conflicts | Before/after synthetic workspace; no overwrite on invalid or stale input |
| Photos and calendars | Explicit import, invalid input, updates, selection removal, time zones, and stale status | Synthetic fixtures; original files remain unchanged and local |
| Optional data | Opt-in configuration, bounded requests, status, cache age, and offline fallback | Request host/route and fields; no per-render fetch or private values in fixtures |
| Schedules | Manual and adaptive selection, DST folds/gaps, missing data, and safe fallback | Fixed time and zone; deterministic schedule output and no unexpected bursts |
| Browser and accessibility | Keyboard, focus, dialogs, screen sizes, touch, installability, offline recovery, and cache scope | Actual browser/session and viewport notes; source tests alone are not visual acceptance |
| Portable host | Startup, shutdown, storage path, assets, notices, and platform-specific behavior | Exact candidate and platform; hosted or native run evidence |
| Firmware model | Frame validation, cache recovery, retry/cooldown, BUSY handling, offline behavior, and simulated feed-poll age across reboot/reconnect | Host journal and browser-simulator checks cover rollback, last-good, offline schedule/reboot, stale age, and successful reconnect; `/status` reports only the current host frame. Do not infer physical flash, lifetime, or panel behavior. |
| Physical device | Configuration, network, panel output, refresh timing, storage durability, and recovery | Owner-supervised E1002 observation under the [first power-on checklist](../firmware/first-power-on.md) |

## Review sequence

1. Reproduce a confirmed defect with a focused regression.
2. Make the smallest correction and rerun impacted source-level checks.
3. Review the exact candidate independently, including its documentation and bundled assets.
4. Run browser, packaged-host, simulator, or hardware checks only when that layer is required and available.
5. Report the exact candidate, evidence layer, result, and remaining limits.

A passing test suite or simulator is not physical-device acceptance. Avoid recording real locations, credentials, calendar contents, photos, or device secrets in public fixtures or reports.
