<script setup>
import { computed, provide, reactive, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { ElMessage, ElMessageBox } from "element-plus";
import {
  Bell,
  Calendar,
  DataLine,
  Document,
  Lock,
  Menu,
  Message,
  Refresh,
  Setting,
  SwitchButton,
  User,
} from "@element-plus/icons-vue";
import {
  expiryText,
  expiryType,
  dateText,
  displayName,
  profileMeta,
  ruleText,
} from "./lib/accountDisplay.js";
import AccountDialog from "./components/AccountDialog.vue";
import TokenHistoryDialog from "./components/TokenHistoryDialog.vue";
import { encryptLoginCredentials } from "./lib/loginEncryption.js";
import { isDesktop } from "./lib/platform.js";

const route = useRoute();
const router = useRouter();
const session = ref(isDesktop ? "" : localStorage.getItem("signweb_session") || "");
const loginEmail = ref("");
const password = ref("");
const loginError = ref("");
const loginBusy = ref(false);
const busy = ref("");
const loading = ref(false);
const pageReady = ref(false);
let pageRequest;
let tokenRequest;
let overviewLimits = null;
const section = computed(() => route.name);
const sectionTabs = [
  { key: "overview", label: "总览", icon: DataLine },
  { key: "accounts", label: "账号管理", icon: User },
  { key: "automation", label: "自动任务", icon: Calendar },
  { key: "mail", label: "邮件提醒", icon: Bell },
  { key: "mail-history", label: "邮件通知历史", icon: Message },
  { key: "activity", label: "执行记录", icon: Document },
  { key: "admin", label: "管理员设置", icon: Setting },
].filter(item => !isDesktop || item.key !== "admin");
const mobileNav = ref(false);
const endpoints = {
  overview: "/api/overview",
  accounts: "/api/accounts",
  activity: "/api/events",
  "mail-history": "/api/mail/history",
  automation: "/api/automation",
  mail: "/api/mail/settings",
  admin: "/api/admin",
};
const state = ref({
  accountCount: null,
  batchCheckinAvailableCount: 0,
  accounts: [],
  events: [],
  mailHistory: [],
  defaults: { autoRenew: true, renewBeforeDays: 3 },
  smtpPasswordSet: false,
  adminEmail: "",
});
const listPages = reactive({
  accounts: { page: 1, pageSize: 10, total: 0 },
  activity: { page: 1, pageSize: 20, total: 0 },
  "mail-history": { page: 1, pageSize: 20, total: 0, search: "" },
});
const overview = ref({ accountCount: 0, enabledCount: 0, batchCheckinAvailableCount: 0, signedToday: 0, expiringCount: 0, accounts: [], events: [], autoCheckin: false, checkinTime: "22:00" });
const settings = reactive({
  autoCheckin: false,
  checkinTime: "22:00",
  renewTime: "08:00",
  smtp: {
    enabled: false,
    host: "",
    port: 465,
    tlsMode: "tls",
    username: "",
    password: "",
    from: "",
    to: "",
  },
});
const accountOpen = ref(false);
const togglingAccounts = reactive(new Set());
const tokenHistoryOpen = ref(false);
const tokenHistoryAccount = ref(null);
const tokenHistory = ref([]);
const tokenHistoryLoading = ref(false);
const tokenPage = reactive({ page: 1, pageSize: 3, total: 0 });
const accountForm = reactive({
  id: "",
  name: "",
  token: "",
  emailTo: "",
  enabled: true,
  autoRenew: true,
  renewBeforeDays: 3,
  checkinMode: "permanent",
  checkinDays: 1,
  restartCheckinPeriod: false,
});
const adminForm = reactive({ email: "", currentPassword: "", newPassword: "", confirmPassword: "" });

async function api(path, options = {}) {
  const credential = isDesktop ? "" : session.value;
  const headers = {
    "Content-Type": "application/json",
    ...(credential ? { Authorization: `Bearer ${credential}` } : {}),
    ...(options.headers || {}),
  };
  const response = await fetch(path, { ...options, headers });
  let data = {};
  try {
    data = await response.json();
  } catch {
    /* handled below */
  }
  if (!isDesktop && response.status === 401 && path !== "/api/login") {
    if (!options.signal?.aborted && credential === session.value) logout();
    throw new Error("登录已过期，请重新登录");
  }
  if (!response.ok)
    throw new Error(data.error || `请求失败（HTTP ${response.status}）`);
  return data;
}

function logout() {
  if (isDesktop) return;
  pageRequest?.abort();
  closeTokenHistory();
  accountOpen.value = false;
  accountForm.token = "";
  settings.smtp.password = "";
  Object.assign(adminForm, { currentPassword: "", newPassword: "", confirmPassword: "" });
  session.value = "";
  localStorage.removeItem("signweb_session");
  void router.replace({ name: "login" });
}

async function login() {
  if (loginBusy.value) return;
  if (!password.value) {
    loginError.value = "请输入管理密码";
    return;
  }
  loginError.value = "";
  loginBusy.value = true;
  try {
    const envelope = await encryptLoginCredentials(
      { email: loginEmail.value, password: password.value },
      () => api("/api/login/challenge"),
    );
    const data = await api("/api/login", {
      method: "POST",
      body: JSON.stringify(envelope),
    });
    session.value = data.session;
    localStorage.setItem("signweb_session", data.session);
    password.value = "";
    loginError.value = "";
    await router.replace({ name: "overview" });
  } catch (error) {
    loginError.value = error.message;
  } finally {
    loginBusy.value = false;
  }
}

function load() {
  return loadSection();
}

async function loadSection(update = {}) {
  pageRequest?.abort();
  pageRequest = undefined;
  pageReady.value = false;
  loading.value = false;
  const page = section.value;
  let path = endpoints[page];
  if ((!isDesktop && !session.value) || !path || (page === "overview" && !overviewLimits)) return;
  if (page === "overview") path += `?${new URLSearchParams(overviewLimits)}`;
  const list = listPages[page];
  const pagination = list && { ...list, ...update };
  if (pagination) {
    const params = new URLSearchParams({ page: pagination.page, pageSize: pagination.pageSize });
    if (pagination.search) params.set("q", pagination.search);
    path += `?${params}`;
  }
  const request = new AbortController();
  pageRequest = request;
  loading.value = true;
  try {
    const data = await api(path, { signal: request.signal });
    if (pageRequest !== request || request.signal.aborted || section.value !== page) return;
    if (page === "overview") {
      overview.value = data;
      state.value.accountCount = overview.value.accountCount;
    } else if (page === "accounts") {
      state.value.accounts = data.accounts;
      state.value.accountCount = data.total;
      state.value.batchCheckinAvailableCount = data.batchCheckinAvailableCount;
      state.value.defaults = data.defaults;
    } else if (page === "activity") {
      state.value.events = data.items;
    } else if (page === "mail-history") {
      state.value.mailHistory = data.items;
    } else if (page === "automation") {
      Object.assign(settings, data);
    } else if (page === "mail") {
      settings.smtp = { ...data.smtp, password: "" };
      state.value.smtpPasswordSet = data.smtpPasswordSet;
      state.value.adminEmail = data.adminEmail;
    } else if (page === "admin") {
      adminForm.email = data.email || "";
    }
    if (list) {
      Object.assign(list, { page: data.page, pageSize: data.pageSize, total: data.total });
      if (page === "mail-history") list.search = pagination.search;
    }
    pageReady.value = true;
  } catch (error) {
    if (!request.signal.aborted) ElMessage.error(error.message);
  } finally {
    if (pageRequest === request) {
      pageRequest = undefined;
      loading.value = false;
    }
  }
}

function setOverviewLimits(accountLimit, activityLimit) {
  if (section.value !== "overview") return;
  if (overviewLimits?.accountLimit === accountLimit && overviewLimits?.activityLimit === activityLimit) return;
  overviewLimits = { accountLimit, activityLimit };
  void load();
}

function getMailRecord(id, signal) {
  return api(`/api/mail/history/${encodeURIComponent(id)}`, { signal });
}

function setListPage(page, pageSize) {
  return loadSection({ page, pageSize });
}

function setMailSearch(search) {
  if (section.value === "mail-history") return loadSection({ page: 1, search: search.trim() });
}
const editingProfile = computed(() =>
  state.value.accounts.find((account) => account.id === accountForm.id),
);

function select(name) {
  void router.push({ name });
  mobileNav.value = false;
}

async function syncProfile(id, quiet = false) {
  busy.value = `profile-${id}`;
  try {
    const result = await api(`/api/accounts/${id}/profile`, { method: "POST" });
    if (!quiet || !result.success)
      ElMessage({
        type: result.success ? "success" : "warning",
        message: result.message,
      });
    await load();
  } catch (error) {
    ElMessage.warning(`资料暂未获取：${error.message}`);
  } finally {
    if (busy.value === `profile-${id}`) busy.value = "";
  }
}

function openAccount(account) {
  const periodDays = account?.checkinPeriod?.days || 0;
  Object.assign(
    accountForm,
    account
      ? {
          id: account.id,
          name: account.name,
          token: "",
          emailTo: account.emailTo || "",
          enabled: account.enabled,
          autoRenew: account.autoRenew,
          renewBeforeDays: account.renewBeforeDays,
          checkinMode: periodDays > 0 ? "days" : "permanent",
          checkinDays: periodDays || 1,
          restartCheckinPeriod: false,
        }
      : {
          id: "",
          name: "",
          token: "",
          emailTo: "",
          enabled: true,
          autoRenew: state.value.defaults.autoRenew,
          renewBeforeDays: state.value.defaults.renewBeforeDays,
          checkinMode: "permanent",
          checkinDays: 1,
          restartCheckinPeriod: false,
        },
  );
  accountOpen.value = true;
}

async function saveAccount() {
  if (!accountForm.name.trim()) return ElMessage.warning("请填写账号名称");
  if (!accountForm.id && !accountForm.token.trim())
    return ElMessage.warning("请填写 Token");
  if (
    accountForm.emailTo &&
    !accountForm.emailTo
      .split(",")
      .every((value) => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value.trim()))
  )
    return ElMessage.warning("提醒邮箱格式不正确");
  const finite = accountForm.checkinMode === "days";
  if (finite && (!Number.isInteger(accountForm.checkinDays) || accountForm.checkinDays < 1 || accountForm.checkinDays > 3650)) {
    return ElMessage.warning("请填写 1 到 3650 之间的签到天数");
  }
  busy.value = "account";
  try {
    const { id, checkinMode, checkinDays, restartCheckinPeriod, ...fields } = accountForm;
    const payload = {
      ...fields,
      checkinDays: checkinMode === "days" ? checkinDays : 0,
      restartCheckinPeriod: finite && restartCheckinPeriod,
    };
    const saved = await api(id ? `/api/accounts/${id}` : "/api/accounts", {
      method: id ? "PUT" : "POST",
      body: JSON.stringify(payload),
    });
    accountOpen.value = false;
    ElMessage.success("账号已保存");
    await load();
    if (payload.token) void syncProfile(saved.id, true);
  } catch (error) {
    ElMessage.error(error.message);
  } finally {
    if (busy.value === "account") busy.value = "";
  }
}

