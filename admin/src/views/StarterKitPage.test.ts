import { identity } from '../access'
import { expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus, { ElSelectV2 } from 'element-plus'
import StarterKitPage from './StarterKitPage.vue'

const empty = { revision: 3, items: [], cards: [], gear: [] }
it('允许单独发放新手点券，拒绝负数、小数和超上限数量', async () => {
  const { view, save, http } = await open(empty)
  const amount = view.get('[name=vouchers]')
  for (const bad of ['-1', '1.5', '10000000']) {
    await amount.setValue(bad)
    expect(save.attributes('disabled')).toBeDefined()
  }
  await amount.setValue('888')
  http.mockResolvedValueOnce(Response.json({ ...empty, revision: 4, vouchers: 888 }))
  await save.trigger('click')
  await flushPromises()
  expect(JSON.parse(String(http.mock.calls[2][1]?.body))).toEqual({ ...empty, vouchers: 888 })
  expect(view.text()).toContain('版本 4 · 已保存')
})
const kit = { revision: 3, items: [{ id: 8, quantity: 1 }], cards: [{ version_id: 8, level: 1, quantity: 1 }], gear: [{ kind: 'shoe', level: 0, quantity: 1 }] }
const options = { items: [{ id: 8, name: '训练券' }], cards: [{ version_id: 8, name: '前锋', quality: 5 }], gear: [{ kind: 'shoe', name: '球鞋' }] }
async function open(data = kit, catalog = Response.json(options)) {
  const http = vi.fn<typeof fetch>().mockResolvedValueOnce(Response.json(data)).mockResolvedValueOnce(catalog)
  vi.stubGlobal('fetch', http)
  const view = mount(StarterKitPage, { global: { plugins: [ElementPlus] } })
  await flushPromises()
  expect(http.mock.calls.map(([url]) => url)).toEqual(['/admin/api/starter-kit', '/admin/api/starter-kit/options'])
  const button = (text: string) => view.findAll('button').find(b => b.text() === text)!
  return { view, http, button, save: button('保存配置') }
}

it('按版本搜索并添加三类物品，保存完整配置后采用新版本', async () => {
  const { view, http, button, save } = await open(empty)
  const selects = view.findAllComponents(ElSelectV2)
  expect(selects[1].props('filterable')).toBe(true)
  expect(selects[1].props('options')).toEqual([{ value: 8, label: '前锋 · 版本 #8 · 品质 5' }])
  for (const [i, name] of ['道具', '球员卡', '装备'].entries()) {
    selects[i].vm.$emit('update:modelValue', i === 2 ? 'shoe' : 8)
    await flushPromises()
    await button(`添加${name}`).trigger('click')
  }
  expect(view.text()).toContain('训练券')
  expect(view.text()).toContain('球鞋')
  http.mockResolvedValueOnce(Response.json({ ...kit, revision: 4 }))
  await save.trigger('click')
  await flushPromises()
  expect(http).toHaveBeenLastCalledWith('/admin/api/starter-kit', expect.objectContaining({ method: 'PUT', body: JSON.stringify(kit) }))
  expect(view.text()).toContain('版本 4 · 已保存')
  expect(save.attributes('disabled')).toBeDefined()
})

it('校验整数、数量和等级边界，卡装备合计允许 1000', async () => {
  const { view, save, http } = await open()
  const [item, card, gear] = view.findAll('[name=quantity]')
  const [level, enhancement] = view.findAll('[name=level]')
  for (const [input, bad, good] of [[item,'10000','9999'], [level,'0','9'], [enhancement,'-1','9'],
    [enhancement,'10','0'], [card,'1.5','999'], [gear,'2','1'], [card,'1000','999']] as const) {
    await input.setValue(bad)
    expect(save.attributes('disabled')).toBeDefined()
    await input.setValue(good)
    expect(save.attributes('disabled')).toBeUndefined()
  }
  expect(view.text()).toContain('1000 / 1000')
  expect(http).toHaveBeenCalledTimes(2)
})

it('删除全部后须确认才提交空数组', async () => {
  const { button, http, save } = await open()
  for (let i = 0; i < 3; i++) await button('删除').trigger('click')
  vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true)
  await save.trigger('click')
  expect(http).toHaveBeenCalledTimes(2)
  http.mockResolvedValueOnce(Response.json({ ...empty, revision: 4 }))
  await save.trigger('click')
  await flushPromises()
  expect(JSON.parse(String(http.mock.calls[2][1]?.body))).toEqual(empty)
})

it('加载不完整禁止写入；保存失败保留草稿，冲突后必须重新加载', async () => {
  const failure = (status: number) => Response.json({ error: '请求失败' }, { status })
  const { view, button, http, save } = await open(kit, failure(500))
  expect(save.attributes('disabled')).toBeDefined()
  const reload = async () => { await button('重新加载').trigger('click'); await flushPromises() }
  http.mockResolvedValueOnce(Response.json(kit)).mockResolvedValueOnce(Response.json(options))
  await reload()
  await view.get('[name=quantity]').setValue('12')
  for (const response of [failure(500), Response.json(kit), failure(409)]) {
    http.mockResolvedValueOnce(response)
    await save.trigger('click')
    await flushPromises()
    expect((view.get('[name=quantity]').element as HTMLInputElement).value).toBe('12')
  }
  expect(view.text()).toContain('版本冲突')
  expect(save.attributes('disabled')).toBeDefined()
  vi.spyOn(window, 'confirm').mockReturnValue(true)
  http.mockResolvedValueOnce(Response.json(empty)).mockResolvedValueOnce(failure(500))
  await reload()
  expect(view.text()).toContain('未保存')
  http.mockResolvedValueOnce(Response.json({ ...empty, revision: 5 })).mockResolvedValueOnce(Response.json(options))
  await reload()
  expect(view.text()).toContain('版本 5')
  expect(view.text()).not.toContain('版本冲突')
})

it('只读可见已有物品，不能添加、删除或提交配置', async ({ onTestFinished }) => {
  onTestFinished(() => { identity.value = null })
  identity.value = { username: '查看', root: false, permissions: ['starter.view'] }
  const { view, button, http } = await open()
  expect(view.get('[name=vouchers]').attributes('disabled')).toBeDefined()
  expect(button('保存配置')).toBeUndefined()
  expect(button('删除')).toBeUndefined()
  expect(view.findComponent(ElSelectV2).exists()).toBe(false)
  expect(http).toHaveBeenCalledTimes(2)
})
