"""Rebuild edges hidden by the original HUD before laying out the wide club map."""
from random import Random
from PIL import Image, ImageDraw, ImageFilter


def header(hd):
    # Rebuild the bar behind both icons. Leave the original portrait coordinates
    # intact: home.gd also samples (112,76,148,148) for the friends strip.
    top = Image.new('RGBA', (2300,230))
    top.paste(hd.crop((0,0,2300,155)))
    for a,b,src in [(0,289,48),(2100,2300,2108)]:
        top.paste(hd.crop((src,0,src+1,155)).resize((b-a,155)),(a,0))
    # Blend the bevel into the untouched centre instead of leaving vertical cuts.
    fade=Image.linear_gradient('L').rotate(90).resize((60,100))
    top.paste(hd.crop((48,0,49,100)).resize(fade.size),(289,0),fade.transpose(Image.Transpose.FLIP_LEFT_RIGHT))
    # The card counter's green plus extends all the way to x=2039.
    top.paste(hd.crop((2108,0,2109,100)).resize(fade.size),(2040,0),fade)
    p = ImageDraw.Draw(top)
    p.rectangle((0,0,2299,19),'#23262c')
    p.line((0,19,2299,19),'#42454b',2)
    for inset,c in [(0,'#12151e'),(3,'#c0c6ce'),(5,'#535e6f'),(8,'#151a26')]:
        p.rounded_rectangle((101+inset,65+inset,270-inset,229-inset),9-inset,c)
    top.paste(hd.crop((112,76,260,224)),(112,76))
    # A complete, closed envelope, centred on the existing mail hit area.
    p.rounded_rectangle((2193,58,2276,117),7,'#0c0c11')
    p.rounded_rectangle((2198,62,2271,112),3,'#a2afbd')
    p.polygon([(2200,110),(2235,80),(2269,110)],'#edf1f4')
    p.line([(2199,109),(2235,80),(2270,109)],'#465363',3)
    p.polygon([(2198,63),(2271,63),(2239,96),(2231,96)],'#202635')
    p.polygon([(2199,63),(2270,63),(2235,93)],'#f9fcff')
    p.line([(2199,63),(2270,63)],'#ffffff',3)
    return top


