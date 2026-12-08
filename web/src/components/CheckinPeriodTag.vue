<script setup>
import { computed } from "vue";
import { dateText } from "../lib/accountDisplay.js";

const props = defineProps({ period: Object });
const label = computed(() => {
  if (!props.period || props.period.state === "permanent") return "永久签到";
  if (props.period.state === "expired") return "签到到期";
  if (props.period.state === "pending") return "尚未开始";
  return `剩余 ${props.period.remainingDays} 天`;
});
const type = computed(() => {
  if (!props.period || props.period.state === "permanent") return "primary";
  if (props.period.state !== "active") return "info";
  return props.period.remainingDays <= 1 ? "warning" : "success";
});
</script>

<template>
  <el-tag
    :type="type"
    :title="period?.expiresAt ? `到期时间：${dateText(period.expiresAt)}（北京时间）` : label"
    effect="light"
    round
  >{{ label }}</el-tag>
</template>
