"""Build the field sprites for the wreath skill: python -B tools/wreath_aftermath.py."""

from math import cos, pi, sin

from PIL import Image

from seabreeze_art import (ASSETS, HAIR, ICE, INK, KEEPERS, LOOKS, SKIN, Brush,
                           Pose, add, keys, mix, pixel, player, ready, rnd)


OUTPUT = ASSETS / 'wreath_aftermath.png'
BLACK, COAT, FOLD, EDGE = '#090b19', '#1b1d31', '#34384d', '#606883'
BRONZE, OCHRE, GOLD, LIGHT = '#7e411f', '#cc812d', '#f7c559', '#fff4ab'
PEARL, SILVER = '#fff8e6', '#a4b4cf'


def hurt_head(b, i, center, turn, angle):
    """Roll from a grimace towards camera through profile to the nape."""
    hair, skin = LOOKS[i]
    h, s = HAIR[hair], SKIN[skin]
    face = Image.new('RGB', (17, 17))
    a = Brush(face, (8, 8))
    a.egg(0, 0, 6, 6, INK)
    a.box(-4, -3, 9, 8, h[0])
    a.box(-5, -3, 11, 6, h[1])
    a.box(-4, 2, 8, 2, h[0])
    x = max(0, rnd(1 + turn * .65))
    if x < 6:
        left = max(-4, x - 4)
        a.box(left, -2, 5 - left, 7, s[0])
        a.box(left + 1, -2, 4 - left, 6, s[1])
        a.box(left + 2, -1, 3 - left, 4, s[2])
        a.box(left - 1, 0, 2, 2, s[1])
        for d in (-1, 1):
            eye = x + 2 * d
            if -3 <= eye <= 3:
                a.line((eye + d, -1), (eye - d, 0), INK)
                a.line((eye + d, 1), (eye - d, 0), INK)
                a.box(eye, 2, 1, 1, '#85dafa')
        if x <= 3:
            a.box(x - 1, 2, 3, 3, '#562038')
            a.box(x - 1, 2, 3, 1, ICE)
            a.box(x, 4, 2, 1, '#ff8173')
    a.box(-4, -4, 9, 2, h[0])
    a.box(-4, -4, 8, 1, h[1])
    a.box(-3, -5, 6, 1, h[2])
    a.box(-4, -3, 2, 1, h[2])
    if hair in (1, 3):
        a.box(-6, -5, 4, 3, INK)
        a.box(1, -7, 3, 4, INK)
        a.box(-2, -6, 4, 3, h[1])
        a.box(2, -6, 2, 2, h[2])
        a.box(-5, -4, 3, 1, h[2])
    elif hair == 2:
        a.box(-1, -4, 3, 2, h[2])
    elif hair == 4:
        a.box(-6, -1, 3, 6, h[0])
        a.box(-5, -3, 10, 1, '#ffb641')
    face = face.rotate(angle)
    for y in range(17):
        for x in range(17):
            color = face.getpixel((x, y))
            if color != (0, 0, 0):
                b.box(*add(center, x - 8, y - 8), 1, 1, color)


FLAT = Pose((1, -4), (-6, -5), (-12, -6), ((7, -5, 13, -4), (7, -3, 12, -2)),
            ((3, -4, 8, -3), (3, 3, 8, 2)))
TUCK = Pose((1, -4), (-5, -7), (-9, -12), ((3, -11, 8, -17), (6, -10, 12, -8)),
            ((2, -5, 7, -6), (3, -1, 9, -3)))
FRONT = Pose((0, -4), (-6, -5), (-11, -6), ((6, -6, 12, -3), (4, -1, 10, 1)),
             ((4, -2, 10, -1), (3, 4, 9, 3)))
BACK = Pose((1, -4), (-6, -5), (-12, -6), ((4, -10, 11, -11), (6, -6, 12, -3)),
            ((3, -6, 8, -5), (2, 3, 7, 3)))
