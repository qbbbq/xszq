"""Offline catalog v1. Bindings are permanent; generated profiles are rebuildable.

source_digest: SHA256 of encode_json(normalized source records sorted by source_id).
binding_digest: SHA256 of encode_json(the complete binding document, including
records no longer present in the source). encode_json is sorted-key, UTF-8,
two-space indented JSON with one trailing LF. Neither digest depends on input order.
The audited raw file digest is locked separately by the contract test.
"""

import argparse
import copy
import datetime
import json
import os
import re
import tempfile
from hashlib import sha256
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "client/assets/web_players.json"
DATA = ROOT / "server/internal/game/data"
MAX_SAFE_ID = 2**53 - 1
FIRST_ID = 1000001
QUALITY = {"green": 1, "purple": 2, "star": 3, "veteran": 4,
           "legend": 5, "moment": 6, "blue": 7, "supreme": 8}
INITIAL_COUNTS = {1: 130, 2: 86, 3: 86, 4: 78, 5: 307, 6: 99, 7: 110, 8: 30}
# Approved full source IDs, never fuzzy names, English names or portrait matches.
LEGACY = {
    1: "埃尔顿", 2: "布鲁诺", 3: "奥尔森", 4: "吴天宇", 5: "M·费尔南德斯",
    6: "赵磊", 7: "徐建峰", 101: "梅西(第48周最佳)", 102: "梅西(生涯)",
    103: "梅西", 104: "梅西(时刻)", 105: "梅西(世界冠军)", 201: "希勒",
    202: "维埃拉", 203: "罗伊·基恩", 204: "杰拉德", 205: "巴雷西", 206: "耶罗",
    207: "格雷戈里·库佩", 208: "鲁伊·科斯塔", 209: "普拉蒂尼", 210: "赞布罗塔",
    211: "罗西", 301: "马尔蒂尼",
}
LEGACY_POSITIONS = dict(zip(LEGACY.values(), ["GK", "DF", "DF", "MF", "MF", "MF", "FW"] +
                            ["FW"] * 5 + ["FW", "MF", "MF", "MF", "DF", "DF", "GK",
                                          "MF", "MF", "DF", "FW", "DF"]))
IDENTITIES = {
    10: ("梅西", "梅西(时刻)", "梅西(生涯)", "梅西(至尊)", "梅西(MSN)", "梅西(世界冠军)",
         "梅西(至尊对决)", "梅西(蓝白秘境)", "梅西(荣耀典藏)", "梅西(第48周最佳)"),
    201: ("希勒",), 202: ("维埃拉", "维埃拉(巅峰)"),
    203: ("罗伊·基恩", "罗伊·基恩(擂台)", "罗伊·基恩(擂主)"),
    204: ("杰拉德", "杰拉德(巅峰)", "杰拉德(联赛传奇)"),
    205: ("巴雷西", "巴雷西(至尊)"), 206: ("耶罗", "耶罗(擂台)", "耶罗(擂主)"),
    207: ("格雷戈里·库佩",), 208: ("鲁伊·科斯塔",), 209: ("普拉蒂尼", "普拉蒂尼(至尊)"),
    210: ("赞布罗塔",), 211: ("罗西", "罗西(西班牙之夏)", "罗西(巅峰)"),
    301: ("马尔蒂尼", "马尔蒂尼(生涯)", "马尔蒂尼(至尊)", "马尔蒂尼(圣西罗永恒)",
          "马尔蒂尼(红黑秘境)", "马尔蒂尼(荣耀典藏)"),
}
CONFIRMED = {s: pid for pid, names in IDENTITIES.items() for s in names}
REPLACEMENTS = {LEGACY[i]: i for i in range(1, 8)}
LEGACY_BY_SOURCE = {s: v for v, s in LEGACY.items()}
SOURCE_FIELDS = {
    "source_id", "name", "position", "rating", "country", "club", "base_stats", "birthday",
    "birthday_note", "bio", "portrait_file", "portrait_default", "skill", "skill_level", "skill_description",
}
BINDING_FIELDS = {"source_id", "version_id", "player_id", "code", "identity_basis"}


