import { expect,it } from 'vitest'
import { draft,localizeJapan,toRow } from './playerImports'
import { japanCandidates } from './playerSources'

it('首批二十一人只提交导入字段，区分推算值和人工修改',()=>{
  const rows=japanCandidates().map(draft).map(toRow)
  expect(new Set(rows.map(r=>r.external_id)).size).toBe(21)
  expect(rows.every(r=>r.estimated.length===15 && r.country==='日本' && [2,3].includes(r.quality))).toBe(true)
  expect(rows[0]).not.toHaveProperty('included')
  expect(rows[0]).not.toHaveProperty('original_name')
  const d=draft(japanCandidates()[0]);d.attributes={handling:0}
  expect(toRow(d).base_attributes.handling).toBe(0)
  expect(toRow(d).estimated).not.toContain('handling')
})
it('日本英文名单沿用已知中文名且保留来源标识',()=>{
  const c={...japanCandidates()[0],source:'OpenFootball',external_id:'x',name:'Takefusa KUBO'}
  expect(localizeJapan(c).name).toBe('久保建英')
  expect(localizeJapan({...c,name:'Ritsu DOAN'})).toMatchObject({name:'堂安律',external_id:'x',source:'OpenFootball'})
})
it('仅已确认的头像文件随候选提交，不透传图片来源数据',()=>{
  const candidate=draft(japanCandidates()[0])
  expect(toRow(candidate)).not.toHaveProperty('portrait_file')
  candidate.portrait_file=`sync_${'a'.repeat(64)}.png`
  expect(toRow(candidate).portrait_file).toBe(candidate.portrait_file)
})
