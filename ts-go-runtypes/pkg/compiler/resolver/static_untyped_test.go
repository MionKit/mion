package resolver_test

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// TestStaticEmit_UntypedSlowPath: an untyped member is static-data-untyped, a RuntimeError that halts the build until
// downgraded. Its functions are still written, the decoder parsing it as `unknown`; a type with no untyped member keeps
// fully typed functions. Both call shapes.
func TestStaticEmit_UntypedSlowPath(t *testing.T) {
	genDir := t.TempDir()
	source := "import {createJsonEncoderFn, createJsonDecoderFn, createValidateFn, createGetValidationErrorsFn} from '@mionjs/run-types';\n" +
		"interface Loose {name: string; born: Date; meta?: unknown; extra: any; bag: object; empty: {}}\n" +
		"interface Clean {name: string; born: Date; tags: string[]}\n" +
		"const loose: Loose = {name: 'a', born: new Date(0), extra: 1, bag: {}, empty: {}};\n" +
		"const clean: Clean = {name: 'a', born: new Date(0), tags: []};\n" +
		"export const encL = createJsonEncoderFn<Loose>();\nexport const encLv = createJsonEncoderFn(loose);\n" +
		"export const decL = createJsonDecoderFn<Loose>();\nexport const decLv = createJsonDecoderFn(loose);\n" +
		"export const valL = createValidateFn<Loose>();\nexport const valLv = createValidateFn(loose);\n" +
		"export const errL = createGetValidationErrorsFn<Loose>();\nexport const errLv = createGetValidationErrorsFn(loose);\n" +
		"export const encC = createJsonEncoderFn<Clean>();\nexport const encCv = createJsonEncoderFn(clean);\n" +
		"export const decC = createJsonDecoderFn<Clean>();\nexport const decCv = createJsonDecoderFn(clean);\n" +
		"export const valC = createValidateFn<Clean>();\nexport const valCv = createValidateFn(clean);\n" +
		"export const errC = createGetValidationErrorsFn<Clean>();\nexport const errCv = createGetValidationErrorsFn(clean);\n"
	session := setupStatic(t, map[string]string{"types.ts": source}, genDir)
	gen := session.Dispatch(protocol.Request{Op: protocol.OpGenerate})
	if gen.Error != "" {
		t.Fatalf("generate: %s", gen.Error)
	}
	paths := map[string]int{}
	for _, diag := range gen.Diagnostics {
		if diag.Code != diagnostics.CodeStaticDataUntyped || diag.Level != diagnostics.LevelRuntimeError {
			t.Errorf("want only static-data-untyped as a RuntimeError, got %s (level %v) %v", diag.Code, diag.Level, diag.Args)
			continue
		}
		paths[diag.Args[0]]++
	}
	for _, path := range []string{".meta", ".extra", ".bag", ".empty"} {
		// one finding per Loose call: 4 families, 2 call shapes
		if paths[path] != 8 {
			t.Errorf("want static-data-untyped at %s on each of Loose's 8 calls, got %d (%v)", path, paths[path], paths)
		}
	}
	code := staticTransform(t, session, "types.ts")
	for _, name := range []string{"encL", "decL", "valL", "errL", "encC", "decC", "valC", "errC"} {
		assertSameBinding(t, code, name, name+"v")
	}
	files := readGenFiles(t, filepath.Join(genDir, "types"))
	for path, text := range files {
		if strings.Contains(text, "has no static form") {
			t.Errorf("%s is a throwing stub, want a real function:\n%s", path, text)
		}
	}
	bound := func(name string) string {
		return regexp.MustCompile(`export const ` + name + ` = (__rt_\w+);`).FindStringSubmatch(code)[1]
	}
	decoder := files[strings.TrimPrefix(bound("decL"), "__rt_")+".ts"]
	if !regexp.MustCompile(`JSON\.parse\(v\) as WP_\w+`).MatchString(decoder) {
		t.Errorf("Loose's decoder must parse into its parse target:\n%s", decoder)
	}
	parseTarget := ""
	for _, path := range moduleClosure(files, bound("decL")) {
		if strings.HasPrefix(path, "w/") {
			parseTarget += files[path]
		}
	}
	// `{}` is named by its own wire module; `object` reads as itself, so the restore still returns its type
	for _, member := range []string{"meta?: unknown", "extra: unknown", "bag: object", "empty: WP_", "= unknown;"} {
		if !strings.Contains(parseTarget, member) {
			t.Errorf("Loose's parse target must read each untyped member as unknown, %q missing:\n%s", member, parseTarget)
		}
	}
	for _, name := range []string{"encC", "decC", "valC", "errC"} {
		for _, path := range moduleClosure(files, bound(name)) {
			if match := untypedWord.FindString(files[path]); match != "" {
				t.Errorf("Clean's %s reaches %s, which holds `%s`:\n%s", name, path, match, files[path])
			}
		}
	}
}

