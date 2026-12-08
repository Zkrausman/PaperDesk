#!/usr/bin/env bash
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"
output="$root/.paperdesk/firmware-build"
mkdir -p "$output"
go run ./cmd/pack-frame -in samples/m3/local-agenda.png -out "$output/agenda.pdk" -replace
go run ./cmd/pack-frame -in samples/m3/landscape-crop-dither.png -out "$output/landscape.pdk" -replace
go run ./cmd/pack-frame -in samples/m2/gallery.png -out "$output/gallery.pdk" -replace
go run ./cmd/pack-frame -clear-for-storage -out "$output/storage-clear.pdk" -replace
flags=(-std=c++17 -Wall -Wextra -Werror -pedantic -O2)
if [ "${1:-}" = --sanitize ]; then flags+=(-fsanitize=address,undefined -fno-omit-frame-pointer); fi
g++ "${flags[@]}" firmware/e1002/src/core.cpp firmware/host/main.cpp -o "$output/paperdesk-host"
"$output/paperdesk-host" "$output/agenda.pdk" "$output/landscape.pdk" "$output/gallery.pdk" "$output/storage-clear.pdk"
