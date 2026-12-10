# E1002 standalone configure-and-send · feasibility design

**2026-12-09 · host v1 and local authenticated provisioning implemented,
portable-tested and target-compiled off-device. Physical hardware
acceptance remains pending.** Owner
requires an E1002 to continue routine operation after the PaperDesk host stops,
including reboot. Following the lightweight bug-bash rounds, the owner
authorized this bounded offline slice while heavier acceptance remains gated.
The default read-only host feed is preserved. Both target variants now have
compile-only proof; no physical partition change, real credentials, SD
initialization or device test was performed.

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

The implemented host packer exposes an offline dry-run: deduplicated asset count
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

## Target integration plan and remaining acceptance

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
  fault/power-loss tests while panel idle. The later source integration and compile-only proof are described below;
  no standalone firmware has run on an actual device. Do not infer physical
  autonomy.


## Implemented host-only v1 wire format and deterministic simulator

`internal/standalone` and `cmd/standalone-bundle` implement the first
standalone slice. This first increment left the device adapter, existing feed, credentials and workspace
unchanged; the later source-only increment is described below. The v1 scope is **explicitly approved timeless static PDK1
frames** and a repeating UTC duration schedule; it does not interpret labels
or detect stale art automatically. It does not support civil/DST rules,
validity-limited live data, a location or timezone table, RTC access, direct
provider requests, a provisioning transport or cryptographic authentication.
A caller explicitly chooses a timeless fallback. UTC is accepted only when
explicitly trusted and within 1970–2100; before the anchor, invalid/VL/unknown
time selects that fallback. Static repeats have no calendar expiry.

All integers are unsigned big-endian except the signed 64-bit UTC epoch
seconds. All hashes are SHA-256 over the exact wire bytes. There are no
paths, filenames, titles, scripts, compression, account fields or secrets
in the format. PDK1 CRC and every nibble remain subject to the existing
frame validator. SHA-256 and CRC detect accidental corruption; **neither
authenticates a provisioner**.

| Record | Fields and offsets (bytes) |
|---|---|
| PDB1 32-byte asset header | 0 magic (4); 4 schema u16 (1); 6 profile u16 (1=E1002); 8 width u16 (800); 10 height u16 (480); 12 palette count u8 (6); 13 encoding u8 (1=PDK1); 14 distinct asset count u16 (1–20); 16 generation u64 (>0); 24 total bundle bytes u32; 28 manifest bytes u32 |
| PDB1 manifest entries | starting at 32, one 36-byte entry per asset: 32-byte SHA-256, u32 frame length **192020**; implicit offsets follow the entries. Contiguous PDK1 bytes then follow, in entry order. No trailing bytes or duplicate digest. |
| PDS1 64-byte schedule header | 0 magic (4); 4 schema u16; 6 profile u16; 8 generation u64; 16 SHA-256 of complete PDB1 (32); 48 UTC anchor i64; 56 slot count u16 (1–32); 58 fallback zero-based asset index u16; 60 total bytes u32 |
| PDS1 schedule entries | starting at 64, 4 bytes each: asset index u16 and dwell minutes u16 (5–1440). Repeats permitted. Final 32 bytes are SHA-256 of all preceding PDS1 bytes. |
| PDP1 16-byte offline envelope | 0 magic (4); 4 bundle bytes u32; 8 schedule bytes u32; 12 total envelope bytes u32, followed by the exact PDB1 then PDS1 records. It is a host export, not a third stored generation. |

The actual maximum with **20 distinct frames** and 20 scheduled slots is
3,841,152 bundle bytes (752 manifest + 3,840,400 PDK1), 176 schedule bytes,
3,841,344 bytes in the offline envelope. At 32 schedule slots the config
record is 224 bytes. The explicit 4 MiB and 16 KiB hard caps still apply.
The receipt distinguishes the actual envelope bytes, actual bundle/config
bytes, per-asset digests/bytes, required new stage free bytes
(`bundle + schedule + 4 MiB`, before reclaim) and two equal generations
plus existing cache/future-data/reserve budgets. It does not claim measured
LittleFS capacity or account for filesystem overhead; the target must
measure and enforce real free units separately.

