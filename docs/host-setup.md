# PaperDesk host setup (Linux & Windows x64)

PaperDesk host is a local Go application with an embedded editor, six-ink renderer, curated museum images and astronomy catalog. The portable archive is not an installer: it changes no system settings, installs no dependencies, and requires no Go/Node runtime. It does not package workspace data, coordinates, calendars, contact information, Wi-Fi credentials, provider caches, or previews.

**Modern editor migration:** the classic editor remains the default. Next Studio is an optional React/Material UI preview; see the [migration guide](modern-ui-migration.md) for scope and acceptance gates. The classic host does not need npm.

**Acceptance boundary:** host and simulator results are platform-specific. Native Windows interaction and physical E1002 behavior require their own acceptance; cross-compilation or simulation does not establish them.

## Quick start

Extract the matching archive to a local private folder.

Linux terminal (keep it open):
```sh
./paperdesk
```

Windows PowerShell (keep it open):
```powershell
.\paperdesk.exe
```

When the console prints “PaperDesk is ready,” open http://127.0.0.1:8080 in your local browser. Stop with Ctrl+C. If port 8080 is occupied, run `./paperdesk -addr 127.0.0.1:8082` or `.\paperdesk.exe -addr 127.0.0.1:8082` and open that address. The editor accepts only loopback; no firewall changes or public hosting are needed.

A new workspace has weather, ambient art, daily art, Tonight's Sky and personal museum; optional dashboard/photo/calendar pages remain available. Save the workspace after editing. Theme Studio provides six physical palette presets and custom themes; editor dark mode is independent of the display. In M15–M19 use Setup for the virtual device lab, Widget Studio for reusable native compositions, Adaptive scenes for opt-in local time/daylight scheduling, Photo gallery for private albums and favorites, and Personal museum for curated public-domain art with an optional context card.

### Delivery-day wizard and configuration recovery

Choose **Start setup** on a fresh workspace or **Device lab** on an existing
one. The five local steps cover identity/specification comparison, current
scene preview and PNG export, feed input preflight, backup/restore, and first
physical refresh. Model, resolution, six inks, flash and PSRAM are manually
reported values: an unknown or mismatching value is not a detected device.
Even a full reported match does not verify physical wiring, USB, Wi-Fi,
firmware, or panel operation. The virtual lab remains an accelerated model.

In step four, **Download saved configuration** exports the validated saved
workspace JSON (up to 64 KiB). It includes pages, themes, schedules, photo
references and any page-specific location overrides; treat it as private.
It excludes unsaved edits, actual photo/calendar files, shared location and
provider configuration, contact details, Wi-Fi/feed tokens and caches. Keep
independent private backups of other local data if an entire computer or
profile must be recovered; this wizard never reads or restores those files.
At revision 0 the button is labeled **Download workspace baseline**; it
contains only host workspace state. Save first to persist your setup changes.

To restore, save any edits first, select a backup file using the local file
chooser, and review the current/replacement page order, themes, scheduling,
reference counts, full replacement JSON and native first-page six-ink preview
using the replacement day/default palette. If an import is missing, the
preview may be unavailable; restoring references does not copy those imports.
Check the explicit confirmation box and select **Confirm replacement** only
if you agree. Preview alone and cancellation do not change the saved workspace.
The confirmation is tied to the exact backup bytes and saved revision, expires
after ten minutes, and cannot be replayed; if it becomes stale, preview again.

Before changing the workspace, the host writes and syncs a unique
`paperdesk-before-restore-*.json` recovery file beside the selected workspace,
then uses the normal atomic replacement path. If recovery creation fails,
the restore is stopped. Undo by downloading or selecting that prior
configuration and repeating the preview/confirmation. Each successful restore
advances the local revision rather than adopting the imported revision. Reload
the editor after a restore or an ambiguous failure. Keep the recovery file in
the private workspace directory; Linux uses the existing file/directory sync
contract and Windows the existing write-through replacement and inherited
private ACL. Native Windows crash durability remains unverified.

Page Details includes independent **Show header** and **Show footer** checkboxes (default off). Save per-page preferences after previewing; native images omit product branding and technical diagnostic labels. Essential source/status and museum attribution remain visible.