def encode_json(value):
    return (json.dumps(value, ensure_ascii=False, sort_keys=True, indent=2, allow_nan=False) + "\n").encode("utf-8")


def _keys(value, required, optional, context):
    if not isinstance(value, dict):
        raise ValueError(f"{context}: expected object")
    missing, unknown = required - value.keys(), value.keys() - required - optional
    if missing or unknown:
        raise ValueError(f"{context}: missing={sorted(missing)}, unknown={sorted(unknown)}")


def _integer(value, maximum, context):
    if type(value) is not int or not 1 <= value <= maximum:
        raise ValueError(f"{context}: expected positive safe integer <= {maximum}")


def _text(value, context, nonempty=False):
    if not isinstance(value, str) or "\x00" in value or (nonempty and not value.strip()):
        raise ValueError(f"{context}: invalid text")


def _source_id(value):
    _text(value, "source_id", True)
    if value.strip() != value or value.isdecimal() or any(ord(c) < 32 for c in value):
        raise ValueError("source_id: bare numeric or invalid source ID")


def _identity(source_id, version):
    if source_id in REPLACEMENTS:
        return REPLACEMENTS[source_id], "approved-legacy-replacement"
    if source_id in CONFIRMED:
        return CONFIRMED[source_id], "explicit-source-list"
    return version, "unconfirmed-version"


