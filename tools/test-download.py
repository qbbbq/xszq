"""Real download and negative-path checks. Bind only to an ephemeral loopback port."""
import hashlib, json, pathlib, shutil, tempfile, threading
from http.server import ThreadingHTTPServer, SimpleHTTPRequestHandler
from functools import partial
from playwright.sync_api import sync_playwright

class QuietHTTP(SimpleHTTPRequestHandler):
    def end_headers(self):
        if self.path.endswith('.apk'):
            self.send_header('Content-Disposition','attachment')
        super().end_headers()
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
    (public/'packages').mkdir()
    for name in ['android.json',manifest['file']]:
        shutil.copy2(packages/name, public/'packages'/name)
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
        phone = browser.new_page(user_agent='Mozilla/5.0 (Linux; Android 14)',accept_downloads=True,has_touch=True,viewport={'width':360,'height':740})
        phone.goto(url + '?android=1')
        phone.locator('#apk[href]').wait_for()
        assert phone.locator('#scan').is_hidden() and phone.locator('#guide').is_visible()
        with phone.expect_download(timeout=20000) as scanned:
            phone.locator('#apk').tap()
        assert scanned.value.suggested_filename == manifest['file']
        assert scanned.value.path().stat().st_size == manifest['bytes']
        phone.close()
        wx = browser.new_page(user_agent='Android MicroMessenger/8.0',has_touch=True,viewport={'width':320,'height':680})
        wx.add_init_script('Object.defineProperty(navigator, "clipboard", {value:undefined});window.AbortController=undefined;')
        wx.goto(url + '?android=1')
        wx.locator('#copy').tap()
        assert '右上角' in wx.locator('#guide').inner_text()
        assert wx.locator('#address').is_visible() and wx.locator('#address').input_value()==url.replace('/download/','/packages/')+manifest['file']
        assert wx.evaluate('document.documentElement.scrollWidth<=innerWidth')
        wx.screenshot(path=str(packages.parent/'scan-phone.png'))
        wx.add_init_script("const originalFetch=window.fetch;window.fetch=(url,opts)=>url.includes('android.json')?new Promise(()=>{}):originalFetch(url,opts)")
        wx.reload(wait_until='domcontentloaded')
        wx.locator('#retry').wait_for(timeout=11000)
        wx.close()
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