<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/logo-dark.svg">
    <img src="docs/images/logo-light.svg" width="290" alt="caio">
  </picture>
</p>

<h3 align="center">CLI Agents in One</h3>

<p align="center">
  Claude Code、Codex、Antigravity CLI，所有会话、所有机器，都在一个终端窗口里。<br>
  离开电脑，就用手机接着管。
</p>

<p align="center">
  <a href="#安装">安装</a> ·
  <a href="#功能">功能</a> ·
  <a href="#在手机上使用">手机</a> ·
  <a href="#快捷键">快捷键</a> ·
  <a href="docs/guide.md">使用手册</a> ·
  <a href="README.md">English</a>
</p>

<p align="center">
  <a href="https://github.com/skeletalknight/caio/actions/workflows/ci.yml"><img src="https://github.com/skeletalknight/caio/actions/workflows/ci.yml/badge.svg" alt="测试"></a>
  <img src="https://img.shields.io/badge/macOS%20%7C%20Linux-333" alt="支持 macOS 和 Linux">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-333" alt="许可证 Apache-2.0"></a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-reduced-motion: reduce)" srcset="docs/images/zh/hero.jpg">
    <source type="image/avif" srcset="docs/images/zh/hero.avif">
    <img src="docs/images/zh/hero.jpg" alt="在一个列表里切换 Claude Code、Codex 和 agy 的会话，批准一条命令，按聊过的词找到旧会话，把额度用完的会话交给 Codex，最后在手机上批准并查看图表">
  </picture>
  <br><sub>caio 是真的在运行；会话是编的，三家 CLI 由脚本照着真实的样子扮演。</sub>
</p>

## 解决什么问题

这几家 CLI 单独用都很好。难的是同时用几家、开很多会话，还不止一台机器。

| | 只用官方 CLI | 用 caio |
| --- | --- | --- |
| **找旧会话** | 每家、每台机器各有各的列表，`claude --resume` 先只列当前目录 | 都在一个列表里，还能搜全部对话内容 |
| **接着聊** | 别的项目的会话，要先 `cd` 过去 | 回车。目录自动对好 |
| **切换** | 换标签页，或者退出再开另一家 | `⌥↑` `⌥↓` |
| **谁在等我** | 一个个标签页翻 | 列表里标着 `!`，`⌥W` 直达 |
| **额度用完** | 换一家，从头再讲一遍 | 按 `t` 交接，要求、改过的文件和最后的回复都带过去 |
| **关终端、断 SSH** | 正在跑的会话就停了 | 在后台继续 |
| **离开电脑** | 每家一套远程控制 | 一个手机网页管全部，端到端加密，走你自己的服务器 |

caio 不取代这些 CLI，只是运行它们：右侧就是官方界面本身。它不读取登录凭据，不修改 CLI 的配置，也没有自己的服务器来接收你的会话内容。

## 功能

### 记得一个词，就能找到

`⌥/` 搜的是全部对话内容，三家、所有目录、所有机器一起搜。`Tab` 先看一眼，不用启动 CLI；回车就接着聊。

<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="docs/images/zh/find.jpg">
  <source type="image/avif" srcset="docs/images/zh/find.avif">
  <img src="docs/images/zh/find.jpg" alt="搜索“浮点”，找到三家 CLI 的三个会话，逐个预览，然后接着聊其中一个">
</picture>

### 一个键切换，也知道谁在等你

`⌥↑` `⌥↓` 在活跃的会话之间切换，`⌥W` 直达等你答复的那个，`⌥H` 收起列表。斜杠命令、`!` 命令和 CLI 自己的快捷键照常可用。

<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="docs/images/zh/switch.jpg">
  <source type="image/avif" srcset="docs/images/zh/switch.avif">
  <img src="docs/images/zh/switch.jpg" alt="收起列表后切换会话，左上角的小窗显示有哪些；底部提示有一个在等你，一个键过去批准">
</picture>

### 额度用完，换一家接着做

按 `t` 把会话交给另一家。你的要求、改过的文件和最后的回复会整理成一份文档，交接的话已经填在输入框里，由你决定发不发。

<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="docs/images/zh/takeover.jpg">
  <source type="image/avif" srcset="docs/images/zh/takeover.avif">
  <img src="docs/images/zh/takeover.jpg" alt="Codex 的额度用完，把会话交给 Claude Code，它读完交接文档后把剩下的做完">
</picture>

### 服务器也在同一个列表里

`caio machine add` 加入 `~/.ssh/config` 里的服务器，那边只要有 tmux。会话在后台运行，关掉窗口、断开连接都不会停；服务器上的任务，合上电脑也照跑。

<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="docs/images/zh/machines.jpg">
  <source type="image/avif" srcset="docs/images/zh/machines.avif">
  <img src="docs/images/zh/machines.jpg" alt="加入一台服务器，打开它上面的训练会话，关掉窗口，三小时后回来时已经训练完">
