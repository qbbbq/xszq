import { identity } from '../access'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus, { ElMessageBox, ElPagination, ElSelect, type MessageBoxData } from 'element-plus'
import PlayersPage from './PlayersPage.vue'
import PlayerEditor from '../components/PlayerEditor.vue'
import { deletePlayer, getPlayerCountries, getPositions, listPlayers } from '../api'
import { testPlayer, testPositions } from '../test-fixtures'
import type { PlayerPage } from '../types'

vi.mock('../api', () => ({ getPlayerCountries: vi.fn(), getPositions: vi.fn(), listPlayers: vi.fn(), deletePlayer: vi.fn(), getPlayer: vi.fn(), createPlayer: vi.fn(), updatePlayer: vi.fn() }))
const page = (total = 1): PlayerPage => ({ items: [testPlayer()], total, page: 1, page_size: 20 })
const open = () => mount(PlayersPage, { global: { plugins: [ElementPlus] }, attachTo: document.body })
beforeEach(() => {
  vi.mocked(getPlayerCountries).mockResolvedValue({ items: ['日本', '中国'], clubs: ['外地队', '测试队'], next_id: 9100 })
  vi.mocked(getPositions).mockReset().mockResolvedValue(testPositions)
  vi.mocked(listPlayers).mockReset().mockResolvedValue(page())
  vi.mocked(deletePlayer).mockReset().mockResolvedValue(undefined)
})

