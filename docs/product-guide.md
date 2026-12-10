# PaperDesk product guide

PaperDesk is a local-first browser editor and e-paper frame emulator for the Seeed reTerminal E1002. M1 includes two editable sample pages, synthetic agenda/calendar content, a vector-art gallery, an 800×480 six-ink renderer, a manual page-rotation preview, PNG export, and a setup simulator. The original editor is offline; M2 adds persistent workspaces, page creation and ordering, configurable layout templates, draggable widget placement, and an opt-in scheduled preview. M3 adds local JPEG/PNG gallery imports and read-only snapshots from explicitly chosen ICS files. M4 adds a checksummed device frame format, an isolated read-only LAN feed, and compiled ESP32-S3 firmware with host-tested cache, retry and refresh policy. M5 adds conservative daily maintenance refresh and an explicit all-white storage-clear workflow. M6 adds a periodically verified, read-only subscription to one explicitly selected local ICS file. M7 changes fresh workspaces to office-first weather and ambient art; the calendar is optional. M8 adds daily procedural art, M9 adds local approximate astronomy, and M10 adds a curated offline personal museum. M11 adds a shared private office location and an opt-in public NWS forecast. M12 adds the real location/time-specific Tonight’s Sky chart. M13 adds a dedicated six-ink Theme Studio. M14 prepares reproducible Linux and Windows x64 host packages. M15 adds a virtual device lab; M16 a custom widget studio; M17 adaptive scene selection; M18 local photo curation; M19 curated museum context and portable host updates.

The optional **Next Studio** frontend migration is tracked in the [modern UI migration ledger](modern-ui-migration.md). Its first React/TypeScript/Vite/Material UI slice is opt-in; the full classic editor, stored configuration, rendering API and standard portable packaging remain the supported default until parity is verified.

## Contents

