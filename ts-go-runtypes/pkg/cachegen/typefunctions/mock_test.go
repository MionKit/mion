package typefunctions

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func mockTemplateFixture(texts []any, placeholders ...any) []*reflection.RunType {
	return []*reflection.RunType{{ID: "root", Kind: reflection.KindTemplateLiteral, Literal: map[string]any{
		"templateLiteral": map[string]any{"texts": texts, "placeholders": placeholders},
	}}}
}

func literalSpan(value any) map[string]any {
	return map[string]any{"kind": int(reflection.KindLiteral), "literal": value}
}

// mockBody is the body of root's entry, its pure function names replaced by the registered ones.
func mockBody(t *testing.T, nodes []*reflection.RunType, opts RenderOpts) string {
	t.Helper()
	text := joinEntries(t, FamilyByKey("mock").Collect(protocol.Dump{RunTypes: nodes}, opts, nil))
	if opts.EmitMode == constants.EmitTS {
		_, text, _ = strings.Cut(text, "function g_")
	}
	start, end := strings.LastIndex(text, "_root("), strings.LastIndex(text, "return ")
	if start < 0 || end < 0 {
		t.Fatalf("no mock entry in %q", text)
	}
	return mockDrawOf(strings.TrimPrefix(purefnLocalNames.Replace(text[start:end]), "_root"))
}

// TestMock_AtomicBodies pins each body in plain and typed output.
func TestMock_AtomicBodies(t *testing.T) {
	plain := RenderOpts{EmitMode: constants.EmitFunctions}
	typed := RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()}
	const text = "mockStringOf(c)"
	const anyPool = "const pool0=c.o.anyValuesList??c.d.anyValuesList;return pool0[mockInt(c.r,0,pool0.length-1)]"
	const symbol = "return mockSymbol(c.r,c.o.symbolName,c.o.symbolLength,c.o.symbolCharSet??c.d.stringCharSet)"
	// A quote, a backslash, the start of a template placeholder and a newline.
	const awkward, awkwardCode = "it's\\${x}\n", `'it\'s\\${x}\n'`
	const number = "mockNumberOf(c)"
	kind := func(kind reflection.ReflectionKind) []*reflection.RunType {
		return []*reflection.RunType{{ID: "root", Kind: kind}}
	}
	for _, row := range []struct {
		name         string
		nodes        []*reflection.RunType
		plain, typed string
	}{
		{"string", kind(reflection.KindString), "return mockStringOf(c,v)", "return mockStringOf(c,v)"},
		{"number", kind(reflection.KindNumber), "return mockNumberOf(c,v)", "return mockNumberOf(c,v)"},
		{"bigint", kind(reflection.KindBigInt), "return mockBigintOf(c,v)", "return mockBigintOf(c,v)"},
		{"boolean", kind(reflection.KindBoolean), "return mockBooleanOf(c,v)", "return mockBooleanOf(c,v)"},
		{"symbol", kind(reflection.KindSymbol), symbol, symbol},
		{"any", kind(reflection.KindAny), anyPool, anyPool},
		{"unknown", kind(reflection.KindUnknown), anyPool, anyPool},
		{"null", kind(reflection.KindNull), "return null", "return null"},
		{"undefined", kind(reflection.KindUndefined), "return undefined", "return undefined"},
		{"void", kind(reflection.KindVoid), "return undefined", "return undefined"},
		{"never", kind(reflection.KindNever), "throw new Error('Cannot mock never type.')", "throw new Error('Cannot mock never type.')"},
		{"empty enum", enumFixture()(), "throw new Error('Cannot mock enum without values.')", "throw new Error('Cannot mock enum without values.')"},
		{"enum", enumFixture("a", 1.0)(), "return enumValues0[mockEnumIndex(c.r,c.o.enumIndex,2)]", "return enumValues0[mockEnumIndex(c.r,c.o.enumIndex,2)]!"},
		{"string literal", literalFixture(awkward)(), "return " + awkwardCode, "return " + awkwardCode + " as T_root"},
		{"bigint literal", literalFixture("-12", "bigint")(), "return -12n", "return -12n as T_root"},
		{"template", mockTemplateFixture([]any{awkward, "-", ""}, map[string]any{"kind": int(reflection.KindNumber)}, map[string]any{"kind": int(reflection.KindString)}),
			`return 'it\'s\\${x}\n'+mockNumber(c.r,c.o.minNumber,c.o.maxNumber)+'-'+mockString(c.r,c.o.stringLength??mockInt(c.r,1,c.o.maxRandomStringLength),c.o.stringCharSet||c.d.stringCharSet)`, `return ('it\'s\\${x}\n'+mockNumber(c.r,c.o.minNumber,c.o.maxNumber)+'-'+mockString(c.r,c.o.stringLength??mockInt(c.r,1,c.o.maxRandomStringLength),c.o.stringCharSet||c.d.stringCharSet)) as T_root`},
		// 1e+06 is a number in the code, so JavaScript turns it into `1000000`.
		{"template literals", mockTemplateFixture([]any{"", "|", "|", "|", ""}, literalSpan(1000000.0), literalSpan(-5.0), literalSpan(1.5), literalSpan("12")),
			"return ''+1e+06+'|'+-5+'|'+1.5+'|'+'12'", "return (''+1e+06+'|'+-5+'|'+1.5+'|'+'12') as T_root"},
		{"template without layout", kind(reflection.KindTemplateLiteral), "return ''", "return ('') as T_root"},
	} {
		if got := mockBody(t, row.nodes, plain); got != "(c){"+row.plain+"}" {
			t.Errorf("%s, plain:\n got %s\nwant (c){%s}", row.name, got, row.plain)
		}
		got := mockBody(t, row.nodes, typed)
		if got != "(c:MockCall):T_root{"+row.typed+"}" && got != "(_c:MockCall):T_root{"+row.typed+"}" {
			t.Errorf("%s, typed:\n got %s\nwant %s", row.name, got, row.typed)
		}
	}
}

