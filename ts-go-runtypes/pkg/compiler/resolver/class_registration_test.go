package resolver_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/importpath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

const classRegImports = `import {registerClassSerializer} from '@mionjs/run-types/runtime';
import {createJsonDecoderFn, createJsonEncoderFn, getRunTypeId} from '@mionjs/run-types';
`

func scanFilesWithTarget(t *testing.T, sources map[string]string, target constants.Target) protocol.Response {
	t.Helper()
	return scanFilesWith(t, sources, target, nil)
}

func scanFilesWith(t *testing.T, sources map[string]string, target constants.Target, extra func(*resolver.Options)) protocol.Response {
	t.Helper()
	session := setupInlineWith(t, sources, func(_ *program.Options, opts *resolver.Options) {
		opts.Target = target
		if target.IsScriptc() {
			opts.EmitMode = constants.EmitTS
			opts.FixedTuples = true
		}
		if extra != nil {
			extra(opts)
		}
	})
	resp := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"entry.ts"}, IncludeEntryModules: true})
	if resp.Error != "" {
		t.Fatalf("scanFiles error: %s", resp.Error)
	}
	return resp
}

func classRegistration(t *testing.T, resp protocol.Response) protocol.ClassRegistration {
	t.Helper()
	return *classRegSite(t, resp).ClassReg
}

func classRegSite(t *testing.T, resp protocol.Response) protocol.Site {
	t.Helper()
	var found []protocol.Site
	for _, site := range resp.Sites {
		if site.ClassReg != nil {
			found = append(found, site)
		}
	}
	if len(found) != 1 {
		t.Fatalf("want 1 registration site, got %d", len(found))
	}
	return found[0]
}

func classModule(t *testing.T, resp protocol.Response, prefix string) string {
	t.Helper()
	for key, text := range resp.EntryModules {
		if strings.HasPrefix(key, prefix) {
			return text
		}
	}
	t.Fatalf("no %s module among %d entry modules", prefix, len(resp.EntryModules))
	return ""
}

func familyModule(t *testing.T, resp protocol.Response, familyTag string) string {
	t.Helper()
	for _, text := range resp.EntryModules {
		if strings.Contains(text, "familyTag:'"+familyTag+"'") {
			return text
		}
	}
	t.Fatalf("no %s module", familyTag)
	return ""
}

func assertContains(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
}

func assertRegisteredDecoder(t *testing.T, resp protocol.Response) {
	t.Helper()
	if diags := diagsWithCode(resp.Diagnostics, diagnostics.CodeMarkerScriptcClassNotImportable); len(diags) != 0 {
		t.Fatalf("unexpected diagnostic: %+v", diags)
	}
	handler := classModule(t, resp, "h/")
	assertContains(t, handler, "export function __rtcsReg_", "export const __rtcs_", "des(data: D_")
	assertContains(t, classModule(t, resp, "t/"), "import type {Point as C_")
	assertContains(t, familyModule(t, resp, "rjs"), ".des(", "import {__rtcs_")
	var rewritten bool
	for _, replacement := range resp.Replacements {
		if strings.HasPrefix(replacement.Text, "__rtcsReg_") && replacement.ImportFrom.Root == importpath.Types && strings.HasPrefix(replacement.ImportFrom.Path, "h/") {
			rewritten = true
		}
	}
	if !rewritten {
		t.Errorf("registerClassSerializer call not rewritten: %+v", resp.Replacements)
	}
}

const pointDeserialize = `export class Point { x = 0; y = 0; }
registerClassSerializer(Point, {deserialize: (data) => { const p = new Point(); p.x = data.x; p.y = data.y; return p; }});
`

func TestScriptcClassReg_DeserializeOnly_Static(t *testing.T) {
	resp := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + pointDeserialize + `export const dec = createJsonDecoderFn<Point>();
export const id = getRunTypeId<Point>();
`}, constants.TargetScriptc)
	assertRegisteredDecoder(t, resp)
	reg := classRegistration(t, resp)
	if reg.HasSerialize || !reg.HasDeserialize {
		t.Errorf("want deserialize only, got %+v", reg)
	}
	assertContains(t, classModule(t, resp, "h/"), "handler: {deserialize: (data: D_")
}

func TestScriptcClassReg_DeserializeOnly_Reflect(t *testing.T) {
	resp := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + pointDeserialize + `const point = new Point();
export const dec = createJsonDecoderFn(point);
export const id = getRunTypeId(point);
`}, constants.TargetScriptc)
	assertRegisteredDecoder(t, resp)
	assertContains(t, classModule(t, resp, "h/"), "handler: {deserialize: (data: D_")
}

func TestScriptcClassReg_FormEquivalence(t *testing.T) {
	static := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + pointDeserialize + "export const id = getRunTypeId<Point>();\n"}, constants.TargetScriptc)
	reflect := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + pointDeserialize + "const point = new Point();\nexport const id = getRunTypeId(point);\n"}, constants.TargetScriptc)
	staticID, reflectID := static.Sites[len(static.Sites)-1].ID, reflect.Sites[len(reflect.Sites)-1].ID
	if staticID == "" || staticID != reflectID {
		t.Fatalf("static and reflection forms resolve different ids: %q vs %q", staticID, reflectID)
	}
}