### Journal and offline cycle semantics

The backend contract models durable record bytes and distinguishes absence,
known invalid data, unsupported versions/profiles and indeterminate reads.
The two-slot journal verifies the complete pair before staging, chooses the
known inactive slot, never modifies the active generation, retires inactive
records, syncs/read-verifies PDB1 then commits PDS1 last. No third asset copy
is staged in the modeled storage. A reported write/readback ambiguity holds
the prior active generation and blocks further writes until an explicit
reopen. On reboot a complete durably readable higher-generation pair can win
even if the previous commit response was uncertain; a torn pair never wins.
A known corrupt newer pair falls back to the previous complete pair.
Indeterminate or recognizable unsupported records block provisioning;
a readable verified fallback can still be displayed. Equal generations
are ambiguous and never activated. Explicit rollback reissues the previous
assets/schedule as a new higher generation with the current slot untouched.

`MemoryBank` models occupied/free bytes, slot contents and write counts; a
reopened `Journal` reads the same modeled durable slot bytes. Fault-injection
fixtures model torn writes, sync and read failures, not real filesystem sync
or flash wear. The host model freely copies bounded generations for
validation; the target must stream validation and use fixed frame buffers
and exclusive provisioning (do not transplant the host memory footprint
into 8 MiB PSRAM). `Simulator` provisions only with simulated host connected
and panel idle; disconnecting does not change schedule selection. On
simulated reboot it reopens the journal and honors a fresh 5-minute hold,
then selects from trusted UTC or the fallback. The latest eligible slot
wins; no catch-up burst. Panel operations use monotonic seconds, 5-minute
post-completion spacing, one immutable in-flight identity, 180-second
BUSY timeout/fault latch and 24-hour unchanged-frame maintenance, consistent
with the existing portable Engine policy. A timeout/interruption never
confirms pending content; no verified generation leaves the panel untouched.
Routine cycles, maintenance and reboot write **zero** bundle/config bytes.
This is a Go model, not an implementation or physical verification of the
C++ ESP32 Engine/driver and not a battery/power claim.

### Offline CLI (Linux/Windows host)

Select already-validated, timeless PDK1 files. The example uses explicitly
selected local fixture paths; pack PNG samples with the existing
`cmd/pack-frame` if needed. Only `-out` creates a new package; it refuses
existing files. With no output argument it is a dry run. `-simulate` uses
the host memory bank and reports modeled—not measured—capacity; it needs
no host server, Wi-Fi, RTC, USB or panel.

```sh
go run ./cmd/standalone-bundle -repeat-static -generation 1 -anchor 2026-12-09T00:00:00Z -frame gallery.pdk -frame landscape.pdk -fallback gallery.pdk -dwells 30,45 -simulate
go run ./cmd/standalone-bundle -repeat-static -generation 1 -anchor 2026-12-09T00:00:00Z -frame gallery.pdk -frame landscape.pdk -fallback gallery.pdk -dwells 30,45 -out sample.pdp
go run ./cmd/standalone-bundle -inspect sample.pdp -simulate
```

`-frame` order defines repeating slots; `-interval` supplies a uniform
default, `-dwells` supplies one dwell per frame. `-model-capacity` and
`-model-occupied` optionally adjust synthetic free-space input. Static
acknowledgement is mandatory for creation. No actual account/photo/calendar
data was used, and the envelope itself is private local data if real frames
are selected later.

### Evidence · 2026-12-09

Focused Go fixture tests cover exact limits/dedup/order, independent
golden wire bytes, malformed records, valid CRC but non-palette bytes,
unknown format/ambiguous-read preservation, exact free-space boundary,
interrupted inactive staging, readback/commit uncertainty, rollback,
offline reboot, clock correction/fallback, no catch-up, BUSY latch and
maintenance. The new unsupported-version preservation regression first
failed (older reader classified the record as expendable); it now blocks
writes while retaining the readable fallback. CLI fixtures cover dry run,
inspection, no-clobber and receipt privacy. Existing frame/feed focused
regressions passed.

