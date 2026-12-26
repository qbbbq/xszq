"""Bake the approved first-touch SVG poses with local Chrome and Pillow."""

from base64 import b64decode
from io import BytesIO
from pathlib import Path

from PIL import Image
from playwright.sync_api import sync_playwright


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / '.superpowers/brainstorm/player-look-01/content/first-touch.html'
OUTPUT = ROOT / 'client/assets/players.png'
WIDTH, HEIGHT = 112, 128
COLS, ROWS = 36, 28

RENDER_ROW = """async ([row, width, height, cols, kit]) => {
    const player = Math.floor(row / 2), side = Number(player >= 7);
    const keeper = player % 7 === 0, dark = [2, 5, 10].includes(player);
    const hair = [1, 3, 1, 0, 2, 1, 2, 0, 2, 1, 3, 1, 0, 2][player];
    const shots = [.10, .17, .24, .30, .35, .395, .425, .475,
                   .50, .52, .54, .555, .585, .62, .70, .84];
    const parent = document.createDocumentFragment();
    const o = mount(parent, 1, side, hair, keeper, dark, player % 7 + 1, 0, 0, false);
    // Only the body, not the shadow or the team's facing transform.
    const body = o.parts.shirt.parentNode;
    const number = body.querySelector('text');
    if (side !== row % 2) number.setAttribute('transform', number.getAttribute('transform') + ' scale(-1 1)');
    body.setAttribute('transform', `translate(${width/2} 117) scale(.82)`);
    o.el.replaceChildren(document.querySelector('#paints').cloneNode(true), body);
    if (kit) {
        const art = new DOMParser().parseFromString(kit,'image/svg+xml');
        const def = art.querySelector('defs');
        o.parts.head.innerHTML = def.querySelector('#head').innerHTML;
        def.querySelector('#head').remove();
        o.el.prepend(def);
        for (const el of body.querySelectorAll('[fill],[stroke]')) {
            if (o.parts.head.contains(el)) continue;
            for (const key of ['fill','stroke']) {
                const color = el.getAttribute(key);
                if (color === 'url(#skin)' || color === 'url(#tan)') el.setAttribute(key,'url(#s)');
                if (!keeper && color === 'url(#red)') el.setAttribute(key,'url(#r)');
                if (!keeper && color === 'url(#navy)') el.setAttribute(key,'url(#n)');
            }
        }
        if (side && !keeper) {
            const stripes=document.createElementNS(o.el.namespaceURI,'path');
            stripes.setAttribute('d','M-9 8V35M2 10V36M11 8V35');
            stripes.setAttribute('stroke','#f3edff');stripes.setAttribute('stroke-width','4');
            o.parts.shirt.insertBefore(stripes,number);
            number.setAttribute('stroke-width','2.5');
        }
        if (!keeper) for(const i of [0,1]) {
            o.parts['s'+i].firstElementChild.setAttribute('fill','url(#w)');
            o.parts['f'+i].firstElementChild.setAttribute('fill','#ecebf3');
        }
    }
    o.el.setAttribute('viewBox', `0 0 ${width} ${height}`);
    const w = width * 4, h = height * 4;
    o.el.setAttribute('width', w);
    o.el.setAttribute('height', h);
    const canvas = document.createElement('canvas');
    canvas.width = w * cols;
    canvas.height = h;
    const ctx = canvas.getContext('2d');
    const xml = new XMLSerializer();
    const put = (name, transform) => o.parts[name].setAttribute('transform', transform);
    for (let col = kit ? 16 : 0; col < (keeper ? cols : 34); col++) {
        // Mount chooses the kit and gloves; draw chooses the skeleton separately.
        o.keeper = keeper && col >= 33;
        o.kind = col < 16 ? 0 : col < 32 ? 2 : 1;
        draw(o, col < 16 ? col / 16 : (shots[col - 16] ?? 0));
        if (col === 33 && !keeper) {
            // Plant the raised foot without changing the relaxed upper body.
            put('t0', bone(-1, -50, 9, -30, 22));
            put('s0', bone(9, -31, 10, -7, 23));
            put('f0', 'translate(10 -7)');
        }
        if (col >= 34) {
            const reach = col === 34;
            for (const i of [0, 1]) {
                const shoulder = o.parts['u' + i].transform.baseVal.getItem(0).matrix;
                const sign = i ? -1 : 1;
                const ex = 6 + sign * (reach ? 27 : 20), ey = reach ? -68 : -53;
                const px = 9 + sign * (reach ? 16 : 13), py = reach ? -58 : -62;
                put('u' + i, bone(shoulder.e, shoulder.f, ex, ey, 20));
                put('a' + i, bone(ex, ey, px, py, 20));
            }
        }
        if (kit) {
            const head=o.parts.head;
            // 门将低身姿势的头部原点更低，放大时保持下颌与衣领衔接。
            const fit = o.keeper ? 'translate(0 1) scale(.60 .61)' : 'translate(0 5) scale(.50 .53)';
            head.setAttribute('transform',head.getAttribute('transform')+' '+fit);
        }
        const image = new Image();
        image.src = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(xml.serializeToString(o.el));
        await image.decode();
        ctx.drawImage(image, col * w, 0);
    }
    return canvas.toDataURL('image/png').split(',')[1];
}"""


def main():
    atlas = Image.new('RGBA', (WIDTH * COLS, HEIGHT * ROWS))
    with sync_playwright() as pw:
        channel = None if Path(pw.chromium.executable_path).exists() else 'chrome'
        # Keep gradient rounding identical outside the two versions of the number.
        browser = pw.chromium.launch(channel=channel, args=['--disable-gpu'])
        page = browser.new_page(offline=True, reduced_motion='reduce')
        page.goto(SOURCE.as_uri())
        for row in range(ROWS):
            encoded = page.evaluate(RENDER_ROW, [row, WIDTH, HEIGHT, COLS])
            with Image.open(BytesIO(b64decode(encoded))) as strip:
                frames = strip.resize((atlas.width, HEIGHT), Image.Resampling.BOX)
            for col in range(COLS):
                x = col * WIDTH
                bounds = frames.crop((x, 0, x + WIDTH, HEIGHT)).getbbox()
                if col >= 34 and row // 2 % 7 != 0:
                    if bounds:
                        raise ValueError(f'Unexpected player at {row=}, {col=}')
                elif not bounds or min(bounds[:2]) <= 0 or bounds[2] >= WIDTH or bounds[3] >= HEIGHT:
                    raise ValueError(f'Missing or clipped frame at {row=}, {col=}: {bounds}')
            atlas.paste(frames, (0, row * HEIGHT))
        browser.close()
    atlas.save(OUTPUT)
    print(f'{OUTPUT.relative_to(ROOT)}: {atlas.width}x{atlas.height} {atlas.mode}, {COLS}x{ROWS} cells; bounds checked')


if __name__ == '__main__':
    main()
