# PaperDesk

PaperDesk is a local-first browser editor and e-paper frame emulator for the Seeed reTerminal E1002. M1 includes two editable sample pages, synthetic agenda/calendar content, a vector-art gallery, an 800×480 six-ink renderer, a manual page-rotation preview, PNG export, and a setup simulator. It makes no cloud requests and M2 adds persistent workspaces, page creation and ordering, configurable layout templates, draggable widget placement, and an opt-in scheduled preview.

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
```

The app listens on loopback by default. `go run . -addr 127.0.0.1:8081` selects a different local port. The fixed frame is 800×480; renderer requests are limited to 64 KiB, page titles to 48 characters, and the editor accepts only the six device ink colors.

## What the emulator does

- The SVG frame is generated locally, then PNG export rasterizes it to exactly 800×480 and maps every output pixel to one of six palette colors. The palette values are preview inks; physical pigment calibration still needs hardware.
- The agenda, calendar, and postcard art are synthetic examples. No calendar, photo library, or account data is read.
- `Next page` advances the rotation manually. Enable rotation preview to advance automatically in the open browser, using elapsed monotonic time. It starts from the selected page and skips missed slots; manual selection resets the interval. A five-minute minimum and 24-hour maximum apply. There is no clock widget, background server scheduler or device timer.
- The setup simulator validates a local profile and scene, then explicitly skips USB communication and firmware flashing. There is no physical device connection in M1.
- The refresh model is full-screen only. A single refresh runs at a time; requests received while it is busy coalesce to one latest-frame request. The physical refresh code is not implemented or exercised yet.

## M2 workspace and editor

- Add or remove up to eight dashboard/gallery pages. The page list is the rotation order; move the selected page earlier or later. Keep at least one page.
- The original M1 layout preserves its fixed widget positions. Feature left, Feature right and Equal columns assign visible widgets to non-overlapping positions. Drag the widget slots or use their move buttons to change order; focus and side slots adapt card content for readability. Galleries retain the full-page postcard template.
- Click **Save** to write the current document. Unsaved edits stay in memory, and leaving with unsaved changes prompts a browser confirmation. Rotation enablement, interval, ordering, titles, colors and placement persist on save.
- Local workspace path defaults to `.paperdesk/workspace.json` (ignored by Git). To choose another file: `go run . -workspace /path/to/workspace.json`. Run one server per workspace file. The document has a version and revision; obsolete version 1 documents migrate to version 2 on load, preserving original layouts and defaulting timed rotation to disabled. Invalid or unknown versions fail startup without overwriting the file. Existing valid files are replaced atomically using a same-directory temporary file, file sync, rename and directory sync. Stale browser saves in the same server instance return a conflict rather than overwriting a newer edit; reload before saving again. No account, network services, or imported personal data are required.
- Setup opens the simulator against the active editable scene, including unsaved local templates. Flashing remains skipped.

## E1002 notes

Seeed documents the E1002 as an ESP32-S3 with 8 MB PSRAM, 32 MB flash, and an 800×480 E Ink Spectra 6 display. The official material does not consistently give a 15–20 second full-refresh time: its current product page says approximately 25–30 seconds, while its Arduino cookbook describes 15–45 seconds depending on model and color mode and warns that a cold first refresh can take up to a couple of minutes. PaperDesk models a 30-second nominal full refresh and serializes frames; it does not claim that browser simulation measures panel behavior.

Useful official references:

- [Seeed reTerminal E1002 getting started](https://wiki.seeedstudio.com/getting_started_with_reterminal_e1002/)
- [Seeed reTerminal E1002 product page and refresh note](https://www.seeedstudio.com/reTerminal-E1002-p-6533.html)
- [Seeed Arduino cookbook: E1002 palette, memory, and refresh behavior](https://wiki.seeedstudio.com/reterminal_e10xx_with_arduino_peripherals/)
- [Seeed Arduino cookbook: display setup and board profile](https://wiki.seeedstudio.com/reterminal_e10xx_with_arduino/)

## Roadmap

- **M2 — editor and rotation (implemented; browser acceptance pending):** template-based slot placement, local persistence, page ordering, and an opt-in timed browser preview.
- **M3 — local gallery and calendar:** local photo import with explicit image-size limits; read-only calendar import/sync only after Zack explicitly authorizes a live account connection.
- **M4 — firmware:** build and host-simulate ESP32-S3 firmware around a full-frame display adapter, cached frames, offline/retry behavior, serialized refreshes, and a physical acceptance checklist. No hardware flashing or device access is part of M1.

The current firmware interface plan is to keep the browser frame contract fixed at 800×480 and six colors, then implement a separate ESP32-S3 adapter using Seeed's documented Seeed_GFX E1002 profile (`BOARD_SCREEN_COMBO 521`, UC8179C) with OPI PSRAM enabled. M4 must verify the exact transfer and full-refresh behavior against the Seeed sample and on the device before treating it as production-ready.

To save the exact vector preview frames emitted by the renderer:

```sh
go run ./cmd/export-samples
```

This creates `samples/agenda.svg` and `samples/gallery.svg` and refuses to overwrite existing files. The browser's Download PNG action produces quantized 800×480 PNGs from the same frame renderer.

## M2 sample frames

[Feature right](samples/m2/mirror-dashboard.png), [gallery feature](samples/m2/gallery-feature.png), [equal columns](samples/m2/three-column.png), and [postcard gallery](samples/m2/gallery.png) are real 800×480 six-ink PNGs rendered offline. Each has a matching SVG. To reproduce the M2 SVGs and optional PNGs:

```sh
go run ./cmd/export-samples -m2 -out samples/m2
python3 tools/rasterize_samples.py samples/m2/*.svg
```

The optional sample script uses Linux librsvg/cairo, Pillow and Node already installed locally; these are not app dependencies. It calls the same JavaScript quantizer as browser export. It refuses to overwrite changed samples. Offline font rendering can differ from browser rendering.

Desktop/mobile browser clicks, drag-and-drop, the timed browser integration and browser PNG download remain unverified: local browser origin permission was declined in M1, and no workaround or retry was attempted. Offline tests exercise production embedded routes, document migration, persistence, revision conflicts, geometry, rotation and quantization.
