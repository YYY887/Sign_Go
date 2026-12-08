<script setup>
import { inject, ref } from "vue";
const { state, settings, busy, pageReady, saveMailSettings, sendTestMail, select } = inject("adminUi");
const testRecipient = ref("");
</script>

<template>
  <div class="section-page-body">
    <div class="page-heading">
      <div>
        <h1>邮件提醒</h1>
        <p>账号事件通过 SMTP 发送。</p>
      </div>
      <el-button
        type="primary"
        size="large"
        :loading="busy === 'settings'"
        :disabled="!pageReady"
        @click="saveMailSettings"
        >保存 SMTP 配置</el-button
      >
    </div>
    <section class="panel mail-panel">
      <div class="setting-line mail-toggle">
        <div>
          <strong>启用邮件提醒</strong
          ><small>签到、续期、Token 到期与管理员登录等事件</small>
        </div>
        <el-switch v-model="settings.smtp.enabled" />
      </div>
      <el-form label-position="top" class="mail-form"
        ><el-form-item label="SMTP 服务器"
          ><el-input
            v-model.trim="settings.smtp.host"
            placeholder="smtp.example.com" /></el-form-item
        ><el-form-item label="端口"
          ><el-input-number
            v-model="settings.smtp.port"
            :min="1"
            :max="65535"
            controls-position="right" /></el-form-item
        ><el-form-item label="加密方式"
          ><el-select v-model="settings.smtp.tlsMode"
            ><el-option label="SSL/TLS（常用 465）" value="tls" /><el-option
              label="STARTTLS（常用 587）"
              value="starttls" /></el-select></el-form-item
        ><el-form-item label="SMTP 用户名"
          ><el-input
            v-model.trim="settings.smtp.username"
            autocomplete="off" /></el-form-item
        ><el-form-item label="SMTP 密码 / 授权码"
          ><el-input
            v-model="settings.smtp.password"
            type="password"
            show-password
            autocomplete="new-password"
            :placeholder="
              state.smtpPasswordSet
                ? '已保存；留空则保持原密码'
                : '请输入密码或授权码'
            " /></el-form-item
        ><el-form-item label="发件邮箱"
          ><el-input
            v-model.trim="settings.smtp.from"
            placeholder="sender@example.com" /></el-form-item
        ><el-form-item label="默认收件邮箱"
          ><el-input
            v-model.trim="settings.smtp.to"
            placeholder="a@example.com, b@example.com"
          />
          <div class="field-help">
            账号未填写提醒邮箱时使用；多个收件人用英文逗号分隔。
          </div></el-form-item
        ></el-form
      >
    </section>
    <section class="panel mail-test-panel">
      <div class="panel-head"><div><h2>发送测试邮件</h2><p>使用已保存的 SMTP 配置检查发送是否正常。</p></div></div>
      <el-alert v-if="settings.smtp.enabled && !settings.smtp.to && !state.adminEmail" title="管理员登录提醒还没有收件邮箱，请在管理员设置中填写邮箱，或配置默认收件邮箱。" type="warning" :closable="false" class="mail-recipient-warning" />
      <div class="mail-test-controls">
        <el-input v-model.trim="testRecipient" placeholder="测试收件邮箱；留空使用默认收件邮箱或管理员邮箱" clearable />
        <el-button type="primary" plain :loading="busy === 'mail-test'" :disabled="!pageReady" @click="sendTestMail(testRecipient)">发送测试邮件</el-button>
        <el-button text type="primary" @click="select('mail-history')">查看通知历史</el-button>
      </div>
    </section>
  </div>
</template>
