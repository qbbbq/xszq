import {it,expect,vi} from 'vitest'
import {flushPromises,mount} from '@vue/test-utils'
import ElementPlus from 'element-plus'
import PortraitReview from './PortraitReview.vue'
import PortraitPicker from './PortraitPicker.vue'
import {identity} from '../portraitReview'
import {uploadCroppedPortrait} from '../portraitCrop'

vi.mock('../portraitCrop',()=>({uploadCroppedPortrait:vi.fn()}))

it('仅提交已确认的预览，失败重试不重复绑定成功项',async()=>{
  const rows=['甲','乙','丙'].map(name=>({name,country:'日本'}))
  const results=Object.fromEntries(rows.slice(0,2).map(row=>[identity(row),{
    status:'待审核',preview:'data:image/png;base64,AA==',source:{name:row.name,author:'A',source:'S',url:'URL',license:'CC0'},
  }]))
  const save=vi.fn().mockResolvedValueOnce(undefined).mockRejectedValueOnce(Error('资料已变更'))
  vi.mocked(uploadCroppedPortrait).mockResolvedValue(`sync_${'1'.repeat(64)}.png`)
  const wrapper=mount(PortraitReview,{props:{rows,results,save},global:{plugins:[ElementPlus],stubs:{ElDialog:{template:'<section><slot/><slot name="footer"/></section>'}}}})
  try{
    const [all,confirm]=wrapper.findAll('.el-checkbox input')
    const submit=wrapper.findAll('button').find(b=>b.text().includes('应用所选'))!
    await all.setValue(true)
    expect(submit.element.disabled).toBe(true)
    expect(wrapper.get('[aria-label="选择丙头像"]').attributes('disabled')).toBeDefined()
    await confirm.setValue(true);await submit.trigger('click');await flushPromises()
    expect(save).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('资料已变更')
    await confirm.setValue(true);await submit.trigger('click');await flushPromises()
    expect(save.mock.calls.map(args=>args[0].name)).toEqual(['甲','乙','乙'])
    expect(uploadCroppedPortrait).toHaveBeenCalledTimes(2)
  }finally{wrapper.unmount()}
})

it('已有版本的手动选择传递配对，导入候选仍走单图',async()=>{
  const row={id:9001,name:'甲',country:'日本'},save=vi.fn()
  const w=mount(PortraitReview,{props:{rows:[row],results:{},save},global:{plugins:[ElementPlus],stubs:{ElDialog:{template:'<section><slot/><slot name="footer"/></section>'}}}})
  await w.get('.photo button').trigger('click')
  const picker=w.getComponent(PortraitPicker)
  expect(picker.props('versionId')).toBe(row.id)
  await w.setProps({importing:true})
  expect(picker.props('versionId')).toBeUndefined()
  await w.setProps({importing:false})
  const pair={id:'p',original:'a',card:'b'}
  await picker.props('bind')!('b',pair)
  expect(save).toHaveBeenCalledWith(row,'b',pair)
  w.unmount()
})
