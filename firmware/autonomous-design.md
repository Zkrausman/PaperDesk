# E1002 standalone mode: design and limits

PaperDesk's standalone mode is an experimental path for a device that keeps displaying a small, pre-rendered schedule after the host is disconnected. Physical E1002 acceptance remains pending. This guide describes the design boundary; it is not evidence of panel, USB, RTC, or flash behavior.

## Operating modes

The firmware has two separate modes:

- **Read-only feed:** the default mode polls a host feed for a validated six-ink frame. It does not upload workspace data or expose a device administration service.
- **Standalone:** an opt-in compile-time mode uses a locally provisioned bundle and schedule. It keeps Wi-Fi off and has no feed fallback. A trusted clock is needed for scheduled selection; otherwise the configured fallback is used.

Standalone content is static. It does not run the browser editor, import calendars, fetch weather, or contact a remote service. Create and preview artwork on the host, then package supported frames for the device.

## Package and schedule model

The host package contains bounded frame data and schedule metadata. Frames use the existing PDK1 format: a 20-byte header plus 192,000 bytes of packed six-ink pixels, for 192,020 bytes per 800×480 frame. The package and schedule use versioned records with integrity checks and generation numbers.

The schedule uses UTC anchors, static slots, dwell values, and an explicit fallback. A newer package must have a higher generation. Inspection is read-only; activation is a separate local USB operation. An ambiguous result must be reconciled by inspection before another activation attempt.

## Storage and recovery constraints

The current target description uses a dual application layout and a LittleFS-capable data partition. Its configured geometry is a candidate build layout, not proof of the flash or usable free space in any physical unit. Measure the actual board and mounted filesystem before relying on capacity.

Storage updates are designed to preserve the last confirmed state across interrupted writes. The device must not auto-format user storage to make setup easier. Keep the previous valid package until the replacement is confirmed, and reserve space for recovery and existing data. A simulated interrupted journal write does not establish hardware power-loss durability.

Routine operation must preserve panel safety: only one refresh at a time, full-refresh spacing, a latched BUSY fault, conservative retry behavior, and last-good content. Never force a refresh or interrupt an active waveform to complete a software transaction.

## Security and key handling

Provisioning is local and explicit. Keep per-device keys and network credentials in ignored local configuration. Never put them in tracked fixtures, package examples, serial logs, or receipts. The standalone mode has no cloud service, public provisioning endpoint, or USB auto-discovery.

For feed mode, use a trusted private LAN and a local token file. The host `/status` route reports host-feed state only; it does not prove that a device polled `/frame` or refreshed its display.

## Verification layers

| Layer | Can establish | Cannot establish |
|---|---|---|
| Go and portable C++ tests | Package validation, schedule decisions, journal logic, retry policy, and simulated interruption behavior | ESP32 VFS semantics, real flash durability, or panel output |
| Target compile | Selected source compiles against the pinned ESP32 toolchain | Fit in a particular board's usable storage, safe flashing, or hardware behavior |
| Physical E1002 check | Observed behavior for the tested board and conditions | Behavior for untested board revisions, power states, or environmental conditions |

Use the [firmware verification guide](verification.md), [first power-on checklist](first-power-on.md), and [acceptance matrix](../docs/bug-bash-matrix.md). Physical configuration, power-loss testing, and display qualification require owner supervision.
