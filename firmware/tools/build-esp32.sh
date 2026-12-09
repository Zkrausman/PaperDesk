#!/usr/bin/env bash
# Compile only; never uploads, flashes, opens serial or prints private config.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
tool="$root/.paperdesk/toolchain"
output="$root/.paperdesk/firmware-build"
cli="$tool/bin/arduino-cli"
config="$tool/arduino-cli.yaml"
mode=${1:-unconfigured}
sketch="$root/firmware/e1002"
if [ "$#" -gt 1 ] || { [ "$mode" != unconfigured ] && [ "$mode" != --configured ]; }; then
  printf 'Usage: %s [--configured]\n' "$0" >&2; exit 2
fi
if [ ! -x "$cli" ] || [ ! -f "$config" ]; then
  printf 'Run firmware/tools/prepare-toolchain.sh first.\n' >&2; exit 1
fi
"$cli" --config-file "$config" version | grep -F 'Version: 1.6.0' >/dev/null
"$cli" --config-file "$config" core list | grep -E '^esp32:esp32[[:space:]]+3\.3\.10[[:space:]]' >/dev/null
for pin in 'Seeed_GxEPD2 1100ea37c16b910fd79152f4250c13d802b9c20b' 'Adafruit_GFX_Library e4df4cc64f6542744fbc95aa0aa909aa1b94de16' 'Adafruit_BusIO 3b8364267c3ee6e16bad91bc2101aefbd5b5915f'; do
  name=${pin%% *}; commit=${pin#* }; directory="$tool/user/libraries/$name"
  if [ "$(git -C "$directory" rev-parse HEAD)" != "$commit" ] || [ -n "$(git -C "$directory" status --porcelain)" ]; then
    printf 'Library pin differs: %s\n' "$name" >&2; exit 1
  fi
done
fqbn='esp32:esp32:esp32s3:FlashSize=32M,FlashMode=qio,PSRAM=opi,PartitionScheme=app5M_little24M_32MB,CDCOnBoot=cdc,UploadSpeed=115200,DebugLevel=none'
# Arduino CLI may additionally export into <sketch>/build even with an
# explicit output directory. Stage only our known source files inside the
# ignored output tree, so neither proof nor configured binaries enter the
# repository's source directory.
stage_sketch() {
  local destination=$1
  mkdir -p "$destination/src"
  cp "$sketch/e1002.ino" "$sketch/private_config.example.h" "$destination/"
  cp "$sketch/src/core.cpp" "$sketch/src/core.hpp" "$sketch/src/device.cpp" "$sketch/src/device.hpp" \
    "$sketch/src/standalone.cpp" "$sketch/src/standalone.hpp" \
    "$sketch/src/standalone_device.cpp" "$sketch/src/standalone_device.hpp" \
    "$sketch/src/provision.cpp" "$sketch/src/provision.hpp" \
    "$sketch/src/provision_device.cpp" "$sketch/src/provision_device.hpp" "$destination/src/"
}
if [ "$mode" = --configured ]; then
  if [ ! -f "$sketch/private_config.h" ] || [ -e "$sketch/src/private_config.h" ]; then
    printf 'Create only firmware/e1002/private_config.h from the example first.\n' >&2; exit 1
  fi
  # Configured build errors can echo an offending C string literal. Suppress
  # all compiler output, and keep the secret-bearing artifacts private.
  umask 077
  mkdir -p "$output/private-artifacts" "$output/private-esp32" "$output/private-sketch"
  chmod 700 "$output/private-artifacts" "$output/private-esp32" "$output/private-sketch"
  staged="$output/private-sketch/e1002"
  stage_sketch "$staged"
  cp "$sketch/private_config.h" "$staged/private_config.h"
  chmod 600 "$staged/private_config.h"
  if ! "$cli" --config-file "$config" compile --fqbn "$fqbn" --jobs 4 --build-path "$output/private-esp32" --output-dir "$output/private-artifacts" "$staged" >/dev/null 2>&1; then
    printf 'Configured compile failed (diagnostics suppressed to avoid printing secrets). Check local config syntax and dependencies.\n' >&2; exit 1
  fi
  printf 'Configured private firmware built in .paperdesk/firmware-build/private-artifacts (never share or commit).\n'
else
  if [ -e "$sketch/private_config.h" ] || [ -e "$sketch/src/private_config.h" ]; then
    printf 'Private config present; use --configured. Refusing to overwrite unconfigured proof.\n' >&2; exit 1
  fi
  mkdir -p "$output/artifacts" "$output/esp32"
  staged="$output/unconfigured-sketch/e1002"
  if [ -e "$staged/private_config.h" ] || [ -e "$staged/src/private_config.h" ]; then
    printf 'Unexpected private config in unconfigured staging; refusing build.\n' >&2; exit 1
  fi
  stage_sketch "$staged"
  "$cli" --config-file "$config" compile --fqbn "$fqbn" --jobs 4 --build-path "$output/esp32" --output-dir "$output/artifacts" "$staged"
  sha256sum "$output/artifacts/e1002.ino.bin" "$output/artifacts/e1002.ino.merged.bin"
fi
