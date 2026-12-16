package app

import (
	"strings"
	"testing"

	"finallyshell/internal/config"
)

// A preset's commands carry their notes into the file, the note is what
// the button's tooltip says above the command, and adding a preset again
// fills the notes of commands added before the notes were, leaving a note
// the user wrote alone.
func TestQuickPresetNotes(t *testing.T) {
	q := config.NewQuickCommands()
	p := quickPresets[0]
	if n := addQuickPreset(q, p); n != len(p.cmds) {
		t.Fatalf("added %d commands, want %d", n, len(p.cmds))
	}
	if len(q.Commands) != len(p.cmds) {
		t.Fatalf("%d commands in the file, want %d", len(q.Commands), len(p.cmds))
	}
	for _, c := range q.Commands {
		if strings.TrimSpace(c.Note) == "" {
			t.Errorf("%q has no note", c.Text)
		}
	}
	c := q.Commands[0]
	if tip := quickCommandTip(c); !strings.Contains(tip, c.Note) || !strings.Contains(tip, c.Text) {
		t.Errorf("tooltip %q lacks the note or the command", tip)
	}

	// The note of a command added before the notes were is filled in; one
	// the user wrote stays.
	c.Note = ""
	q.Commands[1].Note = "mine"
	if n := addQuickPreset(q, p); n != 1 {
		t.Errorf("filled %d notes, want 1", n)
	}
	if c.Note == "" {
		t.Error("the empty note was not filled")
	}
	if q.Commands[1].Note != "mine" {
		t.Errorf("the user's note became %q", q.Commands[1].Note)
	}
	if len(q.Commands) != len(p.cmds) {
		t.Errorf("adding again made %d commands, want %d", len(q.Commands), len(p.cmds))
	}
}

// A file with a preset group added before the presets had notes gets them
// when the app reads it, and they are saved.
func TestQuickPresetNotesOnLoad(t *testing.T) {
	t.Setenv("FINALLYSHELL_DIR", t.TempDir())
	p := newFakePlatform(t)
	q := config.NewQuickCommands()
	g := q.AddGroup(quickPresets[0].name())
	for _, pc := range quickPresets[0].cmds {
		q.AddCommand(&config.QuickCommand{Group: g.ID, Text: pc.text}, "")
	}
	if err := config.SaveQuickCommands(q); err != nil {
		t.Fatal(err)
	}
	a := New(p)
	for _, c := range a.quick().Commands {
		if c.Note == "" {
			t.Errorf("%q has no note after loading", c.Text)
		}
	}
	again, err := config.LoadQuickCommands()
	if err != nil {
		t.Fatal(err)
	}
	if again.Commands[0].Note == "" {
		t.Error("the filled note was not saved")
	}
}

// A preset checked after its group was deleted takes its ungrouped
// commands back rather than adding them a second time, and keeps a note
// the user wrote.
func TestQuickPresetTakesUngroupedBack(t *testing.T) {
	q := config.NewQuickCommands()
	p := quickPresets[0]
	q.AddCommand(&config.QuickCommand{Text: p.cmds[0].text, Note: "mine"}, "")
	if n := addQuickPreset(q, p); n != len(p.cmds) {
		t.Errorf("added, took in or noted %d, want %d", n, len(p.cmds))
	}
	if len(q.Commands) != len(p.cmds) {
		t.Fatalf("%d commands, want %d", len(q.Commands), len(p.cmds))
	}
	if g := quickPresetGroup(q, p); g == nil || q.Commands[0].Group != g.ID {
		t.Error("the ungrouped command did not join the group")
	}
	if q.Commands[0].Note != "mine" {
		t.Errorf("the note became %q", q.Commands[0].Note)
	}
}

