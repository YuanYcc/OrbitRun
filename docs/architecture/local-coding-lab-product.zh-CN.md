# OrbitRun 产品本机 Python 试验（v2）

此版针对现有 Colab Linux x64/T4 的本机 GPU 和已有 Qwen 模型。不是先前依赖系统 Go 的验收仓，不额外证明桌面 GUI、原生 Codex 或跨 Agent 停止。原型 v1 的代码、产物与状态仍独立存在，新工具不读取或改写旧任务。

- 用户只需一次上传新的便携 Python 附件；选择运行才启动交付的、带 SHA 校验的静态 OrbitRun Linux CLI。默认不安装、不重新下载、不访问 Drive、用户项目或账号；不需要系统 Go。产品自己创建任务 ID、绑定固定模型 revision、专用工作树、范围 SHA 和唯一运行 ID。任务、运行和实际终态不可混用；模糊失联保持未知，不自动重发。
- 命令：`plan --case elapsed-python-intervals-v2 --model Qwen/Qwen3.5-4B --revision 851bf6e806efd8d0a36b00ddf55e13ccb7b8cd0a`；`run --task <taskID> --scope <scopeSHA256> --confirm one-local-free-t4-fixture`；`status --task <taskID>`。常规账户和通用桌面操作仍关闭。
- 固定 Python Git 种子 `a4e5cb2d63b5200cb7979b61f49b34da5434b572`，只有 `elapsed.py` 可改。接受模型给出的普通 Python 函数。只允许固定测试需要的语法与纯计算函数，其他代码不进入执行。标准库测试含 4 个公开行为和 20 个边界样例。独立记录初始红、候选后的真实测试、Git 差异、CUDA/模型与原始回执哈希。模型结果是否能过取决于真实输出；不内置修复、不重试。
- 保留旧 Go 路径：源码 `1574bf4c5b1ecae7624e3a826677079bb4b064c6` 对应的独立二进制；不同种子/验证器的成绩不能合并。

构建机离线编译 Linux x64 静态产品 CLI 后，可用 `python3 tools/localcodinglab/package_v2.py <含二进制和冻结源码号的构建目录>` 生成单附件与 Colab 启动单元格。用户端无需编译。

T4 启动先在专用无账户环境中禁止外部网络，只让已安装的 torch 初始化 CUDA；此时没有拿到提示，也不读权重。初始化后对已有和新线程禁止联网和本地 socket，核验并关闭最多一个仅由本次初始化新增的 AF_UNIX 描述符。确认不剩 socket、GPU 固定算术仍正常后，父进程才给提示。来源不明的描述符、驱动不兼容或未知终态都不能放行，也不重发。这一步是环境验证，不是模型任务通过。

同一任务无论返回、失败还是结果未知，都不能重发。单个运行时一次只执行一个任务；显式新建并确认的独立任务可共用已有权重，不清除旧任务的记录。
