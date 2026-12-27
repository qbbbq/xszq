'use strict';
const byId = id => document.getElementById(id);
const scanned = new URLSearchParams(location.search).get('android') === '1';
const embedded = /MicroMessenger|QQ\/|DingTalk|Weibo/i.test(navigator.userAgent);
if (scanned || embedded) document.body.classList.add('phone-download');
if (embedded) {
  byId('guide').hidden = false;
  byId('guide').textContent = '当前应用可能拦截 APK。请点右上角「···」，选择「在浏览器打开」，再点「下载安卓版」。';
} else if (scanned) {
  byId('guide').hidden = false;
  byId('guide').textContent = '点「下载安卓版」，在浏览器中确认下载。进度请查看浏览器的下载列表。';
}
// Old WebViews may not implement AbortSignal.timeout. Never leave a pending check on screen.
async function request(path, options) {
  let timer;
  const controller = window.AbortController ? new AbortController() : null;
  try {
    if (controller) options.signal = controller.signal;
    return await Promise.race([
      fetch(path, options).then(async response => {
        if (!response.ok) throw Error('http');
        return options.method === 'HEAD' ? response : response.json();
      }),
      new Promise((_, reject) => { timer = setTimeout(() => {
        if (controller) controller.abort();
        reject(Error('timeout'));
      }, 8000); })
    ]);
  } finally { clearTimeout(timer); }
}
async function android() {
  const m = await request('/packages/android.json', {cache:'no-store', redirect:'error'});
  if (m.package !== 'cn.whysss.football' || !/^\d+\.\d+\.\d+$/.test(m.version) || !Number.isSafeInteger(m.code) || m.code < 1 ||
      m.file !== `Football-Android-${m.version}.apk` || !Number.isSafeInteger(m.bytes) || m.bytes < 1 || !/^[a-f0-9]{64}$/.test(m.sha256)) throw Error('metadata');
  const path = '/packages/' + m.file;
  const head = await request(path, {method:'HEAD', cache:'no-store', redirect:'error'});
  if (head.status !== 200 || Number(head.headers.get('Content-Length')) !== m.bytes) throw Error('size');
  const link = byId('apk');
  link.href = path;
  // Native navigation lets the phone hand the attachment to its download manager.
  link.removeAttribute('aria-disabled');
  byId('version').textContent = `v${m.version}　·　${(m.bytes / 1e6).toFixed(1)} MB　·　Android 7.0 及以上（ARM）`;
  byId('digest').textContent = m.sha256;
  byId('verify').hidden = false;
  if (!scanned && !embedded && byId('scan')) byId('scan').hidden = false;
  byId('fallback').hidden = false;
  const address = byId('address');
  address.value = link.href;
  byId('copy').onclick = async () => {
    try {
      await navigator.clipboard.writeText(address.value);
      byId('hint').textContent = '已复制，请粘贴到手机系统浏览器的地址栏并打开。';
    } catch (_) {
      address.hidden = false;
      address.focus();
      address.select();
      byId('hint').textContent = '请长按下方链接复制，再粘贴到系统浏览器打开。';
    }
  };
  link.addEventListener('click', () => {
    byId('hint').textContent = '请查看浏览器下载列表。若没有任务，请复制直链到系统浏览器打开。';
  });
}
android().catch(() => {
  byId('version').textContent = '安卓包暂不可用，请检查网络后重试。';
  byId('retry').hidden = false;
});
fetch('/play/index.html', {method:'HEAD', redirect:'error'}).then(r => { if (r.ok && r.headers.get('Content-Type')?.includes('text/html')) byId('play').hidden = false; }).catch(() => {});