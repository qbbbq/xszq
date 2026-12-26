"""Build widescreen assets from the supplied club art. No model needed at runtime."""
import argparse
import io
import random
from pathlib import Path
from zipfile import ZipFile

import numpy as np
from PIL import Image, ImageDraw, ImageFilter, ImageEnhance

from home_art import ASSETS, SOURCE, clean_header, clean_footer
from club_edges import join_streets, header
from clean_city_counter import restore_road
from button_art import clean_recommendation

PAD = 570


def point(x, y):
    return round((x+PAD)*2), round(y*2)


def district():
    """Draw the outer blocks at the same angle as the roads in the city crop."""
    rng = random.Random(28)
    canvas = Image.new('RGB', ((1150+2*PAD)*2, 1440), '#242735')
    pen = ImageDraw.Draw(canvas)

    def line(points, color, width=1):
        pen.line([point(*p) for p in points], color, width=round(width*2))

    def poly(points, color):
        pen.polygon([point(*p) for p in points], color)

    def tree(x, y):
        pen.ellipse((point(x-14, y-7), point(x+8, y+4)), '#161c26')
        line([(x, y), (x, y-16)], '#151a25', 3)
        for i in range(16):
            u, v = x+rng.randrange(-8, 9), y-10-i*0.83+rng.randrange(-4, 5)
            r = rng.randrange(3, 8)
            c = rng.choice(['#1d3b31','#183535','#25442e'] if i<7 else ['#315930','#426831','#4b723a','#61803e'])
            pen.ellipse((point(u-r, v-r), point(u+r, v+r)), c)

    def block(x,y):
        def at(u,v,h=0):
            return x+u*0.93+v*0.7, y-u*0.4+v*0.65-h

        def roof(u,v,w,d,h,c):
            poly([at(u,v,h),at(u+w,v,h),at(u+w,v+d,h),at(u,v+d,h)],c)

        roof(-79,-74,158,148,0,'#888d95')
        roof(-76,-71,152,142,0,'#484e60')
        roof(-66,-61,132,122,0,'#303a47')
        for z in range(-94,94,34):
            line([at(z,94),at(z+19,94)],'#9a9a9a',2)
            line([at(99,z),at(99,z+19)],'#9a9a9a',2)
        for z in range(49,90,6):
            line([at(85,z),at(112,z)],'#939aa7',3)
        roof(-76,-46,24,98,0,'#32492e')
        for v in range(-42,57,20):tree(*at(-67,v))
        floors=rng.choice([2,3,4,5,7])
        if rng.random()<0.24:
            roof(-54,-52,115,94,0,'#42612e')
            for i in range(-48,56,17):
                for j in [-48,-16,21,42]:tree(*at(i,j))
            return
        h=floors*16+12
        w,d=52,44
        wall=rng.choice(['#4d5c79','#726354','#3c4965','#586780'])
        for side in (0,1):
            def face(a,b,lo,hi,color):
                def p(t,z):return at(t,d,z) if side else at(-w,t,z)
                poly([p(a,lo),p(b,lo),p(b,hi),p(a,hi)],color)
            r=w if side else d
            face(-r,r,0,h,wall if side else '#293346')
            face(-r,r,0,6,'#1e2636')
            for j in range(9,h-4,16):
                face(-r,r,j+8,j+10,'#8291a7' if side else '#485974')
                for i in range(-r+4,r-5,10):
                    c=rng.choice(['#21334e','#202e46','#3e557b','#1e2f4c','#364d6a','#b0a077'])
                    face(i,i+7,j,j+8,c)
                    face(i,i+7,j+7,j+9,'#142033')
            face(-r,r,h-5,h,'#243450')
        roof(-w-3,-d-3,2*w+6,2*d+6,h,'#9daab9')
        roof(-w+2,-d+2,2*w-4,2*d-4,h,'#485774')
        roof(-w+6,-d+6,2*w-12,2*d-12,h,rng.choice(['#657489','#394b6a','#465a86']))
        for i in [-34,-18,0]:
            roof(i,-28,13,21,h,'#2d394c')
            roof(i,-28,13,21,h+4,'#8894a1')
            roof(i+2,-26,9,13,h+4,'#4e5970')
        for u in [-60,-37,16,37,61]:tree(*at(u,56))

    blocks=[(184*i+132*j+22, -79*i+123*j+304) for i in range(-9,11) for j in range(-8,11)]
    for x,y in sorted(blocks,key=lambda pair:pair[1]):
        # Keep the two tall neighbouring blocks clear of the new service roads.
        if -600<x<1750 and -160<y<1010:
            block(*{(-30,506):(-65,506),(1022,234):(1022,181)}.get((x,y),(x,y)))
    return ImageEnhance.Brightness(canvas.filter(ImageFilter.GaussianBlur(1.75))).enhance(0.82)


