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
