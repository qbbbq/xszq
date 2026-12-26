export interface PortraitSource {
  crop?: [zoom:number, x:number, y:number]
  url: string
  source: string
  author: string
  license: string
  name: string
}

// Wikidata P18 or Commons P180, checked against Commons imageinfo on 2026-12-24.
// Use the 500px rendition unless Commons returned the unscaled original.
type Player = [name:string, english:string, id:string, ...photo:[] | [file:string, author:string, license:string, original?:boolean]]
const japan: Player[] = [
  ['早川友基','Tomoki Hayakawa','Q105704210','a/a7/J1League-Football-2026-2027---YokohamaFM-and-Kashima---2026-08-07_00057_(cropped)-Tomoki-Hayakawa.jpg','RuinDig/Yuki Uchida','CC BY 4.0'],
  ['大迫敬介','Keisuke Osako','Q30925365','8/84/Sanfrecce_Hiroshima_-1_Keisuke_OSAKO.jpg','neko kabachi','CC BY-SA 2.0'],
  ['长友佑都','Yuto Nagatomo','Q281734','f/ff/Yuto_Nagatomo_in_2018.jpg','Ирина Рыбакова','CC BY-SA 3.0'],
  ['谷口彰悟','Shogo Taniguchi','Q17160970','d/d6/Shogo_Taniguchi.jpg','Whispered11','CC BY-SA 4.0'],
  ['渡边刚','Tsuyoshi Watanabe','Q56253139'],
  ['伊藤洋辉','Hiroki Ito','Q30933054','9/93/Hiroki_Ito_VfB_Stuttgart.jpg','Jeollo von VfB-exklusiv.de','CC BY 3.0'],
  ['濑古步梦','Ayumu Seko','Q27990922','5/57/Ayumu_Seko_Japan_2025_(cropped).jpg','Keiteay','CC BY 4.0'],
  ['菅原由势','Yukinari Sugawara','Q50073536','8/8c/Yukinari_Sugawara_2212024_(5).jpg','Timmy96','CC0 1.0'],
  ['铃木淳之介','Junnosuke Suzuki','Q109594121','e/e5/Junnosuke_Suzuki_15-10-2026_(cropped).jpg','Quinntropy','CC BY-SA 4.0'],
  ['伊东纯也','Junya Ito','Q21913126','0/0a/FC_Salzburg_gegen_KRC_Genk_(UEFA_Championsleague_17._September_2019)_12.jpg','Werner100359','CC BY-SA 4.0'],
  ['镰田大地','Daichi Kamada','Q20039495','3/3b/DaichiKamada.jpg','Silesia711','CC BY-SA 4.0'],
  ['小川航基','Koki Ogawa','Q22127681','4/47/GAE_-_NEC_-_53493888105_(Koki_Ogawa).jpg','Carlo Bruil Fotografie','CC BY 2.0'],
  ['前田大然','Daizen Maeda','Q27990906','7/7b/Celtic-20240722-018_(cropped).jpg','Hameltion','CC BY-SA 4.0'],
  ['堂安律','Ritsu Doan','Q20630956','6/6b/Ritsu_Doan_20191301_(cropped).jpg','El Loko Foto','CC BY 4.0',true],
  ['田中碧','Ao Tanaka','Q27920148','3/3a/Fumio_Kishida_with_Japan_National_Football_Team_after_Qatar_World_Cup_(5)_(cropped).jpg','内閣官房内閣広報室 (首相官邸ホームページ)','CC BY 4.0',true],
  ['町野修斗','Shuto Machino','Q47582288','2/2d/2025-04-15_Shūto_Machino.jpg','Lanthan2003','CC BY-SA 4.0'],
  ['中村敬斗','Keito Nakamura','Q45819496','5/55/FC_Red_Bull_Salzburg_gegen_Linzer_ASK_(2022-10-01)a_02.jpg','Werner100359','CC BY-SA 4.0'],
  ['佐野海舟','Kaishu Sano','Q65029955','4/49/Kaishu_Sano_2024_(cropped).jpg','RuinDig/Yuki Uchida','CC BY 4.0',true],
  ['铃木唯人','Yuito Suzuki','Q85884126','6/6f/Yuito_Suzuki.jpg','Keiteay','CC BY 4.0'],
  ['盐贝健人','Kento Shiogai','Q127388493'],
  ['后藤启介','Keisuke Goto','Q114736627'],
  ['铃木彩艳','Zion Suzuki','Q67498669','7/7b/ZION_SUZUKI_-_JPN_vs_THA_-_Friendly_Match_-_2024.01.01.jpg','RuinDig/Yuki Uchida','CC BY 4.0',true],
  ['富安健洋','Takehiro Tomiyasu','Q21286402','2/25/Takehiro_Tomiyasu_2026.JPG','Hans Reefman','CC BY-SA 4.0'],
  ['板仓滉','Ko Itakura','Q20038711','1/12/Kō_Itakura_-_板倉堰.jpg','McRonaldo9','CC BY-SA 4.0'],
  ['三笘薰','Kaoru Mitoma','Q44395063','8/8c/Kaoru_Mitoma.jpg','Keiteay','CC BY 4.0'],
  ['远藤航','Wataru Endo','Q10526787','e/e7/Wataru_Endō_06042025_(2).jpg','Timmy96','CC0 1.0'],
  ['久保建英','Takefusa Kubo','Q27067753','4/49/Takefusa_Kubo_(cropped).jpg','Ali Mohammed Mahdi','CC BY-SA 4.0'],
  ['上田绮世','Ayase Ueda','Q62085431','9/99/Go_Ahead_Eagles_-_Feyenoord_-_53679351240_(Ayase_Ueda).jpg','Carlo Bruil Fotografie','CC BY 2.0'],
]