async function setAccountEnabled(account, enabled) {
  if (togglingAccounts.has(account.id) || account.enabled === enabled) return;
  togglingAccounts.add(account.id);
  try {
    await api(`/api/accounts/${encodeURIComponent(account.id)}/enabled`, {
      method: "PATCH",
      body: JSON.stringify({ enabled }),
    });
    ElMessage.success(enabled ? "账号已启用" : "账号已停用");
    await load();
  } catch (error) {
    ElMessage.error(error.message);
  } finally {
    togglingAccounts.delete(account.id);
  }
}

async function removeAccount(account) {
  try {
    await ElMessageBox.confirm(
      `删除「${account.name}」？历史记录会保留。`,
      "删除账号",
      { type: "warning" },
    );
  } catch {
    return;
  }
  busy.value = account.id;
  try {
    await api(`/api/accounts/${account.id}`, { method: "DELETE" });
    ElMessage.success("账号已删除");
    await load();
  } catch (error) {
    ElMessage.error(error.message);
  } finally {
    busy.value = "";
  }
}

async function runAction(account, action) {
  const label = action === "checkin" ? "真实提交签到" : "续期 Token";
  try {
    await ElMessageBox.confirm(
      `即将为「${account.name}」${label}，是否继续？`,
      label,
      { type: "warning" },
    );
  } catch {
    return;
  }
  busy.value = `${account.id}-${action}`;
  try {
    const result = await api(`/api/accounts/${account.id}/${action}`, {
      method: "POST",
    });
    result.success
      ? ElMessage.success(result.message)
      : ElMessage.error(result.message);
    await load();
  } catch (error) {
    ElMessage.error(error.message);
  } finally {
    busy.value = "";
  }
}

