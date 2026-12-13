package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// F3: align property-position DataOnly handling to the oracle (and DataOnly<T>),
// uniformly across validate, validationErrors, and the six serialization families.
//
//   - A property whose VALUE is DIRECTLY DataOnly-stripped (symbol / function /
//     Promise / never / non-serializable native) is DROPPED so the surrounding
//     object still serializes — `DataOnly<{a: symbol}>` = `{}`. The drop is a
//     child-position WARNING (`-non-data-property-dropped`, or `-function-property-dropped` for function-valued props), never an
//     Error: "Error" means "throws at runtime", and the object serializes fine.
//   - A property whose value holds non-data deeper inside (symbol[],
//     Map<string,symbol>, a tuple with a stripped slot) is dropped the same way,
//     though DataOnly keeps it (`{a: never[]}`): the encoders never write it.
//   - An object whose EVERY member is dropped holds no data: at the root the
//     family alwaysThrows with its `-all-members-skipped-root` error.
//
// Before the fix the absorb path emitted the ROOT error code (via DiagCodeForLeaf)
// for a dropped property — severity wrong — AND absorbed the structural case —
// behavior wrong — while prepareForJsonClone instead FAILED the directly-stripped
// case. Three disagreements the non-data fuzz lane surfaced.

func mkPromise() *reflection.RunType {
	return &reflection.RunType{ID: "prm", Kind: reflection.KindPromise}
}
func mkNonSerNative() *reflection.RunType {
	return &reflection.RunType{ID: "nsv", Kind: reflection.KindClass, SubKind: reflection.SubKindNonSerializable}
}

// objWithProp builds `{a: <value>}` (id "obj") plus any extra decls the value
// references. `optional` toggles the property's `?`.
func objWithProp(value *reflection.RunType, optional bool, extra ...*reflection.RunType) protocol.Dump {
	propA := &reflection.RunType{ID: "pa", Kind: reflection.KindPropertySignature, Name: "a", Optional: optional, Child: makeRef(value.ID)}
	obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pa")}}
	return protocol.Dump{RunTypes: append([]*reflection.RunType{value, propA, obj}, extra...)}
}

// objWithDroppedProp is objWithProp plus a `keep: number` sibling, so dropping `a` leaves the object some data.
func objWithDroppedProp(value *reflection.RunType, optional bool, extra ...*reflection.RunType) protocol.Dump {
	dump := objWithProp(value, optional, extra...)
	keepNum := &reflection.RunType{ID: "keepNum", Kind: reflection.KindNumber}
	keep := &reflection.RunType{ID: "pkeep", Kind: reflection.KindPropertySignature, Name: "keep", Child: makeRef("keepNum")}
	for _, node := range dump.RunTypes {
		if node.ID == "obj" {
			node.Children = append(node.Children, makeRef("pkeep"))
		}
	}
	dump.RunTypes = append(dump.RunTypes, keepNum, keep)
	return dump
}

// objFactoryIsAlwaysThrow reports whether the object entry rendered as an
// alwaysThrow tuple (`_obj','objectLiteral',,,,,,'<message>'` — typeName then
// five holes for code/isNoop/rtDeps/pureFnDeps/createRTFn, then the quoted
// message) rather than a real factory body (whose code slot holds a body
// string) or a noop (`,,true`). Mirrors the detector in
// callable_interface_dataonly_test.go.
func objFactoryIsAlwaysThrow(rendered string) bool {
	return strings.Contains(rendered, "_obj','objectLiteral',,,,,,'")
}

// allSerdeFamilies — validate + validationErrors + the four JSON serialization families.
var allSerdeFamilies = []string{
	"validate", "validationErrors", "prepareForJsonMutate", "prepareForJsonClone",
	"restoreFromJsonMutate", "restoreFromJsonClone",
}

// nonSerPropDropCodes maps each family to its `-non-data-property-dropped`
// Warning (function-valued props use `-function-property-dropped`, see the function test).
var nonSerPropDropCodes = map[string]string{
	"validate":              diagnostics.CodeVLNonSerializablePropDrop,
	"validationErrors":      diagnostics.CodeVENonSerializablePropDrop,
	"prepareForJsonMutate":  diagnostics.CodePJNonSerializablePropDrop,
	"prepareForJsonClone":   diagnostics.CodePJSNonSerializablePropDrop,
	"restoreFromJsonMutate": diagnostics.CodeRJNonSerializablePropDrop,
	"restoreFromJsonClone":  diagnostics.CodeRJNonSerializablePropDrop,
}

// symbolRootCodes maps each family to the symbol root-position Error its
// alwaysThrow factory carries (symbol[] reaches a symbol leaf in a propagating
// array-element slot).
var symbolRootCodes = map[string]string{
	"validate":              diagnostics.CodeVLSymbolRoot,
	"validationErrors":      diagnostics.CodeVESymbolRoot,
	"prepareForJsonMutate":  diagnostics.CodePJSymbolRoot,
	"prepareForJsonClone":   diagnostics.CodePJSSymbolRoot,
	"restoreFromJsonMutate": diagnostics.CodeRJSymbolRoot,
	"restoreFromJsonClone":  diagnostics.CodeRJSymbolRoot,
}

// functionPropDropCodes maps each family to its `-function-property-dropped` Warning,
// never `-non-data-property-dropped`.
var functionPropDropCodes = map[string]string{
	"validate":              diagnostics.CodeVLFunctionPropDropped,
	"validationErrors":      diagnostics.CodeVEFunctionPropDropped,
	"prepareForJsonMutate":  diagnostics.CodePJFunctionPropDropped,
	"prepareForJsonClone":   diagnostics.CodePJSFunctionPropDropped,
	"restoreFromJsonMutate": diagnostics.CodeRJFunctionPropDropped,
	"restoreFromJsonClone":  diagnostics.CodeRJFunctionPropDropped,
}

// A directly-stripped property value (symbol / Promise / non-serializable native)
// is DROPPED across every family: the object renders a real factory (never
// alwaysThrow), the drop is a child-position Warning (`-non-data-property-dropped`), and NO Error fires.
func TestF3_DirectlyStrippedPropertyDrops(t *testing.T) {
	cases := map[string]func() *reflection.RunType{
		"symbol":           mkSym,
		"Promise":          mkPromise,
		"non-serializable": mkNonSerNative,
	}
	for _, optional := range []bool{false, true} {
		for name, mk := range cases {
			for _, fam := range allSerdeFamilies {
				dump := objWithDroppedProp(mk(), optional)
				out, sink := renderWithDiag(t, dump, fam, "obj")
				if objFactoryIsAlwaysThrow(out) {
					t.Errorf("[%s/%s optional=%v] a %s-valued property must drop (object serializes), not alwaysThrow; got:\n%s", fam, name, optional, name, out)
				}
				got, ok := findCode(sink, nonSerPropDropCodes[fam])
				if !ok {
					t.Errorf("[%s/%s optional=%v] expected drop warning %s; sink=%+v", fam, name, optional, nonSerPropDropCodes[fam], sink)
					continue
				}
				if got.Severity != diagnostics.SeverityWarning {
					t.Errorf("[%s/%s optional=%v] %s severity = %v, want Warning", fam, name, optional, nonSerPropDropCodes[fam], got.Severity)
				}
				// A clean drop never carries an Error-severity diagnostic.
				for _, d := range sink {
					if d.Severity == diagnostics.SeverityError {
						t.Errorf("[%s/%s optional=%v] a dropped property must not emit an Error diagnostic, got %s", fam, name, optional, d.Code)
					}
				}
			}
		}
	}
}

// The surrounding object still serializes its data props: `{good: bigint; bad:
// symbol}` drops `bad` and keeps `good`. The rendered factory must reference
// `good` and must not alwaysThrow. `good` is a bigint (not a string) so every
// family — including prepareForJson / restoreFromJsonMutate, which no-op a string —
// emits a real `good` transform.
func TestF3_DroppedPropertyKeepsSiblings(t *testing.T) {
	bigint := &reflection.RunType{ID: "big", Kind: reflection.KindBigInt}
	sym := mkSym()
	good := &reflection.RunType{ID: "pg", Kind: reflection.KindPropertySignature, Name: "good", Child: makeRef("big")}
	bad := &reflection.RunType{ID: "pb", Kind: reflection.KindPropertySignature, Name: "bad", Child: makeRef("sym")}
	obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pg"), makeRef("pb")}}
	dump := protocol.Dump{RunTypes: []*reflection.RunType{bigint, sym, good, bad, obj}}

	for _, fam := range allSerdeFamilies {
		out := renderModule(t, dump, fam)
		if objFactoryIsAlwaysThrow(out) {
			t.Errorf("[%s] `{good: string; bad: symbol}` must drop bad and serialize good, not alwaysThrow; got:\n%s", fam, out)
		}
		if !strings.Contains(out, "good") {
			t.Errorf("[%s] the surviving `good` property must be referenced in the factory; got:\n%s", fam, out)
		}
	}
}

// A property whose value holds a symbol deeper inside (symbol[]) is dropped with the `-non-data-property-dropped`
// warning, like `{a: symbol}`; no root error fires. Map<string,symbol> / Set<symbol> / `[number, symbol]` behave the same.
func TestF3_NestedNonDataPropertyDrops(t *testing.T) {
	for _, fam := range allSerdeFamilies {
		symArr := &reflection.RunType{ID: "sarr", Kind: reflection.KindArray, Child: makeRef("sym")}
		dump := objWithDroppedProp(symArr, false, mkSym())
		out, sink := renderWithDiag(t, dump, fam, "obj")
		if objFactoryIsAlwaysThrow(out) {
			t.Errorf("[%s] `{keep: number, a: symbol[]}` must drop a and serialize, not alwaysThrow; got:\n%s", fam, out)
		}
		if _, ok := findCode(sink, nonSerPropDropCodes[fam]); !ok {
			t.Errorf("[%s] want the drop warning %s; sink=%+v", fam, nonSerPropDropCodes[fam], sink)
		}
		if _, ok := findCode(sink, symbolRootCodes[fam]); ok {
			t.Errorf("[%s] a dropped property must not report the root error %s; sink=%+v", fam, symbolRootCodes[fam], sink)
		}
	}
}

// An index signature whose value holds a symbol deeper inside is dropped with the same note, naming the signature
// as written and why: `{label: string; [key: number]: symbol[]}`.
func TestF3_NestedNonDataIndexSignatureDrops(t *testing.T) {
	for _, fam := range allSerdeFamilies {
		num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
		str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
		symArr := &reflection.RunType{ID: "sarr", Kind: reflection.KindArray, Child: makeRef("sym")}
		label := &reflection.RunType{ID: "pl", Kind: reflection.KindPropertySignature, Name: "label", Child: makeRef("str")}
		index := &reflection.RunType{ID: "ix", Kind: reflection.KindIndexSignature, Index: makeRef("num"), Child: makeRef("sarr")}
		obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pl"), makeRef("ix")}}
		dump := protocol.Dump{RunTypes: []*reflection.RunType{num, str, mkSym(), symArr, label, index, obj}}
		out, sink := renderWithDiag(t, dump, fam, "obj")
		if objFactoryIsAlwaysThrow(out) {
			t.Errorf("[%s] the object keeps `label` and must not alwaysThrow; got:\n%s", fam, out)
		}
		got, ok := findCode(sink, nonSerPropDropCodes[fam])
		if !ok {
			t.Errorf("[%s] want the drop warning %s; sink=%+v", fam, nonSerPropDropCodes[fam], sink)
			continue
		}
		if want := []string{"[key: number]", "holds a symbol"}; strings.Join(got.Args, "|") != strings.Join(want, "|") {
			t.Errorf("[%s] args = %q, want %q", fam, got.Args, want)
		}
	}
}

// allSkippedRootCodes maps each family to its all-members-skipped root error.
var allSkippedRootCodes = map[string]string{
	"validate":              diagnostics.CodeVLAllSkippedRoot,
	"validationErrors":      diagnostics.CodeVEAllSkippedRoot,
	"prepareForJsonMutate":  diagnostics.CodePJAllSkippedRoot,
	"prepareForJsonClone":   diagnostics.CodePJSAllSkippedRoot,
	"restoreFromJsonMutate": diagnostics.CodeRJAllSkippedRoot,
	"restoreFromJsonClone":  diagnostics.CodeRJAllSkippedRoot,
}

// `{a: symbol[]}` drops its only member, so it holds no data: the root throws with the all-members-skipped error,
// naming the type and the dropped member with its reason.
func TestF3_AllMembersSkippedRootThrows(t *testing.T) {
	for _, fam := range allSerdeFamilies {
		symArr := &reflection.RunType{ID: "sarr", Kind: reflection.KindArray, Child: makeRef("sym")}
		dump := objWithProp(symArr, false, mkSym())
		out, sink := renderWithDiag(t, dump, fam, "obj")
		if !objFactoryIsAlwaysThrow(out) {
			t.Errorf("[%s] `{a: symbol[]}` must alwaysThrow; got:\n%s", fam, out)
		}
		got, ok := findCode(sink, allSkippedRootCodes[fam])
		if !ok {
			t.Errorf("[%s] expected %s; sink=%+v", fam, allSkippedRootCodes[fam], sink)
			continue
		}
		if got.Level != diagnostics.LevelDevError {
			t.Errorf("[%s] %s level = %v, want LevelDevError", fam, got.Code, got.Level)
		}
		if want := []string{"object", "`a` holds a symbol"}; strings.Join(got.Args, "|") != strings.Join(want, "|") {
			t.Errorf("[%s] args = %q, want %q", fam, got.Args, want)
		}
		if !strings.Contains(out, "every member is dropped (`a` holds a symbol)") {
			t.Errorf("[%s] the runtime message must list the dropped member; got:\n%s", fam, out)
		}
	}
}

// A function-VALUED property keeps the existing `-function-property-dropped` code,
// NOT `-non-data-property-dropped` — the fix must not reclassify function-typed properties (the
// contract pinned by diagnostics_test.go + runtype-diagnostics).
func TestF3_FunctionValuedPropertyUsesFunctionCode(t *testing.T) {
	for _, fam := range allSerdeFamilies {
		dump := objWithDroppedProp(mkFn(), false)
		_, sink := renderWithDiag(t, dump, fam, "obj")
		if _, ok := findCode(sink, functionPropDropCodes[fam]); !ok {
			t.Errorf("[%s] function-valued property must emit %s (function-drop), got sink=%+v", fam, functionPropDropCodes[fam], sink)
		}
		if _, ok := findCode(sink, nonSerPropDropCodes[fam]); ok {
			t.Errorf("[%s] function-valued property must NOT emit the `-non-data-property-dropped` code (it uses `-function-property-dropped`)", fam)
		}
	}
}
