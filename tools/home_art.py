"""Slice the supplied home screenshot in 1150 x 910 design coordinates."""

from pathlib import Path

from PIL import Image, ImageChops, ImageDraw, ImageFilter, ImageOps


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / '游戏相关信息' / '游戏界面1.jpg'
ASSETS = ROOT / 'client' / 'assets'
STRIPS = {'top': (0, 115), 'city': (115, 635), 'nav': (635, 722), 'bottom': (722, 910)}
NAV_EDGES = (426, 480, 540, 583, 638, 700, 755, 812, 871, 934)


def extend(image, left, right, top, bottom, sample, width=5):
    """Continue the native horizontal bevel/gradient through a label."""
    strip = image.crop((sample, top, sample + width, bottom))
    image.paste(strip.resize((right - left, bottom - top)), (left, top))


def bridge(image, box, shift=0):
    """Join the rows above and below an overlay, following the street slope."""
    x, y, right, bottom = box
    for row in range(y, bottom):
        t = (row - y + 1) / (bottom - y + 1)
        dx = round(shift * t)
        above = image.crop((x - dx, y - 2, right - dx, y - 1))
        below = image.crop((x - dx + shift, bottom + 1, right - dx + shift, bottom + 2))
        image.paste(Image.blend(above, below, t), (x, row))


def skyline(screen, x, right, bottom):
    # Clone a clean high-rise from the same skyline with a feathered edge.
    patch = screen.crop((387, 77, 387 + right - x, bottom - 2))
    mask = Image.new('L', patch.size)
    ImageDraw.Draw(mask).rectangle((5, 0, patch.width - 6, patch.height - 6), 255)
    screen.paste(patch, (x, 79), mask.filter(ImageFilter.GaussianBlur(2)))


def clean_header(screen):
    # Reconstruct the portrait corner under the old green status dot.
    extend(screen, 47, 63, 32, 38, 66)
    screen.paste(screen.crop((47, 49, 56, 50)).resize((9, 10)), (47, 38))
    screen.paste(screen.crop((43, 58, 47, 59)).resize((4, 17)), (43, 31))
    screen.paste(screen.crop((56, 50, 58, 51)).resize((2, 10)), (56, 38))
    extend(screen, 58, 64, 38, 48, 66)

    # Rebuild the progress cap from its empty opposite end.
    extend(screen, 138, 308, 30, 55, 312)
    extend(screen, 130, 295, 54, 66, 234)
    extend(screen, 130, 144, 66, 77, 308)
    screen.paste(ImageOps.mirror(screen.crop((287, 66, 301, 80))), (144, 66))
    extend(screen, 158, 196, 66, 80, 219)
    skyline(screen, 138, 274, 115)

    # Currency counters, stamina and recovery text. Preserve both plus buttons.
    for x in (350, 545, 700, 750, 955):
        extend(screen, x - 11, x + 12, 15, 20, x + 14)
    extend(screen, 451, 546, 25, 45, 442)
    extend(screen, 655, 724, 25, 45, 643)
    extend(screen, 822, 849, 24, 46, 848, 2)
    screen.paste(screen.crop((426, 20, 447, 51)), (853, 20))
    extend(screen, 874, 986, 20, 51, 438, 7)
    extend(screen, 1020, 1082, 20, 50, 1084)

    # Restore the underside of the metal lip and adjacent skyline.
    extend(screen, 1030, 1096, 61, 66, 1000)
    extend(screen, 985, 1094, 66, 80, 975)
    skyline(screen, 978, 1101, 116)

    # Keep the original thin rim on the announcement capsule.
    ImageDraw.Draw(screen).rounded_rectangle((429, 142, 619, 166), radius=11, fill=(14, 15, 17))


def clean_footer(screen):
    bridge(screen, (671, 628, 789, 636), 7)
    extend(screen, 51, 382, 674, 696, 52, 4)
    extend(screen, 50, 100, 696, 718, 116)
    screen.paste(ImageOps.mirror(screen.crop((377, 677, 399, 711))), (29, 677))

    # The update badge covers the rail's right cap. Recover the curve from
    # the left cap and the silver highlight from the gap after the gift.
    shade = Image.new('L', (150, 42))
    ImageDraw.Draw(shade).polygon([(0, 42), (73, 7), (150, 34), (150, 42)], 255)
    street = screen.crop((555, 554, 705, 596))
    screen.paste(street, (1000, 632), shade.filter(ImageFilter.GaussianBlur(6)))
    extend(screen, 998, 1098, 673, 722, 951, 14)
    screen.paste(ImageOps.mirror(screen.crop((413, 670, 429, 722))), (1098, 670))
    extend(screen, 1114, 1137, 670, 722, 399)

    # Sample the original empty panel between cards, keeping both arrow pairs.
    extend(screen, 113, 1031, 727, 891, 386, 20)
    extend(screen, 994, 1126, 722, 743, 386, 20)
    extend(screen, 1102, 1126, 722, 895, 390)
    screen.paste(ImageOps.mirror(screen.crop((0, 670, 24, 893))), (1126, 670))
    screen.paste(ImageOps.mirror(screen.crop((0, 893, 82, 910))), (1068, 893))


def main():
    with Image.open(SOURCE) as source:
        if source.size != (3168, 1440):
            raise ValueError(f'Unexpected screenshot size: {source.size}')
        screen = source.crop((672, 0, 2493, 1440)).resize((1150, 910), Image.Resampling.LANCZOS)
    clean_header(screen)
    clean_footer(screen)

    for name, (y, bottom) in STRIPS.items():
        screen.crop((0, y, 1150, bottom)).save(ASSETS / f'home_{name}.png')
    for i, (x, right) in enumerate(zip(NAV_EDGES, NAV_EDGES[1:]), 1):
        screen.crop((x, 635, right, 697)).save(ASSETS / f'home_nav_{i:02}.png')

    composite = Image.new('RGB', screen.size)
    for name, (y, bottom) in STRIPS.items():
        with Image.open(ASSETS / f'home_{name}.png') as part:
            composite.paste(part, (0, y, 1150, bottom))
    assert ImageChops.difference(composite, screen).getbbox() is None
    composite.save(ASSETS / 'home_preview.png')


if __name__ == '__main__':
    main()