async function runAll() {
  if (!pageReady.value) return;
  const count = section.value === "accounts"
    ? state.value.batchCheckinAvailableCount
    : overview.value.batchCheckinAvailableCount;
  if (!count) return ElMessage.warning("没有在签到期限内的启用账号");
  try {
    await ElMessageBox.confirm(
      `即将对 ${count} 个在签到期限内的启用账号逐一提交签到。`,
      "全部签到",
      { type: "warning" },
    );
  } catch {
    return;
  }
  busy.value = "all";
  try {
    const results = await api("/api/checkin-all", { method: "POST" });
    const success = results.filter((item) => item.success).length;
    ElMessage({
      type: success === results.length ? "success" : "warning",
      message: `完成：${success} 成功，${results.length - success} 失败。请查看执行记录。`,
    });
    await load();
  } catch (error) {
    ElMessage.error(error.message);
  } finally {
    busy.value = "";
  }
}

function saveAutomation() {
  if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(settings.checkinTime))
    return ElMessage.warning("签到时间请填写为 HH:MM");
  if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(settings.renewTime))
    return ElMessage.warning("续期时间请填写为 HH:MM");
  const { autoCheckin, checkinTime, renewTime } = settings;
  return savePageSettings("/api/automation", { autoCheckin, checkinTime, renewTime });
}

