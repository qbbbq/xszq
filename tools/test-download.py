"""Real download and negative-path checks. Bind only to an ephemeral loopback port."""
import hashlib, json, pathlib, shutil, tempfile, threading
from http.server import ThreadingHTTPServer, SimpleHTTPRequestHandler
from functools import partial
from playwright.sync_api import sync_playwright

class QuietHTTP(SimpleHTTPRequestHandler):
    def log_message(self, *_):
        pass

root = pathlib.Path(__file__).resolve().parents[1]
packages = root / 'release-football-cn/packages'
manifest = json.loads((packages / 'android.json').read_text())
assert manifest['package'] == 'cn.whysss.football'
assert manifest['file'] == f"Football-Android-{manifest['version']}.apk"
assert (packages / manifest['file']).is_file()
with tempfile.TemporaryDirectory() as temp, sync_playwright() as pw:
    public = pathlib.Path(temp)
    shutil.copytree(root / 'download', public / 'download')
    shutil.copytree(packages, public / 'packages')
    server = ThreadingHTTPServer(('127.0.0.1', 0), partial(QuietHTTP, directory=temp))
    threading.Thread(target=server.serve_forever, daemon=True).start()
    url = f'http://127.0.0.1:{server.server_port}/download/'
    browser = pw.chromium.launch(channel='chrome',headless=True)
    try:
        page = browser.new_page(accept_downloads=True,has_touch=True)
        errors = []
        page.on('pageerror',lambda err:errors.append(str(err)))
        for width,height in [(1440,900),(768,1024),(390,844),(320,700)]:
            page.set_viewport_size({'width':width,'height':height})
            page.goto(url)
            page.locator('#apk[href]').wait_for(timeout=5000)
            assert page.evaluate('document.documentElement.scrollWidth <= innerWidth')
            assert '热血球球怀旧版' in page.title() and page.locator('.brand').inner_text() == '热血球球怀旧版'
            assert page.locator('.brand img').evaluate('img => img.naturalWidth > 0')
            assert page.locator('#play').is_hidden()
            assert page.locator('#scan img').evaluate('img => img.naturalWidth > 0 && img.offsetWidth > 0')
            assert page.locator('.ios').get_attribute('href') is None
            assert manifest['version'] in page.locator('#version').inner_text()
            page.screenshot(path=str(packages.parent/f'preview-{width}.png'),full_page=True)
        with page.expect_download(timeout=20000) as received:
            page.locator('#apk').tap()
        download = received.value
        assert download.suggested_filename == manifest['file']
        with download.path().open('rb') as f:
            assert hashlib.file_digest(f,'sha256').hexdigest() == manifest['sha256']
        phone = browser.new_page(user_agent='Mozilla/5.0 (Linux; Android 14)',accept_downloads=True)
        with phone.expect_download(timeout=20000) as scanned:
            phone.goto(url + '?android=1')
        assert scanned.value.suggested_filename == manifest['file']
        assert scanned.value.path().stat().st_size == manifest['bytes']
        assert phone.url == url and phone.locator('#scan').is_hidden()
        phone.close()
        (public/'play').mkdir()
        (public/'play/index.html').write_text('web fixture')
        for bad in [dict(manifest,package='cn.whysss.football.usbtrial'),dict(manifest,bytes=10),dict(manifest,file='../foo.apk')]:
            (public/'packages/android.json').write_text(json.dumps(bad))
            page.reload()
            page.get_by_text('安卓包暂不可用',exact=False).wait_for(timeout=5000)
            page.locator('#play').wait_for(timeout=5000)
            assert page.locator('#apk').get_attribute('href') is None
            assert page.locator('#scan').is_hidden()
        assert not errors,errors
        print('PASS: four widths, touch, real APK SHA256, disabled iOS, Web link, invalid packages')
    finally:
        browser.close()
        server.shutdown()
        server.server_close()