"""Validate and import the complete offline web171 reference catalog."""

import argparse
import io
import json
import math
import re
from collections import Counter
from datetime import datetime
from hashlib import sha256
from pathlib import Path

from PIL import Image


ROOT = Path(__file__).resolve().parents[1]
CATALOG = ROOT / "docs" / "web171-catalog.json"
TIPS = ROOT / "docs" / "web171-atlas-tips.json"
SOURCE = ROOT / "\u6e38\u620f\u76f8\u5173\u4fe1\u606f" / "\u7f51\u9875\u7403\u5458\u5934\u50cf-v1.7.1"
OUTPUT_JSON = ROOT / "client" / "assets" / "web_players.json"
OUTPUT_PORTRAITS = ROOT / "client" / "assets" / "portraits"
RARITIES = {"legend": 307, "moment": 99, "veteran": 78, "star": 86,
            "purple": 86, "blue": 110, "green": 130, "supreme": 30}
POSITIONS = {"FW": "\u524d\u950b", "MF": "\u4e2d\u573a", "DF": "\u540e\u536b", "GK": "\u95e8\u5c06"}
TABS = {"legend": "\u4f20\u5947", "moment": "\u65f6\u523b", "veteran": "\u8db3\u575b\u5143\u8001",
        "star": "\u7403\u661f", "purple": "\u4f18\u79c0", "blue": "\u4e0d\u9519", "green": "\u7eff\u8272"}
ATLAS_TOTALS = dict(zip(TABS.values(), [247, 99, 75, 77, 82, 110, 130]))
PNG_NAME = re.compile(r"(?:[1-9][0-9]*|h171_[0-9]{3}|tx17_[a-z0-9]+|face_default|cn_[01]|kane|n_4)\.png\Z")
WEB_SOURCE = "http://39.106.46.227:8080/play/"
TRIGGERS = ("shoot", "pass", "save", "defend", "dribble")


def _require(condition, message):
    if not condition:
        raise ValueError(message)


def _number(value, label, low=1, high=300):
    _require(type(value) is int and low <= value <= high, f"{label}: invalid number")
    return value


def _text(value, label, empty=False):
    _require(isinstance(value, str) and (empty or bool(value.strip())), f"{label}: invalid text")
    return value


def _fields(value, keys, label):
    _require(isinstance(value, dict), f"{label}: expected object")
    missing = set(keys) - value.keys()
    _require(not missing, f"{label}: missing fields {sorted(missing)!r}")


def _safe_path(value):
    path = Path(value).absolute()
    for component in [*reversed(path.parents), path]:
        _require(not component.is_symlink() and not component.is_junction(),
                 f"unsafe symlink or junction path: {component}")
    return path.resolve()


def _load_json(path, label):
    def pairs(items):
        result = {}
        for key, value in items:
            _require(key not in result, f"{label}: duplicate JSON key {key}")
            result[key] = value
        return result

    def invalid_constant(value):
        raise ValueError(f"{label}: nonfinite number {value}")

    try:
        path = _safe_path(path)
        data = path.read_bytes()
        value = json.loads(data.decode("utf-8"), object_pairs_hook=pairs, parse_constant=invalid_constant)
    except (OSError, UnicodeError, ValueError) as error:
        raise ValueError(f"{label}: cannot read JSON: {error}") from error
    return value, {"sha256": sha256(data).hexdigest(), "bytes": len(data)}, path


def _index(rows, key, count, label, source_ids=None):
    _require(isinstance(rows, list) and (count is None or len(rows) == count), f"{label}: invalid count")
    result = {}
    for index, row in enumerate(rows):
        context = f"{label} row={index}"
        if isinstance(row, dict):
            context += f" [source_id={row.get('id')!r}, name={row.get('n', row.get('name'))!r}]"
            if source_ids is not None and isinstance(row.get(key), str):
                context += f" [source_id={source_ids.get(row[key])!r}]"
        _fields(row, [key], context)
        value = _text(row[key], f"{context} {key}")
        _require(value not in result, f"{context}: duplicate {key}={value!r}")
        result[value] = row
    return result


def _effects(value, label):
    if isinstance(value, dict):
        for key, item in value.items():
            _effects(item, f"{label}.{key}")
    elif isinstance(value, list):
        for index, item in enumerate(value):
            _effects(item, f"{label}[{index}]")
    else:
        _require(type(value) in (str, int, float) and
                 (not isinstance(value, (int, float)) or
                  (-10_000 <= value <= 10_000 and math.isfinite(value))),
                 f"{label}: invalid effect value or number")


