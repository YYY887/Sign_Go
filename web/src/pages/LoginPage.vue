<script setup>
import { inject } from 'vue'
import { Lock, Message } from '@element-plus/icons-vue'

const { loginEmail, password, loginError, loginBusy, login } = inject('adminUi')
</script>

<template>
  <div class="login-shell">
    <div class="login-form-wrap">
      <div class="login-form">
        <div class="login-brand-inline">
          <img class="brand-mark cat-logo" src="/signflow-cat.png" alt="" />
          <div><strong>SignFlow</strong><small>签到管理台</small></div>
        </div>
        <div class="login-divider"><span>管理登录</span></div>
        <el-form @submit.prevent="login">
          <el-form-item class="login-field">
            <el-input v-model.trim="loginEmail" type="email" :prefix-icon="Message" placeholder="管理员邮箱（首次设置可留空）" autocomplete="username" aria-label="管理员邮箱" />
          </el-form-item>
          <el-form-item class="login-field" :error="loginError">
            <el-input v-model="password" type="password" show-password :prefix-icon="Lock" placeholder="请输入管理密码" autocomplete="current-password" aria-label="管理密码" @input="loginError = ''" />
          </el-form-item>
          <el-button type="primary" class="full-button login-submit" :loading="loginBusy" @click="login">登录</el-button>
        </el-form>
      </div>
    </div>
  </div>
</template>