## Local data and paths

- Linux defaults to `$XDG_CONFIG_HOME/PaperDesk/` (or `~/.config/PaperDesk/`).
- Windows defaults to `%APPDATA%\PaperDesk\` (normally the signed-in user's Roaming AppData).
- `workspace.json` is the editable workspace. `imports/` contains photos, manual and subscribed calendars, private location and provider cache/settings. Existing cwd-relative `.paperdesk/workspace.json` is read in place if present and no new per-user workspace exists; PaperDesk never moves it automatically. If both exist, the new per-user path wins unless an explicit flag is supplied.
- Override paths with `-workspace` and `-data` (quoted when they contain spaces). Keep the selected directory private, local, and within your user account. Unix uses private 0700 directory/0600 file modes; Windows inherits the ACL of your private AppData directory. Windows Go FileMode is not an ACL verifier. Do not choose shared/public folders for private imports.

Linux:
```sh
./paperdesk -workspace "$HOME/PaperDesk private/desk.json" -data "$HOME/PaperDesk private/imports"
```

Windows PowerShell:
```powershell
.\paperdesk.exe -workspace "$env:APPDATA\PaperDesk\desk.json" -data "$env:APPDATA\PaperDesk\imports"
```

PaperDesk writes same-directory temp files, flushes and closes them before replacement. Linux renames and syncs the parent; Windows requests MoveFileExW replacement with write-through, without cross-volume copying. Files held open without delete sharing or permission errors can block a save; close the conflicting editor and retry. This is not a guarantee against power loss on every storage filesystem. Use one editor server per workspace/data directory.

## Optional local calendar subscription

Optional agenda pages can import a local ICS manually on either OS. To use periodic read-only verification instead of manual import:

Linux:
```sh
./paperdesk -calendar-ics "$HOME/Calendars/Office.ics" -calendar-zone America/New_York -calendar-refresh 5m
```

Windows:
```powershell
.\paperdesk.exe -calendar-ics "$env:USERPROFILE\Documents\Calendars\Office.ics" -calendar-zone America/New_York -calendar-refresh 5m
```

Use an existing local parent directory and a regular .ics file; Unix terminal symlinks/FIFOs and Windows terminal reparse points, directories, device names, alternate data streams and network/UNC paths are rejected. On Windows the reader opens the named leaf relative to the pinned directory handle without following reparse points. Both enforce 1 MiB and pre/post identity, size, mtime checks. The producer should atomically replace a complete file in the same directory. If validation fails, the last matching verified snapshot is stale, not overwritten. Restart without flags for manual import. No calendar account is contacted.

## Optional forecast and sky

From Weather or Astronomy, save an explicit city-level latitude/longitude and IANA timezone under Shared office location. Choose manual offline weather or the free public NWS provider. Astronomy's Tonight's Sky uses the same location; stars/boundaries are local. Official USNO/JPL queries are opt-in and JPL requires the contact email that the operator explicitly authorizes. None of the selected coordinates, data or contact belongs in a portable archive or Git. New installations start unconfigured/offline. Provider checks are bounded, cached and never made per render; the frame marks unavailable or stale results. No account or paid API is needed. See repository README for details.

## Preview, pack and local device feed (optional)

Download a six-ink PNG in the editor. To pack it into the checksummed frame format:

Linux:
```sh
./paperdesk-pack-frame -in "desk.png" -out "desk.pdk"
./paperdesk-device-feed -check -addr 127.0.0.1:8081 -frame "desk.pdk"
./paperdesk-device-feed -addr 127.0.0.1:8081 -frame "desk.pdk"
```

Windows PowerShell:
```powershell
.\paperdesk-pack-frame.exe -in "desk.png" -out "desk.pdk"
.\paperdesk-device-feed.exe -check -addr 127.0.0.1:8081 -frame "desk.pdk"
.\paperdesk-device-feed.exe -addr 127.0.0.1:8081 -frame "desk.pdk"
```

Use `-replace` explicitly to replace a previously packed frame. The new offline `-check` accepts the same startup flags, validates all inputs, then exits without listening or discovering devices. It does not establish port availability or connectivity. Local Linux/Windows regular files are required for frames and token files; terminal symlinks/reparse points and oversized inputs are rejected. The separate read-only device feed may later bind to an explicitly selected private IPv4 address and requires `-token-file` for LAN access (match this token in the private firmware configuration). Keep the token file private; never put its contents in the shell arguments, package or repository. No firewall rule is changed by the program; grant access to a trusted private network only when you deliberately set up a physical device.

The running read-only feed also serves `GET /status` using the same optional
bearer-token rule as `GET /frame`. It reports whether the currently selected
local frame validates, its one-based playlist number and total, interval, and
SHA-256. Missing or incorrect LAN credentials return `401`; an unavailable or
invalid selected frame returns `503`. It never returns a local path or token.
A successful authenticated request confirms that the caller can reach the
feed and that the selected file validates at that moment; it does not confirm
that an E1002 polled, refreshed its panel, or is reachable over USB. Firmware
uses `GET /frame` only, does not poll `/status`, and logs a generic fetch error
that cannot distinguish authentication from frame failure. The startup log
confirms only that the local listener bound successfully. `/status` has no
last-device-poll timestamp or age; request it again to inspect the currently
selected frame's validity.

The script/toolchain for compiling ESP32-S3 firmware is Linux x86-64 only. Windows host preview, packing, and serving are independent of that toolchain. Native Windows firmware build and physical panel behavior require their own checks. See the [firmware guide](../firmware/README.md) and [first power-on checklist](../firmware/first-power-on.md). Do not flash an unverified candidate.

## Build from source (optional)

With Go 1.24+ and Node installed, contributors can run `go test ./...`, `go vet ./...`, `go build ./...`, and `node --test`. The Python standard-library release script builds portable x64 host archives without downloading build dependencies; see the [root README](../README.md). The optional sample SVG rasterizer and firmware preparation scripts are Linux-specific and are not needed to run the host.

Portable packages include applicable notices and source receipts in `DATA-LICENSES/`, including the Go runtime, bundled astronomy data, Met artwork records, and frontend notices. See [assets and licensing](assets-and-licensing.md) and the linked source-attribution files for license scope and provenance.


## Opt-in Next Studio candidate packages

When the production Next Studio bundle has been built from the current
clean checkout, `tools/build_host_release.py --modern --verify` packages a
tagged host with the classic root still available and Next Studio at
`/studio-next/`. It uses Go `-p 2`, includes the host-only
`paperdesk-standalone-bundle` command, exact frontend asset hashes,
the lockfile, the installed locked non-dev dependency notices and the three
OFL font notices. The package does not install Node or dependencies at
runtime. The normal build without `--modern` remains classic-only. Treat
tagged candidate packages as review builds and complete their acceptance
before replacing a working installation.

The optional browser acceptance script requires an existing local Playwright
installation and Chromium. It creates a fresh synthetic workspace, binds an
ephemeral loopback port and uses an isolated profile rather than a personal
browser profile. After a tagged host build:

```sh
PAPERDESK_PLAYWRIGHT=/path/to/local/node_modules/playwright PAPERDESK_CHROME=/path/to/chrome \
node tools/verify_studio_browser.cjs /path/to/tagged-paperdesk /path/to/acceptance-output
```

This script does not install a system PWA or flash hardware.

### Desktop icon assets

New portable packages include `icons/PaperDesk.ico` (16–256 px sizes)
for Windows shortcuts, and `icons/PaperDesk-256.png` /
`icons/PaperDesk-512.png` for Linux launchers/icons. Future refreshed
packages also include `icons/PaperDesk-logo.png`, the transparent
folded-paper 16:9 PNG; square ICO/PNG
variants proportionally fit the full source on transparent square
bounds, with no maskable or vector redraw. These are desktop assets rather than an
installer or executable-resource change. The existing host process and
previously generated ZIPs are not modified by icon generation.

### Optional standalone local provisioning CLI

The source tree includes `cmd/standalone-provision`, an
explicitly approved, mutually authenticated local serial session
and status inspection. See [firmware setup](../firmware/README.md#local-usb-configure-and-send-experimental).
The source tree alone does not establish whether a portable host archive
contains this CLI. Build and inspect the exact candidate package, then
complete the applicable physical acceptance before connecting an E1002.
