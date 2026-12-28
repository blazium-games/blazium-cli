import contextlib
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import matrix


OK = """AUTOWORK TEST SUMMARY
Tests Run: 4
Passing Asserts: 6
Failing Asserts: None!
"""


class ClassifyTest(unittest.TestCase):
    def test_clean(self):
        self.assertEqual(matrix.classify("json", 0, OK), "pass")
        self.assertEqual(matrix.classify("analytics", 0, "All analytics_module_test checks passed."), "pass")

    def test_missing_or_empty(self):
        self.assertEqual(matrix.classify("json", 0, ""), "no summary")
        self.assertEqual(matrix.classify("json", 0, OK.replace("Run: 4", "Run: 0")), "no summary")

    def test_execution_failure_overrides_assertions(self):
        self.assertEqual(matrix.classify("json", None, OK), "timeout")
        self.assertEqual(matrix.classify("json", -11, OK), "crash")
        self.assertEqual(matrix.classify("json", 0xC0000005, OK), "crash")
        self.assertEqual(matrix.classify("json", 0, OK + "SCRIPT ERROR: parse failed"), "error")

    def test_failed_asserts_even_if_process_exits_zero(self):
        self.assertEqual(matrix.classify("warcry", 0, OK.replace("None!", "3")), "fail (3)")


class CatalogModes(unittest.TestCase):
    def test_client_configuration_redaction(self):
        self.assertEqual(matrix.public_log("Bearer fixture-123 jamcp-test"), "[redacted] [redacted]")
        self.assertEqual(matrix.public_log("assertion failed"), "assertion failed")

    def test_independent_project_copies(self):
        calls = []
        timeouts = []

        class Process:
            def wait(self, timeout):
                timeouts.append(timeout)
                return 0

        def launch(cmd, *, cwd, env, stdout, **kwargs):
            marker = cwd / "state"
            self.assertEqual(marker.read_text(), "fresh")
            marker.write_text("used")
            calls.append(("--editor" in cmd, env["HOME"]))
            stdout.write(OK.encode())
            return Process()

        with tempfile.TemporaryDirectory() as temp, contextlib.chdir(temp):
            Path("editor").mkdir()
            Path("editor/BlaziumEditor").touch()
            Path("projects/justamcp").mkdir(parents=True)
            Path("projects/justamcp/state").write_text("fresh")
            Path("results").mkdir()
            with patch.object(matrix, "PROJECTS", {"justamcp": "abc"}), patch.object(
                matrix.subprocess, "Popen", side_effect=launch
            ):
                matrix.test()
            self.assertEqual([mode for mode, _ in calls], [False, True])
            self.assertEqual(timeouts, [60, 240])
            self.assertNotEqual(calls[0][1], calls[1][1])
            self.assertEqual(json.loads(Path("results/rows.json").read_text()),
                             {"justamcp": "pass", "justamcp_editor": "pass"})


if __name__ == "__main__":
    unittest.main()
