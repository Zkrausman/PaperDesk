import importlib.util
import posixpath
import re
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SPEC = importlib.util.spec_from_file_location("build_host_release", ROOT / "tools/build_host_release.py")
release = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(release)


class BundledDocumentationTests(unittest.TestCase):
    def bundle(self):
        with tempfile.TemporaryDirectory() as temp:
            goroot = Path(temp)
            (goroot / "LICENSE").write_text("Synthetic Go toolchain notice", encoding="utf-8")
            return release.bundled_docs(goroot)

    def test_distribution_contains_project_and_asset_notices_and_working_links(self):
        files = self.bundle()
        for name in (
            "LICENSE",
            "docs/README.md",
            "docs/assets-and-licensing.md",
            "internal/paperdesk/sky_assets/HYG-LICENSE.txt",
            "internal/paperdesk/sky_assets/ASTROPY-LICENSE.txt",
            "frontend/public/assets/font-licenses/inter.txt",
            "DATA-LICENSES/museum/193606.json",
            "DATA-LICENSES/museum/207816.json",
            "samples/m4/panel-check.png",
            "web/paperdesk-brand.png",
        ):
            self.assertIn(name, files)
        self.assertEqual(files["LICENSE"], (ROOT / "LICENSE").read_bytes())
        for name, body in files.items():
            if not name.endswith(".md"):
                continue
            text = body.decode("utf-8")
            links = re.findall(r"\[[^]]*\]\(([^)]+)\)", text)
            links += re.findall(r'<img\b[^>]*\bsrc=["\']([^"\']+)', text, re.I)
            for link in links:
                if link.startswith(("http://", "https://", "mailto:")):
                    continue
                target = link.split("#", 1)[0]
                if not target:
                    continue
                normalized = posixpath.normpath(posixpath.join(posixpath.dirname(name), target))
                self.assertTrue(
                    normalized in files or any(path.startswith(normalized.rstrip("/") + "/") for path in files),
                    f"{name}: unresolved package link {link} -> {normalized}",
                )

    def test_documentation_zip_is_byte_reproducible(self):
        files = self.bundle()
        with tempfile.TemporaryDirectory() as temp:
            first, second = Path(temp) / "first.zip", Path(temp) / "second.zip"
            release.archive(first, files, set())
            release.archive(second, files, set())
            self.assertEqual(first.read_bytes(), second.read_bytes())


if __name__ == "__main__":
    unittest.main()
