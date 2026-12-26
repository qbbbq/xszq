import { afterEach, expect, it, vi } from 'vitest'
import { japanCandidates, openFootball, parsePlayers, wikidata } from './playerSources'

afterEach(() => { vi.unstubAllGlobals() })

it('离线名单独立、身份唯一，建议不是实测属性', () => {
  const rows = japanCandidates()
  expect(rows).toHaveLength(21)
  expect(new Set(rows.map(r => r.external_id)).size).toBe(21)
  expect(rows.every(r => r.country === '日本' && r.club && r.positions.length && !r.attributes)).toBe(true)
  expect(rows.at(-1)).toMatchObject({name:'后藤启介', club:'SC Freiburg'})
  rows[0].positions.pop()
  expect(japanCandidates()[0].positions).toEqual(['GK'])
})

it('CSV 支持 BOM、引号、换行和零值，缺失身份不编造', () => {
  const [row] = parsePlayers('\uFEFFname,club,positions,speed,passing,retired\r\n"A, B","C""D\nE",cf|rw,0,,false\r\n','csv')
  expect(row).toMatchObject({name:'A, B', club:'C"D\nE', positions:['CF','RW'], rating:0, retired:false, external_id:''})
  expect(row.attributes).toEqual({speed:0})
  expect(() => parsePlayers('name,club\n"A,B','csv')).toThrow()
})

it('本地同名或重复来源行保留供冲突预览，拒绝无效值', () => {
  const one = {source:'test',external_id:'001',name:'A',positions:['CM'],attributes:{speed:12,shooting:null}}
  const rows = parsePlayers(JSON.stringify([one,one,{...one,external_id:'002'}]),'json')
  expect(rows.map(r => r.external_id)).toEqual(['001','001','002'])
  expect(rows[0].attributes).toEqual({speed:12})
  expect(() => parsePlayers('[{"retired":"maybe"}]','json')).toThrow()
  expect(() => parsePlayers('[{"attributes":{"speed":-1}}]','json')).toThrow()
})

it('按比赛侧取首发、替补及换上球员，跨场去重，不把出场当作评分', async () => {
  const side = {starter:[{name:'A One'}],bench:[{name:'B'}],subs:[{on:'C'}]}
  vi.stubGlobal('fetch',vi.fn().mockResolvedValue({ok:true,json:async () => ({matches:[
    {team1:'X',team2:'Japan',date:'2026-06-14',lineup:[{starter:[{name:'Other'}]},side]},
    {team1:'Japan',team2:'Y',date:'2026-06-20',lineup:[{starter:[{name:'A ONE'}]}]},
  ]})}))
  const rows = await openFootball('Japan','日本')
  expect(rows.map(r => r.name)).toEqual(['A One','B','C'])
  expect(rows[0]).toMatchObject({country:'日本',positions:[],rating:0,club:''})
})

it('Wikidata 跨域补充，不用已结束的俱乐部或空字段覆盖原值', async () => {
  const claim = (id:string) => ({mainsnak:{datavalue:{value:{id}}}})
  const response = (entities:unknown) => ({ok:true,json:async () => ({entities})})
  const fetcher = vi.fn().mockResolvedValueOnce(response({Q1:{claims:{P27:[claim('Q17')],P413:[claim('Q201330')],
    P54:[{...claim('Q2'),qualifiers:{P582:[{}]}},claim('Q3')]}}}))
    .mockResolvedValueOnce(response({Q17:{labels:{zh:{value:'日本'}}},Q3:{labels:{en:{value:'Club FC'}}},Q201330:{labels:{en:{value:'goalkeeper'}}}}))
  vi.stubGlobal('fetch',fetcher)
  expect(await wikidata('Q1')).toEqual({country:'日本',club:'Club FC',positions:['GK']})
  expect(String(fetcher.mock.calls[0][0])).toContain('origin=*')
})

it('国家队不是俱乐部，宽泛位置不细分，二次查询限流也保留生日', async () => {
  const person = {claims:{
    P569:[{mainsnak:{datavalue:{value:{precision:11,time:'+1996-08-05T00:00:00Z'}}}}],
    P54:[{mainsnak:{datavalue:{value:{id:'Q170566'}}}}],
    P413:[{mainsnak:{datavalue:{value:{id:'Q193592'}}}}],
  }}
  const first = {ok:true,json:async () => ({entities:{Q20039495:person}})}
  const fetcher = vi.fn().mockResolvedValueOnce(first).mockResolvedValueOnce({ok:true,json:async () => ({entities:{
    Q170566:{labels:{en:{value:"Japan men's national football team"}}},
    Q193592:{labels:{en:{value:'midfielder'}}},
  }})}).mockResolvedValueOnce(first).mockResolvedValueOnce({ok:false,status:429})
  vi.stubGlobal('fetch',fetcher)
  expect(await wikidata('Q20039495')).toEqual({birthday:'1996-08-05'})
  expect(await wikidata('Q20039495')).toEqual({birthday:'1996-08-05'})
})

it('离线不产生其他来源的记录，仍可使用名单与文件', async () => {
  vi.stubGlobal('fetch',vi.fn().mockRejectedValue(new Error('offline')))
  await expect(wikidata('Q1')).resolves.toEqual({})
  await expect(openFootball('Japan','日本')).rejects.toThrow()
  expect(japanCandidates()).toHaveLength(21)
  expect(parsePlayers('name\nA','csv')[0].name).toBe('A')
})
