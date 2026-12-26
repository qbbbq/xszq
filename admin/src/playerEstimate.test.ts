import { expect, it } from 'vitest'
import { validAttributes } from './attributes'
import { estimatePlayer, recommendQuality } from './playerEstimate'

it('自动推荐仅接受合法整数，80 自动橙，退役只推荐元老', () => {
  expect([0,1,59,60,69,70,79,80,99,100,80.5,NaN].map(n => recommendQuality(n)))
    .toEqual([0,1,1,7,7,2,2,3,3,0,0,0])
  expect([84,85,99,100].map(n => recommendQuality(n,true))).toEqual([0,4,4,0])
})

it('按主位置与评分推算，来源中的零保留，缺项可识别', () => {
  const raw = { speed: 0, passing: 91 }
  const cf = estimatePlayer(['CF','LW'],80,raw)
  const gk = estimatePlayer(['GK'],80)
  expect(validAttributes(cf)).toBe(true)
  expect(cf).toMatchObject(raw)
  expect(Object.keys(cf).filter(k => !Object.hasOwn(raw,k))).toHaveLength(13)
  expect(cf.shooting).toBeGreaterThan(gk.shooting)
  expect(gk.handling).toBeGreaterThan(cf.handling)
  expect(estimatePlayer(['CF'],70).shooting).toBeLessThan(cf.shooting)
  expect(validAttributes(estimatePlayer([],NaN))).toBe(true)
})
