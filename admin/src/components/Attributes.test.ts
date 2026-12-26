import { expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus, { ElMessageBox, type MessageBoxData } from 'element-plus'
import EquipmentEditor from './EquipmentEditor.vue'
import AttributeReport from './AttributeReport.vue'
import { testPlayer } from '../test-fixtures'
import { request } from '../api'

vi.mock('../api', () => ({ request: vi.fn() }))
const global = { plugins: [ElementPlus] }
const { base_attributes, base_stats } = testPlayer()

it('装备按类别读取、只提交完整基础加成，冲突保留草稿', async () => {
  vi.mocked(request).mockResolvedValueOnce({ base_attributes }).mockRejectedValueOnce(new Error('有效挂单'))
  vi.spyOn(ElMessageBox, 'confirm').mockResolvedValue('confirm' as MessageBoxData)
  const w = mount(EquipmentEditor, { global })
  await flushPromises()
  expect(request).toHaveBeenCalledWith('/equipment/boots')
  await w.get('#gear-strength').setValue('9')
  await w.get('[data-test="save-gear"]').trigger('click'); await flushPromises()
  expect(request).toHaveBeenCalledWith('/equipment/boots', 'PUT', { base_attributes: { ...base_attributes, strength: 9 } })
  expect(w.text()).toContain('有效挂单')
  expect(w.get<HTMLInputElement>('#gear-strength').element.value).toBe('9')
})

it('只读预览逐版差异和回退记录', async () => {
  vi.mocked(request).mockClear()
  const w = mount(AttributeReport, { global })
  const row = { version_id: 71, source: 'estimated', attributes: base_attributes }
  await w.get('textarea').setValue(JSON.stringify({ changes: [{ ...row, before: base_stats, after: base_stats, delta: [0,0,0,0,0], insert: true }], delete_if_unchanged: [row], restore_previous: null }))
  await w.get('button').trigger('click')
  for (const text of ['#71', '推算', '速度 160', '未变更时删除']) expect(w.text()).toContain(text)
  expect(request).not.toHaveBeenCalled()
})
