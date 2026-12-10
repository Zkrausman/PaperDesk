# PaperDesk documentation

This in-repository index is the canonical guide map. Start with the [root README](../README.md) for the short project overview and local quickstart.

See the repository's [contribution guidance](../CONTRIBUTING.md) before changing behavior or adding new data sources.

## Project reference

| Guide | Use it for |
|---|---|
| [Architecture](architecture.md) | Process boundaries, local data flow, optional sources, and the separate device path |
| [Assets and licensing](assets-and-licensing.md) | MIT code scope and bundled data, image, font, and brand notices |

## Product and host use

| Guide | Use it for |
|---|---|
| [Product guide](product-guide.md) | Feature behavior, local data rules, optional sources, and operating limits |
| [Host setup](host-setup.md) | Portable Linux/Windows host packages, storage locations, and manual setup |
| [Bug-bash matrix](bug-bash-matrix.md) | Feature-to-check mapping and acceptance coverage |
| [Next Studio migration ledger](modern-ui-migration.md) | Isolated React/Material preview scope and parity gates; not the default editor |

## Device and firmware

| Guide | Use it for |
|---|---|
| [Firmware guide](../firmware/README.md) | Source build, frame feed, storage handling, and device checklist |
| [Firmware verification](../firmware/verification.md) | Host and simulator evidence with its physical limits |
| [First power-on checklist](../firmware/first-power-on.md) | Owner-supervised physical acceptance steps |
| [Autonomous design](../firmware/autonomous-design.md) | Firmware boundaries and persistence decisions |

## Examples and source references

Rendered samples live under [`samples/`](../samples/). The product guide identifies synthetic outputs, source material, and remaining hardware qualification. Do not interpret an emulator image or host test as evidence that a physical panel has been accepted.
