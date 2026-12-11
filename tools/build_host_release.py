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
    "paperdesk-standalone-bundle": "./cmd/standalone-bundle",
    "paperdesk-standalone-provision": "./cmd/standalone-provision",
}
SKY_FILES = (
    "ATTRIBUTION.md", "HYG-LICENSE.txt", "ASTROPY-LICENSE.txt",
    "stars.csv", "constellation-roman87.dat", "constellation-names.dat",
)
MUSEUM_RECORDS = (
    "36491.json", "436535.json", "56988.json", "437881.json", "10497.json",
    "435809.json", "55736.json", "36967.json", "36937.json", "45294.json",
    "762055.json", "697702.json", "918304.json", "918310.json", "193606.json",
    "207816.json", "56897.json", "56184.json", "36515.json", "55402.json",
    "10578.json", "57055.json",
)

def sha(data):
    return hashlib.sha256(data).hexdigest()

def git(*args):
    return subprocess.check_output(["git", *args], cwd=ROOT, text=True).strip()

def tracked_paths(*prefixes):
    raw = subprocess.check_output(["git", "ls-files", "-z", "--", *prefixes], cwd=ROOT)
    return [ROOT / os.fsdecode(path) for path in raw.split(b"\0") if path]

def environment(target):
    env = os.environ.copy()
    env.update(GOOS=target, GOARCH="amd64", GOAMD64="v1",
               CGO_ENABLED="0", GOTOOLCHAIN="local", GOENV="off",
               GOFLAGS="", GOPROXY="off", GOSUMDB="off")
    return env

