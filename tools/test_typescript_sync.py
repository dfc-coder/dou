import unittest
from unittest.mock import patch

import typescript_sync as sync

A, B, C = "a" * 40, "b" * 40, "c" * 40


class SyncTests(unittest.TestCase):
    def test_branch_is_deterministic_and_validates_shas(self):
        self.assertEqual(sync.branch_name(A, B), "sync/upstream-aaaaaaaaaaaa-bbbbbbbbbbbb")
        with self.assertRaises(ValueError):
            sync.branch_name("main", B)

    def test_go_directive(self):
        module = "module github.com/microsoft/TypeScript/tsc\n\ngo 1.27.1\n"
        self.assertEqual(sync.go_version(module), "1.27.x")
        with self.assertRaises(ValueError):
            sync.go_version("module example.org/other\ngo 1.27\n")

    def test_ancestry(self):
        comparison = {"merge_base_commit": {"sha": A}}
        self.assertTrue(sync.is_ancestor(comparison, A))
        self.assertFalse(sync.is_ancestor(comparison, B))

    @patch.object(sync, "api")
    def test_candidate_requires_exact_ordered_parents(self, api):
        api.return_value = {"parents": [{"sha": A}, {"sha": B}]}
        sync.check_candidate(C, A, B)
        with self.assertRaises(RuntimeError):
            sync.check_candidate(C, B, A)

    @patch.object(sync, "api")
    @patch.object(sync, "head", side_effect=[A, B, C])
    @patch.object(sync, "compare", return_value={"merge_base_commit": {"sha": C}})
    def test_divergent_mirror_refused_before_write(self, compare, head, api):
        api.return_value = {"parent": {"full_name": sync.UPSTREAM}}
        with self.assertRaises(RuntimeError):
            sync.prepare(True)
        api.assert_called_once_with(f"repos/{sync.FORK}")

    @patch.object(sync, "api")
    @patch.object(sync, "head", side_effect=[A, A, A])
    def test_noop_if_integration_is_current(self, head, api):
        api.return_value = {"parent": {"full_name": sync.UPSTREAM}}
        self.assertEqual(sync.prepare(False), {})
        api.assert_called_once_with(f"repos/{sync.FORK}")


if __name__ == "__main__":
    unittest.main()
