// Postprocess a clean Godot export. Only the two immutable game resources are cached.
import {readFile, writeFile} from 'node:fs/promises'
import {createHash} from 'node:crypto'
import {join} from 'node:path'
const dir=process.argv[2]
const hashes={}
for (const name of ['index.wasm','index.pck']) {
  hashes[name]=createHash('sha256').update(await readFile(join(dir,name))).digest('hex')
}
function boot(versions) {
  const nativeFetch=window.fetch.bind(window)
  // Autoplay may require an actual user gesture, even while the game is loading.
  function resumeGameAudio() {
    const audio=window.clubAudio
    if(audio && (audio.state==='suspended'||audio.state==='interrupted')) audio.resume().catch(()=>{})
  }
  for(const event of ['pointerdown','pointerup','touchend','keydown','click','pageshow']) {
    window.addEventListener(event,resumeGameAudio,{capture:true,passive:true})
  }
  document.addEventListener('visibilitychange',()=>{if(!document.hidden)resumeGameAudio()})
  const hits=new Set()
  const info=document.getElementById('boot-info')
  const retry=document.getElementById('boot-retry')
  retry.onclick=()=>location.reload()
  let timer
  window.bootProgress=(n,total)=>{
    clearTimeout(timer)
    timer=setTimeout(()=>{retry.hidden=false},18000)
    const p=total?Math.min(100,Math.floor(n*100/total)):0
    info.textContent=p>=100?'正在初始化球场…':(hits.size===2?'读取本地缓存':'加载游戏引擎和画面资源')+' · '+p+'%'
  }
  window.bootProgress(0,0)
  window.fetch=async function(input,options){
    if(typeof input!=='string'||options||!Object.hasOwn(versions,input)||!window.isSecureContext) return nativeFetch(input,options)
    const key=new URL(input+'?rev='+versions[input],location.href).href
    let cache
    try {
      cache=await caches.open('football-boot-1')
      const hit=await cache.match(key)
      if(hit){hits.add(input);return hit}
    } catch { /* Private or full storage: the network still works. */ }
    const res=await nativeFetch(key)
    if(cache && res.ok){
      const copy=res.clone()
      ;(async()=>{
        const bytes=await copy.arrayBuffer()
        const hash=Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256',bytes)),x=>x.toString(16).padStart(2,'0')).join('')
        if(hash!==versions[input])return
        await cache.put(key,new Response(bytes,{headers:{'Content-Type':res.headers.get('content-type')}}))
        for(const req of await cache.keys())if(new URL(req.url).pathname===new URL(key).pathname&&req.url!==key)await cache.delete(req)
      })().catch(()=>{})
    }
    return res
  }
}
const path=join(dir,'index.html')
let html=await readFile(path,'utf8')
for (const [from,to] of [
  ['<script src="index.js"></script>',`<style>#status-splash.fullsize--true{width:min(32vw,200px);height:min(32vw,200px);bottom:16%}#status-progress{bottom:24%;width:min(72vw,440px);accent-color:#ffc34a;height:9px}#boot-info,#boot-retry{position:absolute;color:#ffda8d;font:15px system-ui;bottom:28%}#boot-retry{bottom:8%;background:#192d50;border:1px solid #dea843;border-radius:8px;padding:8px 20px}</style>
<script src="index.js"></script>`],
  ['<div id="status-notice"></div>','<div id="boot-info" role="status"></div><button id="boot-retry" hidden>加载过慢？重新加载</button><div id="status-notice"></div>'],
  ['const GODOT_CONFIG =',`(${boot.toString()})(${JSON.stringify(hashes)});\nconst GODOT_CONFIG =`],
  ["'onProgress': function (current, total) {","'onProgress': function (current, total) { window.bootProgress(current,total);"],
  ['function setStatusNotice(text) {',"function setStatusNotice(text) { document.getElementById('boot-info').hidden=true;document.getElementById('boot-retry').hidden=false;"]
]) {
  if(!html.includes(from))throw Error('Godot template changed: '+from)
  html=html.replace(from,()=>to)
}
await writeFile(path,html)