"""Prepare the five supplied MP3s for Godot without transcoding or modifying originals."""

from hashlib import sha256
from pathlib import Path
from shutil import copyfile


ROOT = Path(__file__).resolve().parents[1]
TRACKS = (
    "伊莲（Hélène Rollès） - Ce train qui s'en va.mp3",
    "Sofia Jannok - Liekkas.mp3",
    "Kelly Clarkson - Because of You.mp3",
    "Eric Clapton - Tears in Heaven.mp3",
    "Robbie Williams - Better Man.mp3",
)


def main():
    output = ROOT / "client" / "assets" / "music"
    output.mkdir(exist_ok=True)
    for number, filename in enumerate(TRACKS, 1):
        source = ROOT / "游戏相关信息" / filename
        dest = output / f"{number:02}.mp3"
        digest = sha256(source.read_bytes()).digest()
        if not dest.exists():
            copyfile(source, dest)
        if sha256(dest.read_bytes()).digest() != digest:
            raise ValueError(f"副本与原件不同，请检查：{dest}")
        print(f"{dest.name}  {digest.hex()[:16]}  {dest.stat().st_size} 字节  {filename}")


if __name__ == "__main__":
    main()
