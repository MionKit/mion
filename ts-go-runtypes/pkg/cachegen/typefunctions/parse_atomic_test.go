package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func compileParseRoot(t *testing.T, rt *reflection.RunType, options []string) (code string, isNoop bool, isUnsupported bool, codes []string) {
	t.Helper()
	walker := NewWalker(rt, "prs_root", ParseEmitter{})
	walker.RefTable = map[string]*reflection.RunType{rt.ID: rt}
	if len(options) > 0 {
		walker.VariantOptions = make(map[string]bool, len(options))
		for _, opt := range options {
			walker.VariantOptions[opt] = true
		}
	}
	var sink []diagnostics.Diagnostic
	walker.DiagSink = &sink
	inner, noop, unsupported := walker.Compile()
	for _, finding := range walker.findings {
		codes = append(codes, finding.Code)
	}
	if unsupported {
		return "", false, true, codes
	}
	items := walker.ContextItems.liveIn(inner)
	return strings.Join(append(items, inner), "\n"), noop, false, codes
}

func TestParseEmitter_PlainPrimitives(t *testing.T) {
	cases := []struct {
		name     string
		rt       *reflection.RunType
		wantAll  []string
		wantNoop bool
	}{
		{
			name:     "any",
			rt:       &reflection.RunType{ID: "any", Kind: reflection.KindAny},
			wantAll:  []string{"return v"},
			wantNoop: true,
		},
		{
			name:     "unknown",
			rt:       &reflection.RunType{ID: "unk", Kind: reflection.KindUnknown},
			wantAll:  []string{"return v"},
			wantNoop: true,
		},
		{
			name:    "string",
			rt:      &reflection.RunType{ID: "str", Kind: reflection.KindString},
			wantAll: []string{"typeof v !== 'string'", "utl.serializationError([], 'string')", "return v"},
		},
		{
			name:    "boolean",
			rt:      &reflection.RunType{ID: "bool", Kind: reflection.KindBoolean},
			wantAll: []string{"typeof v !== 'boolean'", "utl.serializationError([], 'boolean')", "return v"},
		},
		{
			name:    "null",
			rt:      &reflection.RunType{ID: "nul", Kind: reflection.KindNull},
			wantAll: []string{"v !== null", "utl.serializationError([], 'null')", "return v"},
		},
		{
			name:    "undefined",
			rt:      &reflection.RunType{ID: "undef", Kind: reflection.KindUndefined},
			wantAll: []string{"v !== undefined && v !== null", "utl.serializationError([], 'undefined')", "v = undefined", "return v"},
		},
		{
			name:    "void",
			rt:      &reflection.RunType{ID: "void", Kind: reflection.KindVoid},
			wantAll: []string{"v !== undefined && v !== null", "utl.serializationError([], 'void')", "v = undefined", "return v"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, noop, unsupported, _ := compileParseRoot(t, tc.rt, nil)
			if unsupported {
				t.Fatalf("unexpected unsupported for %s", tc.name)
			}
			if noop != tc.wantNoop {
				t.Errorf("isNoop = %v, want %v\ncode:\n%s", noop, tc.wantNoop, code)
			}
			for _, want := range tc.wantAll {
				if !strings.Contains(code, want) {
					t.Errorf("want code to contain %q, got:\n%s", want, code)
				}
			}
		})
	}
}

