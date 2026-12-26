"""Usage: python tools/item_icons.py path/to/backpack.jpeg"""

import sys
from pathlib import Path

from PIL import Image, ImageDraw, ImageFilter, ImageOps


OUTPUT = Path(__file__).resolve().parents[1] / 'client/assets/items'
ORIGINS = {
    101: (971, 258), 103: (786, 258), 104: (1156, 258),
    105: (1341, 258), 106: (1526, 258), 107: (1711, 258),
    108: (786, 418), 109: (971, 418),
}


def repair(icon, item, bevel):
    # Borrow the opposite bevel, then redraw only the obscured artwork.
    original = ImageOps.flip(icon)
    patch = original.copy()
    draw = ImageDraw.Draw(patch)
    if item == 101:
        outline = [(60, 82), (63, 71), (92, 70), (93, 96), (60, 96)]
        draw.polygon([(55, 66), (79, 66), (64, 83), (55, 76)], '#875339')
        draw.polygon([(55, 66), (76, 66), (64, 80), (55, 73)], '#fffbef')
        draw.line((55, 73, 63, 80), '#5268a5', 3)
        draw.line((57, 87, 67, 83), '#9e3820', 3)
    elif item == 103:
        outline = [(74, 72), (93, 70), (93, 96), (74, 96)]
        draw.polygon([(69, 65), (86, 65), (85, 81), (81, 87), (69, 87)], '#24202a')
        draw.line((77, 67, 82, 82), '#3a3038', 3)
    elif item == 104:
        outline = [(76, 72), (94, 70), (94, 96), (76, 96)]
        for i, color in enumerate(('#e56236', '#ffe758', '#75db48', '#3ba7e7', '#423987', '#ffb850')):
            draw.line((73, 60+i*5, 87, 75+i*5), color, 6)
        patch.paste(original.crop((86, 68, 96, 97)), (86, 68))
    elif item == 105:
        outline = [(62, 71), (94, 70), (94, 96), (64, 96)]
        draw.rounded_rectangle((66, 62, 82, 80), 3, '#93854d', '#302e28', 2)
        draw.line((69, 73, 79, 73), '#d2bc71', 2)
        draw.line((74, 72, 74, 76), '#332a28', 2)
    elif item == 106:
        outline = [(62, 75), (70, 71), (94, 70), (94, 96), (62, 96)]
        draw.polygon([(57, 68), (77, 68), (82, 84), (57, 74)], '#674429')
        draw.polygon([(57, 65), (76, 65), (80, 81), (57, 72)], '#fffdeb')
        draw.polygon([(61, 66), (74, 66), (78, 79)], '#2735ba')
    elif item == 109:
        outline = [(62, 80), (64, 72), (93, 70), (93, 96), (61, 96)]
        draw.ellipse((58, 66, 78, 86), '#ffda73')
        draw.ellipse((60, 68, 73, 85), '#fbe876', '#602236', 5)
        draw.arc((60, 68, 73, 85), 180, 360, '#2b2432', 5)
    else:
        return

    # The lower silver lip is brighter than the top edge.
    lip = Image.new('L', icon.size)
    ImageDraw.Draw(lip).polygon([(50, 87), (79, 87), (90, 81), (96, 96), (50, 96)], 255)
    patch.paste(ImageOps.mirror(icon) if item == 105 else bevel,
                mask=lip.filter(ImageFilter.GaussianBlur(1)))
    mask = Image.new('L', icon.size)
    ImageDraw.Draw(mask).polygon(outline, 255)
    icon.paste(patch.filter(ImageFilter.GaussianBlur(1.25)), mask=mask.filter(ImageFilter.GaussianBlur(1.2)))


def supreme(icon):
    glow = Image.new('L', icon.size)
    ImageDraw.Draw(glow).rounded_rectangle((14, 14, 90, 90), 11, outline=255, width=9)
    result = Image.composite(Image.new('RGB', icon.size, '#ffb500'), icon,
                             glow.filter(ImageFilter.GaussianBlur(5)))
    stars = Image.new('L', icon.size)
    draw = ImageDraw.Draw(stars)
    draw.rounded_rectangle((14, 14, 90, 90), 11, outline=245, width=2)
    for x, y, r in [(25, 28, 12), (79, 21, 7), (83, 76, 10), (28, 83, 6)]:
        draw.polygon([(x-r, y), (x-2, y-2), (x, y-r), (x+2, y-2),
                      (x+r, y), (x+2, y+2), (x, y+r), (x-2, y+2)], 255)
    return Image.composite(Image.new('RGB', icon.size, '#ffffcd'), result,
                           stars.filter(ImageFilter.GaussianBlur(0.6)))


def generate(source):
    if source.size != (2653, 1225):
        raise ValueError('Expected the original 2653x1225 backpack screenshot')
    alpha = Image.new('L', (420, 420))
    ImageDraw.Draw(alpha).rounded_rectangle((0, 0, 419, 419), 52, fill=255)
    alpha = alpha.resize((105, 105), Image.Resampling.LANCZOS)
    OUTPUT.mkdir(exist_ok=True)
    bevel = ImageOps.mirror(source.crop((971, 258, 1076, 363)).convert('RGB'))
    for item, (x, y) in ORIGINS.items():
        icon = source.crop((x, y, x + 105, y + 105)).convert('RGB')
        repair(icon, item, bevel)
        if item == 101:
            gold = supreme(icon)
            gold.putalpha(alpha)
            gold.save(OUTPUT / '102.png')
        icon.putalpha(alpha)
        icon.save(OUTPUT / f'{item}.png')


if __name__ == '__main__':
    with Image.open(sys.argv[1]) as screenshot:
        generate(screenshot)
