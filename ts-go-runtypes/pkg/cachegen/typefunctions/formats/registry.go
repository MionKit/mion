// Package formats is the Go-side registry of TypeFormat emitters: each format registers an Emitter from
// its own init(), and the host rt-fn emitters call Lookup at compile time to splice the per-format JS in.
// Kept in lock-step with the JS side by convention: every format ships a Go file under this subtree AND a
// JS format type under `@mionjs/run-types/formats`, under the same name.
package formats

import (
	"sort"
	"sync"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsengine"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// PatternGenFailure is why the resolver's pattern-sample pass could not generate samples for a pattern.
type PatternGenFailure struct {
	// Reason is the engine's own explanation; "" means no failure recorded.
	Reason string
	// TimedOut marks a draw that ran out of the sidecar's match budget, retry included.
	// That verdict is the build host's load as much as the pattern, so the emitter raises the transient
	// format-pattern-timeout instead of format-sample-generation-failed and the entry stays out of the disk cache.
	TimedOut bool
}

// EmitContext is the part of typefns.EmitContext format emitters need, defined here to avoid an import cycle.
type EmitContext interface {
	// AddPureFnDependency records the pure-fn id the emitted body will reach via `utl.getPureFn('<id>')`.
	AddPureFnDependency(id string)

	// UsePureFn is the single choke point for referencing a pure fn: it records the dependency and hoists one lookup.
	UsePureFn(id string) *codenode.Node

	// Hoist adds a fresh-named `const` to the factory's prologue, run once per factory; a nil build hoists nothing.
	// key names all the line depends on: a second use gets the first line, unbuilt. "" shares nothing.
	Hoist(prefix, key string, build func() *codenode.Node) *codenode.Node

	// EmitDiagnostic reports at every call site of the current root RunType; the walker dedupes per code per walk.
	EmitDiagnostic(code string, args ...string)

	// JSEngine runs pattern checks (the sidecar under node/bun, the host under WASM): samples must satisfy the JS validator.
	// nil (tests, engine not configured) counts as an engine error: callers emit the missing-runtime diagnostic.
	JSEngine() jsengine.Engine

	// PatternSampleCount / PatternGenFailure mirror the resolver's mockSample generation state.
	// They tell "generation disabled" (count 0) from "generation failed" for a sample-less pattern.
	PatternSampleCount() int
	PatternGenFailure(source, flags string) PatternGenFailure

	// NextLocalVar returns a fresh, collision-free local identifier.
	NextLocalVar(prefix string) string

	// EmitsTypes reports typed output, where every parameter names its type.
	EmitsTypes() bool
}

// TypedUniqueItems is an OPTIONAL EmitContext capability: the scriptc typed uniqueItems check, or nil to keep the pure fn,
// and the argument that pure fn then takes.
type TypedUniqueItems interface {
	TypedUniqueItemsCheck(v *codenode.Accessor) *codenode.Node
	UniqueItemsHelperArg(v *codenode.Accessor) *codenode.Node
}

// FormatOwner is an OPTIONAL EmitContext capability: the type id of the node whose format is being emitted.
type FormatOwner interface {
	FormatOwnerID() string
}

// UnsetNames is an OPTIONAL EmitContext capability: properties whose own `undefined` is a missing key.
type UnsetNames interface {
	UnsetNames() []string
}

// Emitter is the per-format hook surface; nil from an emit method falls back to the base-kind emit.
// Name and Kind form the registry key.
type Emitter interface {
	// Name returns the canonical format name, matching FormatAnnotation.Name on RunTypes that dispatch here.
	Name() string

	// Kind is the base ReflectionKind this format wraps; Lookup rejects a host RunType of another kind.
	Kind() reflection.ReflectionKind

	// EmitValidateCheck returns a JS expression (no `return`) that is true when v satisfies annotation.Params.
	EmitValidateCheck(annotation *reflection.FormatAnnotation, v *codenode.Accessor, ctx EmitContext) *codenode.Node

	// EmitValidationErrorsCheck returns a JS statement pushing a TypeFormatError onto errorsArr when v fails.
	EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, v, path, errorsArr *codenode.Accessor, ctx EmitContext) *codenode.Node

	// ErrorKeys returns every formatPath key this format's errors can push, sorted, no duplicates.
	// A test checks it both ways against the errors pushed over the format's samples.
	ErrorKeys() []string
}

