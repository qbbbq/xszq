<script setup lang="ts">
import { can, identity } from './access'
import SystemPage from './views/SystemPage.vue'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { isAuthenticated, logout, onAuthChange, refreshIdentity } from './api'
import AdminLogin from './components/AdminLogin.vue'
import PlayersPage from './views/PlayersPage.vue'
import PlayerAuditPage from './views/PlayerAuditPage.vue'
import PlayerImportsPage from './views/PlayerImportsPage.vue'
const importsPage = ref<InstanceType<typeof PlayerImportsPage> | null>(null)
const catalogMenus = {imports:'球员数据中心', audit:'球员品质检测'}
import SkillsPage from './views/SkillsPage.vue'
import FormationsPage from './views/FormationsPage.vue'
import TeamsPage from './views/TeamsPage.vue'
const teamsPage = ref<InstanceType<typeof TeamsPage> | null>(null)
import CompetitionsPage from './views/CompetitionsPage.vue'
import WalletsPage from './views/WalletsPage.vue'
import BenchPage from './views/BenchPage.vue'
import StarterKitPage from './views/StarterKitPage.vue'
const starterPage = ref<InstanceType<typeof StarterKitPage> | null>(null)
import ExchangePage from './views/ExchangePage.vue'
import AnnouncementsPage from './views/AnnouncementsPage.vue'
import QuestsPage from './views/QuestsPage.vue'
import DrawPage from './views/DrawPage.vue'
import AlbumPage from './views/AlbumPage.vue'
const albumPage = ref<InstanceType<typeof AlbumPage> | null>(null)
import NationsPage from './views/NationsPage.vue'
const nationsPage = ref<InstanceType<typeof NationsPage> | null>(null)
const questsPage = ref<InstanceType<typeof QuestsPage> | null>(null)
const drawPage = ref<InstanceType<typeof DrawPage> | null>(null)
const authenticated = ref(isAuthenticated())
const leaving = ref(false)
const assetMenus = { quests: '任务管理', draw: '抽卡管理', album: '收藏与羁绊', exchange: '交易所管理', items: '道具管理', starter: '新手物品', bench: '替补席规则' }
const assetIcons = {
  starter: 'M3 8h18v4H3zM5 12v9h14v-9M12 8v13M12 8C2 8 6-3 12 8C18-3 22 8 12 8Z',
  quests: 'M9 5H5v16h14V5h-4M9 3h6v4H9ZM8 13l3 3 5-6',
  draw: 'M8 3h13v17H8zM5 6H3v16h13M14.5 7l3 4.5-3 4.5-3-4.5z',
  album: 'M12 6Q8 3 2 4v15q6-1 10 2 4-3 10-2V4q-6-1-10 2v15M5 9h4M5 13h4M15 9h4M15 13h4',
  exchange: 'M3 7h18l-5-5M21 17H3l5 5',
  items: 'M3 7l9-5 9 5v10l-9 5-9-5ZM3 7l9 5 9-5M12 12v10',
  bench: 'M4 4h16v6H4ZM2 13h20v3H2ZM5 16v5m14-5v5M7 10v3m10-3v3',
}
type Menu = 'empty' | 'system' | 'players' | 'formations' | 'teams' | 'contests' | 'nations' | 'wallet' | 'skills' | 'announcements' | keyof typeof assetMenus | keyof typeof catalogMenus
const menuOrder: Menu[] = ['players','formations','teams','contests','skills','announcements','nations','imports','audit','wallet','quests','draw','album','exchange','items','starter','bench','system']
function visible(key: Menu) { return key === 'system' ? identity.value?.root === true : key !== 'empty' && can(key + '.view') }
function firstMenu(): Menu { return menuOrder.find(visible) ?? 'empty' }
const activeMenu = ref<Menu>(firstMenu())
watch(identity, () => { if (!visible(activeMenu.value)) activeMenu.value = firstMenu() })
const refresh = () => { if (authenticated.value && identity.value && !identity.value.root) void refreshIdentity().catch(() => {}) }
const timer = window.setInterval(refresh, 30000)
window.addEventListener('focus', refresh)
onBeforeUnmount(() => { window.clearInterval(timer); window.removeEventListener('focus', refresh) })
const pageTitle = computed(() => ({ ...assetMenus, ...catalogMenus, system: '系统管理', empty: '尚未分配权限', nations: '国家挑战赛', players: '球员信息', formations: '阵型模板', teams: '玩家管理', contests: '赛事管理', wallet: '钱包管理', skills:'技能管理', announcements: '公告发布' })[activeMenu.value])
const skillsPage = ref<InstanceType<typeof SkillsPage> | null>(null)
const sectionLabel = computed(() => activeMenu.value === 'system' ? '系统设置' : activeMenu.value === 'wallet' || activeMenu.value in assetMenus ? '玩家资产' : '内容管理')
const exchangePage = ref<InstanceType<typeof ExchangePage> | null>(null)
const formationPage = ref<InstanceType<typeof FormationsPage> | null>(null)
const walletPage = ref<InstanceType<typeof WalletsPage> | null>(null)
const switching = ref(false)
let navigationEpoch = 0
let alive = true
const off = onAuthChange(value => {
  navigationEpoch++; switching.value = false
  authenticated.value = value
  activeMenu.value = value ? firstMenu() : 'players'
})
onBeforeUnmount(() => { alive = false; navigationEpoch++; off() })
async function switchMenu(next: Menu) {
  if (!visible(next) || !authenticated.value || leaving.value || switching.value || next === activeMenu.value) return
  const current = ++navigationEpoch
  switching.value = true
  try {
    if (importsPage.value && !importsPage.value.confirmLeave()) return
    if (activeMenu.value === 'formations' && !(await formationPage.value?.confirmLeave())) return
    if (activeMenu.value === 'wallet' && !(await walletPage.value?.confirmLeave())) return
    if (starterPage.value && !starterPage.value.confirmLeave()) return
    if (teamsPage.value && !teamsPage.value.confirmLeave()) return
    if (exchangePage.value && !(await exchangePage.value.confirmLeave())) return
    if (activeMenu.value === 'skills' && !skillsPage.value?.confirmLeave()) return
    if (questsPage.value && !questsPage.value.confirmLeave()) return
    if (drawPage.value && !drawPage.value.confirmLeave()) return
    if (albumPage.value && !albumPage.value.confirmLeave()) return
    if (nationsPage.value && !nationsPage.value.confirmLeave()) return
    if (alive && authenticated.value && current === navigationEpoch) activeMenu.value = next
  } catch (failure) {
    if (alive && current === navigationEpoch) ElMessage.error(failure instanceof Error ? failure.message : '无法离开当前编辑，请重试')
  } finally { if (alive && current === navigationEpoch) switching.value = false }
}
async function signOut() {
  if (!authenticated.value || leaving.value || switching.value) return
  if (starterPage.value && !starterPage.value.confirmLeave()) return
  if (teamsPage.value && !teamsPage.value.confirmLeave()) return
  const current = navigationEpoch
  leaving.value = true
  try {
    if (importsPage.value && !importsPage.value.confirmLeave()) return
    if (questsPage.value && !questsPage.value.confirmLeave()) return
    if (drawPage.value && !drawPage.value.confirmLeave()) return
    if (albumPage.value && !albumPage.value.confirmLeave()) return
    if (nationsPage.value && !nationsPage.value.confirmLeave()) return
    if (exchangePage.value && !(await exchangePage.value.confirmLeave())) return
    if (!alive || current !== navigationEpoch || !authenticated.value) return
    await logout()
  } catch (failure) {
    if (alive && current === navigationEpoch) ElMessage.error(failure instanceof Error ? failure.message : '无法退出，请重试')
  }
  finally { leaving.value = false }
}
</script>

