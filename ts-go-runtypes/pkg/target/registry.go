package target

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

// Scope is the builds a workaround applies to.
type Scope string

const (
	// ScopeScriptc applies to the scriptc target only.
	ScopeScriptc Scope = "scriptc"
	// ScopeTyped applies to every typed (`emitMode: 'ts'`) build: typed output is what scriptc builds, whatever the target.
	ScopeTyped Scope = "typed"
	// ScopeAll applies to every build, so typed and plain output keep one shape.
	ScopeAll Scope = "all"
)

// Workaround is one registry entry: a scriptc limit mion works around, and where that work lives.
type Workaround struct {
	ID string `json:"id"`
	// Bug is the upstream bug's repro number (testdata/scriptc-bugs/NN-<id>.ts); 0 for a limit of scriptc's design.
	Bug int `json:"bug"`
	// Capability is the Profile method the workaround drives; empty when only non-Go code works around it.
	Capability string `json:"capability"`
	Scope      Scope  `json:"scope"`
	// ShapesWire marks a workaround that changes what goes on the wire, not only how the code is typed.
	ShapesWire bool `json:"shapesWire"`
	// Fixed turns the workaround off everywhere once a scriptc release fixes the bug.
	Fixed bool `json:"fixed"`
	// Issue is the upstream issue url once filed.
	Issue string `json:"issue"`
	// Why says what scriptc does, in one line.
	Why string `json:"why"`
	// Sites are the non-Go files that work around it; Go sites are the Capability's callers.
	Sites []string `json:"sites"`
	// Pins are the test pins (`<file>:<suite>`) that go once it is fixed.
	Pins []string `json:"pins"`
	// Guide is the "Fails today" cell of the scriptc guide's waiting table, empty when users cannot hit it.
	Guide string `json:"guide"`
}

//go:embed scriptc_workarounds.json
var registryJSON []byte

var registry, registryByID = loadRegistry(registryJSON)

func loadRegistry(raw []byte) ([]Workaround, map[string]Workaround) {
	var entries []Workaround
	if err := json.Unmarshal(raw, &entries); err != nil {
		panic(fmt.Sprintf("target: scriptc_workarounds.json: %v", err))
	}
	byID := make(map[string]Workaround, len(entries))
	for _, entry := range entries {
		if _, dup := byID[entry.ID]; dup {
			panic(fmt.Sprintf("target: duplicate workaround id %q", entry.ID))
		}
		byID[entry.ID] = entry
	}
	return entries, byID
}

// Registry lists every workaround in file order.
func Registry() []Workaround { return append([]Workaround(nil), registry...) }

func mustEntry(id string) Workaround {
	entry, ok := registryByID[id]
	if !ok {
		panic(fmt.Sprintf("target: no workaround %q in scriptc_workarounds.json", id))
	}
	return entry
}
