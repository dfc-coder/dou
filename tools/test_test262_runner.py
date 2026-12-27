import unittest
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest.mock import patch

import test262_runner as runner


class RunnerTest(unittest.TestCase):
    def test_metadata(self):
        source = "/*---\nflags: [async, generated]\nfeatures: [BigInt]\nnegative:\n  phase: parse\n  type: SyntaxError\n---*/"
        meta = runner.metadata(source)
        self.assertEqual(meta["flags"], ["async", "generated"])
        self.assertEqual(meta["negative"]["type"], "SyntaxError")
        self.assertIn("negative", runner.unsupported(meta, source, None))

    def test_strict_script_and_host_guards(self):
        for flag in ("raw", "noStrict", "CanBlockIsTrue"):
            self.assertIsNotNone(runner.unsupported({"flags": [flag]}, "", None))
        self.assertIsNotNone(runner.unsupported({}, "$262.createRealm();", None))
        self.assertIsNone(runner.unsupported({"features": ["BigInt"]}, "", None))
        self.assertEqual(runner.unsupported({}, "", "module graph"), "module graph")

    def test_source_kept_and_completions(self):
        body = "/*---\ndescription: example\n---*/\nassert(true);"
        for asynchronous in (False, True):
            result = runner.program(["// official harness"], body, asynchronous=asynchronous)
            self.assertIn(body, result)
            self.assertTrue(result.startswith('"use strict";'))
            self.assertEqual(runner.COMPLETE in result, not asynchronous)

    def test_result_classification(self):
        def outcome(code, stdout="", timeout=False, asynchronous=False):
            return runner.classify(runner.Execution(code, stdout, "", timeout), asynchronous)[0]
        self.assertEqual(outcome(0, runner.COMPLETE), "diagnostic_pass")
        self.assertEqual(outcome(0, runner.COMPLETE + "\n" + runner.COMPLETE), "diagnostic_fail")
        self.assertEqual(outcome(0), "diagnostic_fail")
        self.assertEqual(outcome(1, runner.COMPLETE), "diagnostic_fail")
        self.assertEqual(outcome(2), "limit_exceeded")
        self.assertEqual(outcome(None, timeout=True), "limit_exceeded")
        self.assertEqual(outcome(0, runner.ASYNC_COMPLETE, asynchronous=True), "diagnostic_pass")
        self.assertEqual(outcome(0, runner.ASYNC_COMPLETE + "\n" + runner.ASYNC_FAILURE, asynchronous=True), "diagnostic_fail")

    def test_path_validation(self):
        with TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "test.js").write_text("source", encoding="utf-8")
            self.assertEqual(runner.read_source(root, "test.js"), "source")
            for path in ("../other.js", "test.ts"):
                with self.assertRaises(ValueError):
                    runner.read_source(root, path)

    def test_harness_smoke_requires_intentional_failure(self):
        positive = runner.Execution(0, runner.COMPLETE, "")
        with patch.object(runner, "invoke", side_effect=[positive, positive]):
            self.assertFalse(runner.smoke(Path("dou"), [], False, 1)["ok"])
        with patch.object(runner, "invoke", side_effect=[positive, runner.Execution(1, "", "throw")]):
            self.assertTrue(runner.smoke(Path("dou"), [], False, 1)["ok"])

    def test_regression_gate(self):
        base = {"profile": runner.PROFILE, "test262_revision": "revision", "manifest_sha256": "manifest"}
        case = {"path": "x.js", "variant": "strict-adapted", "status": "diagnostic_pass"}
        report = {**base, "cases": [case]}
        self.assertEqual(runner.compare(report, report), [])
        failed = {**base, "cases": [{**case, "status": "unsupported"}]}
        self.assertEqual(runner.compare(report, failed), ["x.js (strict-adapted)"])
        with self.assertRaises(ValueError):
            runner.compare(report, {**failed, "manifest_sha256": "different"})

    def test_metadata_rejects_wrong_types(self):
        with self.assertRaises(ValueError):
            runner.metadata("/*---\nflags: async\n---*/")
        with self.assertRaises(ValueError):
            runner.metadata("no front matter")


if __name__ == "__main__":
    unittest.main()
