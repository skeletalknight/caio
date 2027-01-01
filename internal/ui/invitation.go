package ui

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"charm.land/lipgloss/v2"
	"rsc.io/qr"

	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/web"
)

// ShowInvitation prints the code that pairs a phone. shared tells that the server it comes through can use the sessions anyway.
func ShowInvitation(i web.Invitation, shared bool) {
	if i.URL == "" {
		_, port, _ := strings.Cut(i.Listen, ":")
		fmt.Println(tr("还没有设置手机能打开的地址，因此先在这台电脑的浏览器里试用：", "There is no address yet that a phone can open, so try it in a browser on this computer first:"))
		fmt.Println()
		fmt.Println("  " + i.Link("http://localhost:"+port))
		fmt.Println()
		fmt.Println(tr("链接 10 分钟内有效，只能用一次。手机怎么连接，见使用手册的“手机”一节。", "The link works once, within 10 minutes. The guide tells how phones can connect."))
		return
	}
	link := i.Link(i.URL)
	code, err := qr.Encode(link, qr.L)
	if err == nil {
		fmt.Println()
		// Two dots share one character. Phones read dark dots on a light ground most reliably, whatever the colours of the
		// terminal are.
		st := lipgloss.NewStyle().Foreground(lipgloss.Color("#000000")).Background(lipgloss.Color("#ffffff"))
		for y := -2; y < code.Size+2; y += 2 {
			line := ""
			for x := -2; x < code.Size+2; x++ {
				line += map[[2]bool]string{{false, false}: " ", {true, false}: "▀", {false, true}: "▄", {true, true}: "█"}[[2]bool{code.Black(x, y), code.Black(x, y+1)}]
			}
			lipgloss.Println("  " + st.Render(line))
		}
		fmt.Println()
	}
	fmt.Println("  " + link)
	fmt.Println()
	if strings.HasPrefix(i.URL, "https://"+i.Listen) && i.Listen != "" { // see web.LAN
		fmt.Println(tr("这是局域网试用：手机要和这台电脑在同一个 Wi-Fi 里。证书是自己签的，Safari 会警告，点“显示详细信息”再点“访问此网站”。试用时收不到通知。", "This is for a try in the local network: the phone has to be in the same Wi-Fi. The certificate is home-made, so Safari warns; tap “Show Details” and “visit this website”. Notifications do not work this way."))
		fmt.Println(tr("10 分钟内有效，只能用一次。试完后运行 caio phone --off 关闭。", "It works once, within 10 minutes. Turn it off afterwards with caio phone --off."))
		return
	}
	if i.Through == "" {
		fmt.Println(tr("用 iPhone 的相机扫描，在 Safari 里打开，然后用分享按钮“添加到主屏幕”。10 分钟内有效，只能用一次。", "Scan it with the camera of the phone and open it in Safari. Then use the share button to add it to the home screen. It works once, within 10 minutes."))
		return
	}
	fmt.Println(tr("用手机相机扫描，照页面上的提示做。10 分钟内有效，只能用一次。", "Scan it with the camera of the phone and do what the page says. It works once, within 10 minutes."))
	fmt.Println(fmt.Sprintf(tr("手机和这台电脑之间全程加密，%s 只转发，看不到内容，也操作不了。", "Everything between the phone and this computer is sealed. %s only passes it on and can neither read nor use it."), i.Through))
	warn := func(text string) { lipgloss.Printf("\n%s %s\n", warning.Render("!"), text) }
	if shared {
		fmt.Println()
		SharedWithRelay(i.Through)
	}
	if i.Problem != "" {
		warn(fmt.Sprintf(tr("从 %s 还连不到这台电脑（%s）。让那边的网页服务器把它转发到 caio，并允许 WebSocket，写法见使用手册。", "%s does not lead to this computer yet (%s). Let the web server there pass it on to caio, with WebSockets; the guide shows how."), i.URL, translate(errors.New(i.Problem))))
	}
	if sameHost(i.Page, i.URL) {
		warn(tr("网页也由这台服务器提供，能控制它的人可以换掉网页。只用自己管理的服务器，或用 --page 换一个地方。", "The page comes from the same server, so whoever controls it could replace the page. Use a server you manage yourself, or another place with --page."))
	}
}

// SharedWithRelay warns that a server through which phones come can use the sessions by another way.
func SharedWithRelay(to string) {
	lipgloss.Printf("%s %s\n", warning.Render("!"), fmt.Sprintf(tr("这台电脑用 caio share 共享给了 %s，所以它仍然能操作这里的会话。手机不需要共享；不从那边使用这台电脑时，运行 caio share rm %[1]s。", "This computer is shared with %s, which therefore can use the sessions here. Phones do not need that. Unless you use this computer from there, run caio share rm %[1]s."), to))
}

func sameHost(a, b string) bool {
	x, err := url.Parse(a)
	y, err2 := url.Parse(b)
	return err == nil && err2 == nil && strings.EqualFold(x.Hostname(), y.Hostname())
}

// NoAddress says what is missing when nobody has told yet how phones reach a server.
func NoAddress(to, listen string) error {
	return fmt.Errorf(tr("还不知道手机怎么连到 %s。让那边的网页服务器把一个域名转发到 %s，再运行：caio phone %[1]s --url https://你的域名", "it is not known how phones reach %s. Let the web server there pass a name on to %s, then run: caio phone %[1]s --url https://your.name"), to, listen)
}

// PageOff says that phones can no longer use this machine.
func PageOff() string { return tr("手机网页已关闭。", "The page for phones is off.") }

// ShowDevices lists the phones that are paired with a machine.
func ShowDevices(list []web.Device, on string) {
	if len(list) == 0 {
		fmt.Println(tr("没有配对的设备。", "No device is paired."))
		return
	}
	for _, d := range list {
		face := tr("还没有设置解锁", "no unlocking yet")
		if d.Key != "" {
			face = tr("已设置解锁", "unlocking is set up")
		}
		fmt.Printf("  %s  %s  %s %s  %s %s  %s\n", d.ID, model.Line(d.Name, 40), tr("配对于", "paired"), d.Added.Local().Format("2006-01-02 15:04"), tr("最近使用", "last used"), d.Seen.Local().Format("2006-01-02 15:04"), face)
	}
	fmt.Println()
	fmt.Printf(tr("手机丢了，或者解锁不了：运行 caio phone %s--remove <编号>，它会立即失去权限。需要时再重新配对。\n", "If a phone is lost or cannot be unlocked: caio phone %s--remove <id> takes its access away at once. Pair it again if needed.\n"), strings.TrimLeft(on+" ", " "))
}
