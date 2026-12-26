"""Draw the wreath ceremony sheet. Run from the repo with python -B tools/wreath_players.py.

Rows follow Sea Breeze LOOKS. Columns 0..11 bow to the right; reverse for recovery.
Column 12 is a front-facing portrait, not part of the animation. All boxes are local.
"""

from math import atan2, cos, radians, sin

from PIL import Image, ImageDraw

from seabreeze_art import ASSETS, HAIR, INK, KITS, LOOKS, SKIN, Brush, add, mix, pixel, rnd


CELL = 64, 56
PIVOT = 28, 51
PORTRAIT = 8, 4, 56, 52  # Pillow box, exclusive right and bottom
OUTPUT = ASSETS / 'wreath_players.png'

# Pixel-locked keys relative to the soles. The hips counterbalance the reach;
# the head leads the bow, and the flower stops advancing before it settles.
#   hip         shoulder   face        tilt  elbow      near palm   bloom       knee shift
BOW = (
    ((-1, -12), (0, -20), (1, -26),   0, (-3, -13), (5, -13),  (13, -19), 0),
    ((-1, -12), (0, -20), (2, -26),   7, (-3, -13), (6, -13),  (14, -19), 0),
    ((-1, -12), (1, -20), (3, -26),  14, (-2, -13), (7, -13),  (15, -19), 0),
    ((-1, -12), (2, -20), (5, -25),  22, (0, -13),  (9, -13),  (17, -19), 0),
    ((-2, -12), (3, -19), (7, -24),  30, (1, -12),  (11, -12), (19, -18), 1),
    ((-2, -12), (4, -19), (9, -23),  38, (3, -12),  (12, -11), (21, -17), 1),
    ((-2, -11), (5, -18), (11, -21), 48, (4, -11),  (14, -10), (23, -15), 1),
    ((-3, -11), (5, -17), (12, -19), 58, (5, -10),  (15, -9),  (24, -13), 1),
    ((-3, -11), (5, -16), (12, -17), 68, (6, -9),   (16, -7),  (25, -11), 2),
    ((-4, -10), (5, -15), (12, -15), 77, (7, -8),   (16, -6),  (25, -9),  2),
    ((-4, -10), (5, -14), (12, -13), 84, (7, -7),   (16, -5),  (25, -8),  2),
    ((-4, -10), (5, -13), (12, -12), 90, (7, -6),   (16, -4),  (25, -7),  2),
)

BLACK, WOOL, FOLD, EDGE = '#0b0e19', '#222636', '#363d51', '#616c83'
WHITE, SILVER = '#ffffff', '#c3d3e2'


def axes(center, angle):
    c, s = cos(angle), sin(angle)

    def at(x, y):
        return pixel(add(center, c * x - s * y, s * x + c * y))

    return at


def head(b, i, center, tilt):
    # Rotate feature anchors, not the finished sprite: keep eyelids, the ear
    # and hair highlights one continuous stroke even at intermediate angles.
    p = axes(center, radians(tilt))
    style, tone = LOOKS[i]
    h, s = HAIR[style], SKIN[tone]
    b.egg(*center, 6, 6.1, INK)
    b.egg(*center, 5, 5, s[0])
    b.egg(*p(1, 0), 4, 4, s[1])
    b.egg(*p(2, 0), 2.6, 2.5, s[2])
    b.line(p(4, 1), p(5, 1), s[1])
    b.box(*p(4, -2), 1, 1, h[0])
    b.line(p(1, -1), p(3, -1), s[0])
    start, end = p(1, 1), p(3, 1)
    if tilt < 45:
        end = start[0] + 2, end[1]
    else:
        end = end[0], start[1] + 2
    b.line(start, end, INK)
    b.line(p(2, 3), p(3, 3), '#542635')

    b.line(p(-3, -2), p(3, -3), h[0], 3)
    b.line(p(-4, -2), p(-4, 1), h[0], 3)
    b.line(p(-3, -3), p(2, -4), h[1], 3)
    b.line(p(-2, -5), p(2, -5), h[2])
    b.line(p(-4, -3), p(-2, -3), h[2])
    if style in (1, 3):
        b.line(p(-5, -4), p(-3, -3), INK, 3)
        b.line(p(-5, -4), p(-3, -4), h[2])
        b.line(p(2, -6), p(2, -4), INK, 3)
        b.line(p(-1, -5), p(1, -5), h[1], 3)
        b.line(p(2, -6), p(2, -5), h[2], 2)
    elif style == 2:
        b.line(p(-1, -3), p(1, -3), h[2], 2)
    elif style == 4:
        b.line(p(-5, 0), p(-5, 3), INK, 4)
        b.line(p(-5, 0), p(-5, 3), h[0], 3)
        b.line(p(-5, -3), p(4, -3), '#ffb641')
    b.line(p(-3, 0), p(-2, 0), s[1], 2)
    b.box(*p(-2, 1), 1, 1, s[0])


