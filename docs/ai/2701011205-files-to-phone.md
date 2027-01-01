# 在手机上看 agent 产出的文件：接口调研

2027-01-01。问题：手机上看不到 agent 生成的图片和 PDF。各家有没有现成接口？要不要做一个 MCP 工具或技能，自动装给所有 agent？

版本：Claude Code 2.1.358、Codex 0.180.0、agy 1.6.7。结论 1 和 2 已实现（D79–D81），agy 除外，见文末。

## 现成的接口

| | Claude Code | Codex | agy |
| --- | --- | --- | --- |
| 官方的“把文件给用户” | `SendUserFile`，只在桌面版、Remote Control 和云端提供；环境变量 `CLAUDE_CODE_ATTACHMENTS_BY_PATH=1` 能在终端里打开它，但没有写进文档 | 没有找到 | 没有找到 |
| 只对一个进程加 MCP 工具 | `--mcp-config`，免询问用 `--allowedTools` | `-c mcp_servers.…`（`-c` 已标为不推荐，仍可用），免询问用 `default_tools_approval_mode="approve"` | `--add-dir <目录>`，目录里放 `.agents/mcp_config.json` |
| 只对一个进程加技能 | `--plugin-dir` | 没有找到，只读固定位置 | 同上，`.agents/skills` |
| 技能的说明默认进上下文 | 是 | 0.176 起默认不进，只有名字和位置 | 未查 |

来源：[Claude Code 工具](https://code.claude.com/docs/en/tools-reference)、[wmux #2882](https://github.com/openwong2kim/wmux/pull/2882)、[Codex 技能](https://learn.chatgpt.com/docs/build-skills)、[Codex 设置](https://learn.chatgpt.com/docs/config-file/config-reference)、[agy 的自定义位置](https://antigravity.google/docs/customization-discovery)。

同类项目：[cc-connect](https://github.com/chenhg5/cc-connect) 让 agent 执行 `cc-connect send --image <路径>`，用法写进项目的记忆文件；wmux 打开 Claude 的 `SendUserFile`，从对话记录里取路径，并在提供文件前重新核对；[agent-mobile-control](https://github.com/Coolkidlab-Yin/agent-mobile-control) 只按允许的目录提供文件，浏览器能执行的类型（包括 SVG）只许下载。

## 实测

一个最小的 MCP 服务，只有 `show_file(path, caption)`，只加给被测的进程。任务是用 Python 标准库画一张 `chart.png`。非交互模式，每格只跑了一次。

| | Claude（Sonnet） | Codex | agy |
| --- | --- | --- | --- |
| 工具加载成功，全局设置不变 | 是 | 是 | 是 |
| 只有工具说明，用户没说要看 | 没有用 | 没有用 | 未测 |
| 只有工具说明，用户说“画完给我看看” | 用了 | 没有用，但在回复里写了 `![柱状图](绝对路径)` | 用了 |
| MCP 服务的 `instructions` 里写明“用户常在手机上看，做好就主动展示” | 主动用了 | 主动用了 | 主动用了 |

另外，图片都是通过运行 Python 生成的，不经过写文件的工具，所以 caio 现在记录的“改动过的文件”里没有它们。但最后的回复里都提到了文件名，结合会话的目录就能找到。

## 结论

1. 先从对话记录里识别：写过的文件、回复里提到的路径、Markdown 图片和链接、工具调用里的路径。对所有会话有效，包括历史会话和不是由 caio 启动的，不依赖 agent 配合。
2. 再加一个 MCP 工具 `show_file`，由 caio 程序自己提供（`caio mcp`），启动 CLI 时只加给那个进程。用法写在 `instructions` 里。工具只确认文件存在；手机从对话记录里的调用得知要展示什么，不需要另外的通道。
3. 不往各家的全局目录安装技能：违反“不碰厂商的配置”；对不在 caio 里的会话没有用，却占上下文；Codex 默认看不到说明；卸载后会留下东西。
4. 不用 Claude 的 `SendUserFile`：只有一家有，开关没有文档。遇到它的调用时照样识别。

提供文件时：只给这个会话提到过的路径，打开前重新核对；HTML 和 SVG 只许下载；“只能查看”的共享默认不提供。

## 交互模式下的补充

同一天用实现好的版本在交互界面里各跑一次，提示词都是“画成柱状图，存成 chart.png”，没有说要看：

- Claude：先用 `ToolSearch` 找到工具，画完后调用，没有弹出批准。
- Codex：画完后调用，没有弹出批准。
- agy：`--add-dir` 不会多问一次信任，工具加载成功，但没有用它；先去查看了多出来的目录。明确要求时，它先读工具的两份说明再调用。回答里有 `[chart.png](file:///…)`。所以不给 agy 加工具。

PDF 在 WKWebView（macOS 上与 Safari 相同的引擎）里用 pdf.js 正常显示，包括没有内嵌字体的中文。真实的 iPhone 上还没有试过。
