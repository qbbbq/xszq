import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus from 'element-plus'
import AdminLogin from './AdminLogin.vue'
import { login } from '../api'
vi.mock('../api', () => ({ login: vi.fn() }))
describe('管理员登录', () => {
  it('独立登录并显示服务端错误，不持久化口令', async () => {
    vi.mocked(login).mockRejectedValueOnce(new Error('管理功能尚未配置'))
    const wrapper = mount(AdminLogin, { global: { plugins: [ElementPlus] } })
    await flushPromises()
    await wrapper.get('#admin-username').setValue('operator')
    await wrapper.get('#admin-password').setValue('test-only')
    await wrapper.get('form').trigger('submit'); await flushPromises()
    expect(wrapper.text()).toContain('管理功能尚未配置')
    expect((wrapper.get('#admin-password').element as HTMLInputElement).value).toBe('')
    expect(wrapper.text()).not.toContain('新增球员')
  })
})
