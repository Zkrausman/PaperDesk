# M4 verification receipt — 2026-12-08

## Build and artifacts

Executed the actual pinned local toolchain preparation and `firmware/tools/build-esp32.sh` successfully. Preparation verified the official Arduino CLI archive checksum and the three pinned library commits. Espressif core 3.3.10 was installed successfully in `.paperdesk/toolchain/`; subsequent preparation found that exact version already installed. The toolchain and outputs are ignored by Git. The final two builds staged the unchanged firmware sources in `.paperdesk/firmware-build/unconfigured-sketch/e1002/`; the staged sources matched their repository counterparts, both builds reproduced the app and merged-image hashes below, and no generated sketch export remained in the source tree. The proof build had no `private_config.h` present, no user Wi-Fi credentials, and no feed token.

Observed compiler summary (final build):

```text
Sketch uses 1059135 bytes (22%) of program storage space. Maximum is 4718592 bytes.
Global variables use 62800 bytes (19%) of dynamic memory, leaving 264880 bytes for local variables. Maximum is 327680 bytes.
```

Toolchain: Arduino CLI 1.6.0 (commit `50a0e80da`); Arduino-ESP32 3.3.10; ESP-IDF 5.5.4; Xtensa GCC 14.2.0 (`crosstool-NG esp-14.2.0_20260121`), esp-x32@2601. See the [firmware README](README.md) for FQBN, hardware sources, and pinned library identities.

`file` identifies `e1002.ino.elf` as a 32-bit little-endian Tensilica Xtensa executable and `e1002.ino.bin` as an ESP-IDF application image for ESP32-S3. These are built artifacts, not claimed hardware acceptance.

Local artifacts in `.paperdesk/firmware-build/artifacts/`:

| File | SHA-256 |
|---|---|
| `e1002.ino.bin` (1,059,376 bytes) | `6e70b66fa850ff52a2074b88afc689a2b22bff539d81a6a7e0a1ebe9de04a31f` |
| `e1002.ino.bootloader.bin` | `c31d7fa1bfbd3650b4f949ceab15949cbbc867475d26c2909c5748fbd8f60c0e` |
| `e1002.ino.partitions.bin` | `d8bdbdc14e4638b764b6b67fbe7dd2ad82592f8ee24a8615e781d7ed0dbcd0af` |
| `e1002.ino.merged.bin` (33,554,432 bytes) | `0a82a1e228f524a0915f651c0df9a2f2e53cd23cf87cf9415c37fc441875fd56` |

Build artifact checksums above were reproduced by a second invocation of the build script in the same isolated environment. The executable is deliberately unconfigured; a user-specific build is separate and private.

## Portable firmware simulation

Executed `firmware/tools/host-tests.sh` and `firmware/tools/host-tests.sh --sanitize`. The simulator links the exact portable C++ core and uses native g++ 15.2.0. Both the ordinary and AddressSanitizer/UndefinedBehaviorSanitizer runs passed:

```text
PASS Go-produced PDK1 wire format, CRC, length, header and palette validation
PASS dual-slot cache survives interrupted inactive-slot write and skips identical flash writes
PASS a newly corrupted latest slot cannot cause the remaining valid fallback to be overwritten
PASS offline boot hold, cached frame, exponential retries, reconnect, full spacing, unchanged-frame suppression
PASS refresh coalescing preserves immutable in-flight frame and displays only latest pending frame
PASS invalid payloads cannot replace cache; timed-out transfer cancels and late result is discarded
PASS panel busy timeout latches fault, no forced refresh or sleep, no late cache commit; interrupted refresh restores previous good frame after reboot
PASS transient cache failure retries on identical fetched frame without another panel refresh
PASS no cache + no network leaves screen untouched; idle power policy backs off
ALL HOST SIMULATIONS PASSED
```

All fixtures below were produced via `go run ./cmd/pack-frame` from real synthetic PNG frames. Each is exactly 192,020 bytes:

| Source | PDK1 SHA-256 |
|---|---|
| `samples/m3/local-agenda.png` | `a5c413ea0d2d1c6684acf6d76c792ddc05d9ce5310bfe8a8d0234a18e892e8dc` |
| `samples/m3/landscape-crop-dither.png` | `06fd8fd0c9cdb48fa4e648e503b5e25381c93471403a0e4f6ac67b11e4952ccb` |
| `samples/m2/gallery.png` | `119d29b964efff72b6be4ce393d2ec2e9a570ac629605515ae141e885692e232` |
| `samples/m4/panel-check.png` | `7bdda7763bcb964d94112c3dc5d24ddc1df24194bd18f25c3f034b2b03f27fd7` |

The first three were consumed by the portable C++ simulator. The fourth is the physical acceptance chart; its rendered PNG was visually inspected, verified to have exactly six allowed inks and 800×480 dimensions, and successfully packed. PNG SHA-256: `6b40a4bcd7d9c5984aee013a8b65922deff4dfa9000ae41df190c4c5683bab6d`.

## App and feed regression results

- `go test -race ./...` — passed, including the M1–M3 editor, migration and local-file import regressions and M4 wire format/CRC, atomic publication, isolated feed authorization and playlist tests. The feed tests exercise the production HTTP handler through in-process requests, without a LAN bind.
- `go vet ./...` — passed.
- `go build ./...` — passed.
- `node web/quantize.test.mjs` — 4 passed; `node web/rotation.test.mjs` — 3 passed; `node --check web/app.js` — passed.
- All ten checked-in PNGs across M2, M3 and M4 were checked for 800×480 dimensions and no colors outside the six preview inks. M1 SVGs remain preserved.

## Limits and pending acceptance

The ESP32 build verifies that the adapter compiles and links against the pinned SDK and vendor driver. The simulation verifies the portable core, with fake radio, panel, cache and monotonic time; it does not simulate the ESP RF environment, panel electrochemistry, actual LittleFS flash interruption, board wiring, USB, bootloader behavior, physical BUSY signal, or measured battery/power draw. No flashing, serial monitor, actual personal-file import, real Wi-Fi credentials, external device service, or real hardware operation occurred. Physical acceptance remains pending using the [checklist](README.md#physical-acceptance-checklist-all-pending).

Desktop/mobile browser interaction, browser PNG download and browser event integrations remain unverified because the local browser origin permission was declined in M1; it was neither retried nor bypassed. All frontend logic and local backend/renderer checks above were performed offline. The LAN feed is intended only for a trusted private network; it is a manual or pre-rendered playlist bridge, not automatic live synchronization from the browser.
