package typefunctions

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

type mockParams = map[string]any

func mockVal(val any) mockParams { return mockParams{"val": val} }

func mockSamplesOf(samples ...any) mockParams { return mockParams{"mockSamples": samples} }

func mockFormatted(id string, kind reflection.ReflectionKind, name string, params mockParams) *reflection.RunType {
	node := &reflection.RunType{ID: id, Kind: kind, FormatAnnotation: &reflection.FormatAnnotation{Name: name, Params: params}}
	if kind == reflection.KindClass {
		node.SubKind, node.TypeName = reflection.SubKindUrl, "URL"
		if name == "nativeDate" {
			node.SubKind, node.TypeName = reflection.SubKindDate, "Date"
		} else if info, isTemporal := reflection.TemporalInfoByFormatName(name); isTemporal {
			node.SubKind, node.TypeName = info.SubKind, info.Name
		}
	}
	return node
}

type mockFormatRow struct {
	title  string
	kind   reflection.ReflectionKind
	name   string
	params mockParams
	// want is the draw. Empty: the mock throws `mockWrongRules`.
	want string
}

var mockFormatRows = func() []mockFormatRow {
	const text, number, bigint, class = reflection.KindString, reflection.KindNumber, reflection.KindBigInt, reflection.KindClass
	pattern := func(samples ...any) mockParams { return mockParams{"source": "^a$", "mockSamples": samples} }
	return []mockFormatRow{
		{"no param", text, "stringFormat", nil, "mockChars(c.r,mockInt(c.r,1,16))"},
		{"a maximum", text, "stringFormat", mockParams{"maxLength": 5.0}, "mockChars(c.r,mockInt(c.r,0,5))"},
		{"a minimum", text, "stringFormat", mockParams{"minLength": 3.0}, "mockChars(c.r,mockInt(c.r,3,11))"},
		{"a length", text, "stringFormat", mockParams{"length": 4.0}, "mockChars(c.r,4)"},
		{"a character set", text, "stringFormat", mockParams{"allowedChars": mockVal("ab"), "minLength": 2.0}, `mockChars(c.r,mockInt(c.r,2,10),"ab")`},
		{"a character set, never empty", text, "stringFormat", mockParams{"allowedChars": mockVal("ab"), "maxLength": 2.0}, `mockChars(c.r,Math.max(1,mockInt(c.r,0,2)),"ab")`},
		{"disallowed characters", text, "stringFormat", mockParams{"disallowedChars": mockParams{"val": "<", "mockSamples": "xy"}, "length": 2.0}, `mockChars(c.r,2,"xy")`},
		{"allowed values", text, "stringFormat", mockParams{"allowedValues": mockVal([]any{"a", "b"})}, `mockPick(c.r,["a","b"])`},
		{"no allowed value", text, "stringFormat", mockParams{"allowedValues": mockVal([]any{})}, `""`},
		{"samples", text, "stringFormat", mockParams{"mockSamples": []any{"a'b", "c"}}, `mockPick(c.r,["a'b","c"])`},
		{"samples that fit", text, "stringFormat", mockParams{"mockSamples": []any{"a", "bbb"}, "maxLength": 2.0}, `mockPick(c.r,["a"])`},
		{"pattern samples", text, "stringFormat", mockParams{"pattern": pattern("a")}, `mockPick(c.r,["a"])`},
		{"an empty sample list beside a pattern", text, "stringFormat", mockParams{"mockSamples": []any{}, "pattern": pattern("a")}, `mockPick(c.r,["a"])`},
		{"an empty sample list alone", text, "stringFormat", mockParams{"mockSamples": []any{}, "length": 4.0}, "mockChars(c.r,4)"},
		{"disallowed values", text, "stringFormat", mockParams{"disallowedValues": mockParams{"val": []any{"x"}, "mockSamples": []any{"y"}}}, `mockPick(c.r,["y"])`},
		{"JSON text", text, "stringFormat", mockParams{"contentMediaType": "application/json"}, `"{}"`},
		{"JSON in base64", text, "stringFormat", mockParams{"contentMediaType": "application/json", "contentEncoding": "base64"}, `"e30="`},
		{"a pattern, no sample left", text, "stringFormat", mockParams{"pattern": pattern("aaa"), "maxLength": 1.0}, `mockNoSample()`},
		{"a refused annotation", text, "stringFormat", mockParams{"rt$refused": "why"}, ""},
		{"a generator", text, "stringFormat", mockParams{"generator": "city"}, `mockGenerated("city",cityShapes(),{},c.r)`},
		{"a generator with every rule", text, "stringFormat", mockParams{"generator": "city", "minLength": 2.0, "maxLength": 9.0, "mockSamples": []any{"x"},
			"transform": mockParams{}, "pattern": mockParams{"source": `^\w+$`, "flags": "u", "mockSamples": []any{}}, "allowedChars": mockParams{"val": "", "ignoreCase": true},
			"disallowedChars": mockVal("<\""), "disallowedValues": mockParams{"val": []any{"a", "b"}, "ignoreCase": false}, "isRegex": false,
			"contentMediaType": "text/plain", "contentEncoding": "base64"},
			`mockGenerated("city",cityShapes(),{minLength:2,maxLength:9,pattern:{source:"^\\w+$",flags:"u"},allowedChars:{val:"",ignoreCase:true},` +
				`disallowedChars:{val:"<\""},disallowedValues:{val:["a","b"],ignoreCase:false},isRegex:false,contentMediaType:"text/plain",contentEncoding:"base64"},c.r)`},
		{"a generator with rules of no value", text, "stringFormat", mockParams{"generator": "city", "disallowedValues": mockParams{"ignoreCase": true}, "allowedChars": mockParams{}}, `mockGenerated("city",cityShapes(),{},c.r)`},
		{"allowed values before a generator", text, "stringFormat", mockParams{"generator": "city", "allowedValues": mockVal([]any{"a"})}, `mockPick(c.r,["a"])`},
		{"a registered generator", text, "stringFormat", mockParams{"generator": "mine", "length": 4.0}, `c.f.generator("mine","root",c.r)`},
		{"a generator that is no name", text, "stringFormat", mockParams{"generator": nil}, ""},
		{"a generator with a pattern of no source", text, "stringFormat", mockParams{"generator": "city", "pattern": mockVal("x")}, ""},
		{"uuid 4", text, "uuid", mockParams{"version": "4"}, "mockUuidV4(c.r)"},
		{"uuid 7", text, "uuid", mockParams{"version": "7"}, "mockUuidV7(c.r)"},
		{"any card", text, "creditCard", nil, "mockCardNumber(c.r,undefined,c.o.testCreditCards)"},
		{"a card of a network", text, "creditCard", mockParams{"networks": []any{"visa"}}, `mockCardNumber(c.r,["visa"],c.o.testCreditCards)`},
		{"ip", text, "ip", mockParams{"version": 4.0, "allowPort": true}, "mockIp(c.r,4,false,true)"},
		{"any ip", text, "ip", mockParams{"allowLocalHost": true}, "mockIp(c.r,0,true,false)"},
		{"domain", text, "domain", nil, `"example.com"`},
		{"domain samples", text, "domain", mockSamplesOf("a.io"), `mockPick(c.r,["a.io"])`},
		{"domain parts", text, "domain", mockParams{"names": mockSamplesOf("ana"), "tld": mockParams{}}, `mockPick(c.r,["ana"])+"."+"com"`},
		{"a domain that may not fit", text, "domain", mockParams{"mockSamples": []any{"a.io", "long.example"}, "maxLength": 5.0}, `mockRedraw(()=>mockPick(c.r,["a.io","long.example"]),undefined,5)`},
		{"email", text, "email", mockParams{"maxLength": 16.0}, `"john@example.com"`},
		{"email parts", text, "email", mockParams{"localPart": mockParams{"length": 3.0}}, `mockChars(c.r,3)+"@"+"example.com"`},
		{"an email that may not fit", text, "email", mockParams{"maxLength": 15.0}, `mockRedraw(()=>"john@example.com",undefined,15)`},
		{"an email whose local part has no sample", text, "email", mockParams{"localPart": mockParams{"pattern": pattern()}}, `mockNoSample()+"@"+"example.com"`},
		{"an email of a generator", text, "email", mockParams{"localPart": mockParams{"generator": "firstName", "maxLength": 5.0}, "maxLength": 17.0},
			`mockGenerated("firstName",firstNameShapes(),{maxLength:5},c.r)+"@"+"example.com"`},
		{"an email of a generator that may not fit", text, "email", mockParams{"localPart": mockParams{"generator": "mine"}, "minLength": 9.0, "maxLength": 17.0},
			`mockRedraw(()=>c.f.generator("mine","root",c.r,"localPart")+"@"+"example.com",9,17)`},
		{"url", text, "url", mockSamplesOf("https://a.io"), `mockPick(c.r,["https://a.io"])`},
		{"a url that may not fit", text, "url", mockParams{"maxLength": 4.0}, `mockRedraw(()=>"https://example.com",undefined,4)`},
		{"a URL object", class, "nativeUrl", nil, `new URL("https://example.com")`},
		{"a URL object that may not fit", class, "nativeUrl", mockParams{"maxLength": 20.0}, `new URL(mockRedraw(()=>new URL("https://example.com").href,undefined,20))`},
		{"number", number, "numberFormat", nil, "mockFloat(c.r,-99999,99999)"},
		{"integer range", number, "numberFormat", mockParams{"integer": true, "min": 1.5, "max": 9.5}, "mockInt(c.r,2,9)"},
		{"exclusive range", number, "numberFormat", mockParams{"gt": 5.0, "lt": 9.0}, "mockFloat(c.r,6,8)"},
		{"an exclusive range of one", number, "numberFormat", mockParams{"gt": 5.0, "lt": 6.0}, "mockFloat(c.r,6,5)"},
		{"a multiple", number, "numberFormat", mockParams{"multipleOf": 5.0, "min": 0.0}, "mockMultiple(mockFloat(c.r,0,99999),5,0,-Infinity,Infinity,Infinity)"},
		{"bigint", bigint, "bigintFormat", nil, "mockBigintRange(c.r,-99999n,99999n)"},
		{"bigint range", bigint, "bigintFormat", mockParams{"gt": "5", "max": "9"}, "mockBigintRange(c.r,6n,9n)"},
		{"a bigint multiple", bigint, "bigintFormat", mockParams{"multipleOf": "3", "min": "6"}, "mockBigintMultiple(mockBigintRange(c.r,6n,99999n),3n,6n,undefined)"},
		{"a bigint bound that is no bigint", bigint, "bigintFormat", mockParams{"min": "x"}, ""},
		{"a brand", text, "myBrand", nil, "mockStringOf(c,v)"},
		{"a brand with params of its own", text, "temporalOffset", mockParams{"time": mockParams{"min": 5.0}, "length": "x"}, "mockStringOf(c,v)"},
		{"any ip version", text, "ip", mockParams{"version": "any"}, "mockIp(c.r,0,false,false)"},
		{"one sample of a domain part", text, "domain", mockParams{"tld": mockParams{"mockSamples": "net"}}, `"example"+"."+mockPick(c.r,["net"])`},
		{"a sample with half a character", text, "stringFormat", mockSamplesOf("\xed\xa0\x80"), `mockPick(c.r,["\ud800"])`},
		{"a character set with half a character", text, "stringFormat", mockParams{"allowedChars": mockVal("a\xed\xa0\x80")}, `mockChars(c.r,mockInt(c.r,1,16),"a\ud800")`},
	}
}()

