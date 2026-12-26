"""Restore the road behind the old lineup counter in the 4096px city atlas."""
from pathlib import Path
from PIL import Image, ImageDraw, ImageFilter


def restore_road(atlas):
    assert atlas.size == (4096, 1064)
    area = (1650, 0, 2250, 300)
    street = atlas.crop(area).convert('RGB')
    # Continue the pavement and shadows from above and below the old panel.
    patch = street.copy()
    for x in range(120, 500):
        for y in range(103, 181):
            top = street.getpixel((x, 104 - (y-103)//4))
            bottom = street.getpixel((x, 175 + (181-y)//4))
            t = (y-103)/78
            patch.putpixel((x,y), tuple(round(a*(1-t)+b*t) for a,b in zip(top,bottom)))
    # Road edge, curb and lane marking continue at the same vanishing angle.
    pen = ImageDraw.Draw(patch)
    pen.polygon([(330,195),(505,132),(505,195)], '#252429')
    pen.line([(323,198),(505,132)], '#15151c', 5)
    pen.line([(323,192),(505,128)], '#7c7d83', 9)
    pen.line([(340,188),(505,129)], '#99999d', 2)
    pen.line([(460,155),(515,155)], '#38383e', 6)
    mask = Image.new('L',street.size)
    ImageDraw.Draw(mask).rounded_rectangle((126,109,489,175),28,255)
    street.paste(patch.filter(ImageFilter.GaussianBlur(2)),mask=mask.filter(ImageFilter.GaussianBlur(2)))
    atlas.paste(street,area)
    return atlas


if __name__ == '__main__':
    path = Path(__file__).resolve().parents[1]/'client/assets/city_wide.png'
    restore_road(Image.open(path).copy()).save(path)
