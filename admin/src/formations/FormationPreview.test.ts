import { describe, expect, it, vi } from 'vitest'
import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import ElementPlus, { ElSelect } from 'element-plus'
import FormationPreview from './FormationPreview.vue'
import { previewFormations } from './api'

vi.mock('./api', () => ({ previewFormations: vi.fn() }))
describe('阵型对照预览', () => {
  it('发送模板ID和示例属性，并明确预览不写入战报', async () => {
    vi.mocked(previewFormations).mockRejectedValueOnce(new Error('目标已被删除'))
    mount(FormationPreview, { props: { modelValue: true, options: [{ id: 1, name: '1-4-1A', enabled: false }, { id: 2, name: '1-4-1B', enabled: true }] }, global: { plugins: [ElementPlus] }, attachTo: document.body })
    await flushPromises()
    const body = new DOMWrapper(document.body)
    expect(body.text()).toContain('不写入战报')
    await body.get('[data-test="run-preview"]').trigger('click'); await flushPromises()
    expect(previewFormations).toHaveBeenCalledWith(1, 2, expect.objectContaining({ speed: 100, control: 100, ball_control: 100 }))
    expect(Object.values(vi.mocked(previewFormations).mock.calls[0][2])).toEqual(Array(15).fill(100))
    expect(body.text()).toContain('目标已被删除')
  })
  it('切换模板后忽略旧预览响应', async () => {
    let rejectOld!: (reason: Error) => void
    vi.mocked(previewFormations).mockReturnValueOnce(new Promise((_, reject) => { rejectOld = reject }))
    const wrapper = mount(FormationPreview, { props: { modelValue: true, options: [{ id: 1, name: '甲', enabled: false }, { id: 2, name: '乙', enabled: true }] }, global: { plugins: [ElementPlus] }, attachTo: document.body })
    await flushPromises()
    const body = new DOMWrapper(document.body)
    await body.get('[data-test="run-preview"]').trigger('click'); await flushPromises()
    wrapper.findAllComponents(ElSelect)[0].vm.$emit('update:modelValue', 2); await flushPromises()
    rejectOld(new Error('过期失败')); await flushPromises()
    expect(body.text()).not.toContain('过期失败')
    expect(body.find('[data-test="preview-results"]').exists()).toBe(false)
  })
})
