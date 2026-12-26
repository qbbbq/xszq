import { groups, type Attributes } from './attributes'
import { japanCandidates, type Candidate } from './playerSources'
import { estimatePlayer, recommendQuality } from './playerEstimate'

export interface Draft extends Candidate { quality:number; edited:boolean; included:boolean; portrait_file?:string }
export interface ImportRow extends Omit<Candidate,'attributes'|'original_name'> {
  quality:number; edited:boolean; base_attributes:Attributes; estimated:string[]; birthday:string; portrait_file?:string
}
export interface Batch { key:string; time:number; rows:ImportRow[]; ids:number[] }
export interface Preview { id:number; code:string; error:string }

// Only use verified aliases for this tournament; other names need manual review.
const existingJapan:Record<string,string> = {
  'zion suzuki':'铃木彩艳','takehiro tomiyasu':'富安健洋','kou itakura':'板仓滉',
  'kaoru mitoma':'三笘薰','wataru endo':'远藤航','takefusa kubo':'久保建英','ayase ueda':'上田绮世',
}
export function localizeJapan(c:Candidate):Candidate {
  const key = c.name.trim().toLowerCase()
  const matched = japanCandidates().find(p=>p.original_name?.toLowerCase()===key)
  if (matched) return {...matched,source:c.source,external_id:c.external_id,date:c.date}
  return {...c,name:Object.hasOwn(existingJapan,key)?existingJapan[key]:c.name}
}
export function draft(c:Candidate):Draft {
  return {...c, quality:recommendQuality(c.rating,c.retired), included:true, edited:false}
}
export function toRow(d:Draft):ImportRow {
  const {source,external_id,date,name,country,club,positions,rating,retired,quality,edited,attributes}=d
  return {source,external_id,date,name,country,club,positions:[...positions],rating,retired,quality,edited,birthday:d.birthday??'',
    ...(d.portrait_file ? {portrait_file:d.portrait_file} : {}),
    base_attributes:estimatePlayer(positions,rating,attributes),
    estimated:groups.flatMap(group=>group.map(([k])=>k)).filter(k=>attributes?.[k] == null)}
}
