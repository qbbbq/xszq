import { expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, onMounted, ref } from 'vue'
import ElementPlus from 'element-plus'
it('组件库基础多选能够稳定挂载', async () => {
  const wrapper = mount(defineComponent({ template: '<el-select :model-value="[\'CF\']" multiple><el-option label="前锋 CF" value="CF" /></el-select>' }), { global: { plugins: [ElementPlus] } })
  await flushPromises()
  expect(wrapper.text()).toContain('前锋 CF')
})
it('弹窗内分组多选能够异步加载', async () => {
  const wrapper = mount(defineComponent({
    setup() { const values = ref<string[]>([]); onMounted(async () => { await Promise.resolve(); values.value = ['CF', 'LW', 'RW'] }); return { values } },
    template: '<el-dialog :model-value="true"><el-form><el-form-item label="位置"><el-select v-model="values" multiple :multiple-limit="3"><el-option-group label="前场"><el-option v-for="code in [\'CF\',\'LW\',\'RW\']" :key="code" :label="code" :value="code" /></el-option-group></el-select></el-form-item></el-form></el-dialog>',
  }), { global: { plugins: [ElementPlus] }, attachTo: document.body })
  await flushPromises()
  expect(document.body.textContent).toContain('CF')
})
