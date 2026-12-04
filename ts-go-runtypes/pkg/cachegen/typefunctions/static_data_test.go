package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// staticDataRow says what the static data walk does with one kind: build a root holding an `unknown` where the kind
// has a slot, and want the findings, as "code path". A kind only ever a member is reached through its parent's row.
type staticDataRow struct {
	build func() []*reflection.RunType
	want  []string
}

func unknownNode() *reflection.RunType {
	return &reflection.RunType{ID: "unk", Kind: reflection.KindUnknown}
}

func holdsUnknown(kind reflection.ReflectionKind) func() []*reflection.RunType {
	return func() []*reflection.RunType {
		return []*reflection.RunType{unknownNode(), {ID: "root", Kind: kind, Child: makeRef("unk")}}
	}
}

func listsUnknown(kind reflection.ReflectionKind) func() []*reflection.RunType {
	return func() []*reflection.RunType {
		return []*reflection.RunType{unknownNode(), {ID: "root", Kind: kind, Children: []*reflection.RunType{makeRef("unk")}}}
	}
}

const untypedAt = diagnostics.CodeStaticDataUntyped + " "

var staticDataRows = map[reflection.ReflectionKind]staticDataRow{
	// Refused: no typed shape.
	reflection.KindAny:     {bareRoot(reflection.KindAny), []string{untypedAt + "(root)"}},
	reflection.KindUnknown: {bareRoot(reflection.KindUnknown), []string{untypedAt + "(root)"}},
	reflection.KindObject:  {bareRoot(reflection.KindObject), []string{untypedAt + "(root)"}},
	reflection.KindClass: {func() []*reflection.RunType {
		return []*reflection.RunType{{ID: "root", Kind: reflection.KindClass, TypeName: "User"}}
	}, []string{diagnostics.CodeStaticDataClassInstance + " (root)"}},
	// Walked: the walk reaches what the kind holds.
	reflection.KindArray: {holdsUnknown(reflection.KindArray), []string{untypedAt + "[]"}},
	reflection.KindUnion: {listsUnknown(reflection.KindUnion), []string{untypedAt + "(root)"}},
	reflection.KindTuple: {func() []*reflection.RunType {
		return []*reflection.RunType{unknownNode(), {ID: "slot", Kind: reflection.KindTupleMember, Child: makeRef("unk")},
			{ID: "root", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("slot")}}}
	}, []string{untypedAt + "[0]"}},
	reflection.KindObjectLiteral: {func() []*reflection.RunType {
		return []*reflection.RunType{unknownNode(), {ID: "prop", Kind: reflection.KindPropertySignature, Name: "a", Child: makeRef("unk")},
			{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("prop")}}}
	}, []string{untypedAt + ".a"}},
	reflection.KindProperty:          {holdsUnknown(reflection.KindProperty), []string{untypedAt + "(root)"}},
	reflection.KindPropertySignature: {holdsUnknown(reflection.KindPropertySignature), []string{untypedAt + "(root)"}},
	reflection.KindTupleMember:       {holdsUnknown(reflection.KindTupleMember), []string{untypedAt + "(root)"}},
	reflection.KindIndexSignature:    {holdsUnknown(reflection.KindIndexSignature), []string{untypedAt + "[key]"}},
	// Leaves: a typed value with nothing inside.
	reflection.KindString:          {bareRoot(reflection.KindString), nil},
	reflection.KindNumber:          {bareRoot(reflection.KindNumber), nil},
	reflection.KindBoolean:         {bareRoot(reflection.KindBoolean), nil},
	reflection.KindBigInt:          {bareRoot(reflection.KindBigInt), nil},
	reflection.KindNull:            {bareRoot(reflection.KindNull), nil},
	reflection.KindUndefined:       {bareRoot(reflection.KindUndefined), nil},
	reflection.KindRegexp:          {bareRoot(reflection.KindRegexp), nil},
	reflection.KindLiteral:         {kindRoot[reflection.KindLiteral], nil},
	reflection.KindTemplateLiteral: {bareRoot(reflection.KindTemplateLiteral), nil},
	reflection.KindEnum:            {bareRoot(reflection.KindEnum), nil},
	// The checker resolves an intersection before it reaches a type function, so no member is left to walk.
	reflection.KindIntersection: {listsUnknown(reflection.KindIntersection), nil},
	// Not data: every family drops it, so nothing inside is reported.
	reflection.KindNever:           {bareRoot(reflection.KindNever), nil},
	reflection.KindVoid:            {bareRoot(reflection.KindVoid), nil},
	reflection.KindSymbol:          {bareRoot(reflection.KindSymbol), nil},
	reflection.KindPromise:         {holdsUnknown(reflection.KindPromise), nil},
	reflection.KindMethod:          {holdsUnknown(reflection.KindMethod), nil},
	reflection.KindFunction:        {holdsUnknown(reflection.KindFunction), nil},
	reflection.KindMethodSignature: {holdsUnknown(reflection.KindMethodSignature), nil},
	reflection.KindCallSignature:   {holdsUnknown(reflection.KindCallSignature), nil},
	// Only ever inside a function or an enum: their parents are not data.
	reflection.KindParameter:  {holdsUnknown(reflection.KindParameter), nil},
	reflection.KindRest:       {holdsUnknown(reflection.KindRest), nil},
	reflection.KindEnumMember: {bareRoot(reflection.KindEnumMember), nil},
}