const pointNoHandler = `export class Point { x = 0; y = 0; }
registerClassSerializer(Point);
`

func TestScriptcClassReg_NoHandler_Static(t *testing.T) {
	resp := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + pointNoHandler + "export const dec = createJsonDecoderFn<Point>();\nexport const id = getRunTypeId<Point>();\n"}, constants.TargetScriptc)
	assertRegisteredDecoder(t, resp)
	reg := classRegistration(t, resp)
	if reg.HasSerialize || reg.HasDeserialize {
		t.Errorf("want no handler, got %+v", reg)
	}
	assertContains(t, classModule(t, resp, "h/"), "cls: new () => T_", "new cls()", `[data-class-constructor-failed] Cannot reconstruct class "Point"`, "if (data.x !== undefined) instance.x = data.x;", "if (data.y !== undefined) instance.y = data.y;")
}

func TestScriptcClassReg_NoHandler_Reflect(t *testing.T) {
	resp := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + pointNoHandler + "const point = new Point();\nexport const dec = createJsonDecoderFn(point);\nexport const id = getRunTypeId(point);\n"}, constants.TargetScriptc)
	assertRegisteredDecoder(t, resp)
	assertContains(t, classModule(t, resp, "h/"), "cls: new () => T_", "new cls()", `[data-class-constructor-failed] Cannot reconstruct class "Point"`)
}

// A registered class changes bodies the cache key cannot tell apart, and no entry may hold its `D_` / `__rtcs_` names.
func expectRegisteredClassBypassesCache(t *testing.T, use string) {
	t.Helper()
	scan := func(class, cacheDir string) map[string]string {
		return scanFilesWith(t, map[string]string{"entry.ts": classRegImports + class + use}, constants.TargetScriptc,
			func(opts *resolver.Options) { opts.CacheDir = cacheDir }).EntryModules
	}
	empty, filled := t.TempDir(), t.TempDir()
	cold := scan(pointNoHandler, empty)
	if count := cachedEntryCount(t, empty); count != 0 {
		t.Errorf("a program with a registered class wrote %d cache entries", count)
	}
	scan("export class Point { x = 0; y = 0; }\n", filled)
	if cachedEntryCount(t, filled) == 0 {
		t.Fatal("the same program without the registration wrote no cache entry")
	}
	if warm := scan(pointNoHandler, filled); !maps.Equal(warm, cold) {
		t.Error("a program with a registered class read an entry of one without")
	}
}

func TestScriptcClassReg_NeverUsesTheDiskCache_Static(t *testing.T) {
	expectRegisteredClassBypassesCache(t, `export const enc = createJsonEncoderFn<Point>();
export const dec = createJsonDecoderFn<Point>();
export const id = getRunTypeId<Point>();
`)
}

func TestScriptcClassReg_NeverUsesTheDiskCache_Value(t *testing.T) {
	expectRegisteredClassBypassesCache(t, `const point = new Point();
export const enc = createJsonEncoderFn(point);
export const dec = createJsonDecoderFn(point);
export const id = getRunTypeId(point);
`)
}

const moneySerialize = `export class Money { constructor(public cents: number = 0) {} }
registerClassSerializer<Money, {c: number}>(Money, {serialize: (money) => ({c: money.cents}), deserialize: (wire) => new Money(wire.c)});
`

func assertSerializeRegistration(t *testing.T, resp protocol.Response) {
	t.Helper()
	reg := classRegistration(t, resp)
	if !reg.HasSerialize || !reg.HasDeserialize || reg.SerializeID == "" {
		t.Fatalf("want serialize + deserialize with a typed wire, got %+v", reg)
	}
	// w/ also holds the wire type's own module, so read the class's by its exact key.
	assertContains(t, resp.EntryModules["w/"+classRegSite(t, resp).ID], "= W_"+reg.SerializeID)
	assertContains(t, classModule(t, resp, "h/"), "serialize: (v: T_", "ser(v: T_")
	assertContains(t, familyModule(t, resp, "pjs"), ".ser(v)")
	assertContains(t, familyModule(t, resp, "rjs"), ".des(v)")
}

func TestScriptcClassReg_Serialize_Static(t *testing.T) {
	resp := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + moneySerialize + `export const enc = createJsonEncoderFn<Money>();
export const dec = createJsonDecoderFn<Money>();
export const id = getRunTypeId<Money>();
`}, constants.TargetScriptc)
	assertSerializeRegistration(t, resp)
}

func TestScriptcClassReg_Serialize_Reflect(t *testing.T) {
	resp := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + moneySerialize + `const money = new Money(5);
export const enc = createJsonEncoderFn(money);
export const dec = createJsonDecoderFn(money);
export const id = getRunTypeId(money);
`}, constants.TargetScriptc)
	assertSerializeRegistration(t, resp)
}

