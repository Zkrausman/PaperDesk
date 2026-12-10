# E1002 first-power-on checklist

**Hardware acceptance is still pending.** Evidence below comes from source
review, host simulation, and target compilation only. The current
`firmware/e1002/src` matches the source target-compiled at
`e5810112269558b4ecf0310b30a8f7c1c38b9114`; see the [compile receipt](verification.md#authenticated-local-usb-target-compile--2026-12-09).
The Linux/Windows CI passed on merge
`11b1839f83e0d4dcb301e8272741626090e02405`; its Linux job also ran the
portable simulator in [run 48571973840](https://github.com/Zkrausman/PaperDesk/actions/runs/48571973840).
These checks do not establish board, flash, radio, RTC, USB, or panel behavior.

## Evidence map

| Feature | Verified in source, host tests, or compile | Still unverified on the E1002 |
| --- | --- | --- |
| Configuration mode | Standalone is compile-time opt-in and replaces the Wi-Fi feed path. Missing/invalid feed configuration leaves radio off; standalone without a verified package leaves the screen untouched. | Correct board and private build; real Wi-Fi/token connection; physical approval button, carrier USB bridge, reset timing, and transfer. |
| Persistent schedule | Host C++ simulation provisions a two-slot bundle/schedule, reopens a fresh journal, selects by UTC, uses fallback for untrusted time, and checks zero routine writes. The schedule repeats static slots by UTC anchor/dwell; it has no calendar, weather, civil-time, or DST input. | Actual LittleFS capacity, durability, reboot recovery, RTC state, and offline display on physical flash. |
| Six-ink panel | PDK1 validates exact 800×480 frames and six inks. Target adapter maps the six indices and requests a full-window refresh; portable core tests boot hold, five-minute refresh spacing, BUSY faults, and daily maintenance. | Physical pigments, orientation, BUSY waveform, refresh duration, hibernation, image quality, power, and panel life. |
| Feed diagnostics | Host `-check` validates inputs without binding. Host `GET /status` returns 200 when its selected frame is valid, 401 for missing/wrong LAN token, and 503 for an unavailable/invalid frame. | Device requests `GET /frame` only and logs one generic fetch error; `/status` does not prove device polling or a successful panel refresh. |
| Recovery | Standalone storage is not auto-formatted; package inspection is read-only; an ambiguous USB receipt must be reconciled with a new inspect. A panel fault latches further refreshes without a forced reset. | Actual stock backup/restore, flash layout, power-loss behavior, serial recovery, and safe panel recovery. |

## Owner checklist

1. **Identify and preserve.** Confirm the label is E1002 and record board
   revision and existing firmware. First power it on with its existing
   firmware and record the baseline screen/version. Before any replacement,
   preserve stock firmware/settings and the vendor recovery path. Keep the
   microSD slot empty for PaperDesk acceptance; this firmware does not use SD storage.
   Compare the intended image's partition layout with the actual board before
   any write. See the [E1002 vendor guide](https://wiki.seeedstudio.com/getting_started_with_reterminal_e1002/);
   its “Full Flash” option erases device data, settings, and designs. Do not
   choose a full erase unless a factory reset is explicitly intended and
   recovery is ready.
2. **Choose one mode.** The default compile-time path is the local Wi-Fi feed;
   its private Wi-Fi/address/token values are compiled into the firmware, with
   no on-device setup UI. Keep `PAPERDESK_STANDALONE_ENABLED` false for it.
   Run `device-feed -check` with the same `-addr`, repeated `-frame`,
   `-interval`, and `-token-file` intended for the listener, then start the
   listener separately. For standalone, explicitly enable the standalone and
   USB provisioning flags in a private build and prepare approved static PDK1
   scenes, a timeless fallback, and a private per-device key. Standalone keeps
   radio off and has no feed fallback. USB provisioning does not set the RTC;
   leave RTC trust false until UTC, century, and oscillator state are set and
   verified separately.
3. **Provision once, verify persistence.** With the panel idle, use separate
   physically approved boots for read-only `-inspect` and package activation.
   The source checks a continuous middle-button hold of 750 ms and serves one
   USB session per boot; actual button, bridge, and reset timing still needs
   measurement. Compare generation, bundle SHA-256, and schedule SHA-256 with
   the local package receipt. After the panel is idle, reboot into a fresh
   approved read-only inspect and compare those values again to verify stored
   state. If a receipt is missing or differs, do not retry or format; reconcile
   both digests first. Then disconnect the host, boot without USB approval, and
   check that the repeating static schedule survives restart. With untrusted
   time, expect the package fallback; test a scheduled slot only after UTC trust
   is independently established.
4. **Qualify one full refresh.** With the microSD slot empty, use
   [`panel-check.png`](../samples/m4/panel-check.png) as the feed frame. In
   standalone mode, qualify it in feed mode before switching modes or use a
   temporary standalone package with `panel-check.png` as the only scene and
   fallback; a scene among several slots is not guaranteed to be selected.
   Replace the temporary package afterward at a higher generation if needed;
   activation rejects equal or older generations. Standalone never falls back
   to the feed. Wait through the
   five-minute boot hold. Confirm landscape orientation, both corner markers,
   and all six ink identities on the real panel; preview RGB is not pigment
   calibration. Record start/end time and serial completion, and confirm BUSY
   is idle. Wait at least five minutes after accepted completion before the
   next content change. Later, separately verify the 24-hour maintenance
   boundary; simulation does not establish panel longevity.
5. **Use diagnostics without over-reading them.** Host `-check` does not test
   port availability or reachability. Test `/status` from the intended trusted
   LAN; use a separate test feed and disposable frame for the 503 case, with
   the device disconnected. A 200 confirms only the host feed and selected
   file. Firmware polls `/frame`, so correlate its generic serial message with
   host logs and visible output. In feed mode, after cache commit, stop the host
   and confirm the last-good image remains; restart the host and check for a
   safe update after polling and cooldown. If BUSY remains active or the panel
   faults, stop refreshes and do not reset or power off until the waveform is
   idle. Never format storage or repeat an ambiguous provisioning write to
   clear a failure. For rollback, use the preserved device-specific recovery
   procedure only after the panel is idle.

Record board revision, selected mode, installed image hash, package generation
and digests (standalone), RTC trust decision, feed status (feed mode), refresh
times, panel photo, and any recovery action. Mark only observations made on
the device as hardware-verified.

For expanded symptoms and physical acceptance items, see the [firmware README](README.md#day-one-troubleshooting-and-rollback) and its [detailed physical checklist](README.md#detailed-physical-acceptance-checklist-all-pending).
