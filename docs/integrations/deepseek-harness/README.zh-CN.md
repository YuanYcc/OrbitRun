# 连接 DSH 账户余额（可选，只读）

**OrbitRun 桌面直接连接：Agent → DeepSeek Harness → 更多详情 → 连接 DSH 账户余额。** 余额桥已内置，无需下载或填写目录。下方仅保留高级用户的旧手动方案。[内置连接与验收边界](MANAGED.md)。

安装或检测到 DeepSeek Harness 不代表已经连接钱包。DSH 账户接口不提供统一的 5 小时/每周订阅额度。会话 token 统计、DSH 账户普通/赠送余额、DeepSeek 开放平台 API 钱包是三套独立数据。打开会话读取不会连接钱包，不要为查余额填写 API Key 或打开整个 DSH 会话目录。

## Windows 私测版
1. **需要支持 Web overlay 的 DSH CLI、相应版本的账号服务及你本人已登录的 DSH Web 账户。** 只有 Desktop 安装包、CLI 不在 PATH，或者版本不支持 overlay 时，请保持未连接；不要把账户令牌或配置文件交给 OrbitRun。DSH Desktop 的独立 UI 不保证能加载 CLI overlay。
2. 解压本目录，查看 `wallet.mjs` 和 `wallet-overlay.yml`。只有你自行启动 overlay，它才会在 DSH 进程内每两分钟向 DSH 原生账户服务查询余额；不会向模型发提示或向 OrbitRun 传凭据。OrbitRun 只读你指定的一个本地余额 JSON。不要使用网络共享或公开/U 盘多人共用目录存放余额文件。
3. 在同一个普通 PowerShell 窗口，先创建一个在本机用户目录下的专用文件夹（未修改系统级环境变量）：
   ```powershell
   $dir = Join-Path $env:LOCALAPPDATA 'OrbitRun-PrivateWallet'
   New-Item -ItemType Directory -Path $dir -Force | Out-Null
   $env:ORBITRUN_DSH_WALLET_FILE = Join-Path $dir 'dsh-wallet.json'
   dsh --version
   ```
   将下面的占位文本换成上一步输出的**实际版本号**，例如去掉命令名，只填数字开头的版本串。在解压出的目录中运行：
   ```powershell
   $env:ORBITRUN_DSH_VERSION = '<实际版本号>'
   Start-Process -FilePath 'dsh' -ArgumentList 'web','--patch','./wallet-overlay.yml' -WorkingDirectory (Get-Location).Path
   ```
   如果当前 DSH 通过脚本启动或这条命令不能解析它，可改在另一个 PowerShell 窗口设置同样的两个变量，进入解压目录后运行 `dsh web --patch ./wallet-overlay.yml`。登录由 DSH 自己处理。
4. 退出原有 OrbitRun，再从设过相同钱包变量的普通 PowerShell 窗口启动你原来的 OrbitRun 私测启动器（或桌面版）。双击资源管理器中的程序通常不会继承临时变量。**不要**修改私测启动器的隔离目录、DSH_HOME 或登录资料。到「Agent → DeepSeek Harness → 更多详情」看连接状态、上次记录时间、普通与赠送余额。
5. 超过 5 分钟没成功更新会显示“已过期”，不作为当前余额。若显示“等待”，请核对两个进程是否继承同一文件、实际版本号、DSH 是否在运行并已登录。返回空数组只是“未返回金额”，不是 0；只有账户明确返回 0 才显示 0。未连接不等于没钱。

**停用**：关闭带 overlay 的 DSH，退出 OrbitRun，清除进程变量或关闭这次终端。按需手动删除上面指定的单个余额文件，再照常启动即可。私测中离线 fixtures 已覆盖这些状态，但没有替你登录验证真实余额。