func TestParseEmitter_NumberModes(t *testing.T) {
	rt := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	cases := []struct {
		name    string
		options []string
		want    []string
		notWant []string
	}{
		{
			name: "isFinite default",
			want: []string{
				"typeof v !== 'number'",
				"utl.serializationError([], 'number')",
				"!Number.isFinite(v)",
				"utl.validationError([{path: [], expected: 'number'}])",
			},
		},
		{
			name:    "notNaN",
			options: []string{"numberNotNaN"},
			want: []string{
				"typeof v !== 'number'",
				"utl.serializationError([], 'number')",
				"Number.isNaN(v)",
				"utl.validationError([{path: [], expected: 'number'}])",
			},
			notWant: []string{"isFinite"},
		},
		{
			name:    "typeof",
			options: []string{"numberTypeof"},
			want: []string{
				"typeof v !== 'number'",
				"utl.serializationError([], 'number')",
			},
			notWant: []string{"isFinite", "isNaN", "validationError"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _, unsupported, _ := compileParseRoot(t, rt, tc.options)
			if unsupported {
				t.Fatalf("unexpected unsupported for %s", tc.name)
			}
			for _, want := range tc.want {
				if !strings.Contains(code, want) {
					t.Errorf("want code to contain %q, got:\n%s", want, code)
				}
			}
			for _, bad := range tc.notWant {
				if strings.Contains(code, bad) {
					t.Errorf("must not contain %q, got:\n%s", bad, code)
				}
			}
		})
	}
}

