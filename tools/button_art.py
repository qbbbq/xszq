"""Rebuild button strips and remove the baked recommendation from the HD field."""
from pathlib import Path

from PIL import Image, ImageDraw, ImageOps

ASSETS = Path(__file__).resolve().parents[1] / 'client' / 'assets'


def buttons():
    # Rows: champagne, black silver, disabled. Columns match ui.gd's button shapes.
    shapes = [(8, 40), (16, 40), (16, 34), (12, 24), (14, 31)]
    sheet = Image.new('RGBA', (48 * len(shapes), 40 * 3))
    for row, (rim, highlight, top, middle, lower, bottom) in enumerate([
        ('#271c10', '#fffced', '#fff4d1', '#f9df9f', '#f3ce83', '#cf9954'),
        ('#09090a', '#99999c', '#5c5c60', '#404044', '#323235', '#202023'),
        ('#515151', '#515151', '#2d2d2d', '#292929', '#282828', '#222222'),
    ]):
        for col, (radius, height) in enumerate(shapes):
            w, h, r = 48 * 4, height * 4, radius * 4
            tile = Image.new('RGBA', (w, h))
            pen = ImageDraw.Draw(tile)
            pen.rounded_rectangle((0, 0, w-1, h-1), r, rim)
            pen.rounded_rectangle((4, 4, w-5, h-5), r-4, highlight)
            fill = Image.new('RGB', tile.size)
            for y0, y1, start, end in [(0, h//2, top, middle), (h//2, h, lower, bottom)]:
                ramp = Image.linear_gradient('L').resize((w, y1-y0))
                fill.paste(ImageOps.colorize(ramp, start, end), (0, y0))
            mask = Image.new('L', tile.size)
            ImageDraw.Draw(mask).rounded_rectangle((5, 9, w-6, h-8), r-6, 255)
            tile.paste(fill, mask=mask)
            sheet.paste(tile.resize((48, height), Image.Resampling.BOX), (col * 48, row * 40))
    return sheet


def clean_recommendation(field):
    # Sample outside the old button so reruns on the shipped HD asset are identical.
    if field.size != (1518, 1130):
        raise ValueError('Expected 2x lineup art')
    for y in range(733, 784):
        edge = 1033 + (y-733)//9
        field.paste(field.getpixel((879, y)), (880, y, edge, y+1))
        field.paste(field.getpixel((1062, y)), (edge, y, 1062, y+1))
        if y <= 764:
            field.paste(field.getpixel((879, 762)), (edge-4, y, edge, y+1))


if __name__ == '__main__':
    buttons().save(ASSETS / 'button_styles.png')
    path = ASSETS / 'lineup_hd.png'
    with Image.open(path) as source:
        field = source.copy()
    clean_recommendation(field)
    field.save(path)
