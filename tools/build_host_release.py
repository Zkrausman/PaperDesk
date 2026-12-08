#!/usr/bin/env python3
"""Deterministic local x64 host packages; no uploads, no dependency installs.

Run in a clean Git checkout. Builds with the already installed Go toolchain.
Optional --verify builds each executable again and checks bytes, and builds
the ZIP twice from identical inputs. Output is ignored/private by default.
"""
import argparse
import hashlib
import json
import os
import re
from pathlib import Path
import subprocess
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
COMMANDS = {
    "paperdesk": ".",
    "paperdesk-pack-frame": "./cmd/pack-frame",
    "paperdesk-device-feed": "./cmd/device-feed",
    "paperdesk-office-preview": "./cmd/office-preview",
    "paperdesk-sky-preview": "./cmd/sky-preview",
}
SKY_FILES = (
    "ATTRIBUTION.md", "HYG-LICENSE.txt", "ASTROPY-LICENSE.txt",
    "stars.csv", "constellation-roman87.dat", "constellation-names.dat",
)
MUSEUM_RECORDS = ("36491.json", "436535.json", "56988.json", "437881.json", "10497.json", "435809.json", "55736.json", "36967.json", "36937.json", "45294.json", "762055.json", "697702.json", "918304.json", "918310.json", "2002695502.json", "2011645257.json", "56897.json", "56184.json", "36515.json", "55402.json", "10578.json", "57055.json")

def sha(data):
    return hashlib.sha256(data).hexdigest()

def git(*args):
    return subprocess.check_output(["git", *args], cwd=ROOT, text=True).strip()

def environment(target):
    env = os.environ.copy()
    env.update(GOOS=target, GOARCH="amd64", GOAMD64="v1",
               CGO_ENABLED="0", GOTOOLCHAIN="local", GOENV="off",
               GOFLAGS="", GOPROXY="off", GOSUMDB="off")
    return env

def build(target, directory):
    suffix = ".exe" if target == "windows" else ""
    directory.mkdir(parents=True)
    for name, package in COMMANDS.items():
        output = directory / (name + suffix)
        subprocess.run(["go", "build", "-mod=readonly", "-trimpath",
                        "-buildvcs=false", "-ldflags=-buildid=",
                        "-o", str(output), package],
                       cwd=ROOT, env=environment(target), check=True)
    return {p.name: p.read_bytes() for p in sorted(directory.iterdir())}

def archive(path, files, executables):
    with zipfile.ZipFile(path, "w", compression=zipfile.ZIP_DEFLATED,
                         compresslevel=9) as z:
        for name, data in sorted(files.items()):
            info = zipfile.ZipInfo(name, date_time=(1980, 1, 1, 0, 0, 0))
            info.create_system = 3
            mode = 0o100755 if name in executables else 0o100644
            info.external_attr = mode << 16
            z.writestr(info, data, compress_type=zipfile.ZIP_DEFLATED,
                       compresslevel=9)

def publish(path, data, executable=False):
    path.parent.mkdir(parents=True, exist_ok=True)
    if path.exists():
        if not path.is_file() or path.read_bytes() != data:
            raise FileExistsError(f"refusing to replace {path}")
        return
    with path.open("xb") as f:
        f.write(data)
    path.chmod(0o700 if executable else 0o600)

