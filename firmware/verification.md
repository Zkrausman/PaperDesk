# Firmware verification boundaries

PaperDesk has three distinct verification layers: host/source tests, an optional target compile, and owner-supervised checks on a physical E1002. Keep their conclusions separate.

## Portable host simulation

Run `firmware/tools/host-tests.sh` for the portable firmware-core simulator. Add `--sanitize` to use the available address and undefined-behavior sanitizers. These tests exercise synthetic frame inputs, refresh policy, retry and last-good behavior, and simulated cache interruption.

The simulator does not model ESP32 radio conditions, panel electronics, real BUSY timing, board wiring, USB, battery draw, or LittleFS durability under actual power loss.

## Target compile

Use the pinned toolchain and build instructions in the [firmware guide](README.md). A successful target compile establishes that the selected source builds against that toolchain. It does not establish that the resulting image is safe to flash, fits the actual board's usable storage, or behaves correctly on a panel. Recheck the exact source revision before relying on a prior build result.

## Physical acceptance

Physical configuration, first boot, e-ink color and orientation, refresh timing, feed recovery, storage behavior, and rollback require the actual E1002 and owner supervision. Follow the [first power-on checklist](first-power-on.md). Do not treat an emulator screenshot, host simulator, or target compile as a completed device check.
