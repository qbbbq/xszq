"""Draw only the Q-style cut-in. No fonts or external artwork required."""
from math import cos, sin, tau, pi
from random import Random
from PIL import Image, ImageDraw
from seabreeze_art import ASSETS, LOOKS

INK = '#302843'
CREAM = '#fffdf1'
S = 3


def point(p):
    return tuple(round(x*S) for x in p)


class Cel:
    def __init__(self,w,h):
        self.im = Image.new('RGBA',(w*S,h*S))
        self.d = ImageDraw.Draw(self.im)

    def finish(self):
        return self.im.resize((self.im.width//S,self.im.height//S),Image.Resampling.LANCZOS)

    def oval(self,x,y,rx,ry,c,edge=None,lw=3):
        self.d.ellipse(point((x-rx,y-ry,x+rx,y+ry)),c,edge,round(S*lw))

    def box(self,x,y,w,h,r,c,edge=None,lw=3):
        self.d.rounded_rectangle(point((x,y,x+w,y+h)),round(S*r),c,edge,round(S*lw))

    def path(self,pts,c,w):
        self.d.line([point(p) for p in pts],c,round(S*w),joint='curve')
        for x,y in pts:self.oval(x,y,w/2,w/2,c)

    def poly(self,pts,c,edge=None,lw=3):
        self.d.polygon([point(p) for p in pts],c)
        if edge:self.path(pts+[pts[0]],edge,lw)

    def daisy(self,x,y,r):
        for col,scale in [(INK,.47),(CREAM,.35)]:
            for i in range(6):
                a=tau*i/6+0.2
                self.oval(x+r*.59*cos(a),y+r*.59*sin(a),r*scale,r*scale,col)
        self.oval(x,y,r*.36,r*.36,'#ffb545',INK,r*.08)


def lettering():
    # Rounded monoline strokes, independently timed in the player.
    glyphs=[
        [[(38,34),(38,70),(145,70),(145,34),(38,34)],[(73,36),(73,66)],[(109,36),(109,66)],
         [(72,79),(56,97),(32,110)],[(63,94),(141,94),(122,116),(89,134),(44,147)],[(60,112),(82,126)]],
        [[(31,52),(149,52)],[(62,32),(62,65)],[(118,32),(118,65)],[(64,77),(47,96),(27,108)],[(49,98),(49,147)],
         [(94,78),(94,133),(100,142),(139,142),(150,135),(150,123)],[(144,84),(117,101),(78,115)]],
        [[(32,35),(32,148),(148,148),(148,35),(32,35)],[(67,51),(73,61)],[(117,51),(109,61)],[(52,66),(128,66)],
         [(48,84),(132,84)],[(93,49),(84,75),(70,93),(49,106)],[(105,85),(118,97),(133,104)],
         [(79,100),(105,100),(104,113),(96,115)],[(74,106),(74,126),(82,130),(111,130),(118,123)]]]
    sheet=Image.new('RGBA',(600,200))
    for i,strokes in enumerate(glyphs):
        tile=Cel(200,200)
        for width,dy,col in [(39,8,CREAM),(40,0,CREAM),(32,8,INK),(32,0,INK),(20,6,'#cf6449'),(20,0,'#ffad50'),(17,-2,'#ffdc62'),(12,-4,'#ffed91')]:
            if i==2 and width<=20:width-=4
            for path in strokes:tile.path([(x+10,y+6+dy) for x,y in path],col,width)
        for x,y in [(45,39),(51,39),(150,40)]:tile.oval(x,y,2.4,2,CREAM)
        sheet.paste(tile.finish(),(200*i,0))
    sheet.save(ASSETS/'wreath_bubble.png')


def meadow():
    c=Cel(1280,720)
    for y in range(720*S):
        t=min(1,y/(S*485))
        color=tuple(round(a+(b-a)*t) for a,b in zip((138,151,234),(254,226,217)))
        c.d.line((0,y,1280*S,y),color)
    for y in range(8,295,15):
        for x in range((y//15%2)*8,1280,15):
            r=2.7*(1-y/295)
            c.oval(x,y,r,r,'#bac1f9')
    for s in (-1,1):
        for dx,y,r in [(0,182,98),(91,237,85),(177,242,46),(225,278,54),(308,313,72),(407,303,39),(468,331,46)]:
            x=dx if s==1 else 1280-dx
            c.oval(x,y,r,r,'#f8f2ff')
            c.box(x-r,y,r*2,220,4,'#f8f2ff')
    c.oval(640,760,1160,455,'#e1ddfa')
    c.oval(640,922,1450,548,'#a4cdd3')
    c.oval(640,975,1440,581,'#c5edcd')
    c.oval(640,1003,1170,572,'#91d5bd')
    c.oval(640,1026,1044,563,'#b3e4be')
    rng=Random(76)
    for _ in range(100):
        x,y=rng.randint(0,1280),rng.randint(484,740)
        c.oval(x,y,rng.randint(2,15),2,rng.choice(['#97d8b5','#d8f6c1']))
    for x,y,r in [(46,625,17),(80,652,9),(187,691,15),(1243,604,13),(1139,664,16),(1110,693,9)]:
        c.oval(x-6,y+14,11,5,'#609d8b')
        c.oval(x+6,y+14,10,5,'#609d8b')
        c.daisy(x,y,r)
    c.finish().convert('RGB').save(ASSETS/'wreath_meadow.png')


def coffin():
    c=Cel(592,218)
    c.poly([(45,95),(550,95),(531,184),(478,201),(107,201),(61,185)],'#363451',INK,8)
    c.box(102,106,389,91,9,'#51476a',INK,5)
    c.box(117,126,360,61,6,'#342f50','#837095',4)
    c.poly([(21,88),(79,48),(167,30),(473,30),(568,81),(565,108),(491,125),(96,125),(24,108)],'#a26750',INK,8)
    c.poly([(21,88),(79,48),(167,30),(473,30),(568,81),(491,102),(96,102)],'#72628d',INK,6)
    c.poly([(50,84),(98,52),(174,42),(463,42),(539,78),(482,90),(102,90)],'#4c4365','#b4a1bf',4)
    c.path([(31,97),(99,113),(490,113),(558,92)],'#ffd478',8)
    for x in (155,296,437):
        c.box(x-32,145,64,28,8,INK,'#dea05b',5)
        c.box(x-37,139,74,15,7,'#ffdc83',INK,3)
        c.path([(x-26,144),(x+26,144)],CREAM,2)
    for x in (82,509):
        c.box(x-7,124,14,55,6,'#f7bd61',INK,3)
    for s in (-1,1):
        c.poly([(296,65),(296+s*80,34),(296+s*70,69),(296+s*21,70),(296+s*54,99),(296+s*31,96),(296+s*21,105)],'#27233e',INK,4)
        c.path([(296+s*19,64),(296+s*60,50)],'#675478',4)
    c.daisy(296,54,39)
    c.finish().save(ASSETS/'wreath_casket.png')


def player(i,k):
    c=Cel(192,224)
    hair,tone=LOOKS[i]
    dark,base,glint=[('#231f38','#433451','#766185'),('#512b34','#9e4742','#df7655'),('#80432e','#df8c37','#ffc95f'),('#191d38','#303658','#535f88'),('#36233c','#543459','#945979')][hair]
    skin=['#ffc190','#ffd2a2','#cc815b'][tone]
    u=k/15
    x=96
    # Planted shoes; flex at the knees, tuck arms, then lead with the head.
    for sign in (-1,1):
        c.path([(x+sign*13,158),(x+sign*(18+5*u),180),(x+sign*20,201)],INK,21)
        c.path([(x+sign*14,163),(x+sign*(18+5*u),180),(x+sign*20,198)],'#444565',11)
        c.box(x+sign*23-16,194,32,17,8,'#29283c',INK,4)
        c.path([(x+sign*22,199),(x+sign*27,199)],'#8d92ab',3)
    c.box(x-35,98+u*24,70,72-14*u,18,'#393951',INK,6)
    c.poly([(x-25,109),(x+25,109),(x,162+6*u)],CREAM,INK,4)
    c.poly([(x,117),(x-10,134),(x,150),(x+10,134)],'#44426a',INK,3)
    for s in (-1,1):
        c.path([(x+s*28,125+u*23),(x+s*36,149+u*15),(x+s*9,157+u*20)],INK,24)
        c.path([(x+s*28,125+u*23),(x+s*36,149+u*15),(x+s*9,157+u*20)],'#4b4860',14)
        c.oval(x+s*9,159+u*20,11,10,skin,INK,4)
        if s==1:c.path([(x+28,132+u*17),(x+41,129+u*17)],'#679cf5' if i>=7 else '#ff7275',6)
    c.daisy(96,148+u*24,17)
    y=73+u*34
    c.oval(x,y,68,61,dark,INK,6)
    for s in (-1,1):c.oval(x+s*(57+6*u),y+19-9*u,14,15,skin,INK,5)
    c.oval(x,y+12,59,48,skin,INK,5)
    if u<.85:
        for s in (-1,1):
            xx=x+s*26
            yy=y+22+32*u
            if u<.66:c.oval(x+s*39,yy+9,10,5,'#f28a80')
            c.path([(xx-9,yy),(xx-5,yy+3),(xx+4,yy+3),(xx+9,yy)],INK,5)
            c.path([(xx-6,yy-12-3*s),(xx+6,yy-12+3*s)],dark,4)
        if u<.6:c.path([(90,y+43+27*u),(96,y+40+27*u),(102,y+43+27*u)],INK,3)
    c.oval(x,y-20+23*u,64,37+18*u,base,dark,5)
    for j in range(5):
        cx=46+j*25
        top=y-21+u*32+4*cos(j*2+hair)
        end=y+4+7*sin(j+hair)+u*30
        c.poly([(cx-11,top),(cx+11,top),(cx+8,end),(cx-8,end+5)],base)
    for j in range(3):
        cx=56+29*j+hair*2
        yy=y-39+u*21+sin(j*3+hair)*6
        c.path([(cx-7,yy+3),(cx+1,yy),(cx+9,yy+1)],glint,7)
    if hair in (1,3):
        c.poly([(65,y-49),(69,y-70),(92,y-58),(110,y-66),(118,y-44)],base)
        c.path([(65,y-49),(69,y-70),(92,y-58),(110,y-66),(118,y-52)],INK,5)
    if hair==4:
        c.path([(37,y-6+u*34),(96,y+1+u*36),(155,y-6+u*34)],'#ffa449',10)
    return c.finish()


if __name__=='__main__':
    lettering()
    meadow()
    coffin()
    sheet=Image.new('RGBA',(192*16,224*14))
    for i in range(14):
        for k in range(16):sheet.paste(player(i,k),(192*k,224*i))
    sheet.save(ASSETS/'wreath_bow.png')