PETALS = (
    '    xxx    ',
    ' xx xwx xx ',
    ' xwwswswwx ',
    ' xwswwswwx ',
    'xwwwwgwwwwx',
    'xwswgygwswx',
    'xswwwgwwwsx',
    ' xwwswswwx ',
    ' xwswwwssx ',
    ' xx xwx xx ',
    '    xxx    ',
)
PETAL_COLORS = {'x': '#3f5265', 'w': WHITE, 's': SILVER, 'g': '#edc56b', 'y': '#fff6bb'}


def offering(b, skin, palm, bloom):
    far = add(palm, 4, -1)
    for hand in (far, palm):
        b.box(*add(hand, -2, -2), 5, 5, BLACK)
        b.box(*add(hand, -1, -1), 3, 3, skin[0])
    b.line(add(palm, -1, 1), bloom, '#173534', 3)
    b.line(add(palm, -1, 1), bloom, '#77ad64')
    x, y = bloom
    for dx, dy in ((-6, 1), (-1, 5)):
        b.line((x - 3, y + 3), (x + dx, y + dy), '#234b40', 3)
        b.line((x - 3, y + 3), (x + dx, y + dy), '#80bd6f')
    for hand, light in ((far, 1), (palm, 2)):
        b.box(*add(hand, -1, 0), 3, 1, skin[light])
        b.box(*add(hand, 0, -1), 2, 2, skin[light])
        b.box(*add(hand, -1, 1), 3, 1, skin[light - 1])
    for j, row in enumerate(PETALS):
        for k, color in enumerate(row):
            if color != ' ':
                b.box(x + k - 5, y + j - 5, 1, 1, PETAL_COLORS[color])


