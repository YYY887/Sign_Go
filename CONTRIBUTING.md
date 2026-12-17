# 开发与发布

## 本地开发

- Go 版本由 `go.mod` 确定，Node.js 使用 24，Wails CLI 固定为 v2.13.0。
- 前端依赖使用 `npm ci`，更新依赖时同步提交 `web/package-lock.json`。
- Go 修改后执行 `gofmt`、`go test ./...` 和 `go vet ./...`。
- 所有业务测试使用本地替身或临时数据库，不提交真实签到或发送真实邮件。
- 领域规则放在 `internal/domain`，流程放在 `internal/application`，持久化/学校 API/SMTP 放在 `internal/infrastructure`，协议与窗口交互放在 `internal/interfaces`。

## 发布

主分支与 PR 自动执行 Linux/Windows 的格式、测试、静态检查和服务器编译，再构建 Windows MSI 与 Linux 服务端包。桌面免登录通过进程内访问边界实现，Web 服务端继续要求 JWT。安装测试使用独立的产品标识和临时数据验证安装、升级与卸载。预检不执行后台任务。

发布新版本前更新 `CHANGELOG.md`，提交并推送代码，然后创建一个新的 SemVer 标签：

```bash
git tag -a v1.0.1 -m "Release v1.0.1"
git push origin v1.0.1
```

标签触发同一质量门槛，通过后自动创建 GitHub Release，附上 Windows MSI、Linux tar.gz 和 `SHA256SUMS.txt`。`v1.2.0-beta.1` 这样的标签会标为预发布。已发布版本不可覆盖，修复应发布新标签。

发布步骤只使用 GitHub 自动提供的 `GITHUB_TOKEN`，仅发布任务具有 `contents: write` 权限。无须配置生产数据库、Token、SMTP 密码或 SSH 密钥。

运行 `python scripts/check-source.py` 检查已跟踪源码。真实 `.env`、数据库、日志、WebView2 缓存以及包含账号数据的私有包不得提交或上传到公开 Release。公开打包脚本会拒绝含上述数据的目录。升级只替换程序与静态资源，保留使用者的数据与密钥。
