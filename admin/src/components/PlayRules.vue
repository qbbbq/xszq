<script lang="ts">
export function emptyPlay(){
  return {mode:'',radius:0,safe:false,unstoppable:false,control:'',order:'',count:0,keeper:false,seconds:0,loss:0,aim:0,goal:0}
}
export type Play=ReturnType<typeof emptyPlay>
</script>
<script setup lang="ts">
const props=defineProps<{trigger:string}>()
const p=defineModel<Play>({required:true})
const emit=defineEmits<{boost:[]}>()
const templates=['精准直塞','时间静止','迷幻传球','穿透防线','致命助攻','全场调度']
function control(kind:string){
  const confuse=kind==='confuse'
  Object.assign(p.value,{control:kind,order:kind?'random':'',count:kind?(confuse?3:2):0,keeper:false,radius:0,seconds:kind?(confuse?300:180):0,loss:confuse?50:0})
}
function use(name:string){
  Object.assign(p.value,emptyPlay())
  if(['精准直塞','穿透防线','全场调度'].includes(name))p.value.safe=p.value.unstoppable=true
  if(name==='时间静止'||name==='穿透防线')control('freeze')
  if(name==='穿透防线')Object.assign(p.value,{order:'lane',radius:600,seconds:120})
  if(name==='迷幻传球')control('confuse')
  if(name==='致命助攻')Object.assign(p.value,{aim:20,goal:15})
  if(name==='全场调度')emit('boost')
}
</script>
<template>
  <fieldset v-if="props.trigger==='pass'">
    <legend>传球效果</legend>
    <small>选择模板会替换下方传球参数。全场调度还会将本队进攻、组织加成设为 +15%、+20%，持续 10 分钟。</small>
    <button v-for="name in templates" :key="name" :data-template="name" type="button" @click="use(name)">{{name}}</button>
    <label><input type="checkbox" v-model="p.safe"/>免疫普通抢断</label>
    <label><input type="checkbox" v-model="p.unstoppable"/>免疫技能直接断球（受冲突规则控制）</label>
    <label>附带控制<select :value="p.control" @change="control(($event.target as HTMLSelectElement).value)"><option value="">无</option><option value="freeze">静止</option><option value="confuse">困惑</option></select></label>
    <template v-if="p.control">
      <label>目标<select v-model="p.order"><option value="random">随机</option><option value="nearest">接球点最近</option><option value="defense">防守最高</option><option value="lane">传球线路最近</option></select></label>
      <label>人数<input v-model.number="p.count" type="number" required min="1" :max="p.keeper?7:6"/></label>
      <label><input type="checkbox" v-model="p.keeper"/>包含门将</label>
      <label>持续秒数<input v-model.number="p.seconds" type="number" required min="1" max="5400"/></label>
      <label v-if="p.control==='confuse'">防守、组织降幅 %<input v-model.number="p.loss" type="number" required min="1" max="100"/></label>
      <label>{{p.order==='lane'?'距传球线':'距接球点'}}（米，0 不限）<input type="number" min="0" max="75" step="0.01" required :value="p.radius/100" @input="p.radius=Math.round(($event.target as HTMLInputElement).valueAsNumber*100)"/></label>
    </template>
    <label>接球后射正加成（百分点）<input v-model.number="p.aim" type="number" required min="0" max="100"/></label>
    <label>接球后进球加成（百分点）<input v-model.number="p.goal" type="number" required min="0" max="100"/></label>
    <small>只影响接球人本次控球的下一脚主动射门，不传递给队友或补射。</small>
  </fieldset>
  <fieldset v-else-if="['intercept','mark','dribble'].includes(trigger)">
    <legend>发动条件</legend>
    <span v-if="trigger==='mark'">贴近无球对手 · 只干扰，不夺球。请设置对位球员减益。</span>
    <label v-else>接触对象<select v-model="p.mode" @change="p.radius=p.mode?(p.mode==='duel'?150:300):0;p.keeper=false">
      <option value="">沿用原判定</option>
      <option v-if="trigger==='dribble'" value="duel">贴身防守者</option>
      <template v-else><option value="holder">持球人</option><option value="lane">传球线路</option></template>
    </select></label>
    <template v-if="p.mode">
      <label>最大距离（米）<input data-radius type="number" min="0.01" max="75" step="0.01" required :value="p.radius/100" @input="p.radius=Math.round(($event.target as HTMLInputElement).valueAsNumber*100)"/></label>
      <label v-if="trigger!=='intercept'"><input type="checkbox" v-model="p.keeper"/>包含门将</label>
      <small>范围外不发动，不消耗冷却。单体效果锁定实际接触对象。</small>
    </template>
  </fieldset>
</template>
<style scoped>
fieldset{display:flex;align-items:center;flex-wrap:wrap;gap:12px;margin:16px 0;padding:16px;border:1px solid #d8e4df;border-radius:10px;min-width:0}legend{color:#146748;font-weight:bold}label{display:flex;align-items:center;gap:6px;min-height:40px;flex-wrap:wrap}button,select,input[type=number]{font:inherit;background:white;border:1px solid #bdd0c9;border-radius:6px;padding:6px 10px;min-height:40px}button:hover{background:#e6f6ef;cursor:pointer}input[type=number]{width:94px}small{color:#526960;font-size:14px;width:100%;line-height:1.6}
</style>