def _read_pngs(source, manifest):
    images = []
    paths = []
    for name, entry in manifest.items():
        path = _safe_path(source / name)
        try:
            data = path.read_bytes()
        except OSError as error:
            raise ValueError(f"missing or unreadable portrait: {name}") from error
        _require(len(data) == entry["bytes"], f"portrait bytes mismatch: {name}")
        _require(sha256(data).hexdigest() == entry["sha256"], f"portrait digest mismatch: {name}")
        try:
            with Image.open(io.BytesIO(data)) as image:
                _require(image.format == "PNG", f"not PNG: {name}")
                _require(image.size == (entry["width"], entry["height"]), f"PNG dimension mismatch: {name}")
                image.verify()
            with Image.open(io.BytesIO(data)) as image:
                image.load()
        except (OSError, ValueError, SyntaxError, Image.DecompressionBombError) as error:
            raise ValueError(f"invalid PNG {name}: {error}") from error
        images.append((name, data))
        paths.append(path)
    _require({p.name for p in source.glob("*.png")} == set(manifest), "manifest: unexpected PNG files")
    _require(len({sha256(data).hexdigest() for _, data in images}) == 339, "portrait digest count mismatch")
    return images, paths


def _prepare(catalog_path, tips_path, portrait_source):
    source = _safe_path(portrait_source)
    c, c_digest, c_path = _load_json(catalog_path, "catalog")
    tips, t_digest, t_path = _load_json(tips_path, "atlas tips")
    p, p_digest, p_path = _load_json(source / "public-portraits.json", "portraits")
    m, m_digest, m_path = _load_json(source / "manifest.json", "manifest")
    _fields(c, ["source", "title", "counts", "rarity", "players", "definitions", "youthRanges"], "catalog")
    _fields(p, ["source", "faces", "faces12", "players"], "portraits")
    _fields(m, ["source", "players", "declaredMappings", "legacyMappings", "uniqueFiles",
                "defaultPortraitVersions", "verifiedFiles"], "manifest")
    _require(c["source"] == p["source"] == m["source"] == WEB_SOURCE, "catalog source mismatch")
    _require(isinstance(c["rarity"], dict) and set(c["rarity"]) == set(RARITIES), "catalog rarity mismatch")
    _require(isinstance(c["counts"], dict) and set(c["counts"]) == set(ATLAS_TOTALS), "atlas counts mismatch")
    _require(isinstance(p["faces"], dict) and len(p["faces"]) == 534 and
             isinstance(p["faces12"], dict) and len(p["faces12"]) == 2, "portrait mapping count mismatch")
    for key, expected in [("players", 926), ("declaredMappings", 534), ("legacyMappings", 2),
                          ("uniqueFiles", 340), ("defaultPortraitVersions", 475)]:
        _require(type(m[key]) is int and m[key] == expected, f"manifest: invalid number {key}")
    manifest = _index(m["verifiedFiles"], "file", 340, "manifest")
    for name, entry in manifest.items():
        _fields(entry, ["sourceFile", "width", "height", "bytes", "sha256", "verified"], "manifest")
        _require(PNG_NAME.fullmatch(name) is not None, f"manifest: unsafe filename {name}")
        _require(entry["verified"] is True, f"manifest: unverified file {name}")
        _number(entry["bytes"], "manifest bytes", 1, 10_000_000)
        size = 256 if name.startswith(("h171_", "tx17_")) else 64
        _require(type(entry["width"]) is int and type(entry["height"]) is int and
                 entry["width"] == entry["height"] == size, f"manifest: invalid dimension {name}")
        _require(isinstance(entry["sha256"], str) and re.fullmatch(r"[0-9a-f]{64}", entry["sha256"]),
                 f"manifest: invalid digest {name}")
        expected = "../cards/face_default.png" if name == "face_default.png" else name
        _require(entry["sourceFile"] == expected, f"manifest: unsafe source filename {name}")

    cards = _index(c["players"], "id", None, "catalog")
    _index(c["players"], "n", None, "catalog")
    portraits = _index(p["players"], "id", None, "portrait")
    _index(p["players"], "name", None, "portrait")
    _require(cards.keys() == portraits.keys(),
             f"portrait source ID/count mismatch relative to catalog: "
             f"missing_ids={sorted(cards.keys() - portraits.keys())!r}; "
             f"extra_ids={sorted(portraits.keys() - cards.keys())!r}")
    _require(len(cards) == 926, "catalog: invalid count")
    definitions = _index(c["definitions"], "n", 506, "catalog definitions")
    for definition in definitions.values():
        _fields(definition, ["trig", "fx", "summary"], "catalog definition")
        _require(definition["trig"] in TRIGGERS, "catalog definition trigger invalid")
        _text(definition["summary"], "catalog definition summary")
        _require(isinstance(definition["fx"], dict), "catalog definition fx")
        _effects(definition, "catalog definition")
    _require(isinstance(c["youthRanges"], dict) and set(c["youthRanges"]) == set(POSITIONS),
             "catalog youth ranges mismatch")
    for templates in c["youthRanges"].values():
        by_id = _index(templates, "id", 8, "catalog youth ranges")
        _index(templates, "n", 8, "catalog youth ranges")
        for template in by_id.values():
            _fields(template, ["kind", "trig", "fx"], "catalog youth ranges")
            _text(template["kind"], "catalog youth ranges kind")
            _require(template["trig"] in TRIGGERS, "catalog youth ranges trigger invalid")
            _require(isinstance(template["fx"], dict), "catalog youth ranges fx invalid")
    _effects(c["youthRanges"], "catalog youth ranges")

    records = []
    differences = []
    for source_id, card in cards.items():
        context = f"source_id={source_id!r}"
        _fields(card, ["n", "r", "pos", "ovr", "nat", "birth", "club", "base", "skill",
                       "requirement", "resolved", "atlas"], f"catalog [{context}]")
        for key in ["n", "r", "pos", "nat", "birth", "club"]:
            _text(card[key], f"catalog {key} [{context}]")
        _require(card["r"] in RARITIES and card["pos"] in POSITIONS, f"catalog rarity/position (r/pos) mismatch [{context}]")
        _number(card["ovr"], f"catalog rating/ovr [{context}]", 1, 200)
        _fields(card["base"], ["atk", "def", "org", "phy", "gk"], f"catalog base [{context}]")
        stats = [_number(card["base"][key], f"catalog base.{key} [{context}]") for key in ["atk", "def", "org", "phy", "gk"]]
        _require(re.fullmatch(r"[0-9]{4}\.[0-9]{2}\.[0-9]{2}", card["birth"]), f"catalog birthday/birth format [{context}]")
        try:
            datetime.strptime(card["birth"], "%Y.%m.%d")
        except ValueError as error:
            raise ValueError(f"catalog birthday/birth invalid [{context}]") from error
        skill = _text(card["skill"], f"catalog skill [{context}]", empty=True)
        resolved = card["resolved"]
        if skill:
            _require(type(card["requirement"]) is int and card["requirement"] in (5, 7, 9),
                     f"catalog requirement invalid number [{context}]")
            _fields(resolved, ["n", "trig", "fx", "summary"], f"resolved [{context}]")
            _require(resolved["n"] == skill and resolved["trig"] in TRIGGERS,
                     f"resolved skill mismatch (n/trig -> catalog.skill) [{context}]")
            _require(isinstance(resolved["fx"], dict), f"resolved fx invalid [{context}]")
            _text(resolved["summary"], f"resolved summary [{context}]")
            _effects(resolved, f"resolved [{context}]")
            if skill in definitions:
                definition = definitions[skill]
                fields = [key for key in ("trig", "fx", "mech", "rkMech", "summary")
                          if resolved.get(key) != definition.get(key)]
                if fields:
                    differences.append({"source_id": source_id, "name": card["n"], "skill": skill,
                                        "fields": fields, "card_resolved": resolved, "definition": definition})
        else:
            _require(card["requirement"] is None and resolved is None,
                     f"catalog no-skill requirement/resolved must be null [{context}]")

        portrait = portraits[source_id]
        _fields(portrait, ["name", "rarity", "rating", "position", "country", "birth", "club", "skill",
                           "requirement", "skillDescription", "bio", "resolvedSource", "resolvedWidth",
                           "resolvedHeight", "isDefault"], f"portrait [{context}]")
        _number(portrait["rating"], f"portrait rating [{context}]", 1, 200)
        _number(portrait["resolvedWidth"], f"portrait resolvedWidth [{context}]", 1, 256)
        _number(portrait["resolvedHeight"], f"portrait resolvedHeight [{context}]", 1, 256)
        _require(type(portrait["isDefault"]) is bool, f"portrait: invalid boolean isDefault [{context}]")
        _text(portrait["bio"], f"portrait bio [{context}]", empty=True)
        for key in ["name", "rarity", "position", "country", "birth", "club"]:
            _text(portrait[key], f"portrait {key} [{context}]")
        _text(portrait["skill"], f"portrait skill [{context}]", empty=True)
        _text(portrait["skillDescription"], f"portrait skillDescription [{context}]", empty=True)
        for left, right in [("n", "name"), ("r", "rarity"), ("ovr", "rating"), ("pos", "position"),
                            ("nat", "country"), ("birth", "birth"), ("club", "club"), ("skill", "skill")]:
            _require(card[left] == portrait[right], f"portrait {right}/catalog.{left} mismatch [{context}]")
        _require(type(portrait["requirement"]) is int and portrait["requirement"] in (5, 7, 9),
                 f"portrait requirement invalid number [{context}]")
        _require(not skill or card["requirement"] == portrait["requirement"], f"portrait/catalog requirement mismatch [{context}]")
        _require(portrait["skillDescription"] == (resolved or {}).get("summary", ""),
                 f"portrait skillDescription/resolved.summary mismatch [{context}]")

        # Only the actually resolved URL selects a file. Declared aliases are raw provenance, not fallback assets.
        url = _text(portrait["resolvedSource"], f"portrait resolvedSource URL [{context}]")
        prefix = WEB_SOURCE + "assets/" + ("cards/" if portrait["isDefault"] else "faces/")
        _require(url.startswith(prefix), f"portrait resolvedSource URL/path mismatch [{context}]")
        filename = url[len(prefix):].split("?", 1)[0]
        _require(PNG_NAME.fullmatch(filename) is not None and filename in manifest,
                 f"portrait file mapping mismatch (resolvedSource -> manifest.file={filename!r}) [{context}]")
        _require((filename == "face_default.png") == portrait["isDefault"],
                 f"portrait default mapping mismatch (resolvedSource/isDefault) [{context}]")
        entry = manifest[filename]
        _require((portrait["resolvedWidth"], portrait["resolvedHeight"]) == (entry["width"], entry["height"]),
                 f"portrait dimension mismatch (resolvedWidth/resolvedHeight -> manifest {filename!r}) [{context}]")

        note = ""
        if card.get("youth17") is not None:
            _require(type(card["youth17"]) is int and card["youth17"] == 1, f"catalog youth17 flag invalid number [{context}]")
            note = "\u9752\u8bad\u8d44\u6599\u65e5\u671f"
        elif card["r"] == "moment" and card["birth"] == "1980.01.01":
            note = "\u7f51\u9875\u7591\u4f3c\u5360\u4f4d\u65e5\u671f"
        records.append({"source_id": source_id, "name": card["n"], "rarity": card["r"],
                        "position": card["pos"], "rating": card["ovr"], "country": card["nat"], "club": card["club"],
                        "base_stats": stats, "birthday": card["birth"], "birthday_note": note, "bio": portrait["bio"],
                        "portrait_file": filename, "portrait_default": portrait["isDefault"], "skill": skill,
                        "skill_level": card["requirement"], "skill_description": (resolved or {}).get("summary", ""),
                        "atlas": card["atlas"], "raw": card, "portrait_raw": portrait})

    source_ids = {record["name"]: record["source_id"] for record in records}
    tip_map = _index(tips, "n", None, "atlas tips", source_ids)
    atlas_cards = {record["name"]: record for record in records if record["atlas"] is not None}
    _require(tip_map.keys() == atlas_cards.keys(),
             f"atlas tips name/count mismatch: "
             f"missing_ids={sorted(source_ids[name] for name in atlas_cards.keys() - tip_map.keys())!r}; "
             f"extra_ids={sorted(source_ids[name] for name in tip_map.keys() - atlas_cards.keys() if name in source_ids)!r}; "
             f"extra_unmapped_names={sorted(tip_map.keys() - source_ids.keys())!r}")
    _require(len(tip_map) == 820, "atlas tips: invalid count")
    coordinates = set()
    for name, record in atlas_cards.items():
        context = f"source_id={record['source_id']!r}"
        atlas, tip = record["atlas"], tip_map[name]
        _fields(atlas, ["tab", "page", "slot", "info"], f"atlas [{context}]")
        _fields(tip, ["tab", "page", "slot", "tip"], f"atlas tip [{context}]")
        for item in (atlas, tip):
            _text(item["tab"], f"atlas tab [{context}]")
            _number(item["page"], f"atlas page [{context}]", 1, 100)
            _number(item["slot"], f"atlas slot [{context}]", 1, 12)
        _require(atlas["tab"] == TABS.get(record["rarity"]) and
                 all(atlas[key] == tip[key] for key in ("tab", "page", "slot")),
                 f"atlas coordinates mismatch (tab/page/slot -> tip) [{context}]")
        _require(atlas["info"] == f"{POSITIONS[record['position']]} {record['rating']}", f"atlas info mismatch [{context}]")
        coordinate = (atlas["tab"], atlas["page"], atlas["slot"])
        _require(coordinate not in coordinates, f"atlas duplicate coordinate={coordinate!r} [{context}]")
        coordinates.add(coordinate)
        expected_tip = f"{record['skill']}\uff1a{record['skill_description']}" if record["skill"] else ""
        _require(tip["tip"] == expected_tip, f"atlas tip/resolved.summary mismatch [{context}]")
        record["skill_description"] = tip["tip"] or record["skill_description"]
    for tab, total in ATLAS_TOTALS.items():
        spec = c["counts"][tab]
        _fields(spec, ["total", "pages"], "atlas count")
        _require(type(spec["total"]) is int and spec["total"] == total and
                 type(spec["pages"]) is int and spec["pages"] == math.ceil(total / 12), "atlas count mismatch")
        _require({(page - 1) * 12 + slot for group, page, slot in coordinates if group == tab} ==
                 set(range(1, total + 1)), "atlas coordinate sequence mismatch")

    counts = {"players": len(records), "atlas_players": len(atlas_cards), "extra_players": len(records) - len(atlas_cards),
              "nonempty_atlas_tips": sum(bool(tip["tip"]) for tip in tips),
              "skilled_players": sum(bool(row["skill"]) for row in records),
              "no_skill_players": sum(not row["skill"] for row in records),
              "default_portraits": sum(row["portrait_default"] for row in records),
              "nondefault_portraits": sum(not row["portrait_default"] for row in records),
              "portrait_files": len(manifest), "portrait_digests": len({entry["sha256"] for entry in manifest.values()}),
              "unreferenced_portrait_files": len(set(manifest) - {row["portrait_file"] for row in records}),
              "placeholder_birthdays": sum(row["birthday_note"] == "\u7f51\u9875\u7591\u4f3c\u5360\u4f4d\u65e5\u671f" for row in records),
              "youth_birthdays": sum(row["birthday_note"] == "\u9752\u8bad\u8d44\u6599\u65e5\u671f" for row in records),
              "id_name_differences": sum(row["source_id"] != row["name"] for row in records),
              "rarities": dict(Counter(row["rarity"] for row in records)),
              "skill_requirements": dict(Counter(str(row["skill_level"]) for row in records if row["skill"]))}
    expected_counts = {"players": 926, "atlas_players": 820, "extra_players": 106, "nonempty_atlas_tips": 480,
                       "skilled_players": 586, "no_skill_players": 340, "default_portraits": 475,
                       "nondefault_portraits": 451, "portrait_files": 340, "portrait_digests": 339,
                       "unreferenced_portrait_files": 11, "placeholder_birthdays": 15, "youth_birthdays": 76,
                       "id_name_differences": 78, "rarities": RARITIES, "skill_requirements": {"5": 45, "7": 64, "9": 477}}
    _require(counts == expected_counts, "catalog aggregate count mismatch")
    _require(len(differences) == 6, "catalog skill definition difference count mismatch")
    images, image_paths = _read_pngs(source, manifest)
    result = {"schema_version": 1, "source": "web171", "records": records, "definitions": c["definitions"],
              "youth_ranges": c["youthRanges"],
              "audit": {"schema_version": 1, "inputs": {"catalog": c_digest, "atlas_tips": t_digest,
                                                       "portraits": p_digest, "manifest": m_digest},
                        "counts": counts, "skill_definition_differences": differences}}
    return result, images, [c_path, t_path, p_path, m_path, *image_paths], source


