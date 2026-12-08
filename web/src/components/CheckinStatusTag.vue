<script setup>
import { computed } from "vue";
import { checkedInToday, dateText } from "../lib/accountDisplay.js";

const props = defineProps({ account: { type: Object, required: true } });
const checkedIn = computed(() => checkedInToday(props.account.lastSuccessAt));
</script>

<template>
  <el-tag
    class="checkin-status-tag"
    :type="checkedIn ? 'success' : 'info'"
    :title="checkedIn ? `签到成功 · ${dateText(account.lastSuccessAt)}` : '今天暂无签到成功记录'"
    effect="light"
    round
  >{{ checkedIn ? "已签到" : "未签到" }}</el-tag>
</template>