const moneySerializeUnknown = `export class Money { constructor(public cents: number = 0) {} }
registerClassSerializer<Money, unknown>(Money, {serialize: (money) => money.cents, deserialize: (wire) => new Money(wire as number)});
`

// assertWireAny: an untyped serialize prints the class's wire `any`, with a warning at the registration under scriptc only.
func assertWireAny(t *testing.T, resp protocol.Response, warns bool) {
	t.Helper()
	if reg := classRegistration(t, resp); reg.SerializeID != "" || !reg.HasSerialize {
		t.Fatalf("want an untyped serialize, got %+v", reg)
	}
	assertContains(t, classModule(t, resp, "w/"), "= any")
	want := 0
	if warns {
		want = 1
	}
	if got := diagsWithCode(resp.Diagnostics, diagnostics.CodeMarkerScriptcClassWireAny); len(got) != want {
		t.Fatalf("want %d %s, got %+v", want, diagnostics.CodeMarkerScriptcClassWireAny, resp.Diagnostics)
	}
}

func TestScriptcClassReg_SerializeUnknown_Static(t *testing.T) {
	resp := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + moneySerializeUnknown + "export const dec = createJsonDecoderFn<Money>();\nexport const id = getRunTypeId<Money>();\n"}, constants.TargetScriptc)
	assertWireAny(t, resp, true)
}

func TestScriptcClassReg_SerializeUnknown_Reflect(t *testing.T) {
	resp := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + moneySerializeUnknown + "const money = new Money(5);\nexport const dec = createJsonDecoderFn(money);\nexport const id = getRunTypeId(money);\n"}, constants.TargetScriptc)
	assertWireAny(t, resp, true)
}

// scanTypedJS scans under target js with typed modules, which hold the wire types.
func scanTypedJS(t *testing.T, entry string) protocol.Response {
	t.Helper()
	return scanFilesWith(t, map[string]string{"entry.ts": entry}, constants.TargetJS, func(opts *resolver.Options) {
		opts.EmitMode = constants.EmitTS
	})
}

// assertNodeSerializeWire: off scriptc the class's wire is still the stated W, and nothing else changes.
func assertNodeSerializeWire(t *testing.T, use string) {
	t.Helper()
	resp := scanTypedJS(t, classRegImports+moneySerialize+"export const enc = createJsonEncoderFn<Money>();\n"+use)
	reg := classRegistration(t, resp)
	if reg.SerializeID == "" || reg.ClassID == "" {
		t.Fatalf("want a typed wire, got %+v", reg)
	}
	assertContains(t, resp.EntryModules["w/"+reg.ClassID], "= W_"+reg.SerializeID)
	for key := range resp.EntryModules {
		if strings.HasPrefix(key, "h/") {
			t.Errorf("unexpected handler module %s", key)
		}
	}
	if len(resp.Replacements) != 0 && strings.Contains(resp.Replacements[0].Text, "__rtcsReg_") {
		t.Errorf("unexpected rewrite %+v", resp.Replacements)
	}
}

func TestClassWire_OffScriptcSerialize_Static(t *testing.T) {
	assertNodeSerializeWire(t, "export const id = getRunTypeId<Money>();\n")
}

func TestClassWire_OffScriptcSerialize_Reflect(t *testing.T) {
	assertNodeSerializeWire(t, "const money = new Money(5);\nexport const id = getRunTypeId(money);\n")
}

func TestClassWire_OffScriptcSerializeUnknown_Static(t *testing.T) {
	resp := scanTypedJS(t, classRegImports+moneySerializeUnknown+"export const enc = createJsonEncoderFn<Money>();\nexport const id = getRunTypeId<Money>();\n")
	assertWireAny(t, resp, false)
}

func TestClassWire_OffScriptcSerializeUnknown_Reflect(t *testing.T) {
	resp := scanTypedJS(t, classRegImports+moneySerializeUnknown+"const money = new Money(5);\nexport const enc = createJsonEncoderFn(money);\nexport const id = getRunTypeId(money);\n")
	assertWireAny(t, resp, false)
}

// The stated W is the wire, not the narrower type the lambda returns.
const moneyWiderWire = `export class Money { constructor(public cents: number = 0) {} }
registerClassSerializer<Money, {c: number; note?: string}>(Money, {serialize: (money) => ({c: money.cents}), deserialize: (wire) => new Money(wire.c)});
`

func assertStatedWire(t *testing.T, resp protocol.Response) {
	t.Helper()
	reg := classRegistration(t, resp)
	assertContains(t, resp.EntryModules["w/"+reg.ClassID], "= W_"+reg.SerializeID)
	assertContains(t, resp.EntryModules["t/"+reg.SerializeID], "note?: string")
}

func TestClassWire_StatedWire_Static(t *testing.T) {
	assertStatedWire(t, scanTypedJS(t, classRegImports+moneyWiderWire+"export const enc = createJsonEncoderFn<Money>();\n"+staticUse("Money")))
}

