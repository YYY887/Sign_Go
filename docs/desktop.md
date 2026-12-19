# SignHelpYou Windows 安装版

双击 `SignHelpYou-v<版本>-windows-amd64.msi` 安装到当前 Windows 用户。安装完成后可从桌面或开始菜单打开，直接进入总览。可在 Windows「设置 → 应用 → 已安装的应用」卸载。

Vue 页面与 Go 服务均在桌面进程中运行。首次打开需要 Microsoft Edge WebView2，缺少运行时会提示安装。

## 数据与升级

| 内容 | 默认位置 |
| --- | --- |
| 程序 | `%LOCALAPPDATA%\Programs\SignHelpYou` |
| 配置与解密密钥 | `%LOCALAPPDATA%\SignHelpYou\.env` |
| SQLite | `%LOCALAPPDATA%\SignHelpYou\data\signweb.db` |
| 日志 | `%LOCALAPPDATA%\SignHelpYou\desktop.log` |
| 界面缓存 | `%LOCALAPPDATA%\SignHelpYou\webview` |

首次运行会自动生成随机密钥与空数据库。迁移便携版时，先从托盘退出旧版，备份同一份 `.env` 和 `data/signweb.db`，再将它们放入尚未初始化的用户数据目录。公开 MSI 仅包含可执行文件和使用说明。

**升级前先从托盘退出程序。升级与卸载均保留用户数据。** 重新安装后可继续使用原账号。备份时同时保存 `.env` 和 `data`；密钥丢失后无法解密旧数据库。本机数据与服务器独立，不会自动双向同步。

原便携目录继续兼容：EXE 旁有 `.env` 时，读取该目录的数据。也可使用 `SignHelpYou.exe --data-dir "D:\SignHelpYou-data"` 指定其他目录。

## 自动任务与托盘

签到时间、账号开关、签到期限、续期阈值和邮件在管理页面配置。`.env` 中的 `DESKTOP_BACKGROUND_TASKS=true` 启用本机后台任务。新建空数据库默认关闭自动签到；导入数据后沿用原设置。

关闭窗口会收起到托盘，自动签到与续期继续运行。托盘提供“打开主窗口”“收起到托盘”“退出程序”，选择退出才会停止本机任务。再次启动会恢复已有窗口。

「自动任务 → 开机自启」默认关闭，开启后用户每次登录 Windows 时从托盘启动。开关立即保存，升级保留自启设置，卸载移除启动快捷方式。

安装版每轮自动签到结束后会通过 Windows 系统通知汇总成功、失败和跳过的账号数。右键托盘图标选择「测试系统通知」可以立即查看效果。在 Windows「设置 → 系统 → 通知」管理 SignHelpYou 的提醒。

电脑需要开机、联网并保持程序运行。错过设定时间后，如果启动应用或定时器恢复时原学校签到窗口仍开放，会检查当次任务，已提交的账号会跳过。暂停所有本机后台任务可将 `DESKTOP_BACKGROUND_TASKS` 改为 `false`，从托盘退出后重新打开。

## 构建与验证

源码构建需要 Go 1.26、Node.js 24 和 Wails v2.13.0。脚本自动下载并校验固定版本的 WiX Toolset。

```powershell
go install github.com/wailsapp/wails/v2/cmd/wails@v2.13.0
go test ./...
go vet ./...
.\scripts\build-desktop.ps1 -Version 1.1.0 -OutputDirectory release\desktop-public
```

`-SnapshotPath` 可在输出目录的便携版旁准备配套数据，快照包含 `.env` 和 `data/signweb.db`。MSI 内容始终相同，发布脚本只打包公开 MSI。

```powershell
.\scripts\smoke-desktop.ps1 -Executable release\desktop-public\SignHelpYou.exe
.\scripts\smoke-installer.ps1 -Executable release\desktop-public\SignHelpYou.exe
```

安装测试使用独立的产品标识和临时目录，验证安装、升级、卸载、自启快捷方式和数据保留。程序保留 `--check` 与 `--init` 诊断选项，这两种模式均不运行后台任务。

桌面 API 仅由 Wails 进程内部授予访问权限，不提供登录接口或依赖浏览器 JWT；Web 服务端仍要求原来的加密登录与 JWT 鉴权。
