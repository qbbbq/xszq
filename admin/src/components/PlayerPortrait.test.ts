import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import ElementPlus, { ElSelect } from 'element-plus'
import { expect, it, vi } from 'vitest'
import PlayerEditor from './PlayerEditor.vue'
import PortraitPicker from './PortraitPicker.vue'
import PlayersPage from '../views/PlayersPage.vue'
import { testPlayer, testPositions } from '../test-fixtures'

vi.mock('../portraitSources', () => ({findPortrait: vi.fn().mockResolvedValue(null)}))
const pair = {id:'1'.repeat(64),original:`sync_${'a'.repeat(64)}.png`,card:`sync_${'b'.repeat(64)}.png`}
const player = {...testPlayer(),portrait_file:pair.card,portrait_default:false,portrait_pair:pair}
const global = {plugins:[ElementPlus]}

it.each([null,9001])('资料弹窗 %s 在保存资料时才绑定头像，提交旧文件名和旧配对', async playerId => {
  const api = vi.spyOn(window,'fetch').mockImplementation(async () => Response.json(player))
  const w = mount(PlayerEditor,{props:{modelValue:true,playerId,positions:testPositions,nextId:9001},global,attachTo:document.body})
  await flushPromises()
  const view = new DOMWrapper(document.body)
  if (playerId === null) {
    await view.get('#player-player-id').setValue('500')
    await view.get('#player-name').setValue('新球员')
    const select = (name:string) => w.findAllComponents(ElSelect).find(s => s.attributes('data-test') === name)!
    select('country').vm.$emit('update:modelValue','日本')
    select('positions').vm.$emit('update:modelValue',['CF'])
  }
  await view.get('[data-test=pick-portrait]').trigger('click'); await flushPromises()
  const picker = w.getComponent(PortraitPicker)
  expect(picker.props('versionId')).toBe(9001)
  expect(picker.props('pair')).toEqual(playerId ? pair : undefined)
  picker.vm.$emit('saved',pair.original,pair); await flushPromises()
  expect(api).toHaveBeenCalledTimes(playerId ? 1 : 0)
  expect(view.get<HTMLInputElement>('#player-portrait-file').element.readOnly).toBe(true)
  await view.get('[data-test=save-player]').trigger('click'); await flushPromises()
  const [path,init] = api.mock.calls.at(-1)!
  expect(path).toBe(playerId ? '/admin/api/players/9001' : '/admin/api/players')
  expect(JSON.parse(String(init?.body))).toMatchObject({portrait_file:pair.original,portrait_default:false,
    portrait_change:{pair_id:pair.id,previous:playerId ? pair.card : '',previous_pair_id:playerId ? pair.id : ''}})
  expect(w.emitted('saved')).toHaveLength(1)
})

it('新增切换版本编号撤销配对，手输同步文件名不会发出创建请求', async () => {
  const api = vi.spyOn(window,'fetch').mockImplementation(async () => Response.json(player))
  const w = mount(PlayerEditor,{props:{modelValue:true,playerId:null,positions:testPositions,nextId:9001},global,attachTo:document.body})
  await flushPromises()
  const view = new DOMWrapper(document.body)
  await view.get('[data-test=pick-portrait]').trigger('click'); await flushPromises()
  w.getComponent(PortraitPicker).vm.$emit('saved',pair.card,pair); await flushPromises()
  const file = view.get<HTMLInputElement>('#player-portrait-file')
  expect(file.element.value).toBe(pair.card)
  await view.get('#player-id').setValue('9002'); await flushPromises()
  expect(file.element.value).toBe('')
  await file.setValue(pair.card)
  await view.get('[data-test=save-player]').trigger('click'); await flushPromises()
  expect(view.text()).toContain('不要直接输入同步文件名')
  expect(api).not.toHaveBeenCalled()
})

it('列表头像切换保留版本和并发快照，取消替换不提交',async()=>{
  const api = vi.spyOn(window,'fetch').mockImplementation(async path => Response.json(
    String(path).endsWith('positions') ? {items:testPositions} : {items:[player],total:1,page:1,page_size:20}))
  const confirm = vi.spyOn(window,'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true)
  const w = mount(PlayersPage,{global,attachTo:document.body}); await flushPromises()
  for (const count of [0,1]) {
    await w.get('.portrait-button').trigger('click'); await flushPromises()
    const picker = w.getComponent(PortraitPicker)
    expect(picker.props('pair')).toEqual(pair)
    expect(picker.props('versionId')).toBe(9001)
    const view = new DOMWrapper(document.body)
    await view.get('[data-test=original-choice]').trigger('click')
    await view.get('.el-dialog:has(.picker) button.el-button--primary').trigger('click'); await flushPromises()
    const writes = api.mock.calls.filter(([,init]) => init?.method === 'PUT')
    expect(writes).toHaveLength(count)
    if (count) {
      expect(writes[0][0]).toBe('/admin/api/players/9001/portrait')
      expect(JSON.parse(String(writes[0][1]?.body))).toEqual({file:pair.original,previous:pair.card,pair_id:pair.id,previous_pair_id:pair.id,previous_default:false})
    }
  }
  expect(confirm).toHaveBeenCalledTimes(2)
})

it('单图替换冲突读取最新配对，保留候选，明确再次保存才覆盖',async()=>{
  const file=`sync_${'c'.repeat(64)}.png`
  const latest={...pair,id:'2'.repeat(64)}
  const api=vi.spyOn(window,'fetch').mockResolvedValueOnce(Response.json(player))
    .mockResolvedValueOnce(Response.json({error:'头像已变化'},{status:409}))
    .mockResolvedValueOnce(Response.json({...player,portrait_pair:latest}))
    .mockResolvedValueOnce(Response.json(player))
  const w=mount(PlayerEditor,{props:{modelValue:true,playerId:9001,positions:testPositions},global,attachTo:document.body})
  await flushPromises()
  const view=new DOMWrapper(document.body)
  await view.get('[data-test=pick-portrait]').trigger('click');await flushPromises()
  w.getComponent(PortraitPicker).vm.$emit('saved',file);await flushPromises()
  await view.get('[data-test=save-player]').trigger('click');await flushPromises()
  expect(view.text()).toContain('再次保存将替换')
  expect(api).toHaveBeenCalledTimes(3)
  await view.get('[data-test=save-player]').trigger('click');await flushPromises()
  expect(JSON.parse(String(api.mock.calls[3][1]?.body))).toMatchObject({portrait_file:file,portrait_change:{pair_id:'',previous_pair_id:latest.id}})
})
