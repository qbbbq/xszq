import { identity } from '../access'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import ElementPlus, { ElMessage, ElMessageBox, ElPagination, ElSelect, type MessageBoxData } from 'element-plus'
import FormationsPage from './FormationsPage.vue'
import FormationEditor from '../formations/FormationEditor.vue'
import FormationPreview from '../formations/FormationPreview.vue'
import { uniform } from '../attributes'
import { getPositions } from '../api'
import { copyFormation, deleteFormation, formationOptions, formationPlaces, getFormation, listFormations, previewFormations, saveFormation } from '../formations/api'
import { testPlaces } from '../formations/testPlaces'
import { defaultFormation, toFormationInput } from '../formations/rules'
import type { Formation, FormationPage } from '../formations/types'
import { testPositions } from '../test-fixtures'

vi.mock('../api', () => ({ getPositions: vi.fn() }))
vi.mock('../formations/api', () => ({ formationPlaces: vi.fn(), listFormations: vi.fn(), formationOptions: vi.fn(), getFormation: vi.fn(), saveFormation: vi.fn(), copyFormation: vi.fn(), deleteFormation: vi.fn(), previewFormations: vi.fn() }))

function record(overrides: Partial<Formation> = {}): Formation {
  return { ...defaultFormation(), id: 1, name: '1-4-1A', front_count: 1, midfield_count: 4, back_count: 1, referenced_by: [], description: '控球模板', bonuses: [{ scope: 'all', stat: 'attack', percent: 20 }], counters: [{ target_formation_id: 2, scope: 'front', stat: 'defense', percent: 10 }, { target_formation_id: 2, scope: 'all', stat: 'attack', percent: 5 }], ...overrides }
}
const options = [{ id: 1, name: '1-4-1A', enabled: false }, { id: 2, name: '1-4-1B', enabled: true }]
const page = (total = 1, items = [record()]): FormationPage => ({ items, total, page: 1, page_size: 20 })
const open = () => mount(FormationsPage, { global: { plugins: [ElementPlus] }, attachTo: document.body })
const body = () => new DOMWrapper(document.body)
const leave = (wrapper: ReturnType<typeof open>) => (wrapper.vm as unknown as { confirmLeave: () => Promise<boolean> }).confirmLeave()
function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: unknown) => void
  const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no })
  return { promise, resolve, reject }
}
const confirmed = () => vi.spyOn(ElMessageBox, 'confirm').mockResolvedValue('confirm' as MessageBoxData)
beforeEach(() => {
  vi.mocked(formationPlaces).mockReset().mockResolvedValue(testPlaces)
  vi.mocked(getPositions).mockReset().mockResolvedValue(testPositions)
  vi.mocked(listFormations).mockReset().mockResolvedValue(page())
  vi.mocked(formationOptions).mockReset().mockResolvedValue(options)
  vi.mocked(getFormation).mockReset().mockResolvedValue(record())
  vi.mocked(saveFormation).mockReset().mockResolvedValue(record({ enabled: true }))
  vi.mocked(copyFormation).mockReset().mockResolvedValue(record({ id: 3, name: '1-4-1C', enabled: false }))
  vi.mocked(deleteFormation).mockReset().mockResolvedValue(undefined)
  vi.mocked(previewFormations).mockReset()
})
afterEach(() => { ElMessage.closeAll(); ElMessageBox.close() })