</picture>

### 离开电脑，用手机接着管

有会话等你时，手机会提醒。批准、回复、说话输入、发图片都可以，AI 做的图表、PDF 和文档直接打开。从手机到电脑全程加密，中间的服务器看不到内容。

<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="docs/images/zh/phone.jpg">
  <source type="image/avif" srcset="docs/images/zh/phone.avif">
  <img src="docs/images/zh/phone.jpg" alt="手机收到提醒，批准一条命令，打开 agy 画的图表，再回复一句">
</picture>

### 还有这些

- **随手终端**：`⌥C` 在会话下方开一个普通的 shell，目录和机器都与会话相同，`Esc` 收起。
- **随口一问**：新建会话时选“临时”，不用想该去哪个目录。
- **分叉、改名、找回**：`f` 分叉出一个副本，`r` 改名，误关了按 `u`，重启后按 `R` 恢复中断的会话。
- **打开目录**：`⌥E` 在访达或文件管理器里打开，`o` 用编辑器打开。
- **顺手**：鼠标都能用，选中即复制，深色和浅色终端都合适，中文和英文界面。

## 安装

```sh
curl -fsSL https://raw.githubusercontent.com/skeletalknight/caio/main/install.sh | sh
```

需要 macOS 或 Linux、tmux 3.3 或更新版本（`brew install tmux`、`sudo apt install tmux`），以及三家 CLI 中的至少一个。默认装到 `~/.local`，再运行一次就是更新。

Windows 上可以在 WSL 2 里使用，目前是实验性的：在 PowerShell 里运行 `wsl --install`，再到装好的 Ubuntu 里安装 tmux、CLI 和 caio。

```sh
caio                   # 打开窗口
caio .                 # 打开窗口，准备在当前目录新建会话
caio machine add gpu   # 加入一台服务器
caio doctor            # 检查环境
```

## 在手机上使用

先在自己的 Wi-Fi 里试，扫描二维码就行：

```sh
caio phone --lan
```

要在任何地方使用，需要一台手机能访问的服务器和一个域名。你的电脑会主动连过去，所以不需要公网地址，也不开放端口：

```sh
caio phone my-server --url https://caio.example.com
```

把网页添加到主屏幕，用 Face ID 解锁。服务器上的网页服务器要允许 WebSocket，用 Caddy 只要一行 `reverse_proxy 127.0.0.1:7433`。说话输入默认用手机键盘上的麦克风，也可以运行 `caio speech`，由自己的电脑识别。

加密用的是公开的 [Noise](https://noiseprotocol.org/) 协议（IK、P-256、AES-256-GCM），网页也不由那台服务器提供。防得住什么、防不住什么，见[安全说明](SECURITY.md)。

## 快捷键

只有一条规则：**按住 `⌥`（Linux 上是 `Alt`）是对 caio 说话，不按就是给 CLI。** 焦点在列表时不用按 `⌥`。

| 随处可用 | 在列表里 | 作用 |
| --- | --- | --- |
| `⌥↑` `⌥↓` | `↑` `↓` | 上一个、下一个活跃的会话；在列表里是移动选择 |
| `⌥1`–`⌥9` | `1`–`9` | 第几个活跃的会话，编号写在列表里 |
| `⌥L` | `l` | 在列表和会话之间切换（List） |
| `⌥H` | `h` | 收起、展开列表（Hide） |
| `⌥W` | `w` | 下一个在等你的会话（Waiting） |
| `⌥/` | `/` | 搜索 |
| `⌥N` | `n` | 新建会话（New） |
| `⌥C` | `c` | 随手终端（Console） |
| `⌥E` | `e` | 在文件管理器里打开目录（Explorer） |

在列表里按 `?` 查看全部按键。macOS 的终端要把 Option 当作 Meta 键，`⌥` 加字母才有效，`caio doctor` 会说明你的终端怎么设置。

## 使用前要知道的

- 这是早期版本。caio 从各家 CLI 的记录和画面判断会话的状态，CLI 更新后可能不准；`caio doctor` 会说明最近验证过的版本。
- 它不为并行任务创建 git worktree。
- Windows 上只能通过 WSL 2 使用。自动测试全部通过，但还没有人在日常的 Windows 电脑上用过。

发现问题或有想法，欢迎提 [issue](https://github.com/skeletalknight/caio/issues)。怎么构建和测试，见[参与开发](CONTRIBUTING.md)；改了什么，见[更新记录](CHANGELOG.md)。

## 许可证

[Apache-2.0](LICENSE)，© 2026 skeletalknight。Claude Code、Codex 和 Antigravity 是各自公司的产品，caio 与它们没有关联。