// ParamValidator is an OPTIONAL Emitter capability for formats with build-time param invariants.
// It runs AOT in place of the JS-side `validateParams` throw; the host emits one CodeFMTInvalidParams
// diagnostic per returned message.
type ParamValidator interface {
	ValidateParams(annotation *reflection.FormatAnnotation) []string
}

// FormatTransformer is an OPTIONAL Emitter capability: a format that doesn't implement it is identity.
// Kept off Emitter so adding a transform to one format forces no no-op method on the rest.
type FormatTransformer interface {
	// EmitFormatTransform returns a JS EXPRESSION transforming v, nil for identity.
	EmitFormatTransform(annotation *reflection.FormatAnnotation, v *codenode.Accessor, ctx EmitContext) *codenode.Node
}

// Mocker is an OPTIONAL Emitter capability: without it, the runtime walker mocks every type that holds the format.
type Mocker interface {
	// EmitMock returns a JS EXPRESSION that draws as the walker's built-in mock does; false: its rules cannot be read.
	// call is the node's mock context.
	EmitMock(annotation *reflection.FormatAnnotation, call *codenode.Accessor, ctx EmitContext) (*codenode.Node, bool)
}

var (
	registryMu sync.RWMutex
	registry   = map[registryKey]Emitter{}
)

type registryKey struct {
	kind reflection.ReflectionKind
	name string
}

// Register adds an Emitter to the global table, called from a per-format file's init().
// Re-registering the same (kind, name) pair panics: two emitters claiming one format is always a bug.
func Register(emitter Emitter) {
	key := registryKey{kind: emitter.Kind(), name: emitter.Name()}
	registryMu.Lock()
	defer registryMu.Unlock()
	if _, exists := registry[key]; exists {
		panic("formats.Register: duplicate emitter for " + key.name)
	}
	registry[key] = emitter
}

// Lookup returns the Emitter registered for (kind, name).
// A missing entry is NOT an error: host emitters fall back to the kind-default validation.
func Lookup(kind reflection.ReflectionKind, name string) (Emitter, bool) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	emitter, ok := registry[registryKey{kind: kind, name: name}]
	return emitter, ok
}

// Knows reports a name registered for any kind.
func Knows(name string) bool {
	registryMu.RLock()
	defer registryMu.RUnlock()
	for key := range registry {
		if key.name == name {
			return true
		}
	}
	return false
}

// LookupForRunType finds nothing for a refused format: each call that names it reports it (siteFormatDiagnostics).
func LookupForRunType(rt *reflection.RunType) (Emitter, bool) {
	if rt == nil || rt.FormatAnnotation == nil || rt.FormatAnnotation.Refused() != "" {
		return nil, false
	}
	kind := rt.Kind
	if kind == reflection.KindTemplateLiteral {
		kind = reflection.KindString
	}
	return Lookup(kind, rt.FormatAnnotation.Name)
}

// Registered returns a fresh snapshot of every registered Emitter, sorted by Kind then Name so enumeration
// is deterministic; cmd/gen-type-formats emits the TS metadata table off it. Never on a hot path.
func Registered() []Emitter {
	registryMu.RLock()
	defer registryMu.RUnlock()
	out := make([]Emitter, 0, len(registry))
	for _, emitter := range registry {
		out = append(out, emitter)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind() != out[j].Kind() {
			return out[i].Kind() < out[j].Kind()
		}
		return out[i].Name() < out[j].Name()
	})
	return out
}
