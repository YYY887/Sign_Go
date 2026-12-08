<script setup>
import { inject } from "vue";
const {
  accountOpen,
  accountForm,
  editingProfile,
  displayName,
  profileMeta,
  dateText,
  busy,
  syncProfile,
  saveAccount,
} = inject("adminUi");
</script>

<template>
  <el-dialog
    v-model="accountOpen"
    :title="accountForm.id ? '编辑账号' : '添加账号'"
    width="min(92vw, 480px)"
    destroy-on-close
  >
    <div v-if="editingProfile" class="account-profile-preview">
      <el-avatar
        class="avatar"
        :size="44"
        :src="editingProfile.avatarUrl"
        alt="账号头像"
        >{{ displayName(editingProfile).slice(0, 1) }}</el-avatar
      >
      <div class="profile-details">
        <strong>{{ displayName(editingProfile) }}</strong
        ><small>{{ profileMeta(editingProfile) }}</small>
      </div>
      <el-button
        text
        type="primary"
        :loading="busy === `profile-${editingProfile.id}`"
        @click="syncProfile(editingProfile.id)"
        >刷新资料</el-button
      >
    </div>
    <el-form label-position="top"
      ><el-form-item label="账号名称"
        ><el-input
          v-model.trim="accountForm.name"
          maxlength="60"
          placeholder="例如：我的账号" /></el-form-item
      ><el-form-item
        :label="accountForm.id ? '新 Token（留空保持原值）' : 'Token'"
        ><el-input
          v-model.trim="accountForm.token"
          type="textarea"
          :rows="3"
          placeholder="只填写 Token，无需 Bearer 前缀" /></el-form-item
      ><el-form-item label="提醒邮箱（可选）"
        ><el-input
          v-model.trim="accountForm.emailTo"
          placeholder="name@example.com，多个地址用英文逗号分隔"
        />
        <div class="field-help">
          该账号优先发送到这里；留空使用 SMTP 默认收件邮箱。
        </div></el-form-item
      ><el-form-item label="启用账号"
        ><el-switch v-model="accountForm.enabled" />
        <div class="field-help">停用后跳过定时签到和全部签到。</div>
      </el-form-item
      ><el-form-item label="签到期限">
        <el-select v-model="accountForm.checkinMode" aria-label="签到期限">
          <el-option label="永久签到" value="permanent" />
          <el-option label="按天签到" value="days" />
        </el-select>
      </el-form-item
      ><el-form-item v-if="accountForm.checkinMode === 'days'" label="签到天数">
        <el-input-number
          v-model="accountForm.checkinDays"
          :min="1"
          :max="3650"
          :precision="0"
          aria-label="签到天数"
        />
        <div class="field-help">从保存时开始，每天按 24 小时计算。</div>
        <div v-if="editingProfile?.checkinPeriod?.expiresAt" class="field-help">
          当前期限至 {{ dateText(editingProfile.checkinPeriod.expiresAt) }}（北京时间）
        </div>
      </el-form-item
      ><el-form-item
        v-if="accountForm.checkinMode === 'days' && editingProfile?.checkinPeriod?.days === accountForm.checkinDays"
        label="重新计时"
      >
        <el-switch v-model="accountForm.restartCheckinPeriod" aria-label="从保存时重新计时" />
        <div class="field-help">开启后，即使天数相同，也从本次保存时重新计时。</div>
      </el-form-item
      ><el-form-item label="自动续期"
        ><el-switch v-model="accountForm.autoRenew" /></el-form-item
      ><el-form-item v-if="accountForm.autoRenew" label="到期前多少天续期"
        ><el-input-number
          v-model="accountForm.renewBeforeDays"
          :min="0"
          :max="365" /></el-form-item></el-form
    ><template #footer
      ><el-button @click="accountOpen = false">取消</el-button
      ><el-button
        type="primary"
        :loading="busy === 'account'"
        @click="saveAccount"
        >保存账号</el-button
      ></template
    ></el-dialog
  >
</template>