function saveMailSettings() {
  return savePageSettings("/api/mail/settings", settings.smtp);
}

async function savePageSettings(path, data) {
  if (!pageReady.value) return;
  const page = section.value;
  busy.value = "settings";
  try {
    await api(path, {
      method: "PUT",
      body: JSON.stringify(data),
    });
    ElMessage.success("设置已保存");
    if (section.value === page) await load();
  } catch (error) {
    ElMessage.error(error.message);
  } finally {
    busy.value = "";
  }
}

async function sendTestMail(to) {
  if (!pageReady.value) return;
  busy.value = "mail-test";
  try {
    const result = await api("/api/mail/test", {
      method: "POST",
      body: JSON.stringify({ to }),
    });
    if (result.status === "sent") ElMessage.success("测试邮件已发送");
    else ElMessage.error(result.message);
  } catch (error) {
    ElMessage.error(error.message);
  } finally {
    busy.value = "";
  }
}

async function saveAdmin() {
  if (!pageReady.value) return;
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(adminForm.email))
    return ElMessage.warning("请填写有效的管理员邮箱");
  if (!adminForm.currentPassword)
    return ElMessage.warning("请输入当前密码");
  if (adminForm.newPassword && adminForm.newPassword.length < 10)
    return ElMessage.warning("新密码至少 10 个字符");
  if (adminForm.newPassword !== adminForm.confirmPassword)
    return ElMessage.warning("两次输入的新密码不一致");
  busy.value = "admin";
  try {
    await api("/api/admin", {
      method: "PUT",
      body: JSON.stringify({
        email: adminForm.email,
        currentPassword: adminForm.currentPassword,
        newPassword: adminForm.newPassword,
      }),
    });
    loginEmail.value = adminForm.email;
    adminForm.currentPassword = "";
    adminForm.newPassword = "";
    adminForm.confirmPassword = "";
    logout();
    ElMessage.success("管理员设置已保存，请重新登录");
  } catch (error) {
    ElMessage.error(error.message);
  } finally {
    busy.value = "";
  }
}

function showTokens(account) {
  tokenHistoryAccount.value = account;
  tokenHistory.value = [];
  tokenPage.page = 1;
  tokenPage.total = 0;
  tokenHistoryOpen.value = true;
  return loadTokenPage(1);
}

async function loadTokenPage(page) {
  const account = tokenHistoryAccount.value;
  if (!account || !tokenHistoryOpen.value) return;
  tokenRequest?.abort();
  const request = new AbortController();
  tokenRequest = request;
  tokenHistoryLoading.value = true;
  try {
    const params = new URLSearchParams({ page, pageSize: tokenPage.pageSize });
    const data = await api(`/api/accounts/${encodeURIComponent(account.id)}/tokens?${params}`, { signal: request.signal });
    if (tokenRequest === request && tokenHistoryOpen.value) {
      tokenHistory.value = data.items;
      Object.assign(tokenPage, { page: data.page, total: data.total });
    }
  } catch (error) {
    if (!request.signal.aborted) ElMessage.error(error.message);
  } finally {
    if (tokenRequest === request) {
      tokenRequest = undefined;
      tokenHistoryLoading.value = false;
    }
  }
}

function closeTokenHistory() {
  tokenRequest?.abort();
  tokenRequest = undefined;
  tokenHistoryLoading.value = false;
  tokenHistoryOpen.value = false;
  tokenHistory.value = [];
  tokenHistoryAccount.value = null;
}

