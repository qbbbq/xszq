import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus, { ElInputNumber } from 'element-plus'
import { expect, it, vi } from 'vitest'
import { request } from './api'
import { auditChanges, auditDrafts, validDraft, type AuditRow } from './playerAudit'
import PlayerAuditPage from './views/PlayerAuditPage.vue'

vi.mock('./api', () => ({ request: vi.fn() }))
const row: AuditRow = { id: 10, player_id: 20, name: '球员甲', country: '日本', code: 'v10', rating: 80, quality: 1, suggested: 3, fixed: 59, editable: true, issues: ['品质与评分不符'] }

it('批量保留合法紫卡、元老身份，忽略定制和不可编辑项', () => {
  const veteran = { ...row, id: 12, quality: 4, fixed: 85, suggested: 0 }
  const drafts = auditDrafts([row, { ...row, id: 11, quality: 2, fixed: 80 }, veteran,
    { ...row, id: 13, quality: 5 }, { ...row, id: 14, editable: false }], 'quality')
  expect(drafts.map(d => d.quality)).toEqual([3, 2, 4])
  expect(drafts.map(validDraft)).toEqual([true, true, false])
  expect(auditChanges(drafts)).toEqual([{ id: 10, player_id: 20, code: 'v10', old_rating: 80, rating: 80, old_quality: 1, quality: 3 }])
  expect(auditChanges(auditDrafts([veteran], 'rating'))[0]).toMatchObject({ quality: 4, rating: 85 })
})

it('只在确认差异后写入选中项，回滚只发凭据', async () => {
  const mock = vi.mocked(request).mockResolvedValue({ items: [row, { ...row, id: 11, quality: 8, editable: false }] })
  const wrapper = mount(PlayerAuditPage, { global: { plugins: [ElementPlus] }, attachTo: document.body })
  try {
    await flushPromises()
    expect(wrapper.find('[data-test="edit-11"]').exists()).toBe(false)
    await wrapper.get('[data-test="edit-10"]').trigger('click'); await flushPromises()
    wrapper.getComponent(ElInputNumber).vm.$emit('update:modelValue', 59)
    await flushPromises()
    expect(mock).toHaveBeenCalledTimes(1)
    mock.mockResolvedValueOnce({ receipt: 'one' })
    await wrapper.get('[data-test="submit"]').trigger('click'); await flushPromises()
    expect(mock).toHaveBeenCalledWith('/player-audit', 'POST', { items: auditChanges(auditDrafts([row], 'rating')) })
    await wrapper.get('[data-test="undo"]').trigger('click'); await flushPromises()
    await wrapper.get('[data-test="submit"]').trigger('click'); await flushPromises()
    expect(mock).toHaveBeenCalledWith('/player-audit/rollback', 'POST', { receipt: 'one' })
  } finally { wrapper.unmount() }
})
