"""Task 1 contract, using only the audited JSON and temporary generated files."""

import copy
import json
import tempfile
import unittest
from collections import Counter
from hashlib import sha256
from pathlib import Path
from unittest.mock import patch

import build_unified_catalog as builder


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "client/assets/web_players.json"
DATA = ROOT / "server/internal/game/data"
RAW_DIGEST = "9075b6ca401d2b288aa75b7c0e44f9084c8321e1c59d2ee7f2dccca199f30aff"
LEGACY = {
    1: "埃尔顿", 2: "布鲁诺", 3: "奥尔森", 4: "吴天宇", 5: "M·费尔南德斯",
    6: "赵磊", 7: "徐建峰", 101: "梅西(第48周最佳)", 102: "梅西(生涯)",
    103: "梅西", 104: "梅西(时刻)", 105: "梅西(世界冠军)", 201: "希勒",
    202: "维埃拉", 203: "罗伊·基恩", 204: "杰拉德", 205: "巴雷西", 206: "耶罗",
    207: "格雷戈里·库佩", 208: "鲁伊·科斯塔", 209: "普拉蒂尼", 210: "赞布罗塔",
    211: "罗西", 301: "马尔蒂尼",
}
GROUPS = {
    10: ["梅西", "梅西(时刻)", "梅西(生涯)", "梅西(至尊)", "梅西(MSN)",
         "梅西(世界冠军)", "梅西(至尊对决)", "梅西(蓝白秘境)", "梅西(荣耀典藏)", "梅西(第48周最佳)"],
    201: ["希勒"], 202: ["维埃拉", "维埃拉(巅峰)"],
    203: ["罗伊·基恩", "罗伊·基恩(擂台)", "罗伊·基恩(擂主)"],
    204: ["杰拉德", "杰拉德(巅峰)", "杰拉德(联赛传奇)"],
    205: ["巴雷西", "巴雷西(至尊)"], 206: ["耶罗", "耶罗(擂台)", "耶罗(擂主)"],
    207: ["格雷戈里·库佩"], 208: ["鲁伊·科斯塔"], 209: ["普拉蒂尼", "普拉蒂尼(至尊)"],
    210: ["赞布罗塔"], 211: ["罗西", "罗西(西班牙之夏)", "罗西(巅峰)"],
    301: ["马尔蒂尼", "马尔蒂尼(生涯)", "马尔蒂尼(至尊)", "马尔蒂尼(圣西罗永恒)",
          "马尔蒂尼(红黑秘境)", "马尔蒂尼(荣耀典藏)"],
}
SOURCE_FIELDS = {
    "source_id", "name", "position", "rating", "country", "club", "base_stats", "birthday",
    "birthday_note", "bio", "portrait_file", "portrait_default", "skill", "skill_level", "skill_description",
}
RECORD_FIELDS = SOURCE_FIELDS | {"version_id", "player_id", "code", "quality"}


class _FailingCreatedFile:
    """Keep real partial bytes on disk; inject a write or buffered-close failure."""

    def __init__(self, stream, phase, on_close=None):
        self.stream = stream
        self.phase = phase
        self.on_close = on_close
        self.close_called = False

    def __enter__(self):
        return self

    def __exit__(self, *args):
        self.close()

    def fileno(self):
        return self.stream.fileno()

    def write(self, payload):
        self.stream.write(payload[:32])
        self.stream.flush()
        if self.phase == "write":
            raise OSError("injected partial write failure")
        # The remaining bytes model buffered data that fails to flush on close.
        return len(payload)

    def close(self):
        self.stream.close()
        if not self.close_called:
            self.close_called = True
            if self.on_close is not None:
                self.on_close()
            if self.phase == "close":
                raise OSError("injected close failure")


class UnifiedCatalogTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.original = json.loads(SOURCE.read_text(encoding="utf-8"))

    def setUp(self):
        self.source = copy.deepcopy(self.original)

    def build(self, bindings=None):
        return builder.build_catalog(self.source, bindings)

    def test_audited_source_and_exact_minimal_contract(self):
        self.assertEqual(RAW_DIGEST, sha256(SOURCE.read_bytes()).hexdigest())
        result, bindings = self.build()
        self.assertEqual(926, len(result["records"]))
        self.assertEqual({"schema_version", "source_digest", "binding_digest", "records"}, set(result))
        self.assertEqual(1, result["schema_version"])
        for key in ["source_digest", "binding_digest"]:
            self.assertRegex(result[key], r"^[0-9a-f]{64}$")
        rows = result["records"]
        for key in ["source_id", "version_id", "code"]:
            self.assertEqual(926, len({r[key] for r in rows}))
        self.assertEqual({1: 130, 2: 86, 3: 86, 4: 78, 5: 307, 6: 99, 7: 110, 8: 30},
                         Counter(r["quality"] for r in rows))
        self.assertEqual(340, sum(r["skill_level"] is None for r in rows))
        by_source = {r["source_id"]: r for r in self.source["records"]}
        for row in rows:
            self.assertEqual(RECORD_FIELDS, set(row))
            for key in SOURCE_FIELDS:
                self.assertEqual(by_source[row["source_id"]][key], row[key], (row["source_id"], key))
            self.assertEqual(f'web-{row["version_id"]}', row["code"])
            self.assertLessEqual(len(row["code"]), 32)
            self.assertNotIn("level", row)
        self.assertEqual(926, len(bindings["records"]))

    def test_24_targets_keep_ids_identity_and_positions(self):
        result, _ = self.build()
        rows = {r["version_id"]: r for r in result["records"]}
        self.assertEqual(24, len(set(LEGACY.values())))
        positions = ["GK", "DF", "DF", "MF", "MF", "MF", "FW"] + ["FW"] * 5 + [
            "FW", "MF", "MF", "MF", "DF", "DF", "GK", "MF", "MF", "DF", "FW", "DF"]
        for (version, source_id), position in zip(LEGACY.items(), positions):
            self.assertEqual(source_id, rows[version]["source_id"])
            self.assertEqual(position, rows[version]["position"])
            self.assertEqual(10 if 101 <= version <= 105 else version, rows[version]["player_id"])
        remaining = sorted(set(r["source_id"] for r in result["records"]) - set(LEGACY.values()))
        self.assertEqual(list(range(1000001, 1000903)),
                         [{r["source_id"]: r["version_id"] for r in result["records"]}[s] for s in remaining])

    def test_explicit_identity_lists_and_unconfirmed_versions(self):
        result, bindings = self.build()
        rows = {r["source_id"]: r for r in result["records"]}
        confirmed = {s: pid for pid, names in GROUPS.items() for s in names}
        confirmed.update({LEGACY[i]: i for i in range(1, 8)})
        self.assertEqual(10, sum(r["player_id"] == 10 for r in rows.values()))
        for s, pid in confirmed.items():
            self.assertEqual(pid, rows[s]["player_id"], s)
        for binding in bindings["records"]:
            s = binding["source_id"]
            if s not in confirmed:
                self.assertEqual("unconfirmed-version", binding["identity_basis"])
                self.assertEqual(binding["version_id"], binding["player_id"])
                self.assertGreaterEqual(binding["player_id"], 1000001)
        # This is an explicit list, not stripping parentheses or matching face/English/name.
        new = copy.deepcopy(self.source["records"][0])
        new.update(source_id="梅西(未确认版本)", name="梅西")
        self.source["records"].append(new)
        added, _ = self.build(bindings)
        self.assertNotEqual(10, next(r for r in added["records"] if r["source_id"] == new["source_id"])["player_id"])

    def test_reorder_is_byte_stable_and_new_deleted_ids_are_reserved(self):
        first, bindings = self.build()
        self.source["records"].reverse()
        second, reused = self.build(bindings)
        self.assertEqual(builder.encode_json(first), builder.encode_json(second))
        self.assertEqual(builder.encode_json(bindings), builder.encode_json(reused))
        fresh, fresh_bindings = self.build()
        self.assertEqual(first, fresh)
        self.assertEqual(bindings, fresh_bindings)
        removed = next(b for b in bindings["records"] if b["identity_basis"] == "unconfirmed-version")
        self.source["records"] = [r for r in self.source["records"] if r["source_id"] != removed["source_id"]]
        new = copy.deepcopy(self.source["records"][0])
        new["source_id"] = "000-new-independent-version"
        self.source["records"].append(new)
        third, appended = self.build(bindings)
        self.assertTrue(all(b in appended["records"] for b in bindings["records"]))
        self.assertNotIn(removed["source_id"], {r["source_id"] for r in third["records"]})
        self.assertEqual(1000903, next(r for r in third["records"] if r["source_id"] == new["source_id"])["version_id"])
        self.source = copy.deepcopy(self.original)
        restored, final = self.build(appended)
        self.assertEqual(first["records"], restored["records"])
        self.assertEqual(appended, final)

    def test_missing_and_unknown_normalized_fields_are_not_defaulted(self):
        for key in SOURCE_FIELDS | {"rarity"}:
            with self.subTest(missing=key):
                self.source = copy.deepcopy(self.original)
                del self.source["records"][0][key]
                with self.assertRaisesRegex(ValueError, key):
                    self.build()
        self.source = copy.deepcopy(self.original)
        self.source["records"][0]["level"] = 30
        with self.assertRaisesRegex(ValueError, "unknown.*level"):
            self.build()

    def test_invalid_source_values_and_duplicate_or_numeric_source_ids(self):
        cases = [("rarity", "gold"), ("position", "CB"), ("source_id", "123"), ("source_id", 123),
                 ("source_id", ""), ("name", ""), ("rating", True), ("rating", 0), ("rating", 2**53),
                 ("base_stats", [1, 2, 3, 4]), ("base_stats", [True] * 5), ("country", None),
                 ("birthday", "2000.99.99"), ("birthday", ""), ("portrait_file", "../x.png"),
                 ("portrait_file", "C:\\x.png"), ("portrait_file", "x:stream.png"),
                 ("portrait_default", 1), ("skill_level", None), ("skill_level", 8), ("bio", None)]
        for field, value in cases:
            with self.subTest(field=field, value=value):
                self.source = copy.deepcopy(self.original)
                self.source["records"][0][field] = value
                with self.assertRaises(ValueError):
                    self.build()
        self.source = copy.deepcopy(self.original)
        self.source["records"][1]["source_id"] = self.source["records"][0]["source_id"]
        with self.assertRaisesRegex(ValueError, "duplicate"):
            self.build()
        self.source = copy.deepcopy(self.original)
        row = next(r for r in self.source["records"] if not r["skill"])
        row["skill_level"] = 9
        with self.assertRaisesRegex(ValueError, "skill_level"):
            self.build()

    def test_binding_conflicts_and_unsafe_ids_rejected(self):
        _, saved = self.build()
        for field, value in [("version_id", True), ("version_id", 2**53), ("version_id", 0),
                             ("player_id", 2**53), ("player_id", 0), ("code", "x"),
                             ("identity_basis", "guess")]:
            with self.subTest(field=field, value=value):
                bindings = copy.deepcopy(saved)
                bindings["records"][0][field] = value
                with self.assertRaises(ValueError):
                    self.build(bindings)
        for field in ["source_id", "version_id", "code"]:
            bindings = copy.deepcopy(saved)
            bindings["records"][1][field] = bindings["records"][0][field]
            with self.subTest(duplicate=field), self.assertRaises(ValueError):
                self.build(bindings)
        bindings = copy.deepcopy(saved)
        legacy = next(r for r in bindings["records"] if r["version_id"] == 101)
        legacy.update(version_id=1009999, code="web-1009999")
        with self.assertRaisesRegex(ValueError, "legacy|binding"):
            self.build(bindings)
        bindings = copy.deepcopy(saved)
        bindings["records"] = [r for r in bindings["records"] if r["version_id"] != 101]
        with self.assertRaises(ValueError):
            self.build(bindings)

    def test_malformed_binding_code_reports_validation_error(self):
        _, saved = self.build()
        for value in [[], {}, None, True, 123]:
            bindings = copy.deepcopy(saved)
            bindings["records"][0]["code"] = value
            with self.subTest(value=value):
                with self.assertRaises(Exception) as caught:
                    self.build(bindings)
                self.assertIsInstance(caught.exception, ValueError)
                self.assertIn("code", str(caught.exception))

    def test_identity_evidence_and_input_isolation(self):
        before = copy.deepcopy(self.source)
        result, bindings = self.build()
        self.assertEqual(before, self.source)
        self.assertEqual(901, len({r["player_id"] for r in result["records"]}))
        self.assertEqual(881, sum(r["identity_basis"] == "unconfirmed-version" for r in bindings["records"]))
        english = {10: "Lionel Messi", 201: "Alan Shearer", 202: "Patrick Vieira", 203: "Roy Keane",
                   204: "Steven Gerrard", 205: "Franco Baresi", 206: "Fernando Hierro", 207: "Gregory Coupet",
                   208: "Rui Costa", 209: "Michel Platini", 210: "Gianluca Zambrotta", 211: "Paolo Rossi", 301: "Paolo Maldini"}
        source_by_id = {r["source_id"]: r for r in self.source["records"]}
        for pid, names in GROUPS.items():
            base = source_by_id[names[0]]
            for source_id in names:
                row = source_by_id[source_id]
                self.assertEqual(base["country"], row["country"], source_id)
                if "en" in row["raw"]:
                    self.assertEqual(english[pid], row["raw"]["en"], source_id)
                if row["birthday_note"] == "":
                    self.assertEqual(base["birthday"], row["birthday"], source_id)
        # The evidence above audits only the explicit lists; it is not a merge rule.
        bindings_before = copy.deepcopy(bindings)
        again, _ = self.build(bindings)
        again["records"][0]["base_stats"][0] = -1
        self.assertEqual(bindings_before, bindings)
        self.assertEqual(before, self.source)

    def test_file_idempotence_rebuild_policy_and_preflight(self):
        with tempfile.TemporaryDirectory(prefix="unified-", dir=tempfile.gettempdir()) as tmp:
            root = Path(tmp)
            source, binding, output = [root / n for n in ["source.json", "bindings.json", "output.json"]]
            source.write_bytes(SOURCE.read_bytes())
            output.write_bytes(b"unrelated file")
            with self.assertRaisesRegex(ValueError, "target|overwrite"):
                builder.generate(source, binding, output)
            self.assertFalse(binding.exists())
            self.assertEqual(b"unrelated file", output.read_bytes())
            output.unlink()
            builder.generate(source, binding, output)
            before = {p: (p.read_bytes(), p.stat().st_mtime_ns) for p in [source, binding, output]}
            builder.generate(source, binding, output)
            self.assertEqual(before, {p: (p.read_bytes(), p.stat().st_mtime_ns) for p in before})
            self.source["records"].reverse()
            source.write_text(json.dumps(self.source), encoding="utf-8")
            builder.generate(source, binding, output)
            for p in [binding, output]:
                self.assertEqual(before[p], (p.read_bytes(), p.stat().st_mtime_ns))
            # Recognized generated files are rebuildable, unlike arbitrary files.
            edited = json.loads(output.read_bytes())
            edited["records"][0]["bio"] = "edited generated data"
            output.write_text(json.dumps(edited), encoding="utf-8")
            builder.generate(source, binding, output)
            self.assertEqual(before[output][0], output.read_bytes())
            for bad_output in [source, binding, root / "missing" / "out.json"]:
                with self.subTest(path=str(bad_output)), self.assertRaises(ValueError):
                    builder.generate(source, binding, bad_output)
            changed = copy.deepcopy(self.source["records"][0])
            changed["source_id"] = "new-record"
            self.source["records"].append(changed)
            source.write_text(json.dumps(self.source), encoding="utf-8")
            builder.generate(source, binding, output)
            self.assertEqual(927, len(json.loads(output.read_bytes())["records"]))

    def test_first_create_partial_write_or_close_failure_cleans_and_retries(self):
        expected, permanent = self.build()
        original_open = Path.open
        for target in ["output", "binding"]:
            for phase in ["write", "close"]:
                with self.subTest(target=target, phase=phase), tempfile.TemporaryDirectory(prefix="unified-failure-") as tmp:
                    root = Path(tmp)
                    source, binding, output = [root / n for n in ["source.json", "bindings.json", "output.json"]]
                    source.write_bytes(SOURCE.read_bytes())
                    failed_path = output if target == "output" else binding
                    streams = []

                    def failing_open(path, mode="r", *args, **kwargs):
                        stream = original_open(path, mode, *args, **kwargs)
                        if path == failed_path and mode == "xb":
                            stream = _FailingCreatedFile(stream, phase)
                            streams.append(stream)
                        return stream

                    with patch.object(Path, "open", failing_open):
                        with self.assertRaisesRegex(OSError, f"injected .*{phase} failure"):
                            builder.generate(source, binding, output)
                    self.assertEqual(1, len(streams))
                    self.assertTrue(streams[0].stream.closed)
                    residue = failed_path.exists()
                    completed_output = (output.read_bytes(), output.stat().st_mtime_ns) if target == "binding" else None
                    retry_error = None
                    try:
                        builder.generate(source, binding, output)
                    except (OSError, ValueError) as error:
                        retry_error = error
                    self.assertIsNone(retry_error, f"{target}/{phase}: residue={residue}, retry={retry_error!r}")
                    self.assertFalse(residue, "本次创建的失败文件必须清理")
                    self.assertEqual(builder.encode_json(expected), output.read_bytes())
                    self.assertEqual(builder.encode_json(permanent), binding.read_bytes())
                    self.assertEqual(SOURCE.read_bytes(), source.read_bytes())
                    if completed_output is not None:
                        self.assertEqual(completed_output, (output.read_bytes(), output.stat().st_mtime_ns))

    def test_first_create_failure_preserves_concurrent_replacement(self):
        original_open = Path.open
        for target in ["output", "binding"]:
            for phase in ["write", "close"]:
                with self.subTest(target=target, phase=phase), tempfile.TemporaryDirectory(prefix="unified-replaced-") as tmp:
                    root = Path(tmp)
                    source, binding, output = [root / n for n in ["source.json", "bindings.json", "output.json"]]
                    source.write_bytes(SOURCE.read_bytes())
                    failed_path = output if target == "output" else binding
                    replacement = root / "replacement.json"
                    replacement.write_bytes(b"keep concurrent replacement")
                    replacement_stat = replacement.stat()
                    created_stat = []

                    def failing_open(path, mode="r", *args, **kwargs):
                        stream = original_open(path, mode, *args, **kwargs)
                        if path == failed_path and mode == "xb":
                            created_stat.append(path.stat())
                            return _FailingCreatedFile(stream, phase, lambda: replacement.replace(path))
                        return stream

                    with patch.object(Path, "open", failing_open):
                        with self.assertRaisesRegex(OSError, f"injected .*{phase} failure"):
                            builder.generate(source, binding, output)
                    self.assertNotEqual((created_stat[0].st_dev, created_stat[0].st_ino),
                                        (replacement_stat.st_dev, replacement_stat.st_ino))
                    self.assertEqual(b"keep concurrent replacement", failed_path.read_bytes())
                    before = {p: (p.read_bytes(), p.stat().st_mtime_ns) for p in [source, binding, output] if p.exists()}
                    with self.assertRaises(ValueError):
                        builder.generate(source, binding, output)
                    self.assertEqual(before, {p: (p.read_bytes(), p.stat().st_mtime_ns) for p in before})

    def test_first_create_open_race_preserves_unknown_file(self):
        original_open = Path.open
        for target in ["output", "binding"]:
            with self.subTest(target=target), tempfile.TemporaryDirectory(prefix="unified-open-race-") as tmp:
                root = Path(tmp)
                source, binding, output = [root / n for n in ["source.json", "bindings.json", "output.json"]]
                source.write_bytes(SOURCE.read_bytes())
                raced_path = output if target == "output" else binding

                def racing_open(path, mode="r", *args, **kwargs):
                    if path == raced_path and mode == "xb":
                        with original_open(path, "xb") as stream:
                            stream.write(b"unknown racing file")
                    return original_open(path, mode, *args, **kwargs)

                with patch.object(Path, "open", racing_open):
                    with self.assertRaises(FileExistsError):
                        builder.generate(source, binding, output)
                self.assertEqual(b"unknown racing file", raced_path.read_bytes())
                with self.assertRaises(ValueError):
                    builder.generate(source, binding, output)
                self.assertEqual(b"unknown racing file", raced_path.read_bytes())

    def test_strict_json_and_initial_audit_completeness(self):
        for field, value in [("schema_version", True), ("schema_version", 2), ("source", "other"),
                             ("records", []), ("unknown", 1)]:
            self.source = copy.deepcopy(self.original)
            self.source[field] = value
            with self.subTest(field=field), self.assertRaises(ValueError):
                self.build()
        self.source = copy.deepcopy(self.original)
        self.source["records"].pop()
        with self.assertRaisesRegex(ValueError, "initial|926"):
            self.build()

    def test_strict_json_files_reject_before_writing(self):
        with tempfile.TemporaryDirectory(prefix="unified-json-") as tmp:
            root = Path(tmp)
            source, binding, output = [root / n for n in ["source.json", "bindings.json", "output.json"]]
            for raw in ["null", "[]", "{}", '{"records":[],"records":[]}', '{"rating":NaN}', "not json"]:
                source.write_text(raw, encoding="utf-8")
                with self.subTest(raw=raw), self.assertRaises(ValueError):
                    builder.generate(source, binding, output)
                self.assertFalse(binding.exists())
                self.assertFalse(output.exists())
            source.write_bytes(SOURCE.read_bytes())
            binding.write_text('{"schema_version":1,"schema_version":1}', encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "duplicate"):
                builder.generate(source, binding, output)
            self.assertFalse(output.exists())

    def test_checked_in_generated_files_match(self):
        binding_path, output_path = DATA / "unified_bindings.json", DATA / "unified_players.json"
        bindings = json.loads(binding_path.read_bytes())
        result, same = self.build(bindings)
        self.assertEqual(builder.encode_json(result), output_path.read_bytes())
        self.assertEqual(builder.encode_json(same), binding_path.read_bytes())
        before = {p: (p.read_bytes(), p.stat().st_mtime_ns) for p in [SOURCE, binding_path, output_path]}
        builder.generate(SOURCE, binding_path, output_path)
        self.assertEqual(before, {p: (p.read_bytes(), p.stat().st_mtime_ns) for p in before})


if __name__ == "__main__":
    unittest.main()
