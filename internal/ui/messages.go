package ui

import (
	"errors"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/skeletalknight/caio/internal/model"
)

// errEmpty means that there is nothing to continue, copy or show.
var errEmpty = errors.New("the conversation has no messages yet")

func (m *sidebar) say(text string) tea.Cmd { return m.notify(model.Line(text, 400), false) }

func (m *sidebar) fail(err error) tea.Cmd { return m.notify(model.Line(translate(err), 400), true) }

func (m *sidebar) notify(text string, bad bool) tea.Cmd {
	m.notice, m.bad, m.offer = text, bad, nil
	m.noticeN++
	n := m.noticeN
	// Long enough to read it.
	stay := 3*time.Second + time.Duration(width(text))*50*time.Millisecond
	if bad {
		stay += 3 * time.Second
	}
	if m.win.hidden {
		m.window.message(text, stay)
	}
	return tea.Tick(stay, func(time.Time) tea.Msg { return noticeMsg(n) })
}

func (m *sidebar) do(busy, done string, f func() error) tea.Cmd {
	m.busy = busy
	return func() tea.Msg { return doneMsg{text: done, err: f()} }
}

// translate shows the errors a user can run into in the language of the interface.
func translate(err error) string {
	text := err.Error()
	if dir, ok := strings.CutPrefix(text, "directory "); ok && !english {
		text = "目录 " + dir
	}
	for _, p := range [][2]string{
		{"the session is open in another terminal", "它正在另一个终端里运行"},
		{"the session is no longer running", "会话已经结束"},
		{"the conversation has no messages yet", "会话还没有内容"},
		{"is not connected", "未连接"},
		{"does not exist", "不存在"},
		{"does not answer", "没有响应"},
		{"the connection was closed", "连接已断开"},
		{"tmux is not installed, or not in the PATH of commands run through ssh", "没有安装 tmux，或者它不在 SSH 命令的 PATH 里"},
		{"tmux is not installed", "没有安装 tmux"},
		{"did not run a command, its start-up files may start another program", "没有执行命令，可能是它的启动文件里启动了别的程序"},
		{"the login shell", "登录 shell"},
		{"tmux 3.3 or newer is required, this is", "需要 tmux 3.3 或更新的版本，这里是"},
		{"the upload was interrupted", "上传中断"},
		{"usage: ", "用法："},
		{"unknown CLI", "未知的 CLI"},
		{"unknown command", "未知命令"},
		{", see caio help", "，见 caio help"},
		{"is not in the list", "不在列表里"},
		{"this machine only lets you watch", "这台机器只允许查看"},
		{"is not an SSH destination", "不是 SSH 目标"},
		{"the view is not attached", "右侧窗口尚未就绪，请再试一次"},
		{"this conversation is gone", "这个会话已经不在了"},
		{"too many terminals are open", "同时打开的终端太多"},
		{"this computer is in no local network", "这台电脑没有连接局域网"},
		{"the url must look like https://name or https://name:port", "地址要写成 https://域名 或 https://域名:端口"},
		{"the page must look like https://name or https://name/directory", "网页地址要写成 https://域名 或 https://域名/目录"},
		{"--page is for a phone that comes through a server, name it: caio phone <ssh destination> --page https://...", "--page 只用于经服务器连接的手机，要写明服务器：caio phone <SSH 名称> --page https://…"},
		{" does not lead to this computer", " 没有通到这台电脑"},
		{"is no name for a machine", "不能用作机器名"},
		{"the page for phones does not start", "手机网页没有启动"},
		{"address already in use", "端口已被别的程序占用"},
		{"cannot download ", "无法下载 "},
		{"the file is not the expected one", "下载到的不是预期的内容"},
		{"whisper.cpp is not installed, run caio speech", "没有安装 whisper.cpp，请运行 caio speech"},
		{"the model ", "模型 "},
		{" is missing, run caio speech", " 不见了，请运行 caio speech"},
		{"this recording needs ffmpeg, which is not installed", "读取这段录音需要 ffmpeg，但没有安装"},
		{"the recording cannot be read: ", "录音无法读取："},
		{"whisper.cpp has failed: ", "whisper.cpp 出错："},
		{"the official build of whisper.cpp does not run on this system: ", "官方的 whisper.cpp 在这个系统上运行不了："},
		{"the sample was not recognised, the result is ", "试着识别没有成功，结果是 "},
	} {
		if !english {
			text = strings.ReplaceAll(text, p[0], p[1])
		}
	}
	return text
}
