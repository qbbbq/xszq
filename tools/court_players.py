"""烘焙球场暂用造型。只用本地自绘源稿，不需要参考截图或联网。"""
from base64 import b64decode
from io import BytesIO
from pathlib import Path
import sys

from PIL import Image
from playwright.sync_api import sync_playwright

import player_art

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / '.superpowers/brainstorm/stride-2d'))
import matchlook

WIDTH, HEIGHT = 92, 128
RUN = [*range(16), *range(36, 44)]
# 只移动图格内的留白，绘制时还原脚底支点，保持射门后摆和随摆完整。
PADDING = {18:5,19:6,20:6,28:-8,29:-12,30:-8}
OUTPUT = ROOT / 'client/assets/court_players.png'
HAIR = ['301b17','44221d','1c1520','70391e','c58928','291625','53281a']


def costume(svg, player):
    red = player < 7
    index = player % 7
    if index == 0:
        colors = 'fff79b ffc526 e57817 914020' if red else 'afffe5 34edbb 089c86 095f56'
        for key, palette in [('r', colors), ('n', '46577a 24324c 141931'), ('w', 'ffffff e7ebff 98a5bf')]:
            start = svg.index(f'<linearGradient id="{key}"')
            end = svg.index('</linearGradient>', start) + len('</linearGradient>')
            svg = svg[:start] + matchlook.colors(key, palette) + svg[end:]
        svg = svg.replace('#ecebf3', '#242839').replace('#535267', '#f0b031')
    if player in (2, 5, 10):
        svg = svg.replace('fff2bf','ebaa74').replace('f5bb86','c57748').replace('d9895b','9c512e').replace('984731','632e21')
    return svg.replace('331723' if red else '4d2118', HAIR[index])


def running_strip(page, player, mirror):
    frames = []
    for frame in [*range(62,86),10]:
        # 门将保持纯色，无客队条纹。与站立接球姿势共用金色、薄荷色。
        svg, _ = matchlook.render(player <= 7, frame, player % 7 + 1, mirror)
        frames.append(costume(svg, player))
    data = page.evaluate('''async list => {
        const c=document.createElement('canvas');c.width=368*list.length;c.height=512;
        const ctx=c.getContext('2d');
        for (const [i,svg] of list.entries()) {
            const im=new Image();im.src='data:image/svg+xml,'+encodeURIComponent(svg);
            await im.decode();ctx.drawImage(im,368*i+7.36,41.12,353.28,441.6);
        }
        return c.toDataURL().split(',')[1];
    }''',frames)
    return Image.open(BytesIO(b64decode(data))).resize((WIDTH*25, HEIGHT), Image.Resampling.BOX)


def main():
    atlas = Image.new('RGBA', (WIDTH*44, HEIGHT*28))
    with sync_playwright() as pw:
        channel = None if Path(pw.chromium.executable_path).exists() else 'chrome'
        browser = pw.chromium.launch(channel=channel, args=['--disable-gpu'])
        page = browser.new_page(offline=True, reduced_motion='reduce')
        page.goto(player_art.SOURCE.as_uri())
        for row in range(28):
            player = row // 2
            kit = costume(matchlook.art(player <= 7), player)
            args = [row, 144, HEIGHT, 36, '<svg xmlns="http://www.w3.org/2000/svg">'+kit+'</svg>']
            data = page.evaluate(player_art.RENDER_ROW, args)
            poses = Image.open(BytesIO(b64decode(data))).resize((144*36, HEIGHT), Image.Resampling.BOX)
            for col in range(16,36):
                start = 144*col+(144-WIDTH)//2-PADDING.get(col,0)
                frame = poses.crop((start,0,start+WIDTH,HEIGHT))
                atlas.paste(frame,(col*WIDTH,row*HEIGHT))
            runs = running_strip(page, player, bool(row%2))
            for i,col in enumerate(RUN + ([33] if player%7 else [])):
                atlas.paste(runs.crop((i*WIDTH,0,(i+1)*WIDTH,HEIGHT)),(col*WIDTH,row*HEIGHT))
            for col in range(44):
                tile = atlas.crop((col*WIDTH,row*HEIGHT,(col+1)*WIDTH,(row+1)*HEIGHT))
                bounds = tile.getbbox()
                empty = col in (34,35) and player%7 != 0
                if (bounds is None) != empty or (bounds and (min(bounds[:2])<1 or bounds[2]>=WIDTH or bounds[3]>=HEIGHT)):
                    raise ValueError((row,col,bounds))
        browser.close()
    atlas.save(OUTPUT)
    print(OUTPUT.name,atlas.size,'28 rows checked')


if __name__ == '__main__':
    main()
