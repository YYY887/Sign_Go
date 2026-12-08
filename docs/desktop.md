# SignHelpYou Windows 桌面版

双击 `SignHelpYou.exe`，使用原服务器的管理员邮箱与密码登录。Vue 页面与 Go 后端都在 EXE 中运行，不需要安装 Go、Node.js，也不需要另开浏览器或监听本机端口。系统需要 Microsoft WebView2，缺少时程序会提示安装。

## 数据与配置

已有服务端快照时，直接使用配套 `.env` 和 `data`。从公开 Release 下载的包不含私人账号或密钥，新用户先把 `.env.example` 复制为 `.env`，填写 `APP_ADMIN_PASSWORD`，并生成随机数据密钥：

```powershell
$bytes = New-Object byte[] 32
$rng = [Security.Cryptography.RandomNumberGenerator]::Create()
$rng.GetBytes($bytes)
$rng.Dispose()
[Convert]::ToBase64String($bytes)
```

将生成值填入 `.env` 的 `APP_DATA_KEY`，然后运行 `SignHelpYou.exe --init` 创建空数据库，再双击程序。首次登录邮箱留空，使用 `.env` 中配置的管理密码。初始化会拒绝覆盖已有数据库，普通启动也不会悄悄创建空数据。

请将整个文件夹一起保存或移动：

```text
SignHelpYou-Desktop/
├── SignHelpYou.exe
├── .env                 # 数据解密密钥与初始密码，不能丢失或分享
├── data/signweb.db      # 本机 SQLite
└── 使用说明.md
```

数据来自服务端一致性快照，包括账号、Token 更新记录、管理员设置、自动任务、SMTP 设置、执行记录与已归档邮件。桌面版使用本机副本；之后的改动不会自动同步回服务器。数据库和 `.env` 必须成对保留。程序升级只替换 EXE，保留本机 `.env` 和 `data`，不能用旧快照覆盖正在使用的数据。

双击启动时始终从 EXE 所在目录读取配置和数据库，与快捷方式的工作目录无关。也可通过 `SignHelpYou.exe --data-dir "D:\SignHelpYou-data"` 指定其他数据目录。日志写入该目录的 `desktop.log`；WebView2 的登录状态与缓存保存在 `webview/`，管理员登录有效期仍为 30 天。

## 自动任务

`.env` 的 `DESKTOP_BACKGROUND_TASKS=true` 表示启用本机自动签到、Token 续期、到期提醒和资料同步。签到时间、启用账号、签到期限、续期阈值和邮箱继续在原来的管理页面配置，规则与服务器版本一致。每日签到由定时器触发，账号按顺序处理。

**电脑需要保持开机且联网。点击窗口关闭按钮会收起到系统托盘，自动签到与续期继续运行；电脑休眠或关机时不能执行任务。** 点击托盘图标，在菜单中选择“打开主窗口”恢复界面，选择“退出程序”才会停止本机任务并完全退出。再次双击 EXE 会恢复已有窗口，不会启动第二套定时任务。服务器如果也运行同一份账号，应明确由哪一端负责自动任务。

需要临时暂停本机所有后台任务时，将 `DESKTOP_BACKGROUND_TASKS` 改为 `false`，从托盘退出后重新打开；手动操作仍然可用。服务端不读取这个开关。

## 验证与构建

只验证数据库解密、配置和内嵌页面，不执行签到、续期或发送邮件：

```powershell
.\SignHelpYou.exe --check
```

`--init` 仅创建空库，不启动定时任务，也不执行签到、续期或发送邮件。公开版本中的配置都是示例；真实数据库与配套密钥需要自行保管。

从源码构建（Go 1.26、Node.js/npm、Wails v2.13.0；Windows amd64，无需 GCC）：

```powershell
go install github.com/wailsapp/wails/v2/cmd/wails@v2.13.0
go test ./...
go vet ./...
.\scripts\build-desktop.ps1 -SnapshotPath "完整快照目录"
```

脚本在 `cmd/desktop` 执行 Wails 构建，将前端嵌入 EXE，并输出到 `release/SignHelpYou-Desktop`。快照目录需要同时含 `.env` 和 `data/signweb.db`。已有输出目录的数据库与配置会保留，不会被构建脚本覆盖。省略 `-SnapshotPath` 时只构建程序；需自行放入配套配置与数据库。所有数据库、真实配置、日志、WebView2 缓存及私有发布包都不提交到 Git。
