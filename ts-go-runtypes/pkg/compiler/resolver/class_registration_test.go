package resolver_test

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

const classRegImports = `import {registerClassSerializer} from '@mionjs/run-types/runtime';
import {createJsonDecoderFn, createJsonEncoderFn, getRunTypeId} from '@mionjs/run-types';
`

// scanFilesWithTarget scans entry.ts of a multi-file program under target.
func scanFilesWithTarget(t *testing.T, sources map[string]string, target constants.Target) protocol.Response {
	t.Helper()
	session := setupInlineWith(t, sources, func(_ *program.Options, opts *resolver.Options) {
		opts.Target = target
		if target.IsScriptc() {
			opts.EmitMode = constants.EmitTS
			opts.FixedTuples = true
		}
	})
	resp := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"entry.ts"}, IncludeEntryModules: true})
	if resp.Error != "" {
		t.Fatalf("scanFiles error: %s", resp.Error)
	}
	return resp
}

// classRegistration returns the one registration site of resp.
func classRegistration(t *testing.T, resp protocol.Response) protocol.ClassRegistration {
	t.Helper()
	var found []protocol.ClassRegistration
	for _, site := range resp.Sites {
		if site.ClassReg != nil {
			found = append(found, *site.ClassReg)
		}
	}
	if len(found) != 1 {
		t.Fatalf("want 1 registration site, got %d", len(found))
	}
	return found[0]
}

// classModule returns the entry module with key prefix + the class's type id, failing when absent.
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

// familyModule returns the first type-fn module whose text contains marker.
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
		if strings.HasPrefix(replacement.Text, "__rtcsReg_") && strings.HasPrefix(replacement.ImportFrom, "rtmod:/h/") {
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
	assertContains(t, classModule(t, resp, "h/"), "cls: new () => T_", "new cls()", ".x = data.x", ".y = data.y")
}

func TestScriptcClassReg_NoHandler_Reflect(t *testing.T) {
	resp := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + pointNoHandler + "const point = new Point();\nexport const dec = createJsonDecoderFn(point);\nexport const id = getRunTypeId(point);\n"}, constants.TargetScriptc)
	assertRegisteredDecoder(t, resp)
	assertContains(t, classModule(t, resp, "h/"), "cls: new () => T_", "new cls()")
}

const moneySerialize = `export class Money { constructor(public cents: number = 0) {} }
registerClassSerializer(Money, {serialize: (money: Money) => ({c: money.cents}), deserialize: (wire) => new Money(wire.c)});
`

