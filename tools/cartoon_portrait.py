"""Local portrait rendering. No network, inference service or model downloads.

python tools/cartoon_portrait.py photo.png output [--mask alpha.png] [--guide layers.txt]
Requires Pillow, numpy and scipy. The optional guide contains data, not executable code.
"""
import argparse
from pathlib import Path
import re

import numpy as np
from PIL import Image, ImageColor, ImageDraw, ImageFilter, ImageOps
from scipy import ndimage as nd
from scipy.sparse import csr_matrix
from scipy.sparse.csgraph import breadth_first_order, maximum_flow


def foreground(im):
    """Approximate graph cut for a single centered, head-and-shoulders portrait."""
    thumb = im.convert('RGB')
    thumb.thumbnail((240, 240))
    rgb = np.asarray(thumb, dtype=float) / 255
    h, w = rgb.shape[:2]
    y, x = np.mgrid[:h, :w] / np.array([h, w])[:, None, None]
    center = .5 - .05 * (1 - np.clip((y - .45) / .4, 0, 1))
    head = ((x-center)/.226)**2 + ((y-.414)/.317)**2
    body = ((x-.50)/.56)**2 + ((y-1.07)/.36)**2
    radius = np.minimum(np.minimum(head, body), ((x-.49)/.159)**2 + ((y-.7)/.25)**2)
    inside = radius < .42
    outside = (radius > 1.65) | (y < .032)
    colors = tuple((rgb * 15).astype(int).transpose(2, 0, 1))

    def density(zone):
        hist = np.zeros((16, 16, 16))
        np.add.at(hist, tuple(c[zone] for c in colors), 1.)
        return (nd.gaussian_filter(hist, 1)[colors] + .1) / (zone.sum()+1)

    prob = np.log(density(inside)/density(outside)) + (1-radius)*3.6
    # Suppress highly textured background strips beside a comparatively soft face.
    light = rgb.mean(axis=2)
    texture = nd.gaussian_filter(abs(light-nd.gaussian_filter(light, 1.5)), 2)
    sharp = texture > max(.035, 2.1*np.median(texture[inside]))
    prob[sharp & (radius>.62) & (y>.47)] -= 26
    # When the shirt is much darker than the backdrop, textured sky/water at
    # shoulder height is a poor match even if it has a similar hue to the face.
    shirt = rgb[(y>.91) & (abs(x-.5)<.22)]
    if shirt.size and np.median(shirt)<.21:
        prob[(y>.64) & (abs(x-center)>.154) & (light>.32)] -= 17
        prob[(y>.67) & (light<.12) & (radius<1.35)] += 9
    prob[inside], prob[outside] = 1000, -1000
    n = w*h
    ids = np.arange(n).reshape(h, w)
    a = np.r_[ids[:-1].ravel(), ids[:, :-1].ravel()]
    b = np.r_[ids[1:].ravel(), ids[:, 1:].ravel()]
    pixels = nd.gaussian_filter(rgb, (.8, .8, 0)).reshape(-1, 3)
    cost = 12 + 320*np.exp(-np.sum((pixels[a]-pixels[b])**2, axis=1)/.011)
    score = prob.ravel()*6
    start = np.where(score>0, n, ids.ravel())
    end = np.where(score>0, ids.ravel(), n+1)
    graph = csr_matrix((np.r_[cost, cost, abs(score)].astype(np.int32),
                        (np.r_[a, b, start], np.r_[b, a, end])), shape=(n+2, n+2))
    flow = maximum_flow(graph, n, n+1)
    residual = graph - flow.flow
    residual.eliminate_zeros()
    seen = breadth_first_order(residual, n, return_predecessors=False)
    mask = np.zeros(n+2, bool)
    mask[seen] = True
    mask = nd.binary_fill_holes(mask[:n].reshape(h, w))
    # Close shallow notches around a glasses frame and remove isolated fringes.
    radius_px = max(1, round(min(w,h)*.026))
    padded = np.pad(mask, radius_px, mode='edge')
    padded = nd.binary_closing(padded, iterations=radius_px)
    mask = padded[radius_px:-radius_px,radius_px:-radius_px]
    mask = nd.gaussian_filter(mask.astype(float),1.9)>.62
    return Image.fromarray(mask.astype('uint8')*255).filter(ImageFilter.GaussianBlur(.55)).resize(im.size, Image.Resampling.BICUBIC)


