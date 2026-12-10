# PaperDesk product guide

PaperDesk is an alpha, local-first editor and six-ink frame emulator for the Seeed reTerminal E1002. The [root README](../README.md) has the quickstart. This guide explains the main workflows and their boundaries.

## Contents

- [Editor and workspace](#editor-and-workspace)
- [Pages and artwork](#pages-and-artwork)
- [Photos, calendars, and optional data](#photos-calendars-and-optional-data)
- [Device lab and firmware](#device-lab-and-firmware)
- [Privacy and operating limits](#privacy-and-operating-limits)

## Editor and workspace

The classic browser editor is the supported default. The optional Next Studio route is a separate migration preview; see the [migration status](modern-ui-migration.md).

Run `go run .` from the repository root and open `http://127.0.0.1:8080`. The server listens on loopback by default and has no sign-in. Keep it local; it is not designed for an untrusted network.

PaperDesk saves workspace settings and imported content in the current user's local configuration area. Photos and calendar files are imported only when selected. A workspace can also be pointed at an explicit local path. PaperDesk does not automatically upload or sync it to a hosted account.

## Pages and artwork

The editor creates and arranges pages, previews themes and manual schedules, and renders 800×480 PNG frames using the device's six preview inks. The virtual E1002 lab can model setup, connectivity, refresh timing, and last-good-frame behavior for local development. A simulated device is not a connected E1002.

Curated museum and seasonal artwork is bundled locally with per-object source records. Rendering uses those local files and makes no museum request. The astronomical museum collection contains decorative globe images; it is not a live star chart. See [assets and licensing](assets-and-licensing.md) for reuse terms and provenance.

## Photos, calendars, and optional data

- **Photos:** select JPEG or PNG files from the local machine, then arrange and fit them for six-ink rendering. Original imports remain local.
- **Calendars:** import an ICS file or explicitly select one local file for read-only refresh. PaperDesk does not connect to a calendar account.
- **Weather and astronomy:** these features are optional. Configure a supported source and location in the editor to request its documented public data. Bundled astronomy catalogs and rendering remain available locally.

Optional provider behavior, cache age, and data fields are described in [host setup](host-setup.md). No provider request is needed to open or render a workspace.

## Device lab and firmware

The host preview, frame packer, read-only feed, and simulator support development without a physical display. Firmware is a separate ESP32 program. The [firmware guide](../firmware/README.md) explains its build and feed workflow; the [first power-on checklist](../firmware/first-power-on.md) separates host/simulator evidence from checks that require a supervised E1002.

A rendered PNG, host test, target compile, or simulator result does not prove Wi-Fi behavior, panel wiring, pigment color, BUSY timing, flash durability, or refresh lifetime on a physical device. Physical acceptance remains pending.

## Privacy and operating limits

PaperDesk is a local alpha with no authentication. Keep the editor on loopback and keep workspaces, imported files, coordinates, provider settings, and credentials out of source control and shared folders. Public data requests occur only for explicitly enabled sources; local rendering does not fetch artwork or workspace data.

See the [documentation index](README.md) for host instructions, architecture, acceptance areas, migration status, and firmware references.
