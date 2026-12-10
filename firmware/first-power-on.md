# E1002 first power-on checklist

**Physical E1002 acceptance is pending.** Source tests, host simulation, and target compilation are useful preparation, but do not verify the board, panel, radio, RTC, USB path, or flash durability.

| Feature | Source/host evidence can establish | Physical check still required |
|---|---|---|
| Configuration modes | Default-off flags, validation, local provisioner and host simulator behavior | Correct board, real Wi-Fi/USB setup, button timing, and safe transfer |
| Persistent schedule | Static UTC schedule selection, fallback rules, journal logic, and simulated restart | Actual LittleFS capacity, power-loss behavior, RTC trust, and offline reboot |
| Six-ink display | Frame dimensions, palette indices, render adapter, and host refresh policy | Orientation, pigments, BUSY timing, full refresh, hibernation, and image quality |
| Feed diagnostics | Host `-check` and `/status` response behavior | Device polling, visible update, and recovery on the real LAN |
| Safe recovery | No automatic format, last-good logic, read-only inspect, and simulator cases | Stock backup/restore, serial recovery, flash layout, and panel-safe rollback |

## Before powering on

1. Confirm the hardware is a Seeed reTerminal E1002 and record its board revision and existing firmware. Follow the official [E1002 guide](https://wiki.seeedstudio.com/getting_started_with_reterminal_e1002/) and [firmware guide](README.md).
2. Preserve the factory firmware/settings and recovery instructions before changing anything. Compare the intended partition layout with the actual board. Do not use a full-chip erase as a routine setup step.
3. Keep the microSD slot empty for the initial PaperDesk acceptance. The current firmware does not use SD storage.
4. Choose one mode. The read-only Wi-Fi feed is the default. Standalone provisioning is a separate compile-time option; it has no feed fallback. Keep credentials and per-device keys in ignored local files, never in source control or a public report.

## First boot and configuration

5. Boot with the existing firmware first when practical, confirm the screen and buttons respond, and note any pre-existing issue before testing a candidate.
6. For feed mode, validate inputs with `device-feed -check`, then start the feed on an explicitly selected trusted LAN address with a private token file. `-check` does not establish reachability. PaperDesk has no admin endpoint or device discovery service.
7. For standalone mode, begin with the package inspection path. Use a separate explicitly approved boot for activation. Compare the returned generation and digests with the local package receipt. After the display is idle, reboot and inspect again; reconcile any missing or changed receipt before retrying. Do not format or repeat an ambiguous write.
8. Disconnect the host and reboot to check whether the configured static schedule and fallback work without USB. The schedule is UTC based; it does not run calendars, weather, or other dynamic providers on the MCU. Treat an untrusted clock as untrusted and expect the configured fallback.

## Display and recovery checks

9. With the panel idle, display [`panel-check.png`](../samples/m4/panel-check.png). Confirm landscape orientation, corner markers, all six ink identities, and a completed full refresh. Preview RGB values are not pigment calibration.
10. Measure full-refresh and BUSY timing on the device. Respect the five-minute minimum spacing and the 24-hour maintenance policy. If BUSY stays active or a panel fault appears, stop issuing refreshes; do not repeatedly reset or interrupt an in-progress waveform.
11. Exercise feed loss and recovery with a synthetic frame. Confirm the last-good image remains visible, retries back off, and reconnect offers a valid update. Host `/status` 200/401/503 responses describe the host feed only; firmware requests `/frame` and reports a generic fetch error.
12. Test storage recovery or power interruption only under an approved plan and while the panel is idle. Never infer physical flash durability from the host simulator. Verify the vendor-supported stock rollback path before using it.

Record only hardware observations as hardware-verified. Keep photos and device logs free of credentials, private frame content, and keys. The [firmware troubleshooting guide](README.md#day-one-troubleshooting-and-rollback) and [acceptance matrix](../docs/bug-bash-matrix.md) give the broader review scope.
