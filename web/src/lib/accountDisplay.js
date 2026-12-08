export function expiryText(account) {
  if (!account.expiresAt) return "有效期未知";
  const days = Math.ceil((new Date(account.expiresAt) - Date.now()) / 86400000);
  if (days < 0) return "已过期";
  if (days === 0) return "今天到期";
  return `剩余 ${days} 天`;
}
export function expiryType(account) {
  if (!account.expiresAt) return "info";
  const days = (new Date(account.expiresAt) - Date.now()) / 86400000;
  return days <= 0
    ? "danger"
    : days <= account.renewBeforeDays
      ? "warning"
      : "success";
}
export function dateText(value) {
  return value
    ? new Date(value).toLocaleString("zh-CN", {
        timeZone: "Asia/Shanghai",
        hour12: false,
      })
    : "—";
}

const beijingDate = new Intl.DateTimeFormat("zh-CN", {
  timeZone: "Asia/Shanghai",
  year: "numeric",
  month: "numeric",
  day: "numeric",
});

export function checkedInToday(lastSuccessAt, now = new Date()) {
  if (!lastSuccessAt) return false;
  const lastSuccess = Date.parse(lastSuccessAt);
  return Number.isFinite(lastSuccess)
    && beijingDate.format(lastSuccess) === beijingDate.format(now);
}

export function displayName(account) {
  return account.nickname || account.name;
}
export function profileMeta(account) {
  return (
    [account.number, account.userClass].filter(Boolean).join(" · ") ||
    account.name
  );
}
export function ruleText(account) {
  if (!account.rules?.length) return "规则待同步";
  return account.rules
    .map(
      (rule) =>
        `${rule.name || "签到"} ${rule.start?.slice(0, 5) || "—"}–${rule.end?.slice(0, 5) || "—"}`,
    )
    .join("，");
}