func TestClassWire_StatedWire_Reflect(t *testing.T) {
	assertStatedWire(t, scanTypedJS(t, classRegImports+moneyWiderWire+"export const enc = createJsonEncoderFn<Money>();\n"+reflectUse("Money")))
}

func TestScriptcClassReg_StatedWire_Static(t *testing.T) {
	assertStatedWire(t, scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + moneyWiderWire + "export const enc = createJsonEncoderFn<Money>();\n" + staticUse("Money")}, constants.TargetScriptc))
}

func TestScriptcClassReg_StatedWire_Reflect(t *testing.T) {
	assertStatedWire(t, scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + moneyWiderWire + "export const enc = createJsonEncoderFn<Money>();\n" + reflectUse("Money")}, constants.TargetScriptc))
}

// A `serialize` registration that leaves W out fails tsc; a build that skips tsc prints `any` and warns under scriptc.
const moneyNoWire = `export class Money { constructor(public cents: number = 0) {} }
registerClassSerializer(Money, {serialize: (money: Money) => money.cents, deserialize: (wire) => new Money(wire)});
`

func TestScriptcClassReg_WireLeftOut_Static(t *testing.T) {
	assertWireAny(t, scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + moneyNoWire + staticUse("Money")}, constants.TargetScriptc), true)
}

func TestScriptcClassReg_WireLeftOut_Reflect(t *testing.T) {
	assertWireAny(t, scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + moneyNoWire + "const money = new Money(5);\nexport const id = getRunTypeId(money);\n"}, constants.TargetScriptc), true)
}

// Two classes stating different object wires get different wire ids: W is read through its NoInfer wrapper.
const twoWires = `export class Coin { constructor(public value: number = 0) {} }
registerClassSerializer<Coin, {value: number}>(Coin, {serialize: (coin) => ({value: coin.value}), deserialize: (wire) => new Coin(wire.value)});
export class Note { constructor(public text: string = '') {} }
registerClassSerializer<Note, {text: string}>(Note, {serialize: (note) => ({text: note.text}), deserialize: (wire) => new Note(wire.text)});
`

func assertTwoWires(t *testing.T, use string) {
	t.Helper()
	resp := scanTypedJS(t, classRegImports+twoWires+use)
	ids := map[string]bool{}
	for _, site := range resp.Sites {
		if site.ClassReg != nil {
			ids[site.ClassReg.SerializeID] = true
		}
	}
	if len(ids) != 2 || ids[""] {
		t.Fatalf("want two distinct wire ids, got %v", ids)
	}
}

func TestClassWire_TwoWires_Static(t *testing.T) {
	assertTwoWires(t, staticUse("Coin")+"export const noteId = getRunTypeId<Note>();\n")
}

func TestClassWire_TwoWires_Reflect(t *testing.T) {
	assertTwoWires(t, "const coin = new Coin(1);\nexport const id = getRunTypeId(coin);\nconst note = new Note('a');\nexport const noteId = getRunTypeId(note);\n")
}

// A generic class's serialize has no one wire type: off scriptc the instantiation it registers prints `any`.
const boxGenericSerialize = "export class Box<T> { value?: T; }\nregisterClassSerializer<Box<string>, string>(Box, {serialize: (box) => box.value ?? ''});\n"

func TestClassWire_OffScriptcGeneric_Static(t *testing.T) {
	resp := scanTypedJS(t, classRegImports+boxGenericSerialize+"export const enc = createJsonEncoderFn<Box<string>>();\n"+staticUse("Box<string>"))
	assertContains(t, resp.EntryModules["w/"+classRegSite(t, resp).ID], "= any")
}

func TestClassWire_OffScriptcGeneric_Reflect(t *testing.T) {
	resp := scanTypedJS(t, classRegImports+boxGenericSerialize+"const box = new Box<string>();\nexport const enc = createJsonEncoderFn(box);\nexport const id = getRunTypeId(box);\n")
	assertContains(t, resp.EntryModules["w/"+classRegSite(t, resp).ID], "= any")
}

// staticUse / reflectUse are the two getRunTypeId call shapes over a class, per the Marker test coverage rule.
func staticUse(class string) string {
	return "export const id = getRunTypeId<" + class + ">();\n"
}

func reflectUse(class string) string {
	return "const instance = new " + class + "();\nexport const id = getRunTypeId(instance);\n"
}

// assertOffScriptcUnchanged: target js keeps the runtime registry: no rewrite, no handler module, no diagnostic.
func assertOffScriptcUnchanged(t *testing.T, use string) {
	t.Helper()
	resp := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + pointDeserialize + "export const dec = createJsonDecoderFn<Point>();\n" + use}, constants.TargetJS)
	for key := range resp.EntryModules {
		if strings.HasPrefix(key, "h/") {
			t.Errorf("unexpected handler module %s", key)
		}
	}
	for _, replacement := range resp.Replacements {
		if strings.Contains(replacement.Text, "__rtcsReg_") {
			t.Errorf("unexpected rewrite %+v", replacement)
		}
	}
	if diags := diagsWithCode(resp.Diagnostics, diagnostics.CodeMarkerScriptcClassNotImportable); len(diags) != 0 {
		t.Errorf("unexpected diagnostic %+v", diags)
	}
}

