import { expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus from 'element-plus'
import DrawPage from './DrawPage.vue'

const veteran = { pool:'veteran', revision:2, catalog_snapshot:'first', name:'元老包', enabled:true, single_price:100, ten_price:1000,
  version_ids:[9], bands:[{min:80,max:99,bp:10000}], specials:[] }
const orange = { ...veteran, pool:'orange', catalog_snapshot:'orange', version_ids:[103,2601001], bands:[{min:80,max:99,bp:0}],
  specials:[{version_id:103,bp:5000},{version_id:2601001,bp:5000}] }
function response(snapshot = 'first') {
  return Response.json({ can_write:true, configs:[orange,{...veteran,catalog_snapshot:snapshot}], diagnostics:{},
    options:{ orange:orange.version_ids.map(version_id => ({version_id,rating:92,quality:3})), veteran:[{version_id:9,rating:90,quality:4}] } })
}
async function open(snapshot?: string) {
  const fetch = vi.fn().mockResolvedValueOnce(response(snapshot))
  vi.stubGlobal('fetch',fetch)
  vi.spyOn(window,'confirm').mockReturnValue(true)
  const view = mount(DrawPage,{global:{plugins:[ElementPlus]}})
  await flushPromises()
  async function click(text: string) {
    await view.findAll('button').find(b => b.text() === text)!.trigger('click')
    await flushPromises()
  }
  await click('元老池')
  await view.get('[name=name]').setValue('草稿')
  return { view, fetch, click }
}

it('提交预览快照，409 不覆盖草稿，显式刷新后采用新快照', async () => {
  const { view, fetch, click } = await open()
  fetch.mockResolvedValueOnce(Response.json({error:'版本冲突'},{status:409}))
  await click('发布配置')
  expect(JSON.parse(fetch.mock.calls[1][1].body)).toEqual({...veteran,name:'草稿'})
  expect(view.get('[role=alert]').text()).toMatch(/目录.*重新加载/)
  expect(view.get<HTMLInputElement>('[name=name]').element.value).toBe('草稿')
  await click('发布配置')
  expect(fetch).toHaveBeenCalledTimes(2)
  fetch.mockResolvedValueOnce(response('second'))
  await click('重新加载')
  fetch.mockResolvedValueOnce(Response.json({error:'冲突'},{status:409}))
  await click('发布配置')
  expect(JSON.parse(fetch.mock.calls[3][1].body).catalog_snapshot).toBe('second')
})

it('另一池发布后的自动刷新不能替旧草稿确认新目录', async () => {
  const { view, fetch, click } = await open()
  await click('橙卡池')
  fetch.mockResolvedValueOnce(Response.json(orange)).mockResolvedValueOnce(response('second'))
  await click('发布配置')
  await click('元老池')
  expect(view.get<HTMLInputElement>('[name=name]').element.value).toBe('草稿')
  expect(view.text()).toMatch(/目录.*重新加载/)
  await click('发布配置')
  expect(fetch).toHaveBeenCalledTimes(3)
})

it('缺少目录快照时不发 PUT', async () => {
  const { fetch, click } = await open('')
  await click('发布配置')
  expect(fetch).toHaveBeenCalledTimes(1)
})