var (
	mockPoolLine  = regexp.MustCompile(`const (pool\d+)=(\[[^;]*\]);`)
	mockHoistName = regexp.MustCompile(`(?:const|let) ([\w$]+)[=:;]`)
)

func TestMock_FormatDraws(t *testing.T) { checkMockDraws(t, mockFormatRows) }

func checkMockDraws(t *testing.T, rows []mockFormatRow) {
	t.Helper()
	for _, row := range rows {
		nodes := []*reflection.RunType{mockFormatted("root", row.kind, row.name, row.params)}
		for name, opts := range map[string]RenderOpts{
			"plain":   {EmitMode: constants.EmitFunctions},
			"typed":   {EmitMode: constants.EmitTS, Profile: typedProfile(false)},
			"scriptc": {EmitMode: constants.EmitTS, Profile: scriptcProfile()},
		} {
			text := mockContainerEntry(t, nodes, opts)
			if row.want == "" {
				if !strings.HasSuffix(text, "throw new Error("+quoteJS(mockWrongRules)+")}") {
					t.Errorf("%s, %s: want the error of wrong rules, got %s", row.title, name, text)
				}
				continue
			}
			if untypedWord.MatchString(text) {
				t.Errorf("%s, %s is untyped: %s", row.title, name, text)
			}
			for _, hoisted := range mockHoistName.FindAllStringSubmatch(text, -1) {
				if strings.Count(text, hoisted[1]) < 2 {
					t.Errorf("%s, %s hoists %s and never reads it: %s", row.title, name, hoisted[1], text)
				}
			}
			typeArgument := ""
			if name != "plain" {
				typeArgument = "<T_root>"
			}
			_, body, _ := strings.Cut(text, "function HITP_root")
			_, body, _ = strings.Cut(mockDrawOf(body), "{")
			for _, pool := range mockPoolLine.FindAllStringSubmatch(text, -1) {
				body = strings.ReplaceAll(body, pool[1], pool[2])
			}
			want := "return (given0=c.f.format?." + typeArgument + "(c,'root'))===undefined?" + row.want + ":given0}"
			if body != want {
				t.Errorf("%s, %s:\n got %s\nwant %s", row.title, name, body, want)
			}
		}
	}
}