<template>
  <AdminLogin v-if="!authenticated" />
  <div v-else class="admin-shell">
    <aside class="sidebar">
      <div class="brand"><div class="brand-symbol">热</div><div><strong>热血球球<small>怀旧版</small></strong><span>后台管理中心</span></div></div>
      <div class="sidebar-label">内容管理</div>
      <nav aria-label="管理菜单">
        <button v-if="visible('players')" type="button" class="nav-item" :class="{ active: activeMenu === 'players' }" :aria-current="activeMenu === 'players' ? 'page' : undefined" aria-label="球员信息" title="球员信息" :disabled="switching" @click="switchMenu('players')"><svg viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2m20 0v-2a4 4 0 0 0-3-3.87M15 3.13a4 4 0 0 1 0 7.75M13 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0Z" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" /></svg><span>球员信息</span><span v-if="activeMenu === 'players'" class="nav-indicator"></span></button>
        <button v-if="visible('formations')" type="button" class="nav-item" :class="{ active: activeMenu === 'formations' }" :aria-current="activeMenu === 'formations' ? 'page' : undefined" aria-label="阵型模板" title="阵型模板" :disabled="switching" @click="switchMenu('formations')"><svg viewBox="0 0 24 24" fill="none" aria-hidden="true"><rect x="3" y="3" width="18" height="18" rx="2" stroke="currentColor" stroke-width="1.6" /><path d="M3 12h18M8 3v4H3m13 14v-4h5" stroke="currentColor" stroke-width="1.6" /><circle cx="12" cy="12" r="3" stroke="currentColor" stroke-width="1.6" /></svg><span>阵型模板</span><span v-if="activeMenu === 'formations'" class="nav-indicator"></span></button>
        <button v-if="visible('teams')" type="button" class="nav-item" :class="{ active: activeMenu === 'teams' }" :aria-current="activeMenu === 'teams' ? 'page' : undefined" aria-label="玩家管理" title="玩家管理" :disabled="switching" @click="switchMenu('teams')"><svg viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="M12 2 3 6v6c0 5 5 8 9 10 4-2 9-5 9-10V6L12 2Z M8 15c1-3 7-3 8 0" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"/><circle cx="12" cy="9" r="2.5" stroke="currentColor" stroke-width="1.6"/></svg><span>玩家管理</span><span v-if="activeMenu === 'teams'" class="nav-indicator"></span></button>
        <button v-if="visible('contests')" type="button" class="nav-item" :class="{ active: activeMenu === 'contests' }" :aria-current="activeMenu === 'contests' ? 'page' : undefined" aria-label="赛事管理" title="赛事管理" :disabled="switching" @click="switchMenu('contests')"><svg viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="M6 3h12v6a6 6 0 0 1-12 0V3ZM6 5H2q0 7 5 7m11-7h4q0 7-5 7m-5 3v6m-5 0h10" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"/></svg><span>赛事管理</span><span v-if="activeMenu === 'contests'" class="nav-indicator"></span></button>
        <button v-if="visible('skills')" type="button" class="nav-item" :class="{active:activeMenu==='skills'}" :aria-current="activeMenu==='skills'?'page':undefined" aria-label="技能管理" title="技能管理" :disabled="switching" @click="switchMenu('skills')"><svg viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="M14 2 4 14h7l-1 8 10-13h-7Z" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"/></svg><span>技能管理</span><span v-if="activeMenu==='skills'" class="nav-indicator"></span></button>
        <button v-if="visible('announcements')" type="button" class="nav-item" :class="{ active: activeMenu === 'announcements' }" :aria-current="activeMenu === 'announcements' ? 'page' : undefined" aria-label="公告发布" title="公告发布" :disabled="switching" @click="switchMenu('announcements')"><svg viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="M3 8h6l11-5v16L9 14H3ZM9 8v6m-4 0 2 7h4l-2-7" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"/></svg><span>公告发布</span><span v-if="activeMenu === 'announcements'" class="nav-indicator"></span></button>
        <button v-if="visible('nations')" type="button" class="nav-item" :class="{active:activeMenu==='nations'}" :aria-current="activeMenu==='nations'?'page':undefined" aria-label="国家挑战赛" title="国家挑战赛" :disabled="switching" @click="switchMenu('nations')">
          <svg viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="M5 22V3q4-2 8 0t8 0v11q-4 2-8 0t-8 0" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"/></svg><span>国家挑战赛</span><span v-if="activeMenu==='nations'" class="nav-indicator"></span>
        </button>
        <button v-show="visible(key)" v-for="(label,key) in catalogMenus" :key="key" type="button" class="nav-item" :class="{active:activeMenu===key}" :aria-current="activeMenu===key?'page':undefined" :aria-label="label" :title="label" :disabled="switching" @click="switchMenu(key)">
          <svg viewBox="0 0 24 24" fill="none" aria-hidden="true"><path :d="key==='imports'?'M12 2v13m-5-5 5 5 5-5M4 15v6h16v-6':'M5 3h14v18H5ZM8 12l3 3 5-6'" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"/></svg>
          <span>{{label}}</span><span v-if="activeMenu===key" class="nav-indicator"></span>
        </button>
        <div class="sidebar-label nav-group-label">玩家资产</div>
        <button v-if="visible('wallet')" type="button" class="nav-item" :class="{ active: activeMenu === 'wallet' }" :aria-current="activeMenu === 'wallet' ? 'page' : undefined" aria-label="钱包管理" title="钱包管理" :disabled="switching" @click="switchMenu('wallet')"><svg viewBox="0 0 24 24" fill="none" aria-hidden="true"><rect x="3" y="5" width="18" height="14" rx="2" stroke="currentColor" stroke-width="1.6"/><path d="M3 9h18" stroke="currentColor" stroke-width="1.6"/><path d="M16 13h5v3h-5a1.5 1.5 0 0 1 0-3Z" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"/></svg><span>钱包管理</span><span v-if="activeMenu === 'wallet'" class="nav-indicator"></span></button>
        <button v-show="visible(key)" v-for="(label, key) in assetMenus" :key="key" type="button" class="nav-item" :class="{ active: activeMenu === key }" :aria-current="activeMenu === key ? 'page' : undefined" :aria-label="label" :title="label" :disabled="switching" @click="switchMenu(key)">
          <svg viewBox="0 0 24 24" fill="none" aria-hidden="true"><path :d="assetIcons[key]" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"/></svg>
          <span>{{ label }}</span><span v-if="activeMenu === key" class="nav-indicator"></span>
        </button>
        <template v-if="visible('system')"><div class="sidebar-label nav-group-label">系统设置</div><button class="nav-item" type="button" :class="{active:activeMenu==='system'}" @click="switchMenu('system')">系统管理</button></template>
      </nav>
      <div class="sidebar-bottom"><span class="status-dot"></span><div>{{ identity?.root ? '超级管理员' : '授权管理员' }}<small>账号独立 · 操作留痕</small></div></div>
    </aside>
    <div class="workspace">
      <header class="topbar"><div class="breadcrumb">{{ sectionLabel }} <span>/</span> <strong>{{ pageTitle }}</strong></div><div class="topbar-account"><span class="admin-avatar">管</span><span>{{ identity?.username }}</span><span class="topbar-divider"></span><el-button text :loading="leaving" @click="signOut">退出登录</el-button></div></header>
      <SystemPage v-if="activeMenu==='system'" />
      <el-empty v-else-if="activeMenu==='empty'" description="尚未分配菜单权限，请联系超级管理员" />
      <PlayersPage v-else-if="activeMenu === 'players'" />
      <PlayerImportsPage v-else-if="activeMenu==='imports'" ref="importsPage" />
      <PlayerAuditPage v-else-if="activeMenu==='audit'" />
      <SkillsPage v-else-if="activeMenu==='skills'" ref="skillsPage" />
      <FormationsPage v-else-if="activeMenu === 'formations'" ref="formationPage" />
      <TeamsPage v-else-if="activeMenu === 'teams'" ref="teamsPage" :leaving="leaving" />
      <WalletsPage v-else-if="activeMenu === 'wallet'" ref="walletPage" />
      <BenchPage v-else-if="activeMenu === 'bench'" />
      <StarterKitPage v-else-if="activeMenu === 'starter'" ref="starterPage" :inert="leaving" />
      <QuestsPage v-else-if="activeMenu === 'quests'" ref="questsPage" />
      <DrawPage v-else-if="activeMenu === 'draw'" ref="drawPage" :inert="leaving" />
      <AlbumPage v-else-if="activeMenu === 'album'" ref="albumPage" :inert="leaving" />
      <ExchangePage v-else-if="activeMenu === 'exchange' || activeMenu === 'items'" :key="activeMenu" ref="exchangePage" :items="activeMenu === 'items'" :inert="leaving" />
      <CompetitionsPage v-else-if="activeMenu === 'contests'" />
      <NationsPage v-else-if="activeMenu === 'nations'" ref="nationsPage" />
      <KeepAlive><AnnouncementsPage v-if="activeMenu === 'announcements'" /></KeepAlive>
      <footer class="workspace-footer">热血球球怀旧版管理中心 <span v-if="activeMenu === 'teams'">玩家管理 · 可向真实玩家发送球员卡并查看记录</span><span v-else-if="activeMenu === 'wallet'">钱包管理 · 可发放或扣减玩家金币、点券 · 流水只追加</span><span v-else>{{ pageTitle }} · 不直接修改玩家金币与点券</span></footer>
    </div>
  </div>
</template>
