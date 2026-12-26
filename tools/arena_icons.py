from pathlib import Path
from shutil import copyfile

from PIL import Image
from playwright.sync_api import sync_playwright

root = Path(__file__).resolve().parents[1]
src = root / '.superpowers/brainstorm/events-1224/content'
dest = root / 'client/assets/arena'
originals = ('friendly', 'hall', 'cap', 'belt', 'cup', 'ladder')


def verify():
    for key in originals:
        name = key + '.png'
        assert (src / name).read_bytes() == (dest / name).read_bytes(), name
    for key in ('league', 'nations'):
        with Image.open(dest / (key + '.png')) as icon:
            assert icon.size == (384, 384) and icon.getchannel('A').getextrema() == (0, 255)
            assert icon.getcolors(100) is None
    assert (dest / 'league.png').read_bytes() != (dest / 'nations.png').read_bytes()
    print('八张赛事图标校验通过')


def extract():
    dest.mkdir(exist_ok=True)
    for key in originals:
        copyfile(src / (key + '.png'), dest / (key + '.png'))
    with sync_playwright() as api:
        browser = api.chromium.launch(channel='chrome', headless=True, args=['--disable-background-networking'])
        page = browser.new_page(viewport={'width': 384, 'height': 384})
        page.context.route('**/*', lambda route: route.abort())
        page.set_content((src / 'arena.html').read_text(encoding='utf-8'))
        # Read the final DOM: arena() adds the wreath, football and star after svg().
        icons = page.locator('section .event svg').evaluate_all('(icons) => icons.map(s => s.outerHTML)')
        assert len(icons) == 2 and 'ellipse' in icons[0] and 'M60 2 65 13' in icons[1]
        for key, svg in zip(('league', 'nations'), icons):
            page.set_content('<style>body{margin:0}svg{display:block;width:384px!important;height:384px!important}</style>' + svg)
            page.screenshot(path=str(dest / (key + '.png')), omit_background=True)
        browser.close()


if __name__ == '__main__':
    extract()
    verify()
