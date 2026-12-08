<script setup>
import { computed, inject, onMounted, onUnmounted, ref } from "vue";

const props = defineProps({ recordId: { type: String, required: true } });
const emit = defineEmits(["close"]);
const { dateText, getMailRecord } = inject("adminUi");
const opened = ref(true);
const record = ref(null);
const loading = ref(false);
const error = ref("");
const plain = ref(false);
let request;

const content = computed(() => record.value?.content);
const preview = computed(() => {
  const html = content.value?.html;
  if (!html) return "";
  const policy = `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'">`;
  return /<head\b[^>]*>/i.test(html)
    ? html.replace(/<head\b[^>]*>/i, (head) => head + policy)
    : policy + html;
});

async function loadRecord() {
  const current = new AbortController();
  request = current;
  loading.value = true;
  error.value = "";
  try {
    const data = await getMailRecord(props.recordId, current.signal);
    if (!current.signal.aborted) record.value = data;
  } catch (failure) {
    if (!current.signal.aborted) error.value = failure.message;
  } finally {
    if (!current.signal.aborted) loading.value = false;
  }
}

onMounted(loadRecord);
onUnmounted(() => request?.abort());
</script>

<template>
  <el-dialog
    v-model="opened"
    title="邮件内容"
    width="min(94vw, 760px)"
    top="5vh"
    @closed="emit('close')"
  >
    <div v-loading="loading" class="mail-content" :aria-busy="loading">
      <div v-if="error" class="preview-error">
        <el-alert :title="error" type="error" :closable="false" />
        <el-button @click="loadRecord">重试</el-button>
      </div>
      <template v-else-if="content">
        <h2 class="mail-subject">{{ content.subject }}</h2>
        <dl class="mail-metadata">
          <div><dt>发件人</dt><dd>{{ content.from }}</dd></div>
          <div><dt>收件人</dt><dd>{{ record.recipient }}</dd></div>
          <div><dt>发送时间</dt><dd>{{ dateText(record.at) }}</dd></div>
        </dl>
        <div v-if="preview" class="preview-switch">
          <el-button link type="primary" @click="plain = !plain">{{ plain ? "查看 HTML" : "查看纯文本" }}</el-button>
        </div>
        <iframe
          v-if="preview && !plain"
          class="mail-body"
          title="邮件 HTML 正文"
          sandbox=""
          referrerpolicy="no-referrer"
          :srcdoc="preview"
        />
        <pre v-else class="mail-body plain-body">{{ content.text }}</pre>
      </template>
      <el-empty v-else-if="!loading" description="此记录没有归档的邮件正文" :image-size="64" />
    </div>
  </el-dialog>
</template>

<style scoped>
.mail-content {
  min-height: 112px;
}

.mail-subject {
  margin: 0 0 12px;
  color: #1d2c42;
  font-size: 18px;
  line-height: 1.4;
  overflow-wrap: anywhere;
}

.mail-metadata {
  display: grid;
  gap: 6px;
  margin: 0 0 10px;
  font-size: 13px;
}

.mail-metadata > div {
  display: grid;
  grid-template-columns: 66px minmax(0, 1fr);
}

.mail-metadata dt {
  color: #52637b;
}

.mail-metadata dd {
  margin: 0;
  overflow-wrap: anywhere;
}

.preview-switch {
  display: flex;
  justify-content: flex-end;
  padding-bottom: 6px;
}

.mail-body {
  display: block;
  width: 100%;
  height: clamp(200px, 56dvh, 580px);
  margin: 0;
  border: 1px solid #dfe7f1;
  border-radius: 6px;
  background: #f6f8fc;
}

.plain-body {
  overflow: auto;
  padding: 14px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  line-height: 1.6;
}

.preview-error {
  display: grid;
  justify-items: start;
  gap: 12px;
}

@media (max-width: 480px) {
  .preview-switch .el-button {
    min-height: 44px;
  }
  .mail-body {
    height: 48dvh;
  }
}
</style>
