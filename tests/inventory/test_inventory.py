import json
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
FIXTURE = ROOT / "tests/fixtures/wordpress"
SCRIPT = ROOT / "tests/inventory/inventory.py"


def run_inventory(variant="clean", directory=FIXTURE):
    return subprocess.run(
        [sys.executable, "-B", str(SCRIPT), str(directory), "--variant", variant],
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

        self.assertEqual(site["viewing_join"], {
            "roots_before": 4, "roots_after": 4, "fan_out": {"0": 3, "2": 1},
            "unmatched_properties": [422, 423, 424], "orphan_keys": [],
            "duplicate_keys": [], "ordered_keys": {"421": ["v8", "v9"]},
        })

    def form_report(self, forms):
        with tempfile.TemporaryDirectory() as folder:
            directory = Path(folder) / "snapshot"
            shutil.copytree(FIXTURE, directory)
            path = directory / "snapshot.json"
            snapshot = json.loads(path.read_text())
            snapshot["sites"][0]["forms"] = forms
            path.write_text(json.dumps(snapshot))
            output = run_inventory(directory=directory)
            self.assertNotIn("private@example.org", output)
            return json.loads(output)["sites"][0]

    def test_form_mapping_preview(self):
        self.assertIsNone(json.loads(run_inventory())["sites"][0]["form_previews"])
        self.assertEqual(self.form_report([])["form_previews"], [])
        site = self.form_report([
            {"id": 7, "shortcode": '[contact-form-7 id="7" title="Inquiry"]',
             "form": "<label>Email [email* your-email]</label> [textarea message] [submit \"Send\"]",
             "mail": {"recipient": "private@example.org"}},
            {"id": 8, "shortcode": '[gravityform id="8"]', "fields": [
                {"id": 1, "type": "text", "isRequired": True},
                {"id": 2, "type": "page", "conditionalLogic": {
                    "actionType": "show", "logicType": "all",
                    "rules": [{"fieldId": "1", "operator": "is", "value": "yes"}]}},
                {"id": 3, "type": "email"}],
             "notifications": [{"to": "private@example.org"}]},
        ])
        self.assertEqual(site["issues"], [])
        contact, gravity = site["form_previews"]
        self.assertEqual(contact["fields"], [
            {"key": "your-email", "kind": "email", "required": True},
            {"key": "message", "kind": "textarea", "required": False}])
        self.assertEqual(gravity["fields"][1], {
            "key": "2", "kind": "step", "show_if": {"key": "1", "equals": "yes"}})
        for preview in (contact, gravity):
            self.assertTrue(preview["review_delivery"])
            self.assertEqual(preview["mode"], "preview")

    def test_unsupported_forms_have_no_partial_mapping(self):
        forms = [
            {"id": 1, "shortcode": '[contact-form-7 id="1"]', "form": "[text name][hidden recipient private@example.org]"},
            {"id": 2, "shortcode": '[gravityform id="2"]', "fields": [{"id": 1, "type": "signature"}]},
            {"id": 3, "shortcode": '[gravityform id="3"]', "fields": [{"id": 1, "type": "page", "conditionalLogic": {
                "actionType": "show", "logicType": "all", "rules": [{"fieldId": "1", "operator": "is", "value": "yes"}]}}]},
            {"id": 4, "shortcode": '[contact-form-7 id="5"]', "form": "[text name]"},
            {"id": 5, "shortcode": '[gravityform id="5"]', "fields": [{"id": 1, "type": "text", "enableCalculation": True}]},
        ]
        site = self.form_report(forms)
        self.assertEqual(site["form_previews"], [])
        self.assertEqual([issue["form_id"] for issue in site["issues"]], [1, 2, 3, 4, 5])
        self.assertTrue(all(issue["code"] == "UNSUPPORTED_FORM" for issue in site["issues"]))

    def test_viewing_join_preserves_roots_and_reports_bad_rows(self):
        with tempfile.TemporaryDirectory() as tmp:
            directory = shutil.copytree(FIXTURE, Path(tmp) / "fixture")
            path = directory / "snapshot.json"
            snapshot = json.loads(path.read_text())
            rows = snapshot["sites"][0]["custom_tables"]["news_7_viewings"]
            rows.extend([
                dict(rows[0], property_id=91),
                dict(rows[0], key="v7", starts_at="2027-03-07T11:00:00+02:00"),
                dict(rows[0], key="v6", starts_at=None),
            ])
            path.write_text(json.dumps(snapshot))
            site = json.loads(run_inventory(directory=directory))["sites"][0]
        join = site["viewing_join"]
        self.assertEqual(join["roots_after"], 4)
        self.assertEqual(join["duplicate_keys"], ["v8"])
        self.assertEqual(join["orphan_keys"], ["v8"])
        self.assertEqual(join["fan_out"], {"0": 3, "4": 1})
        self.assertEqual(join["ordered_keys"], {"421": ["v7", "v8", "v9"]})
        self.assertEqual(site["issues"][0]["key"], "v6")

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
            [sys.executable, "-B", str(SCRIPT), str(FIXTURE), "--variant", "other"],
            capture_output=True,
            text=True,
        )
        self.assertNotEqual(result.returncode, 0)


if __name__ == "__main__":
    unittest.main()
