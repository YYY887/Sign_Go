# 架构与运行边界

## 入口与依赖

`cmd/server` 装配配置、数据库、学校客户端、SMTP、应用服务和 HTTP 服务。`cmd/desktop` 装配相同依赖，使用 Wails 的进程内资源处理器提供 UI 和 API，不创建本机 TCP 监听端口。

桌面启动直接显示总览，API 请求由 Go 包装器加入私有上下文，HTTP 请求头、查询参数和浏览器 JWT 不能伪造这一权限。桌面不注册登录和管理员密码路由，Web 服务端继续使用原来的加密登录和 JWT 认证。

| 目录 | 职责 |
| --- | --- |
| `config` | 环境变量、配置文件、路径解析与启动校验 |
| `internal/domain/checkin` | 账号、Token、签到期限和规则时段等纯业务规则 |
| `internal/application/checkin` | 账号操作、按顺序签到、续期、通知和共用定时器 |
| `internal/application/auth` | 一次性登录挑战与解密 |
| `internal/infrastructure/persistence` | SQLite、AES-GCM、历史归档和存储事务 |
| `internal/infrastructure/school` | 学校 API、历史位置选择、签到请求加密 |
| `internal/infrastructure/mailer` | SMTP/TLS 和 HTML 邮件渲染 |
| `internal/interfaces/http/handler` | 请求校验、JWT 鉴权、分页、接口响应与服务端静态资源 |
| `internal/interfaces/desktop` | Wails 资源适配、托盘、窗口生命周期和原生错误提示 |
| `web/src/pages`、`components`、`lib` | Vue 页面、共用组件和展示/登录工具 |

核心用例通过小接口调用仓储、学校客户端与通知器。领域层不依赖 HTTP、SQLite 驱动或 Wails。UI 的单独页面继续使用各自 API；Token 和邮件正文只在需要时加载，普通列表不返回完整凭据。

## 生命周期

服务器与桌面版共用 `Service.RunBackground`。日常维护负责续期、到期提醒与资料同步；每日签到由可重置定时器触发，不使用每分钟签到重试。改变时间设置会重新安排下次执行。

桌面关闭窗口时隐藏到托盘，任务继续；显式退出会取消请求、停止定时器，等待后台任务与异步通知结束，再关闭 SQLite。管理员登录通知使用独立且有 30 秒期限的应用上下文，避免 HTTP 响应完成后被请求取消。

## 数据与交付

SQLite 使用原生在线备份机制生成一致性快照，下载后检查完整性与 SHA-256。数据库中的账号、SMTP、Token 历史和邮件正文加密保存，需要与原 `.env` 中的密钥配对。桌面与服务端是独立存储，不会自动双向同步。

构建输出与使用者数据分开。公开打包只允许 EXE、使用说明和配置示例；包含 `.env`、数据库、日志或 WebView2 缓存的目录会被拒绝。CI 使用临时空数据做启动预检，不依赖生产服务或真实账号。

安装版把程序放在用户 Programs 目录，数据放在 `%LOCALAPPDATA%\SignHelpYou`。首次运行自动生成密钥与空库；私有安装包仅在用户目录无数据时导入配套快照。升级与卸载均保留用户数据。原便携目录继续兼容。
