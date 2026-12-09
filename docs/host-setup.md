# PaperDesk host setup (Linux & Windows x64)

PaperDesk host is a local-only Go application with embedded editor, six-ink renderer, curated museum images and astronomy catalog. The portable archive is not an installer: it changes no system settings, installs no dependencies, and requires no Go/Node runtime. It does not contain the owner's workspace, coordinates, calendar, contact information, Wi-Fi credentials, weather/sky caches or private previews.

**Status:** Linux x64 native tests/startup tested. Windows x64 build and test executables cross-compiled; the Windows-specific reader/replacement implementation still requires native Windows acceptance. The provided manual CI OS matrix can run that acceptance when authorized. No physical E1002 has been flashed.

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

The readiness check is newly implemented in source (`go run ./cmd/device-feed -check ...`); previously built portable archives do not include it until the next package rebuild.

The script/toolchain for compiling ESP32-S3 firmware is Linux x86-64 only. Windows host preview, packing and serving are independent of that toolchain. Native Windows firmware build/USB flashing and physical panel behavior are not verified. See [firmware guide](firmware/README.md) (included documentation) for the separately built candidate, storage-clear procedure and physical acceptance checklist. Do not flash a nonexistent or unverified device.

## Build from source (optional)

With Go 1.24+ and Node already installed, in the source directory run `go test ./...`, `go vet ./...`, `go build ./...` and `node --test`. The checked release toolchain is Go **1.26.8** and Node **24.21.0**. On Linux also run `go test -race ./...`. Native Windows test execution is an outstanding acceptance gate. The Python stdlib release script is optional and builds both portable x64 host archives without dependency downloads; see repository README. The optional sample SVG rasterizer and pinned firmware preparation scripts are Linux-specific and not needed to run the host.

Data license and source receipts are in `DATA-LICENSES/`. These include HYG CC BY-SA, Roman/IAU boundary data provenance, Astropy BSD attribution, Met Open Access artwork records and Go runtime license. License scope and detailed original sources are in the repository README and data attribution files.