def build_catalog(source, bindings=None):
    """Return (catalog, permanent bindings), without mutating inputs or writing files.

    No bindings means audited 926-entry bootstrap. Later sources may add/delete
    records only when supplying the saved bindings; removed IDs stay reserved.
    """
    _keys(source, {"schema_version", "source", "records"}, {"definitions", "youth_ranges", "audit"}, "source")
    if type(source["schema_version"]) is not int or source["schema_version"] != 1 or source["source"] != "web171":
        raise ValueError("source: unsupported schema_version/source")
    if not isinstance(source["records"], list) or not source["records"]:
        raise ValueError("source records: expected nonempty list")
    normalized = {}
    for row in source["records"]:
        context = str(row.get("source_id", "source record")) if isinstance(row, dict) else "source record"
        _keys(row, SOURCE_FIELDS | {"rarity"}, {"atlas", "raw", "portrait_raw"}, context)
        sid = row["source_id"]
        _source_id(sid)
        if sid in normalized:
            raise ValueError(f"{sid}: duplicate source_id")
        for key in SOURCE_FIELDS - {"rating", "base_stats", "portrait_default", "skill_level"}:
            _text(row[key], f"{sid}.{key}", key in {"name", "country", "club", "birthday"})
        if not isinstance(row["rarity"], str) or row["rarity"] not in QUALITY:
            raise ValueError(f"{sid}.rarity: unknown quality")
        if row["position"] not in {"GK", "DF", "MF", "FW"}:
            raise ValueError(f"{sid}.position: invalid position")
        if sid in LEGACY_POSITIONS and row["position"] != LEGACY_POSITIONS[sid]:
            raise ValueError(f"{sid}.position: legacy position changed")
        _integer(row["rating"], 999, f"{sid}.rating")
        if not isinstance(row["base_stats"], list) or len(row["base_stats"]) != 5:
            raise ValueError(f"{sid}.base_stats: expected five stats")
        for stat in row["base_stats"]:
            _integer(stat, 999, f"{sid}.base_stats")
        if not re.fullmatch(r"[0-9]{4}\.[0-9]{2}\.[0-9]{2}", row["birthday"]):
            raise ValueError(f"{sid}.birthday: invalid date")
        try:
            datetime.date.fromisoformat(row["birthday"].replace(".", "-"))
        except ValueError as error:
            raise ValueError(f"{sid}.birthday: invalid date") from error
        if not re.fullmatch(r"[A-Za-z0-9_][A-Za-z0-9_.-]*\.png", row["portrait_file"]):
            raise ValueError(f"{sid}.portrait_file: expected PNG basename")
        if type(row["portrait_default"]) is not bool:
            raise ValueError(f"{sid}.portrait_default: expected boolean")
        level = row["skill_level"]
        if row["skill"]:
            if type(level) is not int or level not in {5, 7, 9}:
                raise ValueError(f"{sid}.skill_level: expected 5, 7 or 9")
        elif level is not None:
            raise ValueError(f"{sid}.skill_level: no skill requires null")
        normalized[sid] = {k: copy.deepcopy(row[k]) for k in SOURCE_FIELDS} | {"quality": QUALITY[row["rarity"]]}

    saved = {}
    versions, codes = set(), set()
    if bindings is not None:
        _keys(bindings, {"schema_version", "records"}, set(), "bindings")
        if type(bindings["schema_version"]) is not int or bindings["schema_version"] != 1 or not isinstance(bindings["records"], list):
            raise ValueError("bindings: invalid schema_version/records")
        for entry in bindings["records"]:
            _keys(entry, BINDING_FIELDS, set(), "binding")
            sid, version = entry["source_id"], entry["version_id"]
            _source_id(sid)
            _integer(version, MAX_SAFE_ID, f"{sid}.binding.version_id")
            _integer(entry["player_id"], MAX_SAFE_ID, f"{sid}.binding.player_id")
            _text(entry["code"], f"{sid}.binding.code", True)
            if sid in saved or version in versions or entry["code"] in codes:
                raise ValueError(f"{sid}: duplicate binding source_id/version_id/code")
            if (sid in LEGACY_BY_SOURCE and version != LEGACY_BY_SOURCE[sid]) or (sid not in LEGACY_BY_SOURCE and version < FIRST_ID):
                raise ValueError(f"{sid}: invalid legacy binding")
            if entry["code"] != f"web-{version}" or len(entry["code"]) > 32:
                raise ValueError(f"{sid}: invalid binding code")
            if (entry["player_id"], entry["identity_basis"]) != _identity(sid, version):
                raise ValueError(f"{sid}: invalid binding player_id/identity_basis")
            saved[sid] = copy.deepcopy(entry)
            versions.add(version)
            codes.add(entry["code"])
        if not (set(LEGACY.values()) | set(CONFIRMED)) <= saved.keys():
            raise ValueError("bindings: missing permanent explicit/legacy bindings")
    else:
        from collections import Counter
        if len(normalized) != 926 or Counter(r["quality"] for r in normalized.values()) != INITIAL_COUNTS:
            raise ValueError("initial source: expected audited 926 records and eight quality counts")
        if not (set(LEGACY.values()) | set(CONFIRMED)) <= normalized.keys():
            raise ValueError("initial source: missing explicit/legacy source_id")

    next_id = max([FIRST_ID - 1, *versions]) + 1
    for sid in sorted(normalized):
        if sid in saved:
            continue
        if sid in LEGACY_BY_SOURCE:
            version = LEGACY_BY_SOURCE[sid]
        else:
            version = next_id
            next_id += 1
        _integer(version, MAX_SAFE_ID, f"{sid}.version_id")
        pid, basis = _identity(sid, version)
        saved[sid] = dict(source_id=sid, version_id=version, player_id=pid,
                          code=f"web-{version}", identity_basis=basis)
    permanent = {"schema_version": 1, "records": [saved[s] for s in sorted(saved)]}
    records = [normalized[s] | {k: saved[s][k] for k in ("version_id", "player_id", "code")} for s in sorted(normalized)]
    catalog = {"schema_version": 1,
               "source_digest": sha256(encode_json([normalized[s] for s in sorted(normalized)])).hexdigest(),
               "binding_digest": sha256(encode_json(permanent)).hexdigest(), "records": records}
    return catalog, permanent