// TestMock_FormatsWithNoDraw: the bounds of a list, Set, Map or object wrap the kind's own draw.
func TestMock_FormatsWithNoDraw(t *testing.T) {
	want := []string{
		"formattedArray", "formattedMap", "formattedObject", "formattedSet",
	}
	got := []string{}
	for _, emitter := range formats.Registered() {
		if _, draws := emitter.(formats.Mocker); !draws {
			got = append(got, emitter.Name())
		}
	}
	slices.Sort(got)
	if got = slices.Compact(got); !slices.Equal(got, want) {
		t.Errorf("formats with no draw:\n got %v\nwant %v", got, want)
	}
}

// TestMock_FormatRewrite: one function for all its places, which wraps the registered function's answer too.
func TestMock_FormatRewrite(t *testing.T) {
	lower := mockParams{"transform": mockParams{"lowercase": true}, "allowedValues": mockVal([]any{"A"})}
	nodes := append(mockObjectGraph(mockMember{name: "a", item: "one"}, mockMember{name: "b", item: "two"}),
		mockFormatted("one", reflection.KindString, "stringFormat", lower),
		mockFormatted("two", reflection.KindString, "stringFormat", mockParams{"transform": mockParams{"lowercase": true}, "allowedValues": mockVal([]any{"A"}), "maxLength": 3.0}))
	asked := func(name, id string) string {
		return name + ":typeof v?." + name + "==='function'?(given0=v." + name + "(c.f.context(c.r)))===undefined?undefined:rewrite0(given0):rewrite0((given0=c.f.format?.(c,'" + id + "'))===undefined?mockPick(c.r,pool0):given0)"
	}
	hoisted := `HITP_root(utl){const pool0=["A"];const mockPick=utl.getPureFn('_rt:mockPick');let given0;const rewrite0=function(text){return text.toLowerCase()};`
	want := hoisted + "function HITP_root(c){return ({" + asked("a", "one") + "," + asked("b", "two") + "})}"
	if got := mockDrawOf(mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions})); got != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
}