def build_catalog(catalog_path, tips_path, portrait_source) -> dict:
    """Return schema 1 only after validating all records and all 340 source PNGs."""
    return _prepare(catalog_path, tips_path, portrait_source)[0]


def import_catalog(catalog_path, tips_path, portrait_source, output_json, output_portraits) -> dict:
    """Preflight every input/target, then exclusively create missing identical-byte assets."""
    result, images, inputs, source = _prepare(catalog_path, tips_path, portrait_source)
    output_json, output_portraits = _safe_path(output_json), _safe_path(output_portraits)
    _require(not (output_portraits == source or source in output_portraits.parents or output_portraits in source.parents),
             "output path overlaps source archive")
    _require(source not in output_json.parents and output_json != source, "output path inside source archive")
    _require(output_json != output_portraits and output_portraits not in output_json.parents,
             "output JSON/image path alias")
    _require(output_json.parent.is_dir() and output_portraits.parent.is_dir(), "output parent missing")
    _require(not output_portraits.exists() or output_portraits.is_dir(), "portrait target is not directory")
    input_ids = {(path.stat().st_dev, path.stat().st_ino) for path in inputs}
    targets = [(output_json, (json.dumps(result, ensure_ascii=False, indent=2) + "\n").encode("utf-8")),
               *((output_portraits / name, data) for name, data in images)]
    pending = []
    for path, data in targets:
        path = _safe_path(path)
        if path.exists():
            stat = path.stat()
            _require((stat.st_dev, stat.st_ino) not in input_ids, f"source/output file alias: {path}")
            _require(path.is_file() and path.read_bytes() == data, f"refuse different target: {path}")
        else:
            pending.append((path, data))

    _safe_path(output_portraits)
    output_portraits.mkdir(exist_ok=True)
    opened = []
    try:
        # Reserve all names before writing. A racing creator cannot be overwritten, and reservations roll back.
        for path, data in pending:
            _safe_path(path)
            stream = path.open("xb")
            opened.append((path, stream, data, path.stat().st_ino))
        for _, stream, data, _ in opened:
            stream.write(data)
        for _, stream, _, _ in opened:
            stream.close()
    except (OSError, ValueError) as error:
        cleanup_errors = []
        for path, stream, _, inode in opened:
            try:
                stream.close()
            except (OSError, ValueError) as cleanup_error:
                cleanup_errors.append(f"close {path}: {cleanup_error}")
            try:
                if not path.is_symlink() and path.exists() and path.stat().st_ino == inode:
                    path.unlink()
            except (OSError, ValueError) as cleanup_error:
                cleanup_errors.append(f"unlink {path}: {cleanup_error}")
        detail = f"; cleanup failures: {'; '.join(cleanup_errors)}" if cleanup_errors else ""
        raise ValueError(f"concurrent or unwritable target: {error}{detail}") from error
    return result


