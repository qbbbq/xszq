"""Render the website's vector badge for Godot and Android. Requires Chrome, Playwright and Pillow."""
from pathlib import Path
from io import BytesIO
from PIL import Image, ImageOps, ImageChops
from playwright.sync_api import sync_playwright

root = Path(__file__).resolve().parents[1]
assets = root / 'client/assets'
with sync_playwright() as p:
    browser = p.chromium.launch(channel='chrome', headless=True)
    page = browser.new_page(viewport={'width': 512, 'height': 512}, device_scale_factor=3)
    page.set_content('<style>body{margin:0}</style>' + (root/'download/logo.svg').read_text(encoding='utf8'))
    badge = Image.open(BytesIO(page.screenshot(omit_background=True))).convert('RGBA')
    browser.close()

def resize(n):
    return badge.resize((n, n), Image.Resampling.LANCZOS)

resize(512).save(assets/'football_logo.png')
# Keep the circular mark within the adaptive icon's safe area, with room for the launcher's motion.
fg = Image.new('RGBA', (432, 432))
fg.alpha_composite(resize(264), (84, 84))
fg.save(assets/'football_foreground.png')
Image.new('RGB', fg.size, '#09152b').save(assets/'football_background.png')
mono = Image.new('RGBA', fg.size, 'white')
mono.putalpha(ImageChops.multiply(fg.getchannel('A'), ImageOps.grayscale(fg).point(lambda x: max(0, min(255, (x-76)*4)))))
mono.save(assets/'football_monochrome.png')
