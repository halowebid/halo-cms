#!/usr/bin/env python3
"""Inventory the synthetic offline WordPress fixture without changing it."""

import argparse
import hashlib
import json
from collections import Counter, defaultdict
from datetime import datetime
from pathlib import Path
from xml.etree import ElementTree

from form_preview import form_previews


def counts(values):
    return dict(sorted(Counter(values).items()))


def viewing_join(site, issues):
    table = site["prefix"] + "viewings"
    if table not in (site["custom_tables"] or {}):
        return None
    roots = [post["id"] for post in site["posts"] if post["type"] == "property"]
    matched = {root: [] for root in roots}
    keys = Counter()
    orphans = []
    fan_out = Counter()
    for row in site["custom_tables"][table]:
        key, parent = row["key"], row["property_id"]
        keys[key] += 1
        if parent not in matched:
            orphans.append(key)
        else:
            fan_out[parent] += 1
        try:
            instant = datetime.fromisoformat(row.get("starts_at"))
            if instant.tzinfo is None:
                raise ValueError("missing offset")
        except (TypeError, ValueError):
            issues.append({"code": "MALFORMED_TIME", "table": table, "key": key})
            continue
        if parent in matched:
            matched[parent].append((instant, key))
    return {
        "roots_before": len(roots),
        "roots_after": len(matched),
        "fan_out": counts(fan_out[root] for root in matched),
        "unmatched_properties": sorted(root for root in matched if not fan_out[root]),
        "orphan_keys": sorted(orphans),
        "duplicate_keys": sorted(key for key, total in keys.items() if total > 1),
        "ordered_keys": {
            root: [key for _, key in sorted(rows)] for root, rows in matched.items() if rows
        },
    }


def inventory(directory, variant):
    names = ("snapshot.json", "media.json", "variants.json", "export.xml")
    inputs = {name: (directory / name).read_bytes() for name in names}
    fingerprint = hashlib.sha256()
    for name in names:
        fingerprint.update(name.encode() + b"\0" + inputs[name] + b"\0")
    snapshot = json.loads(inputs["snapshot.json"])
    media = json.loads(inputs["media.json"])
    variants = json.loads(inputs["variants.json"])
    if variant != "clean" and variant not in variants:
        raise ValueError("unknown variant: " + variant)
    change = variants.get(variant, {})
    wxr_ids = sorted(int(node.text) for node in ElementTree.fromstring(inputs["export.xml"]).findall(".//{http://wordpress.org/export/1.2/}post_id"))
    reports = []
    for site in snapshot["sites"]:
        posts = site["posts"]
        for post in posts:
            if post["id"] == change.get("post_id"):
                for field in ("slug", "author"):
                    if field in change:
                        post[field] = change[field]
                if "block" in change:
                    post["blocks"].append(change["block"])
        for rows in (site["custom_tables"] or {}).values():
            for row in rows:
                if row.get("key") == change.get("viewing_key"):
                    row["starts_at"] = change["starts_at"]
        available = {item["id"] for item in media["attachments"] if item["present"]}
        available.discard(change.get("missing_asset"))
        missing = defaultdict(list)
        for reference in site["media_references"]:
            if reference["id"] not in available:
                missing[reference["id"]].append(reference["path"])
        issues = []
        slugs = defaultdict(list)
        for post in posts:
            if post["type"] != "attachment":
                slugs[(post["type"], post["locale"], post["slug"])].append(post["id"])
            if post["author"] == "denied":
                issues.append({"code": "DENIED_AUTHOR", "post_id": post["id"]})
            for block in post["blocks"]:
                if block not in ("core/paragraph", "core/image"):
                    issues.append({"code": "UNKNOWN_BLOCK", "post_id": post["id"], "block": block})
        for (kind, locale, slug), ids in sorted(slugs.items()):
            if len(ids) > 1:
                issues.append({"code": "DUPLICATE_SLUG", "type": kind, "locale": locale, "slug": slug, "post_ids": sorted(ids)})
        join = viewing_join(site, issues)
        ids = {post["id"] for post in posts}
        reports.append({
            "identity": {"blog_id": site["blog_id"], "prefix": site["prefix"]},
            "timezone": site["timezone"], "permalink_structure": site["permalink_structure"],
            "languages": site["languages"], "plugins": site["plugins"],
            "counts": {
                "post_type": counts(post["type"] for post in posts),
                "status": counts(post["status"] for post in posts),
                "locale": counts(post["locale"] for post in posts if post["locale"] is not None),
                "metadata_key": counts(key for post in posts for key in post["meta"]),
                "acf_field_key": counts(site["acf_field_keys"]),
                "gutenberg_block": counts(block for post in posts for block in post["blocks"]),
                "taxonomy": {key: len(value) for key, value in sorted(site["taxonomies"].items())} if site["taxonomies"] is not None else None,
                "attachments": sum(post["type"] == "attachment" for post in posts),
                "menus": len(site["menus"]) if site["menus"] is not None else None,
                "forms": len(site["forms"]) if site["forms"] is not None else None,
                "custom_tables": {key: len(rows) for key, rows in sorted(site["custom_tables"].items())} if site["custom_tables"] is not None else None,
            },
            "wxr": {"coverage": "partial", "missing_post_ids": sorted(ids - set(wxr_ids)), "extra_post_ids": sorted(set(wxr_ids) - ids)},
            "media": {"manifest_entries": len(media["attachments"]), "placements": len(site["media_references"]), "missing_attachments": [{"id": key, "paths": value} for key, value in sorted(missing.items())]},
            "viewing_join": join,
            "form_previews": form_previews(site["forms"], issues),
            "issues": issues,
        })
    return {"installation": snapshot["installation"], "variant": variant, "input_sha256": fingerprint.hexdigest(), "network": {"coverage": snapshot["network"]["coverage"], "site_ids": snapshot["network"]["site_ids"], "counts": {"custom_tables": snapshot["network"]["custom_tables"]}}, "sites": reports}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path)
    parser.add_argument("--variant", default="clean")
    args = parser.parse_args()
    try:
        report = inventory(args.directory, args.variant)
    except (OSError, ValueError, KeyError, ElementTree.ParseError) as error:
        parser.exit(2, f"inventory: {error}\n")
    print(json.dumps(report, indent=2, ensure_ascii=False, sort_keys=True))


if __name__ == "__main__":
    main()