func TestScriptcClassReg_OffScriptcUnchanged_Static(t *testing.T) {
	assertOffScriptcUnchanged(t, staticUse("Point"))
}

func TestScriptcClassReg_OffScriptcUnchanged_Reflect(t *testing.T) {
	assertOffScriptcUnchanged(t, reflectUse("Point"))
}

// barrelSources registers a Point that entry.ts imports through a barrel module.
func barrelSources(use string) map[string]string {
	return map[string]string{
		"geo/point.ts": "export class Point { x = 0; y = 0; }\n",
		"geo/index.ts": "export {Point} from './point.ts';\n",
		"entry.ts":     classRegImports + "import {Point} from './geo/index.ts';\nregisterClassSerializer(Point);\n" + use,
	}
}

func assertBarrelImport(t *testing.T, use string) {
	t.Helper()
	resp := scanFilesWithTarget(t, barrelSources(use), constants.TargetScriptc)
	reg := classRegistration(t, resp)
	if reg.ImportProblem != "" || reg.ImportName != "Point" || !strings.HasSuffix(reg.ImportFrom, "geo/index.ts") {
		t.Fatalf("want Point imported through the barrel, got %+v", reg)
	}
	// Relative to the gen root's types/t/ directory, with no outDir copy to point at.
	plain := scanFilesWith(t, barrelSources(use), constants.TargetScriptc, func(opts *resolver.Options) {
		opts.GenDir = "gen"
	})
	assertContains(t, classModule(t, plain, "t/"), "import type {Point as C_", "from '../../../geo/index.ts'")
	// With an outDir copy (mion compile --emit-mode ts) the import points at the copy.
	copied := scanFilesWith(t, barrelSources(use), constants.TargetScriptc, func(opts *resolver.Options) {
		opts.GenDir = "gen"
		opts.SourceTreeSrc = opts.Cwd
		opts.SourceTreeOut = opts.Cwd + "/out"
	})
	assertContains(t, classModule(t, copied, "t/"), "from '../../../out/geo/index.ts'")
}

func TestScriptcClassReg_ClassFromAnotherModule_Static(t *testing.T) {
	assertBarrelImport(t, staticUse("Point"))
}

func TestScriptcClassReg_ClassFromAnotherModule_Reflect(t *testing.T) {
	assertBarrelImport(t, reflectUse("Point"))
}

func assertPackageImport(t *testing.T, use string) {
	t.Helper()
	resp := scanFilesWithTarget(t, map[string]string{
		"node_modules/@acme/geo/package.json": `{"name": "@acme/geo", "version": "1.0.0", "types": "index.d.ts"}`,
		"node_modules/@acme/geo/index.d.ts":   "export declare class Point { x: number; y: number; }\n",
		"entry.ts":                            classRegImports + "import {Point} from '@acme/geo';\nregisterClassSerializer(Point);\n" + use,
	}, constants.TargetScriptc)
	reg := classRegistration(t, resp)
	if reg.ImportProblem != "" || reg.ImportFrom != "@acme/geo" || reg.ImportName != "Point" {
		t.Fatalf("want the bare package specifier, got %+v", reg)
	}
	assertContains(t, classModule(t, resp, "t/"), "import type {Point as C_", "from '@acme/geo'")
}

func TestScriptcClassReg_ClassFromPackage_Static(t *testing.T) {
	assertPackageImport(t, staticUse("Point"))
}

func TestScriptcClassReg_ClassFromPackage_Reflect(t *testing.T) {
	assertPackageImport(t, reflectUse("Point"))
}

func assertDefaultExport(t *testing.T, use string) {
	t.Helper()
	resp := scanFilesWithTarget(t, map[string]string{
		"point.ts": "export default class Point { x = 0; y = 0; }\n",
		"entry.ts": classRegImports + "import Point from './point.ts';\nregisterClassSerializer(Point);\n" + use,
	}, constants.TargetScriptc)
	if reg := classRegistration(t, resp); reg.ImportProblem != "" || reg.ImportName != "default" {
		t.Fatalf("want a default import, got %+v", reg)
	}
	assertContains(t, classModule(t, resp, "t/"), "import type C_")
}

func TestScriptcClassReg_DefaultExport_Static(t *testing.T) {
	assertDefaultExport(t, staticUse("Point"))
}

func TestScriptcClassReg_DefaultExport_Reflect(t *testing.T) {
	assertDefaultExport(t, reflectUse("Point"))
}

