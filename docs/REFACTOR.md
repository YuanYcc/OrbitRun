# OrbitRun 架构重构验收记录

## 基线

在 Linux amd64 上从 `YuanYcc/OrbitRun` 的 `dd6eedb` 创建 `refactor/de-monolith`。Go 为 1.26.11，Node.js 为 24.22.3，npm 为 11.19.1。两个前端包均通过 `npm ci --ignore-scripts` 安装锁定依赖。

| 基线检查 | 实测 |
| --- | --- |
| `./app.sh --generate` | 成功，提交的 app.js 无差异，678,489 字节 |
| `./app.sh --build` | 成功，Linux 原生 onwatch 可执行文件，含 menubar 标签 |
| `go vet ./...` | 通过 |
| `./app.sh --test-frontend` | 9 个文件，93 项通过 |
| `node --test tests/js/*.test.cjs` | 39 项通过 |
| `npm --prefix extensions/vscode test` 及 `npm --prefix extensions/vscode run build` | 146 项通过，扩展打包通过 |
| `./app.sh --test` | 首轮 web 包超过 20 分钟，其他包通过。调整包级时限后分包确认全部通过，详情见下文 |

原始提交没有一次全绿的默认时限运行。首次运行在创建内存 SQLite 库时达到 web 包时限。保持工作树、`-race -cover -count=1` 和测试断言不变，临时把脚本中的包级超时改为 60 分钟，完整复跑耗时 1,950 秒。仅 `TestLocalNotificationCenterDesktopEntry` 的本机请求触及原有 5 秒时限。单独复跑整个 `./internal/web` 包，1,106.112 秒通过。未增加客户端时限。

用 `GOFLAGS=-coverprofile=...` 记录实际覆盖的语句。基线取第二轮全套中成功的包和最后一次通过的 web 包，同一包只计一次。覆盖率按已执行语句总数除以可覆盖语句总数计算，包含没有测试的可执行包。

| 范围 | 覆盖语句 | 总语句 | 覆盖率 |
| --- | ---: | ---: | ---: |
| 整仓 | 40,710 | 54,731 | 74.3820% |
| internal/web | 10,724 | 14,685 | 73.0269% |
| cmd/onwatch | 3,057 | 4,642 | 65.8552% |

## 第一阶段

- 仪表板原有 182 处 innerHTML 赋值和 4 处 insertAdjacentHTML。检查直接插值、嵌套片段以及由数组和中间变量生成的 HTML。用户及接口文本在输出位置使用 escapeHTML，账号名称和地区只转义一次，数字显示先收敛到数字。新增 DOM 用例检查属性、文本、会话和通知。
- 原 legacy.js 的 53 个空 catch 和 1 个空 Promise 失败回调现在保留回退值并按操作去重记录失败类型。平台同步保留最后成功状态。日志不包含接口响应、凭据或异常原文。
- 已保存的设置损坏或无法读取时，阻止会覆盖已有值的合并写入，返回 500。损坏的阿里云账户元数据不再部分生效。PID 文件按字段校验，日志输出错误合并上报，菜单栏停止失败不再报告成功。
- 仅对精确的 `:memory:` 路径复用专用空库的结构。每个连接独立复制 SQLite 页，重新设置 PRAGMA 并执行迁移。模板在发布前移除初始账户和相应序列，用户连接永远不会被序列化。磁盘与共享 URI 仍从原有 DDL 建库。并发测试覆盖连接设置、数据和表隔离以及默认账户初始化。
- 安装、更新说明与项目链接指向 OrbitRun。保留 GPL 致谢、历史问题引用、Go 模块路径、命令名、环境变量与存量配置目录。发布工作流只有在配置了仓库变量 `HOMEBREW_TAP`（格式为 owner/repo）后才会更新对应 tap，仍使用已有的 `HOMEBREW_TAP_TOKEN`。

## 第二阶段

`handlers.go` 保留 Handler 的依赖、构造和注入方法。请求按登录、设置、供应商管理、配额、历史、会话、洞察和通知分组。同一供应商的账户、配额与图表数据仍处在 web 包内，保留未导出方法和原有依赖边界。阿里云的账户管理独立于用量接口。

将第一阶段的两个输入文件与拆分后的 41 个文件分别交给 `go/parser`，去掉 import 和注释，用 `go/format` 格式化每个顶层声明再按内容摘要排序。两边均为 452 项，逐项相同。该比对包括函数体、结构体标签、状态码、错误分支和 JSON 字段。服务端 95 处 mux 注册语句和中间件实现从初始提交起未变。请求依然依次经过 CSRF、安全响应头（含 CSP）、gzip、配置的会话认证和路由。指标端点的令牌仍使用 `subtle.ConstantTimeCompare`。

为了保持上述逐项可比性，跨平台历史合并和设置的部分更新各自保留一个较长函数，分别在 `combined_history.go` 和 `settings_update.go` 中。
