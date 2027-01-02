package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// Every parse strategy, untyped and typed for scriptc, rewrites a text between the type check and the format check.
func TestParse_RewritesBetweenTheTypeAndTheFormatCheck(t *testing.T) {
	short := formattedString("sh", "stringFormat", map[string]any{"maxLength": 5, "transform": map[string]any{"trim": true}})
	template := &reflection.RunType{ID: "tp", Kind: reflection.KindTemplateLiteral,
		FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat", Params: map[string]any{"transform": map[string]any{"trim": true}}},
		Literal:          map[string]any{"templateLiteral": map[string]any{"texts": []any{"id-", ""}, "placeholders": []any{map[string]any{"kind": float64(reflection.KindString)}}}}}
	own := &reflection.RunType{ID: "ov", Kind: reflection.KindString, Overrides: map[string]string{"formatTransform": "cfn1"},
		FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat", Params: map[string]any{"maxLength": 5}}}
	for _, tc := range []struct {
		name    string
		rt      *reflection.RunType
		rewrite string
		check   string
	}{
		{"text", short, ".trim()", "length<=5"},
		{"template", template, ".trim()", ".test("},
		{"the user's function", own, "mzca_ov", "length<=5"},
	} {
		for _, family := range []string{"parseClone", "parseMutate", "parseCompact"} {
			for _, typed := range []bool{false, true} {
				code := typedBody(objectOf("ob"+tc.rt.ID, prop("", "a", false, tc.rt)), family, typed).ts
				_, code, _ = strings.Cut(code, "function ")
				typeCheck, rewrite, check := strings.Index(code, "!=='string'"), strings.Index(code, tc.rewrite), strings.LastIndex(code, tc.check)
				if typeCheck < 0 || rewrite < typeCheck || check < rewrite {
					t.Errorf("%s in %s (typed %v): want the type check, the rewrite, then the format check, got:\n%s", tc.name, family, typed, code)
				}
			}
		}
	}
}

// The rewrite leaves a value of another shape alone: nothing has checked it before.
func TestFormatTransform_LeavesAnotherShapeAlone(t *testing.T) {
	lower := lowerString("lw")
	number := &reflection.RunType{ID: "nm", Kind: reflection.KindNumber}
	for _, tc := range []struct {
		name, guard string
		rt          *reflection.RunType
	}{
		{"text", "if(typeof v==='string'){", lower},
		{"list", "if(Array.isArray(v)){", &reflection.RunType{ID: "li", Kind: reflection.KindArray, Child: unionOf("lu", lower, number)}},
		{"tuple", "if(Array.isArray(v)){", &reflection.RunType{ID: "tu", Kind: reflection.KindTuple, Children: []*reflection.RunType{{ID: "t0", Kind: reflection.KindTupleMember, Child: lower}}}},
		{"object", "if(typeof v==='object'&&v!==null&&!Array.isArray(v)){", objectOf("ob", prop("", "a", false, lower))},
		{"record", "if(typeof v==='object'&&v!==null&&!Array.isArray(v)){", objectOf("rc", indexSigOf("ix", &reflection.RunType{ID: "st", Kind: reflection.KindString}, lower))},
	} {
		if code := typedBody(tc.rt, "formatTransform", false).ts; !strings.Contains(code, "(v){"+tc.guard) {
			t.Errorf("%s: want the body inside %q, got:\n%s", tc.name, tc.guard, code)
		}
	}
}

// A member that rewrites is tried last, in any written order, and keeps its number in the JSON.
func TestUnionParse_TriesRewritingMembersLast(t *testing.T) {
	lower, fixed := lowerString("lw"), literalOf("fx", "ABC")
	cleanObject, plainObject := objectOf("oc", prop("", "a", false, lower)), objectOf("op", prop("", "a", false, fixed))
	for _, members := range [][]*reflection.RunType{{lower, fixed}, {fixed, lower}, {cleanObject, plainObject}, {plainObject, cleanObject}} {
		for _, family := range []string{"parseClone", "parseMutate", "parseCompact"} {
			code := typedBody(unionOf("un", members...), family, false).ts
			plain, rewrite := strings.Index(code, "'ABC'"), strings.Index(code, ".toLowerCase()")
			if plain < 0 || rewrite < plain {
				t.Errorf("%s of %s: want the fixed text before the rewrite, got:\n%s", family, members[0].ID, code)
			}
		}
	}
	union := unionOf("un", lower, fixed)
	ctx := layoutCtx(t, []*reflection.RunType{union, lower, fixed})
	for _, member := range wireUnionOf(union, ctx, wireKeyed).AtomicMembers {
		if want := map[string]int{"lw": 0, "fx": 1}[member.Resolved.ID]; member.WireIndex != want {
			t.Errorf("%s: want number %d, got %d", member.Resolved.ID, want, member.WireIndex)
		}
	}
}

// A member with an object inside keeps its place: behind a smaller one, parse would drop the inner keys.
func TestUnionLayout_MemberWithAnInnerObjectKeepsItsPlace(t *testing.T) {
	lower, text := lowerString("lw"), &reflection.RunType{ID: "st", Kind: reflection.KindString}
	small, large := objectOf("sm", prop("", "id", false, text)), objectOf("lg", prop("", "id", false, text), prop("", "a", false, lower))
	nests := [][2]*reflection.RunType{
		{objectOf("nl", prop("", "p", false, large)), objectOf("ns", prop("", "p", false, small))},
		{{ID: "al", Kind: reflection.KindArray, Child: large}, {ID: "as", Kind: reflection.KindArray, Child: small}},
		{objectOf("rl", indexSigOf("il", text, lower)), objectOf("rs", indexSigOf("is", text, text))},
	}
	for _, pair := range nests {
		ctx := layoutCtx(t, []*reflection.RunType{pair[0], pair[1], small, large, lower, text})
		if first := rewritingMembersLast(pair[:], ctx)[0]; first != pair[0] {
			t.Errorf("%s moved behind %s", pair[0].ID, first.ID)
		}
	}
}

// Typed output calls the user's function in a union of plain values too.
func TestTypedUnionParse_CallsTheOwnRewrite(t *testing.T) {
	own := &reflection.RunType{ID: "ov", Kind: reflection.KindString, Overrides: map[string]string{"formatTransform": "cfn1"}}
	union := unionOf("un", own, &reflection.RunType{ID: "nm", Kind: reflection.KindNumber})
	for _, typed := range []bool{false, true} {
		if code := typedBody(union, "parseClone", typed).ts; !strings.Contains(code, "mzca_ov") {
			t.Errorf("typed %v: the rewrite is not called, got:\n%s", typed, code)
		}
	}
}
