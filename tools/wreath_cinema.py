"""Layered flowers, engraved title and moonlit nave for the wreath cut-in."""
from math import cos, sin, tau, pi, sqrt
from random import Random
from PIL import Image, ImageDraw, ImageFont, ImageFilter, ImageOps
import numpy as np
from seabreeze_art import ASSETS

rng = Random(501)
noise = np.random.default_rng(501)


def save(im, name):
    im.save(ASSETS / ('wreath_' + name + '.png'))


def mix(c, d, x):
    return tuple(round(a+(b-a)*x) for a,b in zip(c,d))


def flower():
    # Each petal has its own concave central fold and a narrow rim-lit edge.
    im = Image.new('RGBA', (1200,1200))
    draw = ImageDraw.Draw(im)
    for j in range(10):
        count = 47-3*j
        for i in range(count):
            a = tau*(i+rng.uniform(-.26,.26))/count+j*1.67
            length = (547-j*51)*rng.uniform(.91,1.055)
            width = (53-j*3.8)*rng.uniform(.6,1.16)
            curve = rng.uniform(-.16,.16)+.09
            fold = rng.uniform(-.55,.55)
            def pt(t,q):
                z = length*(.21+.79*t-.036*t**5*q*q)
                w = width*(.10+sin(pi*t*.88)**.64)
                side = q*w+curve*length*t**2+w*.28*sin(t*4+fold)
                return (600+z*cos(a)-side*sin(a),600+z*sin(a)+side*cos(a))
            top = mix((132,174,217),(255,253,224),.5-.5*sin(a+.45))
            for k in range(34):
                t=k/34
                for m in range(12):
                    q=m/6-1
                    light = (.18+.82*t**.9)*(.65+.32*abs(sin((q-fold)*2.1)))+.08*(q+1)
                    if m in (0,11):light+=.26
                    color=mix((8,22,56),top,min(1.0,light))
                    poly=[pt(t,q),pt(t,q+.18),pt(t+.033,q+.18),pt(t+.033,q)]
                    draw.polygon(poly,color)
            draw.line([pt(1,k/8-1) for k in range(17)],(255,255,243,235),2)
    for k in range(520):
        a = rng.random()*tau
        r = 66*sqrt(rng.random())
        x,y = 600+cos(a)*r,600+sin(a)*r
        draw.ellipse((x-5,y-5,x+5,y+5),'#8e4727')
        draw.ellipse((x-3,y-4,x+4,y+2),rng.choice(['#f8b858','#f7db88','#feefa8']))
    return im.resize((800,800),Image.Resampling.LANCZOS)


def title():
    # A rough, dry edge, dark bevel and two leaf-gold highlights.
    font=ImageFont.truetype('C:/Windows/Fonts/simkai.ttf',276)
    tiles=Image.new('RGBA',(960,320))
    for i,letter in enumerate('罗花圈'):
        mask=Image.new('L',(320,320))
        ImageDraw.Draw(mask).text((160,155),letter,anchor='mm',font=font,fill=255,stroke_width=4,stroke_fill=255)
        mask=mask.transform(mask.size,Image.Transform.AFFINE,(1,.15,-24,-.05,1,8),resample=Image.Resampling.BICUBIC)
        y,x=np.mgrid[:320,:320]
        f=noise.normal(0,1,(320,320))
        edge=np.array(mask.filter(ImageFilter.GaussianBlur(2)),float)
        a=np.clip((edge+f*32-106)*8,0,255)
        shine=0.35+0.58*np.cos(y*.024+x*.009-1.6)**6+.17*f
        shine+=np.clip(np.gradient(edge,axis=0)*.05,-.46,.65)
        data=np.dstack([187+shine*110,114+shine*132,42+shine*178,a])
        tiles.paste(Image.fromarray(np.uint8(data.clip(0,255))),(320*i,0))
    save(tiles,'gilded')


