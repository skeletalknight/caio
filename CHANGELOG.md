# 更新记录

格式参照 [Keep a Changelog](https://keepachangelog.com/zh-CN/)，版本号遵循[语义化版本](https://semver.org/lang/zh-CN/)。

## [0.1.2] - 2027-01-02

- Windows 上可以在 WSL 2 里使用（实验性），`⌥E` 用 Windows 的资源管理器打开目录。
- 修复：随手终端刚打开时马上按 `⌥E`，打开的是主目录。
- 修复：终端会报告底色时（例如 Windows Terminal），Codex 的输入框没有横线，手机发消息时提示“会话没有接收文字”。
- 修复：Linux 上 `PATH` 很长时，`caio phone --autostart on` 报错 `command too long`。在 WSL 里配对手机时不再问是否自动连接，因为 Windows 启动后不会自己启动 WSL。

## [0.1.1] - 2027-01-02

- 修复：手机直接连到能识别语音的那台电脑时，没有语音输入的按钮。

## [0.1.0] - 2027-01-02

第一个公开版本。

- 一个窗口管理多台机器上的 Claude Code、Codex 和 Antigravity CLI 会话，右侧是原生界面。
- 全部历史按目录分组，搜索标题和对话内容，不启动 CLI 就能预览。
- 会话在后台运行，窗口关闭、断线和重启后都能继续。
- 随手终端、分叉、改名、把任务交接给另一个 CLI。
- 服务器通过 SSH 加入，只需要 tmux；没有公网地址的机器可以主动共享到服务器。
- 手机网页：进度、回复、批准、通知、语音输入、图片和文件，浅色和深色外观，用配对加 Face ID 保护。
- 手机到电脑端到端加密（Noise IK），中间的服务器只转发，看不到内容，也操作不了。
- 在 Safari 里配对过后，添加到主屏幕的应用用面容 ID 就能登录，不用再配对一次。
- 电脑重启后自动连接，接通电源时不睡眠，两项都由用户选择。
- 在手机上打开 agent 做的图片、PDF 和文档；Claude 和 Codex 做好后会主动展示。
- `caio speech` 让自己的电脑用 whisper.cpp 识别手机上说的话，录音不离开自己的机器。
- 支持 macOS 和 Linux，tmux 3.3 到 3.8，深色和浅色终端，中文和英文界面。

[0.1.2]: https://github.com/skeletalknight/caio/releases/tag/v0.1.2
[0.1.1]: https://github.com/skeletalknight/caio/releases/tag/v0.1.1
[0.1.0]: https://github.com/skeletalknight/caio/releases/tag/v0.1.0