def player(b, i, frame):
    hip, shoulder, face, tilt, elbow, palm, bloom, shift = frame
    kit = KITS[3 if i == 0 else 2 if i == 7 else i // 7]
    skin = SKIN[LOOKS[i][1]]
    for side in (1, -1):
        thigh = add(hip, 2 * side, 0)
        x = 3 if side == 1 else -4
        knee = (x + shift, -6)
        ankle = (x, -2)
        b.line(thigh, add(knee, -side, 0), BLACK, 4)
        for color, width in ((BLACK, 5), (INK if side == 1 else WOOL, 3)):
            b.line(thigh, knee, color, width)
            b.line(knee, ankle, color, width)
        b.line(add(knee, -1, 0), add(ankle, -1, -1), FOLD)
        b.box(x - 2, -2, 5, 3, BLACK)
        b.box(x + 2, -1, 2, 2, BLACK)
        b.box(x - 1, -2, 3, 1, FOLD)
        b.box(x + 1, -1, 2, 1, EDGE)

    # Far sleeve behind the jacket; white shirt, tie and notch lapels in front.
    far_elbow = add(elbow, 7, -1)
    for color, width in ((BLACK, 5), (INK, 3)):
        b.line(add(shoulder, 3, 1), far_elbow, color, width)
        b.line(far_elbow, add(palm, 3, -1), color, width)
    lean = atan2(shoulder[0] - hip[0], hip[1] - shoulder[1])
    chest, waist = axes(shoulder, lean), axes(hip, lean)
    for width, color in ((5, BLACK), (4, WOOL)):
        coat = (chest(-width, 0), chest(-2, -2), chest(width - 1, -2), chest(width, 3),
                waist(width, width - 3), waist(-width, width - 3))
        b.poly([add((b.x, b.y), *pt) for pt in coat], color)
    b.line(chest(-4, 0), waist(-4, 0), FOLD)
    b.line(chest(0, 0), chest(2, 5), FOLD, 3)
    b.line(chest(0, 1), chest(4, 1), SILVER, 2)
    b.line(chest(1, 1), chest(3, 1), WHITE, 2)
    b.line(chest(1, 2), chest(1, 4), WHITE, 2)
    b.line(chest(3, 2), chest(3, 4), SILVER)
    b.line(chest(2, 1), chest(2, 5), BLACK)
    b.line(chest(-1, 1), chest(1, 4), EDGE)
    b.box(*chest(1, 6), 1, 1, EDGE)

    joint = add(shoulder, -4 - shift, 0)
    for color, width in ((BLACK, 5), (WOOL, 3)):
        b.line(joint, elbow, color, width)
        b.line(elbow, palm, color, width)
    b.line(add(joint, -1, 0), add(elbow, -1, 0), FOLD)
    b.line(add(elbow, 0, -1), add(palm, -3, -1), FOLD)
    band = pixel(mix(joint, elbow, .3))
    for x in range(-2, 3):
        y = -rnd(x * shift / 3)
        b.box(*add(band, x, y - 1), 1, 3, kit[0])
        b.box(*add(band, x, y - 1), 1, 2, kit[1])
        if x < 0:
            b.box(*add(band, x, y - 1), 1, 1, kit[2])
    b.box(*add(palm, -3, -1), 1, 3, SILVER)
    pin = add(shoulder, -2 + min(shift, 1), 4 - shift)
    b.box(*add(pin, -1, -1), 3, 3, BLACK)
    b.box(*add(pin, -1, 0), 3, 1, WHITE)
    b.box(*add(pin, 0, -1), 1, 3, WHITE)
    b.box(*pin, 1, 1, SILVER)
    head(b, i, face, tilt)
    offering(b, skin, palm, bloom)


def portrait(i):
    """A separate 48 px bust. Zero is reserved for the transparent background."""
    image = Image.new('L', (48, 48))
    d = ImageDraw.Draw(image)
    style, tone = LOOKS[i]
    dark, mid, shine = ((31, 54, 86), (44, 98, 147), (75, 156, 221),
                        (20, 40, 73), (39, 72, 114))[style]
    shade, skin, light = ((121, 175, 214), (138, 192, 231), (76, 124, 170))[tone]

    # Shoulders, collar, tie and neck.
    d.polygon([(0, 47), (2, 41), (17, 34), (30, 34), (45, 41), (47, 47)], 23)
    d.polygon([(14, 35), (23, 48), (33, 35)], 212)
    d.rectangle((17, 30, 30, 37), shade)
    d.rectangle((20, 34, 27, 38), skin)
    d.polygon([(23, 39), (19, 47), (28, 47), (24, 39)], 20)
    d.polygon([(20, 38), (27, 38), (25, 42), (22, 42)], 42)
    for flip in (False, True):
        def points(*coords):
            return [(47 - x if flip else x, y) for x, y in coords]

        d.polygon(points((16, 33), (22, 38), (18, 42), (14, 35)), 247)
        d.polygon(points((14, 34), (20, 47), (10, 41), (13, 40), (9, 38)), 59)
        d.line(points((14, 35), (19, 46)), 88)
        d.line(points((4, 41), (8, 39)), 73)

    # Face planes and ears.
    d.rounded_rectangle((7, 17, 40, 25), 3, shade, outline=25)
    d.rectangle((8, 20, 9, 23), skin)
    d.rectangle((38, 20, 39, 23), skin)
    d.rounded_rectangle((9, 5, 38, 30), 9, 24)
    d.polygon([(10, 18), (37, 18), (36, 27), (28, 34), (19, 34), (11, 27)], 24)
    d.rounded_rectangle((11, 8, 36, 31), 8, shade)
    d.rectangle((18, 29, 29, 32), shade)
    d.rounded_rectangle((13, 10, 34, 31), 7, skin)
    d.rounded_rectangle((14, 11, 33, 26), 5, light)
    d.rectangle((18, 24, 29, 29), light)
    d.rectangle((22, 24, 24, 25), skin)
    d.line((23, 26, 25, 26), shade)
    for x in (15, 27):
        d.line([(x - 1, 18), (x + 1, 17), (x + 4, 17), (x + 5, 18)], dark)
        d.line([(x - 1, 21), (x + 1, 22), (x + 4, 22), (x + 5, 21)], 24)
        d.line((x + 1, 23, x + 4, 23), skin)
    d.line([(20, 28), (21, 29), (26, 29), (27, 28)], shade)
    d.line((21, 29, 26, 29), shade // 2)

    # The same five silhouettes as the field sprites, including the headband.
    d.polygon([(8, 18), (8, 10), (14, 4), (31, 4), (39, 10), (39, 18),
               (36, 22), (35, 15), (31, 12), (24, 14), (15, 12), (12, 16), (11, 22)], dark)
    d.polygon([(10, 13), (11, 9), (17, 5), (30, 5), (36, 9), (37, 14),
               (31, 10), (23, 12), (16, 10)], mid)
    d.rectangle((17, 6, 27, 7), shine)
    d.rectangle((28, 7, 31, 8), shine)
    d.line((20, 11, 23, 12), mid)
    d.rectangle((13, 8, 16, 9), shine)
    if style in (1, 3):
        d.polygon([(8, 14), (6, 8), (14, 9), (19, 3), (24, 5), (30, 2),
                   (32, 6), (37, 6), (34, 10), (25, 15), (19, 11), (14, 11)], dark)
        d.polygon([(9, 10), (15, 10), (19, 5), (23, 7), (29, 4),
                   (30, 8), (25, 12), (20, 9), (15, 11)], mid)
        d.line((25, 7, 29, 5), shine, 2)
        d.line((11, 10, 15, 10), shine)
    elif style == 2:
        d.polygon([(15, 10), (29, 6), (32, 9), (22, 15), (23, 12), (15, 14)], mid)
        d.polygon([(16, 10), (26, 7), (30, 7), (23, 11)], shine)
    elif style == 4:
        for x in (7, 37):
            d.rectangle((x, 11, x + 3, 27), dark)
            d.rectangle((x + 1, 15, x + 2, 24), mid)
        d.rectangle((8, 11, 39, 13), 161)
        d.rectangle((11, 11, 36, 12), 217)
    rgba = image.convert('RGBA')
    rgba.putalpha(image.point([0] + [255] * 255))
    return rgba


def draw_sheet():
    w, h = CELL
    assert len(LOOKS) == 14 and len(BOW) == 12
    sheet = Image.new('RGBA', ((len(BOW) + 1) * w, len(LOOKS) * h))
    for i in range(len(LOOKS)):
        frames = set()
        for k, frame in enumerate(BOW):
            tile = Image.new('RGBA', CELL)
            player(Brush(tile, PIVOT), i, frame)
            left, top, right, bottom = tile.getbbox()
            assert 0 < left < right < w and 0 < top and bottom == PIVOT[1] + 1, (i, k)
            assert k or 33 <= bottom - top <= 34, i
            soles = tile.crop((0, PIVOT[1], w, bottom))
            assert soles.getbbox() == (PIVOT[0] - 6, 0, PIVOT[0] + 7, 1), (i, k)
            frames.add(tile.tobytes())
            sheet.paste(tile, (k * w, i * h))
        assert len(frames) == len(BOW), i
        bust = portrait(i)
        assert all(r == g == b for _, (r, g, b, _) in bust.getcolors()), i
        x = len(BOW) * w
        sheet.paste(bust, (x + PORTRAIT[0], i * h + PORTRAIT[1], x + PORTRAIT[2], i * h + PORTRAIT[3]))
    assert not sum(sheet.getchannel('A').histogram()[1:255])
    return sheet


if __name__ == '__main__':
    sheet = draw_sheet()
    sheet.save(OUTPUT)
    print(f'{OUTPUT.name}: {sheet.width}x{sheet.height} {sheet.mode}, pivot={PIVOT}, portrait={PORTRAIT}')
