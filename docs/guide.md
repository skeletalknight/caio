# 使用手册

## 会话列表

- 列表包含所有会话，不论由谁启动。**活跃**的在最上面：在工作、在等你、完成了还没看，或 12 小时内用过。其余仍在运行的归到**闲置**，快捷键切换时跳过。
- 历史按目录分组，最近用过的目录在前。按 `s` 改为按时间排列，按 `z` 折叠一组。
- 每个会话前面有一个标记：`!` 等你，`●` 完成了还没看，转动的点是工作中，`○` 空闲，`x` 出错。
- 在家目录和 `~/scratch` 里的会话归到**临时**。随口问个问题，新建会话时选“临时”就行，里面的会话同样保存。
- 在其他终端里运行的会话只显示状态，不能重复打开，因为两个进程同时写一个会话可能丢内容。按 `f` 分叉出一个副本。

| 按键 | 作用 |
| --- | --- |
| 空格 | 看一眼：运行中的会话直接显示，历史会话显示对话内容，不启动 CLI。之后上下移动会跟着换 |
| `Tab` | 只看一种 CLI；搜索时是逐个预览结果 |
| `r` | 改名。留空恢复原来的标题 |
| `f` | 分叉出一个副本 |
| `t` | 交接：把要求、最后的回复和改动过的文件整理成文档，交给另一个 CLI 继续 |
| `x`、`u` | 关闭会话；重新打开刚关闭的 |
| `R` | 恢复因崩溃或重启而中断的会话 |
| `o` | 用编辑器打开目录 |
| `q` | 关闭窗口，会话继续运行 |

## 随手终端

`⌥C` 在会话下方打开一个普通的 shell，目录与会话相同，会话在哪台机器上，它就在哪台机器上。里面的内容不进入对话。

停在命令提示符时按 `Esc` 收起它，里面的命令继续运行。有程序在运行时，`Esc` 交给那个程序。用 vi 方式编辑命令行的人可以在设置里加 `"keep_escape": true`，`Esc` 就始终留给 shell。

切换会话时，终端跟着换成那个目录里打开过的，没打开过就隐藏，切回来再出现。关闭会话时它一起收起。需要时按 `⌥C` 再打开，内容都还在。

同一个目录共用一个终端。没有命令在运行、并且 12 小时没用过的会自动关闭。

## 设置

设置文件是 `~/.config/caio/config.json`，所有字段都可省略。

```json
{
  "machines": ["my-server"],
  "language": "zh",
  "theme": "dark",
  "width": 36,
  "keys": {"next": "M-Down"},
  "args": {"codex": ["-s", "read-only"]},
  "commands": {"agy": "agy-work"},
  "editor": "code",
  "scratch": "~/scratch"
}
```

