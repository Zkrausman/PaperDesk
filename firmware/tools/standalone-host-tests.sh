#!/usr/bin/env bash
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"
mkdir -p .paperdesk/standalone-host
out=$(mktemp -d .paperdesk/standalone-host/run.XXXXXX)
# Synthetic timeless two-ink frames. No host configuration or personal data.
python3 - "$out" <<'PY'
import pathlib, struct, sys, zlib
out = pathlib.Path(sys.argv[1])
for name, ink in (("a",0x11),("b",0x44)):
    pixels = bytes([ink])*192000
    header = struct.pack(">4sBBHHHII",b"PDK1",1,1,800,480,0,len(pixels),zlib.crc32(pixels))
    (out / (name+".pdk")).write_bytes(header+pixels)
for i in range(20):
    pixels = bytes([i//6*16+i%6])+bytes([0x11])*191999
    header = struct.pack(">4sBBHHHII",b"PDK1",1,1,800,480,0,len(pixels),zlib.crc32(pixels))
    (out / (f"max{i}.pdk")).write_bytes(header+pixels)
PY
for generation in 1 2 3; do
    a="$out/a.pdk"; b="$out/b.pdk"
    if [[ "$generation" == 2 ]]; then a="$out/b.pdk"; b="$out/a.pdk"; fi
    go run -p 1 ./cmd/standalone-bundle -repeat-static -frame "$a" -frame "$b" -fallback "$a" \
        -anchor 2026-12-09T18:00:00Z -generation "$generation" -dwells 5,10 \
        -out "$out/g$generation.pdp" > "$out/g$generation.json"
done
frames=()
for i in $(seq 0 31); do frames+=(-frame "$out/max$((i%20)).pdk"); done
go run -p 1 ./cmd/standalone-bundle -repeat-static "${frames[@]}" -fallback "$out/max0.pdk" \
    -anchor 2026-12-09T18:00:00Z -generation 4 -interval 5 \
    -out "$out/max.pdp" > "$out/max.json"
python3 firmware/host/provision_fixtures.py "$out"
g++ -std=c++17 -Wall -Wextra -Werror -pedantic -O2 \
    firmware/e1002/src/core.cpp firmware/e1002/src/standalone.cpp firmware/e1002/src/provision.cpp firmware/host/standalone.cpp -o "$out/test"
"$out/test" "$out/g1.pdp" "$out/g2.pdp" "$out/g3.pdp" "$out/max.pdp" "$out"
PAPERDESK_PROVISION_CPP_TEST="$root/$out/test" go test -p 1 -count=1 ./internal/provision -run '^TestActualGoClientPortableCPP$'
printf 'Evidence directory: %s\n' "$out"
