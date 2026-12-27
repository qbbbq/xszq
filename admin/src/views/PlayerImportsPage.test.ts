import { identity } from '../access'
import { expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus from 'element-plus'
import PlayerImportsPage from './PlayerImportsPage.vue'
import { request } from '../api'
import { findPortrait } from '../portraitSources'

vi.mock('../api',()=>({getPositions:async()=>[],request:vi.fn()}))
vi.mock('../portraitSources',()=>({findPortrait:vi.fn().mockResolvedValue(null)}))

it('变更勾选使旧预览失效，提交失败可用同一批次重试',async()=>{
  const confirm=vi.spyOn(window,'confirm').mockReturnValue(true)
  const wrapper=mount(PlayerImportsPage,{global:{plugins:[ElementPlus]}})
  const button=(text:string)=>wrapper.findAll('button').find(b=>b.text()===text)!
  async function click(text:string){await button(text).trigger('click');await flushPromises()}
  const api=vi.mocked(request)
  try {
    await flushPromises()
    await click('载入日本队 21 名候选')
    expect(findPortrait).not.toHaveBeenCalled()
    api.mockResolvedValueOnce({items:Array(21).fill({error:'',code:'test'})})
    await click('预览并检测')
    expect(button('确认导入').element.disabled).toBe(false)
    await wrapper.get('input[type=checkbox]').setValue(false)
    expect(button('确认导入').element.disabled).toBe(true)
    api.mockResolvedValueOnce({items:Array(20).fill({error:'',code:'test'})})
    await click('预览并检测')
    api.mockRejectedValueOnce(Error('网络中断')).mockRejectedValueOnce(Error('网络中断'))
    await click('确认导入');await click('确认导入')
    expect(api).toHaveBeenCalledTimes(4)
    expect(api.mock.calls[1][2]).toMatchObject({key:expect.any(String),rows:expect.any(Array)})
    expect(api.mock.calls[2]).toEqual(['/player-imports','POST',api.mock.calls[1][2]])
    expect(api.mock.calls[3]).toEqual(api.mock.calls[2])
  } finally {wrapper.unmount();confirm.mockRestore()}
})

it('可预览不代表可导入，导入权限也不单独允许上传头像', async ({ onTestFinished }) => {
  onTestFinished(() => { identity.value = null })
  identity.value = { username: '整理', root: false, permissions: ['imports.view'] }
  const view = mount(PlayerImportsPage, { global: { plugins: [ElementPlus] } })
  await flushPromises()
  const button = (label: string) => view.findAll('button').find(b => b.text() === label)
  await button('载入日本队 21 名候选')!.trigger('click')
  await flushPromises()
  expect(button('预览并检测')).toBeDefined()
  expect(button('确认导入')).toBeUndefined()
  identity.value = { username: '整理', root: false, permissions: ['imports.view', 'imports.edit'] }
  await flushPromises()
  expect(button('确认导入')).toBeDefined()
  expect(button('联网匹配并审核头像')).toBeUndefined()
  expect(view.find('.portrait-button').exists()).toBe(false)
  expect(findPortrait).not.toHaveBeenCalled()
})