// TestStaticEmit_UntypedEdges: an index signature the wire drops leaves its object untyped, and a union's `object` arm,
// which has no wire test, is picked by its envelope index alone. Both call shapes.
func TestStaticEmit_UntypedEdges(t *testing.T) {
	genDir := t.TempDir()
	source := "import {createJsonDecoderFn} from '@mionjs/run-types';\n" +
		"type Fns = {[key: string]: () => void};\n" +
		"type Either = Date | object;\n" +
		"const fns: Fns = {};\nconst either: Either = new Date(0);\n" +
		"export const decF = createJsonDecoderFn<Fns>();\nexport const decFv = createJsonDecoderFn(fns);\n" +
		"export const decE = createJsonDecoderFn<Either>();\nexport const decEv = createJsonDecoderFn(either);\n"
	session := setupStatic(t, map[string]string{"types.ts": source}, genDir)
	gen := session.Dispatch(protocol.Request{Op: protocol.OpGenerate})
	if gen.Error != "" {
		t.Fatalf("generate: %s", gen.Error)
	}
	found := 0
	for _, diag := range gen.Diagnostics {
		if diag.Code == diagnostics.CodeStaticDataUntyped && diag.Args[0] == "(root)" {
			found++
		}
	}
	// one per call: Fns has no data member once its signature drops, Either holds `object`
	if found != 4 {
		t.Errorf("want static-data-untyped at (root) on each of the 4 calls, got %d: %v", found, gen.Diagnostics)
	}
	code := staticTransform(t, session, "types.ts")
	assertSameBinding(t, code, "decF", "decFv")
	assertSameBinding(t, code, "decE", "decEv")
	for path, text := range readGenFiles(t, filepath.Join(genDir, "types")) {
		if strings.Contains(text, "if ()") {
			t.Errorf("%s writes an empty test:\n%s", path, text)
		}
	}
}

// TestStaticEmit_UntypedBrand: a brand's members print in the type module, so an `any` in one is static-data-untyped
// like an `any` in the data. Both call shapes.
func TestStaticEmit_UntypedBrand(t *testing.T) {
	source := "import {createJsonDecoderFn} from '@mionjs/run-types';\n" +
		"type Loose = string & {meta: any};\ntype Tagged = string & {__brand: 'id'};\n" +
		"const loose = '' as Loose;\nconst tagged = '' as Tagged;\n" +
		"export const decL = createJsonDecoderFn<Loose>();\nexport const decLv = createJsonDecoderFn(loose);\n" +
		"export const decT = createJsonDecoderFn<Tagged>();\nexport const decTv = createJsonDecoderFn(tagged);\n"
	session := setupStatic(t, map[string]string{"types.ts": source}, t.TempDir())
	gen := session.Dispatch(protocol.Request{Op: protocol.OpGenerate})
	if gen.Error != "" {
		t.Fatalf("generate: %s", gen.Error)
	}
	found := 0
	for _, diag := range gen.Diagnostics {
		if diag.Code != diagnostics.CodeStaticDataUntyped || diag.Args[0] != "<brand>" {
			t.Errorf("want only static-data-untyped at <brand>, got %s %v", diag.Code, diag.Args)
			continue
		}
		found++
	}
	// Loose's two calls; Tagged's brand holds no untyped member
	if found != 2 {
		t.Errorf("want static-data-untyped at <brand> on both of Loose's calls, got %d", found)
	}
	code := staticTransform(t, session, "types.ts")
	assertSameBinding(t, code, "decL", "decLv")
	assertSameBinding(t, code, "decT", "decTv")
}