def slice_art(hd):
    # Original UI icons go on their own transparent layer, not on the extended streets.
    shapes = [
        [(13,194),(49,129),(94,137),(96,150),(68,219),(15,200)],
        [(22,334),(32,311),(26,274),(47,260),(113,261),(104,295),(76,300),(85,334)],
        [(23,412),(48,369),(58,350),(114,350),(103,386),(76,386),(52,425)],
        [(14,474),(36,448),(57,445),(60,437),(115,439),(103,473),(89,476),(95,512),(66,506),(48,491),(19,488)],
        [(28,574),(50,550),(56,553),(60,528),(114,528),(105,564),(72,566),(61,581)],
        [(23,611),(78,611),(53,646)],
        [(1048,251),(1048,204),(1066,204),(1062,180),(1070,163),(1095,160),(1111,175),(1110,205),(1131,205),(1132,252)],
        [(1043,357),(1049,313),(1063,301),(1061,278),(1082,266),(1105,274),(1111,299),(1128,301),(1133,357)],
        [(1053,393),(1073,388),(1070,372),(1102,372),(1100,390),(1125,393),(1126,443),(1130,464),(1053,464)]]
    icons=Image.new('L',hd.size)
    pen=ImageDraw.Draw(icons)
    for shape in shapes:pen.polygon([(x*2,y*2) for x,y in shape],255)
    pen.ellipse((2085,972,2268,1154),255)
    layer=hd.copy()
    layer.putalpha(icons.filter(ImageFilter.GaussianBlur(1.3)))
    layer.crop((0,230,2300,1300)).save(ASSETS/'city_icons.png')

    city=join_streets(district(),hd,PAD)
    city=ImageEnhance.Color(city).enhance(1.12)
    city=city.filter(ImageFilter.UnsharpMask(radius=1.35,percent=80,threshold=4))
    # Keep the atlas below the 4096 texture limit on older mobile renderers.
    atlas = city.crop((0,150,city.width,1340)).resize((4096,1064),Image.Resampling.LANCZOS)
    restore_road(atlas).save(ASSETS/'city_wide.png')
    # Login has no toolbar. Start below the counters and fade the streets out
    # before the screenshot's lower row of buttons.
    login=city.crop((0,356,city.width,1260))
    fade=Image.new('L',(1,login.height))
    for y in range(login.height):
        t=max(0,(y-540)/(login.height-540))
        fade.putpixel((0,y),round(255*t*t*(3-2*t)))
    login.paste((18,20,25),(0,0,*login.size),fade.resize(login.size))
    scene=Image.new('RGB',(login.width,1510),(18,20,25))
    scene.paste(login)
    scene.resize((3206,1057),Image.Resampling.LANCZOS).save(ASSETS/'login_wide.png')

    # Metal panels extend through clean samples; controls stay at their original aspect.
    header(hd).save(ASSETS/'city_header.png')
    nav=hd.crop((0,1270,2300,1444))
    nav.putalpha(255)
    pen=ImageDraw.Draw(nav)
    for left,right in [(0,837),(1888,2300)]:
        pen.rectangle((left,0,right,67),fill=(0,0,0,0))
    for left,right,sample in [(0,44,53),(2240,2300,2235)]:
        nav.paste(nav.crop((sample,68,sample+1,174)).resize((right-left,106)),(left,68))
    nav.save(ASSETS/'city_nav.png')


def upscale(image, model_dir):
    import ncnn
    net = ncnn.Net()
    net.opt.num_threads = 4
    model = model_dir / 'realesr-animevideov3-x2'
    if net.load_param(str(model.with_suffix('.param'))) or net.load_model(str(model.with_suffix('.bin'))):
        raise RuntimeError('Missing Real-ESRGAN animevideov3 x2 model')
    image = image.convert('RGB')
    result = Image.new('RGB', (image.width * 2, image.height * 2))
    for y in range(0, image.height, 224):
        for x in range(0, image.width, 224):
            left, top = max(x-16, 0), max(y-16, 0)
            tile = image.crop((left, top, min(x+240, image.width), min(y+240, image.height)))
            data = ncnn.Mat.from_pixels(np.array(tile), ncnn.Mat.PixelType.PIXEL_RGB, tile.width, tile.height)
            data.substract_mean_normalize([], [1/255]*3)
            ex = net.create_extractor()
            ex.input(net.input_names()[0], data)
            code, output = ex.extract(net.output_names()[0])
            if code:
                raise RuntimeError(code)
            pixels = np.moveaxis(output.numpy(), 0, -1)
            patch = Image.fromarray((pixels*255).clip(0, 255).astype(np.uint8))
            u, v = (x-left)*2, (y-top)*2
            result.paste(patch.crop((u, v, u+448, v+448)), (x*2, y*2))
    return result


def prepare(folder):
    # Download weights only on explicit request; never run the bundled executable.
    from urllib.request import urlopen
    url = 'https://github.com/xinntao/Real-ESRGAN/releases/download/v0.2.5.0/realesrgan-ncnn-vulkan-20220424-windows.zip'
    with urlopen(url, timeout=60) as response, ZipFile(io.BytesIO(response.read())) as archive:
        for suffix in ('param', 'bin'):
            name = 'realesr-animevideov3-x2.' + suffix
            member = next(item for item in archive.namelist() if item.endswith('/'+name))
            (folder / name).write_bytes(archive.read(member))


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('folder', type=Path, help='Local model and intermediate image directory')
    parser.add_argument('--download', action='store_true')
    parser.add_argument('--restore', action='store_true')
    args = parser.parse_args()
    if args.download:
        prepare(args.folder)
    cache = args.folder / 'club.png'
    if args.restore:
        with Image.open(SOURCE) as original:
            src = original.crop((672, 0, 2493, 1440))
        base = src.resize((1150, 910), Image.Resampling.LANCZOS)
        clean_header(base)
        clean_footer(base)
        hd = upscale(base, args.folder)
        hd.save(cache)
        hd.resize(base.size, Image.Resampling.LANCZOS).save(args.folder / 'preview.png')
        field = upscale(Image.open(ASSETS/'lineup_field.png'), args.folder)
        field.paste(field.crop((10,0,12,field.height)).resize((9,field.height)),(0,0))
        clean_recommendation(field)
        field.save(ASSETS/'lineup_hd.png')
    slice_art(Image.open(cache))


if __name__ == '__main__':
    main()
