# PaperDesk Next Studio · incremental migration

**Decision (2026-12-09):** add an opt-in React/Material workspace alongside the
complete classic editor. Do not delete or redirect any existing editor route,
change the workspace schema, duplicate rendering, loosen the legacy CSP, or
change physical policy before parity. No live data, credentials, demo restarts,
or real hardware are part of migration acceptance.

## Pinned, local frontend toolchain

| Package | Pinned version |
| --- | --- |
| React and React DOM | 19.3.1 |
| TypeScript | 7.0.2 |
| Vite | 8.4.2 |
| Vite React plugin | 6.3.1 |
| Material UI Core | 9.6.0 |
| Emotion React/cache/styled | 11.14.0 / 11.14.0 / 11.14.1 |
| Node toolchain | 24.21.0 |

The exact npm versions and peer compatibility were checked against the public
npm registry on 2026-12-09; the lockfile pins transitive integrity and platform
packages. [MUI's supported v9 line](https://mui.com/material-ui/getting-started/support/)
and [installation peer versions](https://mui.com/material-ui/getting-started/installation/)
confirm React 19 support. [React versions](https://www.npmjs.com/package/react?activeTab=versions)
and [MUI release versions](https://www.npmjs.com/package/@mui/material?activeTab=versions)
are public version records; Vite's Node engine accepts 24.21.0. Core/Emotion
are free open-source packages; no MUI X Pro/Premium, web fonts, CDN, remote UI,
analytics, global install or new Go dependencies. Package notices must be
gathered and shipped with any future modern production release (including
transitive MIT, Apache-2.0, ISC, BSD-3-Clause and MPL-2.0 notices).

## Route and packaging contract

The classic root (`/`) remains the complete supported editor and default
portable Linux/Windows host. The React workspace is `/studio-next/` only when
built with a Vite production bundle embedded using the explicit `modernui` tag.
An ordinary build has no npm/runtime dependency and the optional route returns
to the classic editor. Output lives in ignored `frontend/dist/`, separate from
the classic `web/` tree. No generated assets are checked in.

After the heavy verification slot is authorized, an isolated source checkout
can run:

```sh
cd frontend
npm ci --ignore-scripts --no-audit --no-fund
npm run typecheck
npm test
npm run build
cd ..
go test -tags modernui -run '^TestModernEmbeddedBundle$' .
go build -tags modernui -mod=readonly -o .paperdesk/paperdesk-modern .
```

Run the resulting binary with isolated `-workspace`, `-data`, and unused
loopback `-addr` values; browse to `/studio-next/` only when approved.
Do not restart the owner's existing demo. On Windows the analogous tagged
Go executable can be compiled with the same embedded assets. No Node runtime
is needed to operate an embedded modern host. Standard release packaging is
unchanged until the tagged bundle passes native Windows and browser parity.
Later the deterministic release tool will include the verified bundle and
complete license notices; it must not silently package a stale dist directory.

All requests remain same-origin and use existing Go handlers. The modern
HTML response has an ephemeral per-response nonce only for Emotion's runtime
style elements; scripts, API requests and images retain their local-only
restrictions. The classic CSP remains unchanged. No browser dev server is
needed for the opt-in embedded package.

## Inventory / migration ledger

| Capability | First slice: Next Studio | Classic editor remains available |
| --- | --- | --- |
| Saved workspace / page order / all nine scene kinds | List, select, move existing scenes, CAS save, preserve unowned fields | Full add/delete and scene-specific settings |
| Native preview and download | Local content renderer; preserve native PNG bytes, shared SVG quantizer; manual refresh / next scene, keyboard modal presentation | Full automatic status/rotation/photo polling, week board |
| Display appearance | Page title, independent header/footer, page and default themes, optional day/night, preview phase, independent UI light/dark | Full studio incl. custom theme create/import/export, mat/frame |
| Widget studio, weather, astronomy, calendar | Existing scenes render unchanged using local cache/data; unsupported controls intentionally not migrated yet | Full editing and import/status |
| Gallery, natural history, museum, seasonal | Render existing scenes, first selected photo; no data writes | Import, crop/dither, collection/favorites, rotation, gallery designer |
| Adaptive/weekly/scheduled scenes | Existing config preserved on saves; manual preview rather than simulated scheduler | Full scheduler and week visualizations |
| Setup wizard, device diagnostics/lab, backup/restore | Explicit classic editor link; private draft export on conflicts | Complete validated restore, recovery files and virtual device controls |

## Sequential next slices

1. **Current slice:** Material theme, responsive shell, all-page selection,
   ordering, common appearance and day/night controls, same renderer/quantizer,
   full-document CAS save and private draft escape hatch, opt-in asset route.
2. **Next:** scene lifecycle and typed per-page inspectors, preview parity
   including automatic calendar/weather/sky status, photo rotation, scheduled
   preview, mat/frame and Theme Studio controls. Preserve native pixels and
   old scene/workspace shapes; add fixture comparisons to every renderer.
3. Port gallery/photo curation, provider configuration and imports, widget
   composer, adaptive scenes and weekly visual board to accessible components.
4. Port Device Lab/setup and reversible backup/restore with exact existing
   receipts, validation, no-write previews, durable rollback and explicit
   confirmation. Do not reimplement the backing store or physical firmware.
5. Run full parity, accessibility/keyboard, desktop/mobile/Windows native,
   CSP/bundled asset and release reproducibility gates in the exclusive slot.
   Only after parity and owner approval replace the default entry point.
   Keep classic fallback until recovery and migration are independently
   accepted.

Focused local evidence: dependency lock/install and peer tree checked;
TypeScript no-emit passed; six modern model/API/native-path tests and fourteen
classic quantizer/setup/structure tests passed. A red/green native-path
regression verified that the actual server SVG media type with a charset
parameter is accepted and uses the original quantizer, while the native PNG
branch is byte-preserving. Focused Go tests passed for optional route/CSP,
workspace restore, setup, frame validation and the classic entry point.
The browser APIs in the client-path unit tests are fixtures, not a browser.
The branch-scoped hosted matrix is configured to
build and test the actual Vite bundle on Linux and Windows without deployment.
A first hosted run (48364586120, source e781c64) passed Linux but exposed a
pre-existing Windows MIME registration mismatch for classic `.mjs` assets.
The correction defines exact embedded JS/MJS/CSS MIME headers in-process,
without altering host MIME registries or the nosniff protection. Focused
GET/HEAD and missing-asset checks passed locally; the corrected head is
rechecked by the same hosted matrix.
A hosted run, browser acceptance, exact canvas/pixel fidelity in real browser,
native Windows runtime and deterministic release remain separate evidence;
no local heavy job was executed for this slice.

## Slice 2 · Editorial workspace, inspectors, themes and PWA (2026-12-09)

The Next Studio now supports creation/deletion (1–8 scenes, all nine kinds)
with adaptive fallback/rule repair, reordered scene and existing-photo playlists,
and grouped Content / Appearance / Schedule inspectors. Weather units, ambient
and generative styles/dates, museum collections/work/context/attribution,
season choice/caption, approximate astronomy view/coordinates, agenda layout,
widget order and local-calendar/date selection, existing gallery selections,
fit/dither/interval and custom composition presets are editable. Photos,
calendar and provider data remain in the existing stores. Full widget composer,
file imports, photo albums/favorites, shared office and provider consent
controls remain classic tools until their next dedicated slice.

Automatic preview rotation reuses the classic monotonic schedule and
photo anchors, skips missed slots, respects the 5–1440 minute interval,
and evaluates already-saved adaptive rules through the local API with minimum
dwell and stale-result guards. Adaptive rule editing and the weekly board
are still classic. Cached weather/calendar/sky and local museum/seasonal
metadata are polled locally at bounded cadence; visual identity changes
invalidate native previews, not unchanged verification timestamps. Physical
feed publication, cooldown, maintenance and device operations are unchanged.

Gallery framing covers all supported art kinds, 0–64 px mat, 0/2/6 px frame
rule, fixed or theme-following inks and fit; museum/seasonal art retains
the full composition and original palette. Theme Studio is a separate
editorial workspace with native samples, contrast-checked role swatches,
new/copy/rename/stage/reset/delete, 4 KiB theme import/export, apply to scene
or default, and reference-safe deletion. Unstaged edits and destructive
actions have explicit confirmation/discard controls.

### Installable mobile PWA (acceptance pending browser slot)

The tagged modern bundle includes a scoped standalone manifest, generated
normal 192/512 px PNG install icons, touch controls,
portrait/landscape layouts and safe-area padding. The service worker is
restricted to `/studio-next/`. Its cache version hashes the exact compiled
static assets, worker and static public files. Installation precaches only
that generated allowlist; activation retires only old PaperDesk static cache
versions. The live nonce-bearing HTML is always network-only, and an unreachable
host yields a separate static reconnect document. **No workspace configuration,
photos/thumbnails, provider metadata, API response, device token or rendered
frame is cached by the service worker. No write is intercepted, queued or
replayed.** Active unsaved drafts remain in the live tab only; save errors
are explicit.

[MDN installability guidance](https://developer.mozilla.org/en-US/docs/Web/Progressive_web_apps/Guides/Making_PWAs_installable)
requires HTTPS or localhost/loopback for installability; the
[Service Worker API](https://developer.mozilla.org/en-US/docs/Web/API/Service_Worker_API)
requires a secure context. The native editor still binds loopback only.
A phone's localhost is that phone, not the desktop. Remote mobile access
would require a separately authorized trusted private HTTPS arrangement;
no public exposure, LAN editor bind, reverse proxy, Tailscale or system
configuration is introduced by this slice. Use the browser's install or
Add to Home Screen menu where supported. No actual installation is claimed.

Exclusive-slot acceptance: verify manifested icons/splash, secure-context
registration, install/launch/standalone, portrait/landscape safe areas,
keyboard and touch navigation, exact canvas/pigment preview, update from one
cache version to another, host loss offline fallback, API/write CacheStorage
absence and no silent write retry. Check desktop browser and mobile device
separately; maintain classic fallback until all parity/release gates pass.

### Evidence and next gaps

Focused TS no-emit and 15 modern model/API/lifecycle/PWA tests passed.
Nine scene defaults generated by the TS model were matched against the
fixture and validated/rendered by the production Go handler (exact 800×480
SVG contracts and PDK1 palette/size validation for PNG output). Go route
tests verified PWA MIME, static allowlist and nonce boundaries. [Hosted run
48370491418](https://github.com/Zkrausman/PaperDesk/actions/runs/48370491418)
passed both Linux and Windows on source commit 0d2efc334be58b9696ca00cca8e4ec0b260cdd3e,
including actual Vite output, embedded manifest, icons and generated worker.
Actual browser visual/canvas/installability,
physical or native-device operation and release package rebuild remain
unverified locally. Next parity slice: full widget composer, private photo
imports/curation, office/provider settings, adaptive editing and weekly
planning, then Device Lab/setup/restore parity and planned bug bash.

## Slice 3 — remaining studio tools

The opt-in Next Studio now exposes the following controls, using the existing
classic validators and local API contracts, without changing the Go renderer:

- A custom widget composer with native preview, drag/drop grid and explicit
  keyboard position controls, typography, compositions, defensive import/export,
  presets and duplication.
- Bounded local photo imports, thumbnails, ordered rotation, crop/dither controls,
  album management and favorites; original assets remain private and unmodified.
- Shared location and manual/NWS settings, official sky time/contact settings,
  manual local forecast and ICS imports, read-only calendar subscription status.
  Provider enablement is explicit; saved JPL contact is not returned. Missing
  metadata disables editing related settings; failures refresh local status.
- Adaptive fallback, ordered rules with day masks and overnight/daylight
  conditions, read-only local evaluation and weekly schedule with current
  representative native thumbnails (not predicted future content).
- Device Lab with modeled wake, Wi-Fi, charge, BUSY, cooldown, last-good and
  reboot, plus manual compatibility and first-run checks. Backup uses saved
  configuration; restore reviews current/replacement and exact native preview,
  requires explicit confirmation bound to identical bytes and receipt, and
  locks stale editing after success or uncertain mutation until reload.
- Responsive editorial layouts for the new tools, touch controls and the
  previously scoped static-only PWA. The classic root remains available.

Focused local TypeScript, 20 Next Studio tests, 44 shared classic unit tests,
and selected production Go handler/entry-point regressions passed. No browser
session, local production build, firmware job, live provider request or actual
workspace mutation was performed. The interface coverage is implemented, not
yet certified equivalent in every browser interaction. The next acceptance gate
is the documented two-round bug bash (including actual responsive layouts,
mobile installability, restore and offline interaction); retain classic fallback
until that gate is complete. No change to the standalone firmware milestone
ordering or physical panel safety requirements.

## Relay visual-system adoption · 2026-12-09

Owner approved the local Relay brand handoff. The Next Studio editor now
uses Carbon (standard spacing) on first use, plus Phosphor, Ember,
Ultraviolet and Glacier, and optional light Parchment and Porcelain. Header
and Settings share one ThemePicker and the versioned browser-only preference
record
`paperdesk.relay.preferences.v1` (`preset, surface, accent, compact`).
Invalid data loads Carbon; valid named presets retain the exact approved
pair. Custom hex draft requires dark surface luminance < 0.075 or light
surface luminance ≥ 0.65, and symmetric ≥4.5:1 accent/surface contrast;
cancel leaves the selected pair unchanged, and a confirmed reset restores Carbon and standard density. Storage failure
preserves session appearance with a clear local-storage status. Existing
classic UI preference and saved workspace files are untouched.

Source: **Relay brand guidelines.md** / **Relay brand tokens.json** in
the owner-approved 2026-12-09 handoff. Latest in-place revision adds light
schemes. Verified reference archive and showcase SHA-256 respectively:
`8fa0ab0cf08bacc0498a9f60e3d42f626e2564aefc55a5d73012181b5bad3735`,
`d32b52d14e841e797e82a2a3efceabd2d57f46519c1b30c5e330226ffea030c8`.
No new package dependency or runtime integration. The three self-hosted
Latin variable WOFF2 files match the archive/JSON hashes (test fixtures
in `frontend/tests/relay-appearance.test.mjs`); accompanying SIL OFL 1.1
notices ship under `assets/font-licenses/`. Font MIME is explicit
on Linux/Windows; generated static-only PWA cache includes font binaries
and notices, without caching private data or live HTML. CSS uses the
18% sRGB white-mixed divider in dark mode and 22% black in light mode;
Material UI gets its concrete equivalent.
Dynamic custom color variables come from nonce-bearing Emotion global
styles and are inherited by portaled dialogs; CSP remains self-only.
Launch shell uses Carbon and amber; the current folded-paper logo preserves original geometry and follows alternate editor accents through its alpha silhouette only.

The product-specific Relay shell has a 184px destination rail and
max-width 1600 surface, 840px horizontal switch, 620px phone layout and
two-column scene/palette chooser. At large widths the scene list, native
canvas and contextual inspector are side by side; at intermediate widths
the 33% chooser is beside the stacked preview/inspector. The physical
Theme Studio, Week plan, Device lab / setup and Settings remain on the
same app and preserve selection. Header appearance dialog pauses
automatic preview selection while open; editor color changes neither
stage nor save workspace data. Navigation respects unstaged display-theme,
local-operation and recovery guards. Stable textual status pills
distinguish pending, passed, historical and product-specific failure.
Skip link, labeled destinations, current/pressed state and focus styles
are maintained. Runtime contrast for all controls, real keyboard/portal
focus, desktop and mobile screenshots/installability still require the
separately authorized browser gate; the custom validation is specifically
accent vs surface, not a claim of full WCAG certification.

**Important:** Relay is the *editor appearance*, not the physical palette.
Original, explicit light/dark six-ink themes and the optional sunset-to-
sunrise schedule are unchanged; the existing 800×480 renderer, quantizer,
gallery/art pixels and device refresh policies are untouched. No
autonomous firmware implementation is mixed into this adoption.

Local TypeScript no-emit, 32 modern tests (including actual MUI theme
tokens, persistence/denial, custom color validation, navigation and
physical payload separation), 54 classic tests, focused native route/
renderer/entry-point checks passed. Hosted CI checks Vite's actual
generated font URLs, binary hashes, MIME, OFL notices and static precache
with the production embedded bundle. No local heavy browser, Vite bundle
or firmware job was run.

The updated light handoff preserves the same browser record shape and key,
with document/MUI mode derived from the surface rather than a second
preference. Parchment uses #fffbef / #794600 and Porcelain #f5faff /
#195794; light chrome uses #eef0ed, #202420, #505a53 and the 22% black
divider mix. Portaled dialogs inherit the same root variables. Status pills
retain exact stable pairs; semantic control foregrounds select the darker
member on light surfaces for contrast. The fixed PWA launch/offline shell
remains Carbon, and runtime chrome uses the selected surface. Updated local
tests cover the seven presets, light persistence/reset/custom threshold,
mode-specific CSS and MUI tokens and unchanged physical render payloads.

## Autonomous E1002 · separate gated work

Detailed [standalone capacity/design](../firmware/autonomous-design.md) and [two-round bug-bash matrix](bug-bash-matrix.md) are recorded separately.

Owner requires configure-and-send autonomous E1002 routine operation without
a continuously running host service. After the two lightweight bug-bash
rounds, the owner explicitly authorized the offline host-only v1 package and
simulation slice while heavier acceptance remains gated. It is not a capability
of the current ESP32 target or preview/feed implementation. The detailed wire
format and host CLI are in the standalone design linked above; remaining
target architecture and acceptance requirements include:

- Versioned persisted device schedule/config plus a bounded bundle of
  pre-rendered native frames and explicitly supported scene data; define
  capacity/budget, atomic journal recovery and rollback across interrupted
  updates, offline reboot, data age and last-good behavior.
- Local provisioning only; credentials privately supplied, never in receipts,
  logs, tracked fixture files or release artifacts. Preserve the separate
  read-only host feed as optional fallback.
- Feasibility gate for direct Wi-Fi refresh of supported public data providers:
  fixed approved endpoints, validated TLS and known time/certificate state,
  bounded responses/timeouts/backoff, no arbitrary URLs/accounts, clear
  unsupported scene behavior and cached stale/unknown data if offline.
- Keep panel full-refresh spacing, BUSY fault latch, daily maintenance,
  coalescing, conservative low-power design and existing journal durability;
  quantify flash capacity/write amplification and battery assumptions before
  claiming autonomy or battery life. Never force a waveform or format storage
  for a setup convenience.
- Validate host disconnect/reconnect, power loss, configuration journal
  recovery, bounded assets and frame fidelity in simulation; compile target and
  perform physical acceptance only in the separately authorized hardware and
  exclusive heavy verification window. No claim that all dynamic providers
  or scene types can run on the MCU until demonstrated.

No target firmware implementation, actual device/credential/config change or
provisioning is performed during this UI migration slice.


## Exclusive acceptance update · 2026-12-09

The [exclusive local acceptance record](bug-bash-matrix.md#exclusive-local-acceptance--2026-12-09)
supersedes the earlier pending browser/target-build statements for the
tested runtime source. Actual isolated Chrome desktop/mobile emulation,
PWA installability diagnostics/offline recovery, synthetic feature
workflows and full tagged Go race/vet/build passed. Phone scene management
is collapsible after the initial real screenshot exposed the preview
being pushed below the viewport. The standalone target remains future
work; actual physical panel, native Windows interactive and mobile OS
installation checks remain separately qualified. No classic default
switch or deployment was performed.

## Previous owner-approved JPEG logo · 2026-12-09 (historical receipt)

The owner supplied the final 2048×2048 JPEG. The exact approved bytes
were retained at `5517998:frontend/artwork/paperdesk-approved.jpeg`,
SHA-256 `34efa92fd8108d09909d87c9ea86a05b1121986571d745bab8bf714d392691cf`.
This supersedes the original frame/glyph concept at `f62ae4c`.
No tracing, redraw, crop, color adjustment, rounded mask, transparent
corners, optical hint or geometry additions are used. The source's full
square—including its existing margin, dark background and gold tones—is
preserved proportionally in every downsampled image. The tiny favicon
therefore retains the source proportions rather than maximizing its mark.

Regenerate or check using Go stdlib only, from the repository root:

```sh
go run -p 1 frontend/tools/generate_icons.go
go run -p 1 frontend/tools/generate_icons.go -check
```

The generator verifies exact source hash/dimensions, decodes the JPEG,
uses integer pixel-area overlap over its full dimensions, and writes
opaque native PNGs (180/192/256/512px) and PNG-in-ICO (16/32/48/64/128/256px).
Classic and Next Studio header and favicon use identical source-derived
artwork; the header does not recolor with the selected editor appearance.
Owner-requested larger header boxes: Next Studio 56px desktop, 48px
tablet/short landscape, 40px phone; classic 48px desktop, 42px
tablet/landscape, 36px phone. The source image retains its full square.
PWA declares the normal 192/512 `any` icons only, plus the 180px Apple
touch icon link; **no maskable asset** is shipped, served, declared or
precached. The production worker hashes exact approved asset bytes and
precaches only static files; CSP and the renderer are unchanged.

The desktop package builder includes ICO and 256/512 PNG under
`icons/` for manual shortcut/launcher use; no vector recreation,
installer or native executable resource integration. Earlier portable
archives remain unchanged. The final enlarged-logo packaged/browser/PWA
installability acceptance was completed in the authorized slot below.
The six-ink physical display remains entirely unbranded.

Focused verification: repeated generator output byte-matched, original
source SHA checked, 8 icon/PWA JS cases passed, real embedded classic
entry/asset tests and modern allowlist/MIME fixture tests passed. Hosted
production-bundle verification includes a source-generation check and
normal-icon declarations/serving. Actual isolated browser acceptance
is recorded below; mobile OS installation remains separately gated.

### Previous larger-logo acceptance and portable refresh · 2026-12-09

Exact runtime source `878c6c8d066dd637fcff71c99cd75312509ae5a6`.
The owner's initial artwork-only revision `5517998` passed isolated
browser/portable-package verification first, then the owner requested
larger rendered header logos. Only header image attributes, responsive
CSS, corresponding tests and this documentation changed; the exact
JPEG and **all** converted icon bytes remained identical. The final
CSS retains the full opaque square (no clip, filter, crop, mask, recolor,
or distortion). Desktop box increases are +33.3% in both editors;
the phone increases are +17.6% (Next) and +20% (classic).
Both desktop toolbar heights stay compact (72px Next, 64px classic).

Actual Chrome 159.0.8154.58, existing Playwright 1.64.0, synthetic
loopback workspace and disposable browser profiles tested the final
**packaged Linux binary**, not a development server. Forty reported
checks and 21 screenshots. The measured logo/title/control/nav geometry
at 1440/1920 desktop, 320/390 phone portrait and 844 landscape had no
horizontal document or header overflow; square logo boxes measured
56/40/48px Next, 48/36/42px classic. The classic desktop/phone/landscape
checks and Next Carbon/Parchment/Porcelain appearances preserve decoded logo
pixel hash `59eae4aa00b43a08a5c895d2a8345645041a2b41fa831fd7bc2660ad27847d49`.
Fetched asset bytes match the approved source-derived hashes for
both editors, PNG/ICO/touch and PWA normal icon set. Old SVG/maskable
routes return 404; actual service worker caches 16 static paths only,
including all five approved icon files and no retired artwork.
Offline fetch returned unchanged icon bytes, reconnect preserved
appearance. Isolated persistent Chrome profile CDP reported
`installabilityErrors: []`; incognito's expected limitation is
not an actual OS installation. No runtime or CSP page errors or
external page requests. Existing native six-ink preview, synthetic
weather/ICS/photos/widgets, adaptive plan, backup/restore and
presentation workflows passed unchanged. No real accounts or
personal workspace data were used.

Pinned Node 24.21.0 / Vite 8.4.2 / React 19.3.1 / MUI 9.6.0 and
Go 1.26.8; two Vite builds byte-identical. The `--modern --verify`
package build repeated all executables/archives and checked bytes.
Each ZIP and every member's manifest checksum verified; Linux
packaged startup/shutdown, both editor routes and icon bytes, native
PDK1 pack/feed offline check, standalone CLI disconnected/reboot
simulation passed. [Exact-source Linux/Windows hosted CI](https://github.com/Zkrausman/PaperDesk/actions/runs/48419151499)
passed. Windows executables were cross-built and checked, with
native hosted tests—not interactive Windows application launch.

| Final portable archive | Bytes | SHA-256 |
|---|---:|---|
| Linux x64 | 40,371,666 | `356cd0fffae405af13518367b1503c7b03c6893daa2416b201002aa9603cc739` |
| Windows x64 | 40,650,150 | `b4f05a8e73df63b3ef8b2aa1ac9755e358faf737f12e68414b8021d884dbbc60` |

Evidence: ignored `.paperdesk/final-logo-large.dq13M8/`
(`verification-receipt.json`, `final-browser/browser-report.json`,
actual screenshots, `portable-m26-final-logo/manifest.json` and
ZIPs). Earlier artwork-only proof: `.paperdesk/final-logo-acceptance.5KNnjR/`.
Original rollback archives in `.paperdesk/heavy-acceptance.ZL9Ilu/portable-m26/`
were rechecked at their previous hashes and not overwritten.
Firmware source unchanged; standalone target proof remains valid
for its verified source, no redundant target compile/flashing.
No actual user workspace, persistent browser profile or live
deployment changed. All heavy jobs were serialized, disk-backed,
minimum available RAM 7.25 GiB, maximum sampled memory PSI
avg10 some/full 0.18/0.18 (below abort thresholds); heavy slot released.
A first browser launch on the initial candidate hit the UNIX socket
path-length limit; a shorter isolated disk-backed temporary directory
resolved it without touching the owner's Chrome profile.

## Current folded-paper diamond logo (#1) · 2026-12-09

The owner selected the exact transparent **2048×1152 (16:9) PNG**:
[approved source](../frontend/artwork/paperdesk-approved.png),
SHA-256 `4c58a363885954296d527c9131bef96478a7b22b5b4dfd990a3fe2c2d45f2ca2`.
This supersedes the JPEG mark, without changing the previous accepted
release or its evidence. The owner's local reference remains untouched.
Both header assets (`icons/brand.png`, classic `paperdesk-brand.png`)
are byte-identical full-frame copies, including all original alpha
and transparent margins. Header boxes preserve 16:9 at every breakpoint,
with compact responsive dimensions; no crop, redraw or distortion.
Carbon and the classic editor use the exact original gold PNG.
Alternate Relay editor presets use the **same source alpha silhouette**
with their configured accent via a CSS-only mask (unmodified PNG
fallback if masking is unavailable). This is editor branding only,
not a PWA maskable asset and not a physical theme or panel logo.

Square icon formats require square bounds; the generator centers the
entire source in virtual 2048×2048 transparent bounds (448px transparent
top and bottom), then proportionally area-downsamples with
premultiplied-alpha weighting. No opaque underlay or geometry changes.
PWA 192/512 icons are normal `any`, Apple touch 180, ICO 16/32/48/64/128/256,
desktop 256/512 PNG and the exact rectangular logo source. No
maskable PWA asset, SVG tracing, executable resource or installer
change. The versioned static worker and explicit route allowlist
include the new header PNG; no private cache or CSP change.
The ambient e-paper scene and native renderer remain unbranded;
the focused ambient SVG regression now also rejects bitmap overlays.

```sh
go run -p 1 frontend/tools/generate_icons.go
go run -p 1 frontend/tools/generate_icons.go -check
```

Focused local proof: exact source SHA and header byte equality,
deterministic generated output, decoded RGBA alpha/padding tests
at all icon/ICO sizes, nine JS icon/PWA cases, classic embedded
entry/MIME and modern fixture route, and native ambient/display-chrome
SVG regression passed. Actual updated browser layout/PWA OS
installability, refreshed portable release and device acceptance
remain separately gated. No full local build, firmware compile,
release rebuild, browser or hardware access in this increment.
