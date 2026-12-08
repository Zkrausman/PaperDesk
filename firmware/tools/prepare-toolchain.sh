#!/usr/bin/env bash
# Official pinned Linux x86-64 toolchain, confined to ignored repo-local storage.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
tool="$root/.paperdesk/toolchain"
mkdir -p "$tool"/{bin,data,downloads,user/libraries,cache}
archive="$tool/downloads/arduino-cli_1.6.0_Linux_64bit.tar.gz"
if [ ! -f "$archive" ]; then
  curl -fL --connect-timeout 15 --max-time 180 -o "$archive" https://github.com/arduino/arduino-cli/releases/download/v1.6.0/arduino-cli_1.6.0_Linux_64bit.tar.gz
fi
printf '%s  %s\n' 321ee249f44c78053234fec0f36101092bc6021bf24939e15e0cc2449c5ed250 "$archive" | sha256sum -c -
tar -xzf "$archive" -C "$tool/bin" arduino-cli LICENSE.txt
python3 - "$tool" <<'PY'
import json,sys
from pathlib import Path
p=Path(sys.argv[1])
# JSON is a subset of YAML; quoting paths also handles spaces safely.
config={'board_manager':{'additional_urls':['https://espressif.github.io/arduino-esp32/package_esp32_index.json']},'directories':{'data':str(p/'data'),'downloads':str(p/'downloads'),'user':str(p/'user')},'build_cache':{'path':str(p/'cache')},'metrics':{'enabled':False}}
(p/'arduino-cli.yaml').write_text(json.dumps(config,indent=2)+'\n')
PY
cli="$tool/bin/arduino-cli"
config="$tool/arduino-cli.yaml"
"$cli" --config-file "$config" version
"$cli" --config-file "$config" core update-index
"$cli" --config-file "$config" core install esp32:esp32@3.3.10
checkout_pin() {
  local name=$1 url=$2 commit=$3
  local destination="$tool/user/libraries/$name"
  if [ ! -d "$destination/.git" ]; then
    git clone --no-checkout --filter=blob:none "$url" "$destination"
    git -C "$destination" checkout --detach "$commit"
  fi
  if [ "$(git -C "$destination" rev-parse HEAD)" != "$commit" ] || [ -n "$(git -C "$destination" status --porcelain)" ]; then
    printf 'Refusing to change unexpected library checkout: %s\n' "$name" >&2
    exit 1
  fi
  printf 'Pinned %s %s\n' "$name" "$commit"
}
checkout_pin Seeed_GxEPD2 https://github.com/Seeed-Projects/Seeed_GxEPD2.git 1100ea37c16b910fd79152f4250c13d802b9c20b
checkout_pin Adafruit_GFX_Library https://github.com/adafruit/Adafruit-GFX-Library.git e4df4cc64f6542744fbc95aa0aa909aa1b94de16
checkout_pin Adafruit_BusIO https://github.com/adafruit/Adafruit_BusIO.git 3b8364267c3ee6e16bad91bc2101aefbd5b5915f