| 字段 | 作用 | 默认值 |
| --- | --- | --- |
| `machines` | 加入列表的服务器，一般由 `caio machine add` 写入 | 无 |
| `language` | `zh` 或 `en` | 跟随系统 |
| `theme` | `dark` 或 `light` | 跟随终端背景 |
| `width` | 列表的宽度，也可以直接拖动分隔线 | 36 |
| `keys` | 改快捷键，用 tmux 的写法。可用的名称：`next`、`previous`、`focus`、`collapse`、`waiting`、`new`、`search`、`console`、`files` | 见 README。你指定的键优先于 caio 自己的 |
| `args` | 启动某个 CLI 时附加的参数，对所有机器生效。某台机器自己写了同一个 CLI 时，以那台机器的为准 | 无 |
| `commands` | 用别的命令启动某个 CLI | CLI 的名称 |
| `editor` | 按 `o` 时使用的编辑器 | `code` |
| `scratch` | 临时会话的目录，用到时才创建 | `~/scratch` |
| `keep_escape` | 随手终端里的 `Esc` 始终留给 shell | `false` |
| `shell` | 启动 CLI 用的 shell。只有登录 shell 改不了、又在启动文件里跳到别的 shell 时才需要 | 登录 shell |
| `name` | 这台机器在别处显示的名称 | 主机名 |
| `speech` | 识别语音的命令，一般由 `caio speech` 写入，见[语音输入](#语音输入) | 无 |
| `show_files` | 设为 `false` 时，不给 agent 在手机上展示文件的工具，见[看 AI 做的图片和文件](#看-ai-做的图片和文件) | `true` |
| `share`、`web` | 由 `caio share` 和 `caio phone` 写入 | 无 |

`commands`、`shell`、`scratch`、`speech` 和 `show_files` 只对所在的机器生效，要写在那台机器的设置文件里。

## 多台机器

```sh
caio machine add my-server
```

服务器只需要能用 SSH 登录，并装有 tmux 3.3 或更新版本。caio 第一次连接时上传一个程序文件到 `~/.cache/caio/bin`，不监听端口，不需要管理员权限。断线后自动重连，并回到断开前的会话。

服务器上的 tmux 太旧又没有管理员权限时，把新版放到 `~/.local/bin/tmux`，caio 会找到它。

### 没有公网地址的机器

```sh
caio share add my-server            # 加 --watch 则对方只能查看
caio share                          # 查看状态
caio share rm my-server
```

这台机器主动连到 `my-server` 并保持连接。能使用 `my-server` 的电脑和手机，就能使用它，以及它能到达的其他机器。`--watch` 由被共享的机器自己执行，中间的机器无法取消，但查看包括全部历史对话。

## Windows

caio 在 WSL 2 里运行，目前是实验性的。在 PowerShell 里运行 `wsl --install`，之后都在装好的 Ubuntu 里操作：安装 tmux、CLI 和 caio，再运行 `caio`。CLI 要装在 Ubuntu 里，caio 看不到直接装在 Windows 上的那份的会话。

- 关掉窗口后，会话继续运行：只要有从窗口里打开的会话，WSL 就不会停。全部结束后，WSL 几秒内就会自己停下。
- Windows 重启后，WSL 不会自己启动，所以 `caio phone --autostart` 在这里靠不住，要先打开一次 caio，手机才连得上。配对时也就不问这个问题。

## 手机

### 先在 Wi-Fi 里试

```sh
caio phone --lan      # 试完用 caio phone --off 关闭
```

证书是自己签的，Safari 会警告，点“显示详细信息”再点“访问此网站”。这种方式收不到通知。

### 正式使用

手机经一台服务器连到你的电脑。**从手机到电脑全程加密，服务器只转发，看不到内容，也操作不了。**

1. 准备一台手机能访问的服务器，和一个指向它的域名。
2. 让服务器上的网页服务器提供 https，并转发到本机的 7433 端口。用 Caddy 只要一行：

   ```text
   caio.example.com {
       reverse_proxy 127.0.0.1:7433
   }
   ```

   用 nginx 时，要允许 WebSocket：

   ```nginx
   location / {
       proxy_pass http://127.0.0.1:7433;
       proxy_http_version 1.1;
       proxy_set_header Upgrade $http_upgrade;
       proxy_set_header Connection "upgrade";
       proxy_set_header Host $host;
       proxy_read_timeout 1h;
   }
   ```

3. 在电脑上运行（`my-server` 是 `~/.ssh/config` 里的名称，地址只用写一次）：

   ```sh
   caio phone my-server --url https://caio.example.com
   ```

   caio 会自己装到服务器上，并检查能不能从外面连到这台电脑。

4. 用手机相机扫描二维码。iPhone 上按提示“添加到主屏幕”，10 分钟内从主屏幕打开，它会自动配对。这样占满整个屏幕，也能接收通知。

iPhone 的 Safari 和主屏幕应用各存各的数据，要分别登录，可以同时使用。先在 Safari 里配对过也没关系：用同一个链接添加到主屏幕，打开后用面容 ID 确认一次就行，不用再扫码。它们在设备列表里是两条，移除其中一条，另一条也一起移除。
5. 第一次打开时设置 Face ID、指纹或锁屏密码。

电脑要开着并能上网。第一次配对时，caio 会问两件事，默认都不打开，以后随时能改：

| 命令 | 作用 |
| --- | --- |
| `caio phone --autostart on` | 电脑重启后自动连接，不用先打开 caio。Mac 上要等你登录以后；Linux 上用 cron，启动后就连接 |
| `caio phone --awake on` | 接通电源时，Mac 不因为闲置而睡眠。屏幕照常关闭，用电池时照常睡眠。睡眠后手机连不上 |

后面写 `off` 就是关闭。它们对 `caio share` 同样有效。电脑能到的其他机器（`caio machine add` 加入的，或共享给它的）也会出现在手机上，不需要 `caio share`。

页面 10 分钟没有操作就重新锁上，用 `caio phone --lock 30m` 改时间。手机丢了，运行 `caio phone --devices` 查看编号，再用 `--remove <编号>` 移除，立即生效。`caio phone --off` 关闭。

在页面的“设置”里可以选浅色、深色或跟随系统，只影响这台手机。更新电脑上的 caio 后，手机页面会自动换成新版，不用重新添加到主屏幕；有内容还没发完时，等它处理好再换。想马上确认，就在列表顶部往下拉，或点“设置”里的“检查更新”。

#### 网页从哪里来

手机先打开一个很小的公开网页，由这个项目的 GitHub Pages 提供，它只负责配对和加密。真正的界面由你的电脑经加密的连接发过来。这个小网页不能放在那台服务器上，否则能控制服务器的人可以换掉它。它保存在手机里，之后打不开 GitHub 也能用。

想放在别处，用 `caio page <目录>` 生成这些文件，放到任何提供 https 的地方，再加上 `--page https://…` 运行一次 `caio phone my-server`。换了地址，手机要重新配对。服务器完全由你自己管理时，也可以直接用它的地址，它自带这些文件。

#### 会话就在那台服务器上

想用手机操作服务器自己的会话，就登录服务器，在那里运行 `caio phone --url https://caio.example.com`，网页由它自己提供。这时 https 在服务器上结束，本来就没有需要对它保密的内容。别的电脑用 `caio share` 共享过去的会话也会出现，但能控制那台服务器的人能操作它们。

### 看 AI 做的图片和文件

AI 在对话里提到的图片、PDF 和文档，在手机上可以直接点开。图片和 PDF 会显示在回答下面；图片可以用两指放大，或点两下。右上角的分享按钮可以保存，或用其他应用打开。会话右上角菜单里的“文件”列出这个会话写过和提到过的全部文件。

- 支持图片、PDF、Markdown、文本和表格（CSV）。网页、SVG、Office 文档、压缩包和音视频不在页面里显示，点开后用其他应用打开。源代码不列出。
- 单个文件不超过 50 MB。手机看到的是文件现在的样子；移动或删除以后就打不开了。
- 手机只能打开这个会话写过或提到过的文件，不能浏览电脑。用 `--watch` 共享的机器不提供文件。
- 文件不在服务器上保存，也不留在手机里，除非你自己保存。

caio 启动 Claude 和 Codex 的会话时，会给它们一个工具 `show_file`，做好图片或 PDF 后会主动展示给你。它只加给这个会话，不改 CLI 的设置；只有设置了手机或共享的机器才会加。不想要它，就在那台机器的设置里写 `"show_files": false`。agy 总是在回答里写出文件链接，所以不需要这个工具。

### 发送图片和文件

输入框左侧的回形针可以选照片、拍照或选文件，单个不超过 50 MB。选好后可以离开页面，上传会继续；红框表示没有传成，点一下重试。它们直接传到会话所在的机器，存在 `~/.local/state/caio/uploads`，30 天后清理。图片会像在电脑上粘贴一样交给 CLI，其他文件以路径的形式写进消息。

### 语音输入

什么都不用设置：点输入框，用手机键盘上的麦克风说话。iPhone 上要先在“设置 → 通用 → 键盘”里打开“启用听写”。

想要识别得更准，特别是中英混说和专有名词，就让自己的电脑来识别。在电脑上运行：

```sh
caio speech
```

它先说明要安装什么，你同意后才开始：

| | Mac（Apple 芯片） | Linux、Intel Mac |
| --- | --- | --- |
| [whisper.cpp](https://github.com/ggml-org/whisper.cpp) | 用 Homebrew 安装 | Linux 下载官方版本；Intel Mac 用 Homebrew 从源码安装，时间较长 |
| 模型 | `turbo`，574 MB | `small`，190 MB |
| 读取录音 | 系统自带；安卓手机的录音可能需要 ffmpeg | 需要 ffmpeg |

完成后，手机网页的输入框旁会出现麦克风。说完后文字先填进输入框，由你确认再发。录音由电脑识别，不交给别的服务，识别后立即删除。caio 会自动判断你说的是哪种语言，并把会话标题作为提示，帮助识别专有名词。

- `caio speech 录音.m4a` 识别一个文件，用来试效果。
- `caio speech --model small` 换成小模型，更快，但没有那么准。`--model` 后面也可以写自己的 ggml 模型文件。
- `caio speech --off` 关闭，并删除下载的模型。
- 下载中断后再运行一次，会接着下载。需要代理时设置 `HTTPS_PROXY`；`HF_ENDPOINT` 可以指定模型的镜像。下载的文件都会核对校验和。
- 服务器也能识别：登录上去，运行 `~/.cache/caio/bin/caio speech`。没有显卡时速度取决于处理器，装好后会显示识别一句话要多久；老旧的双核服务器要几十秒，不适合。有几台机器都能识别时，优先用会话所在的那台。

#### 使用别的识别工具

在能识别的那台机器的设置里写上自己的命令：

```json
{"speech": "~/bin/transcribe"}
```

caio 把录音文件的路径作为最后一个参数传给它，读取它输出的文字。录音是手机的原始格式（m4a 或 webm），多数工具要先用 ffmpeg 转换。临时文件写到 `$TMPDIR`，会和录音一起删除。另外有两个环境变量：`CAIO_HINT` 是会话的标题，可以作为提示词；`CAIO_LANG` 是手机的语言，例如 `zh-CN`。

## 排错

先运行 `caio doctor`。

| 现象 | 处理 |
| --- | --- |
| `⌥` 加字母没有反应 | 终端没有把 Option 当作 Meta 键，`caio doctor` 会说明怎么设置。设置之前可以用 `Ctrl+\` 代替 `⌥L`，用 `Ctrl+↑/↓` 代替 `⌥↑/↓` |
| 列表显示某台机器未连接 | 先确认 `ssh <名称>` 能直接登录，不需要输入密码 |
| 状态显示不准，或手机认不出问题 | 多半是 CLI 更新后画面变了。`caio doctor` 会列出验证过的版本 |
| 颜色看不清 | 在设置里写明 `"theme": "light"` 或 `"dark"` |

## 数据和卸载

| 位置 | 内容 |
| --- | --- |
| `~/.config/caio` | 设置 |
| `~/.local/state/caio` | 会话的名字、手机配对、操作记录、上传的文件、交接文档 |
| `~/.cache/caio` | 可以重建的索引，语音识别的模型；在服务器上还有上传的程序 |

对话本身由各家 CLI 保存，caio 不另存副本，卸载后也不受影响。

```sh
caio phone --autostart off             # 设置过启动后自动连接时
caio phone --off                       # 用过手机时
caio share rm my-server                # 用过共享时
caio speech --off                      # 用过语音识别时；Homebrew 安装的 whisper.cpp 用 brew uninstall whisper-cpp 卸载
tmux -L caio kill-server               # 结束所有由 caio 运行的会话
rm -rf ~/.local/bin/caio ~/.local/lib/caio ~/.config/caio ~/.local/state/caio ~/.cache/caio
```

加入过的服务器上，再删除 `~/.cache/caio` 和 `~/.local/state/caio`。