// assertNotImportable checks the scriptc error and its reason, the dropped site, and that target js reports nothing.
func assertNotImportable(t *testing.T, source, reason string) {
	t.Helper()
	resp := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + source}, constants.TargetScriptc)
	found := diagsWithCode(resp.Diagnostics, diagnostics.CodeMarkerScriptcClassNotImportable)
	if len(found) != 1 || found[0].Level != diagnostics.LevelError {
		t.Fatalf("want 1 error %s, got %+v", diagnostics.CodeMarkerScriptcClassNotImportable, resp.Diagnostics)
	}
	if len(found[0].Args) != 2 || !strings.Contains(found[0].Args[1], reason) {
		t.Errorf("reason %v does not say %q", found[0].Args, reason)
	}
	for _, site := range resp.Sites {
		if site.ClassReg != nil {
			t.Errorf("a registration that cannot be named must not commit a site: %+v", site)
		}
	}
	jsResp := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + source}, constants.TargetJS)
	if got := diagsWithCode(jsResp.Diagnostics, diagnostics.CodeMarkerScriptcClassNotImportable); len(got) != 0 {
		t.Errorf("target js must not report it: %+v", got)
	}
}

const pointNotExported = "class Point { x = 0; y = 0; }\nregisterClassSerializer(Point);\n"

func TestScriptcClassReg_NotExported_Static(t *testing.T) {
	assertNotImportable(t, pointNotExported+staticUse("Point"), "not exported")
}

func TestScriptcClassReg_NotExported_Reflect(t *testing.T) {
	assertNotImportable(t, pointNotExported+reflectUse("Point"), "not exported")
}

func TestScriptcClassReg_InsideFunction_Static(t *testing.T) {
	assertNotImportable(t, "export function setup() { class Point { x = 0; y = 0; } registerClassSerializer(Point); return getRunTypeId<Point>(); }\n", "inside a function")
}

func TestScriptcClassReg_InsideFunction_Reflect(t *testing.T) {
	assertNotImportable(t, "export function setup() { class Point { x = 0; y = 0; } registerClassSerializer(Point); const point = new Point(); return getRunTypeId(point); }\n", "inside a function")
}

const boxGeneric = "export class Box<T> { value?: T; }\nregisterClassSerializer<Box<string>>(Box);\n"

func TestScriptcClassReg_Generic_Static(t *testing.T) {
	assertNotImportable(t, boxGeneric+staticUse("Box<string>"), "generic")
}

func TestScriptcClassReg_Generic_Reflect(t *testing.T) {
	assertNotImportable(t, boxGeneric+"const box = new Box<string>();\nexport const id = getRunTypeId(box);\n", "generic")
}

// A class expression binds a value only, so an `import type` of it cannot name the instance type.
const pointConstClass = "export const Point = class { x = 0; y = 0; };\nregisterClassSerializer(Point);\n"

func TestScriptcClassReg_ConstClass_Static(t *testing.T) {
	assertNotImportable(t, pointConstClass+staticUse("InstanceType<typeof Point>"), "class statement")
}

func TestScriptcClassReg_ConstClass_Reflect(t *testing.T) {
	assertNotImportable(t, pointConstClass+reflectUse("Point"), "class statement")
}

// Written type arguments go with the callee: the typed register fn is not generic.
const pointTypeArgs = "export class Point { x = 0; y = 0; }\nregisterClassSerializer<Point>(Point);\n"

func assertTypeArgsRewritten(t *testing.T, use string) {
	t.Helper()
	source := classRegImports + pointTypeArgs + use
	resp := scanFilesWithTarget(t, map[string]string{"entry.ts": source}, constants.TargetScriptc)
	for _, replacement := range resp.Replacements {
		if strings.HasPrefix(replacement.Text, "__rtcsReg_") {
			if got := source[replacement.Start:replacement.End]; got != "registerClassSerializer<Point>" {
				t.Fatalf("rewrite covers %q, want the callee and its type arguments", got)
			}
			return
		}
	}
	t.Fatalf("registration not rewritten: %+v", resp.Replacements)
}

func TestScriptcClassReg_TypeArguments_Static(t *testing.T) {
	assertTypeArgsRewritten(t, staticUse("Point"))
}

func TestScriptcClassReg_TypeArguments_Reflect(t *testing.T) {
	assertTypeArgsRewritten(t, reflectUse("Point"))
}

// A serialize without a deserialize writes a wire only a deserialize can read back: des throws, naming why.
const tagSerializeOnly = "export class Tag { name = ''; }\nregisterClassSerializer<Tag, string>(Tag, {serialize: (tag) => tag.name});\n"

func assertCannotRebuild(t *testing.T, source, reason string) {
	t.Helper()
	resp := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + source}, constants.TargetScriptc)
	handler := classModule(t, resp, "h/")
	assertContains(t, handler, "cannot be rebuilt without one: "+reason, "_cls: abstract new")
	if strings.Contains(handler, "new cls()") {
		t.Errorf("must not rebuild with new cls():\n%s", handler)
	}
}

func TestScriptcClassReg_SerializeOnly_Static(t *testing.T) {
	assertCannotRebuild(t, tagSerializeOnly+staticUse("Tag"), "its serialize writes a custom wire")
	resp := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + tagSerializeOnly + staticUse("Tag")}, constants.TargetScriptc)
	assertContains(t, classModule(t, resp, "h/"), "handler: {serialize: (v: T_")
}

