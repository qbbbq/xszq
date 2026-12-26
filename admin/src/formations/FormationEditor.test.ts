import { beforeEach, describe, expect, it, vi } from 'vitest'
import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import ElementPlus, { ElDialog, ElMessageBox, ElSelect } from 'element-plus'
import FormationEditor from './FormationEditor.vue'
import { getFormation, saveFormation } from './api'
import { defaultFormation } from './rules'
import { testPositions } from '../test-fixtures'
import { testPlaces } from './testPlaces'

vi.mock('./api', () => ({ getFormation: vi.fn(), saveFormation: vi.fn() }))
const record = () => ({ ...defaultFormation(), id: 1, name: '1-4-1A', front_count: 1, midfield_count: 4, back_count: 1, referenced_by: [] })
const open = () => mount(FormationEditor, { props: { modelValue: true, formationId: 1, places: testPlaces, positions: testPositions, options: [{ id: 1, name: '1-4-1A', enabled: false }] }, global: { plugins: [ElementPlus] }, attachTo: document.body })
const body = () => new DOMWrapper(document.body)
beforeEach(() => { vi.mocked(getFormation).mockReset().mockResolvedValue(record()); vi.mocked(saveFormation).mockReset() })

describe('阵型编辑器', () => {
  it('保存失败保留输入且成功才关闭', async () => {
    vi.mocked(saveFormation).mockRejectedValueOnce(new Error('模板保存失败')).mockResolvedValueOnce(record())
    const wrapper = open(); await flushPromises()
    await body().get('#formation-description').setValue('新的说明')
    await body().get('[data-test="save-formation"]').trigger('click'); await flushPromises()
    expect(body().text()).toContain('模板保存失败')
    expect((body().get('#formation-description').element as HTMLTextAreaElement).value).toBe('新的说明')
    expect(wrapper.emitted('saved')).toBeUndefined()
    await body().get('[data-test="save-formation"]').trigger('click'); await flushPromises()
    expect(wrapper.emitted('saved')).toHaveLength(1)
  })
  it('详情加载失败不能保存，未保存离开需要确认', async () => {
    vi.mocked(getFormation).mockRejectedValueOnce(new Error('详情失败'))
    const failed = open(); await flushPromises()
    expect(body().get('[data-test="save-formation"]').attributes('disabled')).toBeDefined()
    failed.unmount()
    const wrapper = open(); await flushPromises()
    await body().get('#formation-description').setValue('尚未保存')
    vi.spyOn(ElMessageBox, 'confirm').mockRejectedValueOnce('cancel')
    const result = await (wrapper.vm as unknown as { confirmLeave: () => Promise<boolean> }).confirmLeave()
    expect(result).toBe(false)
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })
  it('真实关闭按钮取消丢弃后弹窗依然显示，输入可继续保存', async () => {
    const wrapper = open(); await flushPromises()
    await body().get('#formation-description').setValue('不能丢失')
    vi.spyOn(ElMessageBox, 'confirm').mockRejectedValueOnce('cancel')
    await body().get('.el-dialog__headerbtn').trigger('click'); await flushPromises()
    const dialog = wrapper.getComponent(ElDialog)
    expect(dialog.vm.visible).toBe(true)
    expect((body().get('#formation-description').element as HTMLTextAreaElement).value).toBe('不能丢失')
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })
  it('过时详情不能覆盖新选择的模板，重复保存只发一次请求', async () => {
    let resolveOld!: (r: ReturnType<typeof record>) => void
    vi.mocked(getFormation).mockReturnValueOnce(new Promise(resolve => { resolveOld = resolve }))
    const wrapper = open(); await flushPromises()
    await wrapper.setProps({ formationId: 2 }); await flushPromises()
    resolveOld({ ...record(), name: '旧请求名称', description: '过期输入' }); await flushPromises()
    expect(body().text()).not.toContain('旧请求名称')
    expect((body().get('#formation-description').element as HTMLTextAreaElement).value).toBe('')
    let finish!: (r: ReturnType<typeof record>) => void
    vi.mocked(saveFormation).mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    await body().get('[data-test="save-formation"]').trigger('click')
    await body().get('[data-test="save-formation"]').trigger('click')
    expect(saveFormation).toHaveBeenCalledTimes(1)
    expect(await (wrapper.vm as unknown as { confirmLeave: () => Promise<boolean> }).confirmLeave()).toBe(false)
    finish(record()); await flushPromises()
  })
  it('同区选择已占位置互换，保留编号、允许类型和名称', async () => {
    const wrapper = open(); await flushPromises()
    expect(body().find('#slot-label, #slot-x, #slot-y').exists()).toBe(false)
    for (const id of ['slot-place', 'slot-zone']) expect(body().get(`#${id}`).attributes('disabled')).toBeDefined()
    await body().get('[data-slot="3"]').trigger('click'); await flushPromises()
    const place = wrapper.findAllComponents(ElSelect).find(s => s.props('id') === 'slot-place')!
    const slots = record().slots
    place.vm.$emit('update:modelValue', slots[3].place); await flushPromises()
    expect(body().get('[data-test="formation-name"]').text()).toBe('1-4-1A')
    await body().get('[data-test="save-formation"]').trigger('click'); await flushPromises()
    ;[slots[2].place, slots[3].place] = [slots[3].place, slots[2].place]
    expect(saveFormation).toHaveBeenCalledWith(1, expect.objectContaining({ slots }))
  })
  it('允许超过三个外场类型，改变分区提示重新命名，门将仅 GK', async () => {
    const positions = ['GK', 'CF', 'LW', 'RW', 'CM', 'CAM', 'CB'].map(code => ({ code, name: code, group: '' }))
    const wrapper = open(); await wrapper.setProps({ positions }); await flushPromises()
    expect((body().get('#slot-allowed').element as HTMLInputElement).disabled).toBe(true)
    await body().get('[data-test="select-slot-3"]').trigger('click'); await flushPromises()
    const selects = wrapper.findAllComponents(ElSelect)
    selects.find(s => s.attributes('id') === 'slot-allowed' || s.props('id') === 'slot-allowed')!.vm.$emit('update:modelValue', ['CF', 'LW', 'RW', 'CM', 'CAM'])
    await flushPromises()
    selects.find(s => s.attributes('id') === 'slot-zone' || s.props('id') === 'slot-zone')!.vm.$emit('update:modelValue', 'front')
    await flushPromises()
    expect(body().get('[data-test="formation-name"]').text()).toBe('1-3-2待分配')
    expect(body().text()).toContain('后卫／中场／前锋人数已变化')
    await body().get('[data-test="save-formation"]').trigger('click'); await flushPromises()
    expect(saveFormation).toHaveBeenCalledWith(1, expect.objectContaining({ slots: expect.arrayContaining([expect.objectContaining({ slot_id: 3, zone: 'front', allowed_positions: ['CF', 'LW', 'RW', 'CM', 'CAM'] })]) }))
    const saved = vi.mocked(saveFormation).mock.calls[0][1].slots
    expect(saved.filter(s => s.zone === 'front').map(s => s.place).sort()).toEqual(['mid_left', 'mid_right'])
    expect(saved.filter(s => s.zone === 'midfield').map(s => s.place)).toEqual(['mid_left', 'mid_center', 'mid_right'])
  })
})
