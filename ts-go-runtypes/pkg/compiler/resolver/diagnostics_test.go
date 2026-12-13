package resolver_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// runtypeDiagsOf is the analogue of filterDiagsByFamily for runtype
// diagnostics — keeps the assertions terse without forcing a map lookup
// per test.
func runtypeDiagsOf(diags []diagnostics.Diagnostic) []diagnostics.Diagnostic {
	return filterDiagsByFamily(diags, diagnostics.FamilyRunType)
}

// TestDiag_RunTypeRootThrow_NeverAtRoot_PrepareForJson pins the end-to-end runtype diagnostic flow: a never root
// reaches the prepareForJson unsupported-leaf site and records json-prepare-never-root against the marker call site.
// Dedup is one-per-call-site, not one-per-type-id.
func TestDiag_RunTypeRootThrow_NeverAtRoot_PrepareForJson(t *testing.T) {
	// pj is demand-driven now, so seed it via createJsonEncoderFn(mutate) → [pj].
	const code = `import {createJsonEncoderFn} from '@mionjs/run-types';
export const _ = createJsonEncoderFn<never>(undefined, {strategy: 'mutate'});
`
	r := setupInline(t, map[string]string{"a.ts": code})
	resp := r.Dispatch(protocol.Request{
		Op:                  protocol.OpScanFiles,
		Files:               []string{"a.ts"},
		IncludeEntryModules: true,
	})
	if resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	runtypeDiags := runtypeDiagsOf(resp.Diagnostics)
	if len(runtypeDiags) == 0 {
		t.Fatalf("expected at least one runtype diagnostic, got 0 (%+v)", resp.Diagnostics)
	}
	var found *diagnostics.Diagnostic
	for i := range runtypeDiags {
		if runtypeDiags[i].Code == diagnostics.CodePJNeverRoot {
			found = &runtypeDiags[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("expected a %s diagnostic, got %+v", diagnostics.CodePJNeverRoot, runtypeDiags)
	}
	if found.Severity != diagnostics.SeverityError {
		t.Errorf("severity: got %d want %d", found.Severity, diagnostics.SeverityError)
	}
	if !strings.Contains(found.Site.FilePath, "a.ts") {
		t.Errorf("site filePath: got %q, expected to contain 'a.ts'", found.Site.FilePath)
	}
	if found.Site.StartLine == 0 || found.Site.StartCol == 0 {
		t.Errorf("expected populated line/col, got line=%d col=%d", found.Site.StartLine, found.Site.StartCol)
	}
	if len(found.Args) != 1 || found.Args[0] != "Never" {
		t.Errorf("args: got %v, expected [\"Never\"]", found.Args)
	}
}

// TestDiag_RunTypeRootThrow_FunctionAtRoot_PrepareForJson pins the function-root throw for the prepareForJson family.
func TestDiag_RunTypeRootThrow_FunctionAtRoot_PrepareForJson(t *testing.T) {
	// pj is demand-driven now, so seed it via createJsonEncoderFn(mutate) → [pj].
	const code = `import {createJsonEncoderFn} from '@mionjs/run-types';
export const _ = createJsonEncoderFn<() => void>(undefined, {strategy: 'mutate'});
`
	r := setupInline(t, map[string]string{"f.ts": code})
	resp := r.Dispatch(protocol.Request{
		Op:                  protocol.OpScanFiles,
		Files:               []string{"f.ts"},
		IncludeEntryModules: true,
	})
	if resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	runtypeDiags := runtypeDiagsOf(resp.Diagnostics)
	var found *diagnostics.Diagnostic
	for i := range runtypeDiags {
		if runtypeDiags[i].Code == diagnostics.CodePJFunctionRoot {
			found = &runtypeDiags[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("expected a %s diagnostic, got %+v", diagnostics.CodePJFunctionRoot, runtypeDiags)
	}
}

// TestDiag_PerFamilyPrefix_NeverAtRoot_DistinctCodes: the same throw gets a distinct code per family (json-prepare-clone-never-root, json-restore-never-root),
// so a build log names the family without parsing messages.
func TestDiag_PerFamilyPrefix_NeverAtRoot_DistinctCodes(t *testing.T) {
	// Demand-driven families: mutate seeds pj, clone seeds pjs, the mutate decoder seeds rj.
	const code = `import {createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';
export const _ = createJsonEncoderFn<never>(undefined, {strategy: 'mutate'});
export const _s = createJsonEncoderFn<never>(undefined, {strategy: 'clone'});
export const _d = createJsonDecoderFn<never>(undefined, {strategy: 'mutate'});
`
	r := setupInline(t, map[string]string{"n.ts": code})
	resp := r.Dispatch(protocol.Request{
		Op:                  protocol.OpScanFiles,
		Files:               []string{"n.ts"},
		IncludeEntryModules: true,
	})
	if resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	codes := map[string]bool{}
	for _, d := range runtypeDiagsOf(resp.Diagnostics) {
		codes[d.Code] = true
	}
	for _, expected := range []string{diagnostics.CodePJNeverRoot, diagnostics.CodePJSNeverRoot, diagnostics.CodeRJNeverRoot} {
		if !codes[expected] {
			t.Errorf("expected diagnostic code %s in %v", expected, codes)
		}
	}
}

// TestDiag_PropertyAbsorbsUnsupportedChild pins the v2 property-
// absorption rule: when an interface has an unsupported property
// (Never, Symbol, NonSerializable class, etc.), the property emit
// drops it from the parent's chain rather than propagating CodeNS
// to the root. The rest of the object's validator still works.
func TestDiag_PropertyAbsorbsUnsupportedChild_NeverProp(t *testing.T) {
	// pj is demand-driven now, so seed it via createJsonEncoderFn(mutate) → [pj].
	const code = `import {createJsonEncoderFn} from '@mionjs/run-types';
interface User { name: string; bad: never; }
export const _ = createJsonEncoderFn<User>(undefined, {strategy: 'mutate'});
`
	r := setupInline(t, map[string]string{"u.ts": code})
	resp := r.Dispatch(protocol.Request{
		Op:                  protocol.OpScanFiles,
		Files:               []string{"u.ts"},
		IncludeEntryModules: true,
	})
	if resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	// Absorption means the User root does NOT become alwaysThrow. With the
	// never property dropped, the remaining shape (`name: string`) is
	// JSON-compatible, so the pj entry collapses to the noop short-form,
	// the jeMU composite elides its binding, and the emission prune drops
	// the orphan module entirely — absence of every pj module (and of any
	// 'json-prepare-never-root' alwaysThrow arg in the payload) IS the absorption evidence.
	// An unabsorbed never would instead surface as an emitted alwaysThrow
	// entry referenced by the composite.
	var rootSiteID string
	for _, s := range resp.Sites {
		rootSiteID = s.ID
	}
	if rootSiteID == "" {
		t.Fatalf("expected at least one site for the User marker call")
	}
	if keys := familyEntryKeys(resp, "prepareForJsonMutate"); len(keys) != 0 {
		t.Errorf("the absorbed-to-identity pj entry must be elided + pruned, got %v", keys)
	}
	// The composite (the injected binding) survives as the noop SHORT FORM —
	// every primitive binding elided, so the runtime registers the native
	// JSON.stringify noop — with no alwaysThrow code anywhere in the payload.
	jsonEncoderOp, ok := operations.ByName("jsonEncoder")
	if !ok {
		t.Fatal("jsonEncoder operation missing from the registry")
	}
	rootKey := operations.FnHashFor(jsonEncoderOp, nil, "mutate", false) + "_" + rootSiteID
	userModule := entryModule(resp, rootKey)
	if !strings.Contains(userModule, "'User',,true]") {
		t.Errorf("jeMU composite for the absorbed User must collapse to the noop short form, got: %s", userModule)
	}
	if all := allEntrySources(resp); strings.Contains(all, "'json-prepare-never-root'") {
		t.Errorf("no emitted module may carry the json-prepare-never-root alwaysThrow arg — property absorbs the never child. Got:\n%s", all)
	}
	// A json-prepare-non-data-property-dropped child-position WARNING should fire for the dropped never property
	// — NOT json-prepare-never-root. `never` is directly DataOnly-stripped, so the
	// property is dropped (the object still serializes); an Error would wrongly
	// claim the factory throws at runtime when it serializes fine (F3).
	runtype := runtypeDiagsOf(resp.Diagnostics)
	var drop *diagnostics.Diagnostic
	for i := range runtype {
		if runtype[i].Code == diagnostics.CodePJNonSerializablePropDrop {
			drop = &runtype[i]
			break
		}
	}
	if drop == nil {
		t.Fatalf("expected json-prepare-non-data-property-dropped drop warning for the dropped never property, got %+v", runtype)
	}
	if drop.Severity != diagnostics.SeverityWarning {
		t.Errorf("json-prepare-non-data-property-dropped severity = %v, want Warning (the property silently goes missing)", drop.Severity)
	}
	if want := []string{"bad", "is `never`"}; !slices.Equal(drop.Args, want) {
		t.Errorf("expected args=%v (the dropped property name, then why), got %v", want, drop.Args)
	}
	// json-prepare-never-root must NOT fire — the property is dropped, not failed.
	for i := range runtype {
		if runtype[i].Code == diagnostics.CodePJNeverRoot {
			t.Errorf("json-prepare-never-root (root never error) must not fire for a dropped never property, got %+v", runtype[i])
		}
	}
}

// TestDiag_SymbolUnsupported_PerFamily pins v2's reclassification of
// KindSymbol — `getRunTypeId<symbol>()` produces an alwaysThrow factory
// (or its per-family equivalent code) across every RT family.
func TestDiag_SymbolUnsupported_PerFamily(t *testing.T) {
	// validate seeds `it`; pj / pjs / rj are demand-driven, seeded by mutate, clone and the mutate decoder.
	const code = `import {createValidateFn, createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';
export const _ = createValidateFn<symbol>();
export const _p = createJsonEncoderFn<symbol>(undefined, {strategy: 'mutate'});
export const _s = createJsonEncoderFn<symbol>(undefined, {strategy: 'clone'});
export const _d = createJsonDecoderFn<symbol>(undefined, {strategy: 'mutate'});
`
	r := setupInline(t, map[string]string{"s.ts": code})
	resp := r.Dispatch(protocol.Request{
		Op:                  protocol.OpScanFiles,
		Files:               []string{"s.ts"},
		IncludeEntryModules: true,
	})
	if resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	codes := map[string]bool{}
	for _, d := range runtypeDiagsOf(resp.Diagnostics) {
		codes[d.Code] = true
	}
	// Each family emits its own Symbol-unsupported code.
	for _, want := range []string{diagnostics.CodeVLSymbolRoot, diagnostics.CodePJSymbolRoot, diagnostics.CodePJSSymbolRoot, diagnostics.CodeRJSymbolRoot} {
		if !codes[want] {
			t.Errorf("expected diagnostic %s to fire for symbol at root, got %v", want, codes)
		}
	}
}

// TestDiag_AlwaysThrowEntry_EmbedsRenderedMessage pins the entry-module shape —
// when a root throws, the rendered init() carries the COMPLETE runtime throw
// message (rendered by the Go emitter and embedded in the tuple), not a bare
// code resolved JS-side and not an inline throwing factory body. The Go↔plugin
// wire still carries only the diagnostic code.
func TestDiag_AlwaysThrowEntry_EmbedsRenderedMessage(t *testing.T) {
	// pj is demand-driven now, so seed it via createJsonEncoderFn(mutate) → [pj].
	const code = `import {createJsonEncoderFn} from '@mionjs/run-types';
export const _ = createJsonEncoderFn<never>(undefined, {strategy: 'mutate'});
`
	r := setupInline(t, map[string]string{"n.ts": code})
	resp := r.Dispatch(protocol.Request{
		Op:                  protocol.OpScanFiles,
		Files:               []string{"n.ts"},
		IncludeEntryModules: true,
	})
	if resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	src := familyEntrySources(resp, "prepareForJsonMutate")
	// never under prepareForJson → json-prepare-never-root; leaf kind label "Never".
	wantMessage := "[" + diagnostics.CodePJNeverRoot + "] Type `Never` can never be encoded to JSON — the generated function will always fail."
	if !strings.Contains(src, wantMessage) {
		t.Errorf("expected rendered alwaysThrow message %q embedded in init(), got:\n%s", wantMessage, src)
	}
	if strings.Contains(src, "throw new Error(") {
		t.Errorf("wire format should not embed inline throw bodies, got:\n%s", src)
	}
}

// TestDiag_SilentSkip_FunctionMember pins the Phase 3 silent-skip
// visibility: when an interface has a function-typed member, the RT
// silently drops it from the validator/serializer. The new diagnostic
// surfaces that drop at build time so the user knows e.g. `onClick`
// is not validated. The exact code (validate-function-property-dropped vs validate-method-dropped) depends on whether
// TypeScript parses the member as a method or a property — both flow
// through the same family prefix (IT) so consumers can grep by prefix.
func TestDiag_SilentSkip_FunctionMember_Validate(t *testing.T) {
	const code = `import {createValidateFn} from '@mionjs/run-types';
interface User { name: string; onClick: () => void; }
export const _ = createValidateFn<User>();
`
	r := setupInline(t, map[string]string{"u.ts": code})
	resp := r.Dispatch(protocol.Request{
		Op:                  protocol.OpScanFiles,
		Files:               []string{"u.ts"},
		IncludeEntryModules: true,
	})
	if resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	var found *diagnostics.Diagnostic
	for _, d := range runtypeDiagsOf(resp.Diagnostics) {
		switch d.Code {
		case diagnostics.CodeVLFunctionPropDropped, diagnostics.CodeVLMethodDropped:
			d := d
			found = &d
		}
		if found != nil {
			break
		}
	}
	if found == nil {
		t.Fatalf("expected validate-function-property-dropped or validate-method-dropped diagnostic, got %+v", resp.Diagnostics)
	}
	if found.Severity != diagnostics.SeverityInfo {
		t.Errorf("severity: got %d want %d", found.Severity, diagnostics.SeverityInfo)
	}
	if len(found.Args) != 1 || found.Args[0] != "onClick" {
		t.Errorf("args: got %v, expected [\"onClick\"]", found.Args)
	}
}

// TestDiag_RunTypeFansOutAcrossCallSites pins the per-user-direction
// dedup rule: when N marker calls reference the same RT ID with the
// same problem, emit N diagnostics — one per call site — not one
// shared by them all.
func TestDiag_RunTypeFansOutAcrossCallSites(t *testing.T) {
	// pj is demand-driven; three createJsonEncoderFn(mutate) sites share one `never`
	// id, so the single rendered pj entry fans the json-prepare-never-root diag out to all three.
	const code = `import {createJsonEncoderFn} from '@mionjs/run-types';
export const a = createJsonEncoderFn<never>(undefined, {strategy: 'mutate'});
export const b = createJsonEncoderFn<never>(undefined, {strategy: 'mutate'});
export const c = createJsonEncoderFn<never>(undefined, {strategy: 'mutate'});
`
	r := setupInline(t, map[string]string{"multi.ts": code})
	resp := r.Dispatch(protocol.Request{
		Op:                  protocol.OpScanFiles,
		Files:               []string{"multi.ts"},
		IncludeEntryModules: true,
	})
	if resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	var neverDiags []diagnostics.Diagnostic
	for _, d := range runtypeDiagsOf(resp.Diagnostics) {
		if d.Code == diagnostics.CodePJNeverRoot {
			neverDiags = append(neverDiags, d)
		}
	}
	if len(neverDiags) != 3 {
		t.Fatalf("expected 3 diagnostics (one per call site), got %d (%+v)", len(neverDiags), neverDiags)
	}
	// Each entry has its own distinct line.
	seenLines := map[int]bool{}
	for _, d := range neverDiags {
		seenLines[d.Site.StartLine] = true
	}
	if len(seenLines) != 3 {
		t.Errorf("expected 3 distinct call-site lines, got %d (%v)", len(seenLines), seenLines)
	}
}
