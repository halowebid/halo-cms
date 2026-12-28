import json
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
FIXTURE = ROOT / "tests/fixtures/wordpress"
SCRIPT = ROOT / "tests/inventory/inventory.py"


def run_inventory(variant="clean"):
    return subprocess.run(
        [sys.executable, str(SCRIPT), str(FIXTURE), "--variant", variant],
        check=True,
        capture_output=True,
        text=True,
    ).stdout


class InventoryTest(unittest.TestCase):
    def test_clean_inventory_is_repeatable_and_read_only(self):
        before = {p: p.read_bytes() for p in FIXTURE.rglob("*") if p.is_file()}
        output = run_inventory()
        self.assertEqual(output, run_inventory())
        self.assertEqual(before, {p: p.read_bytes() for p in before})
        report = json.loads(output)
        site = report["sites"][0]
        self.assertEqual(site["identity"], {"blog_id": 7, "prefix": "news_7_"})
        self.assertEqual(site["counts"]["post_type"], {"attachment": 2, "property": 4})
        self.assertEqual(site["counts"]["locale"], {"en": 3, "fr": 1})
        self.assertEqual(site["wxr"]["missing_post_ids"], [423])
        self.assertEqual(site["media"]["missing_attachments"], [])
        self.assertIsNone(report["network"]["counts"]["custom_tables"])
        self.assertEqual(site["counts"]["custom_tables"], {"news_7_viewings": 2})

    def test_missing_asset_reports_each_placement(self):
        report = json.loads(run_inventory("missing-asset"))
        self.assertEqual(report["sites"][0]["media"]["missing_attachments"], [
            {"id": 94, "paths": ["property:421.rooms[0].photos[1]", "property:421.sections[2].image"]}
        ])

    def test_independent_negative_cases_are_visible(self):
        for variant, code in [
            ("duplicate-slug", "DUPLICATE_SLUG"),
            ("denied-author", "DENIED_AUTHOR"),
            ("malformed-time", "MALFORMED_TIME"),
            ("unknown-block", "UNKNOWN_BLOCK"),
        ]:
            with self.subTest(variant=variant):
                issues = json.loads(run_inventory(variant))["sites"][0]["issues"]
                self.assertEqual([issue["code"] for issue in issues], [code])

    def test_invalid_variant_fails(self):
        result = subprocess.run(
            [sys.executable, str(SCRIPT), str(FIXTURE), "--variant", "other"],
            capture_output=True,
            text=True,
        )
        self.assertNotEqual(result.returncode, 0)


if __name__ == "__main__":
    unittest.main()