- [Local run and editor behavior](#run-locally)
- [Workspace, pages, photos, and calendars](#m2-workspace-and-editor)
- [Weather, astronomy, and source limits](#m7-office-first-weather-and-ambient-art)
- [Museum artwork and attribution](#m10-personal-museum)
- [Theme Studio and portable host release](#m13-theme-studio)
- [Virtual device lab, widgets, and adaptive scenes](#m15-virtual-e1002-device-lab)
- [Physical acceptance and firmware limits](#e1002-notes)
- [Next Studio migration boundary](modern-ui-migration.md)

## Run locally

Requirements: Go 1.24 or newer. No third-party Go packages, Node packages, fonts, API keys, or account connections are required.

```sh
go run .
```

Open [http://127.0.0.1:8080](http://127.0.0.1:8080). Stop the server with Ctrl+C. To run the deterministic checks:

```sh
go test ./...
node web/quantize.test.mjs
node web/rotation.test.mjs
node web/calendar-status.test.mjs
```

The editor listens only on loopback; private profile and data must not be exposed on the LAN. `go run . -addr 127.0.0.1:8081` selects a different local port. The fixed frame is 800×480; renderer requests are limited to 64 KiB, page titles to 48 characters, and the editor accepts only the six device ink colors.

## What the emulator does

- The SVG frame is generated locally, then PNG export rasterizes it to exactly 800×480 and maps every output pixel to one of six palette colors. The palette values are preview inks; physical pigment calibration still needs hardware.
- Fresh office workspaces contain weather (initially unavailable), ambient art, daily art, astronomy (initially unconfigured), and the personal museum. Optional agenda, calendar, and postcard examples are synthetic. Imported local files are optional; PaperDesk never reads a live calendar or account.
- `Next page` advances the rotation manually. Enable rotation preview to advance automatically in the open browser, using elapsed monotonic time. It starts from the selected page and skips missed slots; manual selection resets the interval. A five-minute minimum and 24-hour maximum apply. There is no clock widget or background page scheduler; device refresh scheduling is separate.
- The setup simulator validates a local profile and scene, then explicitly skips USB communication and firmware flashing. There is no physical device connection in M1–M14 verification.
- The refresh model is full-screen only. A single refresh runs at a time; requests received while it is busy coalesce to one latest-frame request. M4 includes a firmware adapter and host-simulated refresh policy. M5 refreshes the last verified frame at a 24-hour elapsed maintenance boundary, even offline, while respecting cooldown and fault handling. Actual panel behavior remains unverified.

## M2 workspace and editor

- Add or remove up to eight dashboard/gallery pages. The page list is the rotation order; move the selected page earlier or later. Keep at least one page.
- The original M1 layout preserves its fixed widget positions. Feature left, Feature right and Equal columns assign visible widgets to non-overlapping positions. Drag the widget slots or use their move buttons to change order; focus and side slots adapt card content for readability. Galleries retain the full-page postcard template until photos are selected.
- Click **Save** to write the current document. Unsaved edits stay in memory, and leaving with unsaved changes prompts a browser confirmation. Rotation enablement, interval, ordering, titles, colors and placement persist on save.
- Local workspace defaults to `PaperDesk/workspace.json` inside Go’s per-user configuration directory (Linux XDG configuration or Windows AppData). If a legacy cwd-relative `.paperdesk/workspace.json` exists and the newer path does not, it is used in place without automatic moving or overwriting. To choose another file: `go run . -workspace /path/to/workspace.json`. Run one server per workspace file. The document has a version and revision; obsolete version 1 documents migrate through version 2 to version 3 on load, preserving original layouts and defaulting timed rotation to disabled. Version 2 documents migrate to version 3 with local content disabled until explicitly selected. Version 3 migrates to version 4 without changing saved pages, settings, or rotation; version 4 migrates to version 5 with original display colors and no custom themes, preserving the existing pages. Invalid or unknown versions fail startup without overwriting the file. Existing valid files are replaced using a flushed same-directory temporary file, then Linux rename + directory sync or Windows write-through replacement; see M14 for platform limits. Stale browser saves in the same server instance return a conflict rather than overwriting a newer edit; reload before saving again. No account, network services, or imported personal data are required.
- Setup opens the simulator against the active editable scene, including unsaved local templates. Flashing remains skipped.

## M3 local content

### Photos

1. Select a gallery page, choose JPEG/PNG files, then click **Import selected photos**. Select, deselect or reorder the imported photos in the thumbnail list. Importing a photo does not modify the original.
2. Select **Center crop** (cover) or **Fit entire photo** (contain with paper-colored margins), and **Ordered dither** or **Nearest ink**. The importer recognizes JPEG EXIF and PNG eXIf orientation values 1–8; absent or malformed orientation metadata uses the unrotated image. Crop is centered; arbitrary crop handles and manual rotation are not implemented.
3. The server decodes only JPEG and PNG, ≤8 MiB compressed, dimensions ≤8192 pixels per axis and ≤12 megapixels before full decode. The library is limited to 32 distinct SHA-256-addressed photos. Transparent pixels composite onto paper; down/up sampling uses bilinear interpolation. The deterministic 4×4 Bayer brightness dither or weighted nearest-ink quantizer generates a paletted 800×480 PNG with no extra colors. The six RGB values approximate the panel pigments; physical calibration is pending.
4. Use **Next photo** or set a rotation interval in whole minutes (5–1440). In the open browser each gallery tracks elapsed time from its first visit or last manual selection/change, including time spent on other pages; missed slots are skipped. Preview restarts from the first photo after a browser restart. This is a preview scheduler, not a device update timer.

### Calendar

1. Select a dashboard, choose a local UTF-8 `.ics` file, enter the intended IANA display timezone (for example `America/New_York` or `UTC`), and click **Replace calendar snapshot**. This copies the file to PaperDesk's private data directory; the source file is read-only. A successful import selects it for the current page. **Use imported calendar on this page** toggles between the snapshot and the synthetic example. The optional agenda date is a civil day in that timezone; blank selects the local day. Save to persist the page settings.
2. ICS input is limited to 1 MiB, 500 VEVENTs, 8 KiB per unfolded line, 256 characters per summary, and dates in 1970–2100. Ordinary DTSTART/DTEND, positive DURATION, UTF-8, folded lines, escaped summaries, UTC, named IANA TZIDs, floating times in the explicitly chosen display zone, all-day dates with exclusive end, and cancellation status are supported. Timed events are shown in the display zone; all-day events retain their civil dates. A timed event with no end is treated as instantaneous. Custom VTIMEZONE definitions are not interpreted; IANA TZIDs use the installed/embedded timezone database. Nonexistent local start times are rejected; recurring occurrences in nonexistent wall times or skipped civil dates are skipped without consuming COUNT. Ambiguous repeated local times select the first occurrence consistently, including EXDATE matching. Agenda day bounds use the first valid instant of each civil date; a wholly skipped civil date is rejected. Unfolded properties must be valid UTF-8, and malformed BEGIN/END component tokens are rejected.
3. Recurrence supports DAILY and WEEKLY, INTERVAL, COUNT or UNTIL, weekly BYDAY (nonordinal weekdays including DTSTART, Monday week start), and EXDATE. Recurrence expands in the original event's timezone before conversion, preserving wall times across DST. Monthly/yearly and more complex RRULE fields, RDATE, EXRULE, edited individual occurrences (RECURRENCE-ID), unknown TZIDs, non-snapshot iTIP methods, and unsupported date forms are rejected with an error instead of silently producing incorrect entries. Expansion is bounded to 250,000 steps and 1,000 agenda items per selected day. A valid import can still hit an expansion bound for a distant day; choose a smaller snapshot. A failed import leaves the previous snapshot intact (except filesystem failures after atomic rename, which are reported).
4. The displayed snapshot is marked **STALE** when its import is at least 24 hours old or system time precedes the recorded import. Reimport the exported ICS to update it. Manual imports do not refresh automatically; the optional M6 local file subscription below offers periodic refresh without an account. No live calendar sync, authentication, cloud requests, background account tasks, alarms or clock widget are included. Imported events are local only, and the screenshot preview may expose their titles to whoever can see the screen.

### Local storage

Imported files are stored separately from the Git repository, under `PaperDesk/imports` in Go's user configuration directory (Linux typically `~/.config/PaperDesk/imports`). Use `go run . -data /path/to/private/imports` for a different directory. Files are created only on explicit import or an explicitly configured subscription, with private directory/file permissions and atomic writes (Unix modes; Windows relies on the inherited ACL of your private per-user configuration directory). The original bytes are retained locally (including existing image metadata and ICS fields that the UI does not display). The workspace contains only selected photo digests and display settings, not imported file contents. There is one manual snapshot and at most one saved subscription per data directory; pages use the active mode. Unselect photos to remove them from a page; bulk deletion of originals is not implemented. Use a single server per data directory. Do not bind PaperDesk to a public network: it has no authentication.

## M6 local calendar subscription (Linux and Windows as of M14)

Select the source yourself at startup; the browser cannot supply or change a filesystem path. Run with an existing parent directory and a local file ending in `.ics`:

```sh
go run . -calendar-ics /path/to/selected.ics -calendar-zone America/New_York -calendar-refresh 5m
```

- An explicit IANA display zone is required. The first check is immediate; subsequent checks run while the server is running (default 5 minutes; allowed 1 minute–1 hour). The source is never changed. The reader pins the selected parent directory, opens only a bounded regular file without following terminal links, and rejects nonregular entries, files over 1 MiB and observed changes during reading. Linux specifically rejects FIFOs; Windows opens a single relative file handle with reparse processing disabled and rejects terminal reparse points, device names, alternate data streams, and network/UNC sources. For reliable updates, have the file producer write a complete temporary file then rename it into the same directory. Restart PaperDesk to select a different path or to follow a replaced parent directory.
- A successful changed file replaces the **entire** prior snapshot atomically, so deleted events do not linger. Supported recurrence follows M3. A move can be represented by an EXDATE on the original series and a standalone event with a distinct UID at the new time. Detached RECURRENCE-ID exceptions, RDATE, EXRULE, and unsupported RRULE fields are rejected, not silently merged. Subscription validation also requires VERSION:2.0 and rejects duplicate nonempty VEVENT UIDs or repeated UID properties. An empty valid calendar clears the agenda. This is a bounded ICS subset, not a full RFC 5545 implementation.
- A missing, malformed or unreadable update marks the calendar stale immediately while retaining the last verified snapshot. A failed save likewise retains the previously published in-memory snapshot. If no successful check has occurred or no snapshot exists, the editor says so. Staleness also occurs when the last successful check is at least two configured intervals old or wall time moves backwards.
- Unchanged bytes renew successful-check freshness in memory without writing to disk or bumping the content revision. The editor checks status every minute and invalidates calendar preview frames on a content revision, stale-state change or local calendar-day change, not on an unchanged verification timestamp. The last successful check appears in editor metadata, not on a clock widget.
- The private `calendar-subscription.json` cache stores the original ICS bytes (including any private fields; base64 only when a UTF-8 character crosses a physical fold), zone, content revision, last changed snapshot save time and a source identity digest. It is independent of the manual `calendar.json` snapshot. After restart, the matching source/zone's cache is loaded and immediately rechecked; if unavailable, the last saved verification time is shown explicitly rather than inventing a more recent check. A different path or zone does not inherit the old cache. The active subscription disables manual imports for that session; restart without the subscription flags to restore manual-import mode and its saved snapshot.
- Only generic error codes and calendar metadata are sent through the status endpoint; no source path, source key, raw file or error detail is logged or exposed there. Agenda/render endpoints expose intended event titles/times on loopback, as before. Keep one server per data directory, and protect both the source file and its cache. No external provider, URL fetching, credentials or account access are involved. Automatic provider sync requires your choice of calendar provider and separate explicit authorization.

The subscription does not publish to the device feed or refresh a physical panel automatically. The existing manual frame export/feed workflow remains unchanged. Linux and Windows have bounded subscription readers; the Windows implementation is cross-compiled with native execution pending. Other operating systems retain manual imports.

## M7 office-first weather and ambient art

M7 introduced **The week ahead** and **Quiet horizon**, with a 60-minute opt-in browser rotation. Fresh workspaces now also include M8–M10 pages; no clock or calendar is in the default rotation. Existing saved workspaces retain their pages: add Weather or Ambient art and remove/reorder any unwanted pages, then Save. The optional agenda and photo gallery remain available. Ambient art has two original procedural styles; no runtime downloads.

### Local forecast

1. On a weather page, select a local JSON file (at most 32 KiB), then **Import forecast**. Choose Fahrenheit (new default) or Celsius per page; Save persists page settings. A fresh installation has no provider or location until explicitly configured (see M11).
2. For the provider-neutral v1 schema, see [synthetic forecast fixture](../internal/paperdesk/testdata/office-weather.json). Required fields: version 1, explicit display place (1–32 characters), IANA timezone, RFC3339 issue timestamp; use `synthetic: true` for demos. Supply zero to seven consecutive daily entries beginning on the issue date in the given timezone. Each contains its civil date, nullable Celsius high/low (−100 to 70) and nullable integer rain probability (0–100). Omitted or null values have unknown markers, not zero; rain probability does not imply a particular weather condition.
3. The validated snapshot is copied read-only into private `weather.json`; malformed or oversized imports do not replace it. It is stale when the issue timestamp is in the future or at least 12 hours old, or the first forecast date is not the current civil day in the specified zone. The frame remains explicitly dated, not represented as current. Empty and absent snapshots are labeled; the browser polls the local status each minute when showing weather.
4. M11 provides an opt-in public NWS adapter emitting this schema. Manual local-file input remains a snapshot, not a live subscription. Neither mode automatically publishes frames to a physical device.

Actual six-ink samples: [forecast](../samples/m7/weather.png), [stale](../samples/m7/weather-stale.png), [no data](../samples/m7/weather-empty.png), [quiet horizon](../samples/m7/horizon.png), [autumn grove](../samples/m7/grove.png). Generate with:

```sh
go run ./cmd/export-office-samples
python3 tools/rasterize_samples.py samples/m7/*.svg
```

## E1002 notes

Seeed documents the E1002 as an ESP32-S3 with 8 MB PSRAM, 32 MB flash, and an 800×480 E Ink Spectra 6 display. The official material does not consistently give a 15–20 second full-refresh time: its current product page says approximately 25–30 seconds, while its Arduino cookbook describes 15–45 seconds depending on model and color mode and warns that a cold first refresh can take up to a couple of minutes. PaperDesk models a 30-second nominal full refresh and serializes frames; it does not claim that browser simulation measures panel behavior.

Useful official references:

- [Seeed reTerminal E1002 getting started](https://wiki.seeedstudio.com/getting_started_with_reterminal_e1002/)
- [Seeed reTerminal E1002 product page and refresh note](https://www.seeedstudio.com/reTerminal-E1002-p-6533.html)
- [Seeed Arduino cookbook: E1002 palette, memory, and refresh behavior](https://wiki.seeedstudio.com/reterminal_e10xx_with_arduino_peripherals/)
- [Seeed Arduino cookbook: display setup and board profile](https://wiki.seeedstudio.com/reterminal_e10xx_with_arduino/)
- [Seeed official E-Series firmware hub (recovery and self-test reference)](https://seeed-projects.github.io/OSHW-reTerminal-Series-E-D/)

## Roadmap

- **M14 — portable host release (Linux native tested; Windows cross-built):** platform paths, safe replacement/readers, reproducible x64 host archives and manual OS-matrix CI. Native Windows runtime remains unverified.

- **M13 — Theme Studio (offline-tested):** six presets plus named custom roles, per-page/default inheritance, independent editor appearance, native previews and bounded theme import/export.

- **M12 — Tonight’s Sky (offline-tested; real USNO and JPL fetch verified):** actual observation-specific chart, catalog and IAU boundaries, independent cached official solar/lunar and planetary data.

- **M11 — shared office location and public forecast (offline-tested; live fetch verified):** private explicit location, selectable Fahrenheit/Celsius, cache-backed NWS and manual fallback.

- **M7 — office-first (offline-tested):** seven-day local forecast snapshots and original ambient art, optional calendar retained.
- **M8 — daily art (offline-tested):** deterministic UTC-day geometric and woodblock-inspired compositions.
- **M9 — astronomy (offline-tested):** explicit location/timezone, approximate solar rise/set and lunar phase, not a real sky map.
- **M10 — personal museum (offline-tested):** three verified Met Open Access images cached locally; daily rotation or fixed selection and optional caption.

- **M2 — editor and rotation (implemented; browser acceptance pending):** template-based slot placement, local persistence, page ordering, and an opt-in timed browser preview.
- **M3 — local gallery and calendar (implemented; browser acceptance pending):** local JPEG/PNG photo imports and read-only ICS snapshots, with bounded supported recurrence and stale status. Live account sync requires separate explicit authorization.
- **M4 — firmware (compiled; physical acceptance pending):** deterministic PDK1 frames; local read-only LAN feed and playlist; portable host simulation; ESP32-S3 adapter with dual-slot cache, retry/backoff, full-refresh spacing and safe fault behavior. No hardware flashed.
- **M6 — local calendar refresh (offline-tested; browser acceptance pending):** startup-selected local ICS file, periodic read-only verification, atomic replacement and stale last-good snapshot, separate manual import. Provider connection remains a separate authorization.
- **M5 — longevity (host-tested; physical acceptance pending):** a daily full maintenance refresh of the last verified frame, respecting cooldown and fault latch, plus an explicit local white-frame workflow for extended storage. See [firmware storage instructions](../firmware/README.md#clear-the-screen-for-extended-storage-local-explicit).

M4 uses the official Seeed GxEPD2 fork and verified GDEP073E01 E1002 wiring, OPI PSRAM, and a 32 MB flash target. See the [firmware walkthrough and checklist](../firmware/README.md), [actual build and test evidence](../firmware/verification.md), and [panel orientation test frame](../samples/m4/panel-check.png). The editor's PNG export can be packed with `go run ./cmd/pack-frame`, then served with `go run ./cmd/device-feed`; the editor remains loopback-only. The candidate needs physical testing before production use.

To save the exact vector preview frames emitted by the renderer:

```sh
go run ./cmd/export-samples
```

This creates `samples/agenda.svg` and `samples/gallery.svg` and refuses to overwrite existing files. The browser's Download PNG action produces quantized 800×480 PNGs from the same frame renderer.

## M2 sample frames

[Feature right](../samples/m2/mirror-dashboard.png), [gallery feature](../samples/m2/gallery-feature.png), [equal columns](../samples/m2/three-column.png), and [postcard gallery](../samples/m2/gallery.png) are real 800×480 six-ink PNGs rendered offline. Each has a matching SVG. To reproduce the M2 SVGs and optional PNGs:

```sh
go run ./cmd/export-samples -m2 -out samples/m2
python3 tools/rasterize_samples.py samples/m2/*.svg
```

The optional sample script uses Linux librsvg/cairo, Pillow and Node already installed locally; these are not app dependencies. It calls the same JavaScript quantizer as browser export. It refuses to overwrite changed samples. Offline font rendering can differ from browser rendering.

Desktop/mobile browser clicks, drag-and-drop, the timed browser integration and browser PNG download remain unverified: local browser origin permission was declined in M1, and no workaround or retry was attempted. Offline tests exercise production embedded routes, document migration, persistence, revision conflicts, geometry, rotation and quantization.

## M3 sample frames

All M3 samples are synthetic: the source landscape is generated procedurally in Go, and the events come from `internal/paperdesk/testdata/synthetic.ics`. The real output PNGs are exactly 800×480 and have no colors outside the six preview inks. See [center crop with ordered dither](../samples/m3/landscape-crop-dither.png), [contain with ordered dither](../samples/m3/landscape-fit-dither.png), [center crop with nearest ink](../samples/m3/landscape-crop-nearest.png), [local agenda](../samples/m3/local-agenda.png) and [stale agenda](../samples/m3/stale-agenda.png). To reproduce:

```sh
go run ./cmd/export-m3-samples
python3 tools/rasterize_samples.py samples/m3/*.svg
```

M3 offline tests cover actual imported-content HTTP handlers, photo decoding limits and orientation, PNG dimensions and palette, crop/fit, deterministic dithering, ICS folding and timezone/DST conversion, recurrence and exclusions, stale status, invalid input, workspace migration and restart, snapshot replacement, and setup simulation. No browser UI acceptance or physical display behavior is claimed; the declined browser origin permission was not retried.


## M6 synthetic subscription frames

[Before](../samples/m6/before.png), [updated](../samples/m6/after.png), and [stale last-good](../samples/m6/stale.png) are real synthetic 800×480 six-ink PNGs. The change includes a moved recurring occurrence (EXDATE + standalone replacement), an updated review, a deleted planning event, and a new event. The invalid update preserves the updated agenda with an explicit stale label. Reproduce on Linux:

```sh
go run ./cmd/export-m6-samples
python3 tools/rasterize_samples.py samples/m6/*.svg
go test -race ./...
go vet ./...
go build ./...
node --test web/*.test.mjs
```

The tests exercise initial read and periodic checks, atomic replacement, unchanged-file no-rewrite behavior, deletion, recurrence/exclusion, DST and all-day boundaries, malformed/oversized/non-regular sources, missing source and recovery, save failure, restart/source matching, privacy and manual import separation, with synthetic fixtures only. The browser and physical E1002 remain unverified; no browser permission retry or device flashing was attempted.

## M8 daily original art

New office workspaces also include **Edition of the day**. Add a Daily art page to an existing workspace without replacing its contents. Choose geometric print or woodblock-inspired landscape and the accent ink. Leave the date blank for a new deterministic composition each UTC day, or pin a date (1970–2100) and save. The v1 seed is SHA-256 of date, style and accent and a fixed local PRNG; there is no external image generation or artwork replication. The browser checks for a day change once per minute while displaying the page, but device refresh policy and manual feed publishing stay unchanged.

[Geometric edition](../samples/m8/geometry-2026-12-08.png) · [next day](../samples/m8/geometry-2026-12-09.png) · [woodblock-inspired edition](../samples/m8/woodblock-2026-12-08.png) · [next day](../samples/m8/woodblock-2026-12-09.png).

```sh
go run ./cmd/export-office-samples -daily -out samples/m8
python3 tools/rasterize_samples.py samples/m8/*.svg
```

## M9 astronomy

**Sun and moon** is a local, once-per-civil-day astronomy page. Use the shared M11 office location, or explicitly set a page-specific latitude, longitude and IANA timezone under the location override. Apply override then Save; Use shared location clears the override. No location is inferred, no geolocation request is made, and coordinates are stored locally (not displayed on the rendered frame). The optional date pins a preview; otherwise the configured zone determines the day. Without location the moon is an approximate UTC-day illustration and rise/set are unknown.

Sunrise and sunset use the [NOAA General Solar Position Calculations](https://gml.noaa.gov/grad/solcalc/solareqns.PDF) approximation at the standard flat-horizon threshold, sampling the local civil day including DST. These estimates ignore terrain, weather and variable refraction; high-latitude grazing crossings may be missed. A mean 29.530588853-day lunar cycle referenced to the January 2000 new moon estimates phase and illumination, not a precise ephemeris (actual phase can differ). The sky, stars, horizon and lunar orientation are stylized, not an actual sky map. For precise reference use the [US Naval Observatory data service](https://aa.usno.navy.mil/data/MoonPhases); This M9 approximation mode makes no such request; M12 uses official sources. Not for navigation.

Examples (not the owner's location): [Greenwich](../samples/m9/greenwich-example.png), [unconfigured](../samples/m9/unconfigured.png), [polar day](../samples/m9/summer-polar-example.png).

```sh
go run ./cmd/export-office-samples -sky -out samples/m9
python3 tools/rasterize_samples.py samples/m9/*.svg
```


## M10 personal museum

Choose **Personal museum** in a fresh workspace or add it to a saved one. Select a daily UTC rotation through three curated works or pin one. The optional caption identifies artwork, artist, date, and museum; the page title is a sidebar label. Palette reduction uses the existing bounded photo decoder and deterministic ordered six-ink dithering, preserving the full image with paper margins. Captions are fixed local raster plates, composited by Go into a paletted 800×480 PNG (no runtime fonts or external network). The source JPEGs, metadata, and plates ship inside the program. The daily selection advances only once per UTC day; it does not alter the conservative firmware refresh policy.

### Source and license verification · 2026-12-08

The [Met Open Access policy](https://www.metmuseum.org/hubs/open-access) and [Terms and Conditions](https://www.metmuseum.org/policies/terms-and-conditions) identify Open Access public-domain images as CC0. Each source below was individually checked against its official object page and the Met Collection API: all three records declared `isPublicDomain: true`, provided their own official `primaryImageSmall` URL, and matched object IDs. The bundled source bytes are the museum's JPEGs, not newly generated substitutes. Attribution JSON preserves object/accession numbers, credit lines, URL, retrieval date and SHA-256 of the exact source.

| Work | Museum credit | Official sources | SHA-256 of cached source |
|---|---|---|---|
| Katsushika Hokusai, *Under the Wave off Kanagawa*, ca. 1830–32 (JP10) | Rogers Fund, 1914 | [Object](https://www.metmuseum.org/art/collection/search/36491) · [API](https://collectionapi.metmuseum.org/public/collection/v1/objects/36491) | `f01508db940f3fae63a864b68ebdcf25f5b9734842ffdf81606648e4703e3ec3` |
| Vincent van Gogh, *Wheat Field with Cypresses*, 1889 (1993.132) | Purchase, The Annenberg Foundation Gift, 1993 | [Object](https://www.metmuseum.org/art/collection/search/436535) · [API](https://collectionapi.metmuseum.org/public/collection/v1/objects/436535) | `af0e3486621c210b54932d055294051b5601aa3362af4b84ab97e2831f8163bc` |
| Katsushika Hokusai, *Ejiri in Suruga Province*, ca. 1830–32 (JP2553) | The Howard Mansfield Collection, Purchase, Rogers Fund, 1936 | [Object](https://www.metmuseum.org/art/collection/search/56988) · [API](https://collectionapi.metmuseum.org/public/collection/v1/objects/56988) | `94ec36db5c80e3e81a36bbcf438e19166319129876876a24f3076f83a1da6e4f` |

[Wave](../samples/m10/great-wave.png) · [Wheat field](../samples/m10/wheat-field.png) · [Ejiri](../samples/m10/ejiri.png) · [Wave without caption](../samples/m10/great-wave-uncaptioned.png). The local renderer verifies each source digest on render. No collection crawling, paid service or external fetch at runtime. The source metadata remains available even when the optional display caption is off.

Reproduce from the checked-in cache:

```sh
go run ./cmd/export-museum-samples -captions -out internal/paperdesk/museum_assets
python3 tools/rasterize_samples.py internal/paperdesk/museum_assets/*-caption.svg
go run ./cmd/export-museum-samples -legacy
```

### Office milestone acceptance and remaining gaps

M7–M10 are locally implemented and offline-tested; new documents default to the five office pages at a 60-minute preview interval, rotation opt-in. Existing version 1–3 layouts migrate without automatically deleting or adding pages, and saved version 4 documents retain their selected pages, order, and settings. Go route, migration, persistence, validation, date-boundary, deterministic rendering and palette tests cover the new kinds while retaining M1–M6 regression checks. The browser integrations have not been clicked through or visually verified because earlier browser permission was declined; no attempt was made to work around that. No hardware has arrived or been flashed; M4–M5 panel behavior remains unverified and the existing firmware has not changed. Browser and device calibration will need owner-approved acceptance. Location-specific forecast and sunrise/sunset data require a chosen local file or explicit M11 shared profile. A fresh checkout has no configured location. The museum needs no personal location or account.


## M11 shared location and public NWS forecast

On a Weather or Astronomy page, use **Shared office location**:

1. Enter your city/region label (not your street address), optional five-digit ZIP, explicitly selected city-center latitude/longitude and IANA timezone. Coordinates, including zero values, must be explicitly supplied. The app rounds them to 0.01° for city-level precision; it does not look up a ZIP, guess a location or use browser geolocation.
2. Choose **Manual local file (offline)** or **US National Weather Service (free online)** and press **Save office location**. This applies immediately and persists independently of workspace Save. Weather defaults to Fahrenheit on new pages; choose Celsius if preferred and Save the workspace. Existing page-specific temperature settings are preserved.
3. Tonight’s Sky uses the shared coordinates and timezone. In legacy approximate mode, deliberately applied page-specific overrides take precedence. **Use shared location** clears the override. The page displays the city label, local date and approximate times, not coordinates.
4. To turn network use off while retaining location for astronomy, select Manual and Save. To remove the active shared location and go offline, choose **Clear / go offline**. The previous manual snapshot remains separate and the private NWS cache may remain on disk, but it is never used for a different profile or in manual mode. No location data is tracked in the repository.

The shared profile (`office-location.json`) and derived NWS cache (`weather-nws.json`) are private 0600 files in the same app data directory as local imports (by default Go's user config directory under `PaperDesk/imports`). Only the local editor reads them. Avoid publishing or copying this directory or private previews. Run one editor process per data directory. The editor now requires a loopback listener; the separate device feed remains the LAN interface.

### Provider contract and accuracy

- Verified 2026-12-08 against the official [National Weather Service API documentation](https://www.weather.gov/documentation/services-web-api) and [OpenAPI schema](https://api.weather.gov/openapi.json) (reported API version 3.12.2). NWS currently offers free no-key access with an identifying User-Agent. PaperDesk uses only its two approved GET routes on `https://api.weather.gov`: `/points/{latitude},{longitude}` with rounded city coordinates, followed by the fixed-host 12-hour grid forecast route. Discovered links must exactly match that route; no redirects, arbitrary URLs, credentials, cookies, or contact information. ZIP, city label, timezone and local calendar are not transmitted. Direct TLS with normal certificate verification; no third-party weather or geocoding service.
- Forecasts use the official `updateTime` issuance timestamp (falling back to `generatedAt` if absent), a seven-day window starting on the selected civil date, and known day/night period temperatures; missing values remain unknown. Day/night periods are attributed to their start date in the selected timezone. If both temperatures exist they are ordered as high/low; they are estimates derived from NWS periods rather than independently measured civil-day extrema. The frame's **PRECIP MAX** is the largest available day/night precipitation probability, including snow, not a summed or exact daily rain chance. The timezone reported by the point endpoint must match the explicit profile; a mismatch is a clear failure. NWS supports U.S. coverage, not every global location.
- Limits: each response at most 512 KiB (including decompressed content), 10-second HTTP timeout and 18-second whole check deadline. One background check approximately hourly; first uncached enabled profile is checked immediately, recently saved verification observes its hourly cooldown after restart. Failures retry after 5, 10, 20, then 60 minutes; a minimum one-minute interval across location edits prevents bursts. Location changes cancel in-flight work and reject old results. No network request is dispatched by rendering, downloading, checking status, or astronomical calculations. A valid changed forecast atomically replaces its private cache; identical forecasts renew freshness in memory without a write. The editor distinguishes last successful and last saved check. Cache failure, provider failure, invalid data, issue time in the future, age ≥12 hours, or wrong forecast civil date marks the last valid matching forecast stale; no verified data produces dashes and an explicit pending/unavailable label. Manual imports are available after choosing manual mode.
- The forecast schema retains v1 compatibility; an optional `startDate` can identify a civil day within seven days of issuance, allowing an overnight-issued forecast window to begin today. Manual files without that field still begin on the issue date. Forecast is informational, not a severe-weather alert system. Astronomy remains approximate and illustrative.

### Private setup and preview

For a new local profile, the editor is the preferred setup. An explicit CLI helper can initialize one without a browser or export the verified cache; it refuses to replace an existing configured profile. Use your own location values rather than the example placeholders, and keep output in an ignored/private directory. Do not run the helper alongside the editor for the same data directory.

```sh
go run ./cmd/office-preview -configure -city "Your city" -lat YOUR_LAT -lon YOUR_LON -zone YOUR_IANA_ZONE -provider nws -refresh -out .paperdesk/private-preview
python3 tools/rasterize_samples.py .paperdesk/private-preview/*.svg
```

`-refresh` requests a provider check if due. Without it, this helper only uses local data. Any owner-specific sample, location setting, and cache stay private; checked-in samples remain the synthetic M7 weather and generic M9 astronomy examples. The M11 local initial profile was validated using the owner-approved public provider, and a real current NWS forecast and shared astronomy render were verified as 800×480 six-ink PNGs. Actual browser clicks remain unverified (prior permission was declined, not retried); no physical display acceptance or flash was performed and no changes were made to firmware.


## M12 Tonight’s Sky

New astronomy pages default to **Tonight’s Sky**. An existing saved legacy astronomy page retains its appearance; select **Astronomy view → Tonight’s sky** and Save to change it. The legacy approximate "Sun and moon" view and its optional location overrides remain available. Tonight’s Sky itself uses the single shared office location (city-level coordinates and IANA zone) from M11.

- Save a local observation time (default 21:00) and optionally pin a civil date. Blank date follows the selected location's day. In the repeated or skipped DST hour the app asks for an unambiguous alternative instead of guessing. The chart represents that observation instant, not a continuously ticking clock or future visibility promise.
- Enable official data only with an explicitly authorized application contact email for JPL, as its [fair-use policy](https://ssd-api.jpl.nasa.gov/doc/index.php) requires. It is stored in private `sky-settings.json` (0600), omitted from GET/settings/status/preview payloads and never recorded in logs or Git. The only transmission of that contact is the JPL User-Agent. USNO receives only the selected rounded city coordinates, date and relevant offset; JPL receives the same city-level coordinates, exact observation UTC and a fixed target ID. No private calendars, accounts, credentials, weather claims, guessed location, or arbitrary URLs.
- The host—not the browser—queries [USNO complete Sun and Moon data for one day](https://aa.usno.navy.mil/data/api.html#rstt) for rise/set and civil twilight, current lunar phase and **local-noon** illumination. It validates the response date, coordinates, timezone and fields. The observed API version was 4.0.1. Times absent or continuously above/below the horizon remain unknown or explicitly noted.
- [JPL Horizons observer API](https://ssd-api.jpl.nasa.gov/doc/horizons.html) provides exact-time topocentric airless apparent azimuth/elevation (quantity 4), ICRF RA/Dec (1), and magnitude (9) for the Sun, Moon and seven other planets. [Manual](https://ssd.jpl.nasa.gov/horizons/manual.html). The documented API is v1.3; the live reference served v1.2 with the same inspected CSV observer schema. Accept only these checked versions and validate target, Earth site, timestamp, expected columns, one row and numeric ranges; other schemas fail closed. No refraction model, terrain or local cloud observation is fabricated.
- Cache the two source groups independently in private `sky-ephemeris.json` so one unavailable group does not force a repeated successful query. Only the exact matching location/date/time snapshot is plotted; old-location or old-time data is never silently substituted. A new observation requests data once, a pinned time is reused for up to seven days before revalidation, failures back off 15 minutes, 1 hour, 4 hours, then 6 hours. At most one JPL request at a time, one time/target, stop on error or rate limit, minimum one-minute interval across edits. Each response bounded to 256 KiB; 12-second per-request and 125-second overall deadline. Location/setting changes invalidate and cancel old requests. No request on render or status polling. Verified source states (including cached offline, pending, stale, unavailable) appear in the editor and chart. The owner may disable online data and use the actual local catalog map with unknown planet values.

### Star map and fidelity

The [pinned data and redistribution notices](../internal/paperdesk/sky_assets/ATTRIBUTION.md) document the source versions/hashes and separate licenses: HYG v4.1 (288 actual bright stars, CC BY-SA 4.0) and Roman 1987 IAU B1875 lookup data from Astropy v7.2.0 (BSD-3 notice retained, original table credited). Proper motion and mean precession use the display-scale [IAU 1976 model](https://ntrs.nasa.gov/api/citations/20240004259/downloads/GEONSMS_R3_0_NASA-TP-20240004259.pdf) and local mean sidereal rotation ([USNO sidereal time explanation](https://aa.usno.navy.mil/faq/GAST)). UTC approximates UT1; stellar positions omit nutation, annual aberration, parallax, refraction, terrain. The chart is an overhead azimuthal-equidistant hemisphere with east left, zenith center, 30°/60° elevation rings and geometric horizon at the rim. Dashed blue boundaries are derived from independently classified adjacent Roman (IAU) areas and sampled along B1875 edges, not fictional polygons; gold lines are representative asterism guides only. Abbreviations denote IAU regions, selected names denote catalog stars. Stars below the horizon are not plotted. Actual JPL bodies above the horizon use their official apparent airless positions.

Planet visibility labels are deliberately conditional: Below/Low, daylight/twilight, possible under a sufficiently dark sky, aid advised for marginal objects, or optics required. "Possible" is not guaranteed naked-eye visibility; even when geometric elevation is positive, clouds, terrain, glare, light pollution and sensitivity may interfere. No cloud conditions are known; not a navigation or observing safety instrument.

Reference verification 2026-12-08: calculations compared against the official [USNO Celestial Navigation Data API](https://aa.usno.navy.mil/data/api.html#celnav) for eight visible reference stars at Greenwich (2026-12-08 21:00 UTC, 51.48° N, 0°) and Sydney (2026-06-21 11:00 UTC, 33.87° S, 151.21° E) with tests requiring ≤0.15° difference in elevation and ≤0.25° azimuth. JPL observer row reference for Greenwich Jupiter and USNO daily response verified at the published instant/date; unit tests cover expected positions, projection orientation, cache/source failure/staleness, DST, privacy, source version, and cancellation. Test fixtures use public representative locations or synthetic data; they make no external calls.

[Offline example: real catalog map, official ephemerides not requested](../samples/m12/catalog-only.png). Reproduce with:

```sh
go run ./cmd/export-sky-sample
python3 tools/rasterize_samples.py samples/m12/catalog-only.svg
```

The initial owner-approved private location/contact was configured locally and a real USNO and complete nine-target JPL fetch succeeded at the chosen evening time. Both the local private preview and the checked-in catalog-only example were rasterized and verified at exactly 800×480 using only six supported preview inks. Private observations, contact and live cache are excluded from Git; use `go run ./cmd/sky-preview -out .paperdesk/sky-preview/your-preview.svg` to export from the existing cache without fetching. Pass `-refresh` for a due official check, only when the editor is not running for that data directory. The app continues to require loopback; no public deployment, browser acceptance or physical flashing performed.


## M13 Theme Studio

Open **Theme Studio** from the editor header. The dedicated responsive studio shows actual 800×480 native dashboard, weather, ambient-art, Tonight’s Sky and museum specimen frames without reading personal content or making network requests. Change the four physical ink roles and see the preview update. The library includes Newspaper, Midnight, Japanese ink, Bauhaus, Museum linen and Blueprint.

- Use a preset as is, or **Create theme** / **Duplicate**, edit its name and four roles, then **Save custom theme**. Renaming preserves the custom ID and every reference. Up to 12 custom themes are allowed; names and lowercase IDs must be unique (preset names reserved). Deleting a custom theme resets affected page references to inherit, and its workspace default to Original if applicable. Reset draft restores the saved copy.
- Apply a saved theme to the active page or as the workspace default. The page selector also allows explicit Original or inheritance. Use **Save workspace** to persist the draft library, selected defaults and page references atomically. Original retains the existing unthemed renderers and per-page art accent; selecting a physical theme changes chrome roles but not the art seed. Workspace v5 migration leaves v4 and older pages, rotation and appearance intact (Original default).
- Export a version-1 JSON containing only the selected theme's name/ID and four roles. The local import endpoint enforces UTF-8 JSON, one object, known fields, ≤4 KiB and valid contrast. Import creates a new custom draft, never overwrites existing themes. Browser **Dark editor / Light editor** is stored in browser-local preference storage and does not affect any physical frame or theme file.
- Colors must be from the six preview inks. Using approximate preview RGB luminance, body text/background must meet 4.5:1, accent/background and secondary/background 3:1. Some ink combinations cannot meet these ratios and are rejected before preview/save. In the renderer, small text uses a ≥4.5:1 readable-ink fallback when an accent is graphics-only. Where a solid badge color cannot support readable text in the six inks, the renderer substitutes the validated text/background pair and retains the accent outline. Protected illustrations, star-chart encodings, and artwork pixels are never remapped; only surrounding chrome is transformed. A themed photo has a narrow frame around the same deterministic art-area quantizer; the museum art-area pixels are identical to the unthemed rendition while its caption and surrounding presentation are themed. Contrast numbers model the RGB preview, not measured pigments, panel temperature or real lighting.

The preview sends bounded theme data to the local renderer, not arbitrary SVG/CSS or remote assets. Native rendering, setup simulation and exported frames resolve the selected palette, including unsaved studio drafts, while the firmware's slow full-refresh policy is unchanged. Browser dark-mode preference affects the application UI only.

### Actual physical-ink specimens

| Theme | Native dashboard preview |
|---|---|
| Newspaper | [PNG](../samples/m13/newspaper-dashboard.png) |
| Midnight | [PNG](../samples/m13/midnight-dashboard.png) |
| Japanese ink | [PNG](../samples/m13/japanese-ink-dashboard.png) |
| Bauhaus | [PNG](../samples/m13/bauhaus-dashboard.png) |
| Museum linen | [PNG](../samples/m13/museum-linen-dashboard.png) |
| Blueprint | [PNG](../samples/m13/blueprint-dashboard.png) |
| Custom Sunprint | [PNG](../samples/m13/custom-sunprint-dashboard.png) |

Also: [Midnight weather](../samples/m13/midnight-weather.png), [Bauhaus weather](../samples/m13/bauhaus-weather.png), [Bauhaus ambient](../samples/m13/bauhaus-ambient.png), [Midnight sky](../samples/m13/midnight-sky.png), [Midnight museum](../samples/m13/midnight-museum.png). Sky specimen data/derivative image is licensed CC BY-SA 4.0 as in [catalog attribution](../internal/paperdesk/sky_assets/ATTRIBUTION.md); museum image attribution remains as in M10. Reproduce using the native specimen exporter and optional offline rasterizer:

```sh
go run ./cmd/export-theme-samples
python3 tools/rasterize_samples.py samples/m13/*.svg
```

Actual offline tests cover all native renderers with the presets; SVG dimensions/palette and protected-art ink sequence, photo/museum pixel invariance, migrated/saved theme references and revision conflicts, bounds and invalid contrast, local preview/import routes, and JavaScript selection/deletion/export/preferences. All twelve sample PNGs were independently checked at 800×480 with the six allowed preview inks. No browser click-through or native panel acceptance is claimed (permission unchanged; no physical flash).


## M14 portable host release

See [Linux and Windows host setup](host-setup.md) for packaged-binary, source-build, per-user path, calendar subscription, pack and device-feed instructions. The host editor and separate feed/pack/preview helpers are pure Go, no installed Node/Go runtime needed for the prebuilt binaries. Web, museum, sky datasets and timezone data are embedded; release archives carry their source/license notices. Firmware compilation scripts remain Linux x86-64 only; they are not needed for host use.

### Platform storage and subscription decisions (2026-12-08)

New workspaces and private imports use Linux Go user configuration directory (XDG or `~/.config/PaperDesk`) or Windows `%APPDATA%\PaperDesk`. Existing cwd-relative workspace remains selectable in place and is chosen automatically only when the new per-user workspace is absent. Explicit `-workspace` / `-data` flags work with quoted paths and spaces/Unicode. Keep these directories private. Linux sets Unix 0600/0700 modes for new files/directories; Windows uses normal inherited per-user ACL, which Unix-style mode bits cannot confirm.

A shared write helper creates and flushes the same-directory temporary file, closes it, then replaces; Linux additionally syncs the containing directory. Windows uses [MoveFileExW REPLACE_EXISTING | WRITE_THROUGH](https://learn.microsoft.com/en-us/windows/win32/api/winbase/nf-winbase-movefileexw) without cross-volume copy. A locked/denied target fails rather than trying a destructive delete/recreate fallback. No claim about power-loss atomicity on every filesystem or measured Windows durability. The workspace retains its previous validated state through pre-commit failures and updates memory at the replace commit point.

Windows local ICS source uses [NtCreateFile](https://learn.microsoft.com/en-us/windows/win32/api/winternl/nf-winternl-ntcreatefile) relative to the pinned parent handle, open existing / read-only / non-directory / open-reparse-point, no terminal reparse traversal; verifies a disk/regular file and identity, size and mtime before/after a bounded read. It rejects [reserved device/stream/invalid names](https://learn.microsoft.com/en-us/windows/win32/fileio/naming-a-file), UNC/mapped network drives, and a resolved non-local parent. Windows symlink tests require native privilege/developer-mode; other regular-file, bounds, replacement and persistence tests compile for Windows. The subscription cache and stale behavior are unchanged. Linux no-follow/nonblocking reader remains unchanged.

### Reproducible host artifacts and verification

Build from a clean source checkout with the already installed Go 1.26.8 toolchain (no dependencies fetched by the script):

```sh
python3 tools/build_host_release.py --verify
```

This builds Linux amd64 and Windows amd64 with `CGO_ENABLED=0`, `GOAMD64=v1`, `-trimpath -buildvcs=false -ldflags=-buildid=`, repeats builds and compares bytes, makes deterministically dated ZIPs and records SHA-256/size for every executable/archive in `.paperdesk/releases/m14/manifest.json`. The output is private/ignored, not a public release. No user-specific config or actual forecasts are included. The archives contain the host editor and frame packer, read-only device feed, office and sky preview helpers, setup instructions, attribution data and Go runtime license. No firmware binary or flash operation.

Host verification commands:
```sh
go test -race -count=1 ./...
go vet ./...
go build ./...
node --test
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -c -o .paperdesk/paperdesk.test.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -c -o .paperdesk/paperdesk-internal.test.exe ./internal/paperdesk
```

Linux native tests and executable startup/shutdown are exercised locally. Windows executable and test-binary cross-compilation are not Windows test execution. A manual GitHub Actions OS matrix (`.github/workflows/host-ci.yml`, pinned official checkout/setup actions, exact Go/Node toolchains; no upload or deployment) is ready to run when owner authorizes a private runner or CI budget. Native Windows acceptance remains pending; no real display or browser click-through is claimed, and previously declined browser permission was not retried.

## M15 Virtual E1002 device lab

Open **Setup**, validate the selected page, then **Offer current page** in the Virtual E1002 lab. The offered frame is an independent 800×480 six-ink raster snapshot (content identity is SHA-256 of the quantized pixels). Advance the *virtual* clock by 5 minutes and then 30 seconds to see its first confirmed full refresh. Select another page, reopen Setup and offer that frame; the device lab retains its previous state for the life of the tab. Disconnect/reconnect Wi-Fi, press the virtual wake button to request a poll, simulate a stuck BUSY signal, recharge the illustrative battery, or deliberately reboot the virtual device. The device screen always shows the last confirmed frame (never an in-progress candidate).

Policy constants mirror the portable C++ core: 5-minute boot hold and completed-refresh spacing, exponential 1–15-minute retry, one in-flight immutable frame, duplicate suppression, latest validated pending content, no partial refresh, 180-second BUSY deadline and 24-hour maintenance. The 30-second nominal duration is an illustration, not a guaranteed panel duration. Virtual fetch is instantaneous at poll; no RF transport or real battery consumption is simulated. Charge is an intentionally arbitrary relative model, not mAh, expected battery life or a physical low-power claim. The wake control is a virtual user action, not a mapped or tested hardware GPIO button. Reboot is a simulation-only recovery and not guidance to reset a busy physical panel. The model has no ability to flash or command a device; no frames or simulator state are persisted or transmitted outside the local editor.

Deterministic JS tests exercise the cooldown edge, latest-frame coalescing, offline retry/reconnect, duplicate suppression, maintenance/no additional cache write, fault and modeled battery behavior. Firmware C++ host tests remain authoritative for actual firmware policy; the browser model is not a replacement for them. Browser click-through and hardware acceptance remain outstanding.

## M16 — Custom Widget Studio

**+ Widget studio** creates a custom 4-column × 2-row native composition. Up to eight nonoverlapping cards can be selected, dragged into free cells, resized/repositioned with keyboard-accessible numeric controls, and given editorial serif, modern sans or monospace text. Supported cards are editable text and personal metrics, an original geometric study, today's verified local forecast (Fahrenheit; never fabricated, with timestamp and stale/unknown label), and an explicitly added optional local agenda. Import forecasts/calendars through their respective pages as before; no live account or new network source is contacted. The initial Focus preset has **no calendar**, and the Minimal note preset is an alternative. Long content is wrapped/truncated to fit the native card; the saved text is preserved.

Use Duplicate page or export/import a bounded 8 KiB version-one layout JSON to reuse compositions. Layout files contain only widget definitions and typed text, not any cached weather/calendar values, but user-entered text may itself be private. Imported layout replacement requires confirmation. Workspace version 6 migrates version 5 without changing old scenes, themes, or rotation. Custom positions are validated independently by the Go server (bounds and overlap, card count, type, safe text, fixed typography). Theme Studio has a custom-composition specimen; real 800×480 palette-quantized previews are in `samples/m16/` (synthetic forecast only).

```sh
go run ./cmd/export-widget-samples
python3 tools/rasterize_samples.py samples/m16/*.svg
```

Native specs, migration/reopen and embedded handler tests plus JS composition validation; physical device and desktop/mobile browser interaction still unverified.

## M17 — Adaptive scenes

Under Page Rotation, enable **Adaptive scenes by time / daylight**. Set the timezone to the configured office profile or an explicit IANA zone (e.g. UTC). Pick a fallback page and up to eight ordered rules. Each rule chooses a page, selected weekdays and either a fixed local time window, sun above the apparent horizon, or sun below it; the first match wins. Fixed windows are half-open; overnight windows belong to the weekday on which they start. The same civil rule applies to both occurrences of a repeated DST hour. Daylight uses the existing NOAA approximate solar calculation at the explicitly configured office coordinates, including polar day/night, not cloud cover or exact observed sunrise. Unconfigured/invalid location skips daylight rules and uses the fallback when no fixed rule matches. With the office timezone selected and no office location, fallback is immediate. No new provider request is required.

**Test now** evaluates without changing the displayed page. Enable rotation preview to apply the latest candidate: the browser checks at most once a minute, keeps the currently selected page for at least the saved 5–1440-minute interval using monotonic time, and skips old missed changes rather than replaying them. A failed local evaluation holds the current preview. Manual preview selection resets the interval. Deleting a selected page removes its adaptive references and repairs fallback. Workspace v7 migrates v6 without modifying existing classic rotation. The existing physical firmware cooldown, maintenance and no-overlap policy remains independent. This is an editor preview scheduler, not an unattended publisher to the device feed.

Example schedule with generic 0°/0° test coordinates (not an owner's location) selected and rendered the actual morning custom composition at 08:00 UTC, daylight geometric edition at 12:00, and approximate astronomy at 22:00 on 2026-12-08. See `samples/m17/` and regenerate with:

```sh
go run ./cmd/export-adaptive-samples
python3 tools/rasterize_samples.py samples/m17/*.svg
```

Tests exercise first-match priority, overnight boundaries, DST repeated hour, polar daylight/dark, missing location, invalid rules and stored-document migration; the embedded app handler and monotonic cadence helper are tested offline. Native Windows runtime, browser click-through and physical device acceptance remain pending.

## M18 — Local photo curation

In a Photo gallery page, explicitly import local JPEG/PNG files (existing per-file validation: 8 MiB, dimensions ≤8192, 12 megapixels, bounded decode, up to 32 files). The ★ button marks a favorite. Filter all/favorites/albums and choose **Use collection in page rotation** to copy the available collection's ordered IDs into this page. Create an album from the current page selection, rename it, update its membership from the page, or remove album metadata without deleting original files. Up to 12 albums and 32 favorites/IDs per album are validated and saved with the private workspace (version 8 migration); missing files remain metadata references but are excluded when applying a collection. Photos never leave the local imports directory or become tracked samples. Original data may contain EXIF/GPS; keep it private. The generated previews decode pixels only and contain no source metadata.

**Smart crop** estimates focus from contrast gradients in a fixed 32×32 oriented sampling grid with mild center bias, clamping the crop to the image boundary. It is deterministic and local, not face recognition or ML; uniform images center-crop, and manual center/contain are always available. Error diffusion adds a Floyd–Steinberg option beside ordered and nearest-ink quantization. Each renderer emits a native exact-palette PNG; the original import is unchanged. The existing 5–1440-minute per-page photo rotation and firmware's separate refresh gate remain intact.

The synthetic lighthouse in `samples/m18/` intentionally places the subject off-center; compare `center-ordered.png`, `smart-ordered.png`, `smart-diffusion.png` and `full-fit.png`. Reproduce with `go run ./cmd/export-photo-curation-samples`. No personal photos were used. Tests cover bounded curation metadata, local save/reopen and embedded upload/render, deterministic focus/quantization and all supported fits; browser and hardware behavior remain unverified.

## M19 — Personal museum curator

The offline **Personal museum** now has six individually verified Open Access works, with daily UTC selection from all works or a saved Japanese prints, European painting, or American landscape collection. Pin any single artwork independently of the daily collection. The editor shows the selected work's actual title, artist, date, era, medium, a short original curatorial note, credit line and an explicit link to the official object page. The optional **Curator's card** puts the same context alongside the complete image at native 800×480; the classic small caption and uncaptioned views remain. All six-ink art pixels are untouched by browser/editor themes, with only the chrome recolored. Workspace v9 preserves old museum selections, captions, and all other pages. New museum pages expose curator mode by default; existing pages opt in.

The local images and context plates are bundled and their source identities checked; no museum request is made at application runtime. The daily selector will skip an unverified primary to a verified alternate within the chosen collection, visibly marking the alternate as an **OFFLINE CACHE FALLBACK** and showing its actual details. A fixed selection is never silently substituted; when no verified artwork is available, show an explicit no-art fallback rather than inventing art or making a network request.

### Additional per-work source verification (2026-12-08)

The official [Met Open Access policy](https://www.metmuseum.org/hubs/open-access) provides CC0 redistribution for individually identified public-domain images and their basic records. The three M19 additions were each checked for the official object page, matching Collection API ID, true `isPublicDomain` flag, official image URL, bounded JPEG size/dimensions, and the SHA-256 of the exact downloaded source. Two Monet records considered for inclusion lacked the API public-domain flag and image; they were **excluded**, not substituted. Context text is freshly written from the cited object information and visual observations.

| Artist / work | Official record | Cached source SHA-256 |
|---|---|---|
| Johannes Vermeer, *Young Woman with a Water Pitcher*, ca. 1662 | [Object 437881](https://www.metmuseum.org/art/collection/search/437881) · [API](https://collectionapi.metmuseum.org/public/collection/v1/objects/437881) | `13120aa067755f1f50d2b900417807ef9da3f8b2b63a1bbea428fe3f2d8d00a9` |
| Thomas Cole, *The Oxbow*, 1836 | [Object 10497](https://www.metmuseum.org/art/collection/search/10497) · [API](https://collectionapi.metmuseum.org/public/collection/v1/objects/10497) | `917a5ac37897c7d10bbe2116cc1ababa7f6cff94e1a85eec4f4f243a2aa1fc06` |
| Pieter Bruegel the Elder, *The Harvesters*, 1565 | [Object 435809](https://www.metmuseum.org/art/collection/search/435809) · [API](https://collectionapi.metmuseum.org/public/collection/v1/objects/435809) | `98dc6d6e23c008b23056108d04d9143b8c7f73fe6fa2a940fd09663290135e25` |

Original three work attributions remain in M10. Each preserved JSON contains its artwork credit and actual official image URL. All six records are included in the portable release licenses. Actual native cards are in `samples/m19/`.

```sh
go run ./cmd/export-museum-samples -captions -out internal/paperdesk/museum_assets
go run ./cmd/export-museum-samples -context-plates -out internal/paperdesk/museum_assets
python3 tools/rasterize_samples.py internal/paperdesk/museum_assets/*-caption.svg internal/paperdesk/museum_assets/*-context.svg internal/paperdesk/museum_assets/museum-fallback.svg
go run ./cmd/export-museum-samples -curator -out samples/m19
```

### M15–M19 portable host update

From the clean M19 commit: `python3 tools/build_host_release.py --milestone m19 --verify`. This produces two reproducibility-checked host archives and receipt at `.paperdesk/releases/m19/`, independent of the previous M14 outputs. No archive contains actual owner configuration, photos, contact information, calendar files or provider cache. Linux native startup and Windows cross-compilation are distinct; native Windows runner, browser interaction and real display tests remain outstanding. No firmware changes are necessary for these host-only features; the portable firmware host simulation is the source of verified cooldown, cache and refresh behavior.

## Weather in Woodblock — optional museum collection

In **Personal museum**, select **Daily selection (UTC)** and **Weather in Woodblock**. The existing six-work default rotation and original Japanese-print collection are unchanged. The five-print thematic collection reuses the existing Ejiri image and has four additional individually verified Met Open Access images. Any of the ten bundled works may also be pinned individually. The renderer uses the same bounded, digest-verified gallery source and caption/curator compositor; no new runtime network call or separate image cache is required.

| Theme | Work | Official object / API |
|---|---|---|
| Clear | Hokusai, *South Wind, Clear Sky* (Red Fuji) | [55736](https://www.metmuseum.org/art/collection/search/55736) · [API](https://collectionapi.metmuseum.org/public/collection/v1/objects/55736) |
| Wind | Hokusai, *Ejiri in Suruga Province* (existing local asset) | [56988](https://www.metmuseum.org/art/collection/search/56988) · [API](https://collectionapi.metmuseum.org/public/collection/v1/objects/56988) |
| Rain | Hiroshige, *Sudden Shower in Shōno* | [36967](https://www.metmuseum.org/art/collection/search/36967) · [API](https://collectionapi.metmuseum.org/public/collection/v1/objects/36967) |
| Snow | Hiroshige, *A Snowy Evening at Kanbara Station* | [36937](https://www.metmuseum.org/art/collection/search/36937) · [API](https://collectionapi.metmuseum.org/public/collection/v1/objects/36937) |
| Twilight | Hiroshige, *Twilight Moon at Ryōgoku Bridge* | [45294](https://www.metmuseum.org/art/collection/search/45294) · [API](https://collectionapi.metmuseum.org/public/collection/v1/objects/45294) |

**Source receipt (2026-12-08).** The four new API records declared `isPublicDomain: true`, with matching object IDs and official Met image URLs. The [Met Open Access policy](https://www.metmuseum.org/hubs/open-access) makes these specifically identified public-domain images available under CC0. JPEGs and per-object metadata retain their official credits, source URLs, accession numbers and SHA-256; the new images were verified to be distinct from all previously cached images. The Twilight Moon record lacks an object-specific date; its official Edo period is shown instead of inventing a date. All ten source records are included in subsequent portable package licenses.

| Object | Cached JPEG SHA-256 |
|---|---|
| 55736 | `925c55c9cfa69b5bd5ca7c38ad031805cc143129d1e5096f40b3aca771a86981` |
| 36967 | `b01fb0509a37bf4469e2a8c4a0d8110273b8ea14c796fee59ebbe9dd1d7b8a0b` |
| 36937 | `9d1e4facf00c154de1531d3678dbcbac7ce3cb40c7766bf25ab7816e0e0ee48f` |
| 45294 | `1a89135d000e69b31fdda2aaf99e611055c6a94b41b0b4bfee4d34f9c3f3024d` |

**Selection policy.** The host uses only the already verified fresh, nonsynthetic weather cache for the current civil date. Optional manual daily forecast field `theme` is one of `clear`, `wind`, `rain`, `snow`, or omitted. The existing NWS parser derives this thematic hint from explicit short-forecast words; day/night hints choose snow, rain, wind, then clear in that order. Ambiguous phrases may remain unknown, and neither precipitation probability nor temperatures are used to invent rain/snow. This is an artistic selection based on a daily forecast, not a claim about current observed weather. For a clear forecast at a matching explicitly configured office location and timezone, approximate evening solar geometry within 45 minutes of sunset selects Twilight Moon. If the weather is missing, stale, synthetic, failed, or has no explicit theme, the normal five-work daily UTC rotation applies. A pinned selection does not depend on weather. A cache fault still uses the existing visibly labeled verified alternative/no-art fallback.

The actual local render-content API and museum details route share the same candidate selection, including physical theme rendering. The browser checks the selected artwork while the collection is active once a minute and refreshes the *editor preview* only when visual identity changes (normal daily rollover also applies); actual device timing remains the independent full-refresh gate. There is no new automatic device publishing or clock widget. No fresh provider data was requested to test the feature; test weather snapshots are temporary fixtures only.

Native contact sheet: [Weather in Woodblock](../samples/woodblock/contact-sheet.png). Reproduce the optional sample with:

```sh
go run ./cmd/export-woodblock-samples -plate
python3 tools/rasterize_samples.py samples/woodblock/contact-sheet-plate.svg
go run ./cmd/export-woodblock-samples
```

Focused Go tests (including embedded editor entry point, fresh/stale selection, native renderer, NWS classification, source and palette validation) and JavaScript tests cover the new behavior. Browser click-through, native Windows runtime, broader race tests and rebuilt portable archives are deferred; existing M19 packages retain their exact previous commit and checksums. No firmware changes or physical device work.

## Brand-free display and optional chrome

The desktop configuration tool keeps its PaperDesk branding. Generated display frames do not: product name, logo, hardware badge, dimensions, palette-count and other renderer diagnostic labels are removed. Per-page **Show header** and **Show footer** in Page Details independently enable neutral decorative headings, captions or rules; both are off for fresh pages and existing migrated pages without explicit settings. The preview updates using the normal native render route and Save persists both choices (workspace v10). Neither toggle hides meaningful weather issue times, uncertainty, synthetic/stale status, observation dates, source credits or unavailable/error states. Museum attribution and its caption/curator-card options remain independent. Photographs use the original full-frame renderer when both controls are off; optional mat rules surround rather than overlay the artwork. Themed photo/museum art colors are not changed.

The no-art museum fallback has neutral status text. The firmware does not generate branded idle/error artwork; it retains its existing last-good/untouched-panel behavior, with diagnostic strings confined to serial logs. Existing user-exported files and historical portable releases are not rewritten automatically; use a new export when replacing a cached display frame. User-supplied titles, text and photographs are preserved rather than censored.

All tracked sample and museum plates were regenerated from the native exporters; the four [header/footer specimens](../samples/display-chrome/) illustrate all settings with the same underlying artwork:

```sh
go run ./cmd/export-display-chrome
```

The updated [Woodblock contact sheet](../samples/woodblock/contact-sheet.png) and display orientation chart also omit branding and dimension/palette diagnostic labels. The old firmware evidence is historical; its former chart hashes are preserved in the verification receipt. Lightweight regression coverage checks all SVG render kinds (including themed outputs), four independent toggle states, museum/photo mat region invariance, preserved essential status/attribution, workspace save/reopen and the real embedded editor/render-content handler. All 64 tracked SVG frame/plate sources were checked for visible label regressions and all 87 native PNGs for exact size and supported inks. Browser click-through, full race suite, new portable builds, and physical device verification remain deferred.

## Seasonal Art — curated historical artworks

Add **+ Seasonal art** for a daily selection of verified public-domain art.
The four curated collections are independent of the personal museum and
weather woodblock rotations. Choose Auto or explicitly choose Winter,
Spring, Summer or Autumn. Auto follows the local civil date of the saved
office location, using meteorological seasons (December–February is northern
winter; seasons are reversed in the southern hemisphere). With a tropical
latitude (within 10° of the equator), missing or invalid location, Auto
selects from a mixed-season collection instead of guessing a season.
Without a valid office location the daily date is UTC. No network call is
made by this renderer. The full original composition is retained, with
optional six-ink mat/frame, caption, and independently optional header/footer.
The artwork remains unbranded; the editor includes artist, date, institution,
credit, rights and the museum record link.

The nine curated works include six newly bundled Met Open Access records,
and three reused works: *Snowy Evening at Kanbara*, *Wheat Field with
Cypresses*, and *The Harvesters*. New records were checked on 2026-12-08
against the official Met API (isPublicDomain=true and a downloadable image)
and the following source pages. The embedded metadata contains the full
title, attribution, credit, source URLs and JPEG SHA-256.

| Season / artwork | Artist | Primary record | Source JPEG SHA-256 |
|---|---|---|---|
| Winter · Evening Snow on Mount Hira | Utagawa Hiroshige | [Met 56897](https://www.metmuseum.org/art/collection/search/56897) | `bf6707a4a7809c841b177573196951c270a3d3635c338671006de60669d173ad` |
| Winter · Zojoji Temple at Shiba in Snow | Utagawa Hiroshige | [Met 56184](https://www.metmuseum.org/art/collection/search/56184) | `4933e09fed7b8cf4d137f5645aef663c5d4d2cd6b5d87d2a3ce29a3acc85e902` |
| Spring · Cherry Blossoms at Arashiyama, from the series Famous Places of Kyōto | Utagawa Hiroshige | [Met 36515](https://www.metmuseum.org/art/collection/search/36515) | `a6dd10e815317d424af6782b372d6b62b947fc5924a6cf5b8fc62696a9d254fe` |
| Spring · Cherry Blossoms at Yoshino (Yoshino), from the series Snow, Moon, and Flowers (Setsugekka) | Katsushika Hokusai | [Met 55402](https://www.metmuseum.org/art/collection/search/55402) | `83624460554058f52ceef2481b3d2eeb51a0a7cd8eb1c1abe73f6b5967181c03` |
| Autumn · Autumn Landscape, Sugar Loaf Mountain, Orange County, New York | Jasper Francis Cropsey | [Met 10578](https://www.metmuseum.org/art/collection/search/10578) | `a6f722bb0b5c7e1fd75256803eda69b226f14c0f39cb2cb00001cdf00df803e0` |
| Autumn · Autumn Full Moon at Ishiyama Temple (Ishiyama shūgetsu), from the series Eight Views of Ōmi Province (Ōmi hakkei) | Utagawa Hiroshige | [Met 57055](https://www.metmuseum.org/art/collection/search/57055) | `945756b9ae01086e8622fc1bd63b3ab11f254e1ba96f55c66835b53e77dc66e4` |


See [native examples for all four seasons](../samples/seasonal/) (fixed illustrative
dates, not a claim about current local conditions). Regenerate with
`go run ./cmd/export-seasonal-samples`.

Workspace v14 migrates all prior Living Landscapes pages to Seasonal Art,
preserving IDs and rotation/adaptive references, custom titles, themes,
mat/border inks, dimensions, and optional header/footer choices. The old
default title is renamed; cover is changed to contain to protect the original
artworks. The original separate Daily Art and Ambient Art pages are unchanged.

## Natural History collection

Choose **Natural history · six works** in the museum's Daily selection, or narrow it to Botanical illustrations, Audubon birds, or Historical star plates. All six can be pinned individually; existing default and Woodblock rotations are unchanged. The local renderer verifies every original digest and composes a full, brand-free six-ink work with optional curator/caption and independent header/footer settings. No runtime network or new service. Workspace v12 recognizes the new collection values without changing saved pages.

| Work / artist | Official primary record | Source JPEG SHA-256 |
|---|---|---|
| *Empress Josephine (Frankfort Rose)* / Pierre Joseph Redouté | [The Met 762055](https://www.metmuseum.org/art/collection/search/762055) | `2249c63aeb7c35f868657f403035914f6b10efb4abc735d22d2d65d0b2dce609` |
| *Erica Fulgida* / Pierre Joseph Redouté | [The Met 697702](https://www.metmuseum.org/art/collection/search/697702) | `8233f3cad1f388d27f62299c0f04bac24a9a2efc1d43901f96a3ae5b0f31098f` |
| *Eastern Whip-poor-will* / after John James Audubon, etched/aquatinted by Robert Havell Jr. | [The Met 918304](https://www.metmuseum.org/art/collection/search/918304) | `7f7dc4c60c1e79488a7f90318bfb970ef15845af14fdf64382f49a5145d85ea9` |
| *Eastern Phoebe* / after Audubon, etched/aquatinted by Havell | [The Met 918310](https://www.metmuseum.org/art/collection/search/918310) | `cb7b365922d0911b9c9d1b980886f6a082487886445872d4c31e778f8e67d157` |
| *Ursa Major* / Sidney Hall, 1825 | [Library of Congress 2002695502](https://www.loc.gov/item/2002695502/) | `b4ebde4d58f29077f4412456d72565dc3d8d8f24be27db41136bf9d0c07b0715` |
| *Leo Major and Leo Minor* / Sidney Hall, 1825 | [Library of Congress 2011645257](https://www.loc.gov/item/2011645257/) | `374fe515e26ac6d4fae24bc2c5e7f2499d4a24294a9c4a06afcf91f6e2958c82` |

**Primary-source verification, 2026-12-08:** each Met Collection API record had a matching object ID, true public-domain flag and official JPEG. Their source records include original credits and artist/engraver role; [Met Open Access](https://www.metmuseum.org/policies/image-resources) makes specifically marked objects available under CC0. The Iris Suziana candidate lacked the flag and image, so was excluded. Both [Urania's Mirror](https://www.loc.gov/pictures/item/2013645050/) cards were published in 1825; their individual LOC item records explicitly report no known restrictions on U.S. publication (other countries' law may differ). The U.S. public-domain basis is their historical publication; the LOC rights advisory is preserved separately and is **not** asserted to be CC0. Other candidate cards without a retrievable image were not included. The on-panel credit distinguishes the institutions. The historical star cards are decorative historical artifacts, not real astronomy data.

The original bounded JPEG bytes and their source/rights records remain unchanged. For the two LOC scans only, explicit source display rectangles [128,108,936,673] and [15,36,700,1012] encompass the complete printed cards and exclude modern digitization backing/calibration strips; no printed attribution or celestial detail is removed. This is in-memory cropping of the verified originals, not additional cached artwork. All sixteen artwork records accompany subsequent host releases.

[Actual six natural-history curator previews](../samples/natural-history/). Reproduce the native plates and final samples with:

```sh
go run ./cmd/export-museum-samples -natural -captions -out internal/paperdesk/museum_assets
go run ./cmd/export-museum-samples -natural -context-plates -out internal/paperdesk/museum_assets
python3 tools/rasterize_samples.py internal/paperdesk/museum_assets/{frankfort-rose,erica-fulgida,whip-poor-will,eastern-phoebe,ursa-major,leo-major}-{caption,context}.svg
go run ./cmd/export-museum-samples -natural -curator -out samples/natural-history
```

### Gallery Designer and weekly visual planning

Each art page (Seasonal Art, Daily Art, Ambient Art, Museum, and imported
photos) can optionally override its native surround. In **Page Details → Gallery
designer**, enable a custom mat, choose 0–64 px and a 0/2/6 px rule, and select
the surround and border directly from the six hardware inks. Full screen removes
optional headings, rules, captions and curator context; museum art retains its
complete composition and can letterbox to preserve aspect ratio. Photos use the
existing photo fit/dithering settings (full-screen cover can crop), and
procedural art can retain its composition or fill the frame. The synthetic
postcard placeholder keeps its original composition until a photo is imported.
Artwork is never recolored by theme roles. Header and footer remain independent
opt-in settings. Workspace v13 adds an optional art-frame record; existing
unframed pages retain their layout.

**Week preview** builds a seven-day visual schedule with a start date, timezone,
starting scene and one to three distinct sample times each day. It uses the
draft page order and adaptive rules, simulates the selected cadence from the
first valid civil instant, labels DST folds (first occurrence) and unavailable
civil minutes, and shows when a candidate must wait for the current page's
minimum hold. An unknown office timezone uses labeled UTC fallback; adaptive
daylight selection itself still follows its normal missing-location fallback.
A paused rotation can be explored hypothetically. Only up to eight current
representative frames are rendered locally, once per unique scene; these
thumbnails neither fetch forecasts nor predict future art, sky, weather or
physical refresh times. The board is an editor-only tool.

Reproducible native samples (fixed synthetic dates, no private settings):
[full Red Fuji](../samples/gallery-designer/red-fuji-full.png),
[framed Ursa Major](../samples/gallery-designer/ursa-major-framed.png),
[matted rose curator view](../samples/gallery-designer/rose-curator-mat.png),
[full seasonal artwork](../samples/gallery-designer/seasonal-full.png),
[framed seasonal artwork](../samples/gallery-designer/seasonal-framed.png),
and [weekly visual specimen](../samples/gallery-designer/week-board.png) (desktop
planner illustration based on the real plan; not a panel scene).
Offline reproduction: `go run ./cmd/export-gallery-design-samples`,
`python3 tools/gallery_week_specimen.py`. The two optional sample scripts use the
existing local sample-rendering environment, not a new host runtime dependency.
Browser interaction and physical E1002 behavior have not been accepted; API and
offline tests exercise the same native renderers and week planner.

## M24 — Full-viewport Gallery Studio

The editor uses a persistent scene playlist, a large native 5:3 canvas, and a
contextual inspector with Appearance, Content and Schedule tabs. The desktop
layout uses the available viewport without a fixed page-width cap (designed
for 1920×1080 and 1440×900); on narrower screens the scene strip scrolls
horizontally and the canvas comes before the inspector. The top bar retains
Save workspace, an explicit saving/unsaved/saved/error status, Theme Studio,
editor appearance, and Device Lab. The presentation view (**Present**) is an
in-browser modal occupying the viewport; it uses the current verified native
frame with no additional rendering request, respects the original aspect
ratio, and closes with Escape or Exit preview. It is not a hardware mode.

The inspector exposes only relevant scene controls, and shared office
location is a secondary disclosure. Use Left/Right, Home/End within the
inspector tabs, arrow navigation in the scene list, and Ctrl/Command+S to
save. Browser-only light/dark preferences are independent of the six-ink
display theme. Existing workspaces and render contracts are unchanged
(v14). Week plan and Device Lab are independently revealable below the
canvas.

Offline checks use the embedded entry point, verify all existing control IDs
are present, test inspector tab/keyboard logic, and exercise actual PNG
render and workspace save routes. The CSS intentionally targets desktop,
tablet and narrow screens, but computed geometry, screenshots, visual
interaction, and physical display behavior require browser/device acceptance;
they are not established by static tests. No running workspace is restarted
or edited during release verification.

## M25 — Day/night display palettes

Every scene type accepts the existing six-ink presets and validated custom
palettes. Choose the scene palette or inherit the workspace base palette in
**Appearance**. Gallery, Seasonal Art and Museum scenes preserve original
source colors and content; alternate themes change only the surrounding
mat, frame, captions and other chrome. The same applies to procedural
artwork and sky-map geometry. The optional **Follow display theme for mat
and frame inks** uses the theme's background and text roles; a deliberately
custom mat can remain fixed. A full-bleed image with no visible surround
or caption may understandably look identical under both palettes.

Enable **Switch at local sunset / sunrise** and choose separate day and
night palettes. Turning it off keeps the chosen palettes for later use. The automatic workspace cycle applies to inherited scenes;
an explicit per-scene theme remains an override. The local host selects
the palette using the saved office coordinates and timezone, the current
civil date, and the same approximate NOAA solar-elevation calculation used
by adaptive scenes. The status shows local modeled sunrise and sunset.
No extra provider, account, web request per render or wall-clock display
is required. With no valid location, the configured day palette is the
explicit fallback; polar daylight retains day, polar night retains night,
and one-crossing days follow modeled elevation. DST offsets apply to the
local civil day, not the physical UTC calculation. Terrain and very short
grazing events are not measured; times are approximate.

**Live · current phase**, **Day preview** and **Night preview** let you
inspect the palette immediately. The forced preview is browser-only,
not stored in the workspace. The live editor checks local status at
one-minute intervals and rerenders only on an effective palette change.
It neither automatically publishes a frame nor bypasses device full-refresh
spacing, busy handling, maintenance or cache rules.

Workspace v15 adds an optional theme schedule (off by default) and
theme-following art-frame ink preference. Previous base/page palettes,
scene IDs, schedule, explicit custom mats, and header/footer settings remain.
Only uncustomized zero-width white/black surrounds migrate to theme-following
inks; new frames start with theme-following enabled. Browser light/dark
appearance is a separate preference.

Offline native comparisons (fixed synthetic date/data):
[weather day](../samples/theme-cycle/weather-day.png) /
[weather night](../samples/theme-cycle/weather-night.png),
[seasonal day](../samples/theme-cycle/seasonal-day.png) /
[seasonal night](../samples/theme-cycle/seasonal-night.png),
[museum night](../samples/theme-cycle/museum-night.png),
and [all light and dark examples](../samples/theme-cycle/).
Use `go run ./cmd/export-theme-cycle-samples` and
`python3 tools/rasterize_samples.py samples/theme-cycle/*.svg`
to regenerate using the existing optional local rasterizer. These are native
frames, not editor screenshots. No real location, photos, account details,
device behavior or future weather readings are represented.


### Focused correctness audit follow-up

The source-audit host corrections enforce exact full-precision PNG palette and
opacity checks before PDK1 packing; the browser quantizer accepts only the
canonical ordered six RGB inks. Photo minification integrates the source
footprint before dithering rather than taking a single center bilinear sample;
transparent pixels blend with the selected mat (fully transparent pixels match
the mat exactly). Original images and opaque source colors remain unchanged
when only the matte changes.

Regression-first verification demonstrated malformed ICS replacement of the
last-good subscription, skipped/midnight civil date errors, ambiguous fold
selection, folded UTF-8 rejection and lossless persistence, 16-bit near-ink and near-opaque frame
acceptance, alpha/mat mismatch and minification aliasing. Focused single-package
Go tests (`-p 1`, no race) and quantizer JS tests passed after correction,
including the related existing calendar, subscription, photo, theme, frame
and content-route regressions. Historical preview PNGs and portable packages
predate the renderer corrections. Re-render/repackage and firmware recovery
validation require the separately scheduled heavy verification slot; a source
review alone does not establish physical LittleFS durability.
