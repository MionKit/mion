package target

import (
	"fmt"
	"os"
	"reflect"
	"sort"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

const reproDir = "testdata/scriptc-bugs"

// targetFeatures are the Profile's bool methods that are target features, not workarounds.
var targetFeatures = map[string]bool{"BuildsNative": true}

func everyScope() Profile { return MustNew(constants.TargetScriptc, constants.EmitTS, true) }

func TestRegistry_EntriesAreWellFormed(t *testing.T) {
	bugs := map[int]string{}
	for _, entry := range registry {
		if entry.Why == "" {
			t.Errorf("%s: no why", entry.ID)
		}
		if entry.Scope != ScopeScriptc && entry.Scope != ScopeTyped && entry.Scope != ScopeAll {
			t.Errorf("%s: unknown scope %q", entry.ID, entry.Scope)
		}
		if entry.Bug == 0 {
			continue
		}
		if other, dup := bugs[entry.Bug]; dup {
			t.Errorf("bug %d claimed by %s and %s", entry.Bug, other, entry.ID)
		}
		bugs[entry.Bug] = entry.ID
	}
}

func TestRegistry_EveryCapabilityIsAProfileMethodAndBack(t *testing.T) {
	profileType := reflect.TypeOf(Profile{})
	claimed := map[string]bool{}
	for _, entry := range registry {
		if entry.Capability == "" {
			continue
		}
		claimed[entry.Capability] = true
		method, ok := profileType.MethodByName(entry.Capability)
		if !ok {
			t.Errorf("%s: Profile has no method %s", entry.ID, entry.Capability)
			continue
		}
		on := method.Func.Call([]reflect.Value{reflect.ValueOf(everyScope())})[0].Bool()
		off := method.Func.Call([]reflect.Value{reflect.ValueOf(everyScope().WithFixed(entry.ID))})[0].Bool()
		if on == entry.Fixed || off {
			t.Errorf("%s: %s does not read its entry (open=%t, fixed=%t)", entry.ID, entry.Capability, on, off)
		}
	}
	for i := 0; i < profileType.NumMethod(); i++ {
		method := profileType.Method(i)
		returnsBool := method.Type.NumIn() == 1 && method.Type.NumOut() == 1 && method.Type.Out(0).Kind() == reflect.Bool
		if returnsBool && !claimed[method.Name] && !targetFeatures[method.Name] {
			t.Errorf("Profile.%s has no registry entry", method.Name)
		}
	}
}

func TestRegistry_EveryBugHasItsReproAndBack(t *testing.T) {
	want := map[string]bool{}
	for _, entry := range registry {
		if entry.Bug != 0 {
			want[fmt.Sprintf("%02d-%s.ts", entry.Bug, entry.ID)] = true
		}
	}
	files, err := os.ReadDir(reproDir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, file := range files {
		got = append(got, file.Name())
		if !want[file.Name()] {
			t.Errorf("%s/%s has no registry entry", reproDir, file.Name())
		}
		delete(want, file.Name())
	}
	var missing []string
	for name := range want {
		missing = append(missing, name)
	}
	sort.Strings(missing)
	for _, name := range missing {
		t.Errorf("registry bug has no repro %s/%s", reproDir, name)
	}
}

func TestProfile_ScopeDecidesWhereAWorkaroundApplies(t *testing.T) {
	profiles := map[string]Profile{
		"js":       MustNew(constants.TargetJS, constants.EmitCode, false),
		"typed js": MustNew(constants.TargetJS, constants.EmitTS, false),
		"scriptc":  everyScope(),
	}
	for _, tc := range []struct {
		scope      Scope
		capability func(Profile) bool
		wantOn     map[string]bool
	}{
		{ScopeScriptc, Profile.StaticClassHandlers, map[string]bool{"scriptc": true}},
		{ScopeTyped, Profile.CastsStringify, map[string]bool{"typed js": true, "scriptc": true}},
		{ScopeAll, Profile.LooseMixedIndexSignatures, map[string]bool{"js": true, "typed js": true, "scriptc": true}},
	} {
		for name, profile := range profiles {
			if got := tc.capability(profile); got != tc.wantOn[name] {
				t.Errorf("scope %s on %s: got %t", tc.scope, name, got)
			}
		}
	}
	if (Profile{}).Key() != profiles["js"].Key() {
		t.Errorf("the zero Profile must be the js profile: %q vs %q", Profile{}.Key(), profiles["js"].Key())
	}
}

// An all-scope entry can drive a scriptc-only capability: the record rebuild is off for the js and ts emit lanes.
func TestProfile_RecordRebuildIsScriptcOnly(t *testing.T) {
	for name, tc := range map[string]struct {
		profile Profile
		want    bool
	}{
		"js":       {MustNew(constants.TargetJS, constants.EmitCode, false), false},
		"typed js": {MustNew(constants.TargetJS, constants.EmitTS, false), false},
		"scriptc":  {everyScope(), true},
		"fixed":    {everyScope().WithFixed("computed-write-class-dispatch"), false},
	} {
		if got := tc.profile.RebuildsRecordsAsLiterals(); got != tc.want {
			t.Errorf("%s: RebuildsRecordsAsLiterals = %t, want %t", name, got, tc.want)
		}
	}
}

func TestNew_RejectsMixesTheTargetCannotBuild(t *testing.T) {
	for _, tc := range []struct {
		target      constants.Target
		emit        constants.EmitMode
		fixedTuples bool
		wantErr     string
	}{
		{constants.TargetScriptc, constants.EmitBoth, true, `target "scriptc" requires emit-mode "ts", got "both"`},
		{constants.TargetScriptc, constants.EmitTS, false, `target "scriptc" requires fixed-tuples to be enabled`},
		{"wasm", constants.EmitCode, false, `invalid target "wasm" (want js | scriptc)`},
		{constants.TargetJS, constants.EmitTS, true, ""},
		{"", constants.EmitCode, false, ""},
	} {
		_, err := New(tc.target, tc.emit, tc.fixedTuples)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != tc.wantErr {
			t.Errorf("New(%q, %q, %t): got %q, want %q", tc.target, tc.emit, tc.fixedTuples, got, tc.wantErr)
		}
	}
}

func TestProfile_KeyMovesWhenAWorkaroundIsFixed(t *testing.T) {
	if everyScope().Key() == everyScope().WithFixed("typed-set-as-unknown").Key() {
		t.Error("fixing a workaround must move the cache fingerprint")
	}
}

// The bundled client mirror keeps every scriptc-scope workaround, wire-shaping ones included, and drops typed ones.
func TestProfile_ForPlainFunctionsKeepsTheTargetWire(t *testing.T) {
	mirror := MustNew(constants.TargetScriptc, constants.EmitTS, true).ForPlainFunctions()
	for _, entry := range registry {
		if entry.Capability == "" || entry.Fixed {
			continue
		}
		want := entry.Scope != ScopeTyped
		if got := mirror.active(entry.ID); got != want {
			t.Errorf("%s (%s): active = %v, want %v", entry.ID, entry.Scope, got, want)
		}
		if entry.ShapesWire && !mirror.active(entry.ID) {
			t.Errorf("%s shapes the wire but the mirror drops it", entry.ID)
		}
	}
}
