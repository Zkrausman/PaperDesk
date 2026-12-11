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
| Offline/cache recovery | Invalid checksums/palette, host/Wi-Fi disconnect, ambiguous read/sync/torn update, last-good, offline dirty retry/backoff, BUSY timeout, daily maintenance, white storage clear; standalone schedule/journal reboot and simulated feed-poll age | Focused host journal and browser simulations cover rollback, last-good, offline schedule/reboot, stale age and successful reconnect; `/status` validates only the current host frame. Physical flash and lifetime remain unverified. |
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
Hosted Linux/Windows workflow additionally ran selected renderer, durable-state
and calendar/time regressions. Both jobs passed [run 48378433757](https://github.com/Zkrausman/PaperDesk/actions/runs/48378433757)
on exact commit 2f7875c64e41f6c868b906feb0c4d1fbaa964c87. Browser visual
and hardware acceptance are not implied.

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
| Device firmware | Pinned target build and portable host simulation; verify default-off mode separation, one approved USB operation per boot, inspect no-write vs package activation, generation/bundle/schedule receipt reconciliation, persistent autonomous schedule after host-disconnected reboot, untrusted-clock fallback, `/frame` retry/recovery, host-only `/status` 200/401/503 behavior, model/stock rollback/empty SD, swatches/orientation, BUSY/full-only timing/spacing/daily maintenance, and cache interruption only while panel idle | Keep portable/target-compiled evidence separate from physical observations. Measure receipt, latency, free flash and current only on owner-authorized hardware; stop for BUSY/unknown power and never interrupt a waveform |
| Review/release | Reproduce integration defects, correct, rerun exact-head impacted local/hosted gates, second independent review, privacy audit; no default switch or release until owner approval | Separate candidate/reviewed/tested/delivered results and residual limitations |

### Round 2 progress within the lightweight/hosted boundary

Confirmed ordinary keyboard regression: Next Studio intercepted Ctrl/Meta+S
with Alt/Shift, repeat or an already-prevented event, unlike classic. The
`Next Studio save-key handling respects classic modifiers and repeat protection`
fixture first failed for Ctrl+Alt+S. The shared classic shortcut helper now
governs the global key handler. Scene-list arrow/Home/End focus and inspector
arrow/Home/End selection now reuse classic navigation logic; selection and
save are still guarded by the existing local-operation state. The focused
shortcut and navigation tests pass. DOM focus and accessibility acceptance
still require an actual browser.

The second-round native integration fixture compares requests through the
classic exported theme-selection functions against React across all nine
scene kinds, two workspace defaults, enabled/disabled schedules, three preview
modes, two actual phases and four page overrides (864 combinations).
A fixed-time synthetic test calls the real Go content handler with explicit
page theme ID vs supplied draft palette, for 27 scene/theme combinations
(original, newspaper, midnight). It checks byte-identical PNG or SVG output,
800×480 PNG PDK1 validation including palette/checksum, SVG dimensions,
no-store headers and unchanged workspace revision. This is meaningful
server/API parity, not browser canvas pixel acceptance or a simulation
of all user interactions.

Local TypeScript passes, all 25 modern tests and 54 shared JS tests pass,
and the focused 27-case Go route test passes. Existing hosted CI will also run
these selected cases. The independent second-round read-only reviewer found
no confirmed remaining integration defect in the reviewed delta and confirmed
that request parity + handler byte parity is layered evidence, not actual
browser SVG/canvas pixels or all custom-theme/schedule renderer states.
No production renderer or firmware change was made.

Remaining heavy gate: actual desktop/mobile visual and keyboard interactions,
PWA install/update/offline browser and CacheStorage inspection, release
packaging/launch, full race and target firmware build. Native Windows
interactive runtime and physical panel acceptance are separate gates. Keep
classic as the default and target integration on hold unless separately
authorized.

After the two lightweight rounds, the owner explicitly authorized the
[standalone E1002 host-only v1 slice](../firmware/autonomous-design.md)
while the remaining heavy acceptance is pending. This does not authorize
target compiler/physical flash/provider or deployment operations.


## Exclusive local acceptance · 2026-12-09

Owner granted a sequential heavy window. Runtime/source candidate
`c69a41ff67453762a07f42d01e32bb8a9a61d496` (the previously reviewed Relay
candidate plus the reversible phone scene-tools refinement). The first
real phone capture showed scene management pushed the preview below the
viewport; mobile now starts with the two-column chooser and collapsed
management, exposes a labeled expand/collapse control, and was retested
on the compiled candidate. No actual saved workspace or running demo was
modified.

| Gate | Exact evidence |
|---|---|
| Browser | Google Chrome 159.0.8154.58, Playwright 1.64.0 (existing isolated local tools); actual tagged embedded host on a fresh ephemeral loopback port/synthetic data. 22 checks passed; 16 PNG screenshots. Desktop 1440×900 and 1920×1080, mobile emulation 390×844 and 844×390, phone preview starts at 707px and scene tools reverse, no horizontal overflow. |
| Appearance/native pixels | All three local fonts loaded; Carbon, Parchment, Porcelain, custom validation, compact persistence/reload, reset and presentation/Escape verified. Actual 800×480 six-ink RGBA frame identical across editor schemes (zero non-palette pixels). Explicit physical light/dark palettes changed frame independently. |
| Feature workflow | Real synthetic forecast, widget editing, gallery import/album, ICS import, adaptive test, week plan, eight-scene save, exact backup download/preview/explicit restore and verification on reload. |
| PWA | Secure controlled loopback context; 14 static-only cache paths (no live HTML, API, config or photo); real disconnected navigation recovered static shell, reconnect restored appearance. Isolated persistent non-incognito Chromium profile reported zero CDP installability errors. No OS install or actual mobile-device execution. |
| Runtime | No page errors, console errors/CSP failures or unexpected external page requests. |
| Full Go | `go test -p 2 -race -tags modernui -count=1 ./...` passed, including embedded production bundle and all renderer/durability/schedule/standalone tests; `go vet -p 2 -tags modernui ./...` and `go build -p 2 -tags modernui -mod=readonly -trimpath -buildvcs=false ./...` passed. |
| Native exported artifact | Synthetic browser weather PNG SHA-256 `23970101d6e0bcb4e8857c51d6f317dfe65ece9b407b1d19990dc15ca26e5d3c`; actual pack-frame output 192,020-byte PDK1 SHA-256 `6cc35728c7e7a18721e7491b47992002d5d97988baf9eb0ba6cab43dd0d5fa69`. |
| Firmware | Portable C++17 ASan/UBSan simulation passed all 22 listed checks. Pinned unconfigured E1002 target compile passed; see [firmware verification](../firmware/verification.md). No flashing or physical measurement. |
| Hosted | [Linux/Windows run 48393398494](https://github.com/Zkrausman/PaperDesk/actions/runs/48393398494) passed exact runtime/source commit c69a41f. Native interactive Windows runtime remains separate. |

Resource guard admitted every local heavy job only at ≥6 GiB available and
checked PSI at start and periodic samples; jobs were serialized with Go
`-p 2` and Arduino `--jobs 2`. Full-race lowest sampled available RAM
7.03 GiB, browser 7.64 GiB, target 7.58 GiB; memory PSI stayed below
the sustained-pressure cutoff. Evidence/logs/screenshots are in the
ignored private `.paperdesk/heavy-acceptance.*/` directory. The tracked
`tools/verify_studio_browser.cjs` makes the browser acceptance repeatable
with explicitly chosen installed tools. Local portable candidate packages
use the opt-in `--modern --verify` script and their separately generated
manifest records archive/binary/frontend asset hashes. Classic remains
default and no deployment replacement has been authorized.

Physical E1002 swatches/timing/BUSY/sleep/current and actual flash
power-loss, native Windows interactive launch, mobile OS installation and
screen-reader/full contrast qualification remain separate acceptance
limits. The standalone autonomous package/cycle is still a host-only
model, not a compiled target provisioning/RTC/provider implementation.

### Portable candidate receipt

The package-source commit was
`1ebf084ca380865d3b53fecfd936b7ad786ace3f` (the exact tested runtime
commit above plus verification documentation and package-document
inclusion; no application/firmware source changes). Independent repeated
Vite builds produced identical complete asset hashes. The private
`--modern --verify --milestone m26` packaging run compared every repeated
binary and archive byte-for-byte, then verified each ZIP member against
its included checksum manifest:

| Candidate | Bytes | SHA-256 |
|---|---:|---|
| Linux x64 | 39,871,257 | `a2df670488e24f2a88d3056be84c95a9bed29e69df600772a562e1107b5004a9` |
| Windows x64 | 40,149,123 | `0b3efc3fbcb24b4d60170953ef375a53a7f8ea7b349e5d01276aca74f407ad74` |

Actual packaged Linux host started on ephemeral loopback, served both
classic and Next Studio with nonce-bearing HTML and the PWA, and shut
down gracefully. Packaged pack-frame/feed offline verification and
standalone CLI offline-reboot simulation passed. Windows artifacts
are reproducible PE binaries; hosted Windows runtime tests passed
the exact application source, but interactive Windows startup was not
performed. Release packaging lowest sampled available RAM 7.97 GiB.
The packages and complete manifest are in the isolated private
`.paperdesk/heavy-acceptance.*/portable-m26/` directory, not published.
This post-package document receipt does not change the tested runtime
or package bytes. Heavy verification ended with no job still running;
no deployment was replaced.