func staticFindingsOf(nodes []*reflection.RunType) []string {
	root := nodes[len(nodes)-1]
	var got []string
	for _, finding := range StaticDataFindings(root, RenderOpts{RefTable: refTableOf(nodes...)}, false, false) {
		got = append(got, finding.Code+" "+finding.Args[0])
	}
	return got
}

// TestStaticDataWalk_EveryKindHasARow fails for a kind reflection.FamilyOf maps until staticDataRows says what the
// walk does with it: a new data kind the walk skips would let an `unknown` inside it reach a static module.
func TestStaticDataWalk_EveryKindHasARow(t *testing.T) {
	for kind := reflection.KindNever; kind < 256; kind++ {
		if reflection.FamilyOf(kind) == reflection.FamilyUnknown {
			continue
		}
		row, ok := staticDataRows[kind]
		if !ok {
			t.Errorf("kind %d has no row in staticDataRows: say whether the static data walk refuses, walks or skips it", kind)
			continue
		}
		if got := staticFindingsOf(row.build()); strings.Join(got, "|") != strings.Join(row.want, "|") {
			t.Errorf("kind %d: findings %q, want %q", kind, got, row.want)
		}
	}
}

// TestIdentifiersIn_SkipsQuotedText: `'t0'` is not the local `t0`, or a static helper takes an undeclared parameter.
func TestIdentifiersIn_ReadsOnlyWhatCodeReads(t *testing.T) {
	cases := []struct{ code, want string }{
		{`{p0: v.p0}`, "v"},
		{`{a: 1, p0 : v.p0}`, "v"},
		{`{p0}`, "p0"},
		{`{a, p0}`, "a,p0"},
		{`{'p0': v, "p1": w}`, "v,w"},
		{`'p0' + "p1" + v`, "v"},
		{`a ? p0 : b`, "a,p0,b"},
		{`{a: x ? p0 : y}`, "x,p0,y"},
		{`{[p0]: v}`, "p0,v"},
		{`v.p0`, "v"},
		{`v?.p0`, "v"},
		{"`p0 ${i0} p1 ${{k: r0}.k} p2` + a0", "i0,r0,a0"},
		{"`${`${i1}`}`", "i1"},
		{`function(e1: T_a, p0: number){return e1}`, "function,e1,T_a,number,return"},
	}
	for _, c := range cases {
		if got := strings.Join(identifiersIn(c.code), ","); got != c.want {
			t.Errorf("identifiersIn(%s) = %s, want %s", c.code, got, c.want)
		}
	}
}

func TestIdentifiersIn_SkipsQuotedText(t *testing.T) {
	body := `if (v.kind === 't0' && v["t2"] === "a \" t3" && i0 > 0) return t1;`
	if got := strings.Join(identifiersIn(body), ","); got != "if,v,i0,return,t1" {
		t.Errorf("identifiersIn = %s, want if,v,i0,return,t1", got)
	}
}