def cartoon(im, mode):
    """Edge-preserving smoothing, local exposure correction, cel shading and ink."""
    rgb = np.array(im.convert('RGB'), dtype=np.float32)/255
    alpha = np.asarray(im.getchannel('A')) > 120
    scale = max(.52, min(im.size)/400)
    original=rgb @ np.array([.28,.6,.12])
    for _ in range(2):
        smoothed = nd.gaussian_filter(rgb, (1.6*scale, 1.6*scale, 0))
        weight = np.exp(-np.sum((rgb-smoothed)**2, axis=2, keepdims=True)/.014)
        rgb += weight*(smoothed-rgb)
    lum = rgb @ np.array([.28,.6,.12])
    if not alpha.any():
        raise ValueError('图片没有可见区域')
    lo, hi = np.percentile(lum[alpha], (3, 99))
    value = np.clip((lum-lo)/max(.28, hi-lo), 0, 1)**.88
    detail = original-nd.gaussian_filter(original, 6*scale)
    value = np.clip(value+detail*.95, 0, 1)
    steps = (12, 8, 5)[mode]
    flat = (np.round(value*steps)/steps)*.76 + value*.24
    color = np.clip(rgb-lum[...,None], -.19, .19)
    ink = np.clip((nd.gaussian_filter(original, 4*scale)-original-.012)*14, 0, 1)
    # Skin-tone ramp removes colored spill, especially from a backlit scene.
    r,g,b = rgb.transpose(2,0,1)
    skin = np.clip((r-g-.008)*18, 0, 1)*np.clip((r-b+.09)*7, 0, 1)
    base = flat[...,None] + color * (1, 1.16, 1.35)[mode]
    warm = np.stack([np.interp(flat, [0,.23,.51,.76,1], channel) for channel in
                     ([.13,.52,.84,1,1], [.07,.26,.52,.74,.93], [.09,.2,.37,.55,.77])], axis=2)
    art = base+(warm-base)*skin[...,None]*.76
    art = art*(1-ink[...,None]*(.42,.65,.9)[mode])
    edge=np.clip(1-nd.distance_transform_edt(alpha)/(scale*3),0,1)
    art += (np.array([.1,.07,.12])-art)*edge[...,None]
    result = Image.fromarray((np.clip(art,.04,1)*255).astype('uint8'))
    result.putalpha(im.getchannel('A'))
    return result


def curve(text, scale):
    """Flatten M/L/Q/C absolute paths. Multiple coordinate pairs denote lines."""
    tokens = iter(re.findall(r'[MLQC]|-?\d*\.?\d+', text))
    pts = []
    for token in tokens:
        if token in ('M','L'):
            token = next(tokens)
        if token in ('C','Q'):
            anchors = [pts[-1]] + [(float(next(tokens)),float(next(tokens))) for _ in range(3 if token=='C' else 2)]
            for t in np.linspace(0,1,21)[1:]:
                p = np.asarray(anchors)
                while len(p)>1:
                    p = (1-t)*p[:-1] + t*p[1:]
                pts.append(p[0])
        else:
            pts.append((float(token),float(next(tokens))))
    return [(round(x*scale),round(y*scale)) for x,y in pts]


