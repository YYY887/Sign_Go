<script setup>
import { inject } from "vue";
import { Calendar, Refresh, Clock, Warning } from "@element-plus/icons-vue";
const { settings, busy, pageReady, saveAutomation } = inject("adminUi");
</script>

<template>
  <div class="section-page-body">
    <div class="page-heading">
      <div>
        <h1>自动任务</h1>
        <p>所有时间均按北京时间执行；保存后对服务端生效。</p>
      </div>
      <el-button
        type="primary"
        size="large"
        :loading="busy === 'settings'"
        :disabled="!pageReady"
        @click="saveAutomation"
        >保存设置</el-button
      >
    </div>
    <div class="settings-grid">
      <section class="panel settings-panel">
        <div class="setting-header">
          <span class="metric-icon blue"><Calendar /></span>
          <div>
            <h2>每日自动签到</h2>
            <p>在设定时间后，按学校规则执行。</p>
          </div>
        </div>
        <div class="setting-line">
          <div>
            <strong>开启自动签到</strong><small>每天到点执行一轮</small>
          </div>
          <el-switch v-model="settings.autoCheckin" />
        </div>
        <el-form label-position="top" class="checkin-schedule-form">
          <el-form-item label="每日签到时间（北京时间）">
            <el-time-picker
              v-model="settings.checkinTime"
              format="HH:mm"
              value-format="HH:mm"
              :clearable="false"
              placeholder="选择签到时间"
            />
            <div class="field-help">
              每天到点执行一次；若不在学校签到时段内，当次跳过。
            </div>
          </el-form-item>
        </el-form>
        <div class="note-box">
          <Clock /><span
            >按账号顺序逐个检查；仅在学校规则时段内且学校实时允许时提交。</span
          >
        </div>
      </section>
      <section class="panel settings-panel">
        <div class="setting-header">
          <span class="metric-icon violet"><Refresh /></span>
          <div>
            <h2>Token 自动续期</h2>
            <p>按账号的到期阈值，每天检查一次。</p>
          </div>
        </div>
        <el-form label-position="top"
          ><el-form-item label="每日续期检查时间（北京时间）"
            ><el-input
              v-model.trim="settings.renewTime"
              placeholder="08:00"
              maxlength="5"
            />
            <div class="field-help">
              只续期已开启自动续期且到达阈值的账号。阈值在账号管理中设置。
            </div></el-form-item
          ></el-form
        >
        <div class="note-box">
          <Warning /><span
            >无可解析过期时间的 Token 需手动续期。续期成功后新 Token 会写回
            SQLite。</span
          >
        </div>
      </section>
    </div>
  </div>
</template>