// TestMock_TypedOutput: no entry holds an untyped word, and each pure function is fetched with its type.
func TestMock_TypedOutput(t *testing.T) {
	nodes := map[string][]*reflection.RunType{
		"enum":     enumFixture("a", 1.0)(),
		"literal":  literalFixture("x")(),
		"bigint":   literalFixture("-12", "bigint")(),
		"template": mockTemplateFixture([]any{"a", "b", ""}, map[string]any{"kind": int(reflection.KindNumber)}, map[string]any{"kind": int(reflection.KindString)}),
	}
	for _, kind := range []reflection.ReflectionKind{
		reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindUndefined, reflection.KindNull, reflection.KindNever,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindBigInt, reflection.KindSymbol,
	} {
		nodes[fmt.Sprintf("kind %d", kind)] = []*reflection.RunType{{ID: "root", Kind: kind}}
	}
	for name, dump := range nodes {
		for _, opts := range []RenderOpts{{EmitMode: constants.EmitTS}, {EmitMode: constants.EmitTS, Profile: scriptcProfile()}} {
			_, factory, found := strings.Cut(joinEntries(t, FamilyByKey("mock").Collect(protocol.Dump{RunTypes: dump}, opts, nil)), "function g_")
			if !found || untypedWord.MatchString(factory) {
				t.Errorf("%s: missing or untyped: %s", name, factory)
			}
			if strings.Count(factory, "getPureFn") != strings.Count(factory, "getPureFn<__rt_pf") {
				t.Errorf("%s: untyped pure function: %s", name, factory)
			}
		}
	}
}

// TestMock_LiteralEntries: every literal but NaN gets an entry.
func TestMock_LiteralEntries(t *testing.T) {
	for _, row := range []struct {
		value   any
		covered bool
	}{
		{"\xed\xa0\x80", true}, {"a\xed\xbf\xbfb", true},
		{"\a", true}, {"\U000E0067", true}, {math.Inf(1), true}, {math.Inf(-1), true},
		{"\x00\b\v\f\x7f\u2028\ue000", true}, {"💩", true}, {1e300, true},
	} {
		for name, nodes := range map[string][]*reflection.RunType{
			"literal":     literalFixture(row.value)(),
			"enum":        enumFixture("x", row.value)(),
			"text":        mockTemplateFixture([]any{"x", row.value}, map[string]any{"kind": int(reflection.KindNumber)}),
			"placeholder": mockTemplateFixture([]any{"", ""}, literalSpan(row.value)),
		} {
			if _, isText := row.value.(string); name == "text" && !isText {
				continue
			}
			entries := joinEntries(t, FamilyByKey("mock").Collect(protocol.Dump{RunTypes: nodes}, RenderOpts{EmitMode: constants.EmitFunctions}, nil))
			if covered := strings.Contains(entries, "_root("); covered != row.covered {
				t.Errorf("%s %q: generated %v, want %v", name, row.value, covered, row.covered)
			}
		}
	}
}

