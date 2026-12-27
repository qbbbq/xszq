"""Build the local card data file. Only its index is tracked in git."""
from pathlib import Path
from PIL import Image
import hashlib, json, io, re

base = Path(__file__).resolve().parents[1]
client = base / 'client'
raw = bytearray()
index = {}
for folder in ('web_cards', 'portraits'):
    for p in sorted((client/'assets'/folder).glob('*.png')):
        if p.name == 'face_default.png': continue
        assert p.is_file() and not p.is_symlink() and re.fullmatch(r'[a-zA-Z0-9_-]+\.png', p.name), p
        source = Image.open(p).convert('RGBA')
        assert max(source.size) <= 256
        encoded = io.BytesIO()
        if folder == 'portraits':
            source.thumbnail((192,192), Image.Resampling.LANCZOS)
            source.save(encoded, 'WEBP', quality=89, method=5)
        else:
            source.save(encoded, 'WEBP', lossless=True, method=5)
        pixels = encoded.getvalue()
        assert Image.open(io.BytesIO(pixels)).size == source.size
        index[folder+'/'+p.name] = [len(raw),len(pixels),*source.size]
        raw.extend(pixels)
assert len(index) >= 399 and 0 < len(raw) < 8*1024**2
sha = hashlib.sha256(raw).hexdigest()
name = 'club-art-'+sha[:16]+'.bin'
release = base/'release-football-cn'/'packages'
release.mkdir(parents=True,exist_ok=True)
(release/name).write_bytes(raw)
(client/'card_art_index.json').write_text(json.dumps(dict(sha256=sha, file=name, size=len(raw), files=index), separators=(',',':'))+'\n', encoding='utf-8')
print(len(index),name,len(raw),sha)