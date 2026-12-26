"""Original pixel scenery for the silent wreath cut-in. Run with Pillow."""
from math import cos, sin, pi, tau
from random import Random
from PIL import Image, ImageDraw, ImageFilter, ImageChops
from seabreeze_art import ASSETS

rand = Random(2026)
W, H = 640, 360
bg = Image.new('RGB', (W, H), '#100e24')
d = ImageDraw.Draw(bg)
gold, light, shade = '#a66f47', '#ffd78b', '#533642'


def disc(x, y, r, color):
    x, y = round(x), round(y)
    d.ellipse((x-r, y-r, x+r, y+r), color)


def glow(im, x, y, radius, color):
    bloom = Image.new('RGB', im.size)
    ImageDraw.Draw(bloom).ellipse((x-radius, y-radius, x+radius, y+radius), color)
    return ImageChops.add(im, bloom.filter(ImageFilter.GaussianBlur(radius*.77)))


def stone(x, y, w, h):
    d.rectangle((x, y, x+w, y+h), '#120e23')
    for pad, col in enumerate(('#645372', '#342a50', '#241d3c')):
        d.rectangle((x+pad, y+pad, x+w-pad, y+h-pad), col)
    d.line((x+2, y+1, x+w-2, y+1), gold)
    d.line((x+w//4, y+1, x+w//2, y+1), light)


def petals(x, y, r, colors):
    disc(x, y, r, colors[0])
    for layer, n in enumerate((11, 8, 6)):
        for i in range(n):
            angle = tau*i/n+layer*.6
            a = r*(.93-.23*layer)*rand.uniform(.82, 1.12)
            dx, dy = a*cos(angle), a*sin(angle)
            d.line((x+dx*.4, y+dy*.4, x+dx, y+dy), colors[layer+1], max(1, r//3))
            d.point((x+dx, y+dy-1), colors[-1])
    disc(x, y, max(1, r//5), '#efb655')
    d.point((x, y-1), '#fff9b2')


def bouquet(x, y, width, height, count):
    for i in range(count*4):
        a = rand.uniform(pi, tau)
        dx, dy = width*cos(a)*rand.random(), height*sin(a)*rand.random()
        d.polygon([(x, y), (x+dx*.6-3, y+dy*.6), (x+dx, y+dy), (x+dx*.6+2, y+dy*.7)],
                  rand.choice(['#204153', '#3a716e', '#29515e', '#163141']))
    for i in range(count):
        a, rad = rand.uniform(pi, tau), rand.uniform(.1, .84)
        petals(round(x+width*rad*cos(a)), round(y+height*rad*sin(a)), rand.randint(3, 6), whites if i%3 else purple)


whites = ('#475874', '#849bb3', '#d2e3e1', '#f9f5de', '#ffffff')
purple = ('#372251', '#674083', '#9770c1', '#d4a2f2', '#ffe4ff')
for x in range(0, W, 20):
    for y in range(0, 200, 9):
        d.rectangle((x, y, x+18, y+7), rand.choice(['#221c38', '#1b1932', '#201933']))

# Lancet windows, leaded glass and tracery.
for x in [66, 201, 320, 439, 574]:
    for r, col in [(50,'#080820'), (47, '#5d4a72'), (44, '#312a55'), (41,'#a97c62'), (40,'#191632'), (34,'#4b4080')]:
        d.polygon([(x-r,190),(x-r,31),(x-r*.63,4),(x,-25),(x+r*.63,4),(x+r,31),(x+r,190)],col)
    for k in range(3):
        cx = x+21*(k-1)
        d.rectangle((cx-10,26,cx+10,179),'#211c40')
        for y in range(30,172,16):
            d.polygon([(cx-9,y),(cx,y-7),(cx+9,y),(cx,y+7)],rand.choice(['#7663b2','#4d4d9e','#497394','#8262a6']))
            d.line((cx-6,y,cx,y-5,cx+6,y),'#a6b0ea')
            disc(cx,y,2,'#b4daf0' if y%32==14 else '#dda8bc')
    for r,col in [(31,'#161434'),(28,gold),(27,'#36254d'),(25,'#18193e')]:disc(x,33,r,col)
    for k in range(10):
        a=tau*k/10
        disc(x+17*cos(a),33+17*sin(a),6,'#605799')
        disc(x+17*cos(a),33+17*sin(a),4,'#acd3e9')
    for r,col in [(12,'#19142b'),(10,gold),(8,'#49375d'),(6,'#c9ccff')]:disc(x,33,r,col)
for x in [2,134,259,381,506,638]:
    for offset, col in [(-19,'#0c0c1b'),(-17,'#554563'),(-15,'#32274a'),(-13,'#1c1834'),(-8,'#392f54'),(-6,'#524064'),(-4,'#241833'),(4,'#362650'),(10,'#6d5277'),(12,'#211934'),(16,'#a88066'),(17,'#130e25')]:
        d.rectangle((x+offset,0,x+19,213),col)
    for pad,y,h in [(23,41,8),(20,50,6),(19,149,7),(23,157,10),(26,168,24),(29,193,12)]:stone(x-pad,y,pad*2,h)
    for y in (69,123):
        d.polygon([(x,y-11),(x+5,y),(x,y+11),(x-5,y)],gold)
        d.polygon([(x,y-8),(x+3,y),(x,y+8),(x-3,y)],'#46325c')
        disc(x,y,1,light)

# Velvet swags with paired golden cords, folds and tassels.
for side in (1,-1):
    def mirror(x):return x if side==1 else W-1-x
    for j in range(10):
        x0 = 304-j*9
        for k,col in enumerate(['#100c20','#201231','#311946','#522463','#83407d','#48215b','#281239','#140e23']):
            points=[]
            for y in range(205):
                t=min(1,y/119)
                x=(x0-k*2)*(1-t**1.6)+(17+j*2)*t**1.6 if y<120 else 17+j*2+(y-120)*(.54-.055*j)-k
                points.append((mirror(x),y))
            d.line(points,col,4)
        if j in (0,4,9):
            for delta,col in [(0,shade),(2,gold),(3,light)]:d.line([(x+side*delta,y) for x,y in points],col)
    d.rectangle((min(mirror(0),mirror(29)),0,max(mirror(0),mirror(29)),206),'#110e21')
    for x in range(12):
        d.line([(mirror(x*4+15*sin(y/80)),y) for y in range(207)],['#160e26','#48205a','#231238'][x%3],5)
    for y in [107,110,114]:d.line((mirror(0),y,mirror(52),y+7),gold,2)
    d.line((mirror(49),118,mirror(49),147),light)
    d.polygon([(mirror(49),136),(mirror(44),152),(mirror(54),152)],gold)

for i in range(4):
    stone(-4,185+i*13,648,13)
for x in [66,201,320,439,574]:bg=glow(bg,x,100,42,(23,26,65))
d=ImageDraw.Draw(bg)
for y in range(237,H):
    d.line((0,y,W,y),rand.choice(['#171327','#1c162e','#1e1833','#1a162c']))
for x in range(-10,11):d.line((320+x*56,237,320+x*119,360),'#524060')
for y in [237,247,263,288,327]:d.line((0,y,W,y),'#544260')
for i,col in [(0,'#080917'),(2,gold),(4,'#381733'),(8,shade),(9,light),(10,'#451832')]:
    d.polygon([(249+i,237),(391-i,237),(465-i,359),(175+i,359)],col)
for x in (75,150,228,412,490,565):
    for k in range(100):
        yy=rand.randrange(237,306)
        xx=x+(x-320)*(yy-237)/260+rand.gauss(0,12)
        d.line((xx,yy,xx+rand.randint(1,7),yy),rand.choice(['#533247','#755050','#3f2943']))
for y,w,h in [(184,76,9),(193,71,31),(223,82,9),(232,89,6)]:stone(320-w,y,2*w,h)
for x in [65,151,235,405,489,575]:
    bouquet(x,191 if x in (65,575) else 214,45,55,25)
    y=191 if x in (65,575) else 214
    for k in range(4):stone(x-24+k*3,y+k*5,48-6*k,6)
for x,y in [(94,199),(115,183),(184,219),(212,222),(428,222),(456,219),(525,183),(546,199)]:
    for dx in [-11,0,11]:
        h=rand.randint(14,31)+(10 if not dx else 0)
        xx=x+dx
        d.rectangle((xx-2,y-h,xx+2,y),'#edb575')
        d.line((xx-1,y-h,xx-1,y),'#fff5bf',2)
        d.polygon([(xx,y-h-11),(xx-2,y-h-3),(xx,y-h),(xx+2,y-h-4)],'#ffb34a')
        disc(xx,y-h-3,1,'#ffffdd')
        stone(xx-5,y-2,10,5)
    bg=glow(bg,x,y-29,16,(137,55,10))
    d=ImageDraw.Draw(bg)
bg=glow(bg,320,115,88,(44,36,75))
bg.save(ASSETS/'wreath_hall.png')

# Separate transparent layer so the wreath can unfurl around the target.
ring=Image.new('RGBA',(200,200))
d=ImageDraw.Draw(ring)
for r,col in [(76,'#0e1728'),(73,'#18333c'),(53,'#0b0d18'),(50,gold),(49,light),(48,shade),(46,light),(45,'#171321')]:disc(100,95,r,col)
for n in range(320):
    a=rand.random()*tau
    def pt(offset,r):return 100+cos(a+offset)*r,95+sin(a+offset)*r
    d.polygon([pt(0,65),pt(.05,75),pt(.03,rand.randint(78,88)),pt(-.05,77)],rand.choice(['#194447','#326464','#40836d','#586a55']))
for r,n,size in [(74,44,6),(56,35,6),(65,26,9)]:
    for i in range(n):
        a=tau*(i+.23)/n
        petals(round(100+r*cos(a)),round(95+r*sin(a)),size+rand.randint(-1,1),purple if i%5==0 and r!=65 else whites)
for s in [-1,1]:
    for j,col in [(0,gold),(1,'#0c0c1b'),(5,'#26243c'),(8,'#151323')]:
        d.polygon([(100+s*4,151),(100+s*(51-j),133+j),(100+s*(48-j),161-j),(100+s*13,155),(100+s*(42-j),194-j),(100+s*21,186),(100+s*16,197-j)],col)
    d.line((100,152,100+s*44,145),'#514669',2)
disc(100,152,9,shade)
disc(100,152,7,light)
disc(100,152,5,'#85375d')
disc(99,150,2,'#ffc6bf')
ring.save(ASSETS/'wreath_ring.png')
