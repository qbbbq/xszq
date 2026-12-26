"""Render the empty match stadium with Pillow: python tools/pitch_art.py"""
from math import acos, cos, pi, sin
from pathlib import Path
from random import Random

from PIL import Image, ImageDraw


W, H, S = 1280, 720, 2
OUT = Path(__file__).resolve().parents[1] / 'client' / 'assets' / 'pitch.png'
rng = Random(2407)
image = Image.new('RGB', (W * S, H * S))
draw = ImageDraw.Draw(image, 'RGBA')


def project(u, v):
    t = v / 600
    return 640 + (u / 1000 - .5) * (1010 + 144 * t), 171 + 445 * t


def mix(a, b, t):
    return tuple(round(x + (y - x) * t) for x, y in zip(a, b))


def scaled(points):
    return [(round(x * S), round(y * S)) for x, y in points]


def line(points, color, width=1):
    draw.line(scaled(points), color, max(1, round(width * S)), joint='curve')


def poly(points, color):
    draw.polygon(scaled(points), color)


def rect(x, y, w, h, color):
    draw.rectangle((round(x*S), round(y*S), round((x+w)*S)-1, round((y+h)*S)-1), color)


def oval(x, y, rx, ry, color):
    draw.ellipse(scaled([(x-rx, y-ry), (x+rx, y+ry)]), color)


def grass():
    # Coarse patches, shorter cut marks and fine grain, all from the same seed.
    layers = []
    for w, h, intensity in [(24, 23, 5), (180, 180, 5), (640, 590, 6), (W, H, 5)]:
        layer = Image.new('L', (w, h))
        layer.putdata([rng.randint(128-intensity, 128+intensity) for _ in range(w*h)])
        layers.append(layer.resize((W, H), Image.Resampling.BICUBIC).tobytes())
    texture = [sum(values)-512 for values in zip(*layers)]
    turf = Image.new('RGB', (W, H))
    pixels = turf.load()
    for y in range(134, 660):
        t = (y-171)/445
        width = 1010+144*t
        vertical = 1-(t-.38)**2*1.45
        for x in range(W):
            u = (x-640)/width+.5
            stripe = u*14
            light = vertical - 1.8*(u-.5)**2
            grain = texture[y*W+x] + 1.4*sin(t*23)
            if int(stripe+14) % 2:
                grain += 4 if stripe % 1 < .02 else 0
                r, g, b = 57, 145, 46
            else:
                r, g, b = 29, 125, 51
            pixels[x, y] = (round(r+66*light+grain), round(g+46*light+grain),
                            round(b+6*light+grain*.42))
    image.paste(turf.resize(image.size, Image.Resampling.BICUBIC))
    for _ in range(48500):
        x, y = rng.randrange(W), rng.randrange(140, 655)
        tint = rng.choice([(10, 78, 47, 27), (239, 255, 128, 31), (243, 252, 151, 22)])
        line([(x, y), (x+rng.randrange(1, 5), y)], tint)
        if rng.randrange(6) == 0:
            line([(x+1, y), (x+rng.randrange(-1, 3), y-rng.randrange(1, 3))], tint)
            line([(x+2, y), (x+3, y-1)], tint)

    # Narrow service lane outside the grass, disappearing behind the goals.
    for side in (-1, 1):
        def edge(d, y):
            return 640+side*((1010+144*(y-171)/445)/2+d), y

        for d, color in [(68, '#367746'), (72, '#a9d79b'), (74, '#224f56'),
                         (78, '#528488'), (81, '#33636d'), (101, '#244752')]:
            poly([edge(d, 140), edge(150, 140), edge(150, 620), edge(d, 620)], color)
        for y in range(150, 550, 27):
            line([edge(74, y), edge(101, y)], '#214654', 2)
            line([edge(74, y+1), edge(101, y+1)], '#73a3a2')
            for dy in (5, 10, 15, 20):
                line([edge(82, y+dy), edge(97, y+dy)], '#254a59', 2)
                line([edge(82, y+dy+1), edge(97, y+dy+1)], '#42747c')
        for d, color in [(104, '#709098'), (107, '#102837'), (113, '#426378')]:
            line([edge(d, 144), edge(d, 355)], color, 2)
        for y in (163, 235, 307):
            poly([edge(107, y), edge(125, y), edge(129, y+9), edge(107, y+9)], '#102737')
            line([edge(108, y), edge(125, y)], '#658092', 2)
    for y in range(143, 166):
        rect(0, y, W, 1, (7, 47, 53, int(150*((166-y)/23)**2)))
    for y in range(617, 657):
        rect(0, y, W, 1, (6, 45, 55, int(150*((y-617)/40)**2)))