def build(target, directory, modern=False):
    suffix = ".exe" if target == "windows" else ""
    directory.mkdir(parents=True)
    for name, package in COMMANDS.items():
        output = directory / (name + suffix)
        flags = ["go", "build", "-p", "2", "-mod=readonly", "-trimpath",
                 "-buildvcs=false", "-ldflags=-buildid="]
        if modern and name == "paperdesk":
            flags += ["-tags", "modernui"]
        subprocess.run(flags + ["-o", str(output), package],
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

def bundled_docs(goroot, modern=False):
    docs = {
        "LICENSE": (ROOT / "LICENSE").read_bytes(),
        "CONTRIBUTING.md": (ROOT / "CONTRIBUTING.md").read_bytes(),
        "README.md": (ROOT / "README.md").read_bytes(),
        "HOST-SETUP.md": (
            b"# PaperDesk host setup\n\n"
            b"See the complete [host setup guide](docs/host-setup.md).\n"
        ),
        "web/paperdesk-brand.png": (ROOT / "web/paperdesk-brand.png").read_bytes(),
    }
    for path in tracked_paths("docs", "firmware"):
        if path.suffix.lower() == ".md":
            docs[path.relative_to(ROOT).as_posix()] = path.read_bytes()
    for path in tracked_paths("samples"):
        if path.is_file():
            docs[path.relative_to(ROOT).as_posix()] = path.read_bytes()
    icon_root = ROOT / "frontend" / "public" / "icons"
    for target, source in (("PaperDesk-logo.png", "brand.png"),
                           ("PaperDesk.ico", "favicon.ico"),
                           ("PaperDesk-256.png", "icon-256.png"),
                           ("PaperDesk-512.png", "icon-512.png")):
        docs["icons/" + target] = (icon_root / source).read_bytes()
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
        data = (ROOT / "internal/paperdesk/sky_assets" / name).read_bytes()
        docs["DATA-LICENSES/sky/" + name] = data
        docs["internal/paperdesk/sky_assets/" + name] = data
    for name in MUSEUM_RECORDS:
        data = (ROOT / "internal/paperdesk/museum_assets" / name).read_bytes()
        docs["DATA-LICENSES/museum/" + name] = data
        docs["internal/paperdesk/museum_assets/" + name] = data
    for name in ("inter", "space-grotesk", "jetbrains-mono"):
        notice = (ROOT / "frontend/public/assets/font-licenses" / (name + ".txt")).read_bytes()
        docs["frontend/public/assets/font-licenses/" + name + ".txt"] = notice
        docs["DATA-LICENSES/frontend/fonts/" + name + ".txt"] = notice
    if modern:
        frontend = ROOT / "frontend"
        lock = (frontend / "package-lock.json").read_bytes()
        docs["DATA-LICENSES/frontend/package-lock.json"] = lock
        # Include notices for all installed locked non-dev entries (a
        # conservative superset of the JS runtime bundle). An absent peer
        # or optional entry is not redistributed as installed code.
        included, absent = [], []
        for rel, info in sorted(json.loads(lock)["packages"].items()):
            if not rel or info.get("dev"):
                continue
            folder = frontend / rel
            if not folder.is_dir():
                absent.append(rel)
                continue
            meta = json.loads((folder / "package.json").read_text())
            if info.get("version") != meta.get("version"):
                raise SystemExit("Installed frontend dependency differs from lockfile.")
            notices = [f for f in folder.iterdir() if f.is_file() and
                       f.name.upper().startswith(("LICENSE", "LICENCE", "COPYING", "NOTICE"))]
            if not notices:
                raise SystemExit("Installed frontend dependency is missing its license notice.")
            for f in sorted(notices):
                docs[f"DATA-LICENSES/frontend/{rel}/{f.name}"] = f.read_bytes()
            included.append(rel)
        docs["DATA-LICENSES/frontend/NOTICE-INDEX.json"] = (
            json.dumps({"installedLockedNonDevEntries": included,
                        "absentLockedNonDevEntries": absent}, indent=2) + "\n"
        ).encode()
    return docs

def frontend_receipt():
    dist = ROOT / "frontend" / "dist"
    for required in ("index.html", "manifest.webmanifest", "sw.js"):
        if not (dist / required).is_file():
            raise SystemExit("Build the current Next Studio bundle before --modern packaging.")
    if b"PAPERDESK_STYLE_NONCE" not in (dist / "index.html").read_bytes():
        raise SystemExit("Next Studio production shell is invalid.")
    return {f.relative_to(dist).as_posix(): {"sha256": sha(f.read_bytes()), "bytes": f.stat().st_size}
            for f in sorted(dist.rglob("*")) if f.is_file()}

def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--milestone", default="m14", help="archive label, e.g. m19")
    ap.add_argument("--out", type=Path, help="default: .paperdesk/releases/<milestone>")
    ap.add_argument("--verify", action="store_true")
    ap.add_argument("--modern", action="store_true", help="embed already-built Next Studio; classic root remains available")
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
    docs = bundled_docs(goroot, args.modern)
    front = frontend_receipt() if args.modern else None
    manifest = {"version": 1, "milestone": args.milestone, "commit": commit, "go": version,
                "buildFlags": "-p 2 -mod=readonly -trimpath -buildvcs=false -ldflags=-buildid=",
                "modernStudio": args.modern,
                "reproducibilityChecked": args.verify, "targets": {}}
    if front is not None:
        manifest["frontendAssets"] = front
        manifest["editorBuildTag"] = "modernui"
    with tempfile.TemporaryDirectory(prefix="host-build-", dir=out) as temp:
        stage = Path(temp)
        for target in ("linux", "windows"):
            name = target + "-amd64"
            bins = build(target, stage / (name + "-first"), args.modern)
            if args.verify:
                repeat = build(target, stage / (name + "-second"), args.modern)
                if bins != repeat:
                    raise SystemExit(f"Non-reproducible binaries: {name}")
            files = dict(docs, **bins)
            files["BUILD.txt"] = f"PaperDesk {args.milestone.upper()}\nCommit: {commit}\n{version}\nTarget: {name}\nEditor: {'modernui + classic' if args.modern else 'classic'}\n".encode()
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
    if front is not None and front != frontend_receipt():
        raise SystemExit("Frontend output changed during packaging.")
    publish(out / "manifest.json", (json.dumps(manifest, indent=2) + "\n").encode())
    print(out / "manifest.json", flush=True)

if __name__ == "__main__":
    main()
