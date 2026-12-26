"""从自备的 A 版素材生成阵容底图与静态图集。运行：python tools/lineup_art.py"""
from pathlib import Path
from PIL import Image, ImageDraw, ImageFilter

ROOT = Path(__file__).resolve().parents[1]
src = Image.open(ROOT / '游戏相关信息' / '新2.jpg').convert('RGB')
if src.size != (759, 565):
    raise ValueError('需要原始的 759×565 素材')
out = ROOT / 'client' / 'assets'
base = src.copy()
atlas = Image.new('RGB', src.size)


def detach(x, y, w, h, left, right):
    rect = x, y, x+w, y+h
    atlas.paste(src.crop(rect), rect)
    # 按相邻的无卡片区域横向补齐底图，保留场线或替补席的纵向渐变。
    for row in range(y, y+h):
        a, b = src.getpixel((left, row)), src.getpixel((right, row))
        for col in range(w):
            base.putpixel((x+col, row), tuple(round(u+(v-u)*col/w) for u,v in zip(a,b)))


detach(310, 21, 84, 72, 307, 396)
detach(271, 93, 164, 69, 266, 438)
detach(313, 162, 79, 70, 310, 396)
detach(267, 232, 172, 71, 264, 442)
detach(313, 305, 80, 72, 310, 396)
detach(265, 454, 427, 96, 264, 692)
detach(148, 448, 65, 111, 141, 213)
detach(694, 524, 39, 24, 691, 736)
detach(538, 52, 197, 333, 535, 736)

# 替补席按钮随席位保留，换到场上使用无按钮的静态卡面。
for i, x in enumerate([268, 376, 484, 589]):
    tile = src.crop((x, 464, x+93, 547))
    for y in range(18):
        for col in range(76, 93):
            if (col-87)**2 + (y-5)**2 <= 14**2:
                tile.putpixel((col, y), tile.getpixel((col, 19)))
    atlas.paste(tile,((i % 2)*96, (i // 2)*86))

# 右侧面板只保留金属框、属性名和分隔线。所有数值、装备状态和文字单独绘制。
panel = src.crop((538,52,735,385))
draw = ImageDraw.Draw(panel)
for y in range(5, 75):
    color = panel.getpixel((73, y))
    draw.line((5, y, 74, y),color)
for y in [11,32,54]:
    draw.rounded_rectangle((76,y,188,y+18),9,fill='#171717',outline='#737373')
for y in range(75,196):
    shade = 48 - (y-75)//5
    draw.line((50,y,191,y),(shade,shade,shade))
for y in range(201,261):
    draw.line((5,y,191,y),panel.getpixel((189,y)))
for y in range(274,330):
    draw.line((5,y,191,y),panel.getpixel((189,y)))
for x,y in [(7,205),(64,205),(7,275),(64,275)]:
    draw.rounded_rectangle((x,y,x+53,y+54),7,fill='#171717',outline='#585858',width=2)
    draw.rounded_rectangle((x+3,y+3,x+50,y+51),6,outline='#373737')

# 图集留白：将面板、装备与人物分开，避免头像或装备状态烧录在背景里。
atlas.paste(panel,(538,52))
icons = [(545,257,599,312),(602,257,656,312),(545,327,599,382),(602,327,656,382)]
for i,rect in enumerate(icons):
    atlas.paste(src.crop(rect),(i*56,185))
later = Image.open(ROOT/'游戏相关信息'/'游戏界面4.jpg').convert('RGB')
glove = tuple(round(coord*later.width/2000) for coord in (1264,420,1349,505))
atlas.paste(later.crop(glove).resize((54,55), Image.Resampling.LANCZOS),(465,185))

# 从每张静态卡片的头肩区域提取肖像，避开卡片位置、能力值、替补叉号及下方姓名。
heads = [(548,58,610,126),(297,94,344,146),(383,94,432,146),
         (341,164,387,215),(293,234,340,285),(387,234,436,286),
         (340,309,387,360),(299,464,357,529),(407,464,465,529),
         (516,464,573,529),(620,464,678,529)]
for i, rect in enumerate(heads):
    face = src.crop(rect).resize((62,68),Image.Resampling.LANCZOS)
    mask = Image.new('L',face.size,0)
    m = ImageDraw.Draw(mask)
    m.ellipse((10,1,49,49),fill=255)
    m.polygon([(20,37),(40,37),(42,48),(61,56),(61,67),(0,67),(0,57),(18,48)],fill=255)
    if i == 0:
        mask.paste(255,(0,0,62,68))
    portrait = panel.crop((10,6,72,74))
    portrait.paste(face,(0,0),mask.filter(ImageFilter.GaussianBlur(0.75)))
    atlas.paste(portrait,((i%4)*65,240+(i//4)*69))

# 用可更新的状态文字取代原截图的截断跑马灯。
ImageDraw.Draw(base).rounded_rectangle((24,417,262,434),7,fill=(25,25,25))
base.save(out / 'lineup_field.png')
atlas.save(out / 'lineup_parts.png')
