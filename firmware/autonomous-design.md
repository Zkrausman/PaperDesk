# E1002 standalone configure-and-send · feasibility design

**2026-12-09 · proposed, not implemented.** Owner requires an E1002 to continue
routine operation after the PaperDesk host stops, including reboot. Start this
milestone after React/PWA parity and the planned bug bash. The existing
read-only host feed remains a supported fallback. No firmware, partition,
credentials, SD initialization or physical test was performed for this design.

## Verified hardware and allocation

Seeed's [E1002 specifications](https://wiki.seeedstudio.com/getting_started_with_reterminal_e1002/)
identify ESP32-S3, 8 MB PSRAM, 32 MB flash, 800×480 six-color Spectra 6, 2.4 GHz
Wi-Fi and 2000 mAh battery. Seeed's
[E-Series RTC/low-power cookbook](https://wiki.seeedstudio.com/reterminal_e10xx_with_arduino_peripherals_2/#real-time-clock-rtc)
identifies PCF8563M/TR at I²C address 0x51, SDA GPIO19/SCL GPIO20, CR1220 backup
holder and voltage-low (VL) indication. The E-Series guide says the backup
cell is not included: verify actual revision, installed cell, I²C response
and trustworthy time rather than assume retention. The generic cookbook flash
setting does not replace board-specific 32 MB configuration. No screen clock.

The pinned Espressif Arduino core **3.3.10**, FQBN
esp32:esp32:esp32s3:FlashSize=32M,FlashMode=qio,PSRAM=opi,PartitionScheme=app5M_little24M_32MB,CDCOnBoot=cdc,UploadSpeed=115200,DebugLevel=none,
maps in boards.txt to large_littlefs_32MB. The official
[versioned CSV](https://raw.githubusercontent.com/espressif/arduino-esp32/3.3.10/tools/partitions/large_littlefs_32MB.csv)
matches the isolated local toolchain CSV and the existing **historical
unconfigured** M5 partition binary, decoded read-only. These are not a new
build or evidence of the actual board/stock partitions.

| Label | Offset | Capacity (bytes) | Purpose |
|---|---:|---:|---|
| nvs | 0x9000 | 20,480 | bounded settings; not frame storage |
| otadata | 0xE000 | 8,192 | OTA selector (layout provision, not verified OTA capability) |
| app0 | 0x10000 | 4,718,592 | application slot A (4.5 MiB) |
| app1 | 0x490000 | 4,718,592 | application slot B (4.5 MiB) |
| spiffs | 0x910000 | 23,986,176 | candidate LittleFS label; **22.875 MiB gross**, not free space |
| coredump | 0x1FF0000 | 65,536 | crash allocation; never log credentials |

Historical unconfigured artifacts in .paperdesk/firmware-build/artifacts/:
e1002.ino.partitions.bin is 3,072 bytes with SHA-256
d8bdbdc14e4638b764b6b67fbe7dd2ad82592f8ee24a8615e781d7ed0dbcd0af;
e1002.ino.bin is 1,059,728 bytes with SHA-256
342650ffb088d6223b0c5a4c50c91039462ce89e18578eee93bfc443676b66b6;
merged flash image 33,554,432 bytes. Later audited source changes are not
represented here. Actual mounted total/free bytes, flash type, static/runtime
memory and power-failure behavior require target verification.

## Native frame / package budget

PDK1 stores two 4-bit ink indices per byte: 800 × 480 / 2 =
**192,000 payload bytes**; the 20-byte header produces **192,020 bytes/frame**.
Existing synthetic packed PDK1 fixtures (agenda, gallery, landscape,
panel-check, storage-clear) each measure 192,020 bytes. Twenty distinct
uncompressed frames are **3,840,400 bytes = 3.84 decimal MB ≈ 3.66 MiB**
including headers; two such generations are 7,680,800 bytes. Keeping original
PNG/JPEG files or relying on MCU rasterization is unnecessary for static
content. Avoid compression initially for predictable size; future compression
must have strict expanded-size and CPU bounds and preserve exact ink indices.

Initial proposed upper bounds (not the size of a produced package):

| Reserved use | Hard design budget |
|---|---:|
| Active and previous/staging asset bundles, 4 MiB each, max 20 distinct frames/generation | 8,388,608 B |
| Two small separate schedule/config journal records, max 16 KiB each inclusive of metadata | 32,768 B |
| Existing two PDC1 last-confirmed cache records, 192,040 B each | 384,080 B |
| Future bounded live data caches (aggregate) | 1,048,576 B |
| Required free safety reserve before provisioning | 4,194,304 B |
| **Example total including reserve** | **14,048,336 B** |
| Gross remaining before LittleFS overhead / other existing data | 9,937,840 B |

Each 4 MiB cap includes serialized manifest/header, hashes and frame payloads;
20 frames leave 353,904 bytes for the bounded manifest/overhead. No third
staged generation or use of application/NVS/coredump space is assumed.
Actual filesystem free-space and reserve checks are required before writes;
failure leaves existing generation untouched. Do not format a partition to
meet the budget. Treat existing files as occupied, not free.

Future host packer must expose an offline dry-run: deduplicated asset count
and actual bytes per scene, serialized manifest/schedule, per-asset digests,
exact total package bytes and two-generation + reserve requirement. Show
measured device capacity only after an authorized handshake. Distinguish
estimates from actual serialized output; reject over-cap/mismatched profile
before transfer. Receipts expose counts, sizes, versions and digest only—not
contents, locations, tokens, SSID/password, events, photos or private paths.
No compression ratio is presumed. Internal flash suffices for this proposed
budget; no microSD required. Seeed's
[display troubleshooting](https://wiki.seeedstudio.com/reterminal_e10xx_with_arduino/#troubleshooting)
warns of shared-bus interference with inserted cards. First-day tests stay
SD-free; power off before removal.

## Bounded format and lifecycle proposal

1. **Configure locally.** Select repeating scenes, explicit slow dwell/rules,
   bounded validity windows and one safe fallback. Render verified PDK1
   frames on the host; SHA-256 dedupe identical bytes. Manifest includes
   profile ID/size, schema version, generation, bounded lengths, opaque
   asset IDs/digests, supported capability, validity intervals, stale
   fallback IDs, schedule digest and timezone table validity. Specify
   endianness and golden fixtures before implementation; no arbitrary
   paths, remote URLs, scripts, fonts or executable uploads.
2. **Provision explicitly.** Start with owner-authorized local USB transfer
   or bounded trusted-local transport after protocol review. Validate complete
   length, SHA-256, PDK1 CRC/indices and references before activation.
   Checksums detect corruption; authenticate provisioning independently.
   Credentials separate/private; no bundle or receipt secrets. Choose
   secure storage deliberately; do not claim at-rest encryption without
   an actual configured and verified mechanism.
3. **Two-slot atomic commit.** Keep current bundle immutable. Write inactive
   generation via checked sync/close/read-back, small schedule separately
   in a versioned two-slot LittleFS journal referencing verified bundle
   digest. Commit selector only after both validate. Boot chooses highest
   fully verified generation and schedule together, falling back to previous
   complete generation. Indeterminate reads must not authorize overwrites.
   Retire known inactive generation only during next explicit update. No
   auto-format, unknown version promotion, or unbounded staging.
4. **Run autonomously.** Host shutdown or Wi-Fi outage leaves committed
   schedule/assets intact. Read trusted UTC RTC; provision bounded local
   civil-time/DST transition table with explicit validity horizon. VL,
   malformed date/time and transition-table expiry disable time-dependent
   decisions and choose safe fallback or still-valid static last-good.
   Use monotonic elapsed timers for refresh spacing; reboot holds at least
   five minutes, no missed-slot catch-up. Honor civil gaps/folds consistently;
   clock corrections never bypass cooldown.
5. **Wear and low power.** No schedule writes per tick or per frame selection.
   Immutable static assets need not be copied to flash repeatedly. Journal
   last-good metadata or verified dynamic content only when changed under a
   bounded write policy; if validity is unknown after reset use safe fallback.
   Keep full-only panel, five-minute cooldown, no overlap, BUSY fault latch,
   no forced waveform interruption and conservative daily maintenance.
   Existing five 192,020-byte buffers total 960,100 bytes out of nominal 8 MiB
   PSRAM, before driver/radio/TLS/filesystem/runtime allocations. Measure peak
   internal RAM/PSRAM, erase/write volumes, wake/radio/sleep current and actual
   latency; no battery-life claim from theoretical capacity. Vendor
   [E1002 example](https://wiki.seeedstudio.com/reterminal_e10xx_with_arduino/)
   gives approximately 25–30 s while other vendor specifications differ.

## Scene capabilities and freshness

| Scene type | First standalone generation | Future feasibility / failure behavior |
|---|---|---|
| Ambient, selected gallery/photos, selected museum/seasonal art | Repeating pre-rendered selected frames, offline indefinite for explicitly timeless art | Date/weather-dependent selection freezes to provisioned choice unless bounded variants/rules supplied. |
| Daily generative art | Finite pre-rendered editions or explicit repeating edition | No claim MCU runs Go renderer; when editions exhausted choose approved repeating art/fallback, not mislabeled current edition. |
| Weather | Validity-limited host-rendered PDK1 + stale/unknown fallback | Evaluate fixed-domain public NWS via bounded HTTPS with certificate/hostname validation, trustworthy UTC, no redirect/arbitrary URL. Dedicated bounded MCU renderer must be proven compatible; transport alone cannot update Go-rendered frame. Cache verified result/issuance, backoff, safe stale/unknown on invalid clock/TLS/fetch. |
| Tonight's sky/astronomy | Pre-rendered location/time-specific finite horizon, explicit expiry and fallback | USNO/JPL/catalog capability and privacy need separate feasibility; no direct ephemeris support claimed. Approximate UTC calculation is not official sky data. |
| Agenda/calendar, data-rich custom | Chosen pre-rendered private snapshot or generated day series, expiry and explicit consent | Never transfer raw ICS/accounts or arbitrary custom code. Expired agenda falls back to neutral static/unknown artwork, not obsolete events advertised as current. |
| Unsupported/unknown | Explicit fallback or reject | Do not silently omit or label live. Legacy local feed remains optional. |

Direct public refresh is later: explicit city-level location, approved
provider policy, bounded DNS/TLS with normal certificate validation, trusted
time (RTC or independently authorized time source), finite timeout/backoff,
no credential logging, only verified last-good data. Backward clock, invalid
certificate, redirect, unexpected format/length or unreachable network must
never disable validation or replace last-good. No new service or live
provider request now.

## Host-disconnected simulator plan (next implementation increment)

Reuse portable firmware/e1002/src/core.* panel/transport/cache abstractions.
Add a deterministic BundleStore, ScheduleStore, CivilTimeSource
(trusted/invalid/expired), SceneSource (static asset, validity-limited data,
optional verified provider/legacy feed) and no-network fixture transport.
Feed Engine only verified candidates without violating immutable in-flight
buffer, boot/cooldown, BUSY timeout or daily maintenance.

- Seed A/B; provision 20 validated PDK1 fixtures; explicitly stop simulated
  host. Advance through slots, overnight, missed slots, >24 h and power-cycle
  with RTC good/invalid; newest eligible candidate or safe fallback.
- Exercise DST spring gap/fall fold, expired timezone table, backward/corrected
  clock and VL; no rapid refresh or invented current readings.
- Inject missing/truncated/invalid asset, hash/manifest/overbudget failure,
  ambiguous slot read, partial data write, sync/close failure, torn schedule
  and power loss before/after activation. Reboot prior complete generation
  or safe fallback, never partial config.
- Model unsupported/provider failures separately; last-good/stale fallback
  offline with no external calls. Count serialized bytes, write attempts,
  changed records, wakes and clean-cache maintenance with zero writes.
- Target compile/physical tests only in separately authorized slot; physical
  fault/power-loss tests while panel idle. No simulator or firmware code has
  been built for this design. Begin with bounded fixtures before claiming
  autonomy.