describe('阵型模板列表', () => {
  it('展示名称、七人人数、状态、说明、增益克制摘要和比赛生效范围', async () => {
    const wrapper = open(); await flushPromises()
    for (const text of ['名称', '人数', '状态', '说明', '增益克制摘要', '操作', '1-4-1A', '后卫 1 / 中场 4 / 前锋 1', '门将 1', '停用', '控球模板', '全队（含门将）进攻 +20%', '1-4-1B', '前锋防守 -10%', '克制目标 1 个', '友谊赛和玩家挑战赛']) expect(wrapper.text()).toContain(text)
    expect(listFormations).toHaveBeenCalledWith({ page: 1, page_size: 20 })
    expect(getPositions).toHaveBeenCalledOnce()
    expect(formationOptions).toHaveBeenCalledOnce()
    expect(await leave(wrapper)).toBe(true)
  })

  it('组合筛选保留停用 false、查询回到首页、分页和重置', async () => {
    vi.mocked(listFormations).mockResolvedValue(page(51))
    const wrapper = open(); await flushPromises()
    wrapper.getComponent(ElPagination).vm.$emit('current-change', 2); await flushPromises()
    expect(listFormations).toHaveBeenLastCalledWith({ page: 2, page_size: 20 })
    await wrapper.get('#formation-keyword').setValue('  1-4-1  ')
    wrapper.getComponent(ElSelect).vm.$emit('update:modelValue', false)
    await wrapper.get('[data-test="search"]').trigger('click'); await flushPromises()
    expect(listFormations).toHaveBeenLastCalledWith({ page: 1, page_size: 20, keyword: '1-4-1', enabled: false })
    wrapper.getComponent(ElPagination).vm.$emit('size-change', 10); await flushPromises()
    expect(listFormations).toHaveBeenLastCalledWith({ page: 1, page_size: 10, keyword: '1-4-1', enabled: false })
    wrapper.getComponent(ElSelect).vm.$emit('update:modelValue', true)
    await wrapper.get('[data-test="search"]').trigger('click'); await flushPromises()
    expect(listFormations).toHaveBeenLastCalledWith(expect.objectContaining({ enabled: true }))
    await wrapper.get('[data-test="reset"]').trigger('click'); await flushPromises()
    expect(listFormations).toHaveBeenLastCalledWith({ page: 1, page_size: 10 })
    expect((wrapper.get('#formation-keyword').element as HTMLInputElement).value).toBe('')
  })

  it('真实状态下拉支持选择停用和清空回到全部状态', async () => {
    const wrapper = open(); await flushPromises()
    await wrapper.get('.el-select__wrapper').trigger('click'); await flushPromises()
    await body().findAll('.el-select-dropdown__item').find(option => option.text() === '停用')!.trigger('click'); await flushPromises()
    await wrapper.get('[data-test="search"]').trigger('click'); await flushPromises()
    expect(listFormations).toHaveBeenLastCalledWith(expect.objectContaining({ enabled: false }))
    await wrapper.get('.el-select').trigger('mouseenter'); await flushPromises()
    await wrapper.get('.el-select__clear').trigger('click'); await flushPromises()
    await wrapper.get('[data-test="search"]').trigger('click'); await flushPromises()
    expect(listFormations).toHaveBeenLastCalledWith({ page: 1, page_size: 20, keyword: '', enabled: undefined })
  })

  it('展示加载、空态、筛选空态及可刷新错误', async () => {
    const pending = deferred<FormationPage>()
    vi.mocked(listFormations).mockReturnValueOnce(pending.promise)
    const wrapper = open(); await flushPromises()
    expect(wrapper.get('.el-table__empty-text').text()).toContain('正在加载')
    expect(wrapper.find('.el-loading-mask').exists()).toBe(true)
    pending.resolve(page(0, [])); await flushPromises()
    expect(wrapper.get('.el-table__empty-text').text()).toContain('暂无阵型')
    vi.mocked(listFormations).mockResolvedValue(page(0, []))
    await wrapper.get('#formation-keyword').setValue('不存在')
    await wrapper.get('[data-test="search"]').trigger('click'); await flushPromises()
    expect(wrapper.get('.el-table__empty-text').text()).toContain('没有匹配')
    vi.mocked(listFormations).mockRejectedValueOnce(new Error('列表读取失败'))
    await wrapper.get('[data-test="refresh"]').trigger('click'); await flushPromises()
    expect(wrapper.text()).toContain('列表读取失败')
    expect(wrapper.get('.el-table__empty-text').text()).toContain('加载失败')
    vi.mocked(listFormations).mockResolvedValue(page())
    await wrapper.get('[data-test="refresh"]').trigger('click'); await flushPromises()
    expect(wrapper.text()).toContain('控球模板')
    expect(wrapper.text()).not.toContain('列表读取失败')
  })

  it('显式刷新同步空 options，使其他管理员新建的模板可从真实预览下拉选择', async () => {
    vi.mocked(listFormations).mockResolvedValueOnce(page(0, []))
    vi.mocked(formationOptions).mockResolvedValueOnce([])
    const wrapper = open(); await flushPromises()
    expect(wrapper.get('[data-test="preview"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-test="refresh"]').trigger('click'); await flushPromises()
    expect(wrapper.text()).toContain('控球模板')
    expect(wrapper.get('[data-test="preview"]').attributes('disabled')).toBeUndefined()
    await wrapper.get('[data-test="preview"]').trigger('click'); await flushPromises()
    await body().get('#preview-left').trigger('click'); await flushPromises()
    const choices = new DOMWrapper(document.getElementById(body().get('#preview-left').attributes('aria-controls')!)!)
    expect(choices.findAll('.el-select-dropdown__item').map(option => option.text())).toEqual(['1-4-1A（停用）', '1-4-1B'])
    await choices.findAll('.el-select-dropdown__item')[1]!.trigger('click'); await flushPromises()
    vi.mocked(previewFormations).mockRejectedValueOnce(new Error('仅验证选项请求'))
    await body().get('[data-test="run-preview"]').trigger('click'); await flushPromises()
    expect(previewFormations).toHaveBeenCalledWith(2, 2, uniform(100))
    expect(formationOptions).toHaveBeenCalledTimes(2)
  })

  it('显式刷新同步真实克制目标下拉的改名、状态和增删', async () => {
    const latestOptions = [options[0]!, { id: 2, name: '2-3-1C', enabled: false }, { id: 4, name: '1-3-2D', enabled: true }]
    vi.mocked(formationOptions).mockResolvedValueOnce([...options, { id: 3, name: '已删除模板', enabled: true }]).mockResolvedValue(latestOptions)
    vi.mocked(getFormation).mockResolvedValue(record({ counters: [] }))
    const wrapper = open(); await flushPromises()
    await wrapper.get('[data-test="refresh"]').trigger('click'); await flushPromises()
    await wrapper.get('[data-test="edit-1"]').trigger('click'); await flushPromises()
    await body().get('[data-test="add-counter"]').trigger('click'); await flushPromises()
    await body().get('#counter-target-0').trigger('click'); await flushPromises()
    const choices = new DOMWrapper(document.getElementById(body().get('#counter-target-0').attributes('aria-controls')!)!)
    expect(choices.findAll('.el-select-dropdown__item').map(option => option.text())).toEqual(['2-3-1C（停用）', '1-3-2D'])
    await choices.findAll('.el-select-dropdown__item')[1]!.trigger('click'); await flushPromises()
    await body().get('[data-test="save-formation"]').trigger('click'); await flushPromises()
    expect(saveFormation).toHaveBeenCalledWith(1, expect.objectContaining({ counters: [{ target_formation_id: 4, scope: 'all', stat: 'attack', percent: 5 }] }))
  })

  it.each(['success', 'failure'])('显式刷新只接受最新 options，过时 %s 不覆盖资源状态', async outcome => {
    const wrapper = open(); await flushPromises()
    const old = deferred<typeof options>()
    vi.mocked(formationOptions).mockReturnValueOnce(old.promise).mockResolvedValueOnce([{ id: 4, name: '最新选项', enabled: false }])
    await wrapper.get('[data-test="refresh"]').trigger('click'); await flushPromises()
    expect(wrapper.get('[data-test="add-formation"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-test="refresh"]').trigger('click'); await flushPromises()
    if (outcome === 'success') old.resolve([{ id: 3, name: '过时选项', enabled: true }])
    else old.reject(new Error('过时选项错误'))
    await flushPromises()
    expect(wrapper.text()).not.toContain('过时选项错误')
    expect(wrapper.get('[data-test="add-formation"]').attributes('disabled')).toBeUndefined()
    await wrapper.get('[data-test="preview"]').trigger('click'); await flushPromises()
    await body().get('#preview-left').trigger('click'); await flushPromises()
    const choices = new DOMWrapper(document.getElementById(body().get('#preview-left').attributes('aria-controls')!)!)
    expect(choices.findAll('.el-select-dropdown__item').map(option => option.text())).toEqual(['最新选项（停用）'])
  })

  it('显式刷新选项失败保留新列表，阻止编辑预览并可重试', async () => {
    const wrapper = open(); await flushPromises()
    vi.mocked(listFormations).mockResolvedValueOnce(page(1, [record({ description: '刷新后的列表' })]))
    vi.mocked(formationOptions).mockRejectedValueOnce(new Error('刷新选项失败'))
    await wrapper.get('[data-test="refresh"]').trigger('click'); await flushPromises()
    expect(wrapper.text()).toContain('刷新后的列表')
    expect(wrapper.text()).toContain('刷新选项失败')
    expect(wrapper.get('[data-test="edit-1"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-test="preview"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-test="retry-options"]').trigger('click'); await flushPromises()
    expect(wrapper.text()).not.toContain('刷新选项失败')
    expect(wrapper.get('[data-test="edit-1"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.get('[data-test="preview"]').attributes('disabled')).toBeUndefined()
  })

  it('字典和 options 都成功后才能新建编辑，失败可分别重试', async () => {
    vi.mocked(getPositions).mockRejectedValueOnce(new Error('字典读取失败'))
    vi.mocked(formationOptions).mockRejectedValueOnce(new Error('选项读取失败'))
    const wrapper = open(); await flushPromises()
    expect(wrapper.text()).toContain('字典读取失败')
    expect(wrapper.text()).toContain('选项读取失败')
    expect(wrapper.get('[data-test="add-formation"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-test="edit-1"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-test="preview"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-test="retry-positions"]').trigger('click'); await flushPromises()
    expect(wrapper.get('[data-test="add-formation"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-test="retry-options"]').trigger('click'); await flushPromises()
    expect(wrapper.get('[data-test="add-formation"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.get('[data-test="edit-1"]').attributes('disabled')).toBeUndefined()
  })

  it('字典和 options 未完成不能编辑，空 options 不阻止新建', async () => {
    const positions = deferred<typeof testPositions>()
    const choices = deferred<typeof options>()
    vi.mocked(getPositions).mockReturnValueOnce(positions.promise)
    vi.mocked(formationOptions).mockReturnValueOnce(choices.promise)
    const wrapper = open(); await flushPromises()
    expect(wrapper.get('[data-test="add-formation"]').attributes('disabled')).toBeDefined()
    positions.resolve(testPositions); await flushPromises()
    expect(wrapper.get('[data-test="edit-1"]').attributes('disabled')).toBeDefined()
    choices.resolve([]); await flushPromises()
    expect(wrapper.get('[data-test="add-formation"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.get('[data-test="preview"]').attributes('disabled')).toBeDefined()
  })

  it('空位置字典可重试，不能把空数据当作就绪', async () => {
    vi.mocked(getPositions).mockResolvedValueOnce([])
    const wrapper = open(); await flushPromises()
    expect(wrapper.text()).toContain('位置字典为空')
    expect(wrapper.get('[data-test="add-formation"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-test="retry-positions"]').trigger('click'); await flushPromises()
    expect(wrapper.get('[data-test="add-formation"]').attributes('disabled')).toBeUndefined()
  })

  it('固定位置请求失败或不完整可重试，不影响预览', async () => {
    vi.mocked(formationPlaces).mockRejectedValueOnce(new Error('站位加载失败'))
      .mockResolvedValueOnce(testPlaces.slice(1))
      .mockResolvedValueOnce([testPlaces[1], ...testPlaces.slice(1)])
      .mockResolvedValueOnce([{ ...testPlaces[0], column: 1 }, ...testPlaces.slice(1)])
    const wrapper = open(); await flushPromises()
    expect(wrapper.text()).toContain('站位加载失败')
    expect(wrapper.get('[data-test="preview"]').attributes('disabled')).toBeUndefined()
    for (let i = 0; i < 4; i++) {
      expect(wrapper.get('[data-test="edit-1"]').attributes('disabled')).toBeDefined()
      await wrapper.get('[data-test="retry-places"]').trigger('click'); await flushPromises()
    }
    expect(wrapper.get('[data-test="edit-1"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.getComponent(FormationEditor).props('places')).toEqual(testPlaces)
  })
  it('新增编辑对接实际编辑器，保存后刷新列表和 options', async () => {
    const wrapper = open(); await flushPromises()
    await wrapper.get('[data-test="add-formation"]').trigger('click'); await flushPromises()
    expect(wrapper.getComponent(FormationEditor).props()).toMatchObject({ modelValue: true, formationId: null, positions: testPositions, options })
    await body().get('#formation-description').setValue('新模板')
    await body().get('[data-test="save-formation"]').trigger('click'); await flushPromises()
    expect(saveFormation).toHaveBeenCalledWith(null, expect.objectContaining({ description: '新模板', enabled: false }))
    expect(listFormations).toHaveBeenCalledTimes(2)
    expect(formationOptions).toHaveBeenCalledTimes(2)
    await wrapper.get('[data-test="edit-1"]').trigger('click'); await flushPromises()
    expect(getFormation).toHaveBeenCalledWith(1)
    expect(wrapper.getComponent(FormationEditor).props('formationId')).toBe(1)
  })

  it('保存后刷新选项失败可见，重试成功前禁止新建编辑', async () => {
    const wrapper = open(); await flushPromises()
    await wrapper.get('[data-test="add-formation"]').trigger('click'); await flushPromises()
    vi.mocked(formationOptions).mockRejectedValueOnce(new Error('保存后选项刷新失败'))
    await body().get('[data-test="save-formation"]').trigger('click'); await flushPromises()
    expect(wrapper.text()).toContain('保存后选项刷新失败')
    expect(wrapper.get('[data-test="edit-1"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-test="retry-options"]').trigger('click'); await flushPromises()
    expect(wrapper.get('[data-test="edit-1"]').attributes('disabled')).toBeUndefined()
  })

  it('页面离开调用编辑器丢弃保护，取消保留编辑', async () => {
    const wrapper = open(); await flushPromises()
    await wrapper.get('[data-test="add-formation"]').trigger('click'); await flushPromises()
    await body().get('#formation-description').setValue('未保存')
    const confirm = vi.spyOn(ElMessageBox, 'confirm').mockRejectedValueOnce('cancel').mockResolvedValueOnce('confirm' as MessageBoxData)
    expect(await leave(wrapper)).toBe(false)
    expect(wrapper.getComponent(FormationEditor).props('modelValue')).toBe(true)
    expect(await leave(wrapper)).toBe(true)
    await flushPromises()
    expect(confirm).toHaveBeenCalledTimes(2)
    expect(wrapper.getComponent(FormationEditor).props('modelValue')).toBe(false)
  })

  it('预览传入已保存 options，预览接口错误可见', async () => {
    vi.mocked(previewFormations).mockRejectedValueOnce(new Error('预览读取失败'))
    const wrapper = open(); await flushPromises()
    await wrapper.get('[data-test="preview"]').trigger('click'); await flushPromises()
    expect(wrapper.getComponent(FormationPreview).props()).toMatchObject({ modelValue: true, options })
    await body().get('[data-test="run-preview"]').trigger('click'); await flushPromises()
    expect(previewFormations).toHaveBeenCalledWith(1, 2, uniform(100))
    expect(body().text()).toContain('预览读取失败')
  })

  it('复制显示新名称和默认停用提示，刷新列表和 options', async () => {
    confirmed()
    const wrapper = open(); await flushPromises()
    await wrapper.get('[data-test="copy-1"]').trigger('click'); await flushPromises()
    expect(copyFormation).toHaveBeenCalledExactlyOnceWith(1)
    expect(body().text()).toContain('1-4-1C')
    expect(body().text()).toContain('默认停用')
    expect(saveFormation).not.toHaveBeenCalled()
    expect(listFormations).toHaveBeenCalledTimes(2)
    expect(formationOptions).toHaveBeenCalledTimes(2)
  })

  it.each([false, true])('启停从最新完整详情生成白名单输入，原状态 %s', async enabled => {
    confirmed()
    const latest = record({ enabled, description: '最新说明', bonuses: [{ scope: 'back', stat: 'physical', percent: 13 }], counters: [] })
    vi.mocked(listFormations).mockResolvedValue(page(1, [record({ enabled })]))
    vi.mocked(getFormation).mockResolvedValue(latest)
    const wrapper = open(); await flushPromises()
    await wrapper.get('[data-test="toggle-1"]').trigger('click'); await flushPromises()
    expect(getFormation).toHaveBeenCalledExactlyOnceWith(1)
    expect(saveFormation).toHaveBeenCalledExactlyOnceWith(1, { ...toFormationInput(latest), enabled: !enabled })
    expect(listFormations).toHaveBeenCalledTimes(2)
    expect(formationOptions).toHaveBeenCalledTimes(2)
  })

  it('被引用模板禁删并解释来源，未引用模板仍接受服务端拒绝', async () => {
    vi.mocked(listFormations).mockResolvedValueOnce(page(1, [record({ referenced_by: [{ id: 2, name: '1-4-1B' }] })]))
    const wrapper = open(); await flushPromises()
    const button = wrapper.get('[data-test="delete-1"]')
    expect(button.attributes('disabled')).toBeDefined()
    expect(button.attributes('title')).toContain('1-4-1B')
    expect(button.attributes('title')).toContain('#2')
    await button.trigger('click'); expect(deleteFormation).not.toHaveBeenCalled()
    await wrapper.get('[data-test="refresh"]').trigger('click'); await flushPromises()
    confirmed(); vi.mocked(deleteFormation).mockRejectedValueOnce(new Error('该模板已被新的克制规则引用'))
    await wrapper.get('[data-test="delete-1"]').trigger('click'); await flushPromises()
    expect(wrapper.text()).toContain('该模板已被新的克制规则引用')
    expect(wrapper.text()).toContain('控球模板')
  })

  it('末页删除回到有效页，服务端总数收缩也回退', async () => {
    vi.mocked(listFormations).mockResolvedValue(page(21))
    const wrapper = open(); await flushPromises()
    wrapper.getComponent(ElPagination).vm.$emit('current-change', 2); await flushPromises()
    confirmed(); vi.mocked(listFormations).mockResolvedValue(page(20))
    await wrapper.get('[data-test="delete-1"]').trigger('click'); await flushPromises()
    expect(listFormations).toHaveBeenLastCalledWith({ page: 1, page_size: 20 })
    vi.mocked(listFormations).mockResolvedValue(page(0, []))
    wrapper.getComponent(ElPagination).vm.$emit('current-change', 2); await flushPromises()
    expect(listFormations).toHaveBeenLastCalledWith({ page: 1, page_size: 20 })
  })

  it.each(['copy', 'toggle', 'delete'])('%s 取消确认不发请求', async action => {
    vi.spyOn(ElMessageBox, 'confirm').mockRejectedValueOnce('cancel')
    const wrapper = open(); await flushPromises()
    await wrapper.get(`[data-test="${action}-1"]`).trigger('click'); await flushPromises()
    expect(copyFormation).not.toHaveBeenCalled()
    expect(getFormation).not.toHaveBeenCalled()
    expect(saveFormation).not.toHaveBeenCalled()
    expect(deleteFormation).not.toHaveBeenCalled()
    expect(listFormations).toHaveBeenCalledOnce()
    expect(await leave(wrapper)).toBe(true)
  })

  it.each(['copy', 'toggle', 'delete'])('%s 真实确认弹窗取消不发请求', async action => {
    const wrapper = open(); await flushPromises()
    await wrapper.get(`[data-test="${action}-1"]`).trigger('click'); await flushPromises()
    await body().findAll('.el-message-box__btns button').find(button => button.text() === '取消')!.trigger('click'); await flushPromises()
    expect(copyFormation).not.toHaveBeenCalled()
    expect(getFormation).not.toHaveBeenCalled()
    expect(saveFormation).not.toHaveBeenCalled()
    expect(deleteFormation).not.toHaveBeenCalled()
    expect(wrapper.get('[data-test="copy-1"]').attributes('disabled')).toBeUndefined()
  })

  it.each(['copy', 'toggle', 'delete'])('%s 等待确认即上锁，取消后解锁', async action => {
    const pending = deferred<MessageBoxData>()
    const confirm = vi.spyOn(ElMessageBox, 'confirm').mockReturnValueOnce(pending.promise)
    const wrapper = open(); await flushPromises()
    await wrapper.get(`[data-test="${action}-1"]`).trigger('click')
    for (const operation of ['copy', 'toggle', 'delete']) await wrapper.get(`[data-test="${operation}-1"]`).trigger('click')
    expect(confirm).toHaveBeenCalledOnce()
    expect(await leave(wrapper)).toBe(false)
    expect(wrapper.get('[data-test="add-formation"]').attributes('disabled')).toBeDefined()
    wrapper.getComponent(ElPagination).vm.$emit('current-change', 2); await flushPromises()
    await wrapper.get('[data-test="refresh"]').trigger('click'); await flushPromises()
    expect(listFormations).toHaveBeenCalledOnce()
    expect(formationOptions).toHaveBeenCalledOnce()
    pending.reject('cancel'); await flushPromises()
    expect(wrapper.get('[data-test="add-formation"]').attributes('disabled')).toBeUndefined()
  })

  it.each(['copy', 'toggle', 'delete'])('%s 等待确认时卸载，确认后不发送请求', async action => {
    const pending = deferred<MessageBoxData>()
    vi.spyOn(ElMessageBox, 'confirm').mockReturnValueOnce(pending.promise)
    const wrapper = open(); await flushPromises()
    await wrapper.get(`[data-test="${action}-1"]`).trigger('click')
    wrapper.unmount(); pending.resolve('confirm' as MessageBoxData); await flushPromises()
    expect(copyFormation).not.toHaveBeenCalled()
    expect(getFormation).not.toHaveBeenCalled()
    expect(saveFormation).not.toHaveBeenCalled()
    expect(deleteFormation).not.toHaveBeenCalled()
  })

  it.each(['copy', 'toggle', 'delete', 'detail'])('%s 接口错误可见且允许重试', async action => {
    confirmed()
    const error = new Error('操作服务失败')
    if (action === 'copy') vi.mocked(copyFormation).mockRejectedValueOnce(error)
    if (action === 'toggle') vi.mocked(saveFormation).mockRejectedValueOnce(error)
    if (action === 'delete') vi.mocked(deleteFormation).mockRejectedValueOnce(error)
    if (action === 'detail') vi.mocked(getFormation).mockRejectedValueOnce(error)
    const wrapper = open(); await flushPromises()
    await wrapper.get(`[data-test="${action === 'detail' ? 'toggle' : action}-1"]`).trigger('click'); await flushPromises()
    expect(wrapper.text()).toContain('操作服务失败')
    expect(wrapper.get('[data-test="copy-1"]').attributes('disabled')).toBeUndefined()
    if (action === 'detail') expect(saveFormation).not.toHaveBeenCalled()
  })

  it('启停读取详情期间禁并发，卸载后不继续保存', async () => {
    confirmed(); const pending = deferred<Formation>()
    vi.mocked(getFormation).mockReturnValueOnce(pending.promise)
    const wrapper = open(); await flushPromises()
    await wrapper.get('[data-test="toggle-1"]').trigger('click'); await flushPromises()
    await wrapper.get('[data-test="copy-1"]').trigger('click')
    expect(copyFormation).not.toHaveBeenCalled()
    expect(await leave(wrapper)).toBe(false)
    wrapper.unmount(); pending.resolve(record()); await flushPromises()
    expect(saveFormation).not.toHaveBeenCalled()
  })

  it('mutation 完成前卸载不刷新、不显示成功消息', async () => {
    confirmed(); const pending = deferred<Formation>()
    vi.mocked(copyFormation).mockReturnValueOnce(pending.promise)
    const wrapper = open(); await flushPromises()
    await wrapper.get('[data-test="copy-1"]').trigger('click'); await flushPromises()
    wrapper.unmount(); pending.resolve(record({ name: '不可出现的副本' })); await flushPromises()
    expect(listFormations).toHaveBeenCalledOnce()
    expect(formationOptions).toHaveBeenCalledOnce()
    expect(body().text()).not.toContain('不可出现的副本')
  })

  it('真实确认弹窗随卸载关闭，不残留到其他菜单', async () => {
    const close = vi.spyOn(ElMessageBox, 'close')
    const wrapper = open(); await flushPromises()
    await wrapper.get('[data-test="copy-1"]').trigger('click'); await flushPromises()
    wrapper.unmount(); await flushPromises()
    expect(close).toHaveBeenCalledOnce()
    expect(copyFormation).not.toHaveBeenCalled()
  })

  it.each(['success', 'failure'])('只接受最新列表响应，过时 %s 不覆盖新数据', async outcome => {
    const wrapper = open(); await flushPromises()
    const old = deferred<FormationPage>()
    vi.mocked(listFormations).mockReturnValueOnce(old.promise).mockResolvedValueOnce(page(1, [record({ description: '最新结果' })]))
    await wrapper.get('[data-test="search"]').trigger('click')
    await wrapper.get('[data-test="refresh"]').trigger('click'); await flushPromises()
    if (outcome === 'success') old.resolve(page(1, [record({ description: '过时结果' })]))
    else old.reject(new Error('过时错误'))
    await flushPromises()
    expect(wrapper.text()).toContain('最新结果')
    expect(wrapper.text()).not.toContain('过时结果')
    expect(wrapper.text()).not.toContain('过时错误')
  })

  it('卸载后列表结果不触发回退请求', async () => {
    const pending = deferred<FormationPage>()
    vi.mocked(listFormations).mockResolvedValue(page(21))
    const wrapper = open(); await flushPromises()
    vi.mocked(listFormations).mockReturnValueOnce(pending.promise)
    wrapper.getComponent(ElPagination).vm.$emit('current-change', 2); await flushPromises()
    wrapper.unmount(); pending.resolve(page(0, [])); await flushPromises()
    expect(listFormations).toHaveBeenCalledTimes(2)
  })
})

it('阵型预览按查看授权，复制随新增权而非编辑权', async ({ onTestFinished }) => {
  onTestFinished(() => { identity.value = null })
  identity.value = { username: '阵型', root: false, permissions: ['formations.view', 'formations.create'] }
  const wrapper = open()
  await flushPromises()
  for (const key of ['preview', 'add-formation', 'copy-1']) expect(wrapper.find(`[data-test="${key}"]`).exists()).toBe(true)
  for (const key of ['edit-1', 'toggle-1', 'delete-1']) expect(wrapper.find(`[data-test="${key}"]`).exists()).toBe(false)
})
