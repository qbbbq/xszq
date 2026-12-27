<script setup lang="ts">
import { ref } from 'vue'
import { login } from '../api'
const username = ref('')
const password = ref('')
const busy = ref(false)
const error = ref('')
async function submit() {
  if (busy.value) return
  if (!username.value.trim() || !password.value) { error.value = '请输入管理员账号和密码'; return }
  busy.value = true; error.value = ''
  try { await login(username.value.trim(), password.value) }
  catch (failure) { error.value = failure instanceof Error ? failure.message : '登录失败，请重试' }
  finally { password.value = ''; busy.value = false }
}
</script>

<template>
  <main class="login-screen">
    <section class="login-card">
      <div class="brand-symbol" aria-hidden="true">热</div>
      <div class="eyebrow"><strong style="font-size: 20px">热血球球</strong><small style="font-size: 13px">换旧版</small> · 管理中心</div>
      <h1>欢迎回来</h1>
      <p class="muted">登录管理员账号，维护你的球员资料库。</p>
        <el-form label-position="top" :disabled="busy" @submit.prevent="submit" class="login-form">
          <el-form-item label="管理员账号" for="admin-username">
            <el-input id="admin-username" v-model="username" placeholder="请输入管理员账号" autocomplete="username" size="large" :maxlength="64" />
          </el-form-item>
          <el-form-item label="管理员密码" for="admin-password">
            <el-input id="admin-password" v-model="password" placeholder="请输入管理员密码" type="password" autocomplete="current-password" show-password size="large" />
          </el-form-item>
          <el-alert v-if="error" :title="error" type="error" :closable="false" show-icon class="login-error" />
          <el-button type="primary" size="large" native-type="submit" :loading="busy" class="login-submit">登录管理后台 <span aria-hidden="true">→</span></el-button>
        </el-form>
      <div class="login-note"><span class="status-dot"></span>仅供本机管理员使用 · 与玩家账号独立</div>
    </section>
    <div class="login-footer">球员资料管理 / 本机工作空间</div>
  </main>
</template>
