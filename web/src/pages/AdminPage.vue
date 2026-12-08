<script setup>
import { inject } from 'vue'

const { adminForm, busy, pageReady, saveAdmin } = inject('adminUi')
</script>

<template>
  <div class="section-page-body">
    <div class="page-heading">
      <div><h1>管理员设置</h1><p>修改管理邮箱与登录密码。</p></div>
      <el-button type="primary" size="large" :loading="busy === 'admin'" :disabled="!pageReady" @click="saveAdmin">保存设置</el-button>
    </div>
    <section class="panel admin-panel">
      <div class="panel-head"><div><h2>登录信息</h2><p>修改后需要重新登录</p></div></div>
      <el-form label-position="top" class="admin-form" @submit.prevent="saveAdmin">
        <el-form-item label="管理员邮箱">
          <el-input v-model.trim="adminForm.email" type="email" placeholder="admin@example.com" autocomplete="email" />
          <div class="field-help">管理员登录成功提醒优先发到此邮箱。</div>
        </el-form-item>
        <el-form-item label="当前密码">
          <el-input v-model="adminForm.currentPassword" type="password" show-password placeholder="输入当前管理密码以确认修改" autocomplete="current-password" />
        </el-form-item>
        <div class="admin-password-grid">
          <el-form-item label="新密码">
            <el-input v-model="adminForm.newPassword" type="password" show-password placeholder="留空则不修改密码" autocomplete="new-password" />
          </el-form-item>
          <el-form-item label="确认新密码">
            <el-input v-model="adminForm.confirmPassword" type="password" show-password placeholder="再次输入新密码" autocomplete="new-password" />
          </el-form-item>
        </div>
        <div class="field-help">新密码至少 10 个字符。保存后当前登录会话会退出。</div>
      </el-form>
    </section>
  </div>
</template>