// TestMock_BadBigintLiteral: a bigint literal that is not a decimal never reaches the code.
func TestMock_BadBigintLiteral(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("a bigint literal of `1;x` rendered")
		}
	}()
	mockBody(t, literalFixture("1;x", "bigint")(), RenderOpts{EmitMode: constants.EmitFunctions})
}

// TestMock_EnumTexts: an enum text is quoted like any other.
func TestMock_EnumTexts(t *testing.T) {
	text := joinEntries(t, FamilyByKey("mock").Collect(protocol.Dump{RunTypes: enumFixture("it's\\${x}\n")()}, RenderOpts{EmitMode: constants.EmitFunctions}, nil))
	if want := `['it\'s\\${x}\n']`; !strings.Contains(text, want) {
		t.Errorf("got %s, want %s in it", text, want)
	}
}

// TestMock_PlaceholderKinds pins mockPlaceholder over every kind: one it does not name adds no text, as in the walker.
func TestMock_PlaceholderKinds(t *testing.T) {
	covered := map[reflection.ReflectionKind]string{
		reflection.KindLiteral: "'x'",
		reflection.KindNumber:  "mockNumber(",
		reflection.KindBigInt:  "mockBigint(",
		reflection.KindString:  "mockString(",
		reflection.KindAny:     "mockString(",
		reflection.KindUnknown: "mockString(",
	}
	for kind := reflection.KindRef; kind < reflection.NumKinds; kind++ {
		span := map[string]any{"kind": int(kind), "literal": "x"}
		body := mockBody(t, mockTemplateFixture([]any{"<", ">"}, span), RenderOpts{EmitMode: constants.EmitFunctions})
		want, ok := covered[kind]
		if !ok {
			if body != "(c){return '<'+'>'}" {
				t.Errorf("kind %d: got %s", kind, body)
			}
			continue
		}
		if !strings.HasPrefix(body, "(c){return '<'+"+want) || !strings.HasSuffix(body, "+'>'}") {
			t.Errorf("kind %d: got %s, want %s", kind, body, want)
		}
	}
}

// dateMockEmitter can write a date in its own entry, so an array calls a child MockEmitter has no code for.
type dateMockEmitter struct {
	MockEmitter
	ownEntry, coversDate bool
}

func (emitter dateMockEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, expected CodeType) RTCode {
	if emitter.coversDate && rt.Kind == reflection.KindInfer {
		return expr("'2020-01-01'")
	}
	return emitter.MockEmitter.EmitVisitor(rt, ctx, expected)
}

func (emitter dateMockEmitter) IsRTInlined(ctx *InlineContext) bool {
	return !(emitter.ownEntry && ctx.RT.Kind == reflection.KindInfer) && DefaultIsRTInlined(ctx)
}

// TestMock_MissingKindsAndDiskCache: no mock code leaves no entry, diagnostic or file, so a later build with it works.
func TestMock_MissingKindsAndDiskCache(t *testing.T) {
	date := *mockCodeless()
	date.ID = "date"
	for _, row := range []struct {
		name     string
		ownEntry bool
		missing  string
		later    int
	}{
		{"inlined child", false, "list", 1},
		{"child with its own entry", true, "date", 2},
	} {
		t.Run(row.name, func(t *testing.T) {
			child := date
			dump := protocol.Dump{RunTypes: []*reflection.RunType{{ID: "list", Kind: reflection.KindArray, Child: makeRef(child.ID)}, &child}}
			lookup := newFakeLookup()
			lookup.setEach("list", child.ID)
			root := t.TempDir()
			spec := FamilyByKey("mock")
			collect := func(emitter Emitter) (string, int) {
				var sink []diagnostics.Diagnostic
				sites := map[string][]diagnostics.Site{ProvenanceKey("list", spec.Settings.Tag): {{FilePath: "/x.ts", StartLine: 1, StartCol: 1}}}
				spec.Emitter = emitter
				opts := RenderOpts{EmitMode: constants.EmitFunctions, Store: diskcache.New(root, "fp"), Lookup: lookup, DiagSink: &sink, ProvenanceSites: sites, RootedSites: sites}
				graph := spec.Collect(dump, opts, []ExtraRoot{{ID: "list"}})
				graph.Cascade()
				if len(sink) > 0 {
					t.Errorf("a missing kind is no finding: %v", sink)
				}
				return joinEntries(t, graph), len(graph)
			}
			cold, _ := collect(dateMockEmitter{ownEntry: row.ownEntry})
			warm, _ := collect(dateMockEmitter{ownEntry: row.ownEntry})
			if strings.Contains(cold, "_list'") || strings.Contains(cold, "_date'") || cold != warm {
				t.Errorf("a missing kind must leave no entry\ncold: %s\nwarm: %s", cold, warm)
			}
			if files, _ := filepath.Glob(filepath.Join(root, "fp", row.missing, "*")); len(files) > 0 {
				t.Errorf("a missing kind must leave no file, got %v", files)
			}
			if later, count := collect(dateMockEmitter{ownEntry: row.ownEntry, coversDate: true}); count != row.later || !strings.Contains(later, "_list'") {
				t.Errorf("a build with the code must emit %d entries, got %d: %s", row.later, count, later)
			}
		})
	}
}

