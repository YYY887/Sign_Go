<script setup>
import { inject, onMounted, onUnmounted, ref } from "vue";
import CheckinStatusTag from "../components/CheckinStatusTag.vue";
import {
  User,
  CircleCheck,
  Clock,
  Connection,
  Document,
} from "@element-plus/icons-vue";
const {
  overview,
  busy,
  pageReady,
  runAll,
  select,
  openAccount,
  displayName,
  profileMeta,
  ruleText,
  expiryType,
  expiryText,
  dateText,
  setOverviewLimits,
} = inject("adminUi");
const accountList = ref(null);
const activityList = ref(null);
const accountCapacity = ref(0);
const activityCapacity = ref(0);
let previewObserver;

onMounted(() => {
  previewObserver = new ResizeObserver((entries) => {
    for (const entry of entries) {
      const styles = getComputedStyle(entry.target);
      const rowHeight = Number.parseFloat(styles.getPropertyValue("--overview-row-height"));
      if (!rowHeight || !entry.contentRect.height) continue;
      const rows = Math.max(1, Math.floor(entry.contentRect.height / rowHeight));
      if (entry.target === accountList.value) {
        const columns = Number(styles.getPropertyValue("--account-columns")) || 1;
        accountCapacity.value = Math.min(100, rows * columns);
      } else {
        activityCapacity.value = Math.min(200, rows);
      }
    }
    if (accountCapacity.value && activityCapacity.value) {
      setOverviewLimits(accountCapacity.value, activityCapacity.value);
    }
  });
  previewObserver.observe(accountList.value);
  previewObserver.observe(activityList.value);
});

onUnmounted(() => previewObserver?.disconnect());
</script>

<template>
  <div class="overview-page-body">
    <div class="page-heading">
      <div>
        <h1>总览</h1>
        <p>集中查看账号状态，管理每天的签到与续期。</p>
      </div>
      <el-button
        type="primary"
        size="large"
        :loading="busy === 'all'"
        :disabled="!pageReady"
        @click="runAll"
        ><CircleCheck class="button-icon" />全部签到</el-button
      >
    </div>
    <div class="metrics">
      <div class="metric-card">
        <span class="metric-icon blue"><User /></span><span>账号总数</span
        ><strong>{{ overview.accountCount }}</strong
        ><small>已启用 {{ overview.enabledCount }} 个</small>
      </div>
      <div class="metric-card">
        <span class="metric-icon green"><CircleCheck /></span
        ><span>今日成功</span><strong>{{ overview.signedToday }}</strong
        ><small>按北京时间统计</small>
      </div>
      <div class="metric-card">
        <span class="metric-icon amber"><Clock /></span><span>临近到期</span
        ><strong>{{ overview.expiringCount }}</strong
        ><small>3 天内到期或已过期</small>
      </div>
      <div class="metric-card">
        <span class="metric-icon violet"><Connection /></span
        ><span>自动签到</span
        ><strong class="metric-word">{{
          overview.autoCheckin ? "已开启" : "未开启"
        }}</strong
        ><small>每天 {{ overview.checkinTime }}，须符合学校规则</small>
      </div>
    </div>
    <div class="overview-grid">
      <section class="panel account-panel">
        <div class="panel-head">
          <div>
            <h2>账号概览</h2>
            <p>凭证有效期与最近执行状态</p>
          </div>
          <el-button text type="primary" @click="select('accounts')"
            >查看全部 →</el-button
          >
        </div>
        <div ref="accountList" class="account-preview">
          <div v-if="pageReady && !overview.accountCount" class="empty-box">
            <User /><strong>还没有账号</strong>
            <span>添加 Token 后即可管理签到。</span>
            <el-button type="primary" @click="select('accounts'); openAccount()">
              添加账号
            </el-button>
          </div>
          <div
            v-for="account in overview.accounts.slice(0, accountCapacity)"
            :key="account.id"
            class="account-row"
          >
            <el-avatar
              class="avatar"
              :size="38"
              :src="account.avatarUrl"
              alt="账号头像"
            >{{ displayName(account).slice(0, 1) }}</el-avatar>
            <div class="row-main">
              <strong :title="displayName(account)">{{ displayName(account) }}</strong>
              <small>{{ profileMeta(account) }} · Token ···{{ account.tokenSuffix }}</small>
              <small class="rule-meta" :title="ruleText(account)">{{ ruleText(account) }}</small>
            </div>
            <div class="account-tags">
              <CheckinStatusTag :account="account" />
              <el-tag :type="expiryType(account)" effect="light" round>{{ expiryText(account) }}</el-tag>
            </div>
          </div>
        </div>
      </section>
      <section class="panel activity-panel">
        <div class="panel-head">
          <div>
            <h2>最近活动</h2>
            <p>账号、设置与任务操作记录</p>
          </div>
          <el-button text type="primary" @click="select('activity')"
            >查看记录 →</el-button
          >
        </div>
        <div ref="activityList" class="activity-list">
          <div v-if="pageReady && !overview.events.length" class="empty-box compact">
            <Document /><strong>暂无执行记录</strong>
            <span>操作完成后会显示在这里。</span>
          </div>
          <div
            v-for="event in overview.events.slice(0, activityCapacity)"
            :key="event.id"
            class="event-row"
          >
            <span class="event-dot" :class="event.success ? 'ok' : 'bad'"></span>
            <div>
              <strong>{{ event.accountName }} · {{ event.action }}</strong>
              <small :title="event.message">{{ event.message }}</small>
            </div>
            <time>{{ dateText(event.at) }}</time>
          </div>
        </div>
      </section>
    </div>
  </div>
</template>

<style scoped>
.overview-grid {
  grid-template-columns: minmax(0, 1.05fr) minmax(0, .95fr);
}

.account-panel,
.activity-panel {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.account-panel {
  container-type: inline-size;
}

.account-panel > .panel-head,
.activity-panel > .panel-head {
  flex: none;
}

.account-preview,
.activity-list {
  flex: 1;
  min-height: 0;
  contain: size;
  overflow: hidden;
}

.account-preview {
  --overview-row-height: 76px;
  --account-columns: 1;
  display: grid;
  grid-template-columns: repeat(var(--account-columns), minmax(0, 1fr));
  grid-auto-rows: var(--overview-row-height);
  align-content: start;
  column-gap: 20px;
}

.account-preview:has(> .empty-box) {
  display: block;
}

.account-preview > .empty-box {
  height: 100%;
  min-height: 0;
}

.account-preview .account-row {
  min-width: 0;
  padding-block: 8px;
}

.account-preview .row-main > * {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.account-tags {
  display: flex;
  flex: none;
  align-items: center;
  gap: 6px;
}

@container (min-width: 920px) {
  .account-preview { --account-columns: 2; }
}

@container (max-width: 420px) {
  .account-preview { --overview-row-height: 70px; }
  .account-tags {
    flex-direction: column;
    align-items: flex-end;
    gap: 4px;
  }
}

.activity-list {
  --overview-row-height: 56px;
}

.activity-list .event-row {
  height: var(--overview-row-height);
  min-height: 0;
  padding-block: 8px;
  align-items: center;
}

.activity-list .event-row > div {
  min-width: 0;
}

.activity-list .event-row strong,
.activity-list .event-row small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

@media (max-width: 1190px) {
  .overview-grid { grid-template-columns: minmax(0, 1fr); }
  .overview-page-body .overview-grid > .account-panel {
    min-height: clamp(300px, 55dvh, 560px);
  }
}

@media (max-width: 780px) {
  .overview-page-body .overview-grid > .activity-panel {
    min-height: clamp(300px, 55dvh, 500px);
  }
}
</style>