func TestScriptcClassReg_SerializeOnly_Reflect(t *testing.T) {
	assertCannotRebuild(t, tagSerializeOnly+reflectUse("Tag"), "its serialize writes a custom wire")
}

// Typed code cannot write a readonly or non-public property on `new cls()`.
const pointReadonly = "export class Point { readonly x: number = 0; y = 0; }\nregisterClassSerializer(Point);\n"

func TestScriptcClassReg_ReadonlyProperty_Static(t *testing.T) {
	assertCannotRebuild(t, pointReadonly+staticUse("Point"), "its property x is readonly or not public")
}

func TestScriptcClassReg_ReadonlyProperty_Reflect(t *testing.T) {
	assertCannotRebuild(t, pointReadonly+reflectUse("Point"), "its property x is readonly or not public")
}

// A handler typed with optional halves: deserialize counts as absent, serialize stays, optional.
const pointOptionalHalves = `import type {ClassSerializerHandler} from '@mionjs/run-types/runtime';
export class Point { x = 0; y = 0; }
const handler: ClassSerializerHandler<Point, {x: number; y: number}> = {deserialize: (data) => Object.assign(new Point(), data)};
registerClassSerializer<Point, {x: number; y: number}>(Point, handler);
`

func assertOptionalHalves(t *testing.T, use string) {
	t.Helper()
	resp := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + pointOptionalHalves + use}, constants.TargetScriptc)
	reg := classRegistration(t, resp)
	if !reg.HasSerialize || !reg.SerializeOptional || reg.HasDeserialize {
		t.Fatalf("want an optional serialize and no declared deserialize, got %+v", reg)
	}
	assertContains(t, classModule(t, resp, "h/"), "serialize?: (v: T_", "deserialize?: (data: W_", "ran without the serialize its handler type declares")
}

func TestScriptcClassReg_OptionalHalves_Static(t *testing.T) {
	assertOptionalHalves(t, staticUse("Point"))
}

func TestScriptcClassReg_OptionalHalves_Reflect(t *testing.T) {
	assertOptionalHalves(t, reflectUse("Point"))
}

// A second registration with another handler shape is reported and left on the runtime registry; the same shape is fine.
func assertRegistrationsDiffer(t *testing.T, use string) {
	t.Helper()
	differ := "export class Point { x = 0; y = 0; }\nregisterClassSerializer(Point);\nregisterClassSerializer(Point, {deserialize: (data) => Object.assign(new Point(), data)});\n"
	resp := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + differ + use}, constants.TargetScriptc)
	found := diagsWithCode(resp.Diagnostics, diagnostics.CodeMarkerScriptcClassRegistrationsDiffer)
	if len(found) != 1 || found[0].Level != diagnostics.LevelDevError || found[0].Site.StartLine != 5 {
		t.Fatalf("want 1 dev error on line 5, got %+v", resp.Diagnostics)
	}
	if !strings.Contains(found[0].Args[1], "entry.ts:4") {
		t.Errorf("want the first registration's place, got %v", found[0].Args)
	}
	if got := countRegRewrites(resp); got != 1 {
		t.Errorf("want only the first registration rewritten, got %d", got)
	}
	same := "export class Point { x = 0; y = 0; }\nregisterClassSerializer(Point);\nregisterClassSerializer(Point);\n"
	resp = scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + same + use}, constants.TargetScriptc)
	if got := diagsWithCode(resp.Diagnostics, diagnostics.CodeMarkerScriptcClassRegistrationsDiffer); len(got) != 0 {
		t.Errorf("same shape twice must not report: %+v", got)
	}
	if got := countRegRewrites(resp); got != 2 {
		t.Errorf("want both registrations rewritten, got %d", got)
	}
}

func countRegRewrites(resp protocol.Response) int {
	count := 0
	for _, replacement := range resp.Replacements {
		if strings.HasPrefix(replacement.Text, "__rtcsReg_") {
			count++
		}
	}
	return count
}

func TestScriptcClassReg_RegistrationsDiffer_Static(t *testing.T) {
	assertRegistrationsDiffer(t, staticUse("Point"))
}

func TestScriptcClassReg_RegistrationsDiffer_Reflect(t *testing.T) {
	assertRegistrationsDiffer(t, reflectUse("Point"))
}

// A deserialize returning `Object.assign(new Point(), data)` widens the inferred T; the registration still keys on Point.
const pointAssignDeserialize = "export class Point { x = 0; y = 0; }\nregisterClassSerializer(Point, {deserialize: (data) => Object.assign(new Point(), data)});\n"

func assertKeyedOnClass(t *testing.T, use string) {
	t.Helper()
	resp := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + pointAssignDeserialize + use}, constants.TargetScriptc)
	if regID, markerID := classRegSite(t, resp).ID, resp.Sites[len(resp.Sites)-1].ID; regID != markerID {
		t.Fatalf("registration keyed on %q, want Point's id %q", regID, markerID)
	}
}

