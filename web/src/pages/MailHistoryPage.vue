<script setup>
import { inject, onUnmounted, ref } from 'vue'
import { Refresh } from '@element-plus/icons-vue'
import MailContentDialog from '../components/MailContentDialog.vue'
import ListPagination from '../components/ListPagination.vue'

const { state, loading, load, dateText, listPages, setListPage, setMailSearch } = inject('adminUi')
const mailPage = listPages['mail-history']
const search = ref(mailPage.search)
const openedRecordID = ref('')
let searchTimer

function searchRecords(term) {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(() => { void setMailSearch(term) }, 250)
}

onUnmounted(() => clearTimeout(searchTimer))
const statusLabel = (status) => ({ sent: '已发送', failed: '发送失败', skipped: '未发送' })[status] || status
const statusType = (status) => ({ sent: 'success', failed: 'danger', skipped: 'info' })[status] || 'info'
</script>

<template>
  <div class="section-page-body">
    <div class="page-heading">
      <div><h1>邮件通知历史</h1><p>查看发送结果和收件地址。</p></div>
      <el-button :icon="Refresh" :loading="loading" @click="load">刷新记录</el-button>
    </div>
    <section class="panel table-panel mail-history-panel">
      <div class="mail-history-toolbar">
        <el-input v-model.trim="search" clearable aria-label="搜索邮件历史" placeholder="搜索事件、账号或收件邮箱" @input="searchRecords" />
      </div>
      <el-table :data="state.mailHistory" border :empty-text="mailPage.search ? '没有匹配的邮件记录' : '暂无邮件通知记录'" class="data-table mail-history-table">
        <el-table-column label="时间" min-width="170"><template #default="{ row }">{{ dateText(row.at) }}</template></el-table-column>
        <el-table-column prop="accountName" label="账号" min-width="110" />
        <el-table-column prop="action" label="关联事件" min-width="130" />
        <el-table-column prop="recipient" label="收件邮箱" min-width="220"><template #default="{ row }">{{ row.recipient || '旧记录未保存' }}</template></el-table-column>
        <el-table-column label="状态" width="105"><template #default="{ row }"><el-tag :type="statusType(row.status)" round>{{ statusLabel(row.status) }}</el-tag></template></el-table-column>
        <el-table-column prop="message" label="详情" min-width="260" show-overflow-tooltip />
        <el-table-column label="正文" width="132" fixed="right">
          <template #default="{ row }">
            <el-button
              v-if="row.hasContent"
              link
              type="primary"
              class="mail-content-action"
              @click="openedRecordID = row.id"
            >查看邮件</el-button>
            <span v-else class="mail-content-unavailable">{{ row.status === 'sent' ? '旧记录未归档' : '—' }}</span>
          </template>
        </el-table-column>
      </el-table>
      <ListPagination
        :page="mailPage.page"
        :page-size="mailPage.pageSize"
        :total="mailPage.total"
        :loading="loading"
        @change="setListPage"
      />
    </section>
    <MailContentDialog
      v-if="openedRecordID"
      :key="openedRecordID"
      :record-id="openedRecordID"
      @close="openedRecordID = ''"
    />
  </div>
</template>

<style scoped>
.mail-content-unavailable {
  color: #64748b;
  font-size: 12px;
}

.mail-content-action {
  min-height: 36px;
}

@media (max-width: 780px) {
  .mail-content-action {
    min-height: 44px;
  }
}
</style>
