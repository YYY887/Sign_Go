<script setup>
import { inject } from "vue";
import { Plus } from "@element-plus/icons-vue";
import CheckinStatusTag from "../components/CheckinStatusTag.vue";
import CheckinPeriodTag from "../components/CheckinPeriodTag.vue";
import ListPagination from "../components/ListPagination.vue";
const {
  state,
  busy,
  pageReady,
  loading,
  listPages,
  setListPage,
  setAccountEnabled,
  togglingAccounts,
  openAccount,
  runAll,
  displayName,
  profileMeta,
  ruleText,
  expiryType,
  expiryText,
  runAction,
  showTokens,
  syncProfile,
  removeAccount,
} = inject("adminUi");
</script>

<template>
  <div class="section-page-body">
    <div class="page-heading">
      <div>
        <h1>账号管理</h1>
        <p>每个账号保存独立 Token 与自动续期设置。</p>
      </div>
      <el-button type="primary" size="large" @click="openAccount()"
        ><Plus class="button-icon" />添加账号</el-button
      >
    </div>
    <section class="panel table-panel">
      <div class="panel-head">
        <div>
          <h2>全部账号</h2>
          <p>手动签到会真实向学校接口提交</p>
        </div>
        <el-button :loading="busy === 'all'" :disabled="!pageReady" @click="runAll"
          >全部签到</el-button
        >
      </div>
      <el-table
        :data="state.accounts"
        border
        empty-text="暂无账号，请先添加"
        class="data-table"
        ><el-table-column label="账号" min-width="180"
          ><template #default="{ row }"
            ><div class="table-account">
              <el-avatar
                class="avatar small"
                :size="34"
                :src="row.avatarUrl"
                alt="账号头像"
                >{{ displayName(row).slice(0, 1) }}</el-avatar
              >
              <div>
                <strong>{{ displayName(row) }}</strong
                ><small>{{ profileMeta(row) }} ···{{ row.tokenSuffix }}</small>
              </div>
            </div></template
          ></el-table-column
        ><el-table-column label="提醒邮箱" min-width="170" show-overflow-tooltip
          ><template #default="{ row }">{{
            row.emailTo || "使用默认邮箱"
          }}</template></el-table-column
        ><el-table-column label="账号状态" width="110"
          ><template #default="{ row }">
            <el-switch
              :model-value="row.enabled"
              :loading="togglingAccounts.has(row.id)"
              :disabled="loading"
              :aria-label="`${displayName(row)}的启用状态`"
              active-text="启用"
              inactive-text="停用"
              inline-prompt
              @change="setAccountEnabled(row, $event)"
            />
          </template
          ></el-table-column
        ><el-table-column label="今日签到" width="96">
          <template #default="{ row }"><CheckinStatusTag :account="row" /></template>
        </el-table-column
        ><el-table-column label="签到期限" width="116">
          <template #default="{ row }"><CheckinPeriodTag :period="row.checkinPeriod" /></template>
        </el-table-column
        ><el-table-column label="凭证有效期" min-width="120"
          ><template #default="{ row }"
            ><el-tag :type="expiryType(row)" round>{{
              expiryText(row)
            }}</el-tag></template
          ></el-table-column
        ><el-table-column label="自动续期" width="108"
          ><template #default="{ row }">{{
            row.autoRenew ? `到期前 ${row.renewBeforeDays} 天` : "关闭"
          }}</template></el-table-column
        ><el-table-column label="最近结果" min-width="160" show-overflow-tooltip
          ><template #default="{ row }">{{
            row.lastResult || "—"
          }}</template></el-table-column
        ><el-table-column label="签到时段" min-width="150" show-overflow-tooltip
          ><template #default="{ row }">{{
            ruleText(row)
          }}</template></el-table-column
        ><el-table-column label="操作" min-width="330" fixed="right"
          ><template #default="{ row }"
            ><div class="row-actions">
              <el-button
                size="small"
                type="primary"
                plain
                :loading="busy === `${row.id}-checkin`"
                @click="runAction(row, 'checkin')"
                >签到</el-button
              ><el-button
                size="small"
                type="primary"
                link
                :loading="busy === `${row.id}-renew`"
                @click="runAction(row, 'renew')"
                >续期</el-button
              ><el-button
                size="small"
                type="primary"
                link
                @click="showTokens(row)"
                >查看 Token</el-button
              ><el-button size="small" link @click="openAccount(row)"
                >编辑</el-button
              ><el-button
                size="small"
                link
                :loading="busy === `profile-${row.id}`"
                @click="syncProfile(row.id)"
                >刷新资料</el-button
              ><el-button
                size="small"
                type="danger"
                link
                @click="removeAccount(row)"
                >删除</el-button
              >
            </div></template
          ></el-table-column
        ></el-table
      >
      <ListPagination
        v-bind="listPages.accounts"
        :loading="loading"
        unit="个账号"
        @change="setListPage"
      />
    </section>
  </div>
</template>