Actual CLI run with existing **synthetic** gallery and landscape PDK1
fixtures and repeated gallery (three slots, two unique assets):
384,144 bundle + 108 schedule + 16 envelope = **384,268 bytes**,
SHA-256 `717ef9d08e007ddb1f1fd0c45dca6a686d0475f6f48f396a885cf9e7f38bfa93`.
Inspecting the same package reported the same digest, selected both
frames after simulated host disconnect, recovered generation 1 after
simulated reboot with unknown RTC using the explicit gallery fallback,
two provisioning record writes, zero routine writes. Model free bytes:
22,169,268 given the historical gross allocation and reserved occupied
bytes; this is not real device storage evidence. The local output/receipts
are ignored under `.paperdesk/standalone-tmp/`, not committed.

The independent golden fixture uses two generated PDK1 frames (white
payload with the first two bytes set by base-six digits), generation 7,
fixture UTC midnight 2026-12-09, slots (asset 0,5), (asset 1,30),
(asset 0,1440), fallback 1. An independent Python stdlib struct/CRC/hash
calculation produced package SHA-256
`584120fac0841940376b05520f084179a79930560db1cc2d42ec769eb2fb6c8c`,
fixed in the Go regression. No additional dependency, target toolchain
build, release, provider connection or hardware operation was run.

Next separate gates for this original host slice were the portable C++ parser,
two-slot storage, RTC, authenticated provisioning, and target verification.
The following increment implements the first three at source level;
a separate compile-only verification follows.

## Portable target integration slice · 2026-12-09 (initial source-only checkpoint)

Implemented `firmware/e1002/src/standalone.{hpp,cpp}` with the identical v1
PDP1/PDB1/PDS1 wire format and static-selection semantics. The core accepts
a bounded **immutable** random-access Reader; it uses the existing one-frame
PSRAM scratch buffer and a manifest (at most 752 B) and schedule (at most
224 B). It does not allocate an entire bundle in RAM. Each asset's PDK1
format, length, CRC, palette and SHA-256 are checked; the whole bundle
digest and schedule digest/reference/generation binding are verified.
The second bundle pass assumes exclusive, immutable records. Per-display
reads recheck the selected asset digest and PDK1; a failed selected asset
may use the independently reverified approved fallback. If neither is
available, no new frame is delivered; an already confirmed timeless
frame remains eligible for daily maintenance. A reboot scans both
complete generations, not just the selected asset.

The portable Journal class and target `standalone_device.*` keep two
fixed-path pairs in the existing LittleFS partition (`pd-a.pdb/.pds`
and `pd-b.pdb/.pds`); the former PDC1 feed cache is separate. No mount
format is permitted in standalone mode. Before staging, a checked single
`esp_littlefs_info("spiffs",...)` call must report enough actual free
bytes for the new pair and the 4 MiB reserve, without assuming inactive
reclaim. This is a pre-write logical free-space threshold, not proof
of remaining physical free blocks after filesystem metadata overhead.
Retire only the known inactive pair, schedule first; write the bundle
with checked sync/close and byte-stream verification; write the schedule
commit record last and verify the complete pair. A write or verification
ambiguity blocks further writes until explicit reopen and retains the
prior in-memory selection. Complete newer readable pairs can win after
reboot, including an uncertain-sync pair that is actually durable. Torn
pairs cannot win. Equal generations, unknown recognizable format/profile
or indeterminate reads block provisioning; where possible the readable
verified generation can still be displayed. Rollback is the original
host contract: reissue previous approved content as a new higher
generation through the same atomic activation, not rewind or destructive
in-place rewrite. The C++ Journal has an envelope entry point; there is
**no user-facing or remotely callable provisioning endpoint yet**.
Authentication/authorization, transfer framing and immutable-source
ownership are prerequisites, not supplied by SHA or CRC.