describe('球员信息列表', () => {
  it('俱乐部选项来自全库而非当前页，保存和删除后重新加载', async () => {
    const wrapper = open(); await flushPromises()
    const editor = wrapper.getComponent(PlayerEditor)
    expect(editor.props('clubs')).toEqual(['外地队', '测试队'])
    vi.mocked(getPlayerCountries).mockResolvedValueOnce({ items: ['中国'], clubs: ['外地队', '新球队'], next_id: 9100 })
    editor.vm.$emit('saved'); await flushPromises()
    expect(editor.props('clubs')).toEqual(['外地队', '新球队'])
    vi.mocked(getPlayerCountries).mockResolvedValueOnce({ items: ['中国'], clubs: ['外地队'], next_id: 9100 })
    vi.spyOn(ElMessageBox, 'confirm').mockResolvedValueOnce('confirm' as MessageBoxData)
    await wrapper.get('[data-test="delete-9001"]').trigger('click'); await flushPromises()
    expect(editor.props('clubs')).toEqual(['外地队'])
  })
  it('显示专属头像，默认、缺失和加载失败时使用游戏默认头像', async () => {
    // The private portrait collection is deliberately absent on a clean CI checkout.
    const portrait = 'sync_' + 'a'.repeat(64) + '.png'
    vi.mocked(listPlayers).mockResolvedValueOnce({...page(3),items:[
      {...testPlayer(105),portrait_default:false,portrait_file:portrait},
      {...testPlayer(106),portrait_file:portrait,portrait_default:true},
      {...testPlayer(107),portrait_default:false,portrait_file:'missing.png'},
    ]})
    const wrapper=open(); await flushPromises()
    const images=wrapper.findAll('.player-name-cell img')
    expect(images).toHaveLength(3)
    expect(images[0].attributes('src')).toBe('/admin/media/portraits/' + portrait)
    await images[0].trigger('error')
    for(const image of images) expect(image.attributes('src')).toContain('face_default.png')
    wrapper.unmount()
  })
  it('同表展示源版本与扩展，保存和删除后以服务端结果为准', async () => {
    vi.mocked(listPlayers).mockResolvedValueOnce({ ...page(927), items: [
      { ...testPlayer(105), source_id: '梅西(世界冠军)', level: null, quality: 8, skill_status: 'implemented', skill_level: 9, deletable: false, delete_reason: '发卡引用' },
      testPlayer(), { ...testPlayer(9002), quality: 7, skill_status: 'none', skill: '', skill_level: null },
    ] })
    const wrapper = open(); await flushPromises()
    for (const label of ['927 个版本', '梅西(世界冠军)', '未提供', '至尊', '不错', '已实现', '未实现', '无技能', '+9']) expect(wrapper.text()).toContain(label)
    expect(wrapper.text()).not.toContain('LV.null')
    expect(wrapper.get('[data-test="delete-105"]').attributes('disabled')).toBeDefined()
    vi.mocked(listPlayers).mockResolvedValueOnce({ ...page(), items: [{ ...testPlayer(), name: '已修改' }] })
    wrapper.getComponent(PlayerEditor).vm.$emit('saved'); await flushPromises()
    expect(wrapper.text()).toContain('已修改')
    vi.spyOn(ElMessageBox, 'confirm').mockResolvedValueOnce('confirm' as MessageBoxData)
    vi.mocked(listPlayers).mockResolvedValue({ ...page(0), items: [] })
    await wrapper.get('[data-test="delete-9001"]').trigger('click'); await flushPromises()
    expect(wrapper.text()).not.toContain('已修改')
    expect(wrapper.text()).toContain('0 个版本')
  })
  it('组合查询并在搜索时回到第一页', async () => {
    const wrapper = open(); await flushPromises()
    expect(listPlayers).toHaveBeenCalledWith({ page: 1, page_size: 20 })
    wrapper.findComponent(ElPagination).vm.$emit('current-change', 2); await flushPromises()
    await wrapper.get('#filter-keyword').setValue('测试')
    const selects = wrapper.findAllComponents(ElSelect)
    selects.find(s => s.attributes('data-test') === 'filter-position')!.vm.$emit('update:modelValue', 'RW')
    selects.find(s => s.attributes('data-test') === 'filter-quality')!.vm.$emit('update:modelValue', 5)
    selects.find(s => s.attributes('data-test') === 'filter-country')!.vm.$emit('update:modelValue', '日本')
    selects.find(s => s.attributes('data-test') === 'filter-player-type')!.vm.$emit('update:modelValue', 'custom')
    await wrapper.get('[data-test="search"]').trigger('click'); await flushPromises()
    expect(listPlayers).toHaveBeenLastCalledWith({ page: 1, page_size: 20, keyword: '测试', quality: 5, position: 'RW', country: '日本', player_type: 'custom' })
    expect(wrapper.text()).toContain('CF / LW / RW')
    await wrapper.get('[data-test="reset"]').trigger('click')
    expect(listPlayers).toHaveBeenLastCalledWith({ page: 1, page_size: 20 })
    await wrapper.get('[data-test="add-player"]').trigger('click'); await flushPromises()
    expect(wrapper.getComponent(PlayerEditor).props('nextId')).toBe(9100)
  })
  it('取消删除不请求，删除末页条目回到有效页', async () => {
    vi.mocked(listPlayers).mockResolvedValue(page(21))
    const wrapper = open(); await flushPromises()
    wrapper.findComponent(ElPagination).vm.$emit('current-change', 2); await flushPromises()
    vi.spyOn(ElMessageBox, 'confirm').mockRejectedValueOnce('cancel').mockResolvedValueOnce('confirm' as MessageBoxData)
    await wrapper.get('[data-test="delete-9001"]').trigger('click'); await flushPromises()
    expect(deletePlayer).not.toHaveBeenCalled()
    vi.mocked(listPlayers).mockResolvedValue(page(20))
    await wrapper.get('[data-test="delete-9001"]').trigger('click'); await flushPromises()
    expect(deletePlayer).toHaveBeenCalledWith(9001)
    expect(listPlayers).toHaveBeenLastCalledWith({ page: 1, page_size: 20 })
  })
  it('只采用最新请求，失败显示错误而非伪造数据', async () => {
    const wrapper = open(); await flushPromises()
    let resolveOld!: (value: PlayerPage) => void
    vi.mocked(listPlayers).mockReturnValueOnce(new Promise(resolve => { resolveOld = resolve })).mockResolvedValueOnce({ ...page(), items: [{ ...testPlayer(), name: '最新结果' }] })
    await wrapper.get('[data-test="search"]').trigger('click')
    await wrapper.get('[data-test="refresh"]').trigger('click'); await flushPromises()
    resolveOld({ ...page(), items: [{ ...testPlayer(), name: '过时结果' }] }); await flushPromises()
    expect(wrapper.text()).toContain('最新结果')
    expect(wrapper.text()).not.toContain('过时结果')
    vi.mocked(listPlayers).mockRejectedValueOnce(new Error('列表读取失败'))
    await wrapper.get('[data-test="refresh"]').trigger('click'); await flushPromises()
    expect(wrapper.text()).toContain('列表读取失败')
    expect(wrapper.text()).not.toContain('最新结果')
  })
})

it('只读球员列表无新增、编辑、头像上传、删除和道具配置入口', async ({ onTestFinished }) => {
  onTestFinished(() => { identity.value = null })
  identity.value = { username: '只读', root: false, permissions: ['players.view'] }
  const wrapper = open()
  await flushPromises()
  expect(wrapper.text()).toContain('测试球员')
  expect(wrapper.text()).not.toContain('装备属性')
  expect(wrapper.find('.portrait-button, [data-test="add-player"], [data-test="edit-9001"], [data-test="delete-9001"]').exists()).toBe(false)
  identity.value = { username: '只读', root: false, permissions: ['players.view', 'players.portrait', 'items.view'] }
  await flushPromises()
  expect(wrapper.find('.portrait-button').exists()).toBe(true)
  expect(wrapper.text()).toContain('装备属性')
  expect(wrapper.find('[data-test="edit-9001"]').exists()).toBe(false)
})
