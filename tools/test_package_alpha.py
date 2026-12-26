"""Unit tests for release version validation, independent of Go and networking."""
import unittest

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


if __name__ == "__main__":
    unittest.main()