// TestMock_FormatBeforeAStatementBody: the registered function answers before any draw of a kind that needs statements.
func TestMock_FormatBeforeAStatementBody(t *testing.T) {
	array := mockArrayOf("root", "boo")
	array.FormatAnnotation = &reflection.FormatAnnotation{Name: "myList"}
	got := mockRootBody(t, mockGraph(array), RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()})
	if want := "{const given0=c.f.format?.<T_root>(c,'root');if(given0!==undefined)return given0;const items0"; !strings.Contains(got, want) {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
}

// TestMock_BrandOnAContainer: a drawn string is rewritten where it is drawn, a value from outside once as a whole.
func TestMock_BrandOnAContainer(t *testing.T) {
	array := mockArrayOf("root", "fmt")
	array.FormatAnnotation = &reflection.FormatAnnotation{Name: "myList"}
	nodes := []*reflection.RunType{array, mockFormatted("fmt", reflection.KindString, "stringFormat", mockParams{"maxLength": 9.0, "transform": mockParams{"lowercase": true}})}
	got := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions})
	if !strings.Contains(got, "return c.f.rewrite(given1,'root')") || !strings.HasSuffix(got, "return items0}") {
		t.Errorf("got %s", got)
	}
}

// The build error reads keys by asksKeyFormat, the generated check by checkedKeyFormat.
func TestKeyFormat_BothAnswersAgree(t *testing.T) {
	rows := append(slices.Clone(mockFormatRows), mockFormatRow{title: "a rewrite", kind: reflection.KindString, name: "stringFormat", params: mockParams{"transform": mockParams{"trim": true}}})
	asking := 0
	for _, row := range rows {
		if row.kind != reflection.KindString && row.kind != reflection.KindNumber {
			continue
		}
		for _, overrides := range []map[string]string{nil, {overrideOpKeyForTag("val"): "abc"}, {overrideOpKeyForTag("fmt"): "abc"}} {
			index := mockFormatted("key", row.kind, row.name, row.params)
			index.Overrides = overrides
			ctx := &EmitContext{walker: NewWalker(&reflection.RunType{ID: "root", Kind: reflection.KindObjectLiteral}, "own_root", PrepareForJsonCloneEmitter{})}
			checks := checkedKeyFormat(&reflection.RunType{Kind: reflection.KindIndexSignature, Index: index}, ctx) != nil
			if asks := asksKeyFormat(index); asks != checks {
				t.Errorf("%s, %v: asksKeyFormat says %v, checkedKeyFormat %v", row.title, overrides, asks, checks)
			}
			if checks {
				asking++
			}
		}
	}
	if asking == 0 || asking == len(rows)*3 {
		t.Errorf("%d rows ask something, want some and not all", asking)
	}
}