var purefnLocalNames = func() *strings.Replacer {
	var pairs []string
	for name, id := range map[string]string{
		"mockNumberOf": purefnids.MockNumberOf, "mockStringOf": purefnids.MockStringOf, "mockBooleanOf": purefnids.MockBooleanOf,
		"mockBigintOf": purefnids.MockBigintOf, "mockDateOf": purefnids.MockDateOf, "mockIsAbsent": purefnids.MockIsAbsent,
		"mockInt": purefnids.MockInt, "mockEnumIndex": purefnids.MockEnumIndex, "mockNumber": purefnids.MockNumber, "mockBigint": purefnids.MockBigint,
		"mockBoolean": purefnids.MockBoolean, "mockString": purefnids.MockString, "mockSymbol": purefnids.MockSymbol,
		"mockItemContext": purefnids.MockItemContext, "mockSlotContext": purefnids.MockSlotContext,
		"mockPropertyProbability": purefnids.MockPropertyProbability, "mockUnionArm": purefnids.MockUnionArm, "mockEnter": purefnids.MockEnter,
		"mockPastLimit": purefnids.MockPastLimit, "mockUnionStart": purefnids.MockUnionStart, "mockUnionNext": purefnids.MockUnionNext,
		"mockDate": purefnids.MockDate, "mockDateText": purefnids.MockDateText, "mockTimeText": purefnids.MockTimeText,
		"mockDurationText": purefnids.MockDurationText, "mockNeedsTemporal": purefnids.MockNeedsTemporal,
		"mockRegExp": purefnids.MockRegExp, "mockFunction": purefnids.MockFunction, "mockInstance": purefnids.MockInstance,
		"mockPick": purefnids.MockPick, "mockChars": purefnids.MockChars, "mockUuidV4": purefnids.MockUuidV4, "mockUuidV7": purefnids.MockUuidV7,
		"mockCardNumber": purefnids.MockCardNumber, "mockIp": purefnids.MockIp, "mockFloat": purefnids.MockFloat, "mockMultiple": purefnids.MockMultiple,
		"mockAttemptContext": purefnids.MockAttemptContext, "mockSamplingError": purefnids.MockSamplingError,
		"mockIsNew": purefnids.MockIsNew, "mockKeyOrder": purefnids.MockKeyOrder, "mockTryOther": purefnids.MockTryOther, "mockNarrow": purefnids.MockNarrow, "mockRecordFits": purefnids.MockRecordFits,
		"mockRedraw": purefnids.MockRedraw, "mockNoSample": purefnids.MockNoSample, "mockGenerated": purefnids.MockGenerated,
		"cityShapes": purefnids.CityShapes, "firstNameShapes": purefnids.FirstNameShapes,
		"mockBigintRange": purefnids.MockBigintRange, "mockBigintMultiple": purefnids.MockBigintMultiple,
		"mockEpochMs": purefnids.MockEpochMs, "mockNextMonth": purefnids.MockNextMonth, "mockDateLayout": purefnids.MockDateLayout,
		"mockTimeLayout": purefnids.MockTimeLayout, "mockDateTimeLayout": purefnids.MockDateTimeLayout, "mockTemporalKey": purefnids.MockTemporalKey,
	} {
		pairs = append(pairs, pureFnAliasFor(id), name, "'"+id+"'", "'_rt:"+name+"'")
	}
	return strings.NewReplacer(pairs...)
}()
