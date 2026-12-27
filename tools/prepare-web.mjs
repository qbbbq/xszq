// Only run against an isolated Web export tree; preserve atlas coordinates.
import {readFile, writeFile} from 'node:fs/promises'
import {join} from 'node:path'
const dir=process.argv[2]
if (!dir) throw Error('Missing export tree')
for (const name of ['city_wide','city_icons','login_wide','lineup_hd','wreath_bow','wreath_nave','pitch','court_players']) {
  const file=join(dir,'assets',name+'.png.import')
  const src=await readFile(file,'utf8')
  const quality=['court_players','city_icons','lineup_hd'].includes(name)?0.85:0.76
  await writeFile(file,src.replace(/compress\/mode=\d+/, 'compress/mode=1').replace(/compress\/lossy_quality=[\d.]+/,'compress/lossy_quality='+quality).replace('mipmaps/generate=true','mipmaps/generate=false'))
}