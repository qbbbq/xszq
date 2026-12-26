"""Build the login backdrop from the supplied full-resolution home screenshot."""

from pathlib import Path

from PIL import Image, ImageDraw, ImageFilter, ImageOps


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / '游戏相关信息' / '游戏界面1.jpg'
OUTPUT = ROOT / 'client' / 'assets' / 'login_city.png'
WIDTH, HEIGHT = 1150, 910
FADE_START, FADE_END = 420, 565


def crop(source, left, top, right, bottom):
    # Map home_art design coordinates back to the JPEG before resampling.
    return source.crop((672 + round(left * 1821 / WIDTH), round(top * 1440 / HEIGHT),
                        672 + round(right * 1821 / WIDTH), round(bottom * 1440 / HEIGHT)))


def smoothstep(t):
    t = min(1, max(0, t))
    return t * t * (3 - 2 * t)


def main():
    with Image.open(SOURCE) as source:
        if source.size != (3168, 1440):
            raise ValueError(f'Unexpected screenshot size: {source.size}')
        city = crop(source, 120, 175, 1033, 626)
        metal = crop(source, 388, 730, 402, 881)

    city = ImageOps.scale(city, WIDTH / city.width, Image.Resampling.LANCZOS)
    city = city.crop((0, 0, WIDTH, FADE_END))
    opacity = Image.new('L', (1, FADE_END))
    opacity.putdata([round(255 * (0.70 + 0.30 * smoothstep(y / 145)) *
                           smoothstep((FADE_END - y) / (FADE_END - FADE_START)))
                     for y in range(FADE_END)])

    # Extend the empty card gap's row colors without magnifying JPEG blocks.
    metal = ImageOps.scale(metal, (HEIGHT - FADE_END) / metal.height)
    strip = metal.resize((1, metal.height), Image.Resampling.BOX)
    strip = strip.filter(ImageFilter.GaussianBlur(6))
    canvas = Image.new('RGB', (WIDTH, HEIGHT), strip.getpixel((0, 0)))
    canvas.paste(strip.resize((WIDTH, strip.height)), (0, FADE_END))
    canvas.paste(city, (0, 0), opacity.resize(city.size))

    edge = ImageDraw.Draw(canvas)
    for y, color in enumerate(((39, 41, 44), (109, 112, 116), (21, 22, 24)), HEIGHT - 3):
        edge.line((0, y, WIDTH - 1, y), fill=color)
    shade = Image.radial_gradient('L').point(lambda v: round(44 * (v / 255) ** 2))
    canvas.paste((0, 0, 0), (0, 0, WIDTH, HEIGHT), shade.resize(canvas.size))
    canvas.save(OUTPUT)


if __name__ == '__main__':
    main()
