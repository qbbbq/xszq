import { expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus from 'element-plus'
import SystemPage from './SystemPage.vue'

const fixture = {root:'owner',modules:{wallet:'钱包管理'},permissions:['wallet.view','wallet.adjust'],directory:{revision:3,accounts:[],roles:{'财务':['wallet.view']}}}
async function open(){
 const mock=vi.fn(async (_url:string, init:RequestInit)=>init.method==='POST'?new Response(null,{status:204}):Response.json(fixture))
 vi.stubGlobal('fetch',mock)
 const wrapper=mount(SystemPage,{global:{plugins:[ElementPlus]},attachTo:document.body})
 await flushPromises()
 async function click(text:string){
  const el=wrapper.findAll('button,[role="tab"]').find(b=>b.text()===text)
  expect(el, text).toBeDefined();await el!.trigger('click');await flushPromises()
 }
 return {wrapper,click,mock}
}
it('新增账号只提交所填字段和当前目录版本',async()=>{
 const {wrapper,click,mock}=await open();await click('新增管理员')
 const inputs=wrapper.findAll('.el-dialog input');await inputs[0].setValue('helper');await inputs[1].setValue('客服');await wrapper.get('input[type="password"]').setValue('fixture-password')
 await click('保存账号')
 expect(mock.mock.calls[1][0]).toBe('/admin/api/system/accounts')
 expect(JSON.parse(String(mock.mock.calls[1][1].body))).toEqual({create:true,username:'helper',label:'客服',password:'fixture-password',roles:[],enabled:true,revision:3})
})
it('创建角色时勾选调账自动带上查看，取消查看同步清空调账',async()=>{
 const {wrapper,click,mock}=await open();await click('角色与权限');await click('新增角色')
 await wrapper.get('.el-dialog input').setValue('调账岗')
 const [view,adjust]=wrapper.findAll('.matrix input[type="checkbox"]')
 await adjust.setValue(true);await flushPromises();expect((view.element as HTMLInputElement).checked).toBe(true)
 await view.setValue(false);await flushPromises();expect((adjust.element as HTMLInputElement).checked).toBe(false)
 await adjust.setValue(true);await flushPromises();await click('保存权限')
 const writes=mock.mock.calls.filter(([,init])=>init.method==='POST')
 expect(writes).toHaveLength(1);expect(writes[0][0]).toBe('/admin/api/system/roles');expect(JSON.parse(String(writes[0][1].body)).permissions.sort()).toEqual(['wallet.adjust','wallet.view'])
})