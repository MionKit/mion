package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// compositeBodyFor renders one composite entry's factory body for the given
// tag over a plain object type, returning the cached-args text (which embeds
// the prologue + inner fn in emitMode both).
func compositeBodyFor(t *testing.T, tag string) string {
	t.Helper()
	composite, ok := constants.JsonCompositeByTag(tag)
	if !ok {
		t.Fatalf("unknown composite tag %q", tag)
	}
	runType := &reflection.RunType{ID: "obj1", Kind: reflection.KindObjectLiteral}
	entry := collectJsonCompositeEntry(runType, tag, composite, RenderOpts{EmitMode: constants.EmitBoth}, nil, nil, nil, false)
	if entry == nil {
		t.Fatalf("no composite entry rendered for %q", tag)
	}
	return entry.ArgsText()
}

// The composite prologue binds each primitive with a DIRECT
// `utl.getRT(key).fn` read — no guarded resolver IIFE, no inline
// identity/stringify fallback. Noop primitives register with the family
// noop fn pre-set runtime-side (entryTuple.ts familyMeta) and getRT
// materializes before returning, so the read is always live.
func TestJsonComposite_DirectFnBind_DecoderClone(t *testing.T) {
	body := compositeBodyFor(t, "jdCL")
	rjsKey := operations.PlainHash("restoreFromJsonClone") + "_obj1"
	rjsTypedKey := operations.VariantHash("restoreFromJsonClone", []string{constants.TypedInputOption}) + "_obj1"
	for _, want := range []string{
		"const rjsTypedFn = utl.getRT('" + rjsTypedKey + "').fn",
		"let w;try{w = JSON.parse(s);}catch(e){if(!(e instanceof TypeError))throw e;throw utl.invalidShape(e);}return rjsTypedFn(w);",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("jdCL body missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, rjsKey) || strings.Contains(body, "rjsFn") {
		t.Errorf("jdCL body must not bind the untyped restore fallback:\n%s", body)
	}
	if strings.Contains(body, "e ? e.fn") || strings.Contains(body, "(function(") {
		t.Errorf("jdCL body must carry no guarded resolver IIFE or inline fallback:\n%s", body)
	}
}

// The compact encoder wraps compactForJson (cj) with native JSON.stringify; the compact decoder reads JSON.parse as
// C_<id> into the typed-input compactFromJson (cjr), as the clone decoder does with W_<id>.
func TestJsonComposite_DirectFnBind_CompactEncoder(t *testing.T) {
	body := compositeBodyFor(t, "jeCO")
	cjKey := operations.PlainHash("compactForJson") + "_obj1"
	for _, want := range []string{
		"const cjFn = utl.getRT('" + cjKey + "').fn",
		"return JSON.stringify(cjFn(v));",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("jeCO body missing %q:\n%s", want, body)
		}
	}
}

func TestJsonComposite_DirectFnBind_CompactDecoder(t *testing.T) {
	body := compositeBodyFor(t, "jdCO")
	cjrTypedKey := operations.VariantHash("compactFromJson", []string{constants.TypedInputOption}) + "_obj1"
	for _, want := range []string{
		"const cjrTypedFn = utl.getRT('" + cjrTypedKey + "').fn",
		"let w;try{w = JSON.parse(s);}catch(e){if(!(e instanceof TypeError))throw e;throw utl.invalidShape(e);}return cjrTypedFn(w);",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("jdCO body missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, operations.PlainHash("compactFromJson")+"_obj1") {
		t.Errorf("jdCO body must not bind the untyped restore:\n%s", body)
	}
	tsBody := compositeEntryFor(t, "jdCO", constants.EmitTS, &reflection.RunType{ID: "obj1", Kind: reflection.KindObjectLiteral}, nil).ArgsText()
	if want := "let w: C_obj1;try{w = JSON.parse(s) as C_obj1;}"; !strings.Contains(tsBody, want) {
		t.Errorf("jdCO ts body missing %q:\n%s", want, tsBody)
	}
}

func compositeEntryFor(t *testing.T, tag string, mode constants.EmitMode, runType *reflection.RunType, rendered entrymodules.Graph) *entrymodules.Entry {
	t.Helper()
	return compositeEntryWith(t, tag, RenderOpts{EmitMode: mode}, runType, rendered)
}

func compositeEntryWith(t *testing.T, tag string, opts RenderOpts, runType *reflection.RunType, rendered entrymodules.Graph) *entrymodules.Entry {
	t.Helper()
	composite, ok := constants.JsonCompositeByTag(tag)
	if !ok {
		t.Fatalf("unknown composite tag %q", tag)
	}
	entry := collectJsonCompositeEntry(runType, tag, composite, opts, rendered, nil, nil, false)
	if entry == nil {
		t.Fatalf("no composite entry rendered for %q", tag)
	}
	return entry
}

func TestJsonComposite_DirectFnBind_JsonParse(t *testing.T) {
	cloneCases := []struct {
		tag    string
		primOp string
		wire   string
	}{
		{"jpCL", "parseClone", "W_obj1"},
		{"jpCLS", "parseCloneStrict", "W_obj1"},
		{"jpCLU", "parseCloneUnionKeys", "W_obj1"},
		{"jpCO", "parseCompact", "C_obj1"},
		{"jpCOU", "parseCompactUnionKeys", "C_obj1"},
	}
	for _, tc := range cloneCases {
		bothBody := compositeBodyFor(t, tc.tag)
		primKey := operations.PlainHash(tc.primOp) + "_obj1"
		primTypedKey := operations.VariantHash(tc.primOp, []string{constants.TypedInputOption}) + "_obj1"
		for _, want := range []string{
			"const pTypedFn = utl.getRT('" + primTypedKey + "').fn",
			"let w;try{w = JSON.parse(s);}catch(e){if(!(e instanceof TypeError))throw e;throw utl.invalidShape(e);}return pTypedFn(w);",
		} {
			if !strings.Contains(bothBody, want) {
				t.Errorf("%s both body missing %q:\n%s", tc.tag, want, bothBody)
			}
		}

		runType := &reflection.RunType{ID: "obj1", Kind: reflection.KindObjectLiteral}
		tsEntry := compositeEntryFor(t, tc.tag, constants.EmitTS, runType, nil)
		tsBody := tsEntry.ArgsText()
		for _, want := range []string{
			"const pTypedFn = utl.getRT<(v: " + tc.wire + ") => T_obj1>('" + primTypedKey + "')!.fn",
			"let w: " + tc.wire + ";try{w = JSON.parse(s) as " + tc.wire + ";}catch(e){if(!(e instanceof TypeError))throw e;throw utl.invalidShape(e);}return pTypedFn(w);",
		} {
			if !strings.Contains(tsBody, want) {
				t.Errorf("%s ts body missing %q:\n%s", tc.tag, want, tsBody)
			}
		}
		if strings.Contains(bothBody, primKey) || strings.Contains(tsBody, ": any") {
			t.Errorf("%s body must not bind the untyped parse fallback or annotate any:\n%s", tc.tag, tsBody)
		}
		bothEntry := compositeEntryFor(t, tc.tag, constants.EmitBoth, runType, nil)
		if tsEntry.Args[2] != bothEntry.Args[2] {
			t.Errorf("%s code slot differs between ts and both:\nts:   %s\nboth: %s", tc.tag, tsEntry.Args[2], bothEntry.Args[2])
		}
	}

	plainCases := []struct {
		tag    string
		primOp string
	}{
		{"jpMU", "parseMutate"},
		{"jpMUS", "parseMutateStrict"},
		{"jpMUU", "parseMutateUnionKeys"},
	}
	for _, tc := range plainCases {
		body := compositeBodyFor(t, tc.tag)
		primKey := operations.PlainHash(tc.primOp) + "_obj1"
		for _, want := range []string{
			"const pFn = utl.getRT('" + primKey + "').fn",
			"return pFn(JSON.parse(s));",
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s body missing %q:\n%s", tc.tag, want, body)
			}
		}
		tsBody := compositeEntryFor(t, tc.tag, constants.EmitTS, &reflection.RunType{ID: "obj1", Kind: reflection.KindObjectLiteral}, nil).ArgsText()
		if strings.Contains(tsBody, "as W_obj1") {
			t.Errorf("%s ts body must not emit wire cast:\n%s", tc.tag, tsBody)
		}
	}
}

func TestJsonComposite_JsonParseClone_NoopPrimitiveIsNativeNoop(t *testing.T) {
	rendered := entrymodules.Graph{}
	rendered.Add(&entrymodules.Entry{Key: operations.PlainHash("parseClone") + "_id1", Kind: entrymodules.KindTypeFn, FamilyTag: "prs", IsNoop: true})
	entry := compositeEntryFor(t, "jpCL", constants.EmitTS, &reflection.RunType{ID: "id1", Kind: reflection.KindObjectLiteral}, rendered)
	if !entry.IsNoop || strings.Contains(entry.ArgsText(), "JSON.parse") {
		t.Errorf("jpCL over a noop primitive must be the native noop:\n%s", entry.ArgsText())
	}
}

// Under scriptc a loose root's result cast checks the shape and throws a TypeError.
func TestJsonComposite_LooseRootReadTurnsShapeErrorIntoParseError(t *testing.T) {
	rt := &reflection.RunType{ID: "lr1", Kind: reflection.KindObjectLiteral}
	for _, tag := range []string{"jdMU", "jpMU"} {
		body := compositeEntryFor(t, tag, constants.EmitTS, rt, nil).ArgsText()
		if !strings.Contains(body, `(JSON.parse(s));}catch(e){throw utl.atPath(e,\'$\');}`) {
			t.Errorf("%s must read its loose root through atPath:\n%s", tag, body)
		}
	}
}

func TestJsonComposite_JsonParseClone_SkipsWireCastWhenUnsafe(t *testing.T) {
	// overrideParse<T> accepts arbitrary wire shapes.
	overridden := &reflection.RunType{ID: "ov1", Kind: reflection.KindObjectLiteral, Overrides: map[string]string{"parseClone": "cfn_1"}}
	tsOverridden := compositeEntryFor(t, "jpCL", constants.EmitTS, overridden, nil).ArgsText()
	if strings.Contains(tsOverridden, "as W_ov1") {
		t.Errorf("overridden jpCL must skip wire cast:\n%s", tsOverridden)
	}

	primKey := operations.PlainHash("parseClone") + "_th1"
	rendered := entrymodules.Graph{}
	rendered.Add(&entrymodules.Entry{Key: primKey, Kind: entrymodules.KindTypeFn, FamilyTag: "prs", Throw: &diskcache.CachedDiagnostic{}})
	tsThrows := compositeEntryFor(t, "jpCL", constants.EmitTS, &reflection.RunType{ID: "th1", Kind: reflection.KindNever}, rendered).ArgsText()
	if strings.Contains(tsThrows, "as W_th1") {
		t.Errorf("throwing jpCL must skip wire cast:\n%s", tsThrows)
	}

	// void and undefined have no JSON wire shape.
	for _, rt := range []*reflection.RunType{
		{ID: "vd1", Kind: reflection.KindVoid},
		{ID: "un1", Kind: reflection.KindUndefined},
	} {
		tsBody := compositeEntryFor(t, "jpCL", constants.EmitTS, rt, nil).ArgsText()
		if strings.Contains(tsBody, "as W_"+rt.ID) {
			t.Errorf("%s jpCL must skip wire cast:\n%s", rt.ID, tsBody)
		}
	}
}

// AssertCompositeSoftDeps — the build-time belt for the demand invariant:
// a composite whose primitive never rendered surfaces as an Error diag
// (internal-json-primitive-missing) instead of a runtime `undefined.fn` TypeError.
func TestAssertCompositeSoftDeps_MissingPrimitiveFails(t *testing.T) {
	rjKey := operations.PlainHash("restoreFromJsonMutate") + "_obj1"
	graph := entrymodules.Graph{}
	graph.Add(&entrymodules.Entry{
		Key: "jd1_obj1", Kind: entrymodules.KindTypeFn, FamilyTag: "jdMU",
		Args: []string{"'jd1_obj1'"}, SoftDeps: []string{rjKey},
	})
	var sink []diagnostics.Diagnostic
	AssertCompositeSoftDeps(graph, nil, &sink)
	if len(sink) != 1 || sink[0].Code != diagnostics.CodeCompositeMissingPrimitive {
		t.Fatalf("expected one %s diagnostic, got %+v", diagnostics.CodeCompositeMissingPrimitive, sink)
	}
	if sink[0].Severity != diagnostics.SeverityError {
		t.Fatalf("invariant breach must be Error severity, got %v", sink[0].Severity)
	}
	// The offending type id (`obj1`, split off the composite key) rides as the
	// third arg so a breach names the type even without a resolvable site.
	if len(sink[0].Args) != 3 || sink[0].Args[2] != "obj1" {
		t.Fatalf("expected type-id arg `obj1`, got args %v", sink[0].Args)
	}
	if sink[0].Site.FilePath != "" {
		t.Fatalf("nil provenance must yield a file-less diagnostic, got site %+v", sink[0].Site)
	}

	// With provenance, the breach fans out one diagnostic per demanding call
	// site — anchored at the user's createJsonDecoderFn so it's reproducible.
	provenance := map[string][]diagnostics.Site{
		ProvenanceKey("obj1", "jdMU"): {
			{FilePath: "a.ts", StartLine: 3, StartCol: 11},
			{FilePath: "b.ts", StartLine: 7, StartCol: 5},
		},
	}
	sink = nil
	AssertCompositeSoftDeps(graph, provenance, &sink)
	if len(sink) != 2 {
		t.Fatalf("expected one diagnostic per demanding site (2), got %d: %+v", len(sink), sink)
	}
	for _, d := range sink {
		if d.Site.FilePath == "" || d.Site.StartLine == 0 {
			t.Errorf("provenance site must populate file:line, got %+v", d.Site)
		}
	}

	// Present primitive (even a noop short-form entry) satisfies the assert.
	graph.Add(&entrymodules.Entry{Key: rjKey, Kind: entrymodules.KindTypeFn, FamilyTag: "rj", Args: []string{"'" + rjKey + "'"}})
	sink = nil
	AssertCompositeSoftDeps(graph, nil, &sink)
	if len(sink) != 0 {
		t.Fatalf("present primitive must not diag, got %+v", sink)
	}

	// A KindMissing stub registers NOTHING at runtime — still a breach.
	graph2 := entrymodules.Graph{}
	graph2.Add(&entrymodules.Entry{
		Key: "jd1_obj2", Kind: entrymodules.KindTypeFn, FamilyTag: "jdMU",
		Args: []string{"'jd1_obj2'"}, SoftDeps: []string{"stub1"},
	})
	graph2.Add(&entrymodules.Entry{Key: "stub1", Kind: entrymodules.KindMissing})
	sink = nil
	AssertCompositeSoftDeps(graph2, nil, &sink)
	if len(sink) != 1 {
		t.Fatalf("KindMissing stub dep must diag, got %+v", sink)
	}
}

// scriptc refuses to read a void-typed call's result, so a void root's primitive lookups return `undefined`.
func TestJsonComposite_VoidRootLookupReturnsUndefined(t *testing.T) {
	root := &reflection.RunType{ID: "vd2", Kind: reflection.KindVoid}
	for tag, primOp := range map[string]string{"jdMU": "restoreFromJsonMutate", "jdCO": "compactFromJson", "jdCL": "restoreFromJsonClone"} {
		rendered := entrymodules.Graph{}
		rendered.Add(&entrymodules.Entry{Key: operations.PlainHash(primOp) + "_vd2", Kind: entrymodules.KindTypeFn})
		tsBody := compositeEntryFor(t, tag, constants.EmitTS, root, rendered).ArgsText()
		if !strings.Contains(tsBody, ") => undefined>(") || strings.Contains(tsBody, "=> T_vd2>(") {
			t.Errorf("%s void root lookup must return undefined:\n%s", tag, tsBody)
		}
	}
}

// TestJsonComposite_CircularEncoderTakesLooseRoot: an armed cycle guard keeps the encoder's root untyped, so scriptc
// passes the caller's object itself and the identity check still sees the cycle.
func TestJsonComposite_CircularEncoderTakesLooseRoot(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	pName := &reflection.RunType{ID: "pName", Kind: reflection.KindProperty, Name: "name", IsSafeName: true, Child: makeRef("str")}
	pNext := &reflection.RunType{ID: "pNext", Kind: reflection.KindProperty, Name: "next", IsSafeName: true, Optional: true, Child: makeRef("node")}
	node := &reflection.RunType{ID: "node", Kind: reflection.KindObject, IsCircular: true, Children: []*reflection.RunType{makeRef("pName"), makeRef("pNext")}}
	composite, _ := constants.JsonCompositeByTag("jeCL")
	entry := collectJsonCompositeEntry(node, "jeCL", composite, RenderOpts{EmitMode: constants.EmitTS, Profile: typedProfile(false)}, entrymodules.Graph{}, refTableOf(str, pName, pNext, node), nil, true)
	body := entry.ArgsText()
	if !strings.Contains(body, "(v: any): string | undefined{const cyR=") {
		t.Errorf("circular encoder must take v: any:\n%s", body)
	}
}

// SC3001: scriptc won't stringify a type a subtype with a function field was stored as; a TS-only cast avoids it.
func TestJsonComposite_EncoderStringifiesThroughUnknownCast(t *testing.T) {
	root := &reflection.RunType{ID: "obj1", Kind: reflection.KindObjectLiteral}
	for tag, primOp := range map[string]string{"jeCL": "prepareForJsonClone", "jeMU": "prepareForJsonMutate", "jeCO": "compactForJson"} {
		rendered := entrymodules.Graph{}
		rendered.Add(&entrymodules.Entry{Key: operations.PlainHash(primOp) + "_obj1", Kind: entrymodules.KindTypeFn})
		tsBody := compositeEntryWith(t, tag, RenderOpts{EmitMode: constants.EmitTS, Profile: typedProfile(false)}, root, rendered).ArgsText()
		if !strings.Contains(tsBody, "return (JSON.stringify as (x: unknown) => string)(") {
			t.Errorf("%s must stringify through the unknown cast:\n%s", tag, tsBody)
		}
		if !strings.Contains(tsBody, "(v){return JSON.stringify(") {
			t.Errorf("%s plain JS must call JSON.stringify directly:\n%s", tag, tsBody)
		}
	}
}

// The cast slows encoding, so a root the resolver proved plain, and plain JS, stringify directly.
func TestJsonComposite_PlainEncoderStringifiesWithoutCast(t *testing.T) {
	root := &reflection.RunType{ID: "obj1", Kind: reflection.KindObjectLiteral}
	cases := map[string]RenderOpts{
		"plain root": {EmitMode: constants.EmitTS, Profile: typedProfile(false), PlainStringifyIDs: map[string]bool{"obj1": true}},
	}
	for name, opts := range cases {
		rendered := entrymodules.Graph{}
		rendered.Add(&entrymodules.Entry{Key: operations.PlainHash("prepareForJsonClone") + "_obj1", Kind: entrymodules.KindTypeFn})
		tsBody := compositeEntryWith(t, "jeCL", opts, root, rendered).ArgsText()
		if strings.Contains(tsBody, "as (x: unknown) => string") || !strings.Contains(tsBody, "return JSON.stringify(pjsFn(v))") {
			t.Errorf("%s must stringify directly:\n%s", name, tsBody)
		}
	}
}