// TestMock_FormatOfAKey: a key is drawn as its format asks; one that asks nothing changes nothing.
func TestMock_FormatOfAKey(t *testing.T) {
	keyed := func(key *reflection.RunType) string {
		nodes := append(mockObjectGraph(mockMember{item: "nul", change: mockIndexed("fmt")}), key)
		return mockRootBody(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions})
	}
	plain := keyed(mockFormatted("fmt", reflection.KindString, "myKey", nil))
	if got := keyed(mockFormatted("fmt", reflection.KindString, "email", nil)); got != plain || !strings.Contains(got, "record0['key'+i0]=null") {
		t.Errorf("a format without a rule: %s", got)
	}
	got := keyed(mockFormatted("fmt", reflection.KindString, "date", nil))
	if want := "if(isNew0){used0.add(key0);record0[key0]=null}"; !strings.Contains(got, want) || !strings.Contains(got, "c.f.format?.(c,'fmt')") {
		t.Errorf("date: %s", got)
	}
	nodes := mockObjectGraph(mockMember{item: "nul", change: mockIndexed("tpl")})
	plain = mockRootBody(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions})
	for _, node := range nodes {
		if node.ID == "tpl" {
			node.FormatAnnotation = &reflection.FormatAnnotation{Name: "myKey"}
		}
	}
	if got := mockRootBody(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions}); got != plain || got == "" {
		t.Errorf("a formatted key:\n got %s\nwant %s", got, plain)
	}
}