func TestParseEmitter_WireConvertedAtomics(t *testing.T) {
	t.Run("bigint", func(t *testing.T) {
		rt := &reflection.RunType{ID: "bi", Kind: reflection.KindBigInt}
		code, _, unsupported, _ := compileParseRoot(t, rt, nil)
		if unsupported {
			t.Fatal("unexpected unsupported for bigint")
		}
		guardIdx := strings.Index(code, "typeof v !== 'string' || !reBigWire.test(v)")
		castIdx := strings.Index(code, "v = BigInt(v)")
		if guardIdx < 0 || castIdx < 0 || guardIdx >= castIdx {
			t.Fatalf("bigint wire guard must precede BigInt(v), got:\n%s", code)
		}
		if !strings.Contains(code, "const reBigWire = /^-?[0-9]+$/") {
			t.Errorf("expected hoisted reBigWire regex, got:\n%s", code)
		}
		if !strings.Contains(code, "utl.serializationError([], 'bigint')") {
			t.Errorf("expected bigint SerializationError, got:\n%s", code)
		}
	})

	t.Run("Date", func(t *testing.T) {
		rt := &reflection.RunType{ID: "dt", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
		code, _, unsupported, _ := compileParseRoot(t, rt, nil)
		if unsupported {
			t.Fatal("unexpected unsupported for Date")
		}
		guardIdx := strings.Index(code, "typeof v !== 'string'")
		ctorIdx := strings.Index(code, "new Date(v)")
		nanIdx := strings.Index(code, "Number.isNaN(d0.getTime())")
		if guardIdx < 0 || ctorIdx < 0 || nanIdx < 0 || !(guardIdx < ctorIdx && ctorIdx < nanIdx) {
			t.Fatalf("Date must guard string before new Date(v) and check isNaN after, got:\n%s", code)
		}
		if !strings.Contains(code, "utl.serializationError([], 'date')") {
			t.Errorf("expected date SerializationError, got:\n%s", code)
		}
	})

	t.Run("URL", func(t *testing.T) {
		rt := &reflection.RunType{ID: "url", Kind: reflection.KindClass, SubKind: reflection.SubKindUrl}
		code, _, unsupported, _ := compileParseRoot(t, rt, nil)
		if unsupported {
			t.Fatal("unexpected unsupported for URL")
		}
		guardIdx := strings.Index(code, "typeof v !== 'string'")
		ctorIdx := strings.Index(code, "new URL(v)")
		if guardIdx < 0 || ctorIdx < 0 || guardIdx >= ctorIdx {
			t.Fatalf("URL wire guard must precede new URL(v), got:\n%s", code)
		}
		if !strings.Contains(code, "try {v = new URL(v);} catch {throw utl.serializationError([], 'URL');}") {
			t.Errorf("expected try/catch around new URL(v), got:\n%s", code)
		}
	})

	temporalSubKinds := []reflection.ReflectionSubKind{
		reflection.SubKindTemporalInstant,
		reflection.SubKindTemporalZonedDateTime,
		reflection.SubKindTemporalPlainDate,
		reflection.SubKindTemporalPlainTime,
		reflection.SubKindTemporalPlainDateTime,
		reflection.SubKindTemporalPlainYearMonth,
		reflection.SubKindTemporalPlainMonthDay,
		reflection.SubKindTemporalDuration,
	}
	for _, subKind := range temporalSubKinds {
		info, ok := reflection.TemporalInfoBySubKind(subKind)
		if !ok {
			t.Fatalf("missing TemporalInfo for subKind %d", subKind)
		}
		t.Run(info.Builtin, func(t *testing.T) {
			rt := &reflection.RunType{ID: "tmp_" + info.Name, Kind: reflection.KindClass, SubKind: info.SubKind}
			code, _, unsupported, _ := compileParseRoot(t, rt, nil)
			if unsupported {
				t.Fatalf("unexpected unsupported for %s", info.Builtin)
			}
			guardIdx := strings.Index(code, "typeof v !== 'string'")
			fromCall := info.Builtin + ".from(v)"
			fromIdx := strings.Index(code, fromCall)
			if guardIdx < 0 || fromIdx < 0 || guardIdx >= fromIdx {
				t.Fatalf("%s wire guard must precede %s, got:\n%s", info.Builtin, fromCall, code)
			}
			wantCatch := "try {v = " + fromCall + ";} catch {throw utl.serializationError([], '" + info.Builtin + "');}"
			if !strings.Contains(code, wantCatch) {
				t.Errorf("want %q in:\n%s", wantCatch, code)
			}
		})
	}
}

func TestParseEmitter_LiteralsEnumsAndTemplateLiterals(t *testing.T) {
	t.Run("string literal", func(t *testing.T) {
		rt := &reflection.RunType{ID: "litS", Kind: reflection.KindLiteral, Literal: "admin"}
		code, _, unsupported, _ := compileParseRoot(t, rt, nil)
		if unsupported {
			t.Fatal("unexpected unsupported")
		}
		if !strings.Contains(code, "if (v !== 'admin') throw utl.serializationError([], 'literal');") {
			t.Errorf("unexpected string literal code:\n%s", code)
		}
	})

	t.Run("number literal", func(t *testing.T) {
		rt := &reflection.RunType{ID: "litN", Kind: reflection.KindLiteral, Literal: float64(42)}
		code, _, unsupported, _ := compileParseRoot(t, rt, nil)
		if unsupported {
			t.Fatal("unexpected unsupported")
		}
		if !strings.Contains(code, "if (v !== 42) throw utl.serializationError([], 'literal');") {
			t.Errorf("unexpected number literal code:\n%s", code)
		}
	})

	t.Run("boolean literal", func(t *testing.T) {
		rt := &reflection.RunType{ID: "litB", Kind: reflection.KindLiteral, Literal: true}
		code, _, unsupported, _ := compileParseRoot(t, rt, nil)
		if unsupported {
			t.Fatal("unexpected unsupported")
		}
		if !strings.Contains(code, "if (v !== true) throw utl.serializationError([], 'literal');") {
			t.Errorf("unexpected boolean literal code:\n%s", code)
		}
	})

	t.Run("bigint literal", func(t *testing.T) {
		rt := &reflection.RunType{ID: "litBI", Kind: reflection.KindLiteral, Literal: "9007199254740993", Flags: []string{"bigint"}}
		code, _, unsupported, _ := compileParseRoot(t, rt, nil)
		if unsupported {
			t.Fatal("unexpected unsupported")
		}
		guardIdx := strings.Index(code, "typeof v !== 'string' || !reBigWire.test(v)")
		castIdx := strings.Index(code, "v = BigInt(v)")
		eqIdx := strings.Index(code, "v !== 9007199254740993n")
		if guardIdx < 0 || castIdx < 0 || eqIdx < 0 || !(guardIdx < castIdx && castIdx < eqIdx) {
			t.Fatalf("bigint literal must guard wire -> BigInt(v) -> compare, got:\n%s", code)
		}
	})

	t.Run("symbol literal unsupported", func(t *testing.T) {
		rt := &reflection.RunType{ID: "litSym", Kind: reflection.KindLiteral, Literal: map[string]any{"symbol": "s"}, Flags: []string{"symbol"}}
		_, _, unsupported, _ := compileParseRoot(t, rt, nil)
		if !unsupported {
			t.Fatal("expected symbol literal to be unsupported (CodeNS)")
		}
	})

	t.Run("mixed enum", func(t *testing.T) {
		rt := &reflection.RunType{ID: "en", Kind: reflection.KindEnum, Values: []any{"A", float64(1)}}
		code, _, unsupported, _ := compileParseRoot(t, rt, nil)
		if unsupported {
			t.Fatal("unexpected unsupported")
		}
		if !strings.Contains(code, "if (!(v === 'A' || v === 1)) throw utl.serializationError([], 'enum');") {
			t.Errorf("unexpected enum code:\n%s", code)
		}
	})

	t.Run("empty enum", func(t *testing.T) {
		rt := &reflection.RunType{ID: "enEmpty", Kind: reflection.KindEnum}
		code, _, unsupported, _ := compileParseRoot(t, rt, nil)
		if unsupported {
			t.Fatal("unexpected unsupported")
		}
		if !strings.Contains(code, "throw utl.serializationError([], 'enum');") {
			t.Errorf("unexpected empty enum code:\n%s", code)
		}
	})

	t.Run("template literal", func(t *testing.T) {
		rt := &reflection.RunType{
			ID:   "tl",
			Kind: reflection.KindTemplateLiteral,
			Literal: map[string]any{
				"templateLiteral": map[string]any{
					"texts":        []any{"user_", ""},
					"placeholders": []any{"number"},
				},
			},
		}
		code, _, unsupported, _ := compileParseRoot(t, rt, nil)
		if unsupported {
			t.Fatal("unexpected unsupported")
		}
		wireIdx := strings.Index(code, "if (typeof v !== 'string') throw utl.serializationError([], 'templateLiteral');")
		reIdx := strings.Index(code, "if (!reTL0.test(v)) throw utl.validationError([{path: [], expected: 'templateLiteral'}]);")
		if wireIdx < 0 || reIdx < 0 || wireIdx >= reIdx {
			t.Fatalf("template literal must check typeof string before regex, got:\n%s", code)
		}
		if !strings.Contains(code, "const reTL0 = new RegExp(") {
			t.Errorf("expected hoisted template literal regex, got:\n%s", code)
		}
	})

	t.Run("template literal without regex payload degrades to string wire check", func(t *testing.T) {
		rt := &reflection.RunType{ID: "tlNoRe", Kind: reflection.KindTemplateLiteral}
		code, _, unsupported, _ := compileParseRoot(t, rt, nil)
		if unsupported {
			t.Fatal("unexpected unsupported")
		}
		if !strings.Contains(code, "typeof v !== 'string'") {
			t.Errorf("expected string wire check, got:\n%s", code)
		}
		if strings.Contains(code, "reTL") || strings.Contains(code, "validationError") {
			t.Errorf("must not emit regex or validationError without template payload, got:\n%s", code)
		}
	})
}

func TestParseEmitter_NonDataLeavesUnsupported(t *testing.T) {
	cases := []struct {
		name string
		rt   *reflection.RunType
	}{
		{"never", &reflection.RunType{ID: "nv", Kind: reflection.KindNever}},
		{"symbol", &reflection.RunType{ID: "sym", Kind: reflection.KindSymbol}},
		{"regexp", &reflection.RunType{ID: "re", Kind: reflection.KindRegexp}},
		{"function", &reflection.RunType{ID: "fn", Kind: reflection.KindFunction}},
		{"method", &reflection.RunType{ID: "m", Kind: reflection.KindMethod}},
		{"methodSignature", &reflection.RunType{ID: "ms", Kind: reflection.KindMethodSignature}},
		{"callSignature", &reflection.RunType{ID: "cs", Kind: reflection.KindCallSignature}},
		{"promise", &reflection.RunType{ID: "pr", Kind: reflection.KindPromise}},
		{"nonSerializable", &reflection.RunType{ID: "ns", Kind: reflection.KindClass, SubKind: reflection.SubKindNonSerializable}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, unsupported, _ := compileParseRoot(t, tc.rt, nil)
			if !unsupported {
				t.Errorf("expected %s to return CodeNS (unsupported)", tc.name)
			}
		})
	}
}

