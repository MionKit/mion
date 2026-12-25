package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func literalOf(id string, value any) *reflection.RunType {
	return &reflection.RunType{ID: id, Kind: reflection.KindLiteral, Literal: value}
}

func unionOf(id string, members ...*reflection.RunType) *reflection.RunType {
	return &reflection.RunType{ID: id, Kind: reflection.KindUnion, Children: members, SafeUnionChildren: members}
}

func taggedUnion(tagA, tagB any) *reflection.RunType {
	num, str := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}, &reflection.RunType{ID: "str", Kind: reflection.KindString}
	return unionOf("tagged", objectOf("oa", prop("", "kind", false, literalOf("la", tagA)), prop("", "x", false, num)),
		objectOf("ob", prop("", "kind", false, literalOf("lb", tagB)), prop("", "y", false, str)))
}

// A decoder tests a value once: a parent's test answers its child's, and only that child's.
func TestProven_AChildSkipsWhatItsParentTested(t *testing.T) {
	const objectTest = "=== 'object' && "
	date := &reflection.RunType{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	big, num := &reflection.RunType{ID: "big", Kind: reflection.KindBigInt}, &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	dates := &reflection.RunType{ID: "dates", Kind: reflection.KindArray, Child: date}
	numbers := &reflection.RunType{ID: "nums", Kind: reflection.KindArray, Child: num}
	objects := &reflection.RunType{ID: "objs", Kind: reflection.KindArray, Child: objectOf("oo", prop("", "z", false, num))}
	untagged := unionOf("untagged", objectOf("oa", prop("", "x", false, num)), objectOf("ob", prop("", "y", false, str)))
	for _, row := range []struct {
		name     string
		rt       *reflection.RunType
		families []string
		wants    []string
		// counts is how often each text is in the body.
		counts map[string]int
	}{
		{name: "a kind-picked restore converts at once, its sibling keeps its own tests", rt: unionOf("u1", date, dates),
			families: []string{"restoreFromJsonMutate", "restoreFromJsonClone", "compactFromJson"},
			wants:    []string{"if (typeof v === 'string') {v = new Date(v);} else if (Array.isArray(v)) {", "=== 'string' ? new Date("},
			counts:   map[string]int{"Array.isArray(": 1}},
		{name: "a bigint keeps its text test", rt: unionOf("u2", big, num), families: []string{"restoreFromJsonMutate", "restoreFromJsonClone", "compactFromJson"},
			wants: []string{"if (typeof v === 'string') {v = reBigWire.test(v) ? BigInt(v) : v;}"}},
		{name: "a Set of plain items", rt: unionOf("u3", collectionOf("set", reflection.SubKindSet, num), num), families: []string{"restoreFromJsonMutate", "restoreFromJsonClone", "compactFromJson"},
			wants: []string{"if (Array.isArray(v)) {v = new Set(v);}"}},
		{name: "a Set key JSON dropped comes back as undefined", rt: objectOf("os", prop("", "s", false, collectionOf("set", reflection.SubKindSet, num))), families: []string{"restoreFromJsonMutate"},
			wants: []string{"v.s = Array.isArray(v.s) ? new Set(v.s) : v.s"}},
		{name: "a Set in a local of the decoder", rt: objectOf("os", prop("", "s", false, collectionOf("set", reflection.SubKindSet, num))), families: []string{"restoreFromJsonClone", "compactFromJson"},
			wants: []string{"if (Array.isArray(p0)) p0 = new Set(p0)"}},
		{name: "the value of a pair is not what the pair test read", rt: unionOf("u4", dates, numbers),
			families: []string{"restoreFromJsonMutate", "restoreFromJsonClone", "compactFromJson"},
			wants:    []string{"if (Array.isArray(v) && v.length === 2) {", "if (Array.isArray(v)) {"}},
		{name: "a constructor's guard names its own local", rt: unionOf("u5", date, num), families: []string{"parseClone", "parseMutate", "parseCompact"},
			wants: []string{"if (typeof v === 'string') {try {let el0 = v;if (typeof el0 !== 'string') throw "}},
		{name: "a union arm's array", rt: unionOf("u6", dates, str), families: []string{"parseClone", "parseMutate", "parseCompact"},
			counts: map[string]int{"Array.isArray(": 1}},
		{name: "a switch answers for the object and its tag", rt: taggedUnion("a", "b"), families: []string{"parseClone"},
			wants: []string{"case 'a': {let el0 = v;let el1 = el0.x;", "{kind:'a',x:el1}"}, counts: map[string]int{objectTest: 1, "'literal'": 0}},
		{name: "an inherited tag still becomes an own key", rt: taggedUnion("a", "b"), families: []string{"parseMutate"},
			wants: []string{"case 'a': {let el0 = v;el0.kind = 'a';let el1 = el0.x;"}, counts: map[string]int{objectTest: 1, "'literal'": 0}},
		{name: "case 0 takes -0, so a 0 tag is read", rt: taggedUnion(0.0, 1.0), families: []string{"parseClone"},
			wants: []string{"let el1 = el0.kind;if (el1 !== 0) throw ", "{kind:1,y:"}, counts: map[string]int{objectTest: 1, "'literal'": 1}},
		{name: "the arms of a union with no tag", rt: untagged, families: []string{"parseClone"}, counts: map[string]int{objectTest: 1}},
		{name: "a test for a plain object alone stays", rt: unionOf("u7", objectOf("oz", prop("", "z", true, str)), num), families: []string{"parseClone"},
			wants: []string{"if (!(Object.prototype.toString.call(el"}, counts: map[string]int{objectTest: 1}},
		{name: "a key of merged objects converts at once by its kind", rt: unionOf("u8", objectOf("oa", prop("", "x", false, date), prop("", "y", false, str)), objectOf("ob", prop("", "x", false, num))),
			families: []string{"restoreFromJsonMutate"}, wants: []string{"if (typeof v.x === 'string') {v.x = new Date(v.x);}"}},
		{name: "a key picked by the tag keeps its test", rt: unionOf("u9", objectOf("oa", prop("", "kind", false, literalOf("la", "a")), prop("", "x", false, date)),
			objectOf("ob", prop("", "kind", false, literalOf("lb", "b")), prop("", "x", false, big))),
			families: []string{"restoreFromJsonMutate"}, wants: []string{"if (v.kind === 'a') {v.x = typeof v.x === 'string' ? new Date(v.x) : v.x;}"}},
		{name: "a key whose members share a kind keeps its test", rt: unionOf("u10", objectOf("oa", prop("", "x", false, numbers), prop("", "y", false, str)), objectOf("ob", prop("", "x", false, objects))),
			families: []string{"restoreFromJsonClone"}, wants: []string{"{if (Array.isArray(p0)) {const a0 = new Array("}},
		{name: "the one object of a paired union", rt: unionOf("u11", date, big, objectOf("oa", prop("", "x", false, num))), families: []string{"parseClone"},
			wants: []string{"case -1: {const obj0 = v[1];if (!(typeof obj0 "}, counts: map[string]int{objectTest: 1}},
	} {
		for _, family := range row.families {
			walker := NewWalker(row.rt, family, FamilyByKey(family).Emitter)
			walker.FamilyTag, walker.VariantOptions = FamilyByKey(family).Settings.Tag, map[string]bool{}
			body := compileText(walker).lineList().js
			for _, want := range row.wants {
				if !strings.Contains(body, want) {
					t.Errorf("%s (%s): no %q in:\n%s", row.name, family, want, body)
				}
			}
			for text, want := range row.counts {
				if got := strings.Count(body, text); got != want {
					t.Errorf("%s (%s): %q is there %d times, want %d, in:\n%s", row.name, family, text, got, want, body)
				}
			}
			if walker.proof != (proven{}) {
				t.Errorf("%s (%s): a proof outlives the walk", row.name, family)
			}
		}
	}
}

// A hoisted child is printed before its parent's test, so it keeps its own.
func TestProven_AHoistedChildTestsItself(t *testing.T) {
	date := &reflection.RunType{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	dates := &reflection.RunType{ID: "dates", Kind: reflection.KindArray, Child: date}
	root := objectOf("root")
	walker := NewWalker(root, "f", RestoreFromJsonEmitter{})
	walker.pushStack(root)
	ctx := walker.getEmitContext(codenode.Argument("v"))
	defer ctx.proving(proven{at: ctx.Accessor(), kinds: jsonArray})()
	inline := ctx.CompileChild(dates, CodeS).Node
	hoisted := ctx.CompileChild(dates, CodeE).Node.Children()[0].Declaration().Node()
	if body := inline.Src(); !strings.HasPrefix(body, "for (") {
		t.Errorf("the inline child tests its array again: %s", body)
	}
	if body := hoisted.Src(); !strings.Contains(body, "if (Array.isArray(v)) {for (") {
		t.Errorf("the hoisted child lost its own test: %s", body)
	}
}
