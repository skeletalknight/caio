package ui

// Usage is the text of "caio help".
func Usage() string {
	return tr(`caio（CLI Agents in One）：一个入口，管理多台机器上的 Claude Code、Codex 和 agy 会话

  caio                      打开窗口：左侧是会话列表，右侧是原生界面
  caio <目录>               打开窗口，准备在这个目录新建会话，例如 caio .
  caio ls [关键词] [--json]  列出本机会话
  caio new <工具> [目录]     在后台新建会话
  caio machine              列出已添加的机器
  caio machine add <名称>    添加一台机器（~/.ssh/config 里的别名）
  caio machine rm <名称>     移除一台机器
  caio share add <名称>      把本机和它的机器共享到一台服务器，加 --watch 则那边只能查看
  caio share [rm <名称>]     查看或停止共享
  caio phone <名称>          配对手机，经一台服务器连到这台电脑，全程加密（第一次加 --url https://服务器的域名）
  caio phone --lan          在同一个 Wi-Fi 里试用；caio phone --off 关闭
  caio phone --devices      列出配对的手机，--remove <编号> 移除，--lock 30m 设置多久不用就锁定
  caio phone --autostart on 电脑启动后自动连接；--awake on 接通电源时不因闲置而睡眠
  caio speech               让这台电脑识别手机上说的话；caio speech --off 关闭
  caio speech <录音>         识别一个录音文件
  caio doctor               检查环境和终端设置
  caio version              显示版本

在窗口里按 ? 查看快捷键。关掉窗口后，会话继续运行。
`, `caio (CLI Agents in One): one entry point for Claude Code, Codex and agy sessions on several machines

  caio                      open the window: sessions on the left, the native interface on the right
  caio <dir>                open it to start a session in a directory, for example caio .
  caio ls [words] [--json]  list the sessions of this machine
  caio new <cli> [dir]      start a session in the background
  caio machine              list the added machines
  caio machine add <name>   add a machine, an alias from ~/.ssh/config
  caio machine rm <name>    remove a machine
  caio share add <name>     make this machine and the ones it knows usable from a server, with --watch only to look
  caio share [rm <name>]    show or end sharing
  caio phone <name>         pair a phone that reaches this computer through a server, sealed (at first with --url https://its.name)
  caio phone --lan          try it in the same Wi-Fi; caio phone --off ends it
  caio phone --devices      list the paired phones; --remove <id> removes one, --lock 30m sets when they lock
  caio phone --autostart on connect by itself after the computer has started; --awake on keeps it from falling asleep
  caio speech               recognise on this computer what is said to a phone; caio speech --off ends that
  caio speech <recording>   print what is said in a recording
  caio doctor               check the environment and the terminal
  caio version              print the version

Press ? in the window for shortcuts. Sessions keep running after the window is closed.
`)
}