// Framing for the specific Commons photographs above, not generic per-player defaults.
// Full-body photos often place the face well above the centre of the frame.
const crops:Record<string,[number,number,number]> = {
  '早川友基':[2.25,46,10], '大迫敬介':[2.15,51,6], '长友佑都':[1,50,0],
  '谷口彰悟':[3.8,50,15], '伊藤洋辉':[1.25,50,6], '濑古步梦':[3.5,49,1],
  '菅原由势':[1,50,2], '铃木淳之介':[1.65,84,1], '伊东纯也':[1.75,39,5],
  '镰田大地':[2.1,40,7], '小川航基':[2,62,0], '前田大然':[1,50,0],
  '堂安律':[1,50,0], '田中碧':[1,50,6], '町野修斗':[1,50,0],
  '中村敬斗':[1,50,25], '佐野海舟':[1,50,12], '铃木唯人':[3.15,46,18],
  '铃木彩艳':[1,50,0], '富安健洋':[3.75,54,22], '板仓滉':[1.2,65,4],
  '三笘薰':[2.6,56,8], '远藤航':[2.4,59,3], '久保建英':[1,50,0], '上田绮世':[1,50,0],
}
const key = (s:string) => s.normalize('NFD').replace(/\p{M}/gu,'').trim().replace(/\s+/g,' ').toLowerCase()
const filePage = (file:string) => 'https://commons.wikimedia.org/wiki/File:' + encodeURIComponent(file.replaceAll(' ','_'))
const upload = 'https://upload.wikimedia.org/wikipedia/commons/'
const thumbnails = 'https://thumb.wikimedia.org/wikipedia/commons/thumb/'
const qidPattern = /^Q[1-9]\d*$/

async function api(params:Record<string,string>, host = 'www.wikidata.org') {
  const query = new URLSearchParams({format:'json',origin:'*',...params})
  const response = await fetch(`https://${host}/w/api.php?${query}`, {
    credentials:'omit', referrerPolicy:'no-referrer', signal:AbortSignal.timeout(12000),
  })
  if (!response.ok) throw new Error(String(response.status))
  return response.json()
}

interface Entity {
  labels?: Record<string,{value:string}>
  aliases?: Record<string,{value:string}[]>
  claims?: Record<string,Array<{rank?:string; qualifiers?:{P582?:unknown[]}; mainsnak:{datavalue?:{value:string|{id:string}}}}>>
}

function values(entity:Entity, property:string) {
  return (entity.claims?.[property] ?? []).filter(c => c.rank !== 'deprecated' && !(property === 'P27' && c.qualifiers?.P582)).flatMap(c => {
    const v = c.mainsnak.datavalue?.value
    return typeof v === 'string' ? v : v?.id ?? []
  })
}

function matches(entity:Entity, text:string) {
  return [...Object.values(entity.labels ?? {}), ...Object.values(entity.aliases ?? {}).flat()]
    .some(label => key(label.value) === key(text))
}

async function entities(ids:string[], props:string):Promise<Record<string,Entity>> {
  // Wikidata may keep the Latin spelling only in its multilingual default label.
  return (await api({action:'wbgetentities',ids:ids.join('|'),props,languages:'mul|en|zh|zh-hans|zh-hant|ja'})).entities
}