def guided(src, guide, mode):
    # Per-photo ink paths and lighting masks, aligned on a level eye line.
    rows = [s.strip() for s in guide.read_text(encoding='utf-8').splitlines() if s.strip() and not s.startswith('#')]
    w,h,cx,cy,angle,side,x0,y0 = map(int,rows.pop(0).split())
    k = 9
    # Pad for paths crossing a photo edge while straightening a tilted face.
    pad = 36*k
    wh = (w*k+2*pad,h*k+2*pad)
    pivot = (cx*k+pad,cy*k+pad)
    photo = ImageOps.expand(src.convert('RGB').resize((w*k,h*k), Image.Resampling.LANCZOS),pad)
    photo = photo.rotate(-angle, Image.Resampling.BICUBIC, center=pivot)
    canvas = Image.new('RGBA', wh)
    palette = {}
    tilt = 0.
    for line in rows:
        if line.startswith('@'):
            name,*tones = line[1:].split()
            palette[name] = tones[mode]
            continue
        if line.startswith('tilt '):
            tilt=float(line.split()[1])
            continue
        tone, opacity, soften, width, path = line.split(maxsplit=4)
        def param(s):
            a=s.split('/')
            return float(a[mode] if len(a)>1 else s)
        strength = param(opacity)
        if not strength:
            continue
        mask=Image.new('L',wh)
        draw=ImageDraw.Draw(mask)
        xy=curve(path,k)
        xy = [(x+pad,round(y+tilt*(x-cx*k))+pad) for x,y in xy]
        if param(width)>0:
            draw.line(xy,255,width=max(1,round(k*param(width))),joint='curve')
        else:
            draw.polygon(xy,255)
        blur=param(soften)
        if blur:
            mask=mask.filter(ImageFilter.GaussianBlur(blur*k))
        if tone=='texture':
            # Retain low-frequency volume and high-frequency detail from the actual photo.
            gray=np.array(photo.convert('L'),np.float32)
            low=nd.gaussian_filter(gray,k*1.45)
            delta=np.clip((low-82)*.27+(gray-low)*.78,-24,24)
            pixels=np.array(canvas)
            pixels[:,:,:3]=np.clip(pixels[:,:,:3]+(delta*(np.asarray(mask)/255)*strength)[...,None],0,255)
            canvas=Image.fromarray(pixels)
            continue
        color = ImageColor.getrgb('#'+palette.get(tone,tone))
        if strength!=1:
            mask=mask.point(lambda x: round(x*strength))
        canvas.paste(color+(255,),mask=mask)
    canvas=canvas.rotate(angle,Image.Resampling.BICUBIC,center=pivot)
    return canvas.crop((x0*k+pad,y0*k+pad,(x0+side)*k+pad,(y0+side)*k+pad))


def square(src):
    a = src.getchannel('A')
    bounds = a.point(lambda x: 255 if x>127 else 0).getbbox()
    if not bounds:
        raise ValueError('图片没有可见区域')
    l,t,r,b=bounds
    side = round(max(r-l,b-t)*1.04)
    left=(r+l-side)//2
    return src.crop((left,b-side,left+side,b))


def main():
    p=argparse.ArgumentParser(description='离线照片转卡通头像')
    p.add_argument('source',type=Path)
    p.add_argument('output',type=Path)
    p.add_argument('--mask',type=Path,help='黑底白色前景遮罩，替代自动抠图')
    p.add_argument('--guide',type=Path,help='为当前照片手工标定的轮廓和明暗')
    args=p.parse_args()
    with Image.open(args.source) as f:
        src=ImageOps.exif_transpose(f).convert('RGBA')
    src.thumbnail((1024,1024), Image.Resampling.LANCZOS)
    if args.mask:
        with Image.open(args.mask) as f:
            src.putalpha(f.convert('L').resize(src.size))
    elif src.getchannel('A').getextrema()[0]==255:
        src.putalpha(foreground(src))
    auto=square(src)
    if auto.width < 512:
        auto=auto.resize((512,512),Image.Resampling.BICUBIC)
    args.output.mkdir(exist_ok=True)
    for i,variant in enumerate(('soft','card','ink')):
        for prefix in (['auto','art'] if args.guide else ['auto']):
            pic=guided(src,args.guide,i) if prefix=='art' else cartoon(auto,i)
            target=args.output/f'{prefix}-{variant}.png'
            if target.resolve() == args.source.resolve():
                raise ValueError('请勿覆盖原件')
            pic.resize((512,512),Image.Resampling.LANCZOS).save(target)


if __name__=='__main__':
    main()
