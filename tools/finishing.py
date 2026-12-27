"""Finishing poses. Frame 4 shares the normal kick / save contact points."""
from PIL import Image
from seabreeze_art import ASSETS, LOOKS, KEEPERS, CELL, PIVOT, Brush, Pose, add, check_pose, keys, player, pose

BANK = ('drive', 'place', 'fly')


def motion(name, k, keeper):
    def base(n):
        return pose('save' if name == 'fly' else 'kick', n, keeper)
    if name == 'drive':
        wind = Pose((0,-10),(5,-16),(7,-22), ((1,-6,-1,-1),(-5,-8,-11,-12)), ((5,2,9,0),(-6,1,-12,-2)), -1)
        strike = Pose((0,-10),(-4,-16),(-2,-22), ((1,-6,-1,-1),(6,-8,9,-4)), ((6,1,12,-2),(-4,1,-9,4)), 1)
        sweep = Pose((0,-11),(-5,-17),(-3,-23), ((1,-6,-1,-1),(6,-13,12,-17)), ((5,2,11,1),(-5,2,-10,6)), 1)
        return keys(k,(0,base(0)),(2,wind),(3,base(3)),(4,strike),(6,sweep),(8,base(7)),(11,base(11)))
    if name == 'place':
        tuck = Pose((0,-9),(2,-16),(4,-22), ((-2,-6,-4,-1),(4,-7,0,-4)), ((4,3,8,5),(-5,1,-10,0)), -1)
        strike = Pose((0,-9),(3,-16),(5,-22), ((-2,-6,-4,-1),(5,-6,9,-4)), ((4,2,7,4),(-6,1,-12,0)), -1)
        sweep = Pose((0,-9),(4,-15),(6,-20), ((-2,-6,-4,-1),(6,-7,11,-5)), ((4,3,7,5),(-5,2,-10,1)), -1)
        return keys(k,(0,base(0)),(2,tuck),(4,strike),(6,sweep),(9,base(10)),(11,base(11)))
    launch = Pose((-2,-11),(4,-16),(8,-20), ((-7,-7,-10,-1),(-5,-11,-11,-8)), ((6,-3,11,-7),(6,2,11,1)))
    flight = Pose((-3,-13),(5,-14),(10,-16), ((-10,-12,-17,-10),(-9,-15,-15,-19)), ((7,-2,13,-5),(6,3,13,3)))
    fall = Pose((-4,-7),(4,-8),(9,-10), ((-10,-6,-16,-5),(-9,-10,-15,-14)), ((7,-1,13,-4),(6,3,12,4)))
    return keys(k,(0,base(0)),(1,base(1)),(3,launch),(4,flight),(5,flight),(6,fall),(8,base(8)),(11,base(11)))


def draw():
    w,h = CELL
    sheet = Image.new('RGB',(36*w,14*h))
    for a,name in enumerate(BANK):
        for i in range(len(LOOKS)):
            for k in range(12):
                p = motion(name,k,i in KEEPERS)
                check_pose(p,(name,i,k))
                tile = Image.new('RGB',(w+24,h+24))
                player(Brush(tile,add(PIVOT,12,12)),i,p,'save' if name=='fly' else 'kick',k)
                l,t,r,b = tile.getbbox()
                assert min(l,t)>=12 and r<=w+12 and b<=h+12,(name,i,k,tile.getbbox())
                if k==4:
                    if name=='fly':
                        assert p.palms()==((18,-19),(18,-11))
                        if i in KEEPERS:
                            for x,y in p.palms():assert tile.getpixel(add(PIVOT,x+12,y+12))==(237,250,255)
                    else:
                        assert p.toe()==(12,-4) and any(tile.getpixel(add(PIVOT,24,8)))
                sheet.paste(tile.crop((12,12,w+12,h+12)),((a*12+k)*w,i*h))
    sheet.putalpha(sheet.convert('L').point([0]+[255]*255))
    return sheet


if __name__=='__main__':
    draw().save(ASSETS/'finishing.png')