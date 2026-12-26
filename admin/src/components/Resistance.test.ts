import { mount, flushPromises } from '@vue/test-utils'
import { it, expect, vi } from 'vitest'
import Resistance from './Resistance.vue'
import { request } from '../api'

vi.mock('../api', () => ({ request: vi.fn() }))
it('按版本调整抵抗率并恢复品质默认值', async () => {
  vi.mocked(request).mockResolvedValue({ default: 200, rate: 200, custom: false })
  const wrapper = mount(Resistance, { props: { id: 201, name: '测试' } })
  await flushPromises()
  expect(wrapper.text()).toContain('2.00%')
  await wrapper.get('input').setValue('0.55')
  await wrapper.get('form').trigger('submit')
  await flushPromises()
  expect(request).toHaveBeenCalledWith('/players/201/resistance', 'PUT', { rate: 55, reset: false })
  await wrapper.get('[data-reset]').trigger('click')
  expect(request).toHaveBeenCalledWith('/players/201/resistance', 'PUT', { rate: 0, reset: true })
})
