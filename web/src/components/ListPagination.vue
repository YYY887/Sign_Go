<script setup>
import { ElConfigProvider } from "element-plus";
import zhCn from "element-plus/es/locale/lang/zh-cn.mjs";

const props = defineProps({
  page: { type: Number, required: true },
  pageSize: { type: Number, required: true },
  total: { type: Number, required: true },
  loading: Boolean,
  hidePageSizes: Boolean,
  unit: { type: String, default: "条" },
});
const emit = defineEmits(["change"]);

function changePage(page) {
  if (page !== props.page) emit("change", page, props.pageSize);
}

function changeSize(size) {
  if (size !== props.pageSize) emit("change", 1, size);
}
</script>

<template>
  <div class="table-footer list-pagination">
    <span>共 {{ total }} {{ unit }}</span>
    <el-config-provider :locale="zhCn">
      <el-pagination
        :current-page="page"
        :page-size="pageSize"
        :page-sizes="[10, 20, 50, 100]"
        :pager-count="5"
        :total="total"
        :disabled="loading"
        :layout="hidePageSizes ? 'prev, pager, next, jumper' : 'sizes, prev, pager, next, jumper'"
        size="small"
        background
        @update:current-page="changePage"
        @update:page-size="changeSize"
      />
    </el-config-provider>
  </div>
</template>

<style scoped>
.list-pagination {
  flex-wrap: wrap;
}

.list-pagination :deep(.el-pagination) {
  flex-wrap: wrap;
  row-gap: 8px;
  max-width: 100%;
}
</style>
