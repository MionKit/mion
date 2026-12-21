package typefunctions

import (
	"regexp"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// classRebuildFixture is class `Acc`; its setter-less accessor `g` is the prop a rebuild must never write.
func classRebuildFixture() []*reflection.RunType {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	propA := &reflection.RunType{ID: "pa", Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: makeRef("str")}
	propB := &reflection.RunType{ID: "pb", Kind: reflection.KindProperty, Name: "b-c", Child: makeRef("str")}
	getter := &reflection.RunType{ID: "pg", Kind: reflection.KindProperty, Name: "g", IsSafeName: true, Child: makeRef("str"),
		Flags: []string{reflection.FlagAccessor, reflection.FlagAccessorNoSetter}}
	cls := &reflection.RunType{ID: "cls", Kind: reflection.KindClass, SubKind: reflection.SubKindNone, TypeName: "Acc",
		Children: []*reflection.RunType{makeRef("pa"), makeRef("pb"), makeRef("pg")}}
	return []*reflection.RunType{str, propA, propB, getter, cls}
}

var (
	namedWriteA   = regexp.MustCompile(`if \(\w+\.a !== undefined\) ci\d+\.a = \w+\.a;`)
	namedWriteB   = regexp.MustCompile(`if \(\w+\['b-c'\] !== undefined\) ci\d+\['b-c'\] = \w+\['b-c'\];`)
	getterWrite   = regexp.MustCompile(`ci\d+\.g =`)
	computedWrite = regexp.MustCompile(`ci\d+\[[A-Za-z_]`)
)

// Every decode family rebuilds a class with named writes only, no key-list loop and no computed key (bug 30).
func TestClassRebuild_NamedWritesInEveryDecodeFamily(t *testing.T) {
	fixture := classRebuildFixture()
	for _, family := range []string{
		"restoreFromJsonMutate", "restoreFromJsonClone", "compactFromJson",
		"parseClone", "parseCloneStrict", "parseMutate", "parseCompact",
	} {
		t.Run(family, func(t *testing.T) {
			entry := familyEntry(t, fixture, family, "cls")
			for _, want := range []string{".deserialize) ", "utl.newClassInstance(cs_cls)"} {
				if !strings.Contains(entry, want) {
					t.Errorf("want %q in:\n%s", want, entry)
				}
			}
			if !namedWriteA.MatchString(entry) || !namedWriteB.MatchString(entry) {
				t.Errorf("want a named write per declared prop in:\n%s", entry)
			}
			if getterWrite.MatchString(entry) || computedWrite.MatchString(entry) {
				t.Errorf("a rebuild writes no setter-less accessor and no computed key:\n%s", entry)
			}
		})
	}
}

// The rebuild runs once per body; the structural decode runs only when no custom `serialize` owns the wire.
func TestClassRebuild_BranchShape(t *testing.T) {
	entry := familyEntry(t, classRebuildFixture(), "restoreFromJsonClone", "cls")
	if strings.Count(entry, "utl.newClassInstance(") != 2 { // the init code string and the factory body
		t.Errorf("want the rebuild emitted once per body:\n%s", entry)
	}
	if !strings.Contains(entry, "if (!cs_cls || !cs_cls.serialize) {") || !strings.Contains(entry, "if (cs_cls) {if (cs_cls.deserialize) ") {
		t.Errorf("want the structural decode gated on no serialize, then the rebuild gated on a registration:\n%s", entry)
	}
	parse := familyEntry(t, classRebuildFixture(), "parseClone", "cls")
	if !strings.Contains(parse, "if (cs_cls.serialize && !(") {
		t.Errorf("a custom serialize wire is validated after the rebuild:\n%s", parse)
	}
}

// Typed output types the bare instance `any`, so its named writes typecheck; plain JS carries no annotation.
func TestClassRebuild_TypedOutputTypesTheInstance(t *testing.T) {
	refs := map[string]*reflection.RunType{}
	for _, rt := range classRebuildFixture() {
		refs[rt.ID] = rt
	}
	walker := newTypedWireTestWalker(refs["cls"], "rjs", RestoreFromJsonCloneEmitter{}, refs)
	code := compileText(walker).inner
	if !regexp.MustCompile(`const ci\d+: any = utl\.newClassInstance\(`).MatchString(TsText(code)) {
		t.Errorf("want the typed instance declared any:\n%s", TsText(code))
	}
	if strings.Contains(JsText(code), ": any") {
		t.Errorf("plain JS carries no annotation:\n%s", JsText(code))
	}
}

// The typed wire's class arms fall back to the same rebuild: compact restore and the parse fallback.
func TestClassRebuild_TypedWireFallbacks(t *testing.T) {
	fixture := classRebuildFixture()
	refs := map[string]*reflection.RunType{}
	for _, rt := range fixture {
		refs[rt.ID] = rt
	}
	refs["cls"].ClassRef = &reflection.ClassRef{Name: "Acc"}
	for tag, emitter := range map[string]Emitter{
		"cjr": CompactFromJsonEmitter{},
		"prs": ParseEmitter{strategy: parseStrategyClone},
	} {
		t.Run(tag, func(t *testing.T) {
			code := compileText(newTypedWireTestWalker(refs["cls"], tag, emitter, refs)).inner
			if !strings.Contains(code, "utl.newClassInstance(") || !namedWriteA.MatchString(code) || !namedWriteB.MatchString(code) {
				t.Errorf("want the named-write rebuild in:\n%s", code)
			}
			if getterWrite.MatchString(code) || computedWrite.MatchString(code) {
				t.Errorf("a getter or computed-key write in:\n%s", code)
			}
		})
	}
}
