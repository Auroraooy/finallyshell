package app

import (
	"slices"
	"strings"

	"finallyshell/internal/config"
	"finallyshell/locales"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
)

// The presets of the Commands tab: groups of commands a router's shell has,
// and the commands around them, to add to the quick commands with a click.
// They come from the OpenWrt and BusyBox documentation (the UCI system, the
// ubus bus, iwinfo, opkg/apk, fw4, logread) and the commands every Unix
// shell has; nothing here reboots, upgrades or erases anything.
//
// A preset's commands have no name of their own: a button says the command
// it sends, and its note, what the command does, is the line above it in
// the button's tooltip (quickcmds.go). The notes are written in the app's
// language when a preset is added, and kept with the command, where the
// command editor changes them. The groups' names are translated too, and a
// group is matched by its name in quickcommands.json, so a preset added
// twice is not added again.

// quickPresetCmd is a command of a preset, with what it does said in the
// app's language.
type quickPresetCmd struct {
	text string
	zh   string // the note in Chinese
	en   string // the note in English
}

// note is what the command does, in the language the app shows.
func (c quickPresetCmd) note() string {
	if strings.HasPrefix(strings.ToLower(i18n.Locale()), "zh") {
		return c.zh
	}
	return c.en
}

// quickPreset is a group of built-in commands.
type quickPreset struct {
	id   string
	name func() string
	cmds []quickPresetCmd
}