provide("adminUi", {
  api,
  loginEmail,
  password,
  loginError,
  loginBusy,
  login,
  adminForm,
  saveAdmin,
  state,
  overview,
  settings,
  busy,
  loading,
  pageReady,
  listPages,
  setListPage,
  setMailSearch,
  accountOpen,
  accountForm,
  editingProfile,
  tokenHistoryOpen,
  tokenHistoryAccount,
  tokenHistory,
  tokenHistoryLoading,
  tokenPage,
  loadTokenPage,
  load,
  setOverviewLimits,
  getMailRecord,
  runAll,
  select,
  openAccount,
  saveAccount,
  setAccountEnabled,
  togglingAccounts,
  syncProfile,
  removeAccount,
  runAction,
  saveAutomation,
  saveMailSettings,
  sendTestMail,
  showTokens,
  closeTokenHistory,
  displayName,
  profileMeta,
  ruleText,
  expiryType,
  expiryText,
  dateText,
});

watch(section, () => {
  overviewLimits = null;
  closeTokenHistory();
  void load();
}, { immediate: true });
</script>

<template>
  <RouterView v-if="section === 'login' || section === 'not-found'" />
  <div v-else class="app-shell">
    <aside class="sidebar" :class="{ 'sidebar-open': mobileNav }">
      <div class="sidebar-top">
        <img class="brand-mark cat-logo" src="/signflow-cat.png" alt="" />
        <div><strong>SignFlow</strong><small>签到管理台</small></div>
      </div>
      <div class="side-caption">工作空间</div>
      <nav aria-label="主导航">
        <button
          :class="{ active: section === 'overview' }"
          @click="select('overview')"
        >
          <DataLine /><span>总览</span></button
        ><button
          :class="{ active: section === 'accounts' }"
          @click="select('accounts')"
        >
          <User /><span>账号管理</span
          ><em v-if="state.accountCount !== null">{{ state.accountCount }}</em></button
        ><button
          :class="{ active: section === 'automation' }"
          @click="select('automation')"
        >
          <Calendar /><span>自动任务</span></button
        ><button
          :class="{ active: section === 'mail' }"
          @click="select('mail')"
        >
          <Bell /><span>邮件提醒</span></button
        ><button
          :class="{ active: section === 'mail-history' }"
          @click="select('mail-history')"
        >
          <Message /><span>邮件通知历史</span></button
        ><button
          :class="{ active: section === 'activity' }"
          @click="select('activity')"
        >
          <Document /><span>执行记录</span>
        </button>
        <button v-if="!isDesktop" :class="{ active: section === 'admin' }" @click="select('admin')">
          <Setting /><span>管理员设置</span>
        </button>
      </nav>
      <div class="side-bottom">
        <div class="side-status">
          <span class="status-dot"></span>
          <div><strong>服务运行中</strong><small>按学校规则签到</small></div>
        </div>
        <button v-if="!isDesktop" class="logout" @click="logout"><SwitchButton />退出登录</button>
      </div>
    </aside>
    <div v-if="mobileNav" class="nav-backdrop" @click="mobileNav = false"></div>
    <main class="main-content">
      <header class="topbar">
        <button
          class="menu-button"
          aria-label="打开菜单"
          @click="mobileNav = true"
        >
          <Menu />
        </button>
        <div class="breadcrumb">
          工作空间 <span>/</span>
          {{
            {
              overview: "总览",
              accounts: "账号管理",
              automation: "自动任务",
              mail: "邮件提醒",
              "mail-history": "邮件通知历史",
              activity: "执行记录",
              admin: "管理员设置",
            }[section]
          }}
        </div>
        <div class="top-actions">
          <span class="today-label">{{
            new Date().toLocaleDateString("zh-CN", {
              timeZone: "Asia/Shanghai",
              year: "numeric",
              month: "long",
              day: "numeric",
            })
          }}</span><el-button
            circle
            :icon="Refresh"
            :loading="loading"
            aria-label="刷新数据"
            @click="load"
          />
        </div>
      </header>
      <nav class="workspace-tabs" aria-label="页面标签">
        <button
          v-for="item in sectionTabs"
          :key="item.key"
          :class="{ active: section === item.key }"
          @click="select(item.key)"
        >
          <component :is="item.icon" class="tab-icon" />
          <span>{{ item.label }}</span>
        </button>
      </nav>
      <div
        class="page-content"
        :class="{ 'overview-page': section === 'overview' }"
        v-loading="loading"
      >
        <RouterView />
      </div>
    </main>
    <AccountDialog />
    <TokenHistoryDialog />
  </div>
</template>
