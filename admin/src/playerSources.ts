import { groups, type Attributes } from './attributes'

export interface Candidate {
  source: string
  external_id: string
  name: string
  country: string
  club: string
  positions: string[]
  rating: number
  retired: boolean
  date: string
  attributes?: Partial<Attributes>
  original_name?: string
  birthday?: string
}

export function japanCandidates(): Candidate[] {
  // https://www.jfa.jp/eng/samuraiblue/worldcup_2026/member.html
  // Roster and tournament clubs only. Positions and ratings are game suggestions.
  const roster: [string,string,string,string,number][] = [
    ['早川友基','Tomoki Hayakawa','Kashima Antlers','GK',71],
    ['大迫敬介','Keisuke Osako','Sanfrecce Hiroshima','GK',73],
    ['长友佑都','Yuto Nagatomo','F.C.Tokyo','LB|RB',70],
    ['谷口彰悟','Shogo Taniguchi','Sint-Truidense VV','CB',74],
    ['渡边刚','Tsuyoshi Watanabe','Feyenoord Rotterdam','CB',76],
    ['伊藤洋辉','Hiroki Ito','Bayern Munich','CB|LB',80],
    ['濑古步梦','Ayumu Seko','Le Havre AC','CB',73],
    ['菅原由势','Yukinari Sugawara','Werder Bremen','RB|WM',76],
    ['铃木淳之介','Junnosuke Suzuki','FC Copenhagen','CB|CDM',72],
    ['伊东纯也','Junya Ito','KRC Genk','RW|WM',78],
    ['镰田大地','Daichi Kamada','Crystal Palace','CAM|CM',80],
    ['小川航基','Koki Ogawa','NEC Nijmegen','CF',74],
    ['前田大然','Daizen Maeda','Celtic FC','LW|CF',77],
    ['堂安律','Ritsu Doan','Eintracht Frankfurt','RW|WM',80],
    ['田中碧','Ao Tanaka','Leeds United','CM|CDM',77],
    ['町野修斗','Shuto Machino','Borussia Monchengladbach','CF',75],
    ['中村敬斗','Keito Nakamura','Stade de Reims','LW',76],
    ['佐野海舟','Kaishu Sano','Mainz 05','CDM|CM',79],
    ['铃木唯人','Yuito Suzuki','SC Freiburg','CAM|CF',74],
    ['盐贝健人','Kento Shiogai','VfL Wolfsburg','CF',71],
    ['后藤启介','Keisuke Goto','SC Freiburg','CF',71],
  ]
  return roster.map(([name,original_name,club,positions,rating]) => ({
    source:'JFA', external_id:`wc2026-jpn-${original_name.toLowerCase().replaceAll(' ','-')}`,
    name, original_name, country:'日本', club, positions:positions.split('|'), rating, retired:false, date:'2026-06-12',
  }))
}

function csvRows(text: string) {
  const rows: string[][] = []
  let row: string[] = [], field = '', quoted = false, closed = false
  for (let i = 0; i <= text.length; i++) {
    const c = text[i] ?? '\n'
    if (quoted) {
      if (c !== '"') field += c
      else if (text[i+1] === '"') { field += '"'; i++ }
      else { quoted = false; closed = true }
    } else if (c === ',' || c === '\n' || c === '\r') {
      row.push(field.trim())
      field = ''
      closed = false
      if (c !== ',') {
        if (row.some(Boolean)) rows.push(row)
        row = []
      }
    } else if (c === '"' && !field && !closed) quoted = true
    else if (closed || c === '"') throw new Error('CSV 引号位置错误')
    else field += c
  }
  if (quoted) throw new Error('CSV 引号未闭合')
  const headers = rows.shift() ?? []
  if (headers.includes('') || new Set(headers).size !== headers.length) throw new Error('CSV 表头为空或重复')
  return rows.map((cells,i) => {
    if (cells.length !== headers.length) throw new Error(`CSV 第 ${i+2} 行列数不符`)
    return Object.fromEntries(headers.map((key,j) => [key,cells[j]]))
  })
}

export function parsePlayers(text: string, format: 'csv'|'json'): Candidate[] {
  text = text.replace(/^\uFEFF/,'')
  const rows: unknown = format === 'csv' ? csvRows(text) : JSON.parse(text)
  if (!Array.isArray(rows)) throw new Error('JSON 须为球员数组')
  // Keep file duplicates visible to batch conflict review; never merge by name.
  return rows.map((row,i) => {
    const invalid = (key: string): never => { throw new Error(`第 ${i+1} 条 ${key} 无效`) }
    if (!row || typeof row !== 'object' || Array.isArray(row)) return invalid('球员')
    function field(key: string): string {
      const value = row[key] ?? ''
      if (key === 'external_id' && Number.isSafeInteger(value)) return String(value)
      return typeof value === 'string' ? value.trim() : invalid(key)
    }
    function integer(value: unknown, key: string) {
      if (value == null || value === '') return undefined
      if (typeof value === 'string' && /^\d+$/.test(value)) value = Number(value)
      if (typeof value !== 'number' || !Number.isSafeInteger(value) || value < 0 || value > 9999) return invalid(key)
      return value
    }
    const retired = row.retired ?? false
    if (![true,false,1,0,'true','false','1','0',''].includes(retired)) return invalid('retired')
    const positions = Array.isArray(row.positions) ? row.positions : field('positions').split(/[|,;/\s]+/)
    const candidate: Candidate = {
      source:field('source'), external_id:field('external_id'), name:field('name'), country:field('country'),
      club:field('club'), date:field('date'), rating:integer(row.rating,'rating') ?? 0,
      retired:[true,1,'true','1'].includes(retired),
      positions:positions.map((p: unknown) => typeof p === 'string' ? p.trim().toUpperCase() : invalid('positions')).filter(Boolean),
    }
    if (field('birthday')) candidate.birthday = field('birthday')
    if (field('original_name')) candidate.original_name = field('original_name')
    const attrs = format === 'csv' ? row : row.attributes ?? {}
    if (typeof attrs !== 'object' || Array.isArray(attrs)) return invalid('attributes')
    for (const [key] of groups.flat()) {
      const value = integer(attrs[key], key)
      if (value !== undefined) (candidate.attributes ??= {})[key] = value
    }
    return candidate
  })
}