def join_streets(city,hd,pad):
    # The old broad vertical crossfade cut straight through the three buildings.
    # Preserve their silhouettes. Only blend the asphalt beyond their curbs.
    def xy(points):
        return [((pad+x)*2,y*2) for x,y in points]

    def overlay():
        return Image.new('RGBA',city.size)

    def polygon(points,color):
        pen.polygon(xy(points),color)

    def line(points,color,width=1):
        pen.line(xy(points),color,width=round(width*2),joint='curve')

    def merge(radius):
        soft = layer.filter(ImageFilter.GaussianBlur(radius))
        city.paste(soft,(0,0),soft)

    # Build the service roads behind each parcel, not over its facade.
    layer=overlay()
    pen=ImageDraw.Draw(layer)
    polygon([(32,197),(213,333),(209,663),(66,695),(-30,561),
             (36,506),(-32,355),(10,302),(99,301)],'#20212a')
    polygon([(974,140),(1101,216),(1127,400),(1002,470),(1176,587),
             (1155,675),(922,680),(904,330)],'#21232c')
    merge(19)

    layer=overlay()
    pen=ImageDraw.Draw(layer)
    # Sidewalks, with a thin concrete lip and a darker gutter below.
    def curb(path,inside):
        polygon(path+inside,'#414552')
        line(path,'#171b23',13)
        line(path,'#777b84',8)
        line(path,'#a4a5aa',3)

    curb([(191,361),(107,300),(86,299),(8,330),(1,340),(1,352),
          (67,495),(69,511),(49,521),(43,529),(45,543),(131,663),(146,672)],[(210,677)])
    curb([(967,177),(1077,248),(1104,364),(1099,379),(1085,390),
          (943,461),(906,455)],[(898,220)])
    curb([(903,498),(953,479),(977,479),(993,484),(1129,576),
          (1138,586),(1141,605),(1127,644),(1055,677)],[(885,679)])
    for x,y,dx,dy in [(-9,395,13,27),(13,443,13,27),(36,492,6,12),
                      (35,583,17,23),(65,625,17,23),(1029,442,27,-14),
                      (1080,416,27,-14)]:
        line([(x,y),(x+dx,y+dy)],'#747683',2)
    # Narrow planted beds break up the pavement around the tower.
    rng=Random(36)
    def hedge(x,y,dx,dy,count):
        end=(x+dx*(count-1),y+dy*(count-1))
        for width,c in [(23,'#242c37'),(19,'#707a82'),(15,'#252e27')]:
            line([(x,y),end],c,width)
        for i in range(count):
            u,v=x+i*dx,y+i*dy
            for j,c in enumerate(['#101f26','#1c392b','#33552a','#50772d','#6a872e']):
                for _ in range(3):
                    a=u+rng.randrange(-5,6)
                    b=v-j*3+rng.randrange(-3,4)
                    r=8-j
                    pen.ellipse(xy([(a-r,b-r),(a+r,b+r)]),c)
    for i in range(4):
        line([(1034,268+i*28),(1068+i*6,294+i*24)],'#353d48',2)
    hedge(1024,243,7,4,6)
    hedge(1063,276,2,10,8)
    hedge(1036,391,8,-4,7)
    hedge(1099,599,0,9,4)
    hedge(70,536,6,9,5)
    merge(1.8)

    # Follow the original roof, fence and road contours. The icons on the source
    # are left out: the game positions them independently for every aspect ratio.
    edge=[(143,87),(138,112),(101,137),(102,174),(87,219),(125,267),(147,287),
          (157,305),(108,310),(122,370),(110,399),(113,450),(117,506),
          (119,537),(139,583),(159,627),(155,667),(1000,667),
          (1088,632),(1105,591),(1070,572),(1041,558),(1038,527),
          (986,489),(948,469),(930,455),(1017,408),(1024,350),
          (1037,303),(1007,291),(1011,229),(1021,207),(1040,157),(1040,82)]
    mask=Image.new('L',city.size)
    ImageDraw.Draw(mask).polygon(xy(edge),255)
    original=Image.new('RGB',city.size)
    original.paste(hd,(pad*2,0))
    city.paste(original,(0,0),mask.filter(ImageFilter.GaussianBlur(3)))

    layer=overlay()
    pen=ImageDraw.Draw(layer)
    # Warehouse west wall, including the part obscured by the old activity icons.
    polygon([(24,356),(111,413),(119,511),(153,624),(94,558),(68,480)],'#141e34')
    polygon([(39,374),(105,431),(119,515),(65,461)],'#29435e')
    polygon([(43,386),(97,439),(105,487),(60,452)],'#477691')
    for i in range(3):
        x,y=48+i*16,400+i*15
        polygon([(x,y),(x+11,y+11),(x+17,y+44),(x+6,y+34)],'#1c3149')
        line([(x+2,y+4),(x+11,y+13)],'#79a7ba',3)
    polygon([(74,464),(118,510),(131,539),(88,500)],'#213555')
    polygon([(76,472),(119,517),(154,627),(92,554)],'#162338')
    line([(94,555),(155,627)],'#596373',3)
    line([(108,519),(121,572),(139,595)],'#32415b',5)
    polygon([(85,443),(106,461),(117,515),(98,509)],'#8f5234')
    polygon([(91,449),(102,461),(112,511),(101,507)],'#e29546')
    # Continue the blue rim around the glazed arched skylight.
    polygon([(21,345),(100,309),(93,339),(120,382),(130,405),(104,429),
             (92,432),(23,370)],'#142343')
    polygon([(22,348),(82,322),(119,375),(96,416)],'#253e6e')
    polygon([(32,346),(87,322),(111,357),(117,390),(95,410)],'#121c37')
    for i in range(4):
        x=32+8*i
        line([(x,350-i*3),(94+i*4,411-i*6)],'#2b4072',4)
    line([(25,356),(93,422)],'#597b94',4)
    line([(29,366),(93,430)],'#294663',6)
    polygon([(68,331),(91,315),(111,310),(119,310),(107,333),(143,364),
             (125,384),(113,400),(99,385)],'#3e4954')
    polygon([(73,331),(89,321),(124,365),(112,385)],'#a17044')
    polygon([(77,330),(88,324),(115,356),(108,366)],'#db9f5f')
    polygon([(91,319),(110,311),(143,353),(126,368)],'#d39a59')
    polygon([(96,320),(109,315),(130,340),(114,347)],'#edb568')
    line([(72,331),(89,319),(112,310),(131,308)],'#526073',3)
    line([(88,320),(124,367)],'#5c433b',4)
    line([(106,313),(143,352)],'#684238',3)
    line([(76,341),(112,391)],'#414659',4)
    line([(105,403),(115,381),(131,363),(146,354)],'#687084',4)
    line([(95,414),(112,401),(137,391)],'#182648',7)
    # Restore the last ridge of the clubhouse, hidden by the colour wheel.
    polygon([(1033,530),(1045,530),(1072,551),(1084,589),(1058,598),
             (1066,588),(1051,562)],'#161e42')
    polygon([(1033,534),(1044,531),(1068,553),(1080,588),(1066,591),
             (1059,576),(1051,554)],'#263b85')
    line([(1033,539),(1065,560),(1074,583)],'#354b9d',3)
    line([(1077,588),(1058,598)],'#6d6b84',4)
    merge(2.5)
    return city
