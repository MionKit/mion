// Package target answers what the compile target can do. Emitters ask a Profile about a capability, never which
// target they build for; each capability that exists because of a scriptc limit is a registry entry
// (scriptc_workarounds.json) naming its upstream bug, so marking the entry fixed removes the workaround everywhere.
package target

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

// Profile is decided once per compile from the target and its options. The zero value is the js target, untyped.
type Profile struct {
	scriptc bool
	typed   bool
	// fixed holds the registry ids treated as fixed on top of the registry's own `fixed` flag (tests only).
	fixed map[string]bool
}

// New builds the profile, rejecting option mixes the target cannot build.
func New(compileTarget constants.Target, emitMode constants.EmitMode, fixedTuples bool) (Profile, error) {
	if !compileTarget.Valid() {
		return Profile{}, fmt.Errorf("invalid target %q (want js | scriptc)", compileTarget)
	}
	if compileTarget.IsScriptc() {
		if !emitMode.EmitsTypes() {
			return Profile{}, fmt.Errorf("target %q requires emit-mode %q, got %q", constants.TargetScriptc, constants.EmitTS, emitMode)
		}
		if !fixedTuples {
			return Profile{}, fmt.Errorf("target %q requires fixed-tuples to be enabled", constants.TargetScriptc)
		}
	}
	return Profile{scriptc: compileTarget.IsScriptc(), typed: emitMode.EmitsTypes()}, nil
}

// TypedOutput serves code with no session (static signature tables): typed-scope workarounds match every typed build.
func TypedOutput() Profile { return MustNew(constants.TargetJS, constants.EmitTS, false) }

// MustNew is New for option mixes known to be valid.
func MustNew(compileTarget constants.Target, emitMode constants.EmitMode, fixedTuples bool) Profile {
	profile, err := New(compileTarget, emitMode, fixedTuples)
	if err != nil {
		panic(err)
	}
	return profile
}

// ForPlainFunctions keeps the target's workarounds for the plain JS client mirror, so it speaks the build's wire.
func (profile Profile) ForPlainFunctions() Profile {
	profile.typed = false
	return profile
}

// WithFixed treats the given registry ids as fixed upstream, so a test can show each workaround leaves.
func (profile Profile) WithFixed(ids ...string) Profile {
	fixed := map[string]bool{}
	for id := range profile.fixed {
		fixed[id] = true
	}
	for _, id := range ids {
		mustEntry(id)
		fixed[id] = true
	}
	profile.fixed = fixed
	return profile
}

// WithEveryFixed treats every registry entry as fixed upstream, so a test can show nothing depends on one.
func (profile Profile) WithEveryFixed() Profile {
	for _, entry := range registry {
		profile = profile.WithFixed(entry.ID)
	}
	return profile
}

// Key spells the profile for the disk-cache fingerprint.
func (profile Profile) Key() string {
	var active []string
	for _, entry := range registry {
		if profile.active(entry.ID) {
			active = append(active, entry.ID)
		}
	}
	sort.Strings(active)
	return fmt.Sprintf("scriptc=%t typed=%t active=%s", profile.scriptc, profile.typed, strings.Join(active, ","))
}

// active reports whether the workaround applies to this profile.
func (profile Profile) active(id string) bool {
	entry := mustEntry(id)
	if entry.Fixed || profile.fixed[id] {
		return false
	}
	switch entry.Scope {
	case ScopeScriptc:
		return profile.scriptc
	case ScopeTyped:
		return profile.typed
	default:
		return true
	}
}

// BuildsNative reports the scriptc target: a target feature, not a workaround, so it has no registry entry.
func (profile Profile) BuildsNative() bool { return profile.scriptc }