// Checking a preset whose commands are in the file ungrouped, as after a
// group was deleted, takes them into the new group rather than adding them
// again.
func TestQuickPresetCheckTakesUngrouped(t *testing.T) {
	a, _ := testApp(t)
	p := quickPresets[0]
	for _, pc := range p.cmds {
		a.quick().AddCommand(&config.QuickCommand{Text: pc.text, Note: "mine"}, "")
	}
	a.toggleQuickPreset(p, nil, false)
	if got := len(a.quick().Commands); got != len(p.cmds) {
		t.Errorf("%d commands after checking, want %d", got, len(p.cmds))
	}
	if cmds := a.quick().VisibleCommands(); len(cmds) != len(p.cmds) {
		t.Errorf("%d commands shown, want %d", len(cmds), len(p.cmds))
	}
	for _, c := range a.quick().Commands {
		if c.Group == "" {
			t.Errorf("%q stayed ungrouped", c.Text)
		}
	}
}

// Unchecking a preset hides its group from the list and from All, its
// commands staying; checking it again shows them. The group selected
// goes back to All when it is hidden.
func TestQuickPresetToggle(t *testing.T) {
	a, _ := testApp(t)
	p := quickPresets[0]
	g := addQuickPresetAndGroup(t, a, p)
	a.quickUI.group = g.ID

	a.toggleQuickPreset(p, g, true)
	if g.Hidden != true {
		t.Error("the group is not hidden")
	}
	if a.quickUI.group != "" {
		t.Errorf("the selected group is %q, want All", a.quickUI.group)
	}
	if groups := a.quick().VisibleGroups(); len(groups) != 0 {
		t.Errorf("%d groups shown, want 0", len(groups))
	}
	if cmds := a.quick().VisibleCommands(); len(cmds) != 0 {
		t.Errorf("%d commands shown, want 0", len(cmds))
	}

	a.toggleQuickPreset(p, g, false)
	if g.Hidden || len(a.quick().VisibleGroups()) != 1 || len(a.quick().VisibleCommands()) != len(p.cmds) {
		t.Errorf("shown again: hidden %v, groups %d, commands %d", g.Hidden, len(a.quick().VisibleGroups()), len(a.quick().VisibleCommands()))
	}

	// A preset the file has not gets its group on checking.
	p2 := quickPresets[1]
	a.toggleQuickPreset(p2, nil, false)
	g2 := quickPresetGroup(a.quick(), p2)
	if g2 == nil || g2.Hidden {
		t.Fatal("checking a new preset did not add its group")
	}
	if cmds := a.quick().VisibleCommands(); len(cmds) != len(p.cmds)+len(p2.cmds) {
		t.Errorf("%d commands shown, want %d", len(cmds), len(p.cmds)+len(p2.cmds))
	}
}

// addQuickPresetAndGroup adds p to a's file and returns its group.
func addQuickPresetAndGroup(t *testing.T, a *App, p quickPreset) *config.QuickGroup {
	t.Helper()
	addQuickPreset(a.quick(), p)
	g := quickPresetGroup(a.quick(), p)
	if g == nil {
		t.Fatal("the preset group was not added")
	}
	return g
}
func TestQuickPresetPackageManagers(t *testing.T) {
	opkg := quickPresetByID("router-package-opkg")
	apk := quickPresetByID("router-package-apk")
	if opkg.id == "" || apk.id == "" {
		t.Fatal("missing opkg or apk package preset")
	}
	for _, pc := range opkg.cmds {
		if strings.HasPrefix(strings.TrimSpace(pc.text), "apk ") {
			t.Errorf("opkg preset has an apk command: %q", pc.text)
		}
	}
	for _, pc := range apk.cmds {
		if strings.HasPrefix(strings.TrimSpace(pc.text), "opkg ") {
			t.Errorf("apk preset has an opkg command: %q", pc.text)
		}
	}
	// The legacy mixed group is not a preset of its own anymore.
	for _, p := range quickPresets {
		if p.id == "router-package" {
			t.Errorf("legacy package preset %q is still listed", p.id)
		}
	}
}