func TestScriptcClassReg_KeyedOnClass_Static(t *testing.T) {
	assertKeyedOnClass(t, staticUse("Point"))
}

func TestScriptcClassReg_KeyedOnClass_Reflect(t *testing.T) {
	assertKeyedOnClass(t, reflectUse("Point"))
}

// A class with nothing but methods: only the validator, and so parse, needs a member of it.
const handledMethodsOnly = `export class Money { run() { return 1; } }
registerClassSerializer<Money, {c: number}>(Money, {serialize: () => ({c: 1}), deserialize: () => new Money()});
`

const handledWithPromise = `export class Money { cents = 0; later: Promise<string> = Promise.resolve('a'); }
registerClassSerializer<Money, {c: number}>(Money, {serialize: () => ({c: 1}), deserialize: () => new Money()});
`

// assertHandledClassFindings: json and parse are the calls of each kind, and Money is the class.
func assertHandledClassFindings(t *testing.T, json, parse string) {
	t.Helper()
	imports := `import {registerClassSerializer} from '@mionjs/run-types/runtime';
import {createJsonDecoderFn, createJsonEncoderFn, createParseFn, getRunTypeId} from '@mionjs/run-types';
`
	scriptc, js := constants.TargetScriptc, constants.TargetJS
	encodeRoot, restoreRoot, onlyData := diagnostics.CodePJSAllSkippedRoot, diagnostics.CodeRJAllSkippedRoot, diagnostics.CodeOnlyDataTypesNonData
	encodeDrop, restoreDrop := diagnostics.CodePJSNonSerializablePropDrop, diagnostics.CodeRJNonSerializablePropDrop
	for _, row := range []struct {
		name, class, use string
		target           constants.Target
		onlyData         bool
		want             []string
	}{
		{"scriptc JSON builds the handler call", handledMethodsOnly, json, scriptc, false, nil},
		{"plain JS JSON needs the members", handledMethodsOnly, json, js, false, []string{encodeRoot, restoreRoot}},
		{"scriptc parse", handledMethodsOnly, parse, scriptc, false, []string{restoreRoot}},
		{"plain JS parse", handledMethodsOnly, parse, js, false, []string{restoreRoot}},
		{"scriptc JSON, a promise member", handledWithPromise, json, scriptc, false, nil},
		{"plain JS JSON, a promise member", handledWithPromise, json, js, false, []string{encodeDrop, restoreDrop}},
		{"scriptc JSON, only data types", handledMethodsOnly, json, scriptc, true, []string{onlyData}},
		{"plain JS JSON, only data types", handledMethodsOnly, json, js, true, []string{onlyData, encodeRoot, restoreRoot}},
	} {
		resp := scanFilesWith(t, map[string]string{"entry.ts": imports + row.class + row.use}, row.target, func(opts *resolver.Options) { opts.OnlyDataTypes = row.onlyData })
		var found []string
		for _, diagnostic := range resp.Diagnostics {
			if !slices.Contains(found, diagnostic.Code) {
				found = append(found, diagnostic.Code)
			}
		}
		slices.Sort(found)
		slices.Sort(row.want)
		if !slices.Equal(found, row.want) {
			t.Errorf("%s: want %v, got %v", row.name, row.want, found)
		}
	}
}

func TestHandledClass_RefusedOnlyForTheCodeItShips_Static(t *testing.T) {
	assertHandledClassFindings(t, "export const enc = createJsonEncoderFn<Money>();\nexport const dec = createJsonDecoderFn<Money>();\n"+staticUse("Money"),
		"export const parse = createParseFn<Money>();\n"+staticUse("Money"))
}

func TestHandledClass_RefusedOnlyForTheCodeItShips_Reflect(t *testing.T) {
	assertHandledClassFindings(t, reflectUse("Money")+"export const enc = createJsonEncoderFn(instance);\nexport const dec = createJsonDecoderFn(instance);\n",
		reflectUse("Money")+"export const parse = createParseFn(instance);\n")
}

// A list of such a class builds; a property or union arm of one is dropped as non-data, since its type holds none.
func TestHandledClass_NoDataMemberInsideAnother(t *testing.T) {
	imports := "import {registerClassSerializer} from '@mionjs/run-types/runtime';\nimport {createJsonEncoderFn} from '@mionjs/run-types';\n"
	for typeText, want := range map[string]string{
		"Money[]":                    "",
		"{id: string; money: Money}": diagnostics.CodePJSNonSerializablePropDrop,
		"string | Money":             diagnostics.CodePJSUnionMemberDropped,
	} {
		resp := scanFilesWithTarget(t, map[string]string{"entry.ts": imports + handledMethodsOnly + "export const enc = createJsonEncoderFn<" + typeText + ">();\n"}, constants.TargetScriptc)
		var found []string
		for _, diagnostic := range resp.Diagnostics {
			found = append(found, diagnostic.Code)
		}
		if strings.Join(found, " ") != want {
			t.Errorf("%s: want %q, got %v", typeText, want, found)
		}
	}
}