The target branch in `device.cpp` is opt-in (`PAPERDESK_STANDALONE_ENABLED`
false by default, also false for pre-existing private headers). Verified
static content alone can drive the actual existing Engine via the
SceneTransport adapter without Wi-Fi. A missing/unmounted/ambiguous
generation without a verified fallback leaves the screen untouched;
it never silently changes to host-feed/private cache content. Existing
feed remains the default. Standalone samples every 60 seconds, does not
start synchronous storage reads while the panel is busy, and only starts
a *new* scene refresh following a successful fresh selection at an
eligible monotonic tick. This avoids displaying an outdated queued slot
at boot/cooldown boundaries. The original full-only 5-minute boot hold
and post-completion spacing, BUSY supervision, immutable in-flight
buffer, unchanged-content suppression and daily maintenance continue
through the same Engine. No routine package or confirmed-frame cache
writes in standalone mode; a boot may refresh after the conservative
hold because it does not presume actual panel identity. One-minute polling
and light sleep need battery/current and wake-latency measurement.

RTC trust is separate from bundle integrity. Target source reads the
PCF8563 via I²C only when the future owner-authorized UTC-provisioning flag
is true (default false). The official [Seeed RTC cookbook](https://wiki.seeedstudio.com/reterminal_e10xx_with_arduino_peripherals_2/#real-time-clock-rtc)
identifies address 0x51 and SDA/SCL 19/20. NXP's
[time-reading guidance](https://docs.nxp.com/bundle/PCF8563/page/topics/setting_and_reading_the_time.html)
requires a coherent burst calendar read completed within one second, and its
[control-register documentation](https://docs.nxp.com/bundle/PCF8563/page/topics/control_registers.html)
defines STOP and test flags. The source reads the control and calendar
bytes in one burst with finite I²C timeout; rejects STOP/test/reserved
control bits, VL, invalid BCD/date/weekday and century bit outside the
explicit 2000–2099 convention. UTC/century and a functioning oscillator
must be established separately; it never sets the RTC or clears VL.
No actual RTC trust is asserted. Unknown time or a time before the
anchor uses the explicitly timeless fallback. The wire format still allows
1970–2100 UTC, but the provisional physical RTC convention is narrower.
No civil-time/DST schedule, data freshness/provider or dynamic MCU renderer
support is added by this increment.

### Focused proof and remaining gates

`firmware/tools/standalone-host-tests.sh` generates synthetic valid PDK1
frames using Python's stdlib, creates actual Go CLI envelopes, and compiles
only portable C++17 core + focused fixture harness. The host Hash adapter
uses system sha256sum as an independent oracle; target Mbed TLS API signatures
and ESP LittleFS/Wire declarations were reviewed against the pinned local
SDK, not compiled. Five reported test groups passed: exact Go wire and UTC
bounds (including 20 distinct assets/32 slots), corruption/unknown format/
bounds, capacity and interrupted activation/recovery/reissued rollback,
RTC validation, and real portable Engine offline selection/cooldown/
maintenance/no routine writes. Existing portable feed/cache suite: all 22
reported checks passed. Neither is a physical panel or LittleFS fault test.

Maximum synthetic fixture: 3,841,152 bundle + 224 schedule + 16 envelope =
**3,841,392 bytes**, required free before stage **8,035,680 bytes**;
SHA-256 `f7ee3534db06bd79f84c146f2e6bcb5a7e660f215b82ace360dea626bd69edec`.
Artifacts and receipts are local ignored `.paperdesk/standalone-host/`.
The staging script explicitly includes the new known source files; no
toolchain installation or build, bundle/browser/race suite, real data,
network provider or hardware operation was performed in this increment.

Remaining gates: authenticated local provisioning and read-back of
committed bytes; RTC provisioning/backup-cell and coherent read on actual
E1002; authorized pinned target compile, actual partition/heap/PSRAM and
filesystem metadata/free reserve measurements, interruption tests while
panel idle (including sync, close, retire and reboot), no-SD first panel
acceptance, measured latency and battery/low-power behavior. Then bounded
validity-limited content/civil schedules and direct public provider/TLS
feasibility. Do not enable either experimental private flag or deploy
this source before the applicable gates. Prior accepted binary and
private workspace remain unchanged.

### Exclusive target verification follow-up · 2026-12-09

See [exact-source firmware verification](verification.md#standalone-target-compile-and-reproducibility--2026-12-09)
for both pinned target compilations, clean repeat, ELF symbols and
partition/size proofs, sanitizer and focused Go race results. The
standalone-enabled fixture compiled at exact source
`1d88985ebf25ec2bf5553bed2168b650c5ef072f` with 1,064,448 B app,
62,976 B reported static RAM; four flash artifacts plus ELF and map
were byte-identical on a clean repeat. The default feed build also
passed. The generated 32 MiB partition table matches the pinned CSV
and yields 23,986,176 B LittleFS gross; a max-sized v1 pair requires
8,035,680 B logical pre-stage free. The source-level provisioning
functions compiled to object code but no authenticated device caller
exists. No firmware flashed, RTC set, physical partition mounted,
assets provisioned or real device tested. Both experimental flags
remain false in the actual example; the synthetic staged build is
proof, not deployment. Heavy verification slot released.

## Local authenticated USB provisioning slice · 2026-12-09

The prior target compile is for `1d88985`, before this increment.
This increment adds a **default-disabled** local USB provisioner in
`firmware/e1002/src/provision.*`, `provision_device.*`,
`internal/provision` and `cmd/standalone-provision`. It does not
change the existing read-only feed, expose a network endpoint, open
a real device, set the RTC, or configure any personal key or location.
The earlier approved host release/firmware artifacts remain intact.
The future host release builder includes `paperdesk-standalone-provision`;
no new release was built in this light lane.

### Physical/local authorization and key custody

Both compile-time private flags must be true (`STANDALONE_ENABLED`,
`USB_PROVISION_ENABLED` with their `PAPERDESK_` prefix); default flags
are false, and existing private headers work without changes. A continuous
middle-button hold during early boot (750ms sample window) deliberately
allows **one** local binary session before any panel worker starts.
Seeed's [E-Series user-button guide](https://wiki.seeedstudio.com/reterminal_e10xx_with_arduino_peripherals/#user-buttons)
identifies E1002 KEY1/middle as active-low GPIO4 with an onboard pull-up.
The [E-Series serial guide](https://wiki.seeedstudio.com/reterminal_e10xx_with_arduino_peripherals_2/)
uses the carrier USB-UART bridge with Serial1 RX44/TX43 at 115200 8N1,
distinct from USB-CDC Serial. Use those documented pins solely in
the approved provisioning mode; actual board revision, USB bridge,
button and serial behavior remain physical-test gates. No GPIO or
serial changes when provisioning is disabled. No refresh, radio
worker or sleep interrupts the approved session; the normal Engine
boots after it ends and honors the usual full-refresh hold.

A unique 32-byte cryptographically random per-device secret is
required in the ignored configured header and an owner-controlled
local host key file (64 hex digits, optional final LF/CRLF).
All-zero, empty, malformed or wrong-length keys are rejected; the
host reader is bounded, regular-file-only, and on Linux rejects
group/world permissions. Windows owners must use a private ACL-protected
folder; POSIX mode bits alone do not prove Windows ACLs. Do not print
the key, place it in a command line, commit the configured header,
or share the configured binary. No actual key was generated here;
all tests use an explicitly synthetic, public fixture key,
**never use that test key on hardware**. This first implementation
uses a compile-time secret; no claim of hardware secure storage,
flash encryption or key rotation without a configured rebuild.
No confidentiality encryption is provided by the local UART protocol;
a physical trusted cable is required and must not be bridged to a
network or shared serial service.

The host requires an explicit `-confirm` flag, selected local
serial port, private key-file path, and exactly one of package or
inspection. It validates the selected complete PDP1 locally before
opening a port. No device discovery or arbitrary file/URL/socket
transport. Linux accepts only direct `/dev/ttyUSBn` or
`/dev/ttyACMn` nodes, no symlinks, verifies character device and
sets exclusive open/raw 115200 8N1. Windows accepts uppercase
`COMn` and opens the Win32 device namespace with exclusive share
mode; sets raw 8N1 with finite COM timeouts. Adapters restore
prior port settings on close where possible. Opening/closing the
real USB bridge and its DTR/RTS/reset behavior is not yet verified;
do not connect until the target compile and owner hardware gate.

### PDPV1 authenticated wire protocol

All sizes below are exact bytes, integers unsigned big-endian.
The existing PDP1/PDB1/PDS1 formats are unchanged. Here `H,C,R,Y,F`
are bodies only. Each device/host tag is HMAC-SHA256 with the
32-byte key over the ASCII domain (no NUL) followed by the listed
fixed-length transcript bodies. The real HMAC primitive uses the
existing incremental SHA provider; standard HMAC inner/outer pads,
constant-length tag comparison, and separate message domains.
Host randomness comes from Go crypto/rand. Target entropy uses
ESP-IDF's pinned `bootloader_random_enable/disable` around
`esp_fill_random` while RF, ADC and I2S are unused; the actual
board/RNG behavior remains unmeasured. Fresh nonzero 32-byte
host and device nonces bind every signed request, result and
ready acknowledgement. Replay with a different nonce fails.

| Record | Body | Size incl. tag | HMAC domain + body transcript |
|---|---|---:|---|
| H | `PDH1` + 32-byte host nonce | 36 (no tag) | — |
| C | `PDA1` + 32-byte device nonce + active gen u64 + free bytes u32 + max envelope u32 + available flag u32 (0/1) + 32-byte active PDB1 SHA + 32-byte active complete PDS1 SHA (both zero if no active) | 152 | `PaperDesk/PDPV1/challenge` + H,C |
| R | `PDR1` + envelope bytes u32 + generation u64 + complete PDP1 SHA-256 (32) | 80 | `PaperDesk/PDPV1/request` + H,C,R |
| Y | `PDY1` + status u32 | 40 | `PaperDesk/PDPV1/ready` + H,C,R,Y |
| payload | Exact immutable signed PDP1 envelope bytes, no extra fields | bounded by signed length | Exact digest in authenticated R |
| F | `PDF1` + status u32 + active generation u64 + echoed requested PDP1 SHA-256 (32) | 80 | `PaperDesk/PDPV1/result` + H,C,R,F |

Status values: 0 accepted/success, 1 invalid integrity/format,
2 capacity, 3 non-increasing generation, 4 indeterminate storage
or commit, 5 interrupted. Unknown statuses are not success.
The target first scans both durable slots. If capacity/read state
is unavailable, C is still authenticated with flag zero and maximum
zero; no transfer allowed. Explicit status-only `PDI1` replaces
R magic and requires 44 zero bytes, using the same request HMAC.
If C advertises availability, the target acknowledges a valid
inspection with signed Y and ends with no payload or write; if
unavailable it ends after C. The host verifies C before accepting
status or sending R; it verifies Y before sending any payload.
The target validates the authenticated request before allocation.
A signed successful F must identify the exact requested generation
and digest. Lost/invalid F or write interruption after Y is reported
as uncertain, never automatic retry.

Inspect returns the active verified bundle and complete schedule
digests, matching `standalone-bundle -inspect` receipts. If C is
unavailable, even a readable fallback may coexist with ambiguous
storage; report its identity, not proof of an unknown newer slot.
To reconcile a lost receipt, use a new physically approved inspect
session and compare both authenticated digests and generation to
the intended local package receipt; an ambiguous/unavailable scan
must not be treated as permission to overwrite.

### Capacity and interruption rules

Use a measured PSRAM staging allocation, not a third flash copy.
Existing five frame buffers consume 960,100 B; the maximum actual
v1 envelope is 3,841,392 B (about 333s UART line time at 115200
8N1). The hard envelope cap is 4,210,704 B. Combined maximum cap
and buffers total 5,170,804 B before runtime/driver allocations.
Advertise at most the minimum of the hard cap, actual largest
PSRAM block, measured PSRAM free minus 256 KiB margin, and actual
LittleFS free minus 4 MiB reserve plus the 16-byte envelope header.
No assumption about physical PSRAM or free blocks. If allocation
fails, no transfer; recheck actual journal free-space before flash.
One immutable envelope held only in RAM, zeroed before free.
Complete byte count and signed digest plus declared-vs-actual
generation and existing full PDK1/manifest/schedule verification
are mandatory before any retire/write. No routine flash writes
and no new persisted credentials or files except existing two-slot
bundle/config journal during an explicitly approved valid activation.

Wait 45s for hello (after target scan), 15s per control exchange,
480s absolute body transfer with 10s device idle timeout; bounded
host I/O and a 90s result wait accommodate checked sync/readback.
Driver/target actual latency must be measured. No unbounded
sockets, retries, transfer resume or partial activation. A
disconnect/truncated/corrupt/auth-failed/overbudget payload causes
zero flash operations. Once validated, only the known inactive
slot may be retired/staged; commit config last and verify. Failed
write/sync/readback preserves prior active pair and blocks further
provisioning until reopen. A completely durable but response-uncertain
new pair may win on next boot; an incomplete pair cannot.
Rollback remains explicit reissue of previous content at a higher
generation with normal authentication/capacity gates. No erase
or format to make room.

### Portable evidence and next gates

Focused Go protocol tests cover approval/key preflight, device
authentication, signed readiness, capacity/reserve/generation,
invalid result and uncertainty, no retry, and read-only inspection.
CLI tests ensure invalid key/package/approval never opens a port,
and arbitrary/nonlocal names are rejected. The portable C++ tests
consume independent Python stdlib HMAC golden transcripts over real
Go-produced PDP1 fixtures, including rejected replay, modified and
truncated payload, authorized malformed package, failed allocation,
capacity, wrong generation, stale request, lost receipt and
sync-ambiguous recovery. An actual **Go client ↔ C++ receiver**
interop test uses isolated child pipes, synthetic key and the real
portable journal; verified activation and inspect without ports or
network. `firmware/tools/standalone-host-tests.sh` and focused Go
tests passed; portable C++ suite now reports six groups.
The pinned SDK header/API and entropy symbols were reviewed
read-only. No full target build, race, browser, bundle, physical
serial open, actual secrets or flash changes in this increment.

The target compile and portable simulator do not establish physical behavior.
Before relying on a configured E1002, follow the [first standalone
configuration and persistence checklist](README.md#first-standalone-configuration-and-persistence-check-all-hardware-steps-pending).
In order, owner-authorized hardware acceptance must establish the exact
board/CH340K/serial settings, button hold and reset behavior, status-only
inspection without writes, separate package activation and receipt comparison,
ambiguous-receipt recovery by a fresh inspect, RTC trust, rebooted schedule
persistence with the host disconnected, and fallback under invalid RTC.
Measure transfer duration, peak RAM/PSRAM, actual LittleFS free capacity and
fault/power-loss recovery only while the panel is idle. Dynamic providers,
civil-time/DST validity scheduling, and setting the RTC over USB are not part
of this implementation.

### Authenticated provisioner target compile follow-up · 2026-12-09

The owner granted the queued exclusive target compile slot. Both
default-disabled and synthetic standalone+USB-enabled builds at
`e5810112269558b4ecf0310b30a8f7c1c38b9114` compiled successfully.
Actual enabled BIN 1,080,224 B, static RAM report 62,976 B;
the previously unlinked journal activation and new USB protocol,
physical-button, PSRAM and entropy paths are now linked. Confirmed
default-disabled ELF excludes provisioner serve. Read-only image and
partition checks passed; earlier binaries remain unchanged.
[Evidenced target proof and limits](verification.md#authenticated-local-usb-target-compile--2026-12-09).
No actual key, RTC provisioning, USB connection, flash, physical
behavior or new release; the fixture key is public test-only.
Do not enable it on hardware before the explicit physical
acceptance gate. Heavy slot released; no additional heavy jobs.
