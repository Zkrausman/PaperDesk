# Assets and licensing

## Project code

Original PaperDesk project source code is offered under the [MIT License](../LICENSE). Documentation, examples, bundled material, and PaperDesk names or brand artwork are outside that code license unless a separate notice says otherwise. Check the notices below before reusing a bundled asset.

## Bundled material

| Material | Terms and provenance |
|---|---|
| Astronomy star catalog and charts | Derived HYG catalog and rendered sky charts are under [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/). Source, selection, digest, and attribution are recorded in [`internal/paperdesk/sky_assets/ATTRIBUTION.md`](../internal/paperdesk/sky_assets/ATTRIBUTION.md); the original notice is [`HYG-LICENSE.txt`](../internal/paperdesk/sky_assets/HYG-LICENSE.txt). |
| Constellation boundary/name tables | Preserved Astropy BSD-3-Clause notice and exact data provenance are in [`ATTRIBUTION.md`](../internal/paperdesk/sky_assets/ATTRIBUTION.md) and [`ASTROPY-LICENSE.txt`](../internal/paperdesk/sky_assets/ASTROPY-LICENSE.txt). The project bundles data, not Astropy code. |
| Met Open Access museum images | The two celestial globes and other bundled Met objects are marked public domain by The Met. The Met says its Open Access public-domain images and basic data are available under CC0. Each image's exact object identity, source URL, API record, and SHA-256 are kept in the matching JSON file under [`internal/paperdesk/museum_assets/`](../internal/paperdesk/museum_assets/). See [The Met Open Access](https://www.metmuseum.org/hubs/open-access). |
| Inter, JetBrains Mono, Space Grotesk | SIL Open Font License 1.1 notices are kept in [`frontend/public/assets/font-licenses/`](../frontend/public/assets/font-licenses/). |
| PaperDesk brand artwork and name | The brand is included for identifying this project. The MIT code license does not grant separate trademark or brand-art rights; no broader brand license is asserted here. |
| Runtime and frontend dependencies | Portable packages include applicable notices produced by the existing packaging process. Review those notices for the exact package before redistribution. |

## Image verification

The current celestial-globe images are from Met objects [193606](https://www.metmuseum.org/art/collection/search/193606) and [207816](https://www.metmuseum.org/art/collection/search/207816). Their JSON receipts record `isPublicDomain: true`, official object and image URLs, accessions, credits, retrieval date, and the SHA-256 of the exact bundled JPEG. The application renders these local bytes and does not fetch them at runtime.

Do not use a source's age or “no known restrictions” notice as a substitute for a rights determination. Record the publisher's actual rights statement and preserve per-file provenance when adding or changing bundled assets.