def _load(path):
    def pairs(items):
        result = {}
        for key, value in items:
            if key in result:
                raise ValueError(f"{path}: duplicate JSON key {key}")
            result[key] = value
        return result

    def invalid(value):
        raise ValueError(f"{path}: nonfinite JSON number {value}")

    return json.loads(path.read_text(encoding="utf-8"), object_pairs_hook=pairs, parse_constant=invalid)


def generate(source_path, bindings_path, output_path):
    """Preflight both targets before any writes; never overwrite unrecognized files.

    With saved bindings, an output with the v1 envelope and matching old/new
    binding digest is recognized as a rebuildable generated file. Without saved
    bindings, only an exactly identical output is accepted. No force switch.
    """
    source_path, bindings_path, output_path = map(Path, (source_path, bindings_path, output_path))
    paths = [source_path, bindings_path, output_path]
    for path in paths:
        if not path.parent.is_dir():
            raise ValueError(f"parent directory missing: {path.parent}")
        if any(p.is_symlink() for p in (path, *path.parents)):
            raise ValueError(f"symlink path not allowed: {path}")
    for index, path in enumerate(paths):
        for other in paths[index + 1:]:
            if path.resolve() == other.resolve() or (path.exists() and other.exists() and path.samefile(other)):
                raise ValueError("source/bindings/output path alias")
    old = _load(bindings_path) if bindings_path.exists() else None
    catalog, permanent = build_catalog(_load(source_path), old)
    output_bytes, binding_bytes = encode_json(catalog), encode_json(permanent)
    if output_path.exists() and output_path.read_bytes() != output_bytes:
        try:
            previous = _load(output_path)
            _keys(previous, {"schema_version", "source_digest", "binding_digest", "records"}, set(), "target")
            accepted = {catalog["binding_digest"], sha256(encode_json(old)).hexdigest()} if old is not None else set()
            if (type(previous["schema_version"]) is not int or previous["schema_version"] != 1
                    or previous["binding_digest"] not in accepted or not isinstance(previous["records"], list)
                    or not isinstance(previous["source_digest"], str)
                    or not re.fullmatch(r"[0-9a-f]{64}", previous["source_digest"])):
                raise ValueError("unrecognized generated target")
        except (ValueError, TypeError) as error:
            raise ValueError(f"target overwrite refused: {output_path}") from error
    # Output first: after an interrupted binding update, the next run recognizes
    # its new digest as well as the old digest. Each individual replacement is atomic.
    for path, payload in [(output_path, output_bytes), (bindings_path, binding_bytes)]:
        if path.exists() and path.read_bytes() == payload:
            continue
        if not path.exists():
            stream = path.open("xb")
            created = os.fstat(stream.fileno())
            try:
                with stream:
                    stream.write(payload)
            except BaseException:
                try:
                    stream.close()
                finally:
                    try:
                        # Only remove our exclusive creation, never a replacement.
                        if os.path.samestat(created, path.lstat()):
                            path.unlink()
                    except FileNotFoundError:
                        pass
                raise
            continue
        temp_name = None
        try:
            with tempfile.NamedTemporaryFile(dir=path.parent, prefix=path.name + ".", delete=False) as stream:
                temp_name = stream.name
                stream.write(payload)
            os.replace(temp_name, path)
        finally:
            if temp_name is not None and Path(temp_name).exists():
                Path(temp_name).unlink()
    return catalog


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source", type=Path, default=SOURCE)
    parser.add_argument("--bindings", type=Path, default=DATA / "unified_bindings.json")
    parser.add_argument("--output", type=Path, default=DATA / "unified_players.json")
    args = parser.parse_args()
    try:
        result = generate(args.source, args.bindings, args.output)
    except (OSError, ValueError) as error:
        parser.exit(1, f"生成失败: {error}\n")
    print(f"已生成/核验 {len(result['records'])} 条；source_digest={result['source_digest']}；binding_digest={result['binding_digest']}")
