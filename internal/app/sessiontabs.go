package app

import (
	"finallyshell/internal/icons"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/ui"
)

// The row of session tabs above the terminal, as FinalShell has its tabs
// along the top of the window: a tab for each session, its status mark and
// its name in one line, the selected one lit and lead by the accent, and a
// button that closes it; the button at the end opens a new tab.
//
// The left panel's list (sidebar.go) shows the same sessions with their
// state under the name, and drags them; this row keeps them one click away
// however the layout page places the blocks, and the terminal takes the
// height the row leaves.

// sessionTabStripHeight is the height of the row, in DIPs.
const sessionTabStripHeight = 34

// sessionTabMaxWidth is the most a tab takes before its name is cut, in
// DIPs.
const sessionTabMaxWidth = 260

// sessionTabStrip is the row of the sessions' tabs, above the terminal.
// A panel row (paneltab.go) has a tab here too, for the window its panel
// moved to. The strip's blank area has the Close all and Layout menu the
// session list used to have.
func (a *App) sessionTabStrip(c *ui.Context) {
	if len(a.sessions) == 0 {
		return // the start page, with no session to show
	}
	var closing []*Session
	closeAll := false
	strip := ui.Row(c.Key("session-tabs")).Height(sessionTabStripHeight).Shrink(0).
		Background(colors.sidebar).BorderWidth(0, 0, 1, 0).BorderColor(colors.line).
		PaddingX(4).AlignItems(ui.Center).ContextMenu(func(m *ui.Menu) {
		if m.Item(locales.CloseAllSessions()).Danger().Disabled(len(a.sessions) == 0).Chosen() {
			closeAll = true
		}
		m.Separator()
		a.layoutMenuItem(m)
	})
	strip.Children(func() {
		ui.ScrollHorizontal(c).Grow(1).MinWidth(0).Children(func() {
			ui.Row(c).AlignItems(ui.Stretch).Children(func() {
				for i, s := range a.sessions {
					if s.isPanelTab() {
						if a.panelTab(c, s) {
							closing = append(closing, s)
						}
						continue
					}
					if a.sessionTab(c, i, s) {
						closing = append(closing, s)
					}
				}
			})
		})
		if widgets.IconButton(c, "plus", locales.NewTab()).Size(24, 24).Clicked() {
			a.NewTab()
		}
	})
	// Closing a session takes it out of the list the window is built
	// from, so it is done once the strip is built, as the session list did.
	switch {
	case closeAll:
		a.requestCloseAllSessions()
	case len(closing) > 0:
		for _, s := range closing {
			if a.isOpen(s) {
				a.requestCloseSession(s)
			}
		}
	}
	if later := a.afterList; later != nil {
		a.afterList = nil
		later()
	}
}

// panelTab is the tab of a panel window's row p: its window's icon, its
// tab's name, and a button that closes the window. A click brings the
// window to the front. It reports whether the user closed it.
func (a *App) panelTab(c *ui.Context, p *Session) (closed bool) {
	tab := ui.Row(c.Key(p.ID)).Gap(6).Padding(6, 8).Shrink(0).MaxWidth(sessionTabMaxWidth).
		MinWidth(0).AlignItems(ui.Center).Cursor(ui.CursorPointer).
		BorderWidth(0, 1, 0, 0).BorderColor(colors.line).Role(ui.RoleListItem).Label(panelLabel(p))
	if tab.Hovered() {
		tab.Background(theme.SurfaceHover)
	}
	hovered := tab.Hovered()
	tab.ContextMenu(func(m *ui.Menu) {
		if m.Item(locales.ShowPanelWindow()).Chosen() {
			a.plat.FocusWindow(panelKind(p))
		}
		m.Separator()
		if m.Item(locales.Close()).Danger().Chosen() {
			closed = true
		}
	})
	tab.Children(func() {
		ui.Icon(c, icons.Get("external-link")).FontSize(13).TextColor(theme.TextMuted).Shrink(0)
		ui.Text(c, panelTabName(p)).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
		closeBtn := widgets.IconButton(c, "x", locales.CloseSession()).Size(18, 18)
		if !hovered {
			closeBtn.Invisible()
		}
		if closeBtn.Clicked() {
			closed = true
		}
	})
	if tab.Clicked() && !closed {
		a.plat.FocusWindow(panelKind(p))
	}
	return closed
}

// sessionTab is the tab of s, row i of the list: its mark, its name and
// its button that closes it. It reports whether the user closed it.
func (a *App) sessionTab(c *ui.Context, i int, s *Session) (closed bool) {
	active := i == a.active
	tab := ui.Row(c.Key(s.ID)).Gap(6).Padding(6, 8).Shrink(0).MaxWidth(sessionTabMaxWidth).
		MinWidth(0).AlignItems(ui.Center).Cursor(ui.CursorPointer).Focusable().FocusRing(false).
		BorderWidth(0, 1, 0, 0).BorderColor(colors.line).Role(ui.RoleListItem).Selected(active).Label(listLabel(s))
	if active {
		tab.Background(theme.Background)
	} else if tab.Hovered() {
		tab.Background(theme.SurfaceHover)
	}
	hovered := tab.Hovered()
	tab.ContextMenu(func(m *ui.Menu) { a.sessionMenu(m, s, &closed) })
	if tab.DoubleClicked() && !a.renaming(s) && s.status != statusConnected && s.status != statusConnecting {
		a.reconnect(s)
	}
	tab.Children(func() {
		if active {
			// The accent over the tab, as the editor's tabs have it.
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Height(2).Background(theme.Accent)
		}
		sessionMark(c, s, false)
		if a.renaming(s) {
			a.renameField(c, active)
		} else {
			name := ui.Text(c, s.label()).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
			if active {
				name.Bold()
			}
		}
		closeBtn := widgets.IconButton(c, "x", locales.CloseSession()).Size(18, 18)
		if !hovered && !active {
			closeBtn.Invisible()
		}
		if closeBtn.Clicked() {
			closed = true
		}
	})
	if tab.Clicked() && !closed {
		if i != a.active {
			a.active = i
			s.panes.refocus = true // the keyboard in the tab's terminal
		} else {
			tab.Focus() // so F2 renames it, as in the session list before
		}
	}
	if tab.Shortcut(0, ui.KeyF2) && a.rename.s == nil && canRename(s) {
		a.startRename(s)
	}
	if i == a.active && a.renameFocus && !a.renaming(s) {
		a.renameFocus = false
		tab.Focus()
	}
	if tab.Shortcut(0, ui.KeyDown) || tab.Shortcut(0, ui.KeyRight) {
		if i+1 < len(a.sessions) {
			a.active = i + 1
			a.sessions[a.active].panes.refocus = true
		}
	}
	if tab.Shortcut(0, ui.KeyUp) || tab.Shortcut(0, ui.KeyLeft) {
		if i > 0 {
			a.active = i - 1
			a.sessions[a.active].panes.refocus = true
		}
	}
	return closed
}
