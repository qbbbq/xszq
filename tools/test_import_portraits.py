"""Portrait imports must only read the archive and copy three verified PNGs."""

import importlib.util
import io
import json
import tempfile
import unittest
from hashlib import sha256
from pathlib import Path

from PIL import Image


SCRIPT = Path(__file__).with_name("import_portraits.py")
IMPORTER = None
if SCRIPT.is_file():
    SPEC = importlib.util.spec_from_file_location("import_portraits", SCRIPT)
    IMPORTER = importlib.util.module_from_spec(SPEC)
    SPEC.loader.exec_module(IMPORTER)

SIZES = {"114.png": (64, 64), "h171_089.png": (256, 256), "h171_100.png": (256, 256)}


class PortraitImportTests(unittest.TestCase):
    def setUp(self):
        self.assertIsNotNone(IMPORTER, "Missing offline portrait importer")
        self.assertTrue(callable(getattr(IMPORTER, "import_portraits", None)))
        self.temp = tempfile.TemporaryDirectory(prefix="portrait-import-")
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.source = self.root / "archive"
        self.source.mkdir()
        self.output = self.root / "portraits"
        self.entries = []
        for index, (name, size) in enumerate(SIZES.items()):
            data = self.png(size, (30 + index * 50, 90, 130, 255))
            (self.source / name).write_bytes(data)
            self.entries.append({"file": name, "sourceFile": name, "width": size[0],
                                 "height": size[1], "bytes": len(data),
                                 "sha256": sha256(data).hexdigest(), "verified": True})
        self.save_manifest()

    @staticmethod
    def png(size, color):
        buffer = io.BytesIO()
        Image.new("RGBA", size, color).save(buffer, format="PNG")
        return buffer.getvalue()

    def save_manifest(self):
        (self.source / "manifest.json").write_text(
            json.dumps({"verifiedFiles": self.entries}), encoding="utf-8")

    def import_files(self):
        return IMPORTER.import_portraits(self.source, self.output)

    def assert_rejected_without_output(self):
        with self.assertRaises(ValueError):
            self.import_files()
        self.assertFalse(self.output.exists(), "Validate all sources before creating the output")

    def test_only_three_byte_identical_pngs_and_archive_unchanged(self):
        (self.source / "unselected.png").write_bytes(b"not an image and not selected")
        before = {p.name: p.read_bytes() for p in self.source.iterdir()}
        self.import_files()
        self.assertEqual(set(SIZES), {p.name for p in self.output.iterdir()})
        for name in SIZES:
            self.assertEqual(before[name], (self.output / name).read_bytes())
        self.assertEqual(before, {p.name: p.read_bytes() for p in self.source.iterdir()})

    def test_identical_destination_is_not_rewritten(self):
        self.import_files()
        before = {p.name: (p.read_bytes(), p.stat().st_mtime_ns) for p in self.output.iterdir()}
        self.import_files()
        self.assertEqual(before, {p.name: (p.read_bytes(), p.stat().st_mtime_ns)
                                  for p in self.output.iterdir()})

    def test_conflicting_destination_is_never_overwritten_or_partially_imported(self):
        self.output.mkdir()
        conflict = self.output / "h171_100.png"
        conflict.write_bytes(b"keep existing destination")
        with self.assertRaises(ValueError):
            self.import_files()
        self.assertEqual([conflict], list(self.output.iterdir()))
        self.assertEqual(b"keep existing destination", conflict.read_bytes())

    def test_each_missing_source_is_rejected(self):
        for name in SIZES:
            with self.subTest(name=name):
                path = self.source / name
                data = path.read_bytes()
                path.unlink()
                self.assert_rejected_without_output()
                path.write_bytes(data)

    def test_missing_manifest_entry_is_rejected(self):
        self.entries.pop()
        self.save_manifest()
        self.assert_rejected_without_output()

    def test_missing_or_invalid_manifest_is_rejected(self):
        manifest = self.source / "manifest.json"
        manifest.unlink()
        self.assert_rejected_without_output()
        for content in ["not json", "[]", '{}', '{"verifiedFiles": {}}']:
            with self.subTest(content=content):
                manifest.write_text(content, encoding="utf-8")
                self.assert_rejected_without_output()

    def test_digest_mismatch_is_rejected_even_for_a_valid_png(self):
        (self.source / "114.png").write_bytes(self.png((64, 64), "red"))
        self.assert_rejected_without_output()

    def test_invalid_image_is_rejected_even_with_matching_digest(self):
        data = b"not a PNG"
        (self.source / "114.png").write_bytes(data)
        self.entries[0].update(sha256=sha256(data).hexdigest(), bytes=len(data))
        self.save_manifest()
        self.assert_rejected_without_output()

    def test_truncated_png_is_fully_decoded(self):
        data = (self.source / "114.png").read_bytes()[:60]
        (self.source / "114.png").write_bytes(data)
        self.entries[0].update(sha256=sha256(data).hexdigest(), bytes=len(data))
        self.save_manifest()
        self.assert_rejected_without_output()

    def test_non_png_image_is_rejected(self):
        buffer = io.BytesIO()
        Image.new("RGB", (64, 64)).save(buffer, format="JPEG")
        data = buffer.getvalue()
        (self.source / "114.png").write_bytes(data)
        self.entries[0].update(sha256=sha256(data).hexdigest(), bytes=len(data))
        self.save_manifest()
        self.assert_rejected_without_output()

    def test_unexpected_dimensions_are_rejected_even_when_manifest_agrees(self):
        data = self.png((32, 32), "red")
        (self.source / "114.png").write_bytes(data)
        self.entries[0].update(sha256=sha256(data).hexdigest(), bytes=len(data), width=32, height=32)
        self.save_manifest()
        self.assert_rejected_without_output()

    def test_invalid_selected_manifest_metadata_is_rejected(self):
        original = self.entries[0].copy()
        for change in [{"sha256": ""}, {"verified": False}, {"verified": 1},
                       {"bytes": 1}, {"width": 256}, {"height": 256}]:
            with self.subTest(change=change):
                self.entries[0] = original | change
                self.save_manifest()
                self.assert_rejected_without_output()

    def test_duplicate_selected_manifest_entry_is_rejected(self):
        self.entries.append(self.entries[0].copy())
        self.save_manifest()
        self.assert_rejected_without_output()

    def test_destination_cannot_be_inside_archive(self):
        for path in [self.source, self.source / "new"]:
            with self.subTest(path=path), self.assertRaises(ValueError):
                IMPORTER.import_portraits(self.source, path)
        self.assertFalse((self.source / "new").exists())


if __name__ == "__main__":
    unittest.main()
