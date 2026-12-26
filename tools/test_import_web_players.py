"""Offline reference import contract and adversarial preflight tests."""

import copy
import io
import json
import tempfile
import unittest
from collections import Counter
from hashlib import sha256
from pathlib import Path
from unittest.mock import patch

from PIL import Image

import import_web_players as importer


class WebPlayerImportTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.catalog = json.loads(importer.CATALOG.read_text(encoding="utf-8"))
        cls.tips = json.loads(importer.TIPS.read_text(encoding="utf-8"))
        cls.portraits = json.loads((importer.SOURCE / "public-portraits.json").read_text(encoding="utf-8"))
        cls.manifest = json.loads((importer.SOURCE / "manifest.json").read_text(encoding="utf-8"))

    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="web-player-import-")
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.c = copy.deepcopy(self.catalog)
        self.t = copy.deepcopy(self.tips)
        self.p = copy.deepcopy(self.portraits)
        self.m = copy.deepcopy(self.manifest)
        self.catalog_path = self.root / "catalog.json"
        self.tips_path = self.root / "tips.json"
        self.source = importer.SOURCE
        self.output_json = self.root / "players.json"
        self.output_images = self.root / "portraits"

    def save(self):
        for path, value in [(self.catalog_path, self.c), (self.tips_path, self.t)]:
            path.write_text(json.dumps(value, ensure_ascii=True), encoding="utf-8")
        if self.source != importer.SOURCE:
            for name, value in [("manifest.json", self.m), ("public-portraits.json", self.p)]:
                (self.source / name).write_text(json.dumps(value), encoding="utf-8")

    def local_source(self, images=False):
        self.source = self.root / "archive"
        self.assertTrue(self.source.parent.is_dir())
        self.source.mkdir(exist_ok=True)
        if images:
            # Synthetic PNGs preserve all 340 names, dimensions, and the one duplicate digest.
            generated = {}
            for entry in self.m["verifiedFiles"]:
                key = entry["sha256"]
                if key not in generated:
                    index = len(generated)
                    generated[key] = self.png((entry["width"], entry["height"]),
                                              (index % 256, index // 256, 60, 255))
                data = generated[key]
                (self.source / entry["file"]).write_bytes(data)
                entry.update(bytes=len(data), sha256=sha256(data).hexdigest())
        self.save()

    @staticmethod
    def png(size=(64, 64), color="red", format="PNG"):
        stream = io.BytesIO()
        Image.new("RGB" if format == "JPEG" else "RGBA", size, color).save(stream, format=format)
        return stream.getvalue()

    def build(self):
        self.save()
        return importer.build_catalog(self.catalog_path, self.tips_path, self.source)

    def run_import(self):
        self.save()
        return importer.import_catalog(self.catalog_path, self.tips_path, self.source,
                                       self.output_json, self.output_images)

    def reject(self, pattern):
        with self.assertRaisesRegex(ValueError, pattern):
            self.run_import()
        self.assertFalse(self.output_json.exists())
        self.assertFalse(self.output_images.exists())

    def test_real_catalog_schema_and_complete_counts(self):
        result = importer.build_catalog(importer.CATALOG, importer.TIPS, importer.SOURCE)
        self.assertEqual(1, result.get("schema_version"))
        self.assertEqual("web171", result.get("source"))
        self.assertEqual(926, len(result.get("records", [])))
        rows = result["records"]
        self.assertEqual({"legend": 307, "moment": 99, "veteran": 78, "star": 86,
                          "purple": 86, "blue": 110, "green": 130, "supreme": 30},
                         Counter(p["rarity"] for p in rows))
        self.assertEqual(820, sum(p["atlas"] is not None for p in rows))
        self.assertEqual(106, sum(p["atlas"] is None for p in rows))
        self.assertEqual(475, sum(p["portrait_default"] for p in rows))
        self.assertEqual(451, sum(not p["portrait_default"] for p in rows))
        self.assertEqual(480, sum(bool(t["tip"]) for t in self.tips))
        self.assertEqual(340, sum(p["skill_level"] is None for p in rows))
        self.assertEqual({5: 45, 7: 64, 9: 477}, Counter(p["skill_level"] for p in rows if p["skill"]))
        self.assertEqual(15, sum(p["birthday_note"] == "\u7f51\u9875\u7591\u4f3c\u5360\u4f4d\u65e5\u671f" for p in rows))
        self.assertEqual(76, sum(p["birthday_note"] == "\u9752\u8bad\u8d44\u6599\u65e5\u671f" for p in rows))
        self.assertEqual(self.catalog["definitions"], result["definitions"])
        self.assertEqual(self.catalog["youthRanges"], result["youth_ranges"])
        self.assertEqual(6, len(result["audit"]["skill_definition_differences"]))
        self.assertEqual(340, result["audit"]["counts"]["portrait_files"])
        self.assertEqual(339, result["audit"]["counts"]["portrait_digests"])
        self.assertEqual(11, result["audit"]["counts"]["unreferenced_portrait_files"])
        self.assertEqual(1, result["audit"]["schema_version"])
        for name, path in [("catalog", importer.CATALOG), ("atlas_tips", importer.TIPS),
                           ("portraits", importer.SOURCE / "public-portraits.json"),
                           ("manifest", importer.SOURCE / "manifest.json")]:
            self.assertEqual(sha256(path.read_bytes()).hexdigest(), result["audit"]["inputs"][name]["sha256"])

    def test_exact_record_schema_raw_and_actual_portrait_mapping(self):
        rows = self.build()["records"]
        keys = {"source_id", "name", "rarity", "position", "rating", "country", "club", "base_stats",
                "birthday", "birthday_note", "bio", "portrait_file", "portrait_default", "skill",
                "skill_level", "skill_description", "atlas", "raw", "portrait_raw"}
        portraits = {p["id"]: p for p in self.p["players"]}
        tips = {t["n"]: t["tip"] for t in self.t}
        self.assertEqual(78, sum(p["source_id"] != p["name"] for p in rows))
        for row, raw in zip(rows, self.c["players"]):
            self.assertEqual(keys, set(row))
            self.assertEqual(raw, row["raw"])
            portrait = portraits[raw["id"]]
            self.assertEqual(portrait, row["portrait_raw"])
            self.assertEqual(raw["n"], row["name"])
            self.assertEqual([raw["base"][k] for k in ["atk", "def", "org", "phy", "gk"]], row["base_stats"])
            self.assertEqual(raw["birth"], row["birthday"])
            self.assertEqual(portrait["bio"], row["bio"])
            self.assertEqual(portrait["resolvedSource"].split("?")[0].rsplit("/", 1)[1], row["portrait_file"])
            self.assertEqual(tips.get(raw["n"], "") or (raw["resolved"] or {}).get("summary", ""), row["skill_description"])
            self.assertNotIn("level", row)
            self.assertNotIn("skill_rule", row)

    def test_catalog_missing_fields(self):
        for key in ["id", "n", "r", "pos", "ovr", "nat", "birth", "club", "base", "skill", "requirement", "resolved", "atlas"]:
            with self.subTest(key=key):
                self.c = copy.deepcopy(self.catalog)
                del self.c["players"][0][key]
                self.reject("catalog.*missing")

    def test_record_diagnostics_include_source_id_and_field(self):
        self.local_source()
        source_id = self.c["players"][0]["id"]
        changes = [
            ("missing_club", "club"), ("missing_name", "n"), ("rating", "ovr"),
            ("base", "atk"), ("birth", "birth"), ("resolved_name", "resolved"),
            ("resolved_effect", "fx.onT"), ("portrait_file", "resolvedSource"),
            ("portrait_missing", "bio"), ("portrait_width", "resolvedWidth"),
            ("portrait_default", "isDefault"), ("portrait_skill", "skillDescription"),
            ("portrait_requirement", "requirement"), ("atlas_info", "info"),
            ("atlas_slot", "slot"), ("tip", "tip"),
        ]
        for change, field in changes:
            with self.subTest(change=change):
                self.c, self.p, self.t = copy.deepcopy((self.catalog, self.portraits, self.tips))
                card, portrait = self.c["players"][0], self.p["players"][0]
                if change == "missing_club":
                    del card["club"]
                elif change == "missing_name":
                    del card["n"]
                elif change == "rating":
                    card["ovr"] = True
                elif change == "base":
                    card["base"]["atk"] = True
                elif change == "birth":
                    card["birth"] = "1980.99.99"
                elif change == "resolved_name":
                    card["resolved"]["n"] = "wrong"
                elif change == "resolved_effect":
                    card["resolved"]["fx"]["onT"] = True
                elif change == "portrait_file":
                    portrait["resolvedSource"] = importer.WEB_SOURCE + "assets/cards/missing.png"
                elif change == "portrait_missing":
                    del portrait["bio"]
                elif change == "portrait_width":
                    portrait["resolvedWidth"] = True
                elif change == "portrait_default":
                    portrait["isDefault"] = 1
                elif change == "portrait_skill":
                    portrait["skillDescription"] = "wrong"
                elif change == "portrait_requirement":
                    portrait["requirement"] = 5
                elif change == "atlas_info":
                    card["atlas"]["info"] = "wrong"
                elif change == "atlas_slot":
                    card["atlas"]["slot"] += 1
                else:
                    next(t for t in self.t if t["n"] == card["n"])["tip"] = "wrong"
                with self.assertRaises(ValueError) as caught:
                    self.build()
                self.assertIn(source_id, str(caught.exception))
                self.assertIn(field, str(caught.exception))
        self.c = copy.deepcopy(self.catalog)
        card = next(c for c in self.c["players"] if c["id"] != c["n"])
        card["ovr"] = True
        with self.assertRaises(ValueError) as caught:
            self.build()
        self.assertIn(card["id"], str(caught.exception))
        self.assertIn("ovr", str(caught.exception))

    def test_index_diagnostics_identify_source_record(self):
        for change in ["duplicate_id", "duplicate_name", "missing_id"]:
            with self.subTest(change=change):
                self.c = copy.deepcopy(self.catalog)
                first, second = self.c["players"][:2]
                if change == "missing_id":
                    del first["id"]
                    expected = first["n"]
                    field = "id"
                else:
                    field = "id" if change == "duplicate_id" else "n"
                    second[field] = first[field]
                    expected = second["id"]
                with self.assertRaises(ValueError) as caught:
                    self.build()
                self.assertIn(expected, str(caught.exception))
                self.assertIn(field, str(caught.exception))

    def test_cross_source_id_diagnostics_list_missing_and_extra(self):
        self.local_source()
        source_id = self.c["players"][0]["id"]
        for change in ["replace", "remove", "add", "catalog_remove"]:
            with self.subTest(change=change):
                self.c, self.p = copy.deepcopy((self.catalog, self.portraits))
                missing, extra = [], []
                if change == "replace":
                    self.p["players"][0]["id"] = "unexpected-id"
                    missing, extra = [source_id], ["unexpected-id"]
                elif change == "remove":
                    self.p["players"].pop(0)
                    missing = [source_id]
                elif change == "add":
                    self.p["players"].append(self.p["players"][0] | {"id": "unexpected-id", "name": "unexpected-name"})
                    extra = ["unexpected-id"]
                else:
                    self.c["players"].pop(0)
                    extra = [source_id]
                with self.assertRaises(ValueError) as caught:
                    self.build()
                self.assertIn(f"missing_ids={missing!r}", str(caught.exception))
                self.assertIn(f"extra_ids={extra!r}", str(caught.exception))

    def test_atlas_set_diagnostics_show_source_ids(self):
        card = self.catalog["players"][0]
        extra_card = next(c for c in self.catalog["players"] if c["atlas"] is None and c["id"] != c["n"])
        for change in ["remove", "replace", "unknown_name"]:
            with self.subTest(change=change):
                self.t = copy.deepcopy(self.tips)
                tip = next(t for t in self.t if t["n"] == card["n"])
                if change == "remove":
                    self.t.remove(tip)
                    extra = []
                elif change == "replace":
                    tip["n"] = extra_card["n"]
                    extra = [extra_card["id"]]
                else:
                    tip["n"] = "unknown-name"
                    extra = None
                with self.assertRaises(ValueError) as caught:
                    self.build()
                self.assertIn(f"missing_ids={[card['id']]!r}", str(caught.exception))
                if extra is not None:
                    self.assertIn(f"extra_ids={extra!r}", str(caught.exception))
                else:
                    self.assertIn("unknown-name", str(caught.exception))
                    self.assertIn("extra", str(caught.exception))

    def test_generated_payload_matches_existing_json_without_writes(self):
        path = importer.OUTPUT_JSON
        before = (path.read_bytes(), path.stat().st_mtime_ns)
        result = importer.build_catalog(importer.CATALOG, importer.TIPS, importer.SOURCE)
        payload = (json.dumps(result, ensure_ascii=False, indent=2) + "\n").encode("utf-8")
        self.assertEqual(before[0], payload)
        self.assertEqual("9075b6ca401d2b288aa75b7c0e44f9084c8321e1c59d2ee7f2dccca199f30aff", sha256(payload).hexdigest())
        self.assertEqual(before, (path.read_bytes(), path.stat().st_mtime_ns))

    def test_missing_and_duplicate_ids_and_names(self):
        for change in ["missing", "id", "n"]:
            with self.subTest(change=change):
                self.c = copy.deepcopy(self.catalog)
                if change == "missing":
                    self.c["players"].pop()
                else:
                    self.c["players"][1][change] = self.c["players"][0][change]
                self.reject("count|duplicate")

    def test_number_types_and_ranges(self):
        for field, values in [("ovr", [True, 0, -1, 99999, 97.0, "97"]),
                              ("requirement", [True, 0, 8, 9.0, "9"])]:
            for value in values:
                with self.subTest(field=field, value=value):
                    self.c = copy.deepcopy(self.catalog)
                    self.c["players"][0][field] = value
                    self.reject("number|requirement")
        for value in [True, -1, 0, 99999, 95.0, "95"]:
            with self.subTest(base=value):
                self.c = copy.deepcopy(self.catalog)
                self.c["players"][0]["base"]["atk"] = value
                self.reject("number")

    def test_bad_text_position_rarity_and_birthday(self):
        for field, value in [("id", True), ("n", ""), ("r", "gold"), ("pos", "CB"),
                             ("birth", "1980.99.99"), ("nat", None), ("club", 1), ("skill", False)]:
            with self.subTest(field=field):
                self.c = copy.deepcopy(self.catalog)
                self.c["players"][0][field] = value
                self.reject("catalog")

    def test_portrait_cross_source_mismatch(self):
        self.local_source()
        for field, value in [("id", "unknown"), ("name", "wrong"), ("rarity", "blue"),
                             ("rating", 1), ("position", "FW"), ("country", "wrong"),
                             ("birth", "1980.01.01"), ("club", "wrong"), ("skill", "wrong"),
                             ("requirement", 5), ("skillDescription", "wrong")]:
            with self.subTest(field=field):
                self.p = copy.deepcopy(self.portraits)
                self.p["players"][0][field] = value
                self.reject("mismatch")

    def test_portrait_missing_duplicate_and_bad_types(self):
        self.local_source()
        for change in ["missing", "duplicate", "bool_rating", "default", "dimension", "bio"]:
            with self.subTest(change=change):
                self.p = copy.deepcopy(self.portraits)
                if change == "missing":
                    self.p["players"].pop()
                elif change == "duplicate":
                    self.p["players"][1] = self.p["players"][0].copy()
                else:
                    key, value = {"bool_rating": ("rating", True), "default": ("isDefault", 1),
                                  "dimension": ("resolvedWidth", True), "bio": ("bio", None)}[change]
                    self.p["players"][0][key] = value
                self.reject("portrait.*(count|duplicate|number|boolean|text)")

    def test_actual_url_cannot_be_replaced_by_declared_mapping(self):
        self.local_source()
        self.p["players"][0]["resolvedSource"] = "http://39.106.46.227:8080/play/assets/faces/missing.png"
        self.p["players"][0]["isDefault"] = False
        self.p["players"][0]["declaredFace"] = "114.png"
        self.reject("portrait.*(file|mapping)")

    def test_atlas_coordinates_counts_and_tips(self):
        for change in ["slot", "page_bool", "tab", "info", "missing", "duplicate", "empty_skill"]:
            with self.subTest(change=change):
                self.c = copy.deepcopy(self.catalog)
                self.t = copy.deepcopy(self.tips)
                if change == "slot":
                    self.t[0]["slot"] = 2
                elif change == "page_bool":
                    self.t[0]["page"] = True
                elif change == "tab":
                    self.t[0]["tab"] = "invalid"
                elif change == "info":
                    self.c["players"][0]["atlas"]["info"] = "wrong"
                elif change == "missing":
                    self.t.pop()
                elif change == "duplicate":
                    self.t[1] = self.t[0].copy()
                else:
                    self.t[0]["tip"] = ""
                self.reject("atlas|tip")

    def test_resolved_and_no_skill_requirement_are_strict(self):
        for change in ["name", "summary", "fx", "trig", "no_skill_req"]:
            with self.subTest(change=change):
                self.c = copy.deepcopy(self.catalog)
                if change == "no_skill_req":
                    next(p for p in self.c["players"] if not p["skill"])["requirement"] = 9
                else:
                    field, value = {"name": ("n", "wrong"), "summary": ("summary", ""),
                                    "fx": ("fx", []), "trig": ("trig", "invalid")}[change]
                    self.c["players"][0]["resolved"][field] = value
                self.reject("resolved|requirement")

    def test_effect_number_validation_does_not_overflow(self):
        self.c["players"][0]["resolved"]["fx"]["onT"] = 10 ** 400
        self.reject("effect.*number")

    def test_definition_and_youth_template_validation(self):
        for change in ["definition_trigger", "missing_template", "template_fx", "template_trigger"]:
            with self.subTest(change=change):
                self.c = copy.deepcopy(self.catalog)
                if change == "definition_trigger":
                    self.c["definitions"][0]["trig"] = "invalid"
                    pattern = "definition trigger"
                elif change == "missing_template":
                    self.c["youthRanges"]["FW"].pop()
                    pattern = "youth ranges.*count"
                elif change == "template_fx":
                    self.c["youthRanges"]["FW"][0]["fx"] = []
                    pattern = "youth ranges.*fx"
                else:
                    self.c["youthRanges"]["FW"][0]["trig"] = "invalid"
                    pattern = "youth ranges.*trigger"
                with self.assertRaisesRegex(ValueError, pattern):
                    self.build()

    def test_manifest_missing_duplicate_and_unsafe_filenames(self):
        self.local_source()
        for change in ["missing", "duplicate", "../bad.png", "C:\\bad.png", "bad.PNG", "evil.exe", "a/b.png", "x:stream.png"]:
            with self.subTest(change=change):
                self.m = copy.deepcopy(self.manifest)
                if change == "missing":
                    self.m["verifiedFiles"].pop()
                elif change == "duplicate":
                    self.m["verifiedFiles"][1] = self.m["verifiedFiles"][0].copy()
                else:
                    self.m["verifiedFiles"][0]["file"] = change
                self.reject("manifest.*(count|duplicate|filename)")

    def test_manifest_metadata_types_verified_and_ranges(self):
        self.local_source()
        for field, value in [("verified", False), ("verified", 1), ("bytes", True), ("bytes", -1),
                             ("bytes", 7841.0), ("width", True), ("width", 32),
                             ("height", 64.0), ("sha256", "bad"), ("sourceFile", "../escape.png")]:
            with self.subTest(field=field, value=value):
                self.m = copy.deepcopy(self.manifest)
                self.m["verifiedFiles"][0][field] = value
                self.reject("manifest")

    def test_source_missing_digest_byte_mismatch(self):
        self.local_source(images=True)
        entry = self.m["verifiedFiles"][-1]
        path = self.source / entry["file"]
        original = path.read_bytes()
        path.unlink()
        self.reject("missing.*portrait")
        path.write_bytes(original + b"extra")
        self.reject("digest|bytes")

    def test_matching_length_wrong_digest_is_rejected(self):
        self.local_source(images=True)
        self.m["verifiedFiles"][0]["sha256"] = "0" * 64
        self.reject("digest mismatch")

    def test_invalid_non_png_truncated_and_wrong_dimensions(self):
        self.local_source(images=True)
        entry = self.m["verifiedFiles"][0]
        for data in [b"not PNG", self.png(format="JPEG"), self.png()[:60], self.png((32, 32))]:
            with self.subTest(length=len(data)):
                (self.source / entry["file"]).write_bytes(data)
                entry.update(bytes=len(data), sha256=sha256(data).hexdigest())
                self.reject("PNG|dimension")

    def test_url_path_escape_and_default_mismatch(self):
        self.local_source()
        for value in ["../114.png", "file:///C:/114.png", "http://evil/114.png",
                      "http://39.106.46.227:8080/play/assets/faces/%2e%2e/114.png",
                      "http://39.106.46.227:8080/play/assets/cards/114.png"]:
            with self.subTest(value=value):
                self.p["players"][0]["resolvedSource"] = value
                self.reject("portrait.*(URL|mapping|path)")

    def test_all_files_imported_byte_identical_and_idempotent(self):
        self.local_source(images=True)
        self.output_images.mkdir()
        for name in ["114.png", "h171_089.png", "h171_100.png"]:
            (self.output_images / name).write_bytes((self.source / name).read_bytes())
        self.save()
        args = (self.catalog_path, self.tips_path, self.source, self.output_json, self.output_images)
        before_source = {p.name: (p.read_bytes(), p.stat().st_mtime_ns) for p in self.source.iterdir()}
        first = importer.import_catalog(*args)
        self.assertEqual(926, len(first["records"]))
        self.assertEqual(340, len(list(self.output_images.glob("*.png"))))
        self.assertEqual(339, len({sha256(p.read_bytes()).hexdigest() for p in self.output_images.glob("*.png")}))
        for entry in self.m["verifiedFiles"]:
            self.assertEqual((self.source / entry["file"]).read_bytes(), (self.output_images / entry["file"]).read_bytes())
        before = {p: (p.read_bytes(), p.stat().st_mtime_ns) for p in [self.output_json, *self.output_images.iterdir()]}
        self.assertEqual(first, importer.import_catalog(*args))
        self.assertEqual(before, {p: (p.read_bytes(), p.stat().st_mtime_ns) for p in before})
        self.assertEqual(before_source, {p.name: (p.read_bytes(), p.stat().st_mtime_ns) for p in self.source.iterdir()})
        self.assertEqual(first, json.loads(self.output_json.read_text(encoding="utf-8")))

    def test_target_image_conflict_does_not_partially_write(self):
        self.local_source(images=True)
        self.output_images.mkdir()
        conflict = self.output_images / self.m["verifiedFiles"][-1]["file"]
        conflict.write_bytes(b"keep")
        with self.assertRaisesRegex(ValueError, "target"):
            self.run_import()
        self.assertFalse(self.output_json.exists())
        self.assertEqual([conflict], list(self.output_images.iterdir()))
        self.assertEqual(b"keep", conflict.read_bytes())

    def test_target_json_conflict_does_not_write_images(self):
        self.local_source(images=True)
        self.output_json.write_bytes(b"keep")
        with self.assertRaisesRegex(ValueError, "target"):
            self.run_import()
        self.assertFalse(self.output_images.exists())
        self.assertEqual(b"keep", self.output_json.read_bytes())

    def test_target_alias_archive_and_missing_parent_rejected(self):
        self.local_source(images=True)
        cases = [(self.source / "new.json", self.output_images),
                 (self.output_json, self.source), (self.output_json, self.source / "child"),
                 (self.catalog_path, self.output_images), (self.output_json, self.root / "missing" / "child"),
                 (self.output_images / "114.png", self.output_images)]
        self.save()
        for output_json, output_images in cases:
            with self.subTest(json=str(output_json), images=str(output_images)):
                with self.assertRaisesRegex(ValueError, "path|archive|alias|parent"):
                    importer.import_catalog(self.catalog_path, self.tips_path, self.source, output_json, output_images)
        self.assertFalse(self.output_images.exists())

    def test_symlink_escapes_and_hardlink_source_alias_are_rejected(self):
        self.local_source(images=True)
        link = self.root / "linked"
        try:
            link.symlink_to(self.source, target_is_directory=True)
        except OSError as error:
            self.skipTest(f"Symlinks unavailable: {error}")
        with self.assertRaisesRegex(ValueError, "symlink|path"):
            importer.import_catalog(self.catalog_path, self.tips_path, self.source, self.output_json, link)
        target = self.output_json
        target.hardlink_to(self.catalog_path)
        with self.assertRaisesRegex(ValueError, "alias"):
            self.run_import()
        target.unlink()
        image = self.source / self.m["verifiedFiles"][0]["file"]
        original = image.read_bytes()
        image.unlink()
        image.symlink_to(importer.SOURCE / image.name)
        self.reject("symlink|path")
        image.unlink()
        image.write_bytes(original)

    def test_exclusive_creation_does_not_overwrite_racing_file(self):
        self.local_source(images=True)
        original_open = Path.open
        raced = self.output_images / self.m["verifiedFiles"][-1]["file"]

        def racing_open(path, mode="r", *args, **kwargs):
            if path == raced and mode == "xb":
                with original_open(path, "wb") as stream:
                    stream.write(b"race winner")
            return original_open(path, mode, *args, **kwargs)

        with patch.object(Path, "open", racing_open):
            with self.assertRaisesRegex(ValueError, "target|concurrent"):
                self.run_import()
        self.assertFalse(self.output_json.exists())
        self.assertEqual([raced], list(self.output_images.iterdir()))
        self.assertEqual(b"race winner", raced.read_bytes())

    def test_rollback_continues_after_multiple_close_failures(self):
        self.local_source(images=True)
        original_open = Path.open
        resources = []

        class FailingClose:
            def __init__(self, path, stream):
                self.path, self.stream, self.calls = path, stream, 0
                self.fail = len(resources) < 2

            def write(self, data):
                return self.stream.write(data)

            def close(self):
                self.calls += 1
                self.stream.close()
                if self.fail:
                    raise OSError(f"injected close failure: {self.path}")

        def failing_open(path, mode="r", *args, **kwargs):
            stream = original_open(path, mode, *args, **kwargs)
            if mode == "xb":
                stream = FailingClose(path, stream)
                resources.append(stream)
            return stream

        try:
            with patch.object(Path, "open", failing_open):
                with self.assertRaises((OSError, ValueError)) as caught:
                    self.run_import()
            self.assertIsInstance(caught.exception, ValueError)
            self.assertEqual(341, len(resources))
            self.assertTrue(all(resource.calls >= 1 for resource in resources))
            self.assertTrue(all(resource.stream.closed for resource in resources))
            self.assertFalse(self.output_json.exists())
            self.assertEqual([], list(self.output_images.iterdir()))
            self.assertIn("cleanup", str(caught.exception))
            for resource in resources[:2]:
                self.assertIn(f"close {resource.path}", str(caught.exception))
        finally:
            for resource in resources:
                resource.stream.close()

    def test_rollback_continues_after_unlink_failures_and_preserves_replacement(self):
        self.local_source(images=True)
        original_open, original_unlink = Path.open, Path.unlink
        failed_deletes = {self.output_json, self.output_images / self.m["verifiedFiles"][0]["file"]}
        replaced_path = self.output_images / self.m["verifiedFiles"][1]["file"]
        failed_open = self.output_images / self.m["verifiedFiles"][4]["file"]
        replacement = self.root / "replacement.png"
        replacement.write_bytes(b"concurrent replacement: keep")
        resources, unlink_attempts = [], []

        class ReplacingClose:
            def __init__(self, path, stream):
                self.path, self.stream, self.calls = path, stream, 0

            def close(self):
                self.calls += 1
                self.stream.close()
                if self.path == replaced_path and replacement.exists():
                    replacement.replace(self.path)

        def failing_open(path, mode="r", *args, **kwargs):
            if mode == "xb" and path == failed_open:
                raise OSError("injected reservation failure")
            stream = original_open(path, mode, *args, **kwargs)
            if mode == "xb":
                stream = ReplacingClose(path, stream)
                resources.append(stream)
            return stream

        def failing_unlink(path, *args, **kwargs):
            unlink_attempts.append(path)
            if path in failed_deletes:
                raise OSError("injected unlink failure")
            return original_unlink(path, *args, **kwargs)

        try:
            with patch.object(Path, "open", failing_open), patch.object(Path, "unlink", failing_unlink):
                with self.assertRaises((OSError, ValueError)) as caught:
                    self.run_import()
            self.assertIsInstance(caught.exception, ValueError)
            self.assertEqual(5, len(resources))
            self.assertTrue(all(resource.calls >= 1 for resource in resources))
            self.assertTrue(all(resource.stream.closed for resource in resources))
            self.assertEqual({resource.path for resource in resources} - {replaced_path}, set(unlink_attempts))
            self.assertEqual(b"concurrent replacement: keep", replaced_path.read_bytes())
            self.assertEqual({*failed_deletes, replaced_path},
                             {self.output_json, *self.output_images.iterdir()})
            self.assertIn("injected reservation failure", str(caught.exception))
            self.assertIn("cleanup", str(caught.exception))
            for path in failed_deletes:
                self.assertIn(f"unlink {path}", str(caught.exception))
        finally:
            for resource in resources:
                resource.stream.close()

    def test_malformed_duplicate_key_nonfinite_and_wrong_top_level_json(self):
        self.save()
        for raw in ["not json", "[]", "{}", '{"players": [], "players": []}', '{"bad": NaN}']:
            with self.subTest(raw=raw):
                self.catalog_path.write_text(raw, encoding="utf-8")
                with self.assertRaises(ValueError):
                    importer.build_catalog(self.catalog_path, self.tips_path, self.source)


if __name__ == "__main__":
    unittest.main()
