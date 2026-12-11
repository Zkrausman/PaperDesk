# PaperDesk

**A local-first editor and e-paper frame emulator for the Seeed reTerminal E1002.** PaperDesk builds six-ink 800×480 page previews, manages a local workspace, and exports artwork for a future device refresh.

**Status: Alpha.** Host and simulator checks are available; physical E1002 acceptance is still pending. A simulator or rendered preview does not prove panel wiring, firmware behavior, Wi-Fi, or pigment fidelity.

**License:** [MIT](LICENSE) for project code. Bundled data, artwork, fonts, and brand assets have separate terms; see [assets and licensing](docs/assets-and-licensing.md).

<img src="web/paperdesk-brand.png" alt="Gold folded-paper diamond mark for PaperDesk" width="240" align="right">

## Run locally

Requires Go 1.24 or newer. From the repository root:

```sh
go run .
```

Open [http://127.0.0.1:8080](http://127.0.0.1:8080). PaperDesk listens on loopback by default. Stop with Ctrl+C. The editor and its standard Go runtime need no account or Node package installation.

## What PaperDesk does

- Edit local pages, arrange widgets, preview manual rotation, and export six-ink PNG frames.
- Use optional local photos and explicitly selected calendar files; the app does not read a live calendar or account.
- Enable supported weather or astronomy sources explicitly; see the [product guide](docs/product-guide.md) and [host setup](docs/host-setup.md) for source and privacy details.
- Explore a virtual device lab and local firmware workflow without treating simulation as physical-device acceptance.

```mermaid
flowchart LR
  A[Local workspace and selected files] --> B[PaperDesk loopback host]
  B --> C[800 x 480 six-ink preview]
  C --> D[Local PNG or frame feed]
  E[Explicit optional public data sources] --> B
```

The classic editor is the supported default. The optional Next Studio migration remains isolated until its documented parity gates are accepted.

## Privacy and operating boundaries

Workspace data, imported calendars, photos, local coordinates, and service settings belong in a private local profile. Keep them out of source control and shared folders. Optional public data requests use only the routes and minimum information described in the product guide. The browser editor does not upload a workspace to a hosted service. Physical refresh belongs to the separate firmware path and has not passed device acceptance.

## Development checks

```sh
go test ./...
node web/quantize.test.mjs
node web/rotation.test.mjs
node web/calendar-status.test.mjs
```

## Documentation

Use the [documentation index](docs/README.md) to find the product guide, architecture, host setup, test matrix, migration status, and firmware checklists. See [contribution guidance](CONTRIBUTING.md) before changing product behavior.
