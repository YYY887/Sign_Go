<script setup>
import { inject } from "vue";
import { Refresh } from "@element-plus/icons-vue";
import ListPagination from "../components/ListPagination.vue";
const { state, loading, load, dateText, listPages, setListPage } = inject("adminUi");
</script>

<template>
  <div class="section-page-body">
    <div class="page-heading">
      <div>
        <h1>执行记录</h1>
        <p>最近 200 条账号、设置、签到、续期和邮件事件。</p>
      </div>
      <el-button :icon="Refresh" :loading="loading" @click="load"
        >刷新记录</el-button
      >
    </div>
    <section class="panel table-panel">
      <el-table
        :data="state.events"
        border
        empty-text="暂无执行记录"
        class="data-table"
        ><el-table-column label="时间" min-width="175"
          ><template #default="{ row }">{{
            dateText(row.at)
          }}</template></el-table-column
        ><el-table-column
          prop="accountName"
          label="账号"
          min-width="130" /><el-table-column
          prop="action"
          label="操作"
          min-width="120" /><el-table-column label="结果" width="90"
          ><template #default="{ row }"
            ><el-tag :type="row.success ? 'success' : 'danger'" round>{{
              row.success ? "成功" : "失败"
            }}</el-tag></template
          ></el-table-column
        ><el-table-column
          prop="message"
          label="详情"
          min-width="280"
          show-overflow-tooltip
      /></el-table>
      <ListPagination v-bind="listPages.activity" :loading="loading" @change="setListPage" />
    </section>
  </div>
</template>
