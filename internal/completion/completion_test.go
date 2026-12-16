package completion

import (
	"slices"
	"strings"
	"testing"
)

// The embedded specs load, cover the router commands, and every entry has
// a name that can be inserted in the command bar.
func TestSpecs(t *testing.T) {
	all := load()
	if len(all) < 50 {
		t.Fatalf("%d commands", len(all))
	}
	for _, name := range []string{"opkg", "uci", "ubus", "iwinfo", "fw4", "apk", "ip", "nft", "iptables", "git", "systemctl", "docker"} {
		if _, ok := Lookup(name); !ok {
			t.Errorf("no spec for %q", name)
		}
	}
	var check func(cmd string, s Spec)
	check = func(cmd string, s Spec) {
		for _, o := range s.Opts {
			if o.Name == "" || strings.ContainsAny(o.Name, " \t\n") {
				t.Errorf("%s: option %q", cmd, o.Name)
			}
		}
		for sub, child := range s.Subs {
			if sub == "" || strings.ContainsAny(sub, " \t\n") {
				t.Errorf("%s: subcommand %q", cmd, sub)
			}
			check(cmd+" "+sub, child)
		}
	}
	for name, spec := range all {
		check(name, spec)
	}
}

func TestLookupAndSubNames(t *testing.T) {
	spec, ok := Lookup("opkg")
	if !ok || spec.Desc == "" || len(spec.Subs) == 0 {
		t.Fatalf("opkg: %+v, %v", spec, ok)
	}
	if sub, ok := spec.Sub("install"); !ok || sub.Desc == "" {
		t.Errorf("opkg install: %+v, %v", sub, ok)
	}
	if _, ok := spec.Sub("no-such"); ok {
		t.Error("found a subcommand that isn't there")
	}
	if !slices.IsSorted(spec.SubNames()) || !slices.Contains(spec.SubNames(), "list-installed") {
		t.Errorf("subcommand names %q", spec.SubNames())
	}
	if _, ok := Lookup("no-such-command"); ok {
		t.Error("found a command that isn't there")
	}
}

func TestAPKOptions(t *testing.T) {
	spec, ok := Lookup("apk")
	if !ok {
		t.Fatal("no apk spec")
	}
	list, ok := spec.Sub("list")
	if !ok {
		t.Fatal("apk has no list subcommand")
	}
	names := make([]string, 0, len(list.Opts))
	for _, o := range list.Opts {
		if o.Desc == "" {
			t.Errorf("apk list %s has no description", o.Name)
		}
		names = append(names, o.Name)
	}
	for _, want := range []string{"--installed", "--upgradeable"} {
		if !slices.Contains(names, want) {
			t.Errorf("apk list options %q lack %q", names, want)
		}
	}
}