SIT = Pose((0, -4), (-4, -10), (-3, -16), ((6, -5, 11, -1), (5, -9, 8, -1)),
           ((3, 3, 8, 1), (-4, 5, -6, 9)))
CROUCH = Pose((-2, -6), (3, -11), (6, -16), ((-5, -3, -8, -1), (5, -6, 5, -1)),
              ((4, 3, 9, 3), (-4, 4, -6, 10)))


def victim(b, i, k):
    if k <= 16:
        p = keys(k, (0, FRONT), (4, TUCK), (8, FLAT), (12, TUCK), (16, BACK))
        angle = 90 + 5.5 * (p.face[1] + 6) + (k - 8) * 2
        turn = k - 8
    else:
        p = keys(k, (16, FLAT), (20, SIT), (23, CROUCH), (27, ready(0, i in KEEPERS)))
        angle, turn = max(0, 90 - (k - 16) * 18), 0
    player(b, i, p, 'down' if k < 24 else 'wait', 0)
    if k < 22:
        hurt_head(b, i, pixel(p.face), turn, angle)
    if 14 <= k <= 16 and i == 6:
        for y, row in enumerate(('111', '100', '111', '101', '111')):
            for x, v in enumerate(row):
                if v == '1':
                    b.box(-4 + y, -4 - x, 1, 1, PEARL)


def bearer(b, k):
    # Rows share a hand socket at x=9. The 25 reach poses are indexed by
    # glove height, so both grips stay attached to the same moving prop.
    walk = k < 12 or k >= 37
    step = k if k < 12 else k - 37
    bob = (0, 1, 1, 0, -1, -1)[step % 6] if k < 12 else 0
    height = 16 - bob if k < 12 else 6 if walk else k - 6
    bend = max(0, 16 - height) / 10
    reach = max(0, height - 22) / 8
    hip = pixel((-2 * bend, -12 + 6 * bend + bob - reach))
    neck = pixel((1 + 2 * bend, -21 + 9 * bend + bob - 2 * reach))
    glove = (9, -height)
    for d in (1, -1):
        stride = d * sin(step * pi / 6) if walk else 0
        raise_foot = max(0, d * cos(step * pi / 6)) if walk else 0
        ankle = pixel((4 * d + 3 * stride, -1 - 2 * stride - 4 * raise_foot))
        knee = pixel((3 * d + 2 + 4 * bend + 3 * stride, -6 + 2 * bend - 3 * raise_foot))
        for width, color in ((6, BLACK), (4, COAT if d == 1 else FOLD)):
            b.line(add(hip, 2 * d, 0), knee, color, width)
            b.line(knee, add(ankle, 0, -2), color, width - 1)
        b.line(add(knee, -1, 0), add(ankle, -1, -1), COAT)
        b.box(*add(ankle, -2, -1), 6, 3, BLACK)
        b.box(*add(ankle, -1, -1), 3, 1, FOLD)
        b.box(*add(ankle, 2, 0), 2, 1, EDGE)

    b.line(add(neck, 4, 1), add(glove, 0, -1), BLACK, 5)
    for w, color in ((9, BLACK), (7, COAT)):
        b.line(add(neck, 0, 2), add(hip, 0, -1), color, w)
    b.line(add(neck, -3, 1), add(hip, -3, 1), FOLD)
    b.line(neck, add(neck, 2, 4), ICE, 3)
    b.line(add(neck, 2, 0), add(neck, 2, 5), BLACK)
    b.line(add(neck, -2, 0), add(neck, 1, 5), EDGE)
    b.box(*add(hip, 1, -2), 1, 1, GOLD)
    b.box(*add(neck, -3, 2), 3, 1, PEARL)
    b.box(*add(neck, -2, 1), 1, 3, PEARL)

    # Square shades, a glint on each lens and a satin-banded black hat.
    x, y = add(neck, rnd(2 * bend), -6)
    b.egg(x, y, 6, 6, BLACK)
    b.box(x - 3, y - 3, 8, 8, '#ae5d42')
    b.box(x - 1, y - 3, 6, 7, '#ef9961')
    b.box(x + 2, y + 1, 4, 2, '#ffd092')
    b.box(x - 4, y - 1, 11, 2, BLACK)
    b.box(x - 2, y, 4, 2, BLACK)
    b.box(x + 3, y, 3, 2, BLACK)
    b.box(x - 2, y, 2, 1, SILVER)
    b.box(x + 3, y, 1, 1, SILVER)
    b.box(x + 2, y + 3, 2, 1, '#572032')
    b.box(x - 5, y - 9, 11, 7, BLACK)
    b.box(x - 4, y - 8, 9, 4, COAT)
    b.box(x - 4, y - 8, 2, 4, FOLD)
    b.box(x - 3, y - 8, 6, 1, EDGE)
    b.box(x - 5, y - 5, 11, 2, FOLD)
    b.box(x - 4, y - 5, 2, 2, GOLD)
    b.box(x - 7, y - 3, 16, 2, BLACK)
    b.box(x - 6, y - 3, 7, 1, EDGE)

    elbow = pixel((2 + 3 * reach, neck[1] + 7 - 5 * reach))
    for color, width in ((BLACK, 5), (FOLD, 3)):
        b.line(add(neck, -4, 2), elbow, color, width)
        b.line(elbow, glove, color, width)
    b.line(add(elbow, 0, 1), add(glove, 0, 1), COAT)
    b.box(*add(glove, -3, -1), 1, 3, PEARL)
    b.box(*add(glove, -2, -2), 5, 5, BLACK)
    b.box(*add(glove, -1, -1), 4, 3, SILVER)
    b.box(*add(glove, -1, -1), 3, 2, ICE)