func assertSerializeRegistration(t *testing.T, resp protocol.Response) {
	t.Helper()
	reg := classRegistration(t, resp)
	if !reg.HasSerialize || !reg.HasDeserialize || reg.SerializeID == "" {
		t.Fatalf("want serialize + deserialize with a typed serialize return, got %+v", reg)
	}
	assertContains(t, classModule(t, resp, "w/"), "W_"+reg.SerializeID)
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
registerClassSerializer(Money, {serialize: (money: Money): unknown => money.cents, deserialize: (wire) => new Money(wire as number)});
`

func TestScriptcClassReg_SerializeUnknown_Static(t *testing.T) {
	resp := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + moneySerializeUnknown + "export const dec = createJsonDecoderFn<Money>();\nexport const id = getRunTypeId<Money>();\n"}, constants.TargetScriptc)
	if reg := classRegistration(t, resp); reg.SerializeID != "" || !reg.HasSerialize {
		t.Fatalf("want an untyped serialize, got %+v", reg)
	}
	assertContains(t, classModule(t, resp, "w/"), "= unknown")
}

func TestScriptcClassReg_SerializeUnknown_Reflect(t *testing.T) {
	resp := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + moneySerializeUnknown + "const money = new Money(5);\nexport const dec = createJsonDecoderFn(money);\nexport const id = getRunTypeId(money);\n"}, constants.TargetScriptc)
	assertContains(t, classModule(t, resp, "w/"), "= unknown")
}

// Off scriptc a registration keeps the runtime registry: no rewrite, no handler module, no diagnostic.
func TestScriptcClassReg_OffScriptcUnchanged(t *testing.T) {
	resp := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + pointDeserialize + "export const dec = createJsonDecoderFn<Point>();\nconst point = new Point();\nexport const id = getRunTypeId(point);\n"}, constants.TargetJS)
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

func TestScriptcClassReg_ClassFromAnotherModule(t *testing.T) {
	resp := scanFilesWithTarget(t, map[string]string{
		"geo/point.ts": "export class Point { x = 0; y = 0; }\n",
		"geo/index.ts": "export {Point} from './point.ts';\n",
		"entry.ts":     classRegImports + "import {Point} from './geo/index.ts';\nregisterClassSerializer(Point);\nexport const id = getRunTypeId<Point>();\nconst point = new Point();\nexport const id2 = getRunTypeId(point);\n",
	}, constants.TargetScriptc)
	reg := classRegistration(t, resp)
	if reg.ImportProblem != "" || reg.ImportName != "Point" || !strings.HasSuffix(reg.ImportFrom, "geo/index.ts") {
		t.Fatalf("want Point imported through the barrel, got %+v", reg)
	}
}

func TestScriptcClassReg_ClassFromPackage(t *testing.T) {
	resp := scanFilesWithTarget(t, map[string]string{
		"node_modules/@acme/geo/package.json": `{"name": "@acme/geo", "version": "1.0.0", "types": "index.d.ts"}`,
		"node_modules/@acme/geo/index.d.ts":   "export declare class Point { x: number; y: number; }\n",
		"entry.ts":                            classRegImports + "import {Point} from '@acme/geo';\nregisterClassSerializer(Point);\nexport const id = getRunTypeId<Point>();\nconst point = new Point();\nexport const id2 = getRunTypeId(point);\n",
	}, constants.TargetScriptc)
	reg := classRegistration(t, resp)
	if reg.ImportProblem != "" || reg.ImportFrom != "@acme/geo" || reg.ImportName != "Point" {
		t.Fatalf("want the bare package specifier, got %+v", reg)
	}
	assertContains(t, classModule(t, resp, "t/"), "import type {Point as C_", "from '@acme/geo'")
}

func TestScriptcClassReg_DefaultExport(t *testing.T) {
	resp := scanFilesWithTarget(t, map[string]string{
		"point.ts": "export default class Point { x = 0; y = 0; }\n",
		"entry.ts": classRegImports + "import Point from './point.ts';\nregisterClassSerializer(Point);\nexport const id = getRunTypeId<Point>();\nconst point = new Point();\nexport const id2 = getRunTypeId(point);\n",
	}, constants.TargetScriptc)
	if reg := classRegistration(t, resp); reg.ImportProblem != "" || reg.ImportName != "default" {
		t.Fatalf("want a default import, got %+v", reg)
	}
	assertContains(t, classModule(t, resp, "t/"), "import type C_")
}

func TestScriptcClassReg_NotImportable(t *testing.T) {
	cases := []struct {
		name   string
		source string
		reason string
	}{
		{"not exported", "class Point { x = 0; y = 0; }\nregisterClassSerializer(Point);\nexport const id = getRunTypeId<Point>();\n", "not exported"},
		{"inside a function", "export function setup() { class Point { x = 0; y = 0; } registerClassSerializer(Point); const point = new Point(); return getRunTypeId(point); }\n", "inside a function"},
		{"generic", "export class Box<T> { value?: T; }\nregisterClassSerializer<Box<string>>(Box);\nexport const id = getRunTypeId<Box<string>>();\n", "generic"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + tc.source}, constants.TargetScriptc)
			found := diagsWithCode(resp.Diagnostics, diagnostics.CodeMarkerScriptcClassNotImportable)
			if len(found) != 1 || found[0].Level != diagnostics.LevelError {
				t.Fatalf("want 1 error %s, got %+v", diagnostics.CodeMarkerScriptcClassNotImportable, resp.Diagnostics)
			}
			if len(found[0].Args) != 2 || !strings.Contains(found[0].Args[1], tc.reason) {
				t.Errorf("reason %v does not say %q", found[0].Args, tc.reason)
			}
			jsResp := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + tc.source}, constants.TargetJS)
			if got := diagsWithCode(jsResp.Diagnostics, diagnostics.CodeMarkerScriptcClassNotImportable); len(got) != 0 {
				t.Errorf("target js must not report it: %+v", got)
			}
		})
	}
}