// A void root's `[undefined]` wrap holds no data type, and an `unknown` cast would make scriptc build it dynamic.
func TestJsonComposite_VoidRootEncoderStringifiesWithoutCast(t *testing.T) {
	root := &reflection.RunType{ID: "vd3", Kind: reflection.KindVoid}
	rendered := entrymodules.Graph{}
	rendered.Add(&entrymodules.Entry{Key: operations.PlainHash("prepareForJsonClone") + "_vd3", Kind: entrymodules.KindTypeFn})
	tsBody := compositeEntryWith(t, "jeCL", RenderOpts{EmitMode: constants.EmitTS, Profile: typedProfile(false)}, root, rendered).ArgsText()
	if strings.Contains(tsBody, "as (x: unknown) => string") || !strings.Contains(tsBody, "return JSON.stringify([") {
		t.Errorf("void root encoder must stringify its wrap directly:\n%s", tsBody)
	}
}

// A string-keyed and a template-keyed record both encode through their typed wire.
func TestJsonComposite_RecordEncoderTypes(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	dat := &reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	tpl := &reflection.RunType{ID: "tpl", Kind: reflection.KindTemplateLiteral}
	cases := []struct{ index, param, lookup string }{
		{"str", "(v: T_recstr): string | undefined{", "getRT<(v: T_recstr) => W_recstr>("},
		{"tpl", "(v: T_rectpl): string | undefined{", "getRT<(v: T_rectpl) => W_rectpl>("},
	}
	composite, _ := constants.JsonCompositeByTag("jeCL")
	for _, tc := range cases {
		record := &reflection.RunType{ID: "rec" + tc.index, Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
			{Kind: reflection.KindIndexSignature, Index: makeRef(tc.index), Child: makeRef("dat")},
		}}
		rendered := entrymodules.Graph{}
		rendered.Add(&entrymodules.Entry{Key: operations.PlainHash("prepareForJsonClone") + "_" + record.ID, Kind: entrymodules.KindTypeFn})
		opts := RenderOpts{EmitMode: constants.EmitTS, Profile: typedProfile(false)}
		body := collectJsonCompositeEntry(record, "jeCL", composite, opts, rendered, refTableOf(str, dat, tpl, record), nil, false).ArgsText()
		if !strings.Contains(body, tc.param) || !strings.Contains(body, tc.lookup) {
			t.Errorf("%s record: want %q and %q:\n%s", tc.index, tc.param, tc.lookup, body)
		}
	}
}

// jeCO reads the compact primitive's Throw, never the clone one: only a throwing compactForJson types the root `=> never`.
func TestJsonComposite_CompactEncoderReadsCompactThrow(t *testing.T) {
	root := &reflection.RunType{ID: "th2", Kind: reflection.KindObjectLiteral}
	for _, tc := range []struct {
		throwOp string
		never   bool
	}{{"compactForJson", true}, {"prepareForJsonClone", false}} {
		rendered := entrymodules.Graph{}
		for _, primOp := range []string{"compactForJson", "prepareForJsonClone"} {
			entry := &entrymodules.Entry{Key: operations.PlainHash(primOp) + "_th2", Kind: entrymodules.KindTypeFn}
			if primOp == tc.throwOp {
				entry.Throw = &diskcache.CachedDiagnostic{}
			}
			rendered.Add(entry)
		}
		tsBody := compositeEntryWith(t, "jeCO", RenderOpts{EmitMode: constants.EmitTS, Profile: typedProfile(false)}, root, rendered).ArgsText()
		if got := strings.Contains(tsBody, "=> never>"); got != tc.never {
			t.Errorf("%s throws: `=> never` = %v, want %v:\n%s", tc.throwOp, got, tc.never, tsBody)
		}
	}
}
