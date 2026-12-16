package app

import (
	"slices"
	"testing"

	"finallyshell/locales"

	"github.com/egoist/mygo/ui"
)

// completionAt reads the word at the caret as a command name, a
// subcommand or an option of the command before it.
func TestCompletionContext(t *testing.T) {
	for _, c := range []struct {
		text  string
		caret int
		kind  compKind
		start int
		word  string
	}{
		{"op", 2, compCommand, 0, "op"},
		{"  op", 4, compCommand, 2, "op"},
		{"opkg in", 7, compSub, 5, "in"},
		{"opkg ", 5, compSub, 5, ""},
		{"opkg install ", 13, compNone, 13, ""},
		{"ip addr sh", 10, compSub, 8, "sh"},
		{"ip -4 a", 7, compSub, 6, "a"},
		{"ls -l", 5, compOption, 3, "-l"},
		{"git clone --de", 14, compOption, 10, "--de"},
		{"docker run -", 12, compOption, 11, "-"},
		{"git -C /tmp cl", 14, compNone, 12, "cl"},
		{"unknown x", 9, compNone, 8, "x"},
		{"echo hi", 7, compNone, 5, "hi"},
	} {
		got := completionAt([]rune(c.text), c.caret)
		if got.kind != c.kind || got.start != c.start || got.word != c.word {
			t.Errorf("%q at %d: kind %d start %d word %q, want kind %d start %d word %q",
				c.text, c.caret, got.kind, got.start, got.word, c.kind, c.start, c.word)
		}
	}
	if ctx := completionAt([]rune("opkg in"), 7); ctx.cmd != "opkg" || ctx.spec.Desc == "" {
		t.Errorf("opkg context %+v", ctx)
	}
}

// Typing in the bar opens the completion popup: command names and the
// history with descriptions, then the subcommands and options of the
// built-in specs; Tab takes the item highlighted, Enter sends the line
// as typed; the switch turns the popup off, and Tab still opens it.
func TestCommandBarAutoComplete(t *testing.T) {
	a, p, s, conn, tt := barTerm(t)
	s.bar.data.cmds = &nameListing{names: []string{"ls", "od", "opkg"}}
	a.addHistory(s.historyID(), "opkg list-installed")
	p.until(t, "the history", func() bool {
		tt.Frame()
		v := a.popupView(s, "op", 2)
		return !v.loading
	})
	focusBar(t, tt)

	// The first word: the command names and the history that start with
	// it, each with a description.
	tt.Type("op")
	if s.bar.popup != popupCommands || !s.bar.auto {
		t.Fatalf("first word: popup %d, auto %v", s.bar.popup, s.bar.auto)
	}
	v := a.popupView(s, s.bar.text, s.bar.caret)
	if got := itemNames(v); !slices.Equal(got, []string{"opkg", "opkg list-installed"}) {
		t.Errorf("first word: %q", got)
	}
	if v.items[0].desc == "" || v.items[1].desc != locales.CmdBarHistory() {
		t.Errorf("descriptions: %+v", v.items)
	}
	// Tab takes the command highlighted, with a space after it.
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if s.bar.text != "opkg " || s.bar.popup != popupNone {
		t.Fatalf("Tab on the command: %q, popup %d", s.bar.text, s.bar.popup)
	}

	// Subcommands after the command, with their descriptions.
	tt.Type("in")
	if s.bar.popup != popupComplete || !s.bar.auto {
		t.Fatalf("subcommand: popup %d, auto %v", s.bar.popup, s.bar.auto)
	}
	v = a.popupView(s, s.bar.text, s.bar.caret)
	if v.title != locales.CmdBarSubcommands() || !slices.Equal(itemNames(v), []string{"info", "install"}) {
		t.Errorf("subcommands %q in %q", itemNames(v), v.title)
	}
	for _, it := range v.items {
		if it.desc == "" {
			t.Errorf("no description for %q", it.name)
		}
	}
	// Down moves the highlight; Tab takes the item.
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if s.bar.text != "opkg install " || s.bar.popup != popupNone {
		t.Fatalf("Tab on the subcommand: %q, popup %d", s.bar.text, s.bar.popup)
	}

	// Options of a command, filtered as more is typed.
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	tt.Type("ls -")
	if s.bar.popup != popupComplete || !s.bar.auto {
		t.Fatalf("option: popup %d, auto %v", s.bar.popup, s.bar.auto)
	}
	v = a.popupView(s, s.bar.text, s.bar.caret)
	if v.title != locales.CmdBarOptions() || !slices.Contains(itemNames(v), "-l") {
		t.Errorf("options %q in %q", itemNames(v), v.title)
	}
	tt.Type("l")
	v = a.popupView(s, s.bar.text, s.bar.caret)
	if got := itemNames(v); !slices.Equal(got, []string{"-l"}) || v.items[0].desc == "" {
		t.Errorf("options for -l: %+v", v.items)
	}
	// Enter with the popup typing opened sends the line as typed.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := conn.sent(t, s.term()); got != "ls -l\r" {
		t.Errorf("Enter sent %q", got)
	}
	if s.bar.text != "" || s.bar.popup != popupNone {
		t.Errorf("after Enter: %q, popup %d", s.bar.text, s.bar.popup)
	}

	// With the switch off, typing opens nothing; Tab still opens the
	// list and Enter takes the item highlighted.
	a.changeSettings(func() { a.settings.NoCommandBarAutoComplete = true })
	tt.Type("git clo")
	tt.Frame()
	if s.bar.popup != popupNone {
		t.Fatalf("auto off: popup %d", s.bar.popup)
	}
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if s.bar.popup != popupComplete || s.bar.auto {
		t.Fatalf("Tab with auto off: popup %d, auto %v", s.bar.popup, s.bar.auto)
	}
	v = a.popupView(s, s.bar.text, s.bar.caret)
	if got := itemNames(v); !slices.Equal(got, []string{"clone"}) || v.items[0].desc == "" {
		t.Errorf("git subcommands: %+v", v.items)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if s.bar.text != "git clone " || s.bar.popup != popupNone {
		t.Errorf("Enter on the list Tab opened: %q, popup %d", s.bar.text, s.bar.popup)
	}

	// Turning the switch off closes the popup typing opened.
	a.changeSettings(func() { a.settings.NoCommandBarAutoComplete = false })
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	tt.Type("git clo")
	if s.bar.popup != popupComplete || !s.bar.auto {
		t.Fatalf("auto on again: popup %d, auto %v", s.bar.popup, s.bar.auto)
	}
	a.changeSettings(func() { a.settings.NoCommandBarAutoComplete = true })
	tt.Frame()
	if s.bar.popup != popupNone {
		t.Errorf("the switch off kept the popup %d", s.bar.popup)
	}
	a.changeSettings(func() { a.settings.NoCommandBarAutoComplete = false })

	// A path word opens its folder's listing: the picker itself needs
	// SFTP, so the folder is put in its cache and the open asked for.
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	b := &s.bar
	b.text, b.caret = "cd /e", 5
	if !a.openAutoPopup(s) || b.popup != popupPaths || !b.auto {
		t.Fatalf("path: popup %d, auto %v", b.popup, b.auto)
	}
	b.data.dirs = map[string]*dirListing{"/": {dir: "/", entries: []barItem{{name: "etc", dir: true}, {name: "home", dir: true}}}}
	v = a.popupView(s, b.text, b.caret)
	if got := itemNames(v); !slices.Equal(got, []string{"etc/"}) {
		t.Errorf("path matches %q", got)
	}
	b.popup, b.auto = popupNone, false
}
