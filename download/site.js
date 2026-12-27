'use strict';
const byId = id => document.getElementById(id);
async function android() {
  const response = await fetch('/packages/android.json', {cache: 'no-store', redirect: 'error', signal: window.AbortSignal?.timeout?.(8000)});
  if (!response.ok) throw Error('manifest');
  const m = await response.json();
  if (m.package !== 'cn.whysss.football' || !/^\d+\.\d+\.\d+$/.test(m.version) || !Number.isSafeInteger(m.code) || m.code < 1 ||
      m.file !== `Football-Android-${m.version}.apk` || !Number.isSafeInteger(m.bytes) || m.bytes < 1 || !/^[a-f0-9]{64}$/.test(m.sha256)) throw Error('metadata');
  const path = '/packages/' + m.file;
  const head = await fetch(path, {method: 'HEAD', cache: 'no-store', redirect: 'error', signal: window.AbortSignal?.timeout?.(8000)});
  if (head.status !== 200 || Number(head.headers.get('Content-Length')) !== m.bytes) throw Error('size');
  const link = byId('apk');
  link.href = path;
  link.download = m.file;
  link.removeAttribute('aria-disabled');
  byId('version').textContent = `v${m.version}　·　${(m.bytes / 1e6).toFixed(1)} MB　·　Android 7.0 及以上（ARM）`;
  byId('digest').textContent = m.sha256;
  byId('verify').hidden = false;
  if (new URLSearchParams(location.search).get('android') !== '1') {
    if (byId('scan')) byId('scan').hidden = false;
  } else if (/Android/i.test(navigator.userAgent)) {
    history.replaceState(null, '', location.pathname);
    byId('version').textContent += '。未开始下载？请点「下载安卓版」，或用系统浏览器打开。';
    link.click();
  }
}
android().catch(() => { byId('version').textContent = '安卓包暂不可用，请稍后刷新重试。'; });
fetch('/play/index.html', {method:'HEAD', redirect:'error'}).then(r => { if (r.ok && r.headers.get('Content-Type')?.includes('text/html')) byId('play').hidden = false; }).catch(() => {});