// The template is drawn inside the format's limits, in turn with the format's own draw.
func TestMock_TemplateKeyWithAFormat(t *testing.T) {
	for _, row := range []struct {
		title, format       string
		texts, placeholders []any
		params              mockParams
		want, name          string
	}{
		{"limits less the fixed text", "stringFormat", []any{"id-", ""}, []any{stringSpan()}, mockParams{"maxLength": 6.0},
			"mockChars(c.r,mockInt(c.r,0,6)),()=>'id-'+mockChars(c.r,mockInt(c.r,0,3))", "id-${string}"},
		{"two parts share the limit", "stringFormat", []any{"", ":", ""}, []any{stringSpan(), stringSpan()}, mockParams{"length": 6.0},
			"mockChars(c.r,6),()=>''+mockChars(c.r,3)+':'+mockChars(c.r,2)", "${string}:${string}"},
		{"no room left", "stringFormat", []any{"long-", ""}, []any{stringSpan()}, mockParams{"maxLength": 2.0},
			"mockChars(c.r,mockInt(c.r,0,2)),()=>'long-'+mockChars(c.r,mockInt(c.r,0,0))", "long-${string}"},
		{"no free text", "stringFormat", []any{"n", ""}, []any{map[string]any{"kind": int(reflection.KindNumber)}}, mockParams{"maxLength": 9.0},
			"mockChars(c.r,mockInt(c.r,0,9)),()=>'n'+mockNumber(c.r,c.o.minNumber,c.o.maxNumber)", "n${number}"},
		{"the format's own draw", "email", []any{"", "@mion.io"}, []any{stringSpan()}, mockParams{"maxLength": 50.0},
			`"john@example.com",()=>''+mockString(c.r,c.o.stringLength??mockInt(c.r,1,c.o.maxRandomStringLength),c.o.stringCharSet||c.d.stringCharSet)+'@mion.io'`, "${string}@mion.io"},
	} {
		key := mockTemplateFixture(row.texts, row.placeholders...)[0]
		key.ID, key.FormatAnnotation = "fmt", &reflection.FormatAnnotation{Name: row.format, Params: row.params}
		nodes := append(mockObjectGraph(mockMember{item: "nul", change: mockIndexed("fmt")}), key)
		got := mockRootBody(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions})
		if !strings.Contains(got, "(given0=c.f.format?.(c,'fmt'))===undefined?mockFittedText(()=>"+row.want+",") || !strings.Contains(got, "'`"+row.name+"`')") {
			t.Errorf("%s:\n got %s\nwant %s", row.title, got, row.want)
		}
	}
}

// A string's answer does not fit the slot of a template's answer.
func TestMock_TemplateKeyHasItsOwnAnswer(t *testing.T) {
	key := mockTemplateFixture([]any{"id-", ""}, stringSpan())[0]
	key.ID, key.FormatAnnotation = "fmt", &reflection.FormatAnnotation{Name: "stringFormat", Params: mockParams{"maxLength": 6.0}}
	nodes := append(mockObjectGraph(mockMember{item: "mail", change: mockIndexed("fmt")}), key, mockFormatted("mail", reflection.KindString, "email", mockParams{"maxLength": 50.0}))
	got := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()})
	for _, want := range []string{":T_fmt|undefined", ":T_mail|undefined"} {
		if !strings.Contains(got, want) {
			t.Errorf("want a slot %s in %s", want, got)
		}
	}
}

// TestMock_OverriddenRewrite: a custom formatTransform is asked at run time.
func TestMock_OverriddenRewrite(t *testing.T) {
	node := mockFormatted("root", reflection.KindString, "stringFormat", nil)
	node.Overrides = map[string]string{overrideOpKeyForTag("fmt"): "abc"}
	got := mockContainerEntry(t, []*reflection.RunType{node}, RenderOpts{EmitMode: constants.EmitFunctions})
	if want := "mockChars(c.r,mockInt(c.r,1,16)):given0,'root')}"; !strings.HasSuffix(got, want) {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
}

// TestMock_WrongRulesLeaveNoLine: a helper declared before the rules turned out wrong would stand unread in the output.
func TestMock_WrongRulesLeaveNoLine(t *testing.T) {
	allowLeftOutLines(t)
	for name, params := range map[string]mockParams{
		"date":              {"max": "now", "min": "nowish"},
		"temporalPlainDate": {"min": "now", "max": "nowish"},
	} {
		kind := reflection.KindString
		if name == "temporalPlainDate" {
			kind = reflection.KindClass
		}
		text := mockContainerEntry(t, []*reflection.RunType{mockFormatted("root", kind, name, params)}, RenderOpts{EmitMode: constants.EmitFunctions})
		if !strings.HasSuffix(text, "throw new Error("+quoteJS(mockWrongRules)+")}") || strings.Contains(text, "const rNow") || strings.Contains(text, "zonedNow") {
			t.Errorf("%s: %s", name, text)
		}
	}
}

// TestMock_HalvesApart: the cache entry of `'\ud800'` is not the one of `'\ud801'`.
func TestMock_HalvesApart(t *testing.T) {
	pool := func(sample string) string {
		return samplePool(mockFormatted("root", reflection.KindString, "stringFormat", mockSamplesOf(sample)), constants.CacheModules["mock"].Tag)
	}
	if pool("\xed\xa0\x80") == pool("\xed\xa0\x81") {
		t.Error("two halves share one entry")
	}
}