RED = ('#ab2445', '#eb3941', '#ff6b52')
BLUE = ('#1e4196', '#2476d4', '#43b8fb')


def supporter(x, y, colors):
    skin = rng.choice(['#fab97c', '#ffda9e', '#d68c5c', '#ffcc91', '#ac674f'])
    hair = rng.choice(['#241d33', '#362635', '#754437', '#e29940', '#433547', '#1b2035'])
    jersey = rng.choice([*colors, colors[1], colors[1], '#ffecc0', '#f6fbef', '#354067', '#ffbd43'])
    pose = rng.randrange(10)
    if pose < 4:
        for dx in (-1, 1):
            hand = x+dx*rng.randint(5, 8)
            line([(x+dx*3, y+6), (hand, y+2), (hand, y-5)], '#20233a', 3.5)
            line([(x+dx*3, y+6), (hand, y+2), (hand, y-5)], skin, 2)
            rect(hand-1, y-6, 3, 3, skin)
        if pose == 0:
            rect(x-9, y-7, 18, 3, colors[1])
            for dx in (-8, -5, 4, 7):
                rect(x+dx, y-7, 1, 3, '#fff3d3')
    rect(x-5, y+4, 11, 8, '#16243b')
    rect(x-4, y+4, 9, 7, jersey)
    rect(x-3, y+4, 7, 1, '#ffffff80')
    rect(x+2, y+5, 3, 6, '#21103547')
    rect(x-4, y-2, 9, 5, '#19243c')
    rect(x-3, y-3, 7, 7, hair)
    rect(x-2, y-1, 5, 5, skin)
    rect(x-3, y-2, rng.randint(3, 6), 2, hair)
    rect(x-2, y-3, 3, 1, '#fff6c843')
    for dx in (-1, 1):
        rect(x+dx, y+1, 1, 1, '#40243b')
    if pose in (6, 7):
        rect(x-3, y-4, 7, 3, colors[1])
        rect(x-4, y-2, 9, 1, colors[2])


