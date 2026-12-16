// Package completion holds the built-in completion specs of commands:
// their subcommands and options, each with a one-line description, for
// the command bar's popup. The data is specs.json, embedded in the
// program; nothing is read from the server or the network.
package completion

import (
	_ "embed"
	"encoding/json"
	"slices"
	"sync"
)

// Spec is what a command completes: its description, its subcommands
// and its options. A subcommand is a Spec of its own, so subcommands
// can nest.
type Spec struct {
	Desc string          `json:"desc,omitempty"`
	Opts []Entry         `json:"opts,omitempty"`
	Subs map[string]Spec `json:"subs,omitempty"`
}

// Entry is an option of a command: its name, as typed, and what it does.
type Entry struct {
	Name string `json:"name"`
	Desc string `json:"desc,omitempty"`
}

//go:embed specs.json
var specsJSON []byte

var (
	specsOnce sync.Once
	specs     map[string]Spec
)

func load() map[string]Spec {
	specsOnce.Do(func() {
		var m map[string]Spec
		if err := json.Unmarshal(specsJSON, &m); err != nil {
			m = map[string]Spec{}
		}
		specs = m
	})
	return specs
}

// Lookup returns the spec of the command name, if there is one.
func Lookup(name string) (Spec, bool) {
	s, ok := load()[name]
	return s, ok
}

// Sub returns the spec of the subcommand name of s.
func (s Spec) Sub(name string) (Spec, bool) {
	sub, ok := s.Subs[name]
	return sub, ok
}

// SubNames returns the names of s's subcommands, sorted.
func (s Spec) SubNames() []string {
	names := make([]string, 0, len(s.Subs))
	for name := range s.Subs {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}