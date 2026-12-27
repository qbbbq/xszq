"""Generate an extra bank of six 12-cell motions using the existing team kits."""
from PIL import Image
from seabreeze_art import (ASSETS, LOOKS, KEEPERS, CELL, PIVOT, Brush, Pose,
                           add, check_pose, keys, player, pose)

BANK = ('burst', 'feint', 'shield', 'slide', 'rise', 'plant')


def style(name, k, keeper):
    def base(action, frame):
        return pose(action, frame, keeper)

    ready = base('guard', 0)
    tuck = Pose((0, -7), (4, -13), (6, -19),
                ((-4, -5, -7, -1), (5, -6, 3, -1)), ((4, 2, 7, -1), (-5, 2, -9, 3)))
    if name == 'burst':
        drive = Pose((0, -10), (6, -15), (9, -20),
                     ((-5, -6, -10, -3), (7, -9, 5, -3)), ((-6, 1, -10, 0), (4, 3, 7, -2)))
        return keys(k, (0, base('carry', 0)), (2, tuck), (4, drive),
                    (6, base('chase', 6)), (9, base('chase', 9)), (11, base('carry', 11)))
    if name == 'feint':
        fake = Pose((0, -9), (-4, -15), (-3, -21),
                    ((-4, -5, -6, -1), (6, -6, 8, -4)), ((5, 1, 10, 2), (-4, 3, -7, 2)), -1)
        cross = Pose((0, -8), (3, -14), (6, -19),
                     ((3, -5, 7, -1), (-3, -5, -6, -2)), ((5, 3, 8, 5), (-5, 2, -10, 1)), 1)
        return keys(k, (0, ready), (3, fake), (5, cross), (7, tuck), (11, base('carry', 11)))
    if name == 'shield':
        brace = Pose((0, -8), (-3, -15), (-1, -21),
                     ((-5, -5, -8, -1), (5, -5, 7, -1)), ((5, 3, 7, 1), (-6, 1, -11, 0)), -1)
        return keys(k, (0, ready), (3, brace), (5, brace), (8, tuck), (11, base('carry', 11)))
    if name == 'slide':
        contact = Pose((0, -4), (-6, -8), (-7, -14),
                       ((-4, -3, -8, -1), (6, -3, 10, -1)), ((4, 2, 8, 1), (-4, 4, -7, 7)))
        if k < 4:
            return base('jab', k)
        assert contact.toe() == (13, -1)
        return keys(k, (4, contact), (6, contact), (9, tuck), (11, ready))
    if name == 'rise':
        sit = Pose((0, -4), (-2, -10), (-2, -17),
                   ((4, -4, 9, -1), (5, -8, 5, -1)), ((4, 2, 7, 1), (-5, 4, -7, 9)))
        return keys(k, (0, base('down', 0)), (4, sit), (8, tuck), (11, ready))
    assert name == 'plant'
    plant = Pose((0, -7), (-4, -13), (-3, -19),
                 ((-2, -5, -5, -1), (6, -4, 10, -1)), ((6, 0, 10, -1), (-5, 2, -9, 0)))
    return keys(k, (0, base('run', 5)), (4, plant), (6, plant), (9, tuck), (11, ready))


def draw():
    w, h = CELL
    sheet = Image.new('RGB', (36*w, 28*h))
    pad = 12
    for a, name in enumerate(BANK):
        for i in range(len(LOOKS)):
            for k in range(12):
                body = style(name, k, i in KEEPERS)
                check_pose(body, (name, i, k))
                tile = Image.new('RGB', (w + 2*pad, h + 2*pad))
                player(Brush(tile, add(PIVOT, pad, pad)), i, body, name, k)
                l, t, r, b = tile.getbbox()
                assert min(l, t) >= pad and r <= w+pad and b <= h+pad, (name, i, k, tile.getbbox())
                sheet.paste(tile.crop((pad, pad, w+pad, h+pad)), ((a%3*12+k)*w, (a//3*14+i)*h))
    sheet.putalpha(sheet.convert('L').point([0]+[255]*255))
    return sheet


if __name__ == '__main__':
    draw().save(ASSETS / 'duel_styles.png')