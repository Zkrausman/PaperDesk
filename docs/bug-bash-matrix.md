# PaperDesk two-round correctness and acceptance matrix

**2026-12-09 · planned after React/PWA feature parity, before autonomous
firmware implementation.** Retain classic fallback, isolated synthetic
workspaces and existing private audit branch. Do not touch production
controls, credentials, real calendar/photos/hardware. Keep receipts tied to
exact commit and commands; record a failing regression before correction.
Independent source/retest review covers exact delta; re-run impacted checks.
Source/unit/compiled evidence is not visual or physical acceptance.

## Round 1 — deterministic correctness and independent review

Narrow offline unit/JS/Go and portable host tests separately; hosted private
Linux/Windows matrix may build/test without local heavy execution. For every
failure record expected/actual, minimal fixture, severity, affected feature,
file evidence, red/green result and independent verdict.

| Area | Boundary/regression fixtures | Required evidence |
|---|---|---|
| Native renderer | All nine kinds, original/day/night, header/footer, framing, photo alpha/minification/EXIF, exact six ink, malformed 16-bit/near-ink, SVG charset, PNG byte-preservation | Fixed-time classic vs React fixture output, exact 800×480, PDK1 CRC/palette acceptance, invalid fail closed |
| Workspace/restore | 1/8 scene limits, create/delete/reorder, preserve untouched fields, theme name/contrast/reference repair, schema migration, 64 KiB bounds, malformed/future version, confirm absent/stale/replayed/changed bytes, concurrent save, no-write preview/cancel, atomic recovery failure | Synthetic durable before/after, retain previous good on rejected writes, exact recovery redownload/reopen/reverse restore, review commit points |
| Schedule/RTC/DST | 5–1440 interval, missed slots, pause/resume/manual anchor, adaptive priority/fallback/delete repair, hidden photo anchors, sunrise/sunset, missing location/polar/DST fold/gap/date skips, malformed ICS/UTF8, calendar last-good | Injected time, bounded cadence, no burst, old and new state regressions |
| Offline/cache recovery | Invalid checksums/palette, host/Wi-Fi disconnect, ambiguous read/sync/torn update, last-good, offline dirty retry/backoff, BUSY timeout, daily maintenance, white storage clear; future standalone after implementation | Portable simulation and count/bounds; do not infer physical flash/lifetime |
| PWA/privacy | Exact scope, manifest/icons, versioned static cache, fresh nonce, private API/photos/frames/config and writes untouched, offline fallback/update/no queue | Mock worker and actual tagged route tests; no private fixtures/cache writes |
| Portability | Go MIME, regular-file paths and atomic recovery, pinned frontend versions/typecheck and renderer contract | Hosted Linux/Windows native exact-head tests; defer local heavy checks |

Round 1 exit: all confirmed issues have focused red/green evidence or explicit
scoped blockers. Independent source review signs off with limits; old release
remains unchanged until Round 2.

### Round 1 results · 2026-12-09

| Finding | Severity | Failure and correction |
|---|---|---|
| Next Studio accepted a future workspace version and malformed rotation from the host | Medium | `frontend/src/model.ts:88`: new `host schema gate` test failed on version 16. Require current version 15 (old files are migrated by Go), 1–8 recognized scenes, valid title/ID, interval, boolean enabled, complete unique references and valid adaptive rules. Regression passed. |
| Cached provider settings remained writable after a failed metadata poll | Medium | `frontend/src/hooks.ts`, `PageInspector.tsx`: focused mutation-gate test failed with cached status false. Gate shared content writes while failed/pending; refresh invalidates authority, and new provider data cancels stale confirmation. Cached readings remain visible and workspace-only edits remain available. Regression passed. |

Independent read-only review of both fixes found no remaining confirmed issue
in the reviewed delta. It reran TypeScript no-emit and the ten focused tests.
The mutation gate evidence is a pure-state regression plus source wiring
review, not a mounted browser/API interaction.

Local focused results: 22 modern frontend tests and 54 classic JS tests;
three separate named Go package groups for exact ink/image rendering,
durability/restore and civil-time/schedule behavior plus four host entry
point tests; portable C++17 core simulation (`-O0`, existing four synthetic
PDK1 fixtures) passed its recovery, coalescing, timeout, offline, maintenance
and clear-frame cases. No target firmware build or live provider use.
Hosted Linux/Windows workflow now additionally runs the selected renderer,
durable-state and calendar/time regressions. Round 2 remains conditional on
its exact-head success; browser visual and hardware acceptance are not implied.

## Round 2 — integration, visual and delivery acceptance

Owner-approved exclusive local heavy window only (available RAM ≥6 GiB; no
competing heavy process; no overlapping browser, race, firmware, bundle or
scanner work). Isolated data directories and ports, actual entry points,
synthetic fixtures. Do not retry declined browser grant without owner
approval. Native Windows requires actual Windows execution, not cross compile.
Physical tests require hardware arrival and explicit safe owner authorization.

| Area | Acceptance scenario | Evidence / stop condition |
|---|---|---|
| Full feature parity/UX | Classic ↔ modern same saved fixture, all per-page controls/widget composer/imports/curation/provider settings/themes/scheduling/week/setup/restore; native preview, keyboard/focus/ESC/dialog, 1920×1080, 1440×900, narrow/landscape | Real screenshots, interaction notes, fixed fixture pixel comparison, accessibility findings/retest |
| Mobile PWA | Trusted authorized HTTPS or phone-local loopback, installed icon/standalone launch, portrait/landscape/notch/touch/input keyboard, update cache version, disconnect/reconnect, no private CacheStorage entries or replayed saves | Actual browser and mobile evidence; no new Tailscale/proxy/system/public exposure without approval |
| Full render/package | Full Go race, regular tests and JS; exact samples/hashes, locked Vite production bundle/licenses, deterministic Linux/Windows portable packages; startup/shutdown and classic fallback | Logs, artifact hashes, actual Windows runtime; no public publishing |
| Device firmware | Pinned target build, portable host simulation, measured receipts; verify model/stock rollback/empty SD, swatches/orientation, BUSY/full-only timing/spacing/daily maintenance, reboot/offline and cache interruption only while panel idle | Physical observations and measured latencies/free flash/current if authorized. Stop for BUSY/unknown power; never interrupt waveform |
| Review/release | Reproduce integration defects, correct, rerun exact-head impacted local/hosted gates, second independent review, privacy audit; no default switch or release until owner approval | Separate candidate/reviewed/tested/delivered results and residual limitations |

After full parity + bug bash, the separate
[autonomous E1002 design](../firmware/autonomous-design.md) begins with
host-disconnected simulation; target compilation/physical flash/provider
capabilities remain separate authority gates.
