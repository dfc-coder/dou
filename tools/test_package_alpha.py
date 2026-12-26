"""Unit tests for release version validation, independent of Go and networking."""
import hashlib
import io
import json
import os
from pathlib import Path
import tarfile
import tempfile
import unittest
from unittest.mock import patch

import package_alpha
from package_alpha import release_version


class ReleaseVersionTest(unittest.TestCase):
    def test_development(self):
        self.assertEqual(release_version(""), "")

    def test_alpha(self):
        for value in ("v0.1.0-alpha.1", "v1.12.3-alpha.10"):
            with self.subTest(value=value):
                self.assertEqual(release_version(value), value)

    def test_reject_invalid_tags(self):
        for value in ("1.2.3", "v1.2.3", "v01.2.3-alpha.1",
                      "v1.2.3-alpha.01", "v1.2.3-alpha.1 extra",
                      "v1.2.3-alpha.1\n", "../v1.2.3-alpha.1"):
            with self.subTest(value=value), self.assertRaises(ValueError):
                release_version(value)


class PackageVersionIsolationTest(unittest.TestCase):
    def test_dependency_version_does_not_replace_alpha(self):
        for alpha in ("v0.1.0-alpha.1", ""):
            with self.subTest(alpha=alpha), tempfile.TemporaryDirectory() as work:
                root = Path(work)
                cache = root / "cache"
                goroot = root / "goroot"
                frontend_module = package_alpha.COMPILER_MODULE
                frontend_version = "v0.0.0-test"
                dependency = "example.com/dep"
                dependency_version = "v9.8.7"
                for directory in (
                    goroot,
                    package_alpha.module_cache_path(cache, frontend_module, frontend_version),
                    package_alpha.module_cache_path(cache, dependency, dependency_version),
                ):
                    directory.mkdir(parents=True)
                    (directory / "LICENSE").write_text("notice", encoding="utf-8")
                (root / "LICENSE").write_text("Dou license", encoding="utf-8")
                (root / "README.md").write_text("Dou", encoding="utf-8")
                pin_file = root / "internal/frontend/typescript_api.go"
                pin_file.parent.mkdir(parents=True)
                pin_file.write_text(f'TypeScriptCompilerCommit = "{"a" * 40}"', encoding="utf-8")

                def fake_go(*args, env):
                    if args[0] == "env":
                        return json.dumps({
                            "GOOS": "linux", "GOARCH": "amd64", "GOEXE": "",
                            "GOROOT": str(goroot), "GOMODCACHE": str(cache),
                        })
                    if args[0] == "build":
                        if alpha:
                            self.assertIn(f"-X main.version={alpha}", args)
                        else:
                            self.assertNotIn("-ldflags", args)
                        Path(args[args.index("-o") + 1]).write_bytes(b"runtime")
                        return ""
                    if args[0] == "install":
                        (Path(env["GOBIN"]) / "tsc").write_bytes(b"compiler")
                        return ""
                    if Path(args[-1]).name == "dou-tsc":
                        return f"mod {frontend_module} {frontend_version}\ndep {dependency} {dependency_version}"
                    return "build info"

                def fake_execute(args, **kwargs):
                    self.assertTrue(Path(args[0]).is_file())
                    self.assertNotIn("DOU_TYPESCRIPT_COMPILER", kwargs["env"])
                    if args[1] == "--version":
                        return f"dou version {alpha}\n"
                    self.assertEqual(args[1], "run")
                    return "42\n"

                with (
                    patch.object(package_alpha, "ROOT", root),
                    patch.object(package_alpha, "go", side_effect=fake_go),
                    patch.object(package_alpha, "urlopen", return_value=io.BytesIO(b"notice")),
                    patch.object(package_alpha.subprocess, "check_output", side_effect=fake_execute),
                    patch.dict(os.environ, {"DOU_RELEASE_VERSION": alpha, "DOU_TYPESCRIPT_COMPILER": "override"}),
                ):
                    package_alpha.package()

                name = f"dou-{alpha}-linux-amd64" if alpha else "dou-linux-amd64"
                archive = root / "dist" / f"{name}.tar.gz"
                self.assertTrue(archive.is_file())
                with tarfile.open(archive) as bundle:
                    info = bundle.extractfile("dou-linux-amd64/BUILD-INFO.txt")
                    self.assertIsNotNone(info)
                    self.assertIn(f"Release version: {alpha or 'development'}", info.read().decode())
                expected = hashlib.sha256(archive.read_bytes()).hexdigest()
                checksum = archive.with_name(archive.name + ".sha256")
                self.assertEqual(checksum.read_text().strip(), f"{expected}  {archive.name}")


if __name__ == "__main__":
    unittest.main()
