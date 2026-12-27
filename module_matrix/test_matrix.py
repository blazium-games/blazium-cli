import unittest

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


if __name__ == "__main__":
    unittest.main()