async function getJSON(url: string) {
  const response = await fetch(url, { signal: AbortSignal.timeout(12000) })
  if (!response.ok) throw new Error(`数据源请求失败 (${response.status})`)
  return response.json()
}

interface Lineup {
  starter?: {name: string}[]
  bench?: {name: string}[]
  subs?: {on: string}[]
}

export async function openFootball(team: string, country: string): Promise<Candidate[]> {
  const data = await getJSON('https://raw.githubusercontent.com/openfootball/worldcup.json/master/2026/worldcup-full.json')
  if (!Array.isArray(data?.matches)) throw new Error('OpenFootball 赛事格式无效')
  const result = new Map<string,Candidate>()
  const normalize = (s: string) => s.normalize('NFC').trim().replace(/\s+/g,' ').toLowerCase()
  const target = normalize(team)
  for (const match of data.matches) {
    const side = [match.team1,match.team2].findIndex(t => typeof t === 'string' && normalize(t) === target)
    if (side < 0) continue
    const lineup: Lineup = match.lineup?.[side] ?? {}
    const players = [...lineup.starter ?? [], ...lineup.bench ?? [], ...(lineup.subs ?? []).map(s => ({name:s.on}))]
    for (const player of players) {
      const name = player.name?.trim()
      if (!name) continue
      // This feed has names, not globally unique person IDs. Scope keys to team and tournament.
      const external_id = `wc2026:${target}:${normalize(name)}`
      if (!result.has(external_id)) result.set(external_id, {
        source:'OpenFootball', external_id, name, original_name:name, country:country.trim(),
        club:'', positions:[], rating:0, retired:false, date:match.date ?? '',
      })
    }
  }
  return [...result.values()]
}

interface Claim {
  rank?: string
  mainsnak: {datavalue?: {value: {id?: string; time?: string; precision?: number}}}
  qualifiers?: Record<string,unknown[]>
}
interface Entity {
  claims?: Record<string,Claim[]>
  labels?: Record<string,{value:string}>
}

const positionCodes: Record<string,string> = {
  goalkeeper:'GK', 'centre-back':'CB', 'center back':'CB', 'left-back':'LB', 'right-back':'RB',
  'central midfielder':'CM', 'defensive midfielder':'CDM', 'attacking midfielder':'CAM',
  'left winger':'LW', 'right winger':'RW', 'centre-forward':'CF', striker:'CF',
}

export async function wikidata(qid: string): Promise<Partial<Candidate>> {
  qid = qid.trim().toUpperCase()
  if (!/^Q[1-9]\d*$/.test(qid)) return {}
  const result: Partial<Candidate> = {}
  async function entities(ids: string[], props: string): Promise<Record<string,Entity>> {
    const params = new URLSearchParams({action:'wbgetentities',format:'json',origin:'*',ids:ids.join('|'),props,languages:'zh-hans|zh|en'})
    return (await getJSON(`https://www.wikidata.org/w/api.php?${params}`)).entities ?? {}
  }
  try {
    const person = (await entities([qid],'claims|labels'))[qid]
    if (!person?.claims) return result
    const claims = (key:string) => (person.claims?.[key] ?? []).filter(c => c.rank !== 'deprecated')
    const birth = claims('P569')[0]?.mainsnak.datavalue?.value
    if (birth?.precision === 11 && birth.time?.match(/^\+\d{4}-\d{2}-\d{2}T/)) result.birthday = birth.time.slice(1,11)
    const ids = (key:string) => claims(key).filter(c => !c.qualifiers?.P582)
      .flatMap(c => c.mainsnak.datavalue?.value.id ?? [])
    const countries = ids('P27'), teams = ids('P54'), roles = ids('P413')
    const refs = [...new Set([...countries,...teams,...roles])]
    if (!refs.length) return result
    const related = await entities(refs,'labels')
    const label = (id:string) => {
      const labels = related[id]?.labels
      return labels?.['zh-hans']?.value || labels?.zh?.value || labels?.en?.value
    }
    if (countries.length === 1 && label(countries[0])) result.country = label(countries[0])
    const clubs = teams.filter(id => !/national .*team|国家队|國家隊/i.test(related[id]?.labels?.en?.value ?? label(id) ?? ''))
    if (clubs.length === 1 && label(clubs[0])) result.club = label(clubs[0])
    const positions = roles.map(id => positionCodes[related[id]?.labels?.en?.value.toLowerCase() ?? '']).filter(Boolean)
    if (positions.length) result.positions = [...new Set(positions)]
  } catch {
    // Optional enrichment: an offline or throttled request must not clear existing fields.
  }
  return result
}