// quickPresets are the built-in groups, in the order the Presets menu
// lists them.
var quickPresets = []quickPreset{
	{"router-system", locales.QuickPresetRouterSystem, []quickPresetCmd{
		{"cat /etc/openwrt_release", "固件版本、目标平台和修订号", "Firmware release, target and revision"},
		{"ubus call system board", "硬件型号、SoC、内存和固件（JSON）", "Board model, SoC, memory and firmware (JSON)"},
		{"uname -a", "内核版本与架构", "Kernel version and architecture"},
		{"free -m", "内存和交换分区用量（MB）", "Memory and swap in MB"},
		{"df -h", "各分区容量与剩余空间", "Size and free space of each mount"},
		{"uptime", "运行时长、登录数和平均负载", "Uptime, logins and load average"},
		{"cat /proc/loadavg", "1/5/15 分钟平均负载和运行队列", "1/5/15-minute load and the run queue"},
		{`grep -E "^(MemTotal|MemFree|MemAvailable|Buffers|Cached)" /proc/meminfo`, "内存总量、可用量、缓存等关键项", "Total, free, available, buffers and cached memory"},
		{"dmesg | tail -n 50", "最近 50 条内核日志", "The last 50 kernel messages"},
		{"ps w", "全部进程（BusyBox 写法）", "Every process, BusyBox style"},
	}},
	{"router-network", locales.QuickPresetRouterNetwork, []quickPresetCmd{
		{"ip -4 addr show", "各接口的 IPv4 地址和状态", "IPv4 addresses and state per interface"},
		{"ip route show", "路由表和默认网关", "Routing table and default gateway"},
		{"ip neigh", "ARP/邻居表，局域网里在线的设备", "ARP/neighbour table: LAN hosts seen"},
		{"cat /etc/resolv.conf", "当前使用的 DNS 服务器", "The DNS servers in use"},
		{"ubus call network.interface dump", "所有接口的地址、网关和 DNS（JSON）", "Addresses, gateways and DNS of every interface (JSON)"},
		{"ubus call network.interface.wan status", "WAN 口地址、网关、在线时长", "WAN address, gateway and uptime"},
		{"cat /etc/config/network", "网络 UCI 配置文件原文", "The network UCI configuration as text"},
		{"netstat -lntp", "正在监听的 TCP 端口和进程", "Listening TCP ports and their processes"},
		{"ping -c 4 223.5.5.5", "测外网连通性和延迟", "Check internet reachability and latency"},
		{"nslookup openwrt.org", "用当前 DNS 解析一个域名", "Resolve a name with the current DNS"},
	}},
	{"router-wireless", locales.QuickPresetRouterWireless, []quickPresetCmd{
		{"iwinfo", "无线接口列表和简要状态", "Wireless interfaces and their state"},
		{"ubus call iwinfo devices", "无线设备名（JSON），给下面几条命令用", "Wireless device names (JSON), for the calls below"},
		{"iw dev", "无线接口和它所属的 phy", "Wireless interfaces and their phys"},
		{"wifi status", "各射频和 SSID 的详细状态", "Detailed radio and SSID status"},
		{"ubus call network.wireless status", "无线网络和客户端（JSON）", "Wireless networks and clients (JSON)"},
		{"cat /etc/config/wireless", "无线配置：SSID、信道、加密", "Wireless configuration: SSID, channel, encryption"},
		{"logread | grep -i hostapd | tail -n 30", "最近的 hostapd 日志，看客户端上下线", "Recent hostapd log: clients joining and leaving"},
	}},
	{"router-service", locales.QuickPresetRouterService, []quickPresetCmd{
		{"uci show", "全部 UCI 配置", "The whole UCI configuration"},
		{"uci show network", "网络配置", "The network configuration"},
		{"uci show dhcp", "DHCP/DNS（dnsmasq）配置", "DHCP and DNS (dnsmasq) configuration"},
		{"uci show firewall", "防火墙区域和规则配置", "Firewall zones and rules"},
		{"uci changes", "改了还没 commit 的配置", "Changes not committed yet"},
		{"ls /etc/init.d", "可用的服务脚本", "The available service scripts"},
		{"/etc/init.d/network restart", "重启网络，会短暂断网", "Restart networking; the link drops briefly"},
		{"/etc/init.d/dnsmasq restart", "重启 DNS/DHCP 服务", "Restart DNS and DHCP"},
		{"/etc/init.d/firewall restart", "重启防火墙", "Restart the firewall"},
		{"/etc/init.d/uhttpd restart", "重启 LuCI 网页服务", "Restart LuCI's web server"},
	}},
	{"router-package-opkg", locales.QuickPresetRouterPackageOpkg, []quickPresetCmd{
		{"opkg update", "刷新软件源索引", "Refresh the package lists"},
		{"opkg list-installed", "已安装的软件包", "The installed packages"},
		{"opkg list-upgradable", "可以升级的软件包", "Packages with updates"},
		{"opkg list-changed-conffiles", "被改过的配置文件", "Configuration files changed locally"},
		{"opkg install lrzsz", "装上 lrzsz，路由器就能用 rz/sz 传文件", "Install lrzsz, so rz/sz can transfer files here"},
		{"opkg remove lrzsz", "卸载 lrzsz", "Remove lrzsz"},
		{"opkg info lrzsz", "查看软件包信息", "Show package information"},
		{"opkg search lrzsz", "搜索软件包", "Search for a package"},
		{"cat /etc/opkg/distfeeds.conf", "软件源地址（OpenWrt 24.10 及更早）", "The package feed URLs (OpenWrt 24.10 and older)"},
	}},
	{"router-package-apk", locales.QuickPresetRouterPackageApk, []quickPresetCmd{
		{"apk update", "刷新软件源索引（OpenWrt 25.12 起）", "Refresh the package lists (OpenWrt 25.12 and later)"},
		{"apk list --installed", "已安装的软件包", "The installed packages"},
		{"apk list --upgradeable", "可以升级的软件包", "Packages with updates"},
		{"apk add lrzsz", "装上 lrzsz，路由器就能用 rz/sz 传文件", "Install lrzsz, so rz/sz can transfer files here"},
		{"apk del lrzsz", "卸载 lrzsz", "Remove lrzsz"},
		{"apk info lrzsz", "查看软件包信息", "Show package information"},
		{"apk info -L lrzsz", "列出软件包包含的文件", "List the files a package contains"},
		{"apk search lrzsz", "搜索软件包", "Search for a package"},
		{"cat /etc/apk/repositories.d/distfeeds.list", "软件源地址（OpenWrt apk）", "The package feed URLs (OpenWrt apk)"},
	}},
	{"router-storage", locales.QuickPresetRouterStorage, []quickPresetCmd{
		{"df -h", "分区容量与剩余空间", "Disk size and free space"},
		{"mount", "已挂载的文件系统", "The mounted file systems"},
		{"cat /proc/mounts", "内核看到的挂载表", "The mount table as the kernel has it"},
		{"block info", "块设备、分区和文件系统", "Block devices, partitions and file systems"},
		{"du -sh /tmp /overlay 2>/dev/null", "临时目录和 overlay 各占多少", "Space used by /tmp and the overlay"},
		{"ls -lh /tmp", "临时目录里的文件和大小", "Files in /tmp with their sizes"},
	}},
	{"router-firewall", locales.QuickPresetRouterFirewall, []quickPresetCmd{
		{"logread", "系统日志（环形缓冲区）", "The system log from its ring buffer"},
		{"logread -f", "持续跟踪系统日志，Ctrl+C 退出", "Follow the system log; Ctrl+C stops it"},
		{"logread | tail -n 100", "最近 100 条系统日志", "The last 100 log lines"},
		{"dmesg", "内核日志", "The kernel messages"},
		{"fw4 print", "fw4 生成的 nftables 规则（22.03+）", "The nftables rules fw4 generates (22.03+)"},
		{"nft list ruleset", "当前生效的 nftables 规则集", "The nftables ruleset in effect"},
		{"iptables -L -n -v", "旧版 fw3 的 iptables 规则和计数", "iptables rules and counters on fw3"},
		{"cat /etc/config/firewall", "防火墙 UCI 配置原文", "The firewall UCI configuration as text"},
	}},
	{"ext-files", locales.QuickPresetExtFiles, []quickPresetCmd{
		{"ls -lah", "当前目录的文件、权限和大小", "Files here: permissions, owner, size"},
		{"du -sh *", "当前目录下每一项占多少", "The size of each item in this folder"},
		{"tar -czf /tmp/etc-config-$(date +%F).tar.gz /etc/config", "把 /etc/config 打包备份到 /tmp", "Back up /etc/config into /tmp as a tarball"},
		{"ls -lh /tmp", "临时目录里的文件和备份", "Files and backups in /tmp"},
		{"df -h /tmp", "/tmp 所在分区的剩余空间", "Free space of the file system holding /tmp"},
		{"cat /etc/sysupgrade.conf", "升级固件时会保留的文件列表", "Files kept across a firmware upgrade"},
	}},
	{"ext-network", locales.QuickPresetExtNetwork, []quickPresetCmd{
		{"curl -I https://www.baidu.com", "看 HTTP 响应头和连通性", "Check HTTP response headers and reachability"},
		{"wget -S -O /dev/null http://www.baidu.com", "下载测试，显示服务器响应", "A download test showing the server's response"},
		{"nc -w 2 192.168.2.1 22", "探测某个端口是否开放", "Probe whether a port is open"},
		{"traceroute -n 223.5.5.5", "到外网经过的路由跳数", "The hops on the way to the internet"},
		{"cat /proc/net/dev", "各接口收发多少字节", "Bytes sent and received per interface"},
		{"netstat -an | grep -i listen", "所有监听中的端口", "Every listening port"},
	}},
	{"ext-processes", locales.QuickPresetExtProcesses, []quickPresetCmd{
		{"ps w", "全部进程和命令行", "Every process with its command line"},
		{"top -d 1", "实时 CPU/内存占用，q 退出", "Live CPU and memory use; q quits"},
		{"pgrep -l ssh", "ssh 相关的进程", "Processes matching ssh"},
		{"pgrep -l dnsmasq", "dnsmasq 进程", "Processes matching dnsmasq"},
		{"pgrep -l hostapd", "hostapd 进程", "Processes matching hostapd"},
		{"netstat -lntp", "监听端口对应的进程", "Listening ports and their processes"},
	}},
}

// quickPresetGroup is the group of p in q, by its name, nil for none.
func quickPresetGroup(q *config.QuickCommands, p quickPreset) *config.QuickGroup {
	name := p.name()
	for _, g := range q.Groups {
		if g.Name == name {
			return g
		}
	}
	return nil
}

// addQuickPreset adds p's commands to q, in its group, which it adds when
// the file has none of that name; a command already in the group stays as
// it is, but takes the note the preset has for it when it has none, as one
// added before the notes were, and one the user wrote a note for keeps it.
// A group the file has not takes the ungrouped commands of the same text,
// as those of a group deleted before, rather than adding them again. It
// reports how many commands it added, took in, or wrote notes for.
func addQuickPreset(q *config.QuickCommands, p quickPreset) int {
	g := quickPresetGroup(q, p)
	fresh := g == nil
	if fresh {
		g = q.AddGroup(p.name())
	}
	byText := map[string]*config.QuickCommand{}
	for _, c := range q.Commands {
		if c.Group == g.ID || (fresh && c.Group == "") {
			byText[strings.TrimSpace(c.Text)] = c
		}
	}
	n := 0
	for _, pc := range p.cmds {
		if c, ok := byText[strings.TrimSpace(pc.text)]; ok {
			if c.Group != g.ID {
				c.Group = g.ID // one left ungrouped joins its group again
				n++
			}
			if strings.TrimSpace(c.Note) == "" {
				if note := pc.note(); note != "" {
					c.Note = note
					n++
				}
			}
			continue
		}
		q.AddCommand(&config.QuickCommand{Group: g.ID, Text: pc.text, Note: pc.note(), Enter: true}, "")
		n++
	}
	return n
}

// fillQuickPresetNotes gives the preset commands the file has, added
// before the presets had notes, the note of their preset; a note the user
// wrote stays. It reports how many notes it filled.
func fillQuickPresetNotes(q *config.QuickCommands) int {
	n := 0
	for _, p := range quickPresets {
		g := quickPresetGroup(q, p)
		if g == nil {
			continue
		}
		byText := map[string]*config.QuickCommand{}
		for _, c := range q.Commands {
			if c.Group == g.ID {
				byText[strings.TrimSpace(c.Text)] = c
			}
		}
		for _, pc := range p.cmds {
			c, ok := byText[strings.TrimSpace(pc.text)]
			if !ok || strings.TrimSpace(c.Note) != "" {
				continue
			}
			if note := pc.note(); note != "" {
				c.Note = note
				n++
			}
		}
	}
	return n
}

// migrateQuickPackagePresets splits the one package preset added before
// opkg and apk had presets of their own ("路由器 · 软件包" / "Router ·
// Packages"): the old group becomes the opkg group, its apk commands move
// to a new apk group, hidden to begin with (its preset in the menu shows
// it), and both groups get the commands added since. It reports whether
// it changed q.
func migrateQuickPackagePresets(q *config.QuickCommands) bool {
	i := slices.IndexFunc(q.Groups, func(g *config.QuickGroup) bool {
		return g.Name == "路由器 · 软件包" || g.Name == "Router · Packages"
	})
	if i < 0 {
		return false
	}
	opkg := quickPresetByID("router-package-opkg")
	apk := quickPresetByID("router-package-apk")
	if opkg.id == "" || apk.id == "" {
		return false
	}
	g := q.Groups[i]
	g.Name = opkg.name()
	apkGroup := quickPresetGroup(q, apk)
	if apkGroup == nil {
		apkGroup = q.AddGroup(apk.name())
		apkGroup.Hidden = true
	}
	apkCmds := map[string]quickPresetCmd{}
	for _, pc := range apk.cmds {
		apkCmds[strings.TrimSpace(pc.text)] = pc
	}
	legacyNotes := map[string]bool{
		"OpenWrt 25 起的软件源刷新":                          true,
		"OpenWrt 25 起的已装包列表":                          true,
		"Refresh feeds on OpenWrt 25 and later (apk)": true,
		"Installed packages on OpenWrt 25 and later":  true,
	}
	for _, c := range q.Commands {
		pc, ok := apkCmds[strings.TrimSpace(c.Text)]
		if c.Group != g.ID || !ok {
			continue
		}
		c.Group = apkGroup.ID
		if strings.TrimSpace(c.Note) == "" || legacyNotes[c.Note] {
			c.Note = pc.note()
		}
	}
	addQuickPreset(q, opkg)
	addQuickPreset(q, apk)
	return true
}

// quickPresetByID is the preset with the ID in quickPresets, zero when
// there is none.
func quickPresetByID(id string) quickPreset {
	for _, p := range quickPresets {
		if p.id == id {
			return p
		}
	}
	return quickPreset{}
}

// addQuickPresets adds the presets ps to the Commands tab and shows the
// group of the last one that added something, saving the file once. A
// preset whose group the file has already is left as it is.
func (a *App) addQuickPresets(ps []quickPreset) {
	store := a.quick()
	added, show := 0, ""
	for _, p := range ps {
		if n := addQuickPreset(store, p); n > 0 {
			added, show = added+n, p.name()
		}
	}
	if added == 0 {
		return
	}
	for _, g := range store.Groups {
		if g.Name == show {
			a.quickUI.group = g.ID
			break
		}
	}
	a.quickUI.query = ""
	a.saveQuick()
}

// toggleQuickPreset checks or unchecks p in the Presets menu: a check
// adds its group when the file has none, or shows the group again; off
// hides the group, whose commands stay in the file for the next check.
func (a *App) toggleQuickPreset(p quickPreset, g *config.QuickGroup, shown bool) {
	store := a.quick()
	switch {
	case shown:
		if g == nil {
			return
		}
		store.SetGroupHidden(g.ID, true)
		if a.quickUI.group == g.ID {
			a.quickUI.group = "" // its commands are not there to show
		}
	case g != nil:
		store.SetGroupHidden(g.ID, false)
	default:
		addQuickPreset(store, p)
	}
	a.saveQuick()
}

// showAllQuickPresets checks every preset of the menu: the groups the file
// has are shown again, the others added.
func (a *App) showAllQuickPresets() {
	store := a.quick()
	for _, p := range quickPresets {
		if g := quickPresetGroup(store, p); g != nil {
			store.SetGroupHidden(g.ID, false)
			continue
		}
		addQuickPreset(store, p)
	}
	a.saveQuick()
}

// quickPresetMenu fills the Presets menu: all of them, then each group,
// checked while the tab shows it. A check adds the group, or shows it
// again; unchecking hides it from the list of groups and from All, and
// keeps its commands (toggleQuickPreset).
func (a *App) quickPresetMenu(m *ui.Menu, store *config.QuickCommands) {
	if m.Item(locales.QuickPresetsAll()).Chosen() {
		a.showAllQuickPresets()
	}
	m.Separator()
	for _, p := range quickPresets {
		g := quickPresetGroup(store, p)
		shown := g != nil && !g.Hidden
		if m.Item(p.name()).Checked(shown).Chosen() {
			a.toggleQuickPreset(p, g, shown)
		}
	}
}
