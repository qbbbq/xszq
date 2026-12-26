"""Extract the lab, its reusable parts and the bag panel in design pixels."""

from pathlib import Path

from PIL import Image, ImageDraw, ImageOps


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / '游戏相关信息' / '游戏界面3.jpg'
ASSETS = ROOT / 'client' / 'assets'


def extend(image, box, sample, width=4):
    x, y, right, bottom = box
    strip = image.crop((sample, y, sample + width, bottom))
    image.paste(strip.resize((right - x, bottom - y)), (x, y))


def cutout(image, radius, detail=None):
    # Trace the outside only, leaving the screenshot's bevels intact.
    w, h = image.size
    mask = Image.new('L', (w * 4, h * 4))
    pen = ImageDraw.Draw(mask)
    if radius:
        pen.rounded_rectangle((0, 0, w * 4 - 1, h * 4 - 1), radius * 4, 255)
    if detail:
        detail(pen)
    alpha = mask.resize(image.size, Image.Resampling.BOX)
    result = image.convert('RGBA')
    result.putalpha(alpha)
    result.paste((0, 0, 0, 0), mask=alpha.point(lambda a: 0 if a else 255))
    return result


def panel_outline(pen):
    pen.rounded_rectangle((121 * 4, 61 * 4, 1035 * 4 - 1, 825 * 4 - 3), 46, 255)
    pen.ellipse((1008 * 4, 48 * 4, 1049 * 4 - 1, 89 * 4 - 1), 255)
    pen.polygon([(151 * 4, 62 * 4), (153 * 4, 56 * 4), (158 * 4, 62 * 4)], 255)


def panel(screen):
    image = screen.copy()
    extend(image, (666, 116, 995, 161), 1000)
    # Retain the close icon's bevel and white X, but turn its red enamel silver.
    close = image.crop((1005, 46, 1052, 92))
    silver = Image.blend(ImageOps.grayscale(close), close.getchannel('R'), 0.38)
    image.paste(silver, (1005, 46))
    extend(image, (145, 174, 620, 348), 645)
    extend(image, (280, 421, 620, 447), 650)

    # Preserve the left corner and mirror it over the scroll thumb.
    image.paste(ImageOps.mirror(image.crop((150, 453, 165, 459))), (986, 453))
    dark = image.getpixel((160, 470))
    image.paste(dark, (150, 459, 1001, 790))
    image.paste(dark, (158, 454, 993, 459))
    extend(image, (1001, 455, 1007, 505), 1008, 2)
    extend(image, (149, 790, 1005, 799), 145, 2)
    return cutout(image, 0, panel_outline)


def lock_outline(pen):
    # The original padlock is open on the right.
    pen.arc((10, 4, 65, 60), 145, 346, 255, width=11)
    pen.rounded_rectangle((5, 48, 75, 87), 6, 255)


def parts(screen):
    atlas = Image.new('RGBA', (256, 128))
    slot = screen.crop((228, 226, 314, 312))
    atlas.paste(cutout(slot, 9), (0, 40))

    # Restore the gold gradient from the blank left margin. Mirror its
    # silver rim to replace the corner hidden by the lock.
    card = screen.crop((186, 459, 262, 535))
    extend(card, (11, 10, 58, 63), 11, 2)
    extend(card, (63, 37, 68, 64), 68, 2)
    card.paste(ImageOps.mirror(card.crop((5, 37, 10, 64))), (58, 37))
    atlas.paste(cutout(card, 9), (96, 40))

    lock = screen.crop((229, 498, 249, 520))
    atlas.paste(cutout(lock, 0, lock_outline), (184, 40))
    return atlas


def bag_outline(pen):
    # Trace the pack and its hanging tag inside home navigation slot 7.
    pen.polygon([(x * 4, y * 4) for x, y in (
        (6, 19), (9, 13), (16, 14), (17, 8), (21, 5), (24, 5),
        (25, 8), (29, 8), (32, 5), (36, 9), (39, 12), (42, 26),
        (42, 29), (46, 29), (47, 32), (53, 36), (46, 53), (42, 53),
        (30, 48), (24, 52), (21, 52), (14, 48), (11, 43), (9, 27),
        (7, 26), (7, 21), (11, 21), (11, 19),
    )], 255)


def bag_panel(image, home):
    # Continue the original rim and gradients through the diamond, title and tabs.
    extend(image, (132, 56, 305, 108), 320)
    extend(image, (132, 116, 994, 161), 1000)
    icon = cutout(home.crop((755, 635, 812, 697)), 0, bag_outline)
    image.alpha_composite(icon, (125, 51))
    return image


def design_screen(path):
    with Image.open(path) as source:
        if source.size != (3168, 1440):
            raise ValueError(f'Unexpected screenshot size: {source.size}')
        return source.crop((672, 0, 2493, 1440)).resize((1150, 910), Image.Resampling.LANCZOS)


def main():
    screen = design_screen(SOURCE)
    lab = panel(screen)
    lab.save(ASSETS / 'lab_panel.png')
    parts(screen).save(ASSETS / 'lab_parts.png')
    home = design_screen(SOURCE.with_name('游戏界面1.jpg'))
    bag_panel(lab, home).save(ASSETS / 'bag_panel.png')


if __name__ == '__main__':
    main()
