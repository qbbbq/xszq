<script lang="ts">
export interface Transfer {
  stat:number; to_stat?:number; percent:number; seconds:number; ratio:number; from:string; to:string
  from_keeper:boolean; to_keeper:boolean; weighted:boolean; stack:boolean; resist:boolean
}
</script>
<script setup lang="ts">
const rule=defineModel<Transfer>({required:true})
defineProps<{trigger:string}>()
const roles={team:'全队',FW:'前锋',MF:'中场',DF:'后卫',GK:'门将'}
function includeKeeper(){
  if(rule.value.from==='GK')rule.value.from_keeper=true
  if(rule.value.to==='GK')rule.value.to_keeper=true
}
</script>
<template>
  <fieldset>
    <legend>属性掠夺 · 按实际扣减分配</legend>
    <label>属性<select v-model="rule.stat" @change="delete rule.to_stat"><option v-for="(label,i) in ['进攻','防守','组织','身体','守门','全属性']" :value="i" :key="i">{{label}}</option></select></label>
    <label v-if="rule.stat===0"><input type="checkbox" v-model="rule.to_stat" :true-value="1" :false-value="0"/>将掠夺的进攻转为防守</label>
    <label>掠夺 %<input type="number" required min="0" max="100" v-model.number="rule.percent"/></label>
    <label>持续秒数<input type="number" required min="1" max="5400" v-model.number="rule.seconds"/></label>
    <label>收益倍率 %<input data-ratio type="number" required min="0" max="500" v-model.number="rule.ratio"/></label>
    <label>对方范围<select v-model="rule.from" @change="includeKeeper"><option v-for="(name,key) in roles" :key="key" :value="key">{{name}}</option><option v-if="trigger!=='pass'" value="opponent">对位球员</option></select></label>
    <label>本方受益<select v-model="rule.to" @change="includeKeeper"><option v-for="(name,key) in roles" :key="key" :value="key">{{name}}</option><option value="self">发动者</option></select></label>
    <label><input type="checkbox" :disabled="rule.from==='GK'" v-model="rule.from_keeper"/>包含对方门将</label>
    <label><input type="checkbox" :disabled="rule.to==='GK'" v-model="rule.to_keeper"/>包含本方门将</label>
    <label><input data-weighted type="checkbox" v-model="rule.weighted"/>按开场属性权重分配（否则平分）</label>
    <label><input type="checkbox" v-model="rule.stack"/>允许叠加</label>
    <label><input type="checkbox" v-model="rule.resist"/>允许抵抗</label>
    <small>每实际扣除 100 点，本方获得 {{rule.ratio}} 点。临时收益不能再次被掠夺。</small>
  </fieldset>
</template>
<style scoped>
fieldset{display:flex;flex-wrap:wrap;gap:14px;margin:16px 0;border:1px solid #bdd0c9;border-radius:10px;padding:16px;min-width:0}legend{color:#146748;font-weight:bold}label{display:flex;align-items:center;gap:6px;min-height:40px;flex-wrap:wrap}input[type=number],select{min-height:40px;width:100px;font:inherit;padding:6px;border:1px solid #bdd0c9;border-radius:6px}small{font-size:14px;color:#526960;width:100%}
</style>
