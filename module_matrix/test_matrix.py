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
    def test_intentional_parser_error_requires_the_negative_test(self):
        trace = """SCRIPT ERROR: Parse Error: Expected closing ")" after function parameters.
    at: GDScript::reload (res://tests/_gap_invalid.gd:1)
    GDScript backtrace (most recent call first):
        [0] execute_tool_direct (res://tests/mcp_test_adapter.gd:130)
        [1] test_create_script_validation_does_not_leave_a_broken_file (res://tests/test_gap_fill_tools.gd:84)
"""
        log = OK + trace
        self.assertEqual(matrix.classify("json", 0, log), "error")
        for name in ("justamcp", "justamcp_editor"):
            with self.subTest(name=name):
                self.assertEqual(matrix.classify(name, 0, log), "pass")
                for unexpected in (log.replace("_gap_invalid", "other"), log.replace("test_create", "other"),
                                   log + "SCRIPT ERROR: unexpected", log.replace("closing", "opening")):
                    self.assertEqual(matrix.classify(name, 0, unexpected), "error")
                self.assertEqual(matrix.classify(name, 1, log), "error")
                self.assertEqual(matrix.classify(name, None, log), "timeout")
                self.assertEqual(matrix.classify(name, 0, log + "handle_crash"), "crash")
                self.assertEqual(matrix.classify(name, 0, log.replace("None!", "1")), "fail (1)")

    def test_catalog_crash_is_scoped_to_the_exact_release_and_call(self):
        trace = "Catalog test (fixture): blazium_editor_state\nhandle_crash: Program crashed with signal 11"
        args = ["justamcp", "crash", "0.9.182", "Linux", matrix._EDITOR_182["Linux"], trace]
        self.assertEqual(matrix.known_failure(*args), 1228)
        for index, value in enumerate(["other", "timeout", "0.9.183", "Windows", "other", trace + "\n[FAIL] another"]):
            changed = args.copy()
            changed[index] = value
            self.assertIsNone(matrix.known_failure(*changed))
        for extra in ("\nSCRIPT ERROR: unexpected", "\nCatalog test (fixture): other"):
            self.assertIsNone(matrix.known_failure(*args[:-1], trace + extra))
        with patch.dict(matrix.PROJECTS, justamcp="changed"):
            self.assertIsNone(matrix.known_failure(*args))

    def test_client_undo_requires_all_three_exact_assertions(self):
        trace = """Tests Run: 154
Passing Asserts: 20074
[FAIL] Expected the existing JSON file to be updated (cannot make the client configuration private)
[FAIL] Client configuration was unchanged
[FAIL] Client configuration undo failed"""
        args = ["justamcp_editor", "fail (3)", "0.9.182", "Linux", matrix._EDITOR_182["Linux"]]
        self.assertEqual(matrix.known_failure(*args, trace), 1303)
        for changed in (trace.replace("undo", "another"), trace + "\n[FAIL] other", trace.replace("154", "153")):
            self.assertIsNone(matrix.known_failure(*args, changed))
        self.assertIsNone(matrix.known_failure(*args[:3], "Windows", matrix._EDITOR_182["Windows"], trace))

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
            self.assertEqual(timeouts, [240, 240])
            self.assertNotEqual(calls[0][1], calls[1][1])
            self.assertEqual(json.loads(Path("results/rows.json").read_text()),
                             {"justamcp": "pass", "justamcp_editor": "pass"})


if __name__ == "__main__":
    unittest.main()