def trim(b, y, width):
    for dy, color in enumerate((LIGHT, GOLD, OCHRE, BRONZE)):
        b.box(-width, y + dy, 2 * width + 1, 1, color)
    for d in (-1, 1):
        b.box(d * (width - 3) - 1, y + 1, 3, 1, LIGHT)
        b.box(d * (width - 7), y, 3, 1, GOLD)


def bed(b):
    b.box(-24, -21, 49, 14, BLACK)
    b.box(-23, -20, 47, 12, GOLD)
    b.box(-22, -19, 45, 11, '#532342')
    b.box(-21, -17, 43, 8, '#983956')
    for d in (-1, 1):
        b.line((d * 21, -18), (d * 20, -11), PEARL, 2)
        b.box(d * 21 - 1, -16, 2, 3, SILVER)
    b.egg(-13, -14, 6, 3, SILVER)
    b.egg(-13, -15, 5, 2, PEARL)


def panel(b):
    b.box(-24, -11, 49, 12, BLACK)
    b.box(-23, -10, 47, 9, COAT)
    b.box(-22, -9, 45, 7, FOLD)
    b.box(-21, -8, 43, 6, BLACK)
    b.box(-24, -11, 49, 1, GOLD)
    b.box(-23, -1, 47, 1, OCHRE)
    for d in (-1, 1):
        # Stepped brass end caps, grips and mirrored acanthus inlay.
        b.line((d * 24, -6), (d * 28, -6), BLACK, 5)
        b.line((d * 24, -6), (d * 28, -6), OCHRE, 3)
        b.line((d * 24, -7), (d * 28, -7), LIGHT)
        b.box(d * 21 - 1, -10, 3, 9, BRONZE)
        b.box(d * 21, -10, 1, 8, GOLD)
        for y in (-10, -3):
            b.box(d * 21 - 2, y, 5, 2, OCHRE)
            b.box(d * 21 - 1, y, 3, 1, LIGHT)
        for y, row in enumerate(('  +.        .++ ', '   ++.   .++   +', '+  . ++.++  .+ +',
                                 ' +++   +   +  + ', '  . .++ .++     ', '   ++    .      ')):
            for x, v in enumerate(row):
                if v != ' ':
                    b.box(d * (x + 3), y - 9, 1, 1, GOLD if v == '+' else OCHRE)
    for r, color in ((5, BLACK), (4, OCHRE), (3, GOLD), (2, '#632840')):
        b.poly([(b.x + dx * r, b.y - 6 + dy * r) for dx, dy in ((0, -1), (1, 0), (0, 1), (-1, 0))], color)
    b.box(-1, -7, 2, 1, PEARL)