function plainText(html:string) {
  const template = document.createElement('template')
  template.innerHTML = html
  template.content.querySelectorAll('script,style').forEach(el => el.remove())
  return template.content.textContent?.trim().replace(/\s+/g,' ')
}

async function commons(name:string, file:string):Promise<PortraitSource|null> {
  if (!/^[^|\n/]+\.(jpe?g|png|webp)$/i.test(file)) return null
  const data = await api({action:'query',formatversion:'2',titles:'File:'+file,prop:'imageinfo',
    iiurlwidth:'500',iiprop:'url|extmetadata',iiextmetadatalanguage:'en',iiextmetadatafilter:'Artist|LicenseShortName|Attribution'},'commons.wikimedia.org')
  const page = data.query?.pages?.[0]
  if (page?.title !== 'File:'+file.replaceAll('_',' ')) return null
  const info = page.imageinfo?.[0]
  const license = info?.extmetadata?.LicenseShortName?.value
  const artist = info?.extmetadata?.Artist?.value
  if (!artist || !/^(?:CC BY(?:-SA)? [1234]\.0|CC BY(?:-SA)? 2\.5|CC0(?: 1\.0)?)$/.test(license)) return null
  const creator = plainText(artist)
  const credit = plainText(info.extmetadata.Attribution?.value ?? '')
  if (!creator || /^(unknown( author)?|anonymous|n\/a)$/i.test(creator)) return null
  const author = credit && credit !== creator ? `${creator} (${credit})` : creator
  const url = info.thumburl || info.url
  if (!url.startsWith(upload) && !url.startsWith(thumbnails)) return null
  const path = decodeURIComponent(new URL(url).pathname)
  const title = file.replaceAll(' ','_')
  if (!path.endsWith('/'+title) && !path.includes('/'+title+'/')) return null
  return {name,url,source:filePage(file),author,license}
}

export async function findPortrait(name:string,country:string,originalName?:string,qid?:string):Promise<PortraitSource|null> {
  const search = originalName?.trim() || name.trim()
  const id = qid?.trim().toUpperCase()
  if (!search || !country.trim() || (id && !qidPattern.test(id))) return null
  try {
    const isJapan = ['日本','japan','jpn','jp'].includes(key(country))
    const player = isJapan && japan.find(([cn,en]) => key(name) === cn || key(name) === key(en))
    if (player) {
      const [cn,en,expected,file,author,license,original] = player
      if ((id && id !== expected) || ![cn,key(en)].includes(key(search))) return null
      // Two different Japanese footballers share each of these romanizations.
      if (!id && name.trim() !== cn && ['Hiroki Ito','Junya Ito'].includes(en)) return null
      if (file && author && license) {
        const [dir,hash,title] = file.split('/')
        const encoded = encodeURIComponent(title)
        const path = `${dir}/${hash}/${encoded}`
        const url = original ? upload+path : `${thumbnails}${path}/500px-${encoded}`
        return {name:en,url,source:filePage(title),author,license,crop:crops[cn]}
      }
    }

    const knownId = player ? player[2] : id
    const target = player ? player[1] : search
    let ids = knownId ? [knownId] : []
    if (!knownId) {
      const result = await api({action:'wbsearchentities',language:/\p{Script=Han}/u.test(target)?'zh':'en',search:target,limit:'10'})
      ids = result.search.map((item:{id:string}) => item.id).filter((value:string) => qidPattern.test(value))
      if (!ids.length || result['search-continue']) return null
    }
    const people = await entities(ids,'labels|aliases|claims')
    const candidates = ids.map(i => people[i]).filter(p => p && matches(p,target) &&
      values(p,'P31').includes('Q5') && values(p,'P106').includes('Q937857'))
    const countries = [...new Set(candidates.flatMap(p => values(p,'P27')))]
    if (!countries.length) return null
    const labels = isJapan ? {} : await entities(countries,'labels|aliases')
    const verified = candidates.filter(p => values(p,'P27').some(c => isJapan ? c === 'Q17' : labels[c] && matches(labels[c],country)))
    if (verified.length !== 1) return null
    const file = values(verified[0],'P18')[0]
    const labelsForPlayer = verified[0].labels
    return file ? await commons(labelsForPlayer?.en?.value ?? labelsForPlayer?.mul?.value ?? target,file) : null
  } catch {
    return null
  }
}
