# M5 verification receipt — 2026-12-08

## Build and artifacts

M4 prepared the checksum-verified Arduino CLI and pinned library checkouts in `.paperdesk/toolchain/`. M5 reused that isolated environment and executed `firmware/tools/build-esp32.sh` successfully, verifying the same CLI version, Espressif core 3.3.10 and library pins. No new dependency or global installation was made. The toolchain and outputs are ignored by Git. The final two builds staged the unchanged firmware sources in `.paperdesk/firmware-build/unconfigured-sketch/e1002/`; the staged sources matched their repository counterparts, both builds reproduced the app and merged-image hashes below, and no generated sketch export remained in the source tree. The proof build had no `private_config.h` present, no user Wi-Fi credentials, and no feed token.

Observed compiler summary (final build):

```text
Sketch uses 1059487 bytes (22%) of program storage space. Maximum is 4718592 bytes.
Global variables use 62808 bytes (19%) of dynamic memory, leaving 264872 bytes for local variables. Maximum is 327680 bytes.
```

Toolchain: Arduino CLI 1.6.0 (commit `50a0e80da`); Arduino-ESP32 3.3.10; ESP-IDF 5.5.4; Xtensa GCC 14.2.0 (`crosstool-NG esp-14.2.0_20260121`), esp-x32@2601. See the [firmware README](README.md) for FQBN, hardware sources, and pinned library identities.

`file` identifies `e1002.ino.elf` as a 32-bit little-endian Tensilica Xtensa executable and `e1002.ino.bin` as an ESP-IDF application image for ESP32-S3. These are built artifacts, not claimed hardware acceptance.

Local artifacts in `.paperdesk/firmware-build/artifacts/`:

| File | SHA-256 |
|---|---|
| `e1002.ino.bin` (1,059,728 bytes) | `342650ffb088d6223b0c5a4c50c91039462ce89e18578eee93bfc443676b66b6` |
| `e1002.ino.bootloader.bin` | `c31d7fa1bfbd3650b4f949ceab15949cbbc867475d26c2909c5748fbd8f60c0e` |
| `e1002.ino.partitions.bin` | `d8bdbdc14e4638b764b6b67fbe7dd2ad82592f8ee24a8615e781d7ed0dbcd0af` |
| `e1002.ino.merged.bin` (33,554,432 bytes) | `eafd11d69b449bbaac722e6863874dee44099a05a9a2cd361fe824c2870b417c` |

Build artifact checksums above were reproduced by a second invocation of the build script in the same isolated environment. The executable is deliberately unconfigured; a user-specific build is separate and private.

