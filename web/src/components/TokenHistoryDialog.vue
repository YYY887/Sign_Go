<script setup>
import { inject } from "vue";
import { ElMessage } from "element-plus";
import { CopyDocument } from "@element-plus/icons-vue";
import ListPagination from "./ListPagination.vue";

const {
  tokenHistoryOpen,
  tokenHistoryAccount,
  tokenHistory,
  tokenHistoryLoading,
  tokenPage,
  loadTokenPage,
  closeTokenHistory,
  dateText,
} = inject("adminUi");

async function copyToken(token) {
  try {
    await navigator.clipboard.writeText(token);
    ElMessage.success("Token 已复制");
  } catch {
    ElMessage.warning("复制失败，请手动选中 Token");
  }
}
</script>

<template>
  <el-dialog
    v-model="tokenHistoryOpen"
    class="token-history-dialog"
    width="min(92vw, 720px)"
    top="8vh"
    destroy-on-close
    @close="closeTokenHistory"
  >
    <template #header>
      <div class="token-dialog-heading">
        <el-avatar :size="38" :src="tokenHistoryAccount?.avatarUrl">
          {{
            (
              tokenHistoryAccount?.nickname ||
              tokenHistoryAccount?.name ||
              "账"
            ).slice(0, 1)
          }}
        </el-avatar>
        <div>
          <h2>Token 更新记录</h2>
          <p>
            {{
              tokenHistoryAccount?.nickname ||
              tokenHistoryAccount?.name ||
              "账号"
            }}
          </p>
        </div>
      </div>
    </template>

    <div v-loading="tokenHistoryLoading" class="token-history">
      <div class="token-history-summary">
        <span>最新记录在前</span>
        <span>完整凭证仅在此处显示</span>
      </div>
      <el-empty
        v-if="!tokenHistoryLoading && !tokenHistory.length"
        description="暂无 Token 记录"
        :image-size="70"
      />
      <article
        v-for="(item, index) in tokenHistory"
        :key="`${tokenPage.page}-${index}`"
        class="token-record-card"
        :class="{ current: tokenPage.page === 1 && index === 0 }"
      >
        <div class="token-record-top">
          <div class="token-record-title">
            <el-tag
              v-if="tokenPage.page === 1 && index === 0"
              type="primary"
              size="small"
              effect="light"
              >当前使用</el-tag
            >
            <el-tag v-else type="info" size="small" effect="plain"
              >历史版本</el-tag
            >
            <strong>{{ item.action }}</strong>
          </div>
          <time>{{ item.at ? dateText(item.at) : "原始记录 · 时间未知" }}</time>
        </div>
        <div class="token-record-sub">
          {{
            item.expiresAt
              ? `有效期至 ${dateText(item.expiresAt)}`
              : "有效期未知"
          }}
        </div>
        <div class="token-record-value">
          <code>{{ item.token }}</code>
          <el-button
            type="primary"
            plain
            size="small"
            :icon="CopyDocument"
            @click="copyToken(item.token)"
            >复制</el-button
          >
        </div>
      </article>
    </div>
    <ListPagination
      v-bind="tokenPage"
      :loading="tokenHistoryLoading"
      hide-page-sizes
      @change="loadTokenPage"
    />
    <template #footer>
      <el-button type="primary" @click="closeTokenHistory">完成</el-button>
    </template>
  </el-dialog>
</template>
