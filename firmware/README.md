# PaperDesk M4–M5 — E1002 device candidate

The prior ESP32-S3 feed candidate is compiled (see [verification](verification.md)).
The later opt-in standalone source is **host-tested and target-compiled**
(including a reproducible synthetic standalone/RTC-enabled build);
see [verification](verification.md#standalone-target-compile-and-reproducibility--2026-12-09)
and [autonomous design](autonomous-design.md) for the bounded package,
journal, read-only RTC adapter and new local authenticated provisioner.
The later provisioner has portable tests and a separate pinned target
compile proof; it is not part of the earlier accepted binary.
See [the compile receipt](verification.md#authenticated-local-usb-target-compile--2026-12-09).
Keep both experimental private flags false. No device was connected,
flashed, or measured. The browser preview remains local; the separate device
feed exposes only validated frames.

## Verified hardware target

Seeed's [E1002 hardware guide](https://wiki.seeedstudio.com/getting_started_with_reterminal_e1002/) specifies ESP32-S3, 8 MB PSRAM, 32 MB flash and a 7.3-inch 800×480 Spectra 6 panel. The [Arduino display cookbook](https://wiki.seeedstudio.com/reterminal_e10xx_with_arduino/) identifies the GDEP073E01/ED2208 six-color panel and gives the HSPI connection (`SCK=7`, `MOSI=9`, `CS=10`, `DC=11`, `RST=12`, `BUSY=13`), 2 MHz SPI, rotation zero, paged buffer and full-window drawing sequence. PaperDesk uses these settings and the official Seeed GxEPD2 fork with the `GxEPD2_730c_GDEP073E01` panel class. The Seeed_GFX alternative also exists (board combo 521), but is not mixed with this adapter.

The pinned [vendor panel source](https://github.com/Seeed-Projects/Seeed_GxEPD2/blob/1100ea37c16b910fd79152f4250c13d802b9c20b/src/epd7c/GxEPD2_730c_GDEP073E01.cpp) uses an active-low busy signal and a 45-second wait; the [base driver](https://github.com/Seeed-Projects/Seeed_GxEPD2/blob/1100ea37c16b910fd79152f4250c13d802b9c20b/src/GxEPD2_EPD.cpp) reports a timeout without a failure return. PaperDesk's callback therefore waits cooperatively while BUSY is low and marks a prolonged wait as failed. The core has its own 180-second supervision deadline. Actual BUSY timing, board pin behavior, stable colors, and panel hibernation still require a physical acceptance run. A cold refresh can be slower than normal; a conservative fault on prolonged BUSY is preferable to repeatedly driving an uncertain panel.

### Longevity guidance (M5)

Seeed's [E1002 screen life warning](https://wiki.seeedstudio.com/getting_started_with_reterminal_e1002/) recommends refreshing the display daily when possible, clearing its content for extended storage, and avoiding frequent refreshes during debugging. PaperDesk therefore suppresses duplicate content between maintenance cycles and schedules one full maintenance refresh after 24 elapsed hours since the last accepted full refresh. The same last verified frame is reused even when disconnected; a newer valid candidate takes precedence. The daily trigger is a best-effort start time, not a guarantee of completed refresh within 24 hours if the panel is busy, faulted, offline without a verified frame, or powered off. Physical longevity benefit remains untested.

The [official reTerminal E-Series Firmware Hub](https://seeed-projects.github.io/OSHW-reTerminal-Series-E-D/) is the vendor reference for compatible demo/self-test and recovery workflows. Verify the selected model, availability, and recovery prerequisites before using it on a device. Seeed describes a five-second green-button clear on the factory firmware; PaperDesk does not implement that factory button action.

## Compile and simulate locally (Linux x86-64 only)

The pinned Arduino/ESP32 shell tooling and current compiled proof are Linux x86-64. The M14 Windows x64 **host** editor, packer and device feed are separate native programs; they do not compile or flash firmware. Windows-native USB, flashing and toolchain acceptance are not verified. See the host setup guide in the source repository.

From the repository root:

```sh
firmware/tools/prepare-toolchain.sh
firmware/tools/build-esp32.sh
firmware/tools/host-tests.sh
firmware/tools/host-tests.sh --sanitize
# Focused portable standalone test (Linux; no Arduino compile or device)
firmware/tools/standalone-host-tests.sh
```

The first script explicitly downloads the pinned official toolchain (Linux x86-64), checks the Arduino CLI archive SHA-256, and uses local package indexes and pinned library commits. The Arduino package manager verifies its indexed archive checksums. Everything is in ignored `.paperdesk/toolchain/`, including Arduino paths, downloads and build cache. Metrics are disabled. The install occupies about 7.1 GiB on this machine because the official core includes cross-toolchains and SDK libraries for several ESP32 families. No global install is required. The build script verifies pins, stages the known sketch sources inside ignored build storage, and compiles only; it refuses to overwrite the unconfigured proof while a private configuration exists. This also confines Arduino CLI’s additional sketch-folder exports to ignored storage. `--configured` builds elsewhere and suppresses compiler diagnostics that might quote private literals.

| Component | Pin used |
|---|---|
| Arduino CLI | 1.6.0, archive SHA-256 `321ee249f44c78053234fec0f36101092bc6021bf24939e15e0cc2449c5ed250` |
| Espressif Arduino core | `esp32:esp32@3.3.10` (ESP-IDF 5.5.4, Xtensa toolchain esp-x32@2601 / GCC 14.2.0) |
| Seeed_GxEPD2 | `1100ea37c16b910fd79152f4250c13d802b9c20b` |
| Adafruit GFX | tag 1.12.4, `e4df4cc64f6542744fbc95aa0aa909aa1b94de16` |
| Adafruit BusIO | tag 1.17.4, `3b8364267c3ee6e16bad91bc2101aefbd5b5915f` |
| Host compiler | g++ 15.2.0, C++17 |

The build uses Espressif's generic ESP32S3 Dev Module target with the device's verified memory dimensions and explicit panel pins:

```text
esp32:esp32:esp32s3:FlashSize=32M,FlashMode=qio,PSRAM=opi,PartitionScheme=app5M_little24M_32MB,CDCOnBoot=cdc,UploadSpeed=115200,DebugLevel=none
```

The named 32 MB layout provides the 4.5 MiB application partition and a LittleFS-capable data partition (`spiffs` label). This is the candidate's layout and may differ from the factory firmware. The unconfigured artifacts are under `.paperdesk/firmware-build/artifacts/`; see [verification.md](verification.md) for actual output, checksums and validation scope. The host simulator uses `firmware/e1002/src/core.cpp` directly, builds actual PDK1 fixtures using the Go pack command, and supplies in-memory transport, panel and interrupted-cache adapters. It uses simulated monotonic time, never a physical panel or real Wi-Fi.

## Frame and cache contracts

The transport format is exactly **192,020 bytes** (20-byte header, 192,000 bytes of packed pixels). Multibyte fields are unsigned and big-endian.

| Offset | Bytes | Meaning |
|---:|---:|---|
| 0 | 4 | ASCII `PDK1` |
| 4 | 1 | version `1` |
| 5 | 1 | encoding `1`: packed four-bit palette indices |
| 6 | 2 | width `800` |
| 8 | 2 | height `480` |
| 10 | 2 | reserved, both zero |
| 12 | 4 | payload length `192000` |
| 16 | 4 | CRC-32/IEEE of the payload (standard check value `cbf43926` for `123456789`) |
| 20 | 192000 | two pixels per byte, first pixel high nibble, top-to-bottom row-major |

Palette indices: 0 black (`#20201E`), 1 white (`#F7F5EF`), 2 red (`#D85045`), 3 yellow (`#F0C84B`), 4 green (`#588469`), 5 blue (`#39769B`). Anything 6–15 is invalid. The adapter maps these indices to the vendor library's named color constants (the wire order is intentionally independent of panel-native nibble codes). Both Go and C++ validate exact dimensions, length, version, flags/reserved fields, CRC and every nibble before a frame can be used. CRC detects accidental corruption, not malicious tampering or authenticity.

The cache uses two alternating fixed-size LittleFS records (`paperdesk-a.pdc` and `paperdesk-b.pdc`). Each is 192,040 bytes: `PDC1`, 64-bit generation, CRC-32 of the entire PDK1 frame, CRC-32 of the preceding 16 header bytes, then the full frame. On boot it chooses the highest readable valid generation, ignoring definitively invalid/truncated slots. An indeterminate read (I/O error, unexpected short read, or unmounted filesystem) is distinct from corruption or absence: either slot being indeterminate blocks writes until both are classified. Only a completed, accepted full refresh is eligible for cache commit. The device adapter checks POSIX VFS write, fsync and close results, and the journal independently reads back, validates and byte-compares the inactive slot. A reported write or verification failure is not promoted over a readable previously verified fallback within that boot; a newer uncertain record is superseded even if the requested frame matches the older fallback. This preserves the prior verified slot when the next attempt is interrupted. After reboot the valid highest generation that actually survived is recovered. Dirty-cache retries use their own bounded backoff even when offline. Simulation exercises these logical guarantees; the revised device adapter and physical power-loss behavior require separate verification.

### Runtime policy

| Situation | Behavior |
|---|---|
| Boot | Recover valid cache, wait at least 5 minutes before driving the display; fetch can run immediately. This avoids assuming when a previously interrupted panel refresh occurred. |
| Valid fetched frame | Latest frame replaces the single pending candidate. Exact-byte identical frames are suppressed between maintenance cycles, including when already in flight. |
| Refresh | One immutable full-frame operation at a time; after accepted completion, wait at least another 5 minutes. Never request partial refresh. |
| Daily maintenance | At 24 elapsed hours from the last accepted full completion, if idle and cooldown permits, refresh the newest valid pending frame or re-drive the last confirmed frame even offline. A successful normal or maintenance completion resets the deadline. No verified frame means no automatic clear or maintenance. Delayed wakes do one overdue refresh; no catch-up cycles. A clean-cache maintenance cycle performs no cache I/O; dirty-cache retries follow the separate cache deadline, never during panel refresh. |
| Invalid or unreachable feed | Preserve confirmed cache and latest valid pending frame; exponentially retry after 1, 2, 4, 8 and 15 minutes, capped at 15. Success resets backoff; normal poll interval is 5 minutes. |
| Dirty cache | Retry independently after 1, 2, 4, 8 and 15 minutes, capped at 15; no additional panel refresh or network request. A new accepted full completion saves the newest confirmed frame. Success ends retries; a latched panel fault stops retries. Successful logical cache stores include unchanged-frame no-ops, not only physical flash writes. |
| Fetch timeout | 30-second core deadline; adapter uses finite connect/read waits and cooperative cancellation. The buffer is retained until the worker exits; a late result is ignored. No overlap or forced task kill. |
| BUSY / panel timeout | A vendor wait ≥45 seconds is flagged without resetting or forcing power-off while BUSY is asserted. Overall supervision faults after 180 seconds. No further panel operations are scheduled, no late completion is cached, and no forced reset or sleep is initiated; a deliberate reboot is required. No physical success is inferred merely from a return value: the adapter checks BUSY idle and a plausible busy interval. |
| Idle | The radio is powered down after the fetch worker finishes. The panel is hibernated after an accepted driver sequence; the application requests timed light sleep only when neither worker is active and no fault is latched. The monotonic timer retains elapsed scheduling; idle wake includes the maintenance and dirty-cache deadlines independently of network polling. No NTP or clock widget is used. |

Five 192,020-byte frame buffers (960,100 bytes total) are allocated in PSRAM: receive, pending, in-flight, confirmed, and journal scratch. A separate 16 KB vendor page buffer avoids a large internal-RAM framebuffer. If PSRAM allocation or setup fails, no frame is driven. Static compile memory does not represent measured runtime heap usage, sleep current, battery life, radio availability or panel quality. An unresponsive panel intentionally prevents sleep; this fail-closed behavior can consume more power and requires physical investigation. The cache mounts without automatic formatting by default: if not mounted, online display operation is possible, but persistence is unavailable and reported. Initializing a blank/unmountable filesystem is an explicit optional choice in private config, only after accepting the consequences.

## Setup walkthrough (once the hardware arrives)

1. Run the normal editor (`go run .`) on loopback and export an exact 800×480 PNG using its Download PNG action, or start with the synthetic [panel orientation chart](../samples/m4/panel-check.png). The browser interaction was not verified in this session; the checked-in PNGs are real offline outputs.
2. Pack a PNG locally. The packer rejects unquantized, transparent, incorrectly sized or oversized input. It does not change the PNG. `-replace` explicitly replaces an existing validated feed file atomically.

```sh
go run ./cmd/pack-frame -in samples/m4/panel-check.png
# Later, explicitly publish a different frame:
go run ./cmd/pack-frame -in samples/m3/local-agenda.png -replace
```

3. Choose the computer's actual private IPv4 LAN address and an unused port, e.g. 8081. Create a private bearer token file; do not print or paste the value into chat, shell arguments or a commit. The token is required on LAN. Run the read-only device feed on that explicit address. It has no admin, file-browser, upload, account, or code execution route; it serves `GET /frame` and `GET /status`. Replace the placeholder IP with the computer's actual address.

```sh
mkdir -p .paperdesk/device
(umask 077; set -o noclobber; openssl rand -hex 32 > .paperdesk/device/feed-token)
go run ./cmd/device-feed -check -addr 192.168.1.10:8081 -token-file .paperdesk/device/feed-token
go run ./cmd/device-feed -addr 192.168.1.10:8081 -token-file .paperdesk/device/feed-token
```

The optional `-check` validates the same initial address, token-file format,
playlist interval and each PDK1 frame as normal startup, but does not bind a
socket or contact the device. Fix any reported frame by its one-based playlist
position, not by exposing filenames or contents. A passing check does not
prove that the IP is assigned to this computer, the port is available, the
credentials match the firmware, or a device is reachable. Only start the LAN
listener when you intentionally need it, on your trusted private network.

An authenticated `GET /status` reports whether the currently selected local
frame validates, its one-based playlist position and total, interval, and
SHA-256. Missing or incorrect LAN bearer credentials return `401`; an
unavailable or invalid selected frame returns `503`. The response does not
include paths or tokens. This checks the host feed only: firmware requests
`/frame`, does not poll `/status`, and reports fetch failures with one generic
serial message. A host status success does not prove the device is connected,
polling, or refreshing its panel.

The default command without `-addr` listens on loopback for local checks. A repeated `-frame` argument selects a local playlist of up to 32 pre-packed frames, with `-interval 5` through `-interval 1440` minutes; default dwell is 30 minutes. Feed rotation uses elapsed host time, resets on feed restart, and can skip pages when the device is offline or cooling down. This is a local pre-rendered playlist, separate from the M2 browser schedule: live editor/calendar changes are exported and republished explicitly. The LAN feed is plain HTTP with bearer-token access, not encrypted: use a trusted LAN, no port forwarding, no public bind or proxy, and avoid publishing sensitive agenda frames where other network participants can observe them. Firmware accepts only a literal RFC1918 IPv4 feed address and follows no redirects or DNS lookups.

4. On your own computer, copy `firmware/e1002/private_config.example.h` to ignored `firmware/e1002/private_config.h` using private permissions. Edit this file locally with your 2.4 GHz Wi-Fi SSID, WPA password, the feed IP/port and bearer token. Do not commit or share it. Compiled configured binaries contain these values, so do not share the private artifacts. No user credentials were used in the verification build. For initial cache setup, leave format disabled until you have backed up the device and explicitly accept initializing its LittleFS partition; then, if needed, set the cache-format opt-in true for initialization and return it to false afterward.

```sh
(umask 077; cp -n firmware/e1002/private_config.example.h firmware/e1002/private_config.h)
firmware/tools/build-esp32.sh --configured
```

5. **Physical action, not executed here:** identify the E1002 through the official device guide and verify its flash/PSRAM configuration and USB connection. Back up factory firmware/settings and any data first using the vendor-supported recovery path. Consult the [official firmware hub](https://seeed-projects.github.io/OSHW-reTerminal-Series-E-D/) for compatible recovery and self-test options before changing firmware. Flashing a new partition table/application can replace that layout and its data even without a full-flash erase. Only after the owner explicitly decides to install this candidate, use the isolated Arduino CLI with the same FQBN and configured artifacts. Select the actual serial port on the machine; do not use the placeholder blindly. No `EraseFlash=all` or full-chip erase is requested.

```sh
.paperdesk/toolchain/bin/arduino-cli --config-file .paperdesk/toolchain/arduino-cli.yaml upload \
  --fqbn 'esp32:esp32:esp32s3:FlashSize=32M,FlashMode=qio,PSRAM=opi,PartitionScheme=app5M_little24M_32MB,CDCOnBoot=cdc,UploadSpeed=115200,DebugLevel=none' \
  --port /dev/ttyACM0 --input-dir .paperdesk/firmware-build/private-artifacts --verify firmware/e1002
```

6. After boot, wait through the five-minute hold. Look for the generic serial status messages and the actual displayed orientation test. No display clock is shown. If the panel remains busy or fails qualification, stop before attempting another refresh. Do not repeatedly reset or power-cycle while the panel is busy.

### Day-one troubleshooting and rollback

Start with the physical checklist below (empty microSD slot and backed-up
stock firmware/settings). Keep the terminal with the local feed open. Review
the private configuration locally; never paste credentials, token files,
private headers, or configured binaries into diagnostic messages.

The host **Start setup / Device lab** wizard guides these steps and compares
operator-reported specifications to the E1002 target. It can preview and
export native frames, explain the offline feed preflight, and back up or
restore saved workspace configuration with explicit confirmation. Its recovery
copies are host-side workspace JSON, not factory firmware or device storage
backups. The wizard does not detect, connect to or flash the device and does
not check the physical acceptance items below automatically.

| Symptom | Safe next check |
| --- | --- |
| Setup preview fails or editor unavailable | Confirm the host process is running at its printed loopback address. Check the selected page and local imports. Back up a saved workspace/profile before correcting invalid configuration. |
| `-check` fails | Verify the indicated frame was packed from an exact six-ink PNG; check interval, explicit private IPv4/port, and a private regular token file (32–128 ASCII letters, digits, `_` or `-`). Paths or token contents are deliberately not echoed. |
| `-check` passes but feed cannot bind | Select the computer’s actual RFC1918 LAN address and an unused port. Loopback is suitable only for local preview; it is not the E1002's feed address. |
| Device reports configuration missing or invalid | In ignored `private_config.h`, verify a 1–32-byte SSID and 8–64-byte WPA password for the device's 2.4 GHz network; numeric RFC1918 IPv4, port 1–65535, and the same 32–128-character token as the feed. Keep cache format disabled. Do not share the values. |
| Fetch unavailable/invalid; host returns 401/503 | Confirm both devices use the trusted same LAN, host feed is running, the locally allowed port is correct, and the private tokens match (401); confirm the selected PDK1 is still valid/readable (503). The device retries with backoff and retains last-good content. Do not force a refresh; the generic device diagnostic does not identify the specific failure. |
| Panel BUSY fault | Stop further attempts. Do not interrupt an active waveform. Record elapsed time and status; investigate only after the panel is safely idle. |

For rollback, once the panel is safely idle, stop the feed (Ctrl+C), and
restore the backed-up stock firmware/settings only with explicit owner
authorization using the [E1002 vendor recovery hub](https://seeed-projects.github.io/OSHW-reTerminal-Series-E-D/).
Verify the model and recovery option first; no full-chip erase, unknown
partition changes, or cache formatting are implied by this guide. Preserve
private files and the existing editor workspace; no rollback is required for
an offline preview or failed input check.

## Clear the screen for extended storage (local, explicit)

This workflow sends an ordinary all-white PDK1 frame through the existing local feed rather than introducing a device administrative command. It uses the same full-refresh cooldown, unchanged-frame behavior, cache validation and BUSY fault rules as any content. Physical clearing and power-off are pending hardware acceptance.

1. Generate the blank frame to a separate, explicitly named path. The command rejects use with `-in`, requires `-out`, and refuses to replace an existing file without `-replace`.

```sh
go run ./cmd/pack-frame -clear-for-storage -out .paperdesk/device/storage-clear.pdk
```

2. Stop the normal feed/playlist on the computer. Start the local feed again using **only** the white frame and the same configured private IPv4, port, and token. For example, replace the placeholder IP with the actual configured one:

```sh
go run ./cmd/device-feed -addr 192.168.1.10:8081 -token-file .paperdesk/device/feed-token -frame .paperdesk/device/storage-clear.pdk
```

3. Keep the device connected to the local network. Allow normal polling, retry backoff, and the five-minute post-refresh cooldown; do not power-cycle or repeatedly press refresh. If a preceding frame is still in flight, the white candidate waits. Wait for the accepted full-refresh serial status and verify the actual panel is uniformly white and idle. If the verified frame was already white, no extra refresh is required merely to repeat the request. An offline/busy/faulted device cannot be cleared by this feed until it recovers safely; the command does not override the fault latch. The separate five-second green-button procedure in Seeed's owner guide applies only to factory firmware.
4. After visually confirming the white image and that the panel is idle, switch the device off for storage using the hardware power switch and stop the clear feed. Do not resume the normal playlist first. A successfully cached blank frame is the last-good frame on an offline reboot; if cache saving failed, the older cache may still be recovered. The clear workflow changes displayed content; it does not securely erase flash, the older journal slot, original photos, workspace, or calendar data. Restore the ordinary feed before the next use when desired.

## Autonomous device · target-compiled, physical acceptance pending

The [standalone design and verification record](autonomous-design.md) now
cover a versioned static-frame package, two-slot persistent schedule, local
authenticated USB provisioning, UTC selection, and conservative offline
refresh behavior. The target source compiled and the ordinary C++ host
simulator exercises the journal and refresh engine. No E1002 was connected,
configured, flashed, or measured. Standalone mode is a separate compile-time
choice: when enabled it keeps the radio off, does not use the legacy feed as a
fallback, and leaves the screen unchanged if no verified package is present.
The normal feed path remains the default when standalone mode is disabled.

### First standalone configuration and persistence check (all hardware steps pending)

1. On the host, select only approved static PDK1 scenes, an explicit timeless
   fallback, a whole-second UTC anchor, and a new positive generation. Review
   `standalone-bundle -inspect` output and, if useful, its `-simulate` result;
   these are local package checks, not measured device capacity or behavior.
   The current schedule repeats static frames by elapsed UTC dwell. It does not
   provision calendar, weather, civil-time/DST rules, or the RTC.
2. Keep the per-device 32-byte provisioning key and configured header private.
   Enable standalone plus USB provisioning only in the private build, keep
   `PAPERDESK_RTC_PROVISIONED_UTC` false until UTC/century/oscillator state is
   physically verified, and leave cache formatting disabled. The USB session
   does not set the clock. Back up factory firmware/settings and confirm the
   exact E1002 before any owner-authorized flash operation.
3. With the panel idle, open the explicit serial port and hold the middle
   button through reset. Source requires a continuous 750 ms hold and serves
   one bounded USB session per boot. Treat the exact button, carrier bridge,
   reset timing, and serial behavior as unverified until measured on the board.
   A status-only `-inspect -confirm` session is read-only; use a separately
   approved boot/session for package activation.
4. Compare the activation receipt's generation, bundle SHA-256, and complete
   schedule SHA-256 with the local package inspection receipt. If the final
   receipt is missing, treat the result as ambiguous: do not auto-retry,
   format, or overwrite. After the panel is idle, use a fresh approved
   status-only inspection and reconcile both digests first.
5. Boot without button approval and with the host disconnected. Confirm the
   verified generation is recovered, the schedule continues across a cold
   reboot, and routine selection causes no flash writes. An untrusted RTC must
   choose the package fallback; only after independently setting and verifying
   UTC may the private build mark the RTC trusted and test scheduled selection.
   The source holds at boot and observes the normal full-refresh cooldown;
   measure actual panel timing and idle behavior separately.

Do not combine the normal Wi-Fi feed and standalone modes as if they were
failover paths: the compiled standalone branch intentionally has no feed
fallback. Host simulator receipts demonstrate source behavior only; all
hardware observations below remain pending.

## Physical acceptance checklist (all pending)

- [ ] Confirm this is the E1002 (not E1001/E1003/E1004), actual 32 MB flash, 8 MB OPI PSRAM and matching panel wiring; recoverable stock firmware/settings backup exists before flashing.
- [ ] For the normal feed path, run host `-check`, then separately verify the listener bind and authenticate `GET /status` from the intended trusted LAN. Record its frame position/count/interval/digest and confirm wrong or missing credentials return `401`; use a disposable synthetic frame to confirm an invalid selected file returns `503`, without altering a real user frame. These are host-feed checks; separately observe whether the device polls `GET /frame`, since firmware does not call `/status` and its fetch diagnostic is generic.
- [ ] If accepting standalone mode, follow “First standalone configuration and persistence check” above: confirm default-off mode behavior, no-package screen hold/radio-off behavior, one approved USB operation per boot, read-only inspect vs package activation, receipt digest reconciliation, host-disconnected cold reboot persistence, untrusted-clock fallback, and trusted-UTC schedule selection. Record each device result separately from portable simulator evidence; do not infer physical acceptance from the compiled candidate.
- [ ] Before the first physical refresh, verify the panel is idle, power the device off (disconnect USB power as well), and remove any microSD card. Leave the slot empty for the initial acceptance run: PaperDesk does not support SD storage. Seeed's [display troubleshooting Q1](https://wiki.seeedstudio.com/reterminal_e10xx_with_arduino/#troubleshooting) warns of shared-SPI interference with an inserted card when its control pins are not managed. If the display does not update, record the symptoms rather than repeatedly refreshing or interrupting a BUSY panel.
- [ ] Confirm boot logs only generic status and never emit credentials, token, or rendered event text; unconfigured candidate leaves the radio off.
- [ ] Confirm the configured feed supplies only the intended local frame and rejects an incorrect token; no external lookups/redirects.
- [ ] Display [`panel-check.png`](../samples/m4/panel-check.png): 800×480 landscape without mirrored or swapped rows, distinct top-left/right markers and all six labeled inks in proper order. Compare color identity and landscape orientation with Seeed's [E1002 `GxEPD2_reTerminal_E1002` demo](https://wiki.seeedstudio.com/reterminal_e10xx_with_arduino/) (Color Palette screen, rotation zero); record a photograph after completion. The vendor example is a diagnostic reference, not a requirement to flash a second firmware. If a separate vendor run is needed, use the backed-up recovery workflow with explicit owner authorization. Judge physical pigments versus preview rather than treating preview RGB as calibrated ink.
- [ ] Measure wall time of normal and cold full refresh, BUSY behavior, apparent image quality and hibernate completion. The E1002-specific GxEPD2 demo describes approximately 25–30 seconds for a full update; the same [Seeed cookbook](https://wiki.seeedstudio.com/reterminal_e10xx_with_arduino/) gives a broader 25–40-second range for six-color displays. Treat these as reference timings, not measured PaperDesk results or hard limits. Distinguish panel refresh duration from boot hold and feed polling. Confirm no partial refresh or overlap and wait ≥5 minutes measured from accepted completion. Investigate any timeout once the physical BUSY line is safely idle.
- [ ] Publish a new frame and compare visible change; identical fetches should produce no extra refresh before daily maintenance. Cycle a playlist and verify that cooldown/polling safely coalesce or skip missed slots.
- [ ] Leave a known valid image in service through the 24-hour elapsed maintenance boundary, both with the feed unchanged and disconnected. Verify exactly one full maintenance start/completion, no repeated rapid refresh, and a restarted daily interval. Confirm a newer valid pending frame takes precedence. Record the actual elapsed and BUSY durations; the host simulator is not evidence of panel longevity.
- [ ] Execute the explicit local storage-clear workflow using the single all-white frame. Verify uniformly white output, accepted completion and idle panel before powering off; ensure the normal playlist was stopped. Confirm no new admin route and no forced refresh during cooldown or fault.
- [ ] After accepted cache commit, disconnect Wi-Fi or stop the feed. Confirm the visible image is retained, retries back off, and reconnect offers latest valid frame. Try invalid/truncated feed and confirm it cannot alter the current visible/cached frame.
- [ ] With approval, test a controlled cache write interruption or recovery after device shutdown **while panel is idle**, recover the valid earlier slot, and verify no unexpected data loss. Do not deliberately interrupt a physical waveform; the host simulation already covers interrupted logical refresh.
- [ ] Verify mount/format behavior on the actual partition and battery/power-switch behavior. Measure idle current, radio-on duration, light-sleep wake, panel hibernation, and battery life with external instrumentation before making any power claims.
- [ ] Verify serial/USB recovery and rollback to stock on the actual board using the [official firmware hub](https://seeed-projects.github.io/OSHW-reTerminal-Series-E-D/) and applicable E1002 self-test/recovery option after backup and owner authorization. Retain source, configured binary and token privately.

### Future SD coexistence acceptance (only if SD support is added)

- [ ] Before proposing or implementing pin changes, identify the actual board revision and cross-check the E1002-specific wiring and SD power/detect/chip-select functions against the [official E1002 schematic linked under Resources](https://wiki.seeedstudio.com/getting_started_with_reterminal_e1002/#resources) and Seeed's [onboard peripherals cookbook](https://wiki.seeedstudio.com/reterminal_e10xx_with_arduino_peripherals/). Do not copy assumptions from another reTerminal model. With the panel idle and the device powered off, insert a backed-up test card; confirm card access and full panel refresh coexist without SPI contention, stuck BUSY, corruption, or changes to refresh scheduling. Repeat the empty-slot baseline. This is not part of current first-day acceptance; no SD initialization or pin changes are introduced here.

Vendor guidance checked 2026-12-09; all physical checks above remain pending.

## Future local USB configure-and-send (compiled, physical acceptance pending)

**Do not enable or use on hardware yet**: the new local provisioner
passed its pinned target compile; physical acceptance remains. Existing
default feed setup and previously compiled binary remain valid for
their tested sources. The provisioner has no network endpoint, USB
auto-discovery, calendar/account sync or remote administration.

After the applicable acceptance gates and owner authorization:

1. Establish a unique random 32-byte per-device key in a private
   file (64 hex characters) and the matching ignored
   `PAPERDESK_PROVISION_KEY_HEX` configured header. Keep it private;
   do not put literals in CLI arguments or share configured binaries.
   Enable standalone and USB provisioning flags only deliberately.
   Keep RTC trust false until UTC and oscillator/backup are verified.
2. Use the package exporter with explicitly approved timeless static
   scenes and a safe fallback. Inspect the local package/digests
   before transfer. No personal content or dynamic data is implicit.
3. With the panel idle, use a data USB-C cable, select the actual
   carrier serial device, close other serial monitors, and hold
   the E1002 middle button at boot long enough for explicit physical
   approval. The future hardware test must confirm the precise
   timing and bridge reset behavior. The target gives one bounded
   session per approved boot, then returns to the normal conservative
   boot hold. Do not repeatedly power-cycle or interrupt a panel.
4. Run an explicitly confirmed local status or package session, using
   only the actual selected `/dev/ttyUSBn` or `/dev/ttyACMn` (Linux)
   or `COMn` (Windows) and the key-file path. Examples with placeholders:

```sh
go run ./cmd/standalone-provision -port /dev/ttyUSB0 -key-file PRIVATE_KEY_FILE -inspect -confirm
go run ./cmd/standalone-provision -port /dev/ttyUSB0 -key-file PRIVATE_KEY_FILE -package APPROVED_STATIC.pdp -confirm
```

Use `paperdesk-standalone-provision.exe` and e.g. `-port COM3`
on Windows in a future verified portable package. Each command needs
a fresh physical approval; status-only inspection never writes.
No future package includes a real key. Max package can take
several minutes at 115200 baud. The CLI prints digest, count,
generation and measured advertised limits only after authenticated
status/receipt, never secrets, photo/calendar payloads or private
paths. The physical cable is trusted; HMAC authenticates integrity
but does not encrypt the transfer.

If interrupted, do not retry automatically. A missing final
receipt is ambiguous. After the panel is safely idle, make
a new physically approved `-inspect` session and compare active
generation, PDB1 SHA-256 and complete PDS1 SHA-256 to the local
packer's inspection receipt. Unavailable/ambiguous storage requires
reconciliation, never formatting or forced overwrite. A verified
previous package may be reissued with a higher generation and the
same normal authenticated capacity and commit gates. No RTC or
dynamic provider provisioning is included in this slice.