The previous M4 artifact hashes (historical, superseded by the M5 build at the local paths above) were application `6e70b66fa850ff52a2074b88afc689a2b22bff539d81a6a7e0a1ebe9de04a31f` and merged image `0a82a1e228f524a0915f651c0df9a2f2e53cd23cf87cf9415c37fc441875fd56`. Its reported application/static RAM were 1,059,135 and 62,800 bytes. M5 increases those figures by 352 and 8 bytes respectively, with the same five PSRAM frame buffers.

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
PASS 24h offline boundary, repeated maintenance, no catch-up burst and no clean-cache I/O
PASS idle wake includes maintenance deadline independently of polling
PASS newest valid content wins at daily boundary and resets maintenance timer
PASS duplicate fetch at daily boundary does not suppress maintenance; busy updates coalesce after cooldown
PASS maintenance cannot bypass a longer configured cooldown
PASS maintenance BUSY fault is terminal; late completion cannot commit or rearm
PASS offline maintenance repairs previously dirty cache once after accepted refresh
PASS all-white CLI clear frame follows ordinary cooldown, validates, caches and recovers offline
ALL HOST SIMULATIONS PASSED
```

The fixtures below were produced via `go run ./cmd/pack-frame` from synthetic PNGs or the explicit all-white storage-clear option. Each is exactly 192,020 bytes:

| Source | PDK1 SHA-256 |
|---|---|
| `samples/m3/local-agenda.png` | `a5c413ea0d2d1c6684acf6d76c792ddc05d9ce5310bfe8a8d0234a18e892e8dc` |
| `samples/m3/landscape-crop-dither.png` | `06fd8fd0c9cdb48fa4e648e503b5e25381c93471403a0e4f6ac67b11e4952ccb` |
| `samples/m2/gallery.png` | `119d29b964efff72b6be4ce393d2ec2e9a570ac629605515ae141e885692e232` |
| `samples/m4/panel-check.png` | `7bdda7763bcb964d94112c3dc5d24ddc1df24194bd18f25c3f034b2b03f27fd7` |
| `-clear-for-storage` (all-white payload) | `615357d84a8eb31232468134eb7d832d627b64fccd05d1e58335a1640e8afd37` |

The three page frames and all-white frame were consumed by the portable C++ simulator. The panel chart is the physical acceptance chart; its rendered PNG was visually inspected, verified to have exactly six allowed inks and 800×480 dimensions, and successfully packed. PNG SHA-256: `6b40a4bcd7d9c5984aee013a8b65922deff4dfa9000ae41df190c4c5683bab6d`.

An actual invocation of the compiled `pack-frame` CLI in a temporary isolated directory also rejected missing explicit `-out`, conflicting `-in` and `-clear-for-storage`, and an unapproved replacement. Explicit `-replace` reproduced the exact clear-frame hash. Go tests independently verified that the clear frame equals the standard encoding of an opaque all-white 800×480 PNG.

## App and feed regression results

- `go test -race ./...` — passed, including the M1–M3 editor, migration and local-file import regressions and M4–M5 wire format/CRC, all-white frame generation, atomic publication, isolated feed authorization and playlist tests. The feed tests exercise the production HTTP handler through in-process requests, without a LAN bind.
- `go vet ./...` — passed.
- `go build ./...` — passed.
- `node web/quantize.test.mjs` — 4 passed; `node web/rotation.test.mjs` — 3 passed; `node --check web/app.js` — passed.
- All ten checked-in PNGs across M2, M3 and M4 were checked for 800×480 dimensions and no colors outside the six preview inks. M1 SVGs remain preserved.

## Limits and pending acceptance

The ESP32 build verifies that the adapter compiles and links against the pinned SDK and vendor driver. The simulation verifies the portable core, with fake radio, panel, cache and monotonic time; it does not simulate the ESP RF environment, panel electrochemistry, actual LittleFS flash interruption, board wiring, USB, bootloader behavior, physical BUSY signal, or measured battery/power draw. No flashing, serial monitor, actual personal-file import, real Wi-Fi credentials, external device service, or real hardware operation occurred. Physical acceptance remains pending using the [compact owner checklist](first-power-on.md) and [detailed physical checklist](../docs/product-guide.md#detailed-physical-acceptance-checklist-all-pending). Seeed’s [screen life warning](https://wiki.seeedstudio.com/getting_started_with_reterminal_e1002/) motivates the maintenance and storage-clear policies; the host simulations do not establish physical lifespan improvement. The [official firmware hub](https://seeed-projects.github.io/OSHW-reTerminal-Series-E-D/) is the reference for compatible recovery/self-test options when the device arrives.

Desktop/mobile browser interaction, browser PNG download and browser event integrations remain unverified because the local browser origin permission was declined in M1; it was neither retried nor bypassed. All frontend logic and local backend/renderer checks above were performed offline. The LAN feed is intended only for a trusted private network; it is a manual or pre-rendered playlist bridge, not automatic live synchronization from the browser.

## Brand-free panel chart update (later host-only change)

The earlier M5 verification above is historical evidence for the exact original chart/binary. The current `samples/m4/panel-check.png` was regenerated without the product name or diagnostic dimension/palette count text, with all orientation markers and individual color cells retained. The current native PNG SHA-256 is `6cfc42745e316991965070b5262ed6e5b09214d2c7101eefe4bd825ec0ce4ae3`; a fresh local `pack-frame` invocation produced the exact 192,020-byte PDK1 SHA-256 `ed7195b80cac8e73e3439ddec64c222eb6db975109c6203f13d0d09fd101ce66`. No firmware source or artifact was changed, no heavy firmware test was rerun, and this new chart has not been physically displayed.


## Focused journal recovery follow-up (2026-12-08)

The portable core was compiled once per focused regression iteration using local
`g++ -std=c++17 -Wall -Wextra -Werror -pedantic -O0` against the existing four
PDK1 fixtures, with the executable in a temporary directory. The original
implementation failed the new indeterminate-active-slot test (lost the only
record after a torn retry) and the offline retry deadline test. The first
recovery candidate also failed the reboot test after requesting the older
frame in the presence of a readable, failed-sync newer candidate. These cases
were corrected before final testing. The host simulation checks both slot read
failures, complete-but-failed sync, rollback to older confirmed content,
torn writes, offline retry and its capped backoff, plus the established
cooldown, coalescing, BUSY fault, maintenance and clear-frame cases.

This is a portable C++ simulation, not an ESP32 build; the changed VFS adapter
source has not yet been compiled against the pinned target SDK. No full race,
browser, bundle, firmware rebuild or hardware tests were run for this audit
follow-up. Physical flash durability, VFS error behavior, native firmware
compile/link, and refreshed artifacts remain scheduled separately.

## Pre-hardware setup readiness follow-up (2026-12-09)

The source host feed has a read-only offline `-check`, sharing startup input
validation without binding or contacting a device. Focused local Go tests
covered missing/invalid inputs, private-token and path redaction, regular-file
and size bounds, existing validated-frame/auth behavior, saved-scene setup
validation and editor startup configuration errors. A real `go run
./cmd/device-feed -check -frame ...` invocation consumed an existing synthetic
PDK1 fixture and reported the loopback-only limitation and that no listener
started. Ten focused JavaScript tests covered setup diagnostics, stale result
rejection, the virtual lab and editor structure. No physical checks, browser
session, network listener, full race, target firmware or bundle build were run.
Native Windows behavior of the shared regular-file reader remains pending.

## Delivery-day wizard and workspace recovery (2026-12-09)

Focused single-package Go tests exercised the actual in-process workspace
backup/restore HTTP handlers and store: invalid and oversized backups,
supported-version migration, no-write preview, missing/changed/expired or
replayed receipts, intervening saves, recovery-file creation failure,
monotonic revision, exact saved recovery download, reopen and reverse restore.
Focused editor entry-point, existing workspace and setup/PDK1 regressions
passed. Eighteen focused JS tests checked manual compatibility results,
bounded inputs, confirmation and unsaved-change guards, replacement theme
selection, existing readiness/stale-result behavior, virtual lab, structure
and exact palette quantization. A replacement museum page with its incoming
midnight theme rendered through the local production HTTP handler and packed
successfully as a validated 800×480 six-ink PDK1 frame without mutating the
workspace. Visual browser click-through and canvas acceptance remain unverified.
Independent source review found no concrete regression in the inspected
transaction logic. No physical or network device checks, native Windows
execution, full race, browser, firmware or bundle builds were performed.


## Exclusive verification follow-up · 2026-12-09

Exact runtime/source candidate `c69a41ff67453762a07f42d01e32bb8a9a61d496`;
owner authorized the sequential heavy window, no flashing. Fresh
unconfigured sketch staging copied only the six known source/example
files (no private configuration), verified Arduino CLI 1.6.0,
ESP32 Arduino 3.3.10, existing pinned Seeed_GxEPD2/Adafruit libraries and
the documented E1002 32M/OPI/large LittleFS FQBN. Compile used
`--jobs 2` and an isolated build/output directory.

- Program storage reported 1,059,207 / 4,718,592 bytes (22%).
- Static dynamic-memory report: 62,808 / 327,680 bytes (19%);
  264,872 bytes reported left. Not a measurement of runtime internal
  heap, PSRAM, panel behavior, battery or real LittleFS free bytes.
- Application binary: 1,059,456 bytes, SHA-256
  `98221372f78d389d0f036db91e91f54524caeda944e6f783f066d0fe411b8a76`.
- Merged image: 33,554,432 bytes, SHA-256
  `ffc98cf60e548b3033538f01f37e0505426ec25f72b045bb625b0424a08bdace`.
- Partitions binary: 3,072 bytes, SHA-256
  `d8bdbdc14e4638b764b6b67fbe7dd2ad82592f8ee24a8615e781d7ed0dbcd0af`.

The C++17 portable core was compiled using g++ with
`-O1 -fsanitize=address,undefined -fno-omit-frame-pointer` and four
previous synthetic PDK1 inputs. All 22 reported checks passed (including
audit recovery/dirty retry and maintenance), with no sanitizer errors.
Target compile now verifies that the existing revised VFS adapter links
against the pinned target SDK. The new standalone **Go host simulation**
also passed full host race tests; it is not included in this ESP32 binary.

Evidence in ignored `.paperdesk/heavy-acceptance.*/firmware-artifacts/` and
build/simulation logs. No use of stock or owner configuration, network
credentials, USB/serial, flash, or physical display.

## Standalone source follow-up · 2026-12-09

Previous compiled candidate above is unchanged and is **not** evidence
of this new source. Focused Linux portable C++17 standalone test passed
five groups, including real Go CLI envelope at the 20-asset/32-slot
maximum (3,841,392 bytes), validation, reserve/activation interruption,
rollback reissue, UTC/VL/control/BCD checks and offline Engine refresh
with zero routine writes. Existing legacy portable Engine tests passed
22/22 against four synthetic frames using g++ C++17
`-Wall -Wextra -Werror -pedantic -O2` (no sanitizer run this increment).
Local evidence: `.paperdesk/standalone-host/run.UvSpXR/` and
`.paperdesk/standalone-host/legacy.U3FQ7P/result.txt`.
No full firmware or release build, no browser or full race, no flashing.
Pinned target SDK declarations reviewed read-only; actual target
linking, mounted LittleFS/POSIX persistence, RTC trust and physical
behavior remain unverified. See [autonomous design](autonomous-design.md).

## Standalone target compile and reproducibility · 2026-12-09

Exact source `1d88985ebf25ec2bf5553bed2168b650c5ef072f`.
Owner granted an exclusive bounded local heavy slot. Compiled two isolated
sketch variants from the ten tracked source/example files: default
feed and standalone/RTC enabled by toggling only the two example flags
in a **synthetic staged** header. All credential fields remained empty;
the real private header was neither read nor modified. Arduino CLI 1.6.0,
Arduino ESP32 3.3.10, ESP-IDF 5.5.4, esptool 5.3.0, pinned Seeed
GxEPD2/Adafruit commits and the 32M/OPI/LittleFS FQBN were checked.
All three full target builds used `--jobs 2 --clean` with disk-backed
temporary/build/cache directories and `SOURCE_DATE_EPOCH=1796852442`.

| Variant | Compiler-reported program bytes / 4,718,592 | BIN bytes | Static RAM bytes / 327,680 |
|---|---:|---:|---:|
| Default feed | 1,062,091 (22%) | 1,062,336 | 62,968 (19%) |
| Standalone + RTC fixture | 1,064,211 (22%) | 1,064,448 | 62,976 (19%) |

Standalone clean rebuild at the same staged path was byte-identical
for application, bootloader, partition table, complete 32 MiB merged
image, ELF and map. ESP image-info verified the ESP32-S3 image,
32 MB header, checksum and validation hash; generated flash arguments
and partition table agree. The pinned QIO board menu specifies a DIO
image header and QIO boot; compile includes and the linker map select
`qio_opi` and `libesp_psram.a`, with octal PSRAM in its SDK header.
The prebuilt SDK's flash-size configuration remains a 16 MB library
default; the 32 MB image headers and partition geometry do not themselves
prove the physical flash/PSRAM or runtime usable storage. Measure
identified flash, PSRAM, mounted LittleFS and actual free bytes on the
real device before activation.

| Verified artifact | SHA-256 |
|---|---|
| Standalone app (1,064,448 B) | `20a9ce79c9e0ab9a1335142c1201ac54b994d4614902081566a4aaf92a77b775` |
| Standalone merged (33,554,432 B) | `c57b13f4abb6de62a0c7f867851254047b33901a98fe82bd1dbd4d2f39d24297` |
| Default app (1,062,336 B) | `ca6af696d5bce65b3ac1fe9bf10587ca832354e4c67f989a4875099e2b0e7f76` |
| Default merged (33,554,432 B) | `6fe7b48d4d17ddb918c682a9c677c1c87e7a88128710750bad0d54620886efd6` |
| Shared bootloader (19,984 B) | `c31d7fa1bfbd3650b4f949ceab15949cbbc867475d26c2909c5748fbd8f60c0e` |
| Shared partition table (3,072 B) | `d8bdbdc14e4638b764b6b67fbe7dd2ad82592f8ee24a8615e781d7ed0dbcd0af` |

Decoded six actual partition entries, checked table MD5, exact pinned
CSV geometry, non-overlap and bounds, and app/bootloader/table bytes
at their merged-image offsets. Both initial images have an entirely
erased LittleFS region; no content was installed. App headroom for
standalone is 3,654,144 B; the LittleFS partition is 23,986,176 B gross
(22.875 MiB). Max v1 bundle + schedule = 3,841,376 B; envelope
3,841,392 B. Pre-stage free threshold 8,035,680 B; two such generations
plus legacy cache, future data allowance and reserve total 13,309,712 B,
leaving 10,676,464 B gross before filesystem overhead/other data.
No mounted-free-space or write durability measurement is asserted.

ELF symbols verify the actual standalone boot scan, scene source,
frame reader, LittleFS bank, Mbed TLS SHA adapter and RTC read path were
linked. `Journal::activate` and `activateEnvelope` compiled into the
portable target object; the executable has no caller for these and
the unused functions were not linked. That is expected until a local
authenticated provisioner exists. The fixture RTC flag proves
compilation, not a trusted RTC or physical provisioning.

Portable C++17 standalone tests under ASan/UBSan passed all five groups
(including max assets/slots, corruption, interruption and rollback,
RTC and real shared Engine offline selection); legacy portable feed
simulation passed all 22 checks under the same sanitizers. Focused
`go test -p 2 -race -count=1 ./internal/standalone ./cmd/standalone-bundle`
passed both packages. [Exact-source hosted Linux/Windows focused CI](https://github.com/Zkrausman/PaperDesk/actions/runs/48411837165)
also passed; portable C++ step was Linux only.

Evidence: ignored `.paperdesk/standalone-target.drofLA/`:
`verification-receipt.json`, `partition-and-artifact-receipt.json`,
compile and sanitizer logs, `standalone-repeat-check.txt`,
ELF symbol/image-info/SDK selection receipts, exact staged input
hashes and proof-only binaries. Prior accepted app binary hash
`98221372f78d389d0f036db91e91f54524caeda944e6f783f066d0fe411b8a76`
was rechecked unchanged. All jobs were run serially, minimum sampled
available memory 8.07 GiB, maximum memory PSI avg10 some/full 0.00/0.00;
heavy slot released. No firmware flash, USB/serial operations,
real configuration, hardware measurements, new host release, or
browser/bundle suite. Do not deploy the fixture-enabled build.
Remaining gates: authenticated explicit local provisioning and RTC
establishment; real E1002 capacity, fault/power-loss, panel and
battery acceptance.

## Local provisioner source checkpoint · 2026-12-09

Default-disabled local USB session and CLI implemented; earlier target
binary/hash receipts above are unchanged and do **not** include it.
Focused Go protocol/CLI and existing standalone packages passed.
Portable C++17 six-group fixture suite passed, including independent
Python stdlib HMAC expected bytes over Go-generated envelopes and
real Go client/C++ receiver activation/inspect via isolated child
pipes. Auth/approval, replay, invalid signature/digest, capacity,
generation, interruption, uncertain commit and prior recovery tested.
Source review verified pinned SDK UART and entropy API declarations
and bootloader entropy symbol availability. Actual target compilation,
UART/USB bridge timing, entropy, physical button, PSRAM and LittleFS
durability are still unverified. No target compile, physical device
access, actual credentials, local heavy job, package build, deployment,
or owner configuration change in this increment. See
[protocol and remaining gates](autonomous-design.md#local-authenticated-usb-provisioning-slice--2026-12-09).

## Authenticated local USB target compile · 2026-12-09

Exclusive slot granted for **pinned target compile only**. Exact source
`e5810112269558b4ecf0310b30a8f7c1c38b9114` (focused
[Linux/Windows CI](https://github.com/Zkrausman/PaperDesk/actions/runs/48423908007)
already passed). Fourteen exact tracked sketch/source/example files
staged into an isolated ignored directory. Default-disabled and
standalone+USB-enabled variants compiled with Arduino CLI 1.6.0,
Arduino ESP32 3.3.10, ESP-IDF 5.5.4, Xtensa esp-x32@2601, pinned
Seeed_GxEPD2/Adafruit commits, existing 32M/QIO/OPI/LittleFS FQBN,
`--jobs 2 --clean`, disk-backed temporary/build storage. The enabled
variant toggled only standalone and USB provisioning flags in the
staged example and used the public synthetic test-only key; RTC
trust remained false. No actual key, credentials or owner's
private configuration read/copied/changed. **Not a deployment binary.**

| Variant | Compiler program bytes / 4,718,592 | BIN bytes | Static RAM bytes / 327,680 |
|---|---:|---:|---:|
| Provisioning enabled (synthetic fixture) | 1,079,979 (22%) | 1,080,224 | 62,976 (19%) |
| Default-disabled feed | 1,062,475 (22%) | 1,062,720 | 62,968 (19%) |

| Artifact | SHA-256 |
|---|---|
| Provision-enabled app | `d59545e8fe7c911b60bf5f3f52b4be42834bbe70ea9159ea447c04f3e96a0ae7` |
| Provision-enabled 32 MiB merged | `4de014342ffa669dda7b15c19d0a5cf738cea9cec34871362a96f16a40c980bd` |
| Default app | `1b45b46dde4f8f4a178238371cf5b4ed37825078087ebbb0e29db2e37815ae10` |
| Default 32 MiB merged | `8d29f9af8e5e4c58219de75fac8ba0c7dbb28b5faee3678fb7319a2d06046cac` |

Both ESP32-S3 app image checksums and validation hashes passed
esptool 5.3.0 inspection. Decoded partition table MD5 and six
entries match the pinned CSV; no overlaps, 32 MiB mapped image,
23,986,176 B gross LittleFS region, initially erased in both
merged artifacts. Enabled binary leaves 3,638,368 B app-slot
headroom. ELF confirms actual linkage of `runUSB`, `ownerHeldMiddle`,
`serve`, UART read/write, entropy, PSRAM stage, `Journal::activate`
and `activateEnvelope` and bootloader entropy enable/disable.
Default-disabled ELF excludes the provisioner `serve` symbol.
This is compile/link proof, not proof of usable runtime PSRAM,
mounted free-space, actual button, CH340K, timings, entropy,
authentication or durability on the physical board.

Proof-only artifacts, input hashes, symbols, image-info and compile
logs: ignored `.paperdesk/provision-target.khSf4C/`,
`verification-receipt.json`, `partition-and-artifact-receipt.json`.
Earlier standalone and accepted feed binary hashes were rechecked
unchanged. No repeat build or additional heavy suites in this
compile-only slot; prior portable/hosted test evidence is unchanged.
No physical device connected, no serial access, no flash,
no release packaging or deployment. Jobs serially guarded:
minimum sampled available RAM 7.87 GiB (enabled) / 8.05 GiB
(default), memory PSI avg10 some/full 0.00/0.00 throughout.
**Exclusive heavy slot released.** Remaining gate is owner-approved
physical acceptance of USB provisioning and standalone operation.
