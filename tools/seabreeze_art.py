"""Rebuild Sea Breeze Park and its 12-frame player atlas with Pillow.

Run without arguments to draw and validate, or with --check to test the PNGs.
Draw field, players, then net at the same field origin. Sprite offsets are
relative to the ground pivot, facing right, with positive y pointing down.
"""

import argparse
from dataclasses import dataclass
from math import cos, dist, floor, pi, sin, sqrt, tau
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont


ASSETS = Path(__file__).resolve().parents[1] / 'client' / 'assets'
FIELD = (1280, 680)
GOAL = (245, 355)
HEIGHT = 44
CELL = (52, 50)
PIVOT = (25, 44)
FRAMES = 12
HIT = 4
ACTIONS = (
    'wait', 'jog', 'run', 'start', 'brake', 'turn', 'contain', 'screen',
    'cut', 'cover', 'chase', 'guard', 'carry', 'receive', 'kick', 'jab',
    'pick', 'miss', 'late', 'stumble', 'down', 'locked', 'save', 'block',
    # Celebration and passing banks share the last strip (4 + 2).
    'slide_goal', 'huddle_goal', 'punch_goal', 'arms_goal', 'pass_kick', 'pass_trap',
)
KEEPERS = (0, 7)
LOOKS = (
    (3, 0), (0, 0), (2, 1), (1, 1), (0, 2), (3, 0), (4, 1),
    (2, 1), (1, 0), (0, 2), (3, 1), (4, 0), (0, 1), (3, 2),
)
# Six actions per bank keeps both dimensions below 4096 for compatibility GPUs.
BANK = 6
SHEET = (BANK * FRAMES * CELL[0], len(ACTIONS) // BANK * len(LOOKS) * CELL[1])


def cell_origin(i, a, k):
    return (a % BANK * FRAMES + k) * CELL[0], (a // BANK * len(LOOKS) + i) * CELL[1]


INK = '#131728'
ICE = '#edfaff'
GOLD = '#ffdb77'
CHALK = '#daf8ce'
KITS = (
    ('#ae2838', '#ed453b', '#ff9251', '#f9efce', '#f04934'),
    ('#213485', '#3a6fe2', '#62caf4', '#162b52', '#dfebff'),
    ('#b77924', '#ffa82b', '#ffe773', '#352952', '#39486b'),
    ('#63376c', '#cc488d', '#ff9fc1', '#3c2859', '#342653'),
)
HAIR = (
    ('#282037', '#433044', '#775056'), ('#552a26', '#9f4629', '#e07a3e'),
    ('#493324', '#ce8735', '#ffe27b'), ('#111a2a', '#262844', '#535789'),
    ('#3a2736', '#60435a', '#ab6f72'),
)
SKIN = (
    ('#91482e', '#d77c50', '#ffbe85'), ('#a7583d', '#ee9564', '#ffda93'),
    ('#562d37', '#995035', '#db8456'),
)

# Outermost toe pixel, not the ball center. Miss/late/stumble are reach limits.
TOES = {
    'receive': (13, -2), 'kick': (12, -4), 'jab': (13, -3), 'pick': (13, -1),
    'pass_kick': (12, -4), 'pass_trap': (13, -2),
    'miss': (14, -2), 'late': (11, -3), 'stumble': (10, -3), 'block': (14, -1),
}
PALMS = {'save': ((18, -19), (18, -11)), 'block': ((10, -15), (-8, -10))}


def project(x, y, h=0):
    return 640 + (x - 500) * 1.08 * (.884 + y / 600 * .2), 112 + y / 600 * 440 - h


def rnd(x):
    return floor(x + .5)


def add(p, x, y):
    return p[0] + x, p[1] + y


def pixel(p):
    return rnd(p[0]), rnd(p[1])


@dataclass(frozen=True)
class Pose:
    hip: tuple
    shoulder: tuple
    face: tuple
    legs: tuple  # far then near; each is knee x,y and boot x,y
    arms: tuple  # elbow x,y and palm x,y, relative to shoulder
    twist: float = 0

    def boots(self):
        return tuple(pixel(leg[2:]) for leg in self.legs)

    def soles(self):
        return tuple(add(boot, 0, 1) for boot in self.boots())

    def toe(self):
        return add(max(self.boots()), 3, 0)

    def palms(self):
        return tuple(pixel(add(self.shoulder, *arm[2:])) for arm in self.arms)


def check_pose(p, label):
    assert 4 <= dist(p.hip, p.shoulder) <= 10, (label, 'torso', p)
    assert 4 <= dist(p.shoulder, p.face) <= 8, (label, 'neck', p)
    for side, leg in zip((-1, 1), p.legs):
        knee = leg[:2]
        assert dist(add(p.hip, side, 0), knee) <= 9, (label, 'thigh', p)
        assert dist(knee, leg[2:]) <= 9, (label, 'shin', p)
    for side, arm in zip((1, -1), p.arms):
        assert dist((side * (1 + p.twist), 1), arm[:2]) <= 10, (label, 'arm', p)
        assert dist(arm[:2], arm[2:]) <= 9, (label, 'forearm', p)


def check_field(field, net):
    assert field.size == net.size == (1280, 680)
    assert field.mode == 'RGB' and net.mode == 'RGBA'
    assert pixel(project(0, 0)) == (163, 112) and pixel(project(1000, 600)) == (1225, 552)
    for point in ((500, 300), (500, 0), (500, 600), (250, 0), (750, 600)):
        assert field.getpixel(pixel(project(*point))) == (218, 248, 206), point
    lawn = field.crop((200, 120, 1080, 545))
    colors = lawn.getcolors(lawn.width * lawn.height)
    greens = sum(n for n, (r, g, b) in colors if g > r + 40 and g > b)
    assert greens > .93 * lawn.width * lawn.height, greens
    assert len(colors) > 300
    assert field.getpixel((590, 130))[1] > field.getpixel((590, 534))[1]
    assert net.crop((170, 0, 1110, 680)).getbbox() is None
    assert not net.crop((0, 0, 1280, 245)).getbbox()
    assert not net.crop((0, 376, 1280, 680)).getbbox()
    for x in (0, 1000):
        for y in (245, 355):
            top = pixel(project(x, y, 44))
            assert net.getpixel(top)[3] == 255
        assert field.getpixel(pixel(project(x, 245))) == (232, 255, 239)
        assert net.getpixel(pixel(project(x, 355))) == (232, 255, 239, 255)
        assert net.getpixel(pixel(project(x, 300)))[3] == 0


def check_sheet(sheet):
    assert sheet.mode == 'RGBA' and sheet.size == SHEET and max(SHEET) <= 4096
    assert not sum(sheet.getchannel('A').histogram()[1:255])
    sizes, areas = [], []
    for i in range(14):
        keeper = i in KEEPERS
        openings, impacts, cycles = set(), set(), set()
        for a, action in enumerate(ACTIONS):
            frames, poses = [], []
            for k in range(FRAMES):
                label = i, action, k
                p = pose(action, k, keeper)
                check_pose(p, label)
                poses.append(p)
                x, y = cell_origin(i, a, k)
                tile = sheet.crop((x, y, x + 52, y + 50))
                alpha = tile.getchannel('A')
                bounds = alpha.getbbox()
                assert bounds, label
                l, t, r, b = bounds
                assert 0 < l < r < 52 and 0 < t < b < 50, (label, bounds)
                area = alpha.histogram()[255]
                assert 175 <= area <= 510, (label, area)
                sizes.append((r - l, b - t))
                areas.append(area)
                frames.append(tile.tobytes())
                for foot in p.soles():
                    assert alpha.getpixel(add(PIVOT, *foot)), (label, foot)
                    if foot[1] == 0 and action not in ('save', 'down'):
                        assert not alpha.getpixel(add(PIVOT, foot[0], 1)), (label, 'below sole', foot)
                if k == HIT:
                    if action in TOES:
                        toe = p.toe()
                        assert toe == TOES[action] and alpha.getpixel(add(PIVOT, *toe)), label
                    if keeper and action in PALMS:
                        assert p.palms() == PALMS[action], label
                        for hand in p.palms():
                            assert tile.getpixel(add(PIVOT, *hand)) == (237, 250, 255, 255), label
                    if action == 'save':
                        assert r - l >= 33 and b < PIVOT[1] - 3, (label, bounds)
                    if action == 'down':
                        assert r - l > b - t and b - t <= 17, (label, bounds)
            assert len(set(poses)) == len(set(frames)) == FRAMES, (i, action)
            if action in ('jog', 'run', 'contain', 'screen', 'cover', 'chase', 'carry'):
                for u, v in zip(poses, poses[1:] + poses[:1]):
                    assert max(map(dist, u.boots(), v.boots())) <= 6, (action, u, v)
            if action in ('jab', 'pick', 'miss'):
                openings.add(tuple(frames[:HIT]))
                impacts.add(frames[HIT])
            cycles.add(tuple(frames))
        assert len(openings) == 1 and len(impacts) == 3 and len(cycles) == len(ACTIONS), i
    widths, heights = zip(*sizes)
    print(f'{len(areas)} sprites, ink: {min(areas)}..{max(areas)} px, '
          f'bounds: {min(widths)}..{max(widths)} x {min(heights)}..{max(heights)}')


def mix(a, b, t):
    return tuple(x + (y - x) * t for x, y in zip(a, b))


class Brush:
    """Square stamps, including the sample's half-pixel bias for even strokes."""

    def __init__(self, image, origin=(0, 0)):
        self.draw = ImageDraw.Draw(image, 'RGBA')
        self.x, self.y = origin

    def box(self, x, y, w, h, color):
        x, y = self.x + rnd(x), self.y + rnd(y)
        self.draw.rectangle((x, y, x + rnd(w) - 1, y + rnd(h) - 1), color)

    def line(self, a, b, color, width=1):
        dx, dy = b[0] - a[0], b[1] - a[1]
        n = max(1, rnd(max(abs(dx), abs(dy))))
        bias = .5 * (width - 1)
        for j in range(n + 1):
            self.box(a[0] + dx * (j / n) - bias, a[1] + dy * (j / n) - bias, width, width, color)

    def egg(self, x, y, rx, ry, color):
        for j in range(-floor(ry), floor(ry) + 1):
            w = rnd(rx * sqrt(1 - j * j / (ry + .1) ** 2))
            self.box(x - w, y + j, 2 * w + 1, 1, color)

    def poly(self, points, color):
        self.draw.polygon([pixel(p) for p in points], color)

    def mark(self, a, b, color=CHALK, width=2):
        self.line(project(*a), project(*b), color, width)

    def arc(self, x, y, radius, start=0, end=tau):
        # Radii in the sample's 1080 x 500 pitch, not screen-space ellipses.
        def point(angle):
            return x + cos(angle) * radius / 1.08, y + sin(angle) * radius * 1.2

        prev = point(start)
        for j in range(1, 105):
            p = point(start + (end - start) * j / 104)
            self.mark(prev, p)
            prev = p


def stadium_font():
    for name in ('msyhbd.ttc', 'simhei.ttf', 'NotoSansCJK-Bold.ttc', 'wqy-zenhei.ttc', 'PingFang.ttc'):
        try:
            return ImageFont.truetype(name, 10)
        except OSError:
            pass
    raise OSError('A Chinese font (e.g. Microsoft YaHei or Noto Sans CJK) is required for the boards')


def stands(b, rand, fans):
    b.box(0, 0, 1280, 85, '#202846')
    for y in range(4, 82, 8):
        b.box(0, y + 6, 1280, 2, '#0e2536')
        for i in range(158):
            x, t = rnd(i * 8 + rand() * 3), y - rnd(rand() * 3)
            kit = fans[floor(rand() * 7)]
            b.box(x - 1, t, 7, 7, INK)
            b.box(x, t + 4, 5, 3, kit)
            b.box(x + 1, t, 3, 3, '#efa773' if rand() > .3 else '#96585a')
            b.box(x + 1, t, 3, 1, INK)
            if rand() < .33:
                b.box(x + 5, t, 1, 5, kit)
    for x in range(16, 1280, 144):
        b.poly([(x, 0), (x + 16, 0), (x + 4, 80), (x - 15, 80)], '#46516a')
        for y in range(0, 80, 6):
            b.box(x - y * .22, y, 16, 2, '#8c90a0')
    for x in range(0, 1280, 64):
        b.box(x, 69, 64, 4, '#334258')
        b.box(x, 72, 63, 3, '#bcd4dd')
        b.box(x, 72, 2, 20, '#486283')
    font = stadium_font()
    for x in range(0, 1280, 128):
        b.box(x, 77, 126, 19, '#10223a')
        b.box(x, 79, 126, 1, '#54dbc8')
        b.box(x, 93, 126, 1, '#40618e')
        text = 'SEABREEZE  FC' if x % 256 else '\u6d77 \u98ce \u7403 \u573a'
        b.draw.text((x + 63, 90), text, GOLD if x % 256 else '#b0ffe8', font, anchor='ms')
        for d in (9, 114):
            b.box(x + d - 1, 86, 3, 1, '#62e4d2')
            b.box(x + d, 85, 1, 3, '#62e4d2')
    for i in range(16):
        x, y = 55 + i * 79, 74 - 6 * sin(i * 5)
        b.line((x, y), (x + 3, y - 29), '#d0d9d5')
        for j in range(22):
            off = rnd(2.5 * sin(j * .27 + i))
            b.box(x + 3 + j, y - 29 + off, 1, 12, '#e45536' if i < 8 else '#3671e7')
            b.box(x + 3 + j, y - 25 + off, 1, 3, '#fff1c8')


def grass(b, rand):
    lawn = ('#248f6b', '#2a9b71', '#278e67', '#319d70')
    b.box(0, 96, 1280, 487, '#155551')
    for i in range(-3, 23):
        x, u = i * 50, i * 50 + 55 / 1.08
        b.poly([project(x, -21.6), project(u, -21.6), project(u, 644.4), project(x, 644.4)], lawn[i % 4])
    for _ in range(52000):
        b.box(rand() * 1280, 98 + rand() * 484, 1 + rand() * 2, 1,
              '#cafa9e17' if rand() > .5 else '#0c4b4c1f')
    top, mid, bottom = (155, 255, 155, 69), (89, 197, 153, 5), (10, 78, 103, 92)
    for y in range(96, 582):
        t = min(1, (y + .5 - 95) / 480)
        shade = mix(top, mid, t / .46) if t < .46 else mix(mid, bottom, (t - .46) / .54)
        b.box(0, y, 1280, 1, tuple(map(rnd, shade)))


def markings(b):
    for a, d in ((0, 1), (1000, -1)):
        b.mark((a, 0), (a, 600))
        for w, inset in ((179, 112), (60, 181)):
            x, y = a + d * w / 1.08, inset * 1.2
            b.mark((a, y), (x, y))
            b.mark((a, 600 - y), (x, 600 - y))
            b.mark((x, y), (x, 600 - y))
        spot = a + d * 118 / 1.08
        b.egg(*project(spot, 300), 2, 2, CHALK)
        center = pi if a else 0
        b.arc(spot, 300, 84, center - .75, center + .75)
        for y, start in ((0, pi / 2 if a else 0), (600, pi if a else -pi / 2)):
            b.arc(a, y, 15, start, start + pi / 2)
            x0, y0 = project(a, y)
            b.line((x0, y0), (x0, y0 - 21), ICE)
            b.poly([(x0, y0 - 22), (x0 + 12 * d, y0 - 19), (x0, y0 - 15)], '#ff7c34')
    for y in (0, 600):
        b.mark((0, y), (1000, y))
    b.mark((500, 0), (500, 600))
    b.arc(500, 300, 82)
    b.egg(*project(500, 300), 2, 2, CHALK)
    b.poly([(0, 96), (400, 96), (0, 430)], '#18324b31')
    b.poly([(1280, 383), (1280, 583), (872, 583)], '#172b492a')


def goal(b, front, x, d):
    far, near = GOAL
    roof, turf = x + d * 53 / 1.08, x + d * 64 / 1.08
    top, low = project(x, far, HEIGHT), project(x, near, HEIGHT)
    base, foot = project(x, far), project(x, near)
    back, end = project(roof, far, 40), project(roof, near, 40)
    tail = [project(turf, near), project(turf, far)]
    post = '#e8ffef'
    b.poly([base, foot, *tail], '#10294965')
    b.poly([back, end, *tail], '#ceeff42d')
    for y in range(far, near + 1, 5):
        b.mark((roof, y, 40), (turf, y), '#d1faf6a3', 1)
    for h in range(0, 41, 4):
        u = turf + (roof - turf) * h / 40
        b.mark((u, far, h), (u, near, h), '#d1faf6bc', 1)
    b.line(top, base, post, 3)
    b.line(top, back, post, 2)
    b.line(back, end, post, 2)

    # On RGBA surfaces Pillow replaces pixels. Composite each family of
    # threads separately so the net stays translucent between intersections.
    for layer in range(3):
        mesh = Image.new('RGBA', FIELD)
        m = Brush(mesh)
        if layer == 0:
            m.poly([top, low, end, back], '#edffff32')
            m.poly([low, end, tail[0], foot], '#f0ffff45')
        elif layer == 1:
            for j in range(11):
                u = x + (roof - x) * j / 10
                h = HEIGHT - .4 * j
                m.mark((u, far, h), (u, near, h), '#e8fffabd', 1)
                m.mark((u, near, h), (x + (turf - x) * j / 10, near), '#c4f6ffc0', 1)
        else:
            for y in range(far, near + 1, 6):
                m.mark((x, y, HEIGHT), (roof, y, 40), '#ffffff8d', 1)
            for j in range(10):
                u = turf + (roof - turf) * j / 10
                m.mark((x, near, j * 4.4), (u, near, j * 4), '#ffffffa9', 1)
            m.line(top, low, '#56778e', 5)
            m.line(top, low, ICE, 3)
            m.line(low, foot, post, 3)
            m.line(low, end, post, 2)
        front.alpha_composite(mesh)


def draw_field():
    seed = 118

    def rand():
        nonlocal seed
        seed = seed * 16807 % 2147483647
        return seed / 2147483647

    field = Image.new('RGB', FIELD, '#173741')
    front = Image.new('RGBA', FIELD)
    fans = ('#ff603e', '#dcefef', '#319ed5', '#623d61', '#7484ae', '#f8ae54', '#405a7e')
    b = Brush(field)
    stands(b, rand, fans)
    grass(b, rand)
    markings(b)
    for x in range(0, 1280, 80):
        b.box(x, 582, 79, 13, '#697e90')
        b.box(x, 583, 79, 3, ICE)
        b.box(x, 595, 79, 4, '#111c35')
    for i in range(800):
        x, y = rand() * 1280, 606 + rand() * 78
        b.egg(x, y, 5, 5, INK)
        b.box(x - 6, y + 4, 13, 9, fans[floor(7 * rand())])
        if i % 3 == 0:
            b.line((x, y + 5), (x + 7, y - 7), INK, 3)
    goal(b, front, 0, -1)
    goal(b, front, 1000, 1)
    return field, front


# Each track describes one side. The other side is half a cycle out of phase.
RUN_LEG = (
    (3, -6, 7, -1), (2, -6, 4, -1), (2, -6, 1, -1), (1, -6, -2, -1),
    (0, -6, -5, -2), (-2, -6, -8, -4), (-2, -6, -8, -6), (-1, -6, -6, -8),
    (2, -7, -4, -7), (4, -8, 0, -5), (5, -8, 4, -4), (5, -7, 8, -3),
)
RUN_ARM = (
    (2, 3, 6, 0), (1, 4, 5, 2), (0, 4, 4, 4), (-2, 4, 1, 6),
    (-4, 3, -2, 6), (-5, 2, -5, 6), (-6, 2, -6, 5), (-5, 3, -4, 6),
    (-3, 4, -1, 6), (-1, 4, 3, 4), (2, 4, 5, 1), (3, 3, 6, -1),
)


def blend(p, q, t):
    return Pose(mix(p.hip, q.hip, t), mix(p.shoulder, q.shoulder, t), mix(p.face, q.face, t),
                tuple(mix(a, b, t) for a, b in zip(p.legs, q.legs)),
                tuple(mix(a, b, t) for a, b in zip(p.arms, q.arms)),
                p.twist + (q.twist - p.twist) * t)


def keys(k, *track):
    for (a, p), (b, q) in zip(track, track[1:]):
        if a <= k <= b:
            return blend(p, q, (k - a) / (b - a))
    raise ValueError(k)


def stride(action, k, keeper):
    pace = {'run': 1, 'jog': .64, 'carry': .83, 'chase': 1.05, 'cover': .72}[action]
    beat = (0, 1, 1, 0, 0, -1, -1, 0, 1, 1, 0, 0)[k]
    bob = (0, 1, 1, 0, -1, -2)[k % 6] * pace
    hip = (0, -11 + bob)
    lean = 1 + rnd(1.7 * pace) + beat * .5
    look = 1 + beat * .6, -6
    if action == 'carry':
        lean += .7
        look = (2, -5 - .6 * sin(k * pi / 3))
    elif action == 'chase':
        lean += 1.5
        look = (2, -5.5)
    elif action == 'cover':
        lean = .5 + sin(k * pi / 6)
        hip = (-.8 * cos(k * pi / 6), -10 + bob)
        look = (2, -6)
    shoulder = add(hip, lean, -7)
    legs, arms = [], []
    for n, d in enumerate((-1, 1)):
        step = (k + n * 6) % 12
        bias = 5 if keeper else 3
        rest = (d * bias + 1, -6, d * (6 if keeper else 3), -1)
        loose = (d * bias, 4, d * bias + 2, 5 if keeper else 7)
        leg = mix(rest, RUN_LEG[step], pace)
        arm = mix(loose, RUN_ARM[(step + 6) % 12], pace)
        if action == 'carry' and step in (10, 11, 0):
            leg = {10: (5, -8, 4, -4), 11: (5.5, -7.5, 8, -2), 0: (4, -6, 7, -1)}[step]
        if action == 'cover':
            leg = mix((3 * d, -6, 6 * d, -1), RUN_LEG[-step], pace)
            arm = mix((-5 * d, 2, -7 * d, 4), RUN_ARM[(6 - step) % 12], .5)
        legs.append(leg)
        arms.append(arm)
    return Pose(hip, shoulder, add(shoulder, *look), tuple(legs), tuple(arms), sin(k * pi / 6) * 1.4)


def ready(k, keeper, guard=False):
    sway, breath = sin(k * pi / 6), cos(k * pi / 6)
    hip = (0, -11 + guard + .72 * sway)
    shoulder = add(hip, 2 if guard else 0, -7 + .3 * breath)
    face = add(shoulder, 1 + .65 * sin(k * 1.6), -6)
    width = 5 if keeper else 4 if guard else 3
    legs = tuple((d * width + 1, -6 + .5 * sway, d * (width + keeper), -1) for d in (-1, 1))
    arms = tuple((d * width, 4 + d * breath, d * width + 2 + sway, (5 if keeper else 7) + d * breath)
                 for d in (-1, 1))
    if guard:
        arms = tuple((d * width, 3 + d * breath, d * (width + 1) + 2, 5 + d * sway)
                     for d in (1, -1))
    return Pose(hip, shoulder, face, legs, arms)


def duel(action, k, rest, recover):
    # One identical wind-up: neither the feet nor upper body telegraph a steal.
    load = Pose((0, -9), (3, -16), (5, -22), ((-1, -6, -5, -1), (4, -7, 4, -4)),
                ((4, 2, 6, 5), (-5, 3, -8, 4)), .5)
    open_hip = Pose((0, -8), (2, -15), (4, -21), ((-1, -6, -7, -1), (5, -6, 8, -4)),
                    ((4, 1, 7, 2), (-5, 2, -9, 1)), 1)
    if k < HIT:
        return keys(k, (0, rest), (1, load), (3, open_hip))
    if action == 'jab':
        t = (1, .93, .78, .58, .37, .2, .08, 0)[k - HIT]
        p = Pose((0, -8), (3, -14), (5, -20), ((-1, -6, -8, -1), (4, -6, 10, -3)),
                 ((4, 1, 7, 0), (-4, 2, -9, -1)), 1.5)
        return blend(recover, p, t)
    if action == 'pick':
        reach = (10, 9, 8, 7, 5, 3, 2, 3)[k - HIT]
        drop = (3, 3, 2, 1, 0, -1, 0, 0)[k - HIT]
        roll = (-1, -1, 0, 1, 2, 3, 4, 3)[k - HIT]
        return Pose((0, -11 + drop), (roll, -18 + drop), (roll + 2, -24 + drop),
                    ((0, -6, -4 - drop, -1), (reach * .55, -7 + drop * .6, reach, -1)),
                    ((4, 2, 8, 3 - drop), (-5, 1, -7 - drop, 3 - drop * 1.5)), roll * .5)
    stretch = Pose((0, -7), (4, -13), (7, -18), ((-2, -5, -8, -1), (6, -5, 11, -2)),
                   ((5, 1, 8, 4), (-5, -1, -9, -4)), 1)
    over = Pose((1, -6), (7, -10), (11, -14), ((-3, -5, -9, -4), (6, -4, 9, -1)),
                ((4, 2, 7, 7), (-5, -2, -8, -5)), 1)
    brace = Pose((2, -7), (7, -12), (10, -17), ((1, -4, -4, -3), (7, -5, 7, -1)),
                 ((4, 3, 6, 8), (-3, 4, -1, 8)))
    return keys(k, (4, stretch), (6, over), (8, brace), (11, recover))


def kick(k):
    # Ankle crosses the planted shin between 3 and 4, then rises past the ball.
    leg = ((-1, -6, -5, -3), (-2, -6, -7, -5), (-3, -7, -8, -8), (1, -6, -3, -4),
           (5, -8, 9, -4), (6, -10, 11, -8), (6, -11, 10, -10), (5, -10, 9, -8),
           (5, -9, 8, -6), (4, -7, 5, -3), (3, -6, 3, -1), (2, -6, 2, -1))[k]
    bend = (3, 3, 2, 0, -2, -2, -1, 0, 1, 2, 2, 1)[k]
    hip = (0, -11 if 4 <= k <= 7 else -10)
    shoulder = add(hip, bend, -7)
    arms = ((4, 1, 8, bend - 1), (-4, 1, -8, 1 - bend))
    if k > 7:
        arms = (mix(arms[0], (4, 3, 6, 6), (k - 7) / 4), mix(arms[1], (-3, 3, 1, 6), (k - 7) / 4))
    return Pose(hip, shoulder, add(shoulder, 1, -6), ((1, -6, -1, -1), leg), arms, -bend / 2)


# Hips, shoulders, face, upper and lower palms, trailing and bent boots.
# Lift is baked into the dive, so frame 4 is airborne even without a jump track.
DIVE = (
    (0, -9, 2, -16, 3, -22, 8, -11, -4, -10, -6, -1, 5, -1),
    (0, -7, 3, -14, 4, -19, 9, -10, -5, -11, -6, -1, 5, -1),
    (0, -10, 5, -16, 6, -21, 12, -19, 12, -12, -6, -1, 3, -4),
    (-1, -10, 5, -15, 9, -19, 16, -22, 16, -14, -11, -4, -7, -9),
    (-2, -9, 5, -12, 10, -15, 18, -19, 18, -11, -14, -7, -11, -13),
    (-2, -8, 5, -10, 10, -13, 18, -16, 18, -9, -14, -7, -11, -14),
    (-2, -5, 6, -6, 10, -9, 17, -11, 16, -4, -12, -5, -11, -10),
    (-2, -3, 5, -3, 10, -6, 15, -5, 11, -1, -12, -2, -10, -6),
    (-1, -3, 5, -5, 9, -8, 14, -3, 8, -1, -10, -1, -9, -4),
    (-2, -4, 4, -9, 8, -12, 11, -3, 6, -1, -8, -1, 0, -2),
    (-1, -6, 2, -12, 5, -16, 9, -6, 4, -2, -6, -1, 5, -1),
    (0, -9, 2, -16, 3, -22, 8, -10, -4, -10, -6, -1, 6, -1),
)


def dive(k):
    coords = DIVE[k]
    hip, shoulder, face = coords[:2], coords[2:4], coords[4:6]
    legs, arms = [], []
    for n in (0, 1):
        toe = coords[10 + 2 * n:12 + 2 * n]
        knee = add(mix(hip, toe, .47), 1, -1 - n * 2)
        legs.append((*knee, *toe))
        dx = coords[6 + 2 * n] - shoulder[0]
        dy = coords[7 + 2 * n] - shoulder[1]
        arms.append((rnd(dx * .52), rnd(dy * .45) + 1, dx, dy))
    return Pose(hip, shoulder, face, tuple(legs), tuple(arms))


def celebration(action, k):
    # Vertical travel is applied at draw time, independently of the ground shadow.
    if action == 'slide_goal':
        fold = (0, .35, .7, 1, 1, 1, 1, 1, .9, .7, .45, .28)[k]
        lean = (1, 1, 0, -2, -4, -5, -5, -4, -1, 1, 2, 2)[k]
        rise = (2, 2, 0, -1, -4, -7, -8, -5, -3, 0, 1, 2)[k]
        hip = (0, -10 + 4 * fold)
        shoulder = add(hip, lean, -7)
        far = (1, -6 + 4 * fold, -4 - 3 * fold, -1 - 3 * fold)
        near = (5, -6 + 4 * fold, 4 - 7 * fold, -1 - fold)
        if k >= 8:
            near = mix(near, (5, -5, 6, -1), min(1, (k - 7) / 2))
        arms = ((6, rise * .4, 12, rise), (-6, rise * .45, -11, rise - 1))
        return Pose(hip, shoulder, add(shoulder, 1, -6), (far, near), arms, 1)
    if action == 'huddle_goal':
        dip = (2, 1, 0, -.5, -1, -1, -1, -.5, 0, .5, 1, 1.5)[k]
        tuck = (0, 0, 0, 1, 2, 3, 3, 2, 1, 0, 0, 0)[k]
        sway = sin(k * pi / 6)
        hip = (sway, -10 + dip)
        shoulder = add(hip, 1, -7)
        legs = ((1, -6, -4, -1 - tuck), (4, -6, 4, -1 - tuck * .5))
        arms = ((6, -1, 11, -1 - dip - sway), (-5, 0, -11, -2 + dip - sway))
        return Pose(hip, shoulder, add(shoulder, 1 + dip * .5, -6), legs, arms, 1)
    if action == 'punch_goal':
        f = (0, -.2, .3, .73, .94, 1, .95, .76, .4, 0, -.27, .35)[k]
        hip = (0, -8 - 3 * f)
        shoulder = add(hip, 2 - 4 * f, -7)
        tuck = max(0, f) if k < 9 else 0
        legs = ((1, -6, -3 - 3 * tuck, -1 - 4 * tuck), (4, -6 - 5 * tuck, 5, -1 - 6 * tuck))
        pull = (0, 0, 0, 0, 0, 0, 1, 2, 3, 3, 2, 1)[k]
        arms = ((3, 3, 6 + pull, 1 + f), (-5, 3 - 10 * f, -8 - pull, 2 - 16 * f))
        return Pose(hip, shoulder, add(shoulder, 1, -6), legs, arms)

    # Half-profile, back, opposite profile, then a wide front-facing landing.
    height = (9, 7, 11, 12, 12, 11, 11, 11, 10, 6, 9, 11)[k]
    lean = (3, 3, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0)[k]
    width = (5, 5, 3, 3, 5, 3, 2, 6, 8, 9, 9, 9)[k]
    tuck = (0, 0, 1, 7, 8, 7, 6, 3, 1, 0, 0, 0)[k]
    reach = (7, 6, 7, 9, 8, 8, 8, 10, 12, 10, 11, 12)[k]
    lift = (6, 8, 1, -10, -14, -13, -10, -5, -2, 6, 5, 2)[k]
    hip = (0, -height)
    shoulder = add(hip, lean, -7)
    legs = tuple((d * (width * .72 + 1), -5 - tuck * .83 + (2 if k == 9 else 0),
                  d * width, -1 - tuck * (.6 if d > 0 else 1)) for d in (-1, 1))
    arms = tuple((d * (8 if lift < -7 else reach * .59 + 1), lift * .52, d * reach, lift)
                 for d in (1, -1))
    return Pose(hip, shoulder, add(shoulder, int(k < 3 or k in (5, 6)), -6), legs, arms, 1.5)


def passing(action, k, keeper):
    rest = ready(0, keeper, True)
    if action == 'pass_kick':
        # Open the knee, then sweep the instep low across the planted leg.
        load = Pose((-1, -10), (2, -17), (4, -22), ((0, -6, -1, -1), (2, -7, -4, -5)),
                    ((5, 1, 9, 0), (-5, 2, -8, 5)), -1)
        hit = Pose((0, -10), (1, -17), (3, -22), ((0, -6, -1, -1), (6, -6, 9, -4)),
                   ((5, 0, 9, -2), (-6, 1, -10, 3)), 1)
        follow = Pose((2, -10), (4, -17), (6, -22), ((1, -6, -1, -1), (7, -7, 11, -5)),
                      ((4, 3, 7, 5), (-6, 0, -10, -2)), 1.5)
        step = Pose((2, -9), (5, -16), (7, -21), ((0, -5, -3, -3), (6, -6, 7, -1)),
                    ((3, 3, 6, 6), (-5, 2, -7, 3)))
        return keys(k, (0, rest), (2, load), (4, hit), (6, follow), (9, step), (11, ready(0, keeper)))
    reach = Pose((0, -10), (-2, -17), (0, -22), ((0, -6, -3, -1), (6, -8, 8, -5)),
                 ((5, 0, 9, 1), (-5, 1, -8, 4)), 1)
    hit = Pose((1, -9), (0, -16), (2, -21), ((0, -6, -3, -1), (6, -6, 10, -2)),
               ((6, 1, 10, 3), (-5, 0, -9, 1)), 1)
    cushion = Pose((-1, -8), (2, -14), (5, -19), ((0, -5, -3, -1), (4, -6, 3, -3)),
                   ((4, 3, 7, 6), (-6, 0, -10, -2)), -1)
    return keys(k, (0, rest), (3, reach), (4, hit), (7, cushion), (11, ready(0, keeper)))


def pose(action, k, keeper):
    if action.endswith('_goal'):
        return celebration(action, k)
    if action in ('pass_kick', 'pass_trap'):
        return passing(action, k, keeper)
    if action in ('run', 'jog', 'carry', 'chase', 'cover'):
        return stride(action, k, keeper)
    if action in ('wait', 'guard'):
        return ready(k, keeper, action == 'guard')
    if action == 'save':
        return dive(k)
    if action == 'kick':
        return kick(k)
    rest = ready(0, keeper, True)
    if action in ('jab', 'pick', 'miss'):
        return duel(action, k, rest, ready(10, keeper, True))

    sway, lift = sin(k * pi / 6), cos(k * pi / 6)
    if action == 'start':
        if k >= 6:
            return stride('run', k, keeper)
        coil = Pose((0, -8), (4, -14), (6, -19), ((-2, -5, -7, -1), (5, -5, 4, -1)),
                    ((2, 4, 6, 3), (-5, 1, -8, 3)))
        push = Pose((0, -10), (5, -16), (7, -21), ((-4, -6, -9, -1), (6, -8, 3, -5)),
                    ((-4, 2, -7, 5), (3, 3, 6, -1)))
        return keys(k, (0, rest), (2, coil), (4, push), (6, stride('run', 6, keeper)))
    if action == 'brake':
        skid = Pose((0, -8), (-3, -15), (-2, -21), ((2, -6, -2, -1), (5, -5, 9, -1)),
                    ((4, 1, 7, 4), (-4, 1, -8, -1)), -1)
        stop = Pose((0, -9), (-1, -16), (0, -22), ((2, -6, -2, -1), (4, -5, 8, -1)),
                    ((4, 1, 7, 4), (-4, 1, -7, 3)))
        return keys(k, (0, stride('run', 5, keeper)), (3, skid), (6, stop), (9, rest), (11, ready(0, keeper)))
    if action == 'turn':
        lean = (3, 2, 0, -2, -2, -1, 0, 1, 2, 2, 1, 1)[k]
        width = (5, 3, 2, 1, 3, 5, 5, 3, 1, 3, 5, 5)[k]
        hip = (0, -(10, 9, 9, 10, 11, 12, 11, 10, 9, 9, 10, 10)[k])
        shoulder = add(hip, lean, -7)
        face = add(shoulder, 0 if 3 <= k <= 6 or k == 9 else 1, -6)
        legs = tuple((d * (width * .76 + 1), -6 - max(0, d * sway * 2),
                      d * width, -1 - max(0, d * sway * 4)) for d in (-1, 1))
        arms = tuple((5 * d, 2 + d * sway, d * (8 - 2 * lift), 3 - d * sway * 4) for d in (1, -1))
        return Pose(hip, shoulder, face, legs, arms, -lift)
    if action == 'contain':
        rise = rnd(1.3 * abs(lift))
        hip = (sway, -9 - rise)
        shoulder = add(hip, 2, -6)
        legs = tuple((d * 3 + 2 + sway, -6, d * 5 - 2 * sway, -1 - max(0, d * lift * 3)) for d in (-1, 1))
        arms = tuple((d * 5, 2 + d * sway, d * 8, 3 + 2 * d * sway) for d in (1, -1))
        return Pose(hip, shoulder, add(shoulder, 2 - .7 * sway, -6), legs, arms, -sway)
    if action == 'screen':
        hip = (sway, -9 - abs(lift))
        shoulder = add(hip, -1 - sway, -7)
        legs = tuple((d * 4 + 2, -5, d * 6 + 2 * sway, -1 - max(0, d * lift * 2)) for d in (-1, 1))
        return Pose(hip, shoulder, add(shoulder, 2, -6), legs,
                    ((5, 0, 9, 1 - lift * 2), (-4, 3, -6 + 2 * lift, 6 + sway)), 1.5 * sway)
    if action == 'cut':
        plant = Pose((0, -8), (4, -14), (6, -19), ((0, -4, -6, -1), (6, -5, 8, -1)),
                     ((4, 1, 8, 4), (-4, 0, -9, -2)), 1)
        roll = Pose((-2, -9), (-5, -16), (-3, -22), ((0, -7, 0, -4), (3, -6, 7, -1)),
                    ((6, 0, 9, -3), (-3, 3, -5, 7)), -1)
        return keys(k, (0, stride('carry', 3, keeper)), (3, plant), (6, roll),
                    (8, rest), (11, stride('run', 0, keeper)))
    if action == 'receive':
        ext = (3, 5, 7, 9, 10, 9, 7, 5, 4, 3, 3, 4)[k]
        lean = (1, 0, -1, -2, -2, -1, 0, 1, 2, 3, 3, 2)[k]
        y = (-1, -2, -3, -3, -2, -2, -2, -1, -1, -1, -2, -1)[k]
        trap = Pose((0, -10), (lean, -17), (lean + 2, -22), ((0, -6, -3, -1), (5, -7, ext, y)),
                    ((5, 1, 8, 4 + lean), (-5, 1, -7, 4 - lean)), lean / 2)
        return blend(trap, rest, (k - 8) / 3) if k > 8 else trap
    if action == 'late':
        reach = Pose((-1, -9), (3, -15), (6, -20), ((-2, -6, -7, -1), (4, -7, 8, -3)),
                     ((4, 1, 8, 1), (-5, 2, -9, 4)), 1)
        trail = Pose((1, -9), (6, -14), (10, -18), ((-2, -4, -7, -5), (5, -5, 6, -1)),
                     ((3, 3, 6, 7), (-6, 0, -9, -2)))
        return keys(k, (0, stride('chase', 2, keeper)), (2, rest), (4, reach), (6, trail),
                    (8, ready(3, keeper, True)), (11, stride('jog', 0, keeper)))
    if action == 'stumble':
        catch = Pose((0, -10), (-2, -17), (-3, -23), ((-2, -6, -5, -2), (4, -6, 6, -1)),
                     ((4, 0, 8, -2), (-5, 1, -7, 5)))
        slip = Pose((0, -9), (-6, -13), (-10, -17), ((3, -7, 4, -8), (4, -6, 7, -3)),
                    ((4, -1, 8, -4), (-4, 2, -6, 6)), -1)
        brace = Pose((0, -5), (-5, -9), (-7, -14), ((2, -7, 3, -4), (5, -5, 8, -1)),
                     ((4, 0, 7, 3), (-4, 4, -5, 8)))
        return keys(k, (0, stride('jog', 4, keeper)), (2, catch), (4, slip), (6, brace),
                    (8, ready(3, keeper, True)), (11, rest))
    if action == 'down':
        shoulder = (-6, -4 - .55 * sway)
        return Pose((0, -3), shoulder, add(shoulder, -5, -2 - .5 * sway),
                    ((6, -3, 12, -1), (5, -6 - lift, 9 + lift, -1)),
                    ((-4, 2, -7, 3), (2, 3, 6 + sway, 3 - lift)))
    if action == 'locked':
        hip = (-.75 * lift, -10 + abs(sway))
        shoulder = add(hip, -1 + sway, -7)
        return Pose(hip, shoulder, add(shoulder, 2 - lift, -5),
                    ((-2, -6, -4, -1), (4, -6, 5, -1)),
                    ((4, 2, 6 + sway, 1 - lift), (-4, 3, 2 + lift, 4 + sway)), -1)
    if action == 'block':
        load = Pose((0, -8), (2, -15), (4, -21), ((-3, -5, -5, -1), (4, -6, 5, -3)),
                    ((4, 2, 6, 4), (-5, 2, -7, 3)))
        arms = ((5, -1, 9, -2), (-5, 1, -9, 3)) if keeper else ((4, 2, 7, 4), (-5, 1, -9, -2))
        spread = Pose((0, -7), (1, -13), (3, -19), ((-5, -4, -6, -1), (6, -5, 11, -1)), arms, 1)
        settle = Pose((0, -6), (-1, -12), (0, -18), ((-4, -3, -5, -1), (5, -5, 9, -1)),
                      ((5, 1, 8, 2), (-4, 3, -7, 6)))
        return keys(k, (0, rest), (2, load), (4, spread), (6, settle),
                    (8, ready(3, keeper, True)), (11, ready(10, keeper, True)))
    raise ValueError(action)


def head(b, point, i, action, k):
    style, tone = LOOKS[i]
    h, s = HAIR[style], SKIN[tone]
    x, y = pixel(point)

    def box(dx, dy, w, height, color):
        b.box(x + dx, y + dy, w, height, color)

    b.egg(x, y, 5.6, 5.2, INK)
    box(-5, -3, 11, 7, INK)
    box(-3, 3, 8, 3, INK)
    box(-3, -2, 8, 6, s[0])
    box(-1, -2, 6, 6, s[1])
    box(1, -2, 4, 5, s[2])
    box(-1, 4, 5, 1, s[1])
    box(5, 1, 1, 2, s[1])

    box(-5, -3, 10, 3, h[0])
    box(-4, -5, 8, 3, h[0])
    box(-5, -3, 4, 5, h[0])
    box(-4, -4, 7, 2, h[1])
    box(-2, -5, 5, 1, h[2])
    wind = action in ('jog', 'run', 'start', 'carry', 'chase', 'save', 'cut')
    flick = (0, 0, -1, -1, 0, 1)[k % 6] if wind else 0
    if style in (1, 3):
        box(-6, -5 + flick, 4, 3, INK)
        box(1 + flick, -7, 3, 4, INK)
        box(-2, -6, 4, 3, h[1])
        box(2 + flick, -6, 2, 2, h[2])
        box(-5, -4 + flick, 3, 1, h[2])
    if style == 2:
        box(-1 + flick, -3, 3, 2, h[2])
    if style == 4:
        box(-6, -1, 3, 6, h[0])
        box(-7, flick, 1, 3, INK)
        box(-5, -3, 9, 1, '#ffb641')
        if wind:
            b.line((x - 5, y - 3), (x - 8, y - 2 + flick), '#ffb641')
    if (action == 'turn' and k in (4, 5, 6, 8, 9)) or (action == 'arms_goal' and (k in (3, 4) or k >= 7)):
        back = k <= 6
        box(-5, -3, 11, 7, INK)
        box(-4, -4, 9, 9, h[0] if back else s[0])
        if back:
            box(-4, -2, 9, 4, h[1])
            box(-4, 2, 9, 2, h[0])
        else:
            box(-4, -2, 9, 5, s[1])
            box(-3, -1, 7, 5, s[2])
            for d in (-1, 1):
                box(2 * d - 1, 0, 3, 2, ICE)
                box(2 * d, 0, 1, 2, INK)
                b.line((x + 3 * d, y - 2), (x + d, y - 1), INK)
            box(-1, 2, 3, 2, '#752037')
            box(-1, 2, 3, 1, ICE)
        box(-5, -4, 11, 2, h[0])
        box(-3, -5, 7, 2, h[1])
        if style == 4:
            box(-4, -3, 9, 1, '#ffbe4a')
        return

    box(-3, 0, 2, 2, s[1])
    box(1, -1, 3, 1, INK)
    box(2, 0, 2, 2, ICE)
    box(3, 0, 1, 2, INK)
    box(3, 3, 2, 1, '#723733')
    if action.endswith('_goal'):
        box(1, -1, 3, 3, s[2])
        b.line((x + 1, y + 1), (x + 3, y - 1), INK)
        box(2, 2, 3, 3, '#752037')
        box(2, 2, 3, 1, ICE)
    if action in ('wait', 'guard') and k == (i * 5 + 7) % 12:
        box(1, -1, 3, 3, s[2])
        box(1, 1, 3, 1, INK)
    if action in ('chase', 'start') or (action in ('kick', 'jab', 'pick', 'save', 'block') and 4 <= k <= 6):
        b.line((x + 1, y - 2), (x + 4, y - 1), INK)
        box(2, 2, 3, 2, '#5c2131')
        box(2, 2, 3, 1, ICE)
    if action in ('miss', 'late', 'stumble') and HIT <= k <= 8:
        box(1, -2, 4, 1, INK)
        box(1, -1, 3, 3, ICE)
        box(3, 0, 1, 2, INK)
        box(2, 2, 2, 2, '#5c2131')
    if action in ('down', 'locked') or (action == 'stumble' and 5 <= k <= 7):
        box(0, -1, 4, 3, s[2])
        b.line((x + 1, y - 1), (x + 4, y), INK)
        b.line((x + 1, y + 1), (x + 3, y), INK)
        box(2, 3, 2, 1, '#4f1e35')


def player(b, i, p, action, k):
    keeper = i in KEEPERS
    kit = KITS[3 if i == 0 else 2 if i == 7 else i // 7]
    skin = SKIN[LOOKS[i][1]]
    hip, shoulder = p.hip, p.shoulder

    def segment(a, z, color, width):
        b.line(a, z, INK, width + 2)
        b.line(a, z, color, width)

    def leg(n):
        knee, boot = p.legs[n][:2], p.legs[n][2:]
        joint = add(hip, 1 if n else -1, 0)
        hem = mix(joint, knee, .55)
        segment(joint, knee, skin[n + 1], 3)
        # A four-pixel outline extends two pixels down; tuck it into the boot.
        segment(knee, add(boot, 0, -1) if boot[1] > knee[1] else boot, kit[4], 2)
        segment(joint, hem, kit[3], 4)
        b.line(joint, hem, '#ffffff51' if n else '#09133650', 2)
        x, y = boot
        b.box(x - 1, y - 1, 5, 3, INK)
        b.box(x, y - 1, 3, 1, '#e4f6ec' if n else '#8198ab')
        b.box(x + 2, y + 1, 1, 1, GOLD)
        if n and action in ('pass_kick', 'pass_trap') and 3 <= k <= 6:
            b.box(x + 1, y, 2, 1, '#9dc6d8')

    def arm(n):
        joint = add(shoulder, (-1 if n else 1) * (1 + p.twist), 1)
        elbow = add(shoulder, *p.arms[n][:2])
        hand = add(shoulder, *p.arms[n][2:])
        segment(joint, elbow, kit[1], 3)
        segment(elbow, hand, skin[n + 1], 2)
        b.line(joint, mix(joint, elbow, .67), kit[2], 2)
        if n and action == 'punch_goal':
            b.box(hand[0] - 2, hand[1] - 2, 5, 5, INK)
        b.box(hand[0] - 1, hand[1] - 1, 3, 3, ICE if keeper else skin[n + 1])
        if keeper:
            b.box(hand[0] - 1, hand[1] + 1, 3, 1, kit[0])

    leg(0)
    arm(0)
    leg(1)
    segment(hip, shoulder, kit[0], 6)
    # Keep a lit edge on the shirt when the spine rolls onto its side.
    if abs(hip[1] - shoulder[1]) <= 4:
        b.line(add(hip, 0, -1), add(shoulder, 0, -1), kit[1], 5)
        b.line(add(hip, 0, -2), add(shoulder, 0, -2), kit[2])
    else:
        b.line(add(hip, 1, 0), add(shoulder, 1, 0), kit[1], 5)
        b.line(add(hip, 2, -1), add(shoulder, 2, 0), kit[2])
        if not keeper:
            if not (action == 'turn' and 4 <= k <= 6 or action == 'arms_goal' and k in (3, 4)):
                b.line(add(shoulder, -2, 2), add(shoulder, 2, 4), '#ffdd9d' if i < 7 else '#f3fbff')
            b.box(hip[0] - 2, hip[1], 5, 1, kit[0])
    arm(1)
    head(b, p.face, i, action, k)
    if keeper and action in ('save', 'block'):
        for x, y in p.palms():
            b.box(x - 2, y - 2, 5, 5, INK)
            b.box(x - 1, y - 1, 3, 3, ICE)
            b.box(x - 1, y + 1, 3, 1, '#92bed6')


def draw_sheet():
    sheet = Image.new('RGB', SHEET)
    # Paint outside the cell first, so a clipped fingertip cannot pass validation.
    pad = 12
    w, h = CELL
    for i in range(len(LOOKS)):
        for a, action in enumerate(ACTIONS):
            for k in range(FRAMES):
                p = pose(action, k, i in KEEPERS)
                check_pose(p, (i, action, k))
                tile = Image.new('RGB', (w + 2 * pad, h + 2 * pad))
                player(Brush(tile, add(PIVOT, pad, pad)), i, p, action, k)
                l, t, r, b = tile.getbbox()
                assert l >= pad and t >= pad and r <= w + pad and b <= h + pad, (i, action, k, l, t, r, b)
                sheet.paste(tile.crop((pad, pad, pad + w, pad + h)), cell_origin(i, a, k))
    # Pure black is reserved for empty pixels; shadows on the shorts are blended into RGB.
    sheet.putalpha(sheet.convert('L').point([0] + [255] * 255))
    return sheet


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--check', action='store_true', help='verify the three output files without writing')
    parser.add_argument('--players-only', action='store_true', help='leave the field and net untouched')
    args = parser.parse_args()
    paths = [ASSETS / f'seabreeze_{part}.png' for part in ('field', 'net', 'players')]
    if args.check or args.players_only:
        field, net = (Image.open(path) for path in paths[:2])
    else:
        field, net = draw_field()
    sheet = Image.open(paths[2]) if args.check else draw_sheet()
    check_field(field, net)
    check_sheet(sheet)
    for path, image in zip(paths, (field, net, sheet)):
        if not args.check and (not args.players_only or image is sheet):
            image.save(path)
        print(f'{path.name}: {image.width}x{image.height} {image.mode} OK')
    print(f'Frame {HIT}, offset from {PIVOT}:')
    for action in ACTIONS:
        p, g = pose(action, HIT, False), pose(action, HIT, True)
        extra = f', keeper soles={g.soles()}, toe={g.toe()}' if p.boots() != g.boots() else ''
        print(f'{action:8} soles={p.soles()}, toe={p.toe()}{extra}, keeper palms={g.palms()}')


if __name__ == '__main__':
    main()