def bundled_docs(goroot):
    docs = {
        "HOST-SETUP.md": (ROOT / "docs/host-setup.md").read_bytes(),
        "README.md": (ROOT / "README.md").read_bytes(),
        "firmware/README.md": (ROOT / "firmware/README.md").read_bytes(),
    }
    # Distribution-packaged Go may place the complete license notices under
    # /usr/share/doc instead of the GOROOT root. Do not download or omit them.
    if (goroot / "LICENSE").is_file():
        docs["DATA-LICENSES/Go-LICENSE.txt"] = (goroot / "LICENSE").read_bytes()
    else:
        copyright_path = Path("/usr/share/doc") / (goroot.name.replace("go-", "golang-", 1) + "-go") / "copyright"
        if not copyright_path.is_file():
            raise SystemExit("Go distribution license notices not found; use a complete licensed toolchain.")
        docs["DATA-LICENSES/Go-distribution-copyright.txt"] = copyright_path.read_bytes()
    if (goroot / "PATENTS").is_file():
        docs["DATA-LICENSES/Go-PATENTS.txt"] = (goroot / "PATENTS").read_bytes()
    for name in SKY_FILES:
        docs["DATA-LICENSES/sky/" + name] = (ROOT / "internal/paperdesk/sky_assets" / name).read_bytes()
    for name in MUSEUM_RECORDS:
        docs["DATA-LICENSES/museum/" + name] = (ROOT / "internal/paperdesk/museum_assets" / name).read_bytes()
    return docs

def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--milestone", default="m14", help="archive label, e.g. m19")
    ap.add_argument("--out", type=Path, help="default: .paperdesk/releases/<milestone>")
    ap.add_argument("--verify", action="store_true")
    args = ap.parse_args()
    if git("status", "--porcelain", "--untracked-files=all"):
        raise SystemExit("Release packaging requires a clean Git checkout.")
    if not re.fullmatch(r"m[0-9]{1,3}", args.milestone):
        raise SystemExit("Invalid milestone label; expected mNN.")
    out = (args.out or ROOT / ".paperdesk/releases" / args.milestone).resolve()
    out.mkdir(parents=True, exist_ok=True, mode=0o700)
    commit = git("rev-parse", "HEAD")
    env = environment("linux")
    version = subprocess.check_output(["go", "version"], cwd=ROOT, env=env, text=True).strip()
    goroot = Path(subprocess.check_output(["go", "env", "GOROOT"], cwd=ROOT, env=env, text=True).strip())
    docs = bundled_docs(goroot)
    manifest = {"version": 1, "milestone": args.milestone, "commit": commit, "go": version,
                "buildFlags": "-mod=readonly -trimpath -buildvcs=false -ldflags=-buildid=",
                "reproducibilityChecked": args.verify, "targets": {}}
    with tempfile.TemporaryDirectory(prefix="host-build-", dir=out) as temp:
        stage = Path(temp)
        for target in ("linux", "windows"):
            name = target + "-amd64"
            bins = build(target, stage / (name + "-first"))
            if args.verify:
                repeat = build(target, stage / (name + "-second"))
                if bins != repeat:
                    raise SystemExit(f"Non-reproducible binaries: {name}")
            files = dict(docs, **bins)
            files["BUILD.txt"] = f"PaperDesk {args.milestone.upper()}\nCommit: {commit}\n{version}\nTarget: {name}\n".encode()
            files["SHA256SUMS.txt"] = "".join(f"{sha(data)}  {key}\n" for key, data in sorted(files.items())).encode()
            zipname = f"paperdesk-{args.milestone}-{name}.zip"
            path = stage / zipname
            archive(path, files, set(bins))
            zipped = path.read_bytes()
            if args.verify:
                repeatzip = stage / ("repeat-" + zipname)
                archive(repeatzip, files, set(bins))
                if zipped != repeatzip.read_bytes():
                    raise SystemExit(f"Non-reproducible archive: {name}")
            publish(out / zipname, zipped)
            for fn, data in bins.items():
                publish(out / name / fn, data, executable=True)
            manifest["targets"][name] = {
                "archive": zipname, "archiveSha256": sha(zipped),
                "archiveBytes": len(zipped), "binaries": {
                    fn: {"sha256": sha(data), "bytes": len(data)}
                    for fn, data in bins.items()
                }}
            print(f"{name}: {zipname} ({len(zipped)} bytes) SHA-256 {sha(zipped)}", flush=True)
    publish(out / "manifest.json", (json.dumps(manifest, indent=2) + "\n").encode())
    print(out / "manifest.json", flush=True)

if __name__ == "__main__":
    main()
