# 1.4.2 本地交接任务试验入口

这个入口仅用来核验流程和失败保护。普通模式没有注册真实执行路线，安装 CLI 或使用这组命令不会授权发送给外部模型；目前也不读取供应商凭据，不运行命令或项目，不替换既有手动交接。明确的 --fixture 模式只使用内部确定性合成记录，与普通状态数据库和原生应用数据库分离。不要用真实提示、仓库或账号验证样例。

## 从实际可执行文件重放

在构建好的 Linux 测试/原生客户端目录运行：

    python3 scripts/handoff/relay-fixture-smoke.py /absolute/path/to/onwatch

脚本启动合成执行环境、私有临时状态目录和新进程验证每条命令，不需要登录、授权真实供应商或联网。

手动体验（POSIX shell；Windows 需要当前用户拥有且 ACL 不向其他主体开放的本地目录）：

    state="$(mktemp -d)"
    chmod 700 "$state"
    onwatch handoff relay example --fixture > "$state/spec.json"
    onwatch handoff relay draft --fixture --state-dir "$state" --file "$state/spec.json"

草稿返回 id、sourceApproval、destinationApproval 和单独的 apiPermission 指纹。请先核对确切来源、目的地、模型、规则和预算，再使用对应的值：

    onwatch handoff relay approve --fixture --state-dir "$state" --id ID --role source --digest SOURCE_SHA256
    onwatch handoff relay approve --fixture --state-dir "$state" --id ID --role destination --digest DESTINATION_SHA256
    onwatch handoff relay allow-auto-api --fixture --state-dir "$state" --id ID --digest API_PERMISSION_SHA256

两个角色的确认不能互换。只有明确选择自动 API 时才使用第三项；这一选项独立且不会默认打开。修改规则后要重新读取并核对指纹。

    onwatch handoff relay preview --fixture --state-dir "$state" --id ID
    onwatch handoff relay run --fixture --state-dir "$state" --id ID
    onwatch handoff relay status --fixture --state-dir "$state" --id ID
    onwatch handoff relay render --fixture --state-dir "$state" --id ID --format markdown

preview 只检查已经获得的证据。dry-run 使用本机的假设事件文件，既不改变状态，也不是实际执行证明。run 只前进一步或核对已有回执；遇到“不确定”时先读取状态，不应重新创建同一请求。render 支持 text、markdown、json，不联络供应商。cancel 只取消允许取消的任务，不把已经开始的远程动作描述为原生撤回。

edit-rules 使用 --file 指定小型本地 JSON。规则条件是受限的类型，不接受命令、脚本或 URL。未设规则就不会自动派发。 --state-dir 必须已存在、当前用户所有且私有；程序不自动改变权限，不允许把 SQLite 指向符号链接或共享文件。不传 --fixture 的路径和合成路径不会互用或自动回退。

明确选择持续查看时，watch --id ID --timeout 30s（另按模式提供 --fixture）每两秒只重新检查已知运行中的任务，最多 15 分钟，超时或 Ctrl+C 后停止。回执不确定、额度缺失、权限不符或状态冲突等任何错误都会停止，不会重放。

真实模式的计划可保存和预演，但当前没有可执行的服务商契约，不签发自动 API 许可。已登记手动 API 和两端审核不改变这个结论。演练的检查点是版本化 JSON，而不只是 Markdown；JSON 输出保持原始字节以供机器核对，纯文本只用于粘贴。详见[桌面规则、停止回执和验收范围](V1.4.2-automatic-continuation.zh-CN.md)。