def lid(b, k):
    # Hinge at y=-20. First the tufted silk lining foreshortens to an
    # edge, then the lacquered exterior rotates down over the opening.
    h = rnd(19 * cos(k * pi / 24))
    y = -20 - h
    if h > 0:
        b.box(-24, y, 49, h, BLACK)
        if h >= 4:
            b.box(-23, y + 1, 47, h - 2, GOLD)
            b.box(-21, y + 2, 43, h - 3, '#b88668')
            for j in range(3, h - 2):
                v = rnd(16 * (j - 3) / h)
                for x in range(-20, 21):
                    seam = (x + v) % 8 == 0 or (x - v) % 8 == 0
                    stud = x % 4 == 0 and (x + v) % 8 == 0
                    color = OCHRE if stud else '#dfb892' if seam else '#fff1ca' if j > 3 else PEARL
                    b.box(x, y + j, 1, 1, color)
            b.box(-22, y + 1, 45, 1, LIGHT)
    else:
        b.box(-24, -21, 49, -h + 2, BLACK)
        if h < -2:
            b.box(-22, -22, 45, -h, FOLD)
            b.box(-21, -22, 43, -h, COAT)
            b.box(-19, -21, 39, -h - 1, BLACK)
            b.box(-18, -21, 37, 1, OCHRE)
            # Faceted lid, gold laurel sprays and a single ivory rosette.
            if h <= -5:
                for d in (-1, 1):
                    b.line((d * 19, -21), (d * 23, -17), GOLD)
                    b.line((d * 4, -18), (d * 15, -19), OCHRE)
                    for x in (6, 10, 14):
                        b.line((d * x, -18), (d * (x + 2), -20), GOLD)
                        b.line((d * x, -18), (d * (x + 2), -17), LIGHT)
                    b.egg(d * 2, -19, 1, 1, PEARL)
                    b.egg(0, -19 + d * 2, 1, 1, PEARL)
                b.egg(0, -19, 1, 1, GOLD)
                b.box(0, -19, 1, 1, BRONZE)
    b.box(-25, y - 4, 51, 5, BLACK)
    trim(b, y - 3, 24)
    b.box(-23, y - 2, 47, 1, COAT)
    for x in (-16, 16):
        b.box(x - 1, y - 3, 3, 4, OCHRE)
        b.box(x, y - 3, 1, 3, LIGHT)


def draw_sheet():
    sheet = Image.new('RGBA', (28 * 48, 560 + 3 * 48))

    def paint(at, size, pivot, draw, *args):
        tile = Image.new('RGB', size)
        draw(Brush(tile, pivot), *args)
        l, t, r, bottom = tile.getbbox()
        assert 0 < l < r < size[0] and 0 < t < bottom < size[1], (draw.__name__, args, tile.getbbox())
        tile.putalpha(tile.convert('L').point([0] + [255] * 255))
        sheet.paste(tile, at)

    for i in range(len(LOOKS)):
        for k in range(28):
            paint((48 * k, 40 * i), (48, 40), (24, 34), victim, i, k)
    for k in range(49):
        paint((48 * (k % 28), 560 + 48 * (k // 28)), (48, 48), (24, 41), bearer, k)
    paint((0, 656), (64, 48), (32, 45), bed)
    paint((64, 656), (64, 48), (32, 45), panel)
    for k in range(17):
        paint((64 * (k + 2), 656), (64, 48), (32, 45), lid, k)
    return sheet


if __name__ == '__main__':
    atlas = draw_sheet()
    atlas.save(OUTPUT)
    print(f'{OUTPUT.name}: {atlas.width}x{atlas.height} {atlas.mode}')