def main():
    parser = argparse.ArgumentParser(description="\u79bb\u7ebf\u6821\u9a8c\u5e76\u5bfc\u5165\u7f51\u9875\u5168\u91cf\u7403\u5458\u8d44\u6599")
    parser.add_argument("--catalog", type=Path, default=CATALOG)
    parser.add_argument("--tips", type=Path, default=TIPS)
    parser.add_argument("--source", type=Path, default=SOURCE)
    parser.add_argument("--output", type=Path, default=OUTPUT_JSON)
    parser.add_argument("--portraits", type=Path, default=OUTPUT_PORTRAITS)
    args = parser.parse_args()
    try:
        result = import_catalog(args.catalog, args.tips, args.source, args.output, args.portraits)
    except (OSError, ValueError) as error:
        parser.exit(1, f"\u7403\u5458\u8d44\u6599\u5bfc\u5165\u5931\u8d25\uff1a{error}\n")
    counts = result["audit"]["counts"]
    print(f"\u5df2\u6821\u9a8c\u5bfc\u5165 {counts['players']} \u7248\u7403\u5458\uff1a\u56fe\u9274 {counts['atlas_players']}\uff0c"
          f"\u989d\u5916 {counts['extra_players']}\uff1b\u539f\u5934\u50cf {counts['portrait_files']} \u4e2a\u6587\u4ef6"
          f"\uff08{counts['portrait_digests']} \u79cd\u6458\u8981\uff09\uff0c\u9ed8\u8ba4\u8138 {counts['default_portraits']} \u7248\u3002")


if __name__ == "__main__":
    main()
