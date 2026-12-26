"""Copy only the three approved archival portraits, without changing their bytes."""

import argparse
import io
import json
from hashlib import sha256
from pathlib import Path

from PIL import Image


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "游戏相关信息" / "网页球员头像-v1.7.1"
OUTPUT = ROOT / "client" / "assets" / "portraits"
PORTRAITS = {"114.png": (64, 64), "h171_089.png": (256, 256), "h171_100.png": (256, 256)}


def import_portraits(source: Path, output: Path) -> list[Path]:
    source, output = Path(source).resolve(), Path(output).resolve()
    if output == source or source in output.parents:
        raise ValueError("目标目录不能位于原始归档内")
    try:
        manifest = json.loads((source / "manifest.json").read_text(encoding="utf-8"))
    except (OSError, ValueError) as error:
        raise ValueError(f"无法读取头像清单：{error}") from error
    if not isinstance(manifest, dict) or not isinstance(manifest.get("verifiedFiles"), list):
        raise ValueError("头像清单缺少 verifiedFiles 数组")

    pending = []
    targets = []
    # Preflight every selected source and destination before writing any file.
    for name, size in PORTRAITS.items():
        entries = [entry for entry in manifest["verifiedFiles"]
                   if isinstance(entry, dict) and entry.get("file") == name]
        if len(entries) != 1 or entries[0].get("verified") is not True:
            raise ValueError(f"头像清单缺项、重复或未验证：{name}")
        entry = entries[0]
        try:
            data = (source / name).read_bytes()
        except OSError as error:
            raise ValueError(f"缺少或无法读取头像：{name}") from error
        if sha256(data).hexdigest() != entry.get("sha256"):
            raise ValueError(f"头像 SHA-256 与清单不一致：{name}")
        if entry.get("bytes") != len(data) or (entry.get("width"), entry.get("height")) != size:
            raise ValueError(f"头像清单的字节数或尺寸不合法：{name}")
        try:
            with Image.open(io.BytesIO(data)) as image:
                if image.format != "PNG" or image.size != size:
                    raise ValueError("不是指定尺寸的 PNG")
                image.verify()
            with Image.open(io.BytesIO(data)) as image:
                image.load()
        except (OSError, ValueError, SyntaxError) as error:
            raise ValueError(f"不合法的头像图片：{name}（{error}）") from error
        target = output / name
        if target.exists() or target.is_symlink():
            if not target.is_file() or target.read_bytes() != data:
                raise ValueError(f"拒绝覆盖不同的目标文件：{target}")
        else:
            pending.append((target, data))
        targets.append(target)

    if not output.parent.is_dir():
        raise ValueError(f"目标父目录不存在：{output.parent}")
    output.mkdir(exist_ok=True)
    for target, data in pending:
        # Exclusive creation also prevents overwriting a concurrently created file.
        with target.open("xb") as stream:
            stream.write(data)
    return targets


def main():
    parser = argparse.ArgumentParser(description="离线校验并导入已确认的三张球员头像")
    parser.add_argument("--source", type=Path, default=SOURCE)
    parser.add_argument("--output", type=Path, default=OUTPUT)
    args = parser.parse_args()
    try:
        targets = import_portraits(args.source, args.output)
    except (OSError, ValueError) as error:
        parser.exit(1, f"头像导入失败：{error}\n")
    for target in targets:
        data = target.read_bytes()
        print(f"已校验 {target.name}  {len(data)} 字节  SHA-256 {sha256(data).hexdigest()}")


if __name__ == "__main__":
    main()