func TestParseEmitter_AtomicFormatsAndParamValidation(t *testing.T) {
	t.Run("string format gates error array behind validate check", func(t *testing.T) {
		rt := &reflection.RunType{
			ID:   "sf",
			Kind: reflection.KindString,
			FormatAnnotation: &reflection.FormatAnnotation{
				Name:   "stringFormat",
				Params: map[string]any{"minLength": float64(3)},
			},
		}
		code, _, unsupported, diags := compileParseRoot(t, rt, nil)
		if unsupported {
			t.Fatal("unexpected unsupported")
		}
		if len(diags) != 0 {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		wireIdx := strings.Index(code, "typeof v !== 'string'")
		coldIdx := strings.Index(code, "if (!(")
		erIdx := strings.Index(code, "const er = []")
		throwIdx := strings.Index(code, "utl.validationError(er)")
		if wireIdx < 0 || coldIdx < 0 || erIdx < 0 || throwIdx < 0 || !(wireIdx < coldIdx && coldIdx < erIdx && erIdx < throwIdx) {
			t.Fatalf("format check must run after wire check and allocate er only inside cold branch, got:\n%s", code)
		}
	})

	t.Run("empty format params emit no error array or validationError", func(t *testing.T) {
		rt := &reflection.RunType{
			ID:   "sfEmpty",
			Kind: reflection.KindString,
			FormatAnnotation: &reflection.FormatAnnotation{
				Name:   "stringFormat",
				Params: map[string]any{},
			},
		}
		code, _, unsupported, diags := compileParseRoot(t, rt, nil)
		if unsupported {
			t.Fatal("unexpected unsupported")
		}
		if len(diags) != 0 {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		if strings.Contains(code, "const er = []") || strings.Contains(code, "validationError") {
			t.Errorf("empty format params must not allocate er or throw validationError, got:\n%s", code)
		}
	})

	t.Run("invalid format params emit CodeFMTInvalidParams diagnostic", func(t *testing.T) {
		rt := &reflection.RunType{
			ID:   "sfBad",
			Kind: reflection.KindString,
			FormatAnnotation: &reflection.FormatAnnotation{
				Name:   "stringFormat",
				Params: map[string]any{"minLength": float64(10), "maxLength": float64(2)},
			},
		}
		_, _, unsupported, codes := compileParseRoot(t, rt, nil)
		if unsupported {
			t.Fatal("unexpected unsupported")
		}
		found := false
		for _, code := range codes {
			if code == diagnostics.CodeFMTInvalidParams {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected CodeFMTInvalidParams diagnostic, got: %v", codes)
		}
	})

	t.Run("module render for numberMode variants on parseClone", func(t *testing.T) {
		dump := protocol.Dump{
			RunTypes: []*reflection.RunType{{ID: "num", Kind: reflection.KindNumber}},
			Sites: []protocol.Site{
				{File: "call.ts", Pos: 0, ID: "num", Demand: []protocol.SiteDemand{{FamilyTag: "prs"}}},
				{File: "call.ts", Pos: 10, ID: "num", Demand: []protocol.SiteDemand{{FamilyTag: "prs", VariantSuffix: "NT", Options: []string{"numberTypeof"}}}},
				{File: "call.ts", Pos: 20, ID: "num", Demand: []protocol.SiteDemand{{FamilyTag: "prs", VariantSuffix: "NM", Options: []string{"numberNotNaN"}}}},
			},
		}
		out := joinEntries(t, FamilyByKey("parseClone").Collect(dump, RenderOpts{EmitMode: "both"}, nil))
		for _, want := range []string{"!Number.isFinite(v)", "Number.isNaN(v)", "utl.serializationError([], 'number')"} {
			if !strings.Contains(out, want) {
				t.Errorf("want rendered parseClone module to contain %q, got:\n%s", want, out)
			}
		}
	})
}
