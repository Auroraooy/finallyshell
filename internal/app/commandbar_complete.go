package app

import (
	"strings"

	"finallyshell/internal/completion"
	"finallyshell/locales"
)

// compKind is what the word at the caret can be completed as.
type compKind int

const (
	compNone    compKind = iota
	compCommand          // the first word: a command's name
	compSub              // a subcommand of the command before it
	compOption           // an option of the command or subcommand before it
)

// compContext is where the word at the caret sits in the line: the first
// word's command name, or a subcommand or option of what comes before
// it, with the spec of that command or subcommand.
type compContext struct {
	kind  compKind
	start int    // where the word starts, in runes
	word  string // the word up to the caret
	cmd   string // the command: the first word
	spec  completion.Spec
}

// completionAt reads the word at caret of r as a command name, a
// subcommand or an option, from the built-in specs. It returns compNone
// when the specs have nothing to complete there.
func completionAt(r []rune, caret int) compContext {
	caret = min(max(caret, 0), len(r))
	start, _ := wordBounds(r, caret)
	ctx := compContext{start: start, word: string(r[start:caret])}
	fields := commandFields(string(r[:start]))
	if len(fields) == 0 {
		ctx.kind = compCommand
		return ctx
	}
	text := func(f field) string {
		return strings.Trim(unescape(string(r[f.start:f.end])), "\"'")
	}
	cmd := text(fields[0])
	spec, ok := completion.Lookup(cmd)
	if !ok {
		return ctx
	}
	ctx.cmd = cmd
	for _, f := range fields[1:] {
		w := text(f)
		if strings.HasPrefix(w, "-") {
			continue // an option of the same command or subcommand
		}
		sub, ok := spec.Subs[w]
		if !ok {
			return ctx // a positional argument: nothing more to complete
		}
		spec = sub
	}
	ctx.spec = spec
	switch {
	case strings.HasPrefix(ctx.word, "-"):
		if len(spec.Opts) > 0 {
			ctx.kind = compOption
		}
	case len(spec.Subs) > 0:
		ctx.kind = compSub
	}
	return ctx
}

// commandItem is a popup item for a command name, with the description
// the built-in spec gives it, if any.
func commandItem(name string) barItem {
	it := barItem{name: name}
	if spec, ok := completion.Lookup(name); ok {
		it.desc = spec.Desc
	}
	return it
}

// specItems is what popupComplete shows for ctx: the subcommands or
// options of the spec that start with the word typed, with their
// descriptions, and the popup's title.
func specItems(ctx compContext) (title string, items []barItem) {
	switch ctx.kind {
	case compSub:
		for _, name := range ctx.spec.SubNames() {
			if strings.HasPrefix(name, ctx.word) {
				items = append(items, barItem{name: name, desc: ctx.spec.Subs[name].Desc})
			}
		}
		return locales.CmdBarSubcommands(), items
	case compOption:
		for _, o := range ctx.spec.Opts {
			if strings.HasPrefix(o.Name, ctx.word) {
				items = append(items, barItem{name: o.Name, desc: o.Desc})
			}
		}
		return locales.CmdBarOptions(), items
	}
	return locales.CmdBarCommands(), nil
}

// openSpecPopup opens the subcommand or option popup for the word at
// caret, if the specs have one there: Tab's completion of them.
func (a *App) openSpecPopup(s *Session, r []rune, caret int) bool {
	ctx := completionAt(r, caret)
	if ctx.kind != compSub && ctx.kind != compOption {
		return false
	}
	a.openPopup(s, popupComplete, ctx.start)
	return true
}

// autoCompleteOn tells whether typing in the bar opens its completion
// popup (Terminal › Command bar › Auto-complete while typing).
func (a *App) autoCompleteOn() bool {
	return a.commandBarOn() && !a.settings.NoCommandBarAutoComplete
}

// openAutoPopup opens the popup for the word at the caret, if the path
// picker or the specs have something for it; the popup is marked as
// opened by typing, so Enter sends the line rather than choosing.
func (a *App) openAutoPopup(s *Session) bool {
	b := &s.bar
	if s.isLocal() || !a.autoCompleteOn() || strings.TrimSpace(b.text) == "" {
		return false
	}
	r := []rune(b.text)
	start, _ := wordBounds(r, b.caret)
	word := string(r[start:min(b.caret, len(r))])
	if word == "" {
		return false
	}
	if a.pathsOn() && pathLike(word) {
		a.openPopup(s, popupPaths, start)
		b.auto = true
		return true
	}
	if !a.commandsOn() {
		return false
	}
	ctx := completionAt(r, b.caret)
	switch ctx.kind {
	case compCommand:
		a.openPopup(s, popupCommands, start)
		b.auto = true
		return true
	case compSub, compOption:
		if _, items := specItems(ctx); len(items) > 0 {
			a.openPopup(s, popupComplete, start)
			b.auto = true
			return true
		}
	}
	return false
}

// autoComplete opens the completion popup for what was just typed: the
// bar's text or caret changed since the last frame looked at it.
func (a *App) autoComplete(s *Session) {
	b := &s.bar
	if b.text == b.autoText && b.caret == b.autoCaret {
		return
	}
	b.autoText, b.autoCaret = b.text, b.caret
	if b.popup != popupNone || !b.focused {
		return // typing goes on filtering an open popup, or the bar has no keys
	}
	a.openAutoPopup(s)
}
