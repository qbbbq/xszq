<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { request } from '../api'
interface Account {username:string;label:string;enabled:boolean;roles:string[]}
interface Directory {revision:number;accounts:Account[];roles:Record<string,string[]>}
interface DirectoryResponse {root:string;modules:Record<string,string>;permissions:string[];directory:Directory}
interface Audit {id:number;time:string;operator:string;action:string;target:string;status:number}
const data=ref<DirectoryResponse>()
const tab=ref('accounts'),busy=ref(false),error=ref(''),search=ref('')
const events=ref<Audit[]>([]),more=ref(false)
const accountOpen=ref(false),roleOpen=ref(false)
const account=ref({username:'',password:'',label:'',enabled:true,roles:[] as string[],create:true})
const role=ref({original:'',name:'',permissions:[] as string[]})
const labels:Record<string,string>={view:'查看',edit:'修改',create:'新增',delete:'删除',rollback:'回滚',ledger:'查看流水',records:'发卡记录',grant:'发放',adjust:'调账',cancel:'强制下架',portrait:'管理头像'}
const overrides:Record<string,string>={'teams.grant':'发放球员卡','items.grant':'发放道具','announcements.edit':'发布公告','contests.edit':'控制联赛','nations.edit':'调整及发布','imports.edit':'批量导入','teams.create':'生成球队','teams.delete':'删除电脑球队','audit.edit':'应用变更'}
const caption=(p:string)=>overrides[p]||labels[p.split('.')[1]]||p
const rows=computed(()=>data.value?.directory.accounts.filter(a=>[a.username,a.label,...a.roles].join(' ').toLowerCase().includes(search.value.trim().toLowerCase()))??[])
const roles=computed(()=>Object.entries(data.value?.directory.roles??{}).map(([name,permissions])=>({name,permissions,count:data.value?.directory.accounts.filter(a=>a.roles.includes(name)).length??0})))
function message(e:unknown){return e instanceof Error?e.message:'请求失败，请刷新后重试'}
async function load(append=false){
 if(busy.value)return
 busy.value=true;error.value=''
 try{
 if(!data.value||tab.value!=='events')data.value=await request<DirectoryResponse>('/system/permissions')
 if(tab.value==='events'){
 const before=append?events.value.at(-1)?.id:0
 const page=await request<Audit[]>('/system/events?before='+(before||0))
 events.value=append?[...events.value,...page]:page;more.value=page.length===100
 }
 }catch(e){error.value=message(e)}finally{busy.value=false}
}
onMounted(()=>load())
function editAccount(a?:Account){
 account.value={username:a?.username??'',password:'',label:a?.label??'',enabled:a?.enabled??true,roles:[...(a?.roles??[])],create:!a};accountOpen.value=true
}
function editRole(name=''){
 role.value={original:name,name,permissions:[...(name?data.value!.directory.roles[name]:[])]};roleOpen.value=true
}
function toggle(p:string){
 const key=p.split('.')[0]+'.view',perms=role.value.permissions
 if(p!==key&&perms.includes(p)&&!perms.includes(key))perms.push(key)
 if(p===key&&!perms.includes(p))role.value.permissions=perms.filter(x=>x.split('.')[0]!==p.split('.')[0])
}
async function save(kind:'accounts'|'roles',body:object){
 if(busy.value||!data.value)return
 busy.value=true
 try{await request('/system/'+kind,'POST',{revision:data.value.directory.revision,...body})}
 catch(e){ElMessage.error(message(e));busy.value=false;return}
 accountOpen.value=false;roleOpen.value=false;busy.value=false;ElMessage.success('已保存，权限立即生效');await load()
}
async function saveAccount(){
 const a=account.value
 if(!a.username.trim()||((a.create||a.password)&&Array.from(a.password.trim()).length<12)){ElMessage.warning('请填写账号；新密码至少 12 个字符');return}
 if(!a.create){try{await ElMessageBox.confirm('将立即结束此账号的已有登录会话，确认保存？','修改 '+a.username,{type:'warning'})}catch{return}}
 await save('accounts',a)
}
async function removeRole(name:string){
 try{await ElMessageBox.confirm('确认删除未分配的角色「'+name+'」？','删除角色',{type:'warning'})}catch{return}
 await save('roles',{original:name,name,permissions:[],remove:true})
}
</script>
<template>
 <main class="system-page">
  <div class="heading"><div><h1>系统管理</h1><p>仅超级管理员可管理账号、角色和操作日志。</p></div><el-button :loading="busy" @click="load()">刷新</el-button></div>
  <el-alert v-if="error" type="error" :title="error" :closable="false" />
  <section v-if="data" class="panel">
   <el-tabs v-model="tab" @tab-change="()=>load()">
    <el-tab-pane name="accounts" label="管理员账号" :disabled="busy">
     <div class="row"><el-input v-model="search" clearable placeholder="搜索账号、备注或角色" style="max-width:320px"/><el-button type="primary" @click="editAccount()">新增管理员</el-button></div>
     <p>超级管理员 · {{data.root}}　由服务器配置保护，不可在此修改或禁用。</p>
     <el-table :data="rows" empty-text="尚无匹配的管理员账号" stripe>
      <el-table-column prop="username" label="账号" min-width="140"/><el-table-column prop="label" label="备注" min-width="120"/>
      <el-table-column label="所属角色" min-width="200"><template #default="{row}"><el-tag v-for="r in row.roles" :key="r">{{r}}</el-tag><span v-if="!row.roles.length">未授权</span></template></el-table-column>
      <el-table-column label="状态" width="100"><template #default="{row}"><el-tag :type="row.enabled?'success':'info'">{{row.enabled?'启用':'禁用'}}</el-tag></template></el-table-column>
      <el-table-column label="操作" width="165"><template #default="{row}"><el-button link type="primary" @click="editAccount(row)">编辑 / 重置密码</el-button></template></el-table-column>
     </el-table>
    </el-tab-pane>
    <el-tab-pane name="roles" label="角色与权限" :disabled="busy">
     <div class="row"><p>账号拥有所选角色的全部权限。修改角色将影响所有关联账号。</p><el-button type="primary" @click="editRole()">新增角色</el-button></div>
     <el-table :data="roles" stripe><el-table-column prop="name" label="角色名称"/><el-table-column prop="count" label="关联账号数"/><el-table-column label="权限数"><template #default="{row}">{{row.permissions.length}}</template></el-table-column><el-table-column label="操作"><template #default="{row}"><el-button link type="primary" @click="editRole(row.name)">编辑权限</el-button><el-button link type="danger" :disabled="row.count>0||busy" @click="removeRole(row.name)">删除</el-button></template></el-table-column></el-table>
    </el-tab-pane>
    <el-tab-pane name="events" label="操作日志" :disabled="busy">
     <el-table :data="events" stripe empty-text="暂无记录"><el-table-column label="时间" width="200"><template #default="{row}">{{new Date(row.time).toLocaleString('zh-CN',{hour12:false})}}</template></el-table-column><el-table-column prop="operator" label="操作人" min-width="110"/><el-table-column prop="action" label="操作 / 接口" min-width="260"/><el-table-column prop="target" label="对象" min-width="90"/><el-table-column label="结果" width="120"><template #default="{row}"><el-tag :type="row.status<400?'success':'warning'">{{row.status<400?'成功':row.status===403?'拒绝':'失败'}} {{row.status}}</el-tag></template></el-table-column></el-table>
     <el-button v-if="more" :loading="busy" @click="load(true)">加载更早记录</el-button>
    </el-tab-pane>
   </el-tabs>
   <el-dialog v-model="accountOpen" :title="account.create?'新增管理员':'编辑管理员'" width="min(500px,92vw)" :close-on-click-modal="false" @closed="account.password=''">
    <el-form label-position="top" :disabled="busy" @submit.prevent="saveAccount">
     <el-form-item label="登录账号" required><el-input v-model.trim="account.username" :disabled="!account.create" maxlength="32" autocomplete="off"/></el-form-item>
     <el-form-item label="备注"><el-input v-model.trim="account.label" maxlength="32" placeholder="姓名或工作分工"/></el-form-item>
     <el-form-item :label="account.create?'初始密码':'重置密码（留空则不修改）'" :required="account.create"><el-input v-model="account.password" type="password" show-password autocomplete="new-password" placeholder="至少 12 个字符，最多 72 字节"/></el-form-item>
     <el-form-item label="分配角色"><el-select v-model="account.roles" multiple clearable placeholder="未选择角色则无业务权限"><el-option v-for="r in roles" :key="r.name" :value="r.name" :label="r.name"/></el-select></el-form-item>
     <el-switch v-model="account.enabled" active-text="启用" inactive-text="禁用"/>
    </el-form>
    <template #footer><el-button @click="accountOpen=false">取消</el-button><el-button type="primary" :loading="busy" @click="saveAccount">保存账号</el-button></template>
   </el-dialog>
   <el-dialog v-model="roleOpen" :title="role.original?'编辑角色权限':'新增角色'" width="min(800px,94vw)" top="5vh" :close-on-click-modal="false">
    <el-input v-model.trim="role.name" placeholder="角色名称" maxlength="32"/>
    <p>勾选操作会自动授予本模块查看权限及必要的关联资料查询。取消查看将同时清除本模块操作权限。</p>
    <el-checkbox-group v-model="role.permissions" class="matrix">
     <div v-for="(label,key) in data.modules" :key="key" class="permission"><strong>{{label}}</strong><div><el-checkbox v-for="p in data.permissions.filter(p=>p.startsWith(key+'.')).sort((a,b)=>Number(b.endsWith('.view'))-Number(a.endsWith('.view')))" :key="p" :value="p" @change="toggle(p)">{{caption(p)}}</el-checkbox></div></div>
    </el-checkbox-group>
    <template #footer><el-button @click="roleOpen=false">取消</el-button><el-button type="primary" :loading="busy" :disabled="!role.name" @click="save('roles',{...role,remove:false})">保存权限</el-button></template>
   </el-dialog>
  </section>
 </main>
</template>
<style scoped>
.system-page{padding:24px 32px;flex:1;min-width:0;color:#203c32}.heading,.row{display:flex;justify-content:space-between;align-items:center;gap:16px;margin-bottom:16px}h1{font-size:24px;margin:0}p{font-size:14px;line-height:1.65;color:#597269;margin:8px 0}.panel{background:white;padding:14px 22px 24px;border-radius:14px;border:1px solid #dce6df}.el-tag{margin:3px}.matrix{max-height:52vh;overflow:auto}.permission{display:grid;grid-template-columns:140px 1fr;align-items:center;padding:7px 10px;border-bottom:1px solid #e5eee9;font-size:15px}.permission:nth-child(odd){background:#f5f9f7}.el-checkbox{margin-right:18px}.system-page :deep(.el-table){font-size:15px}
</style>