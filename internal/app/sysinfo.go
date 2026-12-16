package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"finallyshell/internal/config"
	"finallyshell/internal/icons"
	"finallyshell/internal/monitor"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/ui"
	"golang.org/x/crypto/ssh"
)

// sysInfoTimeout is how long the page waits for the server.
const sysInfoTimeout = 20 * time.Second

// sysInfoState is the System info tab of the bottom panel: what it read
// for the session shown, and the read under way.
type sysInfoState struct {
	s       *Session    // the session the page read
	client  *ssh.Client // its connection then, to read again after a reconnect
	gen     int         // counts the reads; a result of an older one is dropped
	loading bool
	// done is set once a read finished, or when none can start: the page
	// never starts one by itself until then.
	done   bool
	off    bool // the host allows no exec channel
	info   monitor.SysInfo
	err    error
	cancel context.CancelFunc
}

// execAllowed tells whether the app may open exec channels to h's server
// besides the shell and SFTP: the server monitor and the system info.
// It is the one place that decides, by the host's Monitor switch; a
// session without a host (a local terminal) allows none.
func execAllowed(h *config.Host) bool { return h != nil && h.MonitorEnabled() }

var errNoClient = errors.New("not connected")

// sysInfoReader reads a server's system info over client.
type sysInfoReader func(ctx context.Context, client *ssh.Client) (monitor.SysInfo, error)

// readSysInfo reads what the page shows, unless App.readSysInfo stands in
// for it, as in tests.
func readSysInfo(ctx context.Context, client *ssh.Client) (monitor.SysInfo, error) {
	if client == nil {
		return monitor.SysInfo{}, errNoClient
	}
	return monitor.ReadSysInfo(ctx, client)
}

// openSysInfo shows the System info tab of the bottom panel and reads s's
// server, as a click on the side panel's button does.
func (a *App) openSysInfo(s *Session) {
	if s != nil {
		a.refreshSysInfo(s)
	}
	a.openBottomTab(tabSysInfo)
}

// refreshSysInfo reads s's server again, dropping the read under way.
func (a *App) refreshSysInfo(s *Session) {
	p := &a.sysInfo
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	p.gen++
	p.s, p.client = s, s.client
	p.info, p.err = monitor.SysInfo{}, nil
	// done until a read starts below: a server that cannot be read is not
	// asked again on every frame.
	p.loading, p.done, p.off = false, true, false
	if !execAllowed(s.Host) {
		p.off = true
		return
	}
	if s.status != statusConnected {
		return
	}
	read := a.readSysInfo
	if read == nil {
		read = readSysInfo
	}
	ctx, cancel := context.WithTimeout(context.Background(), sysInfoTimeout)
	p.loading, p.done, p.cancel = true, false, cancel
	gen, client := p.gen, s.client
	go func() {
		info, err := read(ctx, client)
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			err = context.DeadlineExceeded
		}
		cancel()
		a.post(func() {
			// Closed, read again, or another session since.
			if p.gen != gen {
				return
			}
			p.loading, p.done, p.info, p.err, p.cancel = false, true, info, err, nil
		})
	}()
}

// loadSysInfo reads s's server for the page when the page has not read it
// yet, or when s connected again since.
func (a *App) loadSysInfo(s *Session) {
	p := &a.sysInfo
	if p.s == s && p.client == s.client && (p.loading || p.done || p.off) {
		return
	}
	a.refreshSysInfo(s)
}

// closeSysInfo drops what the page shows, and the read under way.
func (a *App) closeSysInfo() {
	p := &a.sysInfo
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	p.s, p.client = nil, nil
	p.loading, p.done, p.off = false, false, false
	p.info, p.err = monitor.SysInfo{}, nil
	p.gen++
}

// sysInfoPage is the System info tab of the bottom panel: what the
// session's server is, read when the tab opens and on Refresh.
func (a *App) sysInfoPage(c *ui.Context) {
	s := a.connSession()
	if s == nil || s.isNewTab() {
		return
	}
	if s.isPlain() {
		unavailablePage(c, s)
		return
	}
	a.loadSysInfo(s)
	ui.Column(c).Fill().Children(func() {
		a.sysInfoToolbar(c, s)
		ui.Scroll(c).Fill().Padding(0, 12, 12, 12).Children(func() { a.sysInfoBody(c) })
	})
}

// sysInfoToolbar is the line above the page: its name, Copy and Refresh.
func (a *App) sysInfoToolbar(c *ui.Context, s *Session) {
	p := &a.sysInfo
	ready := !p.off && !p.loading && p.done && p.err == nil && p.s == s && s.status == statusConnected
	ui.Row(c).Padding(4, 8).Gap(8).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(colors.line).Children(func() {
		ui.Text(c, locales.SystemInfo()).Bold().Shrink(0)
		ui.Spacer(c)
		cp := ui.Button(c, "").FontSize(12).Padding(2, 8).Disabled(!ready).Children(func() {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons.Get("copy")).FontSize(12)
				ui.Text(c, locales.Copy()).FontSize(12)
			})
		}).Label(locales.Copy())
		if cp.Clicked() && ready {
			c.WriteClipboard(sysInfoSummary(p.info))
		}
		if widgets.IconButton(c, "refresh-cw", locales.Refresh()).Clicked() {
			a.refreshSysInfo(s)
		}
	})
}

// sysInfoBody is what the page shows: the rows of what it read, or why it
// has nothing.
func (a *App) sysInfoBody(c *ui.Context) {
	p := &a.sysInfo
	if p.s == nil || p.s.status != statusConnected {
		widgets.Muted(c, locales.NotConnected())
		return
	}
	switch {
	case p.off:
		widgets.Muted(c, locales.SysInfoOff())
	case p.loading:
		ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(8, 0).Children(func() {
			ui.Spinner(c).Label(locales.ReadingServerInfo())
			widgets.Muted(c, locales.ReadingServerInfo())
		})
	case p.err != nil:
		ui.Column(c).Gap(8).Children(func() {
			ui.Text(c, locales.SysInfoFailed(describeSysInfoError(p.err))).TextColor(theme.Danger)
			if ui.Button(c, locales.Retry()).AlignSelf(ui.Start).Clicked() {
				a.refreshSysInfo(p.s)
			}
		})
	case p.done:
		ui.Column(c).Gap(8).Children(func() {
			for i, r := range sysInfoRows(p.info) {
				ui.Row(c.Key(i)).Gap(10).AlignItems(ui.Start).Children(func() {
					widgets.Muted(c, r.label).Width(86).Shrink(0)
					ui.Column(c).Grow(1).MinWidth(0).Children(func() {
						for j, v := range r.values {
							ui.Text(c.Key(j), v).Selectable()
						}
					})
				})
			}
		})
	}
}

func describeSysInfoError(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return locales.SysInfoTimeout()
	case errors.Is(err, monitor.ErrSysInfoOutput):
		return locales.SysInfoNoShell()
	case errors.Is(err, errNoClient):
		return locales.NotConnected()
	}
	return describeError(err)
}

// sysInfoRow is a line of the page: a label and one or more values.
type sysInfoRow struct {
	label  string
	values []string
}

func sysInfoRows(info monitor.SysInfo) []sysInfoRow {
	or := func(s string) string {
		if s == "" {
			return "-"
		}
		return s
	}
	cpu := []string{or(info.CPUModel)}
	switch {
	case info.Cores > 0 && info.Cores != info.CPUs && info.CPUs > 0:
		cpu = append(cpu, locales.SysCoresThreads(info.Cores, info.CPUs))
	case info.CPUs > 0:
		cpu = append(cpu, locales.SysCores(info.CPUs))
	}
	mem := "-"
	if info.MemTotal > 0 {
		mem = formatSize(int64(info.MemTotal))
	}
	swap := "-"
	if info.SwapTotal > 0 {
		swap = formatSize(int64(info.SwapTotal))
	}
	uptime := "-"
	if info.Uptime > 0 {
		days := int(info.Uptime / (24 * time.Hour))
		rest := info.Uptime % (24 * time.Hour)
		uptime = locales.SysUptimeValue(days, fmt.Sprintf("%d:%02d", int(rest/time.Hour), int(rest%time.Hour/time.Minute)))
	}
	var addrs []string
	for _, ad := range info.Addrs {
		addrs = append(addrs, ad.Iface+"  "+ad.Addr)
	}
	var disks []string
	for _, d := range info.Disks {
		line := d.Name + "  " + formatSize(int64(d.Size))
		if d.Model != "" {
			line += "  " + d.Model
		}
		disks = append(disks, line)
	}
	list := func(l []string) []string {
		if len(l) == 0 {
			return []string{"-"}
		}
		return l
	}
	return []sysInfoRow{
		{locales.SysHostname(), []string{or(info.Hostname)}},
		{locales.SysOS(), []string{or(info.OS)}},
		{locales.SysKernel(), []string{or(info.Kernel)}},
		{locales.SysArch(), []string{or(info.Arch)}},
		{locales.SysCPU(), cpu},
		{locales.SysMemory(), []string{mem}},
		{locales.Swap(), []string{swap}},
		{locales.SysUptime(), []string{uptime}},
		{locales.SysAddresses(), list(addrs)},
		{locales.SysDisks(), list(disks)},
	}
}

// sysInfoSummary is what Copy puts on the clipboard: the page's rows as
// plain text, a list's items on lines of their own.
func sysInfoSummary(info monitor.SysInfo) string {
	var b strings.Builder
	for _, r := range sysInfoRows(info) {
		if len(r.values) == 1 {
			fmt.Fprintf(&b, "%s: %s\n", r.label, r.values[0])
			continue
		}
		fmt.Fprintf(&b, "%s:\n", r.label)
		for _, v := range r.values {
			fmt.Fprintf(&b, "  %s\n", v)
		}
	}
	return b.String()
}