def flag(x, y, size, direction, colors, checked):
    # Fabric and stripes share a wavy silhouette and alternating folds.
    line([(x-direction*7, y+size), (x, y-2)], '#1d2842', 3)
    line([(x-direction*7, y+size), (x, y-2)], '#ffedba', 1.5)

    def cloth(i, j):
        t = i/size
        return (x+direction*(i-j*.09), y+j+size*(.08*sin(7*t)-.1*t))

    for i in range(size):
        fold = .4+.4*cos(7*i/size+.5)
        for row in range(4):
            pale = (row+i*7//size) % 2 if checked else row == 1
            start, end = row*size*.14, (row+1)*size*.14
            line([cloth(i, start), cloth(i, end)], '#fff7df' if pale else colors[1], 1.5)
        line([cloth(i, 0), cloth(i, size*.56)], (25, 18, 65, round(130*fold)), 1)
    line([cloth(i, 0) for i in range(size)], colors[2], 1.5)
    line([cloth(i, size*.56) for i in range(size)], '#1f203a85', 1.5)


def stands():
    rect(0, 0, W, 146, '#16223c')
    for y in range(0, 120, 13):
        rect(0, y, W, 2, '#617187')
        rect(0, y+2, W, 5, '#39425b')
    for row in range(11):
        for x in range((row%2)*6, W+6, 12):
            supporter(x+rng.randint(-2, 2), 7+row*11+rng.randint(-3, 2), RED if x<640 else BLUE)
        if row in (3, 6):
            rect(0, row*11+12, W, 3, '#24304b')
            rect(0, row*11+12, W, 1, '#8fa6ac')
    for x in (96, 352, 640, 928, 1184):
        def stair(dx, y):
            return x+(x-640)*(y-125)*.0004+dx*(1+y*.003), y

        poly([stair(-13, 0), stair(13, 0), stair(13, 130), stair(-13, 130)], '#37445e')
        for y in range(0, 130, 6):
            line([stair(-10, y), stair(10, y)], '#8494a3', 3)
            line([stair(-10, y+2), stair(10, y+2)], '#516177', 1)
        for side in (-1, 1):
            for y in range(0, 128, 16):
                a, b = stair(11*side, y)
                line([(a, b), (a, b+11)], '#243344', 3)
            line([stair(11*side, -5), stair(11*side, 130)], '#22273d', 4)
            line([stair(11*side, -5), stair(11*side, 130)], '#bccac6', 2)
    for y in range(110):
        rect(0, y, W, 1, (9, 22, 51, round(213*((110-y)/110)**.8)))

    # Roof truss and inset banks of lamps, kept in shadow under the score overlay.
    rect(0, 0, W, 22, '#101d32')
    for x in range(0, W, 64):
        line([(x, 0), (x+32, 20), (x+64, 0)], '#465b73', 4)
        rect(x, 1, 4, 22, '#283951')
    rect(0, 20, W, 5, '#273c55')
    rect(0, 20, W, 1, '#677991')
    for x in range(32, W, 128):
        rect(x, 23, 64, 8, '#142139')
        for offset in range(3, 62, 6):
            rect(x+offset, 24, 4, 3, '#b6d9eb')
        poly([(x+2, 26), (x+62, 26), (x+82, 78), (x-18, 78)], '#b8edff0c')
    for x, y, size, d, check in [(58, 81, 35, -1, False), (142, 51, 60, 1, False),
                                 (302, 73, 47, -1, True), (403, 66, 40, 1, False),
                                 (560, 54, 56, -1, False), (733, 58, 51, 1, True),
                                 (880, 67, 42, -1, False), (971, 52, 57, 1, False),
                                 (1144, 73, 41, -1, True), (1224, 82, 35, 1, False)]:
        flag(x, y, size, d, RED if x<640 else BLUE, check)

    # Front rail, plain segmented boards and folds in the hanging scarves.
    rect(0, 122, W, 23, '#142b42')
    rect(0, 120, W, 2, '#c3cfcd')
    for x in range(0, W, 32):
        rect(x, 120, 3, 9, '#8798a5')
    for x in range(0, W, 80):
        rect(x+1, 129, 78, 13, '#93adbc')
        rect(x+1, 129, 78, 9, '#d5e2de')
        rect(x+1, 129, 78, 2, '#f7f9e5')
        for dx in (3, 74):
            rect(x+dx, 133, 2, 2, '#778d9b')
    for x in (10, 192, 383, 532, 688, 834, 1026, 1208):
        colors = RED if x<640 else BLUE
        for i in range(62):
            dy = round(4*sin(pi*i/62))
            rect(x+i, 118+dy, 1, 22, '#192541')
            rect(x+i, 118+dy, 1, 20, '#fff5d9' if i//9%2 else colors[1])
            rect(x+i, 118+dy, 1, 2, '#ffffd754')
            rect(x+i, 120+dy, 1, 18, (13, 15, 58, round(42+40*sin(i*.51))))

    # Recessed central entrance, with a short apron on the grass.
    poly([(589, 142), (691, 142), (702, 153), (580, 153)], '#13384568')
    for inset, color in [(0, '#1a2a43'), (3, '#92acb8'), (6, '#526980'), (10, '#132339')]:
        x, y = 588+inset, 87+inset
        poly([(x, 146), (x, y+10), (x+11, y), (1269-x, y),
              (1280-x, y+10), (1280-x, 146)], color)
    for inset in (0, 7, 13):
        x = 600+inset
        line([(x, 145-inset), (x, 107+inset), (x+8, 100+inset),
              (1272-x, 100+inset), (1280-x, 107+inset), (1280-x, 145-inset)], '#354e62', 2)
    for side in (-1, 1):
        x = 640+side*46
        rect(x-2, 110, 4, 32, '#293e52')
        rect(x-2, 111, 4, 16, '#eaac47')
        for y in (132, 138):
            rect(x-1, y, 2, 2, '#aec1c5')
        line([(640+side*39, 124), (640+side*24, 122)], '#96afab', 1.5)
        line([(640+side*39, 124), (640+side*39, 143)], '#6f8797', 2)
    poly([(615, 130), (665, 130), (688, 150), (592, 150)], '#596d79')
    for y in range(131, 150, 4):
        rect(615-(y-130), y, 50+2*(y-130), 2, '#344557')
    rect(605, 95, 70, 2, '#defffc')


def markings():
    chalk = '#faffec'

    def mark(points):
        path = [project(u, v) for u, v in points]
        line([(x, y+.8) for x, y in path], '#23562658', 4)
        line(path, chalk, 3)

    def arc(u, v, radius, start, end):
        n = max(12, round(30*(end-start)))
        mark([(u+radius*cos(start+(end-start)*i/n), v+radius*sin(start+(end-start)*i/n))
              for i in range(n+1)])

    mark([(0, 0), (1000, 0), (1000, 600), (0, 600), (0, 0)])
    mark([(500, 0), (500, 600)])
    arc(500, 300, 90, 0, 2*pi)
    oval(*project(500, 300), 5, 3.5, chalk)
    for u, side in [(0, 1), (1000, -1)]:
        for depth, top in [(158, 114), (55, 183)]:
            x = u+depth*side
            mark([(u, top), (x, top), (x, 600-top), (u, 600-top)])
        center, angle = (0 if side == 1 else pi), acos((158-106)/90)
        arc(u+106*side, 300, 90, center-angle, center+angle)
        oval(*project(u+106*side, 300), 4, 3, chalk)
        for v in (0, 600):
            start = (0 if side==1 else pi/2) if v==0 else (1.5*pi if side==1 else pi)
            arc(u, v, 14, start, start+pi/2)
            x, y = project(u, v)
            h = 25 if v==0 else 32
            poly([(x-2, y), (x+2, y), (x+12, y+9)], '#13493675')
            line([(x, y), (x, y-h)], '#735535', 3)
            line([(x-.5, y), (x-.5, y-h)], '#fff6c5', 2)
            poly([(x, y-h), (x-17*side, y-h+4), (x, y-h+12)], '#c52e27')
            poly([(x, y-h), (x-17*side, y-h+4), (x, y-h+7)], '#ffbe28')


def goal(u, side):
    # The post feet are on the goal line. Even the raised bar leans outwards.
    a, b = project(u, 221), project(u, 379)

    def offset(p, depth, height):
        return p[0]+depth*side, p[1]-height

    c, d = offset(a, 51, 0), offset(b, 51, 0)
    e, f = offset(a, 8, 24), offset(b, 8, 24)
    g, h = offset(a, 42, 19), offset(b, 42, 19)
    poly([a, c, offset(d, 7, -8), offset(b, 5, -9), b], '#0f413e80')
    line([c, d, b], '#c1ceca', 2)

    def net(p, q, r, s, columns, rows, shade):
        poly([p, q, r, s], shade)
        for start, end, opposite, other, count in [(p, q, s, r, columns), (q, r, p, s, rows)]:
            for i in range(count+1):
                line([mix(start, end, i/count), mix(opposite, other, i/count)], '#ebfffee0', 1)

    net(c, d, h, g, 22, 4, '#598f9eb0')
    net(a, c, g, e, 8, 4, '#aaccca5f')
    net(e, f, h, g, 22, 7, '#abcacb65')
    net(b, d, h, f, 8, 4, '#92b7c484')
    line([a, c, g, h, d, b], '#dae9de', 2)
    line([g, e], '#f7ffff', 2)
    line([h, f], '#f7ffff', 2)
    line([a, e, f, b], '#395769', 6)
    line([a, e, f, b], '#c0d5df', 5)
    line([a, e, f, b], '#ffffff', 3)


def foreground():
    rect(0, 649, W, 71, '#112235')
    rect(0, 647, W, 2, '#627e85')
    for row, ink in enumerate(('#1c3144', '#0d192e')):
        for x in range(0, W, 35):
            y = rng.randint(658, 678)+row*27
            x += rng.randrange(-8, 9)
            r = rng.randint(10, 14)
            oval(x, y, r, r+2, ink)
            for dx in (-1, 1):
                oval(x+dx*r, y+2, 2, 4, ink)
            if rng.randrange(4) == 0:
                rect(x-11, y-9, 28, 4, ink)
            else:
                for dx in range(-9, 9, 4):
                    oval(x+dx, y-r+abs(dx)*.46, 4, rng.randint(3, 6), ink)
            rect(x-7, y+9, 14, 11, ink)
            oval(x, y+30, 24, 15, ink)
            pose = rng.randrange(10)
            if pose > 5:
                continue
            for dx in (-1, 1) if pose < 2 else (rng.choice([-1, 1]),):
                hand = x+dx*(24 if pose==0 else rng.randint(16, 36))
                top = y-(21 if pose==0 else rng.randint(12, 26))
                elbow = x+dx*rng.randint(20, 32)
                line([(x, y+27), (elbow, y+7)], ink, 13)
                oval(elbow, y+7, 6, 6, ink)
                line([(elbow, y+7), (hand, top)], ink, 8)
                oval(hand, top, 6, 6, ink)
                oval(hand-5*dx, top+1, 2, 4, ink)
                if pose > 2:
                    for i in range(-2, 2):
                        line([(hand+2*i, top), (hand+4*i, top-rng.randint(7, 12))], ink, 2.5)
            if pose == 0:
                rect(x-32, y-24, 64, 9, ink)
                rect(x-32, y-23, 64, 4, '#522944' if x<640 else '#244671')
                for dx in (-32, 27):
                    rect(x+dx, y-24, 5, 16, ink)


if __name__ == '__main__':
    grass()
    stands()
    markings()
    goal(0, -1)
    goal(1000, 1)
    foreground()
    image.resize((W, H), Image.Resampling.LANCZOS).save(OUT)