def nave(bloom):
    w,h=1600,900
    bg=Image.new('RGB',(w,h),'#060c1b')
    d=ImageDraw.Draw(bg)
    def line(points,col,width=1):d.line(points,col,width,joint='curve')
    def circle(x,y,r,col,width):d.ellipse((x-r,y-r,x+r,y+r),outline=col,width=width)
    for depth in range(5):
        r=293+depth*146
        for step,color in [(0,'#1b2b47'),(6,'#46617a'),(9,'#131d36'),(15,'#070d1d'),(25,'#977348'),(27,'#252638'),(36,'#0c1226')]:
            size=r+step
            d.arc((800-size,300-size,800+size,300+size),180,360,fill=color,width=5)
        for side in (-1,1):
            x=800+side*(r+32)
            for n in range(80):
                v=sin(n*.47)*.5+.5
                line([(x+n,300),(x+n,635)],mix((6,11,26),(41,47,63),v),1)
            for j in range(7):
                d.rectangle((x-10-j*2,300-j*6,x+90+j*2,303-j*6),fill='#17253a',outline='#695337')
            for k in range(3):
                xx=x-side*(52+k*54)
                y=103+k*34
                d.polygon([(xx-21,520),(xx-21,y+30),(xx,y),(xx+21,y+30),(xx+21,520)],'#233f62',outline='#9b875e')
                for row in range(y+39,520,26):
                    d.polygon([(xx-19,row),(xx,row-23),(xx+19,row),(xx,row+23)],fill=rng.choice(['#436f8f','#456381','#27436a','#213d61']),outline='#102039')
                    line([(xx-4,row),(xx+4,row)],'#dce8df',2)
                    line([(xx,row-6),(xx,row+6)],'#dce8df',2)
    for r in range(292,0,-1):circle(800,211,r,mix((116,161,182),(9,19,44),r/292),2)
    for r in (290,281,265,233,210,171,160,119,72,48):
        circle(800,211,r,'#0c1830',7)
        circle(800,211,r-1,'#968466',1)
    for k in range(32):
        a=tau*k/32
        def radial(r,angle=0):return 800+r*cos(a+angle),211+r*sin(a+angle)
        for rad,size in [(246,14),(186,16),(111,9)]:
            x,y=radial(rad)
            circle(x,y,size,'#141a32',4)
            circle(x,y,size-4,'#a1bdc8',2)
        if k%2==0:
            d.polygon([radial(72),radial(155,-.15),radial(226),radial(155,.15)],outline='#131a2d',width=6)
            d.polygon([radial(82),radial(155,-.11),radial(215),radial(155,.11)],outline='#b8c5bb',width=2)
    # Black velvet folds fall away from the luminous rose window.
    for side in [-1,1]:
        for j in range(32):
            for k in range(20):
                points=[]
                for y in range(0,610,4):
                    x=(218+j*17)*(max(0,1-y/490)**2)+(490+j*13)*(1-max(0,1-y/490)**2)+k
                    points.append((800+side*x,y))
                v=(.5+.5*sin(k*.305))**3*(1-.65*j/32)
                line(points,mix((5,7,17),(39,48,76),v),5)
                if j in (0,2,10,26) and k==19:line(points,'#987850',2)
    for n in range(6):
        y=478+n*25
        d.rectangle((0,y,1600,y+25),'#101322')
        line([(0,y),(1600,y)],'#a08056',2)
        line([(0,y+4),(1600,y+4)],'#405169',3)
    # Reflect the altar in the marble floor before adding drifting light.
    bg.paste(ImageOps.flip(bg.crop((0,353,1600,626))).point(lambda v:v*.42),(0,626))
    for i in range(8):
        y=626+i*i*6
        line([(0,y),(1600,y)],'#32303a')
    for x in range(-9,10):line([(800+x*94,626),(800+x*206,900)],'#383642')
    for pad,col in [(0,'#95754a'),(4,'#17192a'),(12,'#8e7250'),(15,'#141528')]:
        d.polygon([(650+pad,626),(950-pad,626),(1128-pad,900),(472+pad,900)],col)
    light=Image.new('RGB',bg.size)
    rays=ImageDraw.Draw(light)
    for i in range(67):
        x=rng.randint(558,1042)
        u=x+(x-810)*2.0
        rays.polygon([(x,0),(x+rng.randint(1,11),0),(u+rng.randint(8,51),600),(u,600)],rng.choice(['#1a2835','#0f202c','#10202b']))
    light=light.filter(ImageFilter.GaussianBlur(7))
    shine=Image.new('RGB',bg.size)
    candle=ImageDraw.Draw(shine)
    for side in (-1,1):
        for i in range(105):
            x=800+side*rng.randint(234,804)
            y=int(492+i*1.25)
            z=y-rng.randint(17,91)
            width=rng.randint(2,6)
            d.rectangle((x-width,z,x+width,y),'#907158')
            d.rectangle((x-width+1,z,x+width-2,z+8),'#ffd887')
            d.polygon([(x,z-18),(x-3,z-6),(x,z),(x+3,z-6)],'#fffdd1')
            candle.ellipse((x-9,z-15,x+9,z+4),'#ff9623')
            for k in range(13):
                yy=rng.randint(626,890)
                xx=x+(x-800)*(yy-626)/616+rng.gauss(0,5)
                line([(xx,yy),(xx+rng.randint(2,14),yy)],'#66513a')
        for x,y,r in [(409,555,42),(271,532,70),(55,539,104),(594,541,40)]:
            for i in range(22):
                s=int(r*rng.uniform(.36,1.15))
                f=bloom.resize((s,s),Image.Resampling.LANCZOS)
                bg.paste(f,(int(800+side*x+rng.gauss(0,r*.58)-s/2),int(y+rng.gauss(0,r*.31)-s/2)),f)
    y,x=np.mgrid[0:h,0:w]
    mist=np.exp(-((x-800)/478)**2-((y-204)/330)**2)
    rim=np.clip(1.06-((x-800)/1020)**2-((y-435)/795)**2,.18,1)
    rgb=np.array(bg,float)+np.array(light,float)+np.array(shine.filter(ImageFilter.GaussianBlur(13)),float)
    rgb=rgb*rim[:,:,None]+mist[:,:,None]*[29,52,66]+noise.normal(0,1.6,(h,w,1))
    save(Image.fromarray(np.uint8(rgb.clip(0,255))),'nave')


if __name__=='__main__':
    petals=flower()
    save(petals,'chrysanthemum')
    title()
    nave(petals)
