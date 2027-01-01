# README 和展示动图

README 怎样写、动图拍什么，以及为什么。动图由 `scripts/pictures.py` 生成，改了界面后重新运行即可。

## 参考了什么

2027-01-01 读了 22 个项目的 README：herdr、cmux、orca、vibe-kanban、claude-squad、agent-deck、agent-of-empires、Codeman、opcode、happy、collie、opensessions、memex、tuios、zellij、lazygit、yazi、atuin、fzf、crush、vhs、opencode。

| 共同的做法 | 我们怎么用 |
| --- | --- |
| 居中的标志、一句话、一行链接、两三个徽章，然后立刻是展示图（herdr、agent-deck、atuin） | 一样。标志用终端里的像素字，并区分深色和浅色背景 |
| 逐个功能配一张几秒的小动图（orca、cmux、lazygit） | 每个主要功能一张，5–12 秒 |
| orca 的小动图是 800×500，正好 16:10，只有 126 KB | 全部用 16:10 |
| 安装只有一条命令，编译放到贡献文档（herdr、agent-of-empires） | README 不再写自己编译 |
| 明说“不取代 CLI，只是运行它们”（herdr） | 保留 |
| 徽章、赞助、星数曲线堆满第一屏（lazygit、tuios） | 不学 |

## 和官方 CLI 相比，只说准确的话

三家都在补会话管理，写“官方做不到”很快就会错。2027-01-01 核对过的事实：

- `claude --resume` 默认只列当前目录，`Ctrl+A` 扩大到本机所有项目；选中另一个项目的会话时，它把 `cd` 命令复制到剪贴板，而不是直接打开。
- `claude agents` 列出所有目录，但只有后台会话，在其他终端里打开的不算。
- Codex 0.180 有 Agent Command Center，agy 有 `agentview`。三家都有自己的远程控制。
- 它们都只管自己的会话，也只管这一台机器。

所以 README 的说法是：**每一家单独用都很好，难的是同时用几家、开很多会话、还有几台机器。**

## 画面

- 16:10，接近 Mac 的屏幕。画布 1040×650，输出 1440×900；GitHub 上一栏约 832 像素宽。
- 三家 CLI 始终混在一起，也始终有一台服务器上的会话。右侧照着真实的 Claude Code 2.1、Codex 0.180 和 agy 1.6 的样子画。
- caio 本身是真的在运行，按键、列表、状态、手机网页都不是画出来的。只有三家 CLI 由 `scripts/film/actor.py` 扮演，会话内容是编的。README 的图下面写明了这一点。
- 镜头只有三种：全景、推近列表、推近右侧。每次推近只为了让人看清一件事，看完就回来。
- 字幕一句话，说好处；按键单独显示成键帽，在右下角。
- 不留等待时间：CLI 思考、网络连接都剪掉。

## 主展示图 `hero`（约 29 秒）

一条线：打开 → 看全 → 切换 → 有人等我 → 找旧的 → 换一家 → 离开电脑。

| 秒 | 画面 | 字幕 | 体现的好处 |
| --- | --- | --- | --- |
| 0–2 | 窗口和像素标志，推近列表 | 三家 CLI，一个窗口 | 是什么 |
| 2–4 | 依次照亮 `claude`、`codex`、`agy` 和服务器上的会话 | 每个目录、每台机器的会话，都在一个列表里 | 一个列表 |
| 4–7 | 拉回全景，连按 `⌥↓`，右侧依次是 Claude、Codex、agy | 一个键切换，右边就是官方 CLI 本身 | 不退出重开，原来的界面 |
| 7–11 | 列表里 Codex 变成 `!`，`⌥W` 直达，批准 | 谁在等你，一眼看到 → 一个键过去，批准，继续 | 状态 |
| 11–17 | `⌥/` 搜一个只在对话里出现过的词，`Tab` 预览，回车打开 | 只记得聊过什么？搜全部对话 → 回车接着聊，不用先 cd 回去 | 找得到 |
| 17–22 | Claude 额度用完，`t` `2`，Codex 读完交接文档接着做 | 额度用完了？交给另一家接着做 | 换得动 |
| 22–28 | 手机滑入，提醒、批准，再看 agy 画的图 | 离开电脑，用手机批准 → AI 做的图，也在手机上看 | 走得开 |
| 28–29 | 标志 | CLI Agents in One | 收尾 |

## 功能动图

| 名称 | 内容 | 秒 |
| --- | --- | --- |
| `find` | 搜索 → 逐个预览三家的结果，停在那个词上 → 打开，接着聊 | 10 |
| `switch` | 收起列表，`⌥↓` 时左上角的小窗；底部提示有一个在等你，`⌥W` 过去 | 10 |
| `takeover` | 主展示图里是 Claude 交给 Codex，这里反过来 | 9 |
| `machines` | `caio machine add gpu` → 服务器的会话出现 → 关掉窗口，“三小时后”，训练已经完成 | 11 |
| `phone` | 提醒 → 批准 → 看图 → 回复一句 | 9 |

## 怎样生成

| 文件 | 作用 |
| --- | --- |
| `scripts/pictures.py` | 入口：全部，或只生成其中几个 |
| `scripts/film/stories.py` | 每部片子的分镜 |
| `scripts/film/cast.py`、`records.py` | 有哪些会话，说过什么，按三家的格式写成记录 |
| `scripts/film/actor.py` | 扮演三家 CLI |
| `scripts/film/film.py` | 把 caio 的画面录成一份时间线（JSON） |
| `scripts/film/stage.html`、`stage.js` | 画出任意一个时刻：窗口、镜头、字幕、手机 |
| `scripts/film/render.mjs` | 在 Chrome 里逐帧截图，编码成动图 |
| `scripts/film/logo.py` | 标志，像素取自 `internal/ui/logo.go` |

设置 `REELS=目录` 会留下时间线，之后可以只用 `render.mjs` 重画，不用重录。

## 格式

AVIF 动图，加一张静止的 JPG 给不支持的软件和设置了“减少动态效果”的人。

- 推拉镜头时每一帧都变，GIF 和 WebP 只能整帧存，AVIF 有视频那样的帧间压缩：主展示图约 2.5 MB，其余 0.5–0.9 MB。从国内访问 `raw.githubusercontent.com` 很慢，所以体积重要。
- `raw.githubusercontent.com` 把 `.avif` 标成 `image/avif`。Chrome、Firefox 113 和 Safari 16.4 以后都能播放。
- **Safari 每显示一帧，都从上一个完整帧重新解码。** 第一版整段只有一个完整帧，在 WebKit 里越放越慢，8 秒才放到 1.2 秒处。现在静止的画面只存一帧、显示得久一些，每 6 帧放一个完整帧，20 帧每秒：M4 上解码一帧约 30 毫秒，能用的有 50 毫秒，按正常速度播放。电脑满负荷时，每 10 帧一个完整帧、24 帧每秒的版本曾经卡住不动。改编码参数后，要在 WebKit 里再量一次。
- MP4 不行：GitHub 把它标成 `application/octet-stream`，Safari 不会在 `<img>` 里显示；在网页上手动上传的视频不会自动播放，也不能由脚本更新。
