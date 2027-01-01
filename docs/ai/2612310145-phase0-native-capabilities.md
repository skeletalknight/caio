# 阶段 0：三个 CLI 自带能力实测

2026-12-31 在本机（macOS，Apple M4，16 GB）和一台 Linux 服务器上实测。版本：Claude Code 2.1.358、Codex 0.180.0、agy 1.6.6、tmux 3.6a。测试使用独立的 tmux 服务和临时目录，测试会话已全部删除，没有修改任何现有配置。

## 结论

三个 CLI 各自都已经有会话总览、后台运行和远程控制，Codex 和 agy 的界面甚至就是“左侧会话列表 + 右侧终端对话”。它们都只管自己的会话。CLI_Agent_in_one 要补的是**跨 CLI、跨机器的统一一层**：一个列表、一套快捷键、一个手机入口。

路线 A（原样运行官方界面，外面加一层管理）在技术上成立。最初担心的“手机上批准”也有可行办法：Claude 和 Codex 能从外部结构化地批准，agy 只验证了读取“等待批准”和用终端按键回答。

## 痛点对照

| 痛点 | 自带能力 | 还缺什么 |
| --- | --- | --- |
| 看不到有哪些会话 | `claude agents`、`codex agents`、`agy agentview` | 三家合并、多台机器合并 |
| 关掉后找不回来 | `claude --resume` 按 `Ctrl+A` 显示全部目录；`codex resume --all`；`agy agentview` 可搜索 | 一次搜索三家 |
| 离开电脑无法操控 | 三家都有 remote control 命令 | 统一入口；agy 走自建网关时能否使用官方远程控制，尚未验证 |
| 换模型要退出重开 | 无 | 在同一个外壳里新建或切换到另一个 CLI 的会话 |
| VS Code 偏重 | 不适用 | 外壳本身要足够轻 |

## 状态识别

外壳需要知道每个会话是在工作、在等人，还是已空闲。三家都有不依赖屏幕识别的来源：

| CLI | 来源 | 等待批准时的表现 |
| --- | --- | --- |
| Claude | `~/.claude/sessions/<pid>.json`，或 `claude agents --json` | `status: waiting`，`waitingFor: permission prompt` |
| Codex | app-server 的 `thread/status/changed` 事件 | `activeFlags: ["waitingOnApproval"]` |
| agy | `~/.gemini/antigravity-cli/conversations/<id>.db` 的 `steps` 表 | 最后一步 `status = 9`，完成后为 3 |

agy 的 `conversation_summaries.db` 在等待批准时仍显示 `RUNNING`，不能单独用来判断。`steps.status` 的含义是从一次实测推断的，没有官方文档。

## 从第二个客户端批准

手机端要能在终端界面仍打开时回答批准请求。

- **Claude**：`PermissionRequest` hook 会收到完整的命令内容。hook 等待期间，终端里的提示照常显示。外部先回答，终端提示自动消失并注明 “Allowed by PermissionRequest hook”；终端先回答，命令直接执行。两个方向都通过。
- **Codex**：先启动 `codex app-server`，终端用 `codex resume <id> --remote <地址>` 接入，另一个客户端用 WebSocket 接入同一线程。两端同时收到批准请求，任意一端回答后另一端立即更新。两个方向都通过。
- **agy**：hook 只有 `PreToolUse`，没有专门的批准事件。目前验证过的办法是读取等待状态，再向终端发送按键。`agy acp` 和 `agy --hub` 能否接入同一个会话，尚未验证。

## 从外部发送消息

用 tmux 的 bracketed paste 发送一条四行的中文消息，三个 CLI 都把它当作一条消息接收，换行和全角标点完整。

## 会话索引

| CLI | 现成的索引 | 读取耗时 |
| --- | --- | --- |
| Codex | `~/.codex/state_5.sqlite` 的 `threads` 表 | 150 条约 3 ms |
| agy | `conversation_summaries.db`，自带全文检索表 | 38 条约 1 ms |
| Claude | 无，只有 JSONL | 314 个文件只读首尾约 1.1 s；之后按修改时间检查约 2 ms |

全量解析 Claude 的 3.7 GB 记录约需 9 秒，因此索引应只读首尾并增量更新。314 个 Claude 会话中有 274 个能从首尾取到名字、自动标题或最后一条提问。

## 占用

单个会话的实际内存（phys_footprint）：

| 进程 | 刚启动 | 长时间运行 |
| --- | --- | --- |
| Claude | 约 80 MB | 81–204 MB |
| Codex | 约 27 MB | 未测 |
| agy | 约 129 MB | 未测 |
| tmux 服务 | 约 4 MB | 未测 |

同一时刻 VS Code 的 40 个进程合计约 2.3 GB（RSS，共享内存会重复计算）。空闲会话不消耗 token，只占内存；那台服务器只有 3.8 GB 内存，所以完成后自动释放进程的设计在服务器上更重要。

## 远程机器

通过 SSH 读取那台服务器上的会话状态：首次连接约 2.5 秒，复用连接后每次约 0.35 秒。该机器有 tmux 3.4 和 Claude Code，没有 Codex、agy 和 Node.js，因此部署到服务器的部分最好是单个可执行文件，不要求额外运行时。

## 设计时要遵守的约束

- 启动 CLI 前清理继承的环境变量。从 Claude 会话里启动外壳时，`CLAUDE_*` 变量会传给子进程。
- 新目录第一次使用时，三家都可能弹出信任提示。Claude 和 Codex 的提示会保存决定，外壳应把提示交给用户，不代为同意。
- agy 全部退出后，它的 SQLite 需要用 `immutable=1` 打开；运行期间用普通只读方式打开。
- Codex 收到文字后立刻按回车，可能不会提交；发送内容和回车之间要留间隔。
- 三家的本地文件格式都不是公开承诺的接口，读取代码要集中在各自的适配器里，格式变化时只影响一处。
