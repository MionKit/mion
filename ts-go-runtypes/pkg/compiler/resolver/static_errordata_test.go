package resolver_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// staticCoreDTS is the part of @mionjs/core a static build reads: mion's error class, declared in that module.
const staticCoreDTS = `declare module '@mionjs/core' {
  export interface RpcErrorWithPublic<ErrType extends string, ErrData = undefined> {type: ErrType; publicMessage: string; id?: string; statusCode?: number; errorData?: ErrData}
  export class RpcError<ErrType extends string, ErrData = undefined> {
    readonly 'mion@isΣrrθr': true;
    readonly type: ErrType;
    readonly publicMessage: string;
    readonly id?: string;
    readonly statusCode?: number;
    readonly errorData?: unknown extends ErrData ? ErrData : Readonly<ErrData>;
    constructor(params: RpcErrorWithPublic<ErrType, ErrData>);
  }
  export type AnyRpcError = RpcError<string, unknown>;
}
`

// TestStaticEmit_ErrorData: an error with no data (the `undefined` default) and the AnyRpcError catch-all carry no
// errorData in a static build: their wire has none and no generated module holds an untyped word. A typed errorData
// keeps its type. Both call shapes name the same functions.
func TestStaticEmit_ErrorData(t *testing.T) {
	genDir := t.TempDir()
	source := "import {createJsonEncoderFn, createJsonDecoderFn, createValidateFn, createGetValidationErrorsFn} from '@mionjs/run-types';\n" +
		"import {RpcError, type AnyRpcError} from '@mionjs/core';\n" +
		"type Untyped = {ok: string} | RpcError<'not-found'>;\n" +
		"type Typed = {ok: string} | RpcError<'bad', {when: Date}>;\n" +
		"type CatchAll = {ok: string} | AnyRpcError;\n" +
		"const untyped: Untyped = {ok: 'a'};\nconst typed: Typed = {ok: 'a'};\nconst catchAll: CatchAll = {ok: 'a'};\n" +
		"export const encU = createJsonEncoderFn<Untyped>();\nexport const encUv = createJsonEncoderFn(untyped);\n" +
		"export const decU = createJsonDecoderFn<Untyped>();\nexport const decUv = createJsonDecoderFn(untyped);\n" +
		"export const valU = createValidateFn<Untyped>();\nexport const valUv = createValidateFn(untyped);\n" +
		"export const errU = createGetValidationErrorsFn<Untyped>();\nexport const errUv = createGetValidationErrorsFn(untyped);\n" +
		"export const encT = createJsonEncoderFn<Typed>();\nexport const encTv = createJsonEncoderFn(typed);\n" +
		"export const decT = createJsonDecoderFn<Typed>();\nexport const decTv = createJsonDecoderFn(typed);\n" +
		"export const encA = createJsonEncoderFn<CatchAll>();\nexport const encAv = createJsonEncoderFn(catchAll);\n" +
		"export const decA = createJsonDecoderFn<CatchAll>();\nexport const decAv = createJsonDecoderFn(catchAll);\n"
	session := setupStatic(t, map[string]string{"core.d.ts": staticCoreDTS, "errors.ts": source}, genDir)
	gen := session.Dispatch(protocol.Request{Op: protocol.OpGenerate})
	if gen.Error != "" {
		t.Fatalf("generate: %s", gen.Error)
	}
	for _, diag := range gen.Diagnostics {
		t.Errorf("no diagnostic expected, got %s %v", diag.Code, diag.Args)
	}
	code := staticTransform(t, session, "errors.ts")
	for _, pair := range [][2]string{{"encU", "encUv"}, {"decU", "decUv"}, {"valU", "valUv"}, {"errU", "errUv"}, {"encT", "encTv"}, {"decT", "decTv"}, {"encA", "encAv"}, {"decA", "decAv"}} {
		static := regexp.MustCompile(`export const ` + pair[0] + ` = (__rt_\w+);`).FindStringSubmatch(code)
		if static == nil || !strings.Contains(code, "export const "+pair[1]+" = "+static[1]+";") {
			t.Errorf("%s and %s must bind the same function:\n%s", pair[0], pair[1], code)
		}
	}
	untypedWord := regexp.MustCompile(`\b(any|unknown)\b`)
	var notFound, bad, catchAll, restoreBad string
	err := filepath.WalkDir(filepath.Join(genDir, "types"), func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".ts") {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(raw)
		if match := untypedWord.FindString(text); match != "" {
			t.Errorf("%s holds `%s`:\n%s", path, match, text)
		}
		if strings.Contains(text, "new RpcError(") && strings.Contains(text, "errorData") {
			restoreBad = text
		}
		if strings.Contains(filepath.ToSlash(path), "/w/") {
			if strings.Contains(text, "type: 'not-found'") {
				notFound = text
			}
			if strings.Contains(text, "type: 'bad'") {
				bad = text
			}
			if strings.Contains(text, "type: string") {
				catchAll = text
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	if notFound == "" || strings.Contains(notFound, "errorData") {
		t.Errorf("the error with no data must carry no errorData on its wire:\n%s", notFound)
	}
	if catchAll == "" || strings.Contains(catchAll, "errorData") {
		t.Errorf("the AnyRpcError wire must carry no errorData:\n%s", catchAll)
	}
	if !regexp.MustCompile(`\.errorData = __rt_\w+\(v\.errorData\)`).MatchString(restoreBad) {
		t.Errorf("the typed error's decoder must restore its errorData before building the error:\n%s", restoreBad)
	}
	if bad == "" || !strings.Contains(bad, "errorData?:") {
		t.Errorf("the typed error's wire must carry errorData:\n%s", bad)
	}
}

// TestStaticEmit_ErrorDataHoldingUnknown: a typed errorData is data like any other, so an `unknown` inside it stops a
// static build, in both call shapes, instead of reaching the generated modules.
func TestStaticEmit_ErrorDataHoldingUnknown(t *testing.T) {
	for _, call := range []string{"createJsonEncoderFn<T>()", "createJsonEncoderFn(sample)"} {
		genDir := t.TempDir()
		source := "import {createJsonEncoderFn} from '@mionjs/run-types';\nimport {RpcError} from '@mionjs/core';\n" +
			"type T = {ok: string} | RpcError<'bad', {meta: unknown}>;\nconst sample: T = {ok: 'a'};\n" +
			"export const enc = " + call + ";\n"
		session := setupStatic(t, map[string]string{"core.d.ts": staticCoreDTS, "errors.ts": source}, genDir)
		gen := session.Dispatch(protocol.Request{Op: protocol.OpGenerate})
		if gen.Error != "" {
			t.Fatalf("generate: %s", gen.Error)
		}
		found := false
		for _, diag := range gen.Diagnostics {
			if diag.Code == "static-data-untyped" && strings.Contains(strings.Join(diag.Args, " "), "errorData.meta") {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: want static-data-untyped at errorData.meta, got %+v", call, gen.Diagnostics)
		}
	}
}

// TestStaticEmit_UnknownErrorDataOutsideCatchAll: only the AnyRpcError catch-all may hold untyped errorData. Any other
// error that writes `unknown` data stops a static build at its errorData, in both call shapes, so no build that
// succeeds spells `unknown` for it.
func TestStaticEmit_UnknownErrorDataOutsideCatchAll(t *testing.T) {
	coreDTS := strings.TrimSuffix(staticCoreDTS, "}\n") +
		"  export class FatalError<ErrType extends string, ErrData = undefined> extends RpcError<ErrType, ErrData> {readonly isFatal?: true}\n}\n"
	for _, spelling := range []string{"RpcError<'x', unknown>", "FatalError<string, unknown>"} {
		for _, call := range []string{"createJsonEncoderFn<T>()", "createJsonEncoderFn(sample)"} {
			genDir := t.TempDir()
			source := "import {createJsonEncoderFn} from '@mionjs/run-types';\nimport {RpcError, FatalError} from '@mionjs/core';\n" +
				"type T = {ok: string} | " + spelling + ";\nconst sample: T = {ok: 'a'};\nexport const enc = " + call + ";\n"
			session := setupStatic(t, map[string]string{"core.d.ts": coreDTS, "errors.ts": source}, genDir)
			gen := session.Dispatch(protocol.Request{Op: protocol.OpGenerate})
			if gen.Error != "" {
				t.Fatalf("generate: %s", gen.Error)
			}
			found := false
			for _, diag := range gen.Diagnostics {
				if diag.Code == "static-data-untyped" && strings.Contains(strings.Join(diag.Args, " "), ".errorData") {
					found = true
				}
			}
			if !found {
				t.Errorf("%s, %s: want static-data-untyped at .errorData, got %+v", spelling, call, gen.Diagnostics)
			}
		}
	}
}