// A file from before opkg and apk had their own presets keeps its opkg
// group, moves the apk commands to a new hidden apk group, and gets the
// commands added to both presets since.
func TestQuickPresetPackageMigration(t *testing.T) {
	q := config.NewQuickCommands()
	g := q.AddGroup("路由器 · 软件包")
	for _, text := range []string{
		"opkg update", "opkg list-installed", "opkg list-upgradable",
		"opkg list-changed-conffiles", "opkg install lrzsz", "cat /etc/opkg/distfeeds.conf",
	} {
		q.AddCommand(&config.QuickCommand{Group: g.ID, Text: text}, "")
	}
	q.AddCommand(&config.QuickCommand{Group: g.ID, Text: "apk update", Note: "mine"}, "")
	q.AddCommand(&config.QuickCommand{Group: g.ID, Text: "apk list --installed"}, "")
	q.Commands[len(q.Commands)-1].Note = "OpenWrt 25 起的已装包列表"
	if !migrateQuickPackagePresets(q) {
		t.Fatal("the legacy package group was not migrated")
	}
	opkg := quickPresetByID("router-package-opkg")
	apk := quickPresetByID("router-package-apk")
	og, ag := quickPresetGroup(q, opkg), quickPresetGroup(q, apk)
	if og == nil || ag == nil || og.ID != g.ID {
		t.Fatalf("groups after migration: opkg %+v, apk %+v", og, ag)
	}
	if og.Name != opkg.name() || ag.Name != apk.name() {
		t.Errorf("names: %q, %q", og.Name, ag.Name)
	}
	if !ag.Hidden {
		t.Error("the new apk group is not hidden")
	}
	opkgTexts := map[string]bool{}
	for _, c := range q.InGroup(og.ID) {
		opkgTexts[strings.TrimSpace(c.Text)] = true
	}
	for _, pc := range opkg.cmds {
		if !opkgTexts[strings.TrimSpace(pc.text)] {
			t.Errorf("opkg group lacks %q", pc.text)
		}
	}
	if len(q.InGroup(og.ID)) != len(opkg.cmds) {
		t.Errorf("opkg group has %d commands, want %d", len(q.InGroup(og.ID)), len(opkg.cmds))
	}
	apkByText := map[string]*config.QuickCommand{}
	for _, c := range q.InGroup(ag.ID) {
		apkByText[strings.TrimSpace(c.Text)] = c
	}
	for _, pc := range apk.cmds {
		if apkByText[strings.TrimSpace(pc.text)] == nil {
			t.Errorf("apk group lacks %q", pc.text)
		}
	}
	if len(q.InGroup(ag.ID)) != len(apk.cmds) {
		t.Errorf("apk group has %d commands, want %d", len(q.InGroup(ag.ID)), len(apk.cmds))
	}
	if c := apkByText["apk update"]; c == nil || c.Note != "mine" {
		t.Errorf("the moved apk command lost its note: %+v", c)
	}
	if c := apkByText["apk list --installed"]; c == nil || c.Note != apk.cmds[1].note() {
		t.Errorf("the moved apk command kept its legacy preset note: %+v", c)
	}
	if migrateQuickPackagePresets(q) {
		t.Error("migration ran a second time")
	}
}

func TestFillQuickPresetNotes(t *testing.T) {
	q := config.NewQuickCommands()
	g := q.AddGroup(quickPresets[0].name())
	q.AddCommand(&config.QuickCommand{Group: g.ID, Text: quickPresets[0].cmds[0].text}, "")
	q.AddCommand(&config.QuickCommand{Group: g.ID, Text: quickPresets[0].cmds[1].text, Note: "mine"}, "")
	if n := fillQuickPresetNotes(q); n != 1 {
		t.Errorf("filled %d notes, want 1", n)
	}
	if q.Commands[0].Note == "" {
		t.Error("the note of the first preset command was not filled")
	}
	if q.Commands[1].Note != "mine" {
		t.Errorf("the user's note became %q", q.Commands[1].Note)
	}
	if n := fillQuickPresetNotes(q); n != 0 {
		t.Errorf("filled %d notes a second time, want 0", n)
	}
}
