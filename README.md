# SignHelpYou · Go / Wails

[![Build](https://github.com/YYY887/-Go/actions/workflows/build.yml/badge.svg)](https://github.com/YYY887/-Go/actions/workflows/build.yml)
[下载版本](https://github.com/YYY887/-Go/releases) · [桌面版使用](docs/desktop.md) · [开发与版本发布](CONTRIBUTING.md) · [变更记录](CHANGELOG.md)

Go 后端与 Vue 3 / Vite / Element Plus 管理页，同时支持 Wails Windows 桌面和 Linux 服务端。签到流程查询可用规则，读取同一规则最近一次有效历史位置，获取准备接口的 `a`、`b`、`nonce`，按字段顺序计算 MD5 签名，以 AES-ECB / PKCS#7 加密后提交。学校接口仍会独立判断签到时间、位置等条件；历史位置不保证今天有效。

## 功能

- 多账号管理：每个账号有独立 Token、签到期限、启用状态、自动续期阈值和提醒邮箱。签到期限默认永久，也可设置 1 至 3650 天，从保存时起每 24 小时计为一天。修改天数或勾选「重新计时」会开启新周期。列表显示期限剩余天数和到期时间，并可直接启用或停用账号。
- 学校资料：保存 Token 后读取 `/api/auth/user`，在账号概览、列表和编辑页显示头像、昵称、学号与班级。已保存账号会在后台定期同步，也可在账号操作中手动刷新；学校未提供头像时显示名称首字。
- 手动签到：单独签到会直接向学校提交，期限和账号开关只控制定时签到与「全部签到」。批量签到会按顺序提交已启用且在期限内的账号，两种手动操作都需要确认。
- 自动签到：每天到管理页设定的北京时间后由定时器执行一轮，按账号顺序读取学校规则和 `canCheckin`；在规则时段内且学校允许时，使用同一规则最近一次有效历史位置提交。昨天漏签也可继续。先查询近 30 天，没有有效位置时再查更早记录（1970 年起至近 30 天窗口之前），按签到日期、时间选最近一条，忽略无效经纬度、未来时间和其他规则记录。始终没有有效位置则停止提交。支持跨午夜规则，同一签到时段每个账号最多自动提交一次。
- Token 续期：支持手动续期。自动续期在每天指定时间检查已开启自动续期的账号，对达到各自到期阈值的 Token 续期。签到期限和签到开关独立于续期设置。新 Token 立即写回 SQLite。
- SMTP 事件邮件：账号添加或更换 Token、手动/自动签到、手动/自动续期的成功或失败都会通知。Token 到期前 72 小时内及过期后每天最多提醒一次；续期成功后按新 Token 重新计算。账号填写提醒邮箱时优先发送到该地址；留空时使用 SMTP 默认收件邮箱。邮件失败会单独记录，不改变原操作结果，邮件不包含完整 Token。
- 管理员登录提醒：登录成功后记录登录时间、来源 IP 和 User-Agent，并异步发送邮件；优先发到管理员设置中的邮箱，未设置时发到 SMTP 默认收件邮箱。只有直连来源为本机回环地址时才采用反向代理提供的 `X-Real-IP` 或 `X-Forwarded-For` 末段；反向代理应覆盖 `X-Real-IP` 或追加真实客户端地址，避免客户端伪造来源 IP。登录失败不发送成功提醒。
- 邮件提醒需要启用 SMTP 并配置收件邮箱。账号使用专用提醒邮箱或默认收件邮箱，管理员登录使用管理员邮箱或默认收件邮箱。未启用或没有收件地址时直接跳过邮件提醒，签到、续期和登录等操作仍有各自的记录。
- 邮件通知历史：展示最近 200 条通知的关联事件、收件邮箱、发送结果和失败原因。新记录来自实际投递尝试，旧版本的记录也可查看。邮件设置页可用已保存的 SMTP 配置发送测试邮件。
- 管理页面：查看账号、凭证剩余天数、最近结果、自动任务、邮件设置和最近 200 条记录。账号新增、修改、删除及设置保存也会写入执行记录。
- 全局水印：管理页、登录页和弹窗显示淡色 `SignHelpYou` 字样，不遮挡操作。

## 要求与启动

需要 Go 1.26、Node.js 和 npm。Go 使用无 CGO 的 SQLite 驱动 `modernc.org/sqlite`。首先在项目根目录生成本地配置：

```bash
cp .env.example .env
python3 -c 'import base64,secrets; print(base64.b64encode(secrets.token_bytes(32)).decode())'
```

将生成值填入 `.env` 的 `APP_DATA_KEY`，并设置强管理密码 `APP_ADMIN_PASSWORD`。`.env` 和 `data/` 已在 `.gitignore` 中。Windows PowerShell 可用 `Copy-Item .env.example .env`，以及 `py -3 -c 'import base64,secrets; print(base64.b64encode(secrets.token_bytes(32)).decode())'`。

构建前端并运行后端：

```bash
cd web
npm install
npm run build
cd ..
go run ./cmd/server
```

打开 `http://127.0.0.1:8080/mytx`，首次用 `.env` 中的管理密码登录，管理员邮箱可留空。登录后在“管理员设置”填写邮箱，也可更换密码；之后须使用邮箱和密码登录。先添加账号 Token，再配置时间、自动签到和邮件。Token 文本可只填原始值，无需 `Bearer` 前缀。保存后账号 Token 和 SMTP 凭据会以 AES-GCM 加密存入 `data/signweb.db`；执行事件不包含 Token。

登录成功后生成有效期 30 天的签名 JWT，并存于浏览器本地存储；服务重启不会使其失效。修改管理员邮箱或密码会使旧 JWT 失效。新密码仅以加盐哈希存入已加密数据库，不以明文保存。`APP_ADMIN_PASSWORD` 是首次设置前的初始密码，更新后以数据库中的密码为准。

登录需从 HTTPS 或本机回环地址打开管理页。浏览器从 `GET /api/login/challenge` 获取公钥和一次性挑战，再用 AES-256-GCM 加密邮箱与密码，并用 RSA-OAEP（SHA-256）包装随机 AES 密钥。`POST /api/login` 只接受该加密请求。挑战在使用后失效，未使用的挑战有效期最多两分钟。部署时仍需 HTTPS 来保护整个管理会话。

在“账号管理”点击“查看 Token”可查看当前和历次添加、更换、续期的**完整** Token，并可逐条复制。记录按新到旧排列，显示来源、时间及可解析的有效期；旧版本账号首次更新时会保留原 Token，但其原始写入时间未知。`GET /api/accounts/{id}/tokens` 需要管理会话才会返回完整记录，普通 `GET /api/accounts` 只提供 Token 后缀，响应禁止缓存。历史记录与当前 Token 一起加密存于 SQLite。请保护管理密码、数据库及备份。

管理页分别读取 `GET /api/overview`、`/api/accounts`、`/api/automation`、`/api/mail/settings`、`/api/mail/history`、`/api/events` 和 `/api/admin`。总览根据账号概览和最近活动的可用空间，分别传入 `accountLimit` 和 `activityLimit`。账号、执行记录、邮件和 Token 历史通过 `page` 和 `pageSize` 分页，邮件历史的 `q` 会在分页前筛选结果。自动任务和邮件配置通过各自的接口保存。

邮件发送成功后，主题、发件人、HTML 和纯文本正文加密归档在 SQLite，并随最近 200 条邮件记录保留。邮件历史列表只读摘要，点击“查看邮件”才通过 `GET /api/mail/history/{id}` 加载正文。升级前的旧记录没有归档正文。

前端开发模式可分别运行 `go run ./cmd/server` 和 `cd web && npm run dev`，Vite 会把 `/api` 转发到 `127.0.0.1:8080`。

## Linux 部署

先在构建机运行 `cd web && npm ci && npm run build`。再从项目根目录交叉编译 Linux x86-64 二进制：

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o signweb ./cmd/server
```

将 `signweb` 和 `web/dist/` 上传到服务器同一项目目录，在该目录准备 `.env`，然后直接运行 `./signweb`，或由 systemd 启动这个二进制。生产环境无需安装 Go、Node.js，也无需另起 Vue 进程。若服务监听 8020，可设置 `APP_ADDR=127.0.0.1:8020`；是否通过反向代理开放访问由服务器自行配置。

升级时仅替换二进制和 `web/dist/`，保留服务器的 `.env` 与 `data/signweb.db`。`APP_DATA_KEY` 发生变化会导致旧数据库无法解密。管理员密码和邮箱的后续修改保存在数据库中；JWT 签名依赖 `APP_DATA_KEY`，因此保留该配置和数据库后，已登录会话在 30 天有效期内不会因重启失效。

## Windows 桌面版（Wails）

桌面版复用现有 Vue 管理界面和 Go 业务服务，前端直接嵌入 EXE，不需要单独启动 Vue、Go 服务或本机 HTTP 端口。数据库与 `.env` 放在 EXE 旁边，使用原管理员账号登录。自动签到、续期和邮件继续使用本机 SQLite 中的配置。关闭窗口收起到系统托盘，菜单提供打开主窗口、收起到托盘和退出；选择退出才会停止本机任务。本机副本与服务器不会自动同步。

```powershell
go install github.com/wailsapp/wails/v2/cmd/wails@v2.13.0
.\scripts\build-desktop.ps1 -SnapshotPath "包含 .env 和 data/signweb.db 的快照目录"
```

默认输出 `release/SignHelpYou-Desktop/SignHelpYou.exe`。支持 `--check` 安全验证、`--init` 显式初始化和 `--data-dir` 指定数据目录。构建脚本会保留已有桌面数据，源码仓库和公开发布包不包含真实数据库或密钥。完整配置、运行条件和升级方式见 [桌面版说明](docs/desktop.md)。

主分支与 PR 自动执行跨平台检查和构建。推送 `v1.0.1` 这样的新版本标签后，会通过相同检查，再自动发布包含 Windows 桌面 ZIP、Linux 服务端包和 SHA-256 校验文件的 GitHub Release。详见 [发布流程](CONTRIBUTING.md)。

## 环境变量与管理页的关系

服务从当前目录 `.env` 读取配置，进程环境变量优先。`APP_ADMIN_PASSWORD`、`APP_DATA_KEY`、`APP_ADDR`、`APP_DB_PATH`、`WEB_DIST`、`SCHOOL_BASE_URL` 每次启动读取。其余自动任务和 SMTP 变量只在**首次创建 SQLite 数据库**时初始化管理设置；之后以管理页保存的值为准。`AUTO_RENEW_ENABLED` 和 `AUTO_RENEW_DAYS` 作为**新建账号**的默认值，已存在账号可在管理页分别修改。

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `APP_ADDR` | `127.0.0.1:8080` | 管理服务监听地址 |
| `APP_ADMIN_PASSWORD` | 无 | 必填，管理密码 |
| `APP_DATA_KEY` | 无 | 必填，32 字节随机数的标准 Base64；丢失后无法解密原数据库 |
| `APP_DB_PATH` | `data/signweb.db` | SQLite 路径 |
| `AUTO_CHECKIN_ENABLED` | `false` | 首次启动是否开启自动签到 |
| `AUTO_CHECKIN_TIME` | `22:00` | 首次启动的每日自动签到时间，北京时间，`HH:MM` |
| `AUTO_RENEW_TIME` | `08:00` | 每日续期检查时间，北京时间，`HH:MM` |
| `AUTO_RENEW_ENABLED` | `true` | 新账号默认是否自动续期 |
| `AUTO_RENEW_DAYS` | `3` | 新账号默认到期前多少天续期 |
| `SMTP_ENABLED` | `false` | 首次启动是否开启账号事件邮件提醒 |
| `SMTP_HOST`、`SMTP_PORT` | 空、`465` | SMTP 服务器与端口 |
| `SMTP_TLS_MODE` | `tls` | `tls` 为直连 TLS，`starttls` 为升级 TLS |
| `SMTP_USERNAME`、`SMTP_PASSWORD` | 空 | SMTP 认证信息 |
| `SMTP_FROM`、`SMTP_TO` | 空 | 发件人与默认收件地址；多个收件人用英文逗号分隔。账号可以覆盖默认收件地址 |

自动续期只对含可解析 `exp` 的 JWT 生效；无法读取有效期的 Token 可在管理页手动续期。自动签到时间可在“自动任务”手动设置；每天到点仅执行一轮，按账号顺序检查学校规则时段和实时状态。不在时段内、学校不允许或接口暂时不可用的账号会跳过当次，不会每分钟重试。失败后可在管理页手动重试。所有时间按北京时间计算，服务器本机时钟需要准确。

默认仅监听本机。若部署到服务器并对外访问，应通过 HTTPS 反向代理访问管理页，并妥善保护 `.env`、数据库和备份。管理入口为 `/mytx`；各页面使用 `/mytx/overview` 等独立路径。根路径和未知路径返回 404。`robots.txt`、HTML 元标签及 `X-Robots-Tag` 禁止索引，已知爬虫 User-Agent 会收到 403；这些措施不能代替管理员认证。

服务端向终端输出结构化操作日志，包括账号保存、资料同步、签到、续期、邮件结果和管理接口状态；日志不输出完整 Token 或 SMTP 密码。管理页的“执行记录”显示最近 200 条持久化事件。新增账号后如果列表仍为空，请刷新页面并查看保存时的提示或终端的接口状态。

如果手动续期成功却未收到邮件，先在“邮件通知历史”查看该次“手动续期”的发送状态。`SMTP TLS 握手失败: first record does not look like a TLS handshake` 表示当前端口与加密方式不匹配，可在邮件设置页调整 `SSL/TLS` 或 `STARTTLS`，保存后使用“发送测试邮件”验证。

## 结构与验证

`cmd/server` 只负责装配和生命周期；`config` 管理配置；`internal/domain/` 放规则与密码哈希；`internal/application/checkin` 编排任务；`internal/infrastructure` 实现学校 API、SQLite 和 SMTP；`internal/interfaces/http/handler` 提供管理 API 和静态页面。前端由 `web/src/router.js` 管理独立路由，`App.vue` 装配导航与操作状态，`web/src/pages/` 放各管理页面，`web/src/components/` 放账号与 Token 弹窗，`web/src/lib/` 放展示函数。生产环境只需运行编译后的 Go 二进制，它直接提供 `web/dist` 静态文件，无需单独运行 Vue 进程。

```bash
gofmt -l $(rg --files -g '*.go')
go test ./...
go vet ./...
cd web && npm run build
```

测试使用本地模拟接口和临时 SQLite 数据库，不会向学校接口发起签到请求。
