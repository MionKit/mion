package schemadoc

import (
	"fmt"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures/visitorcontract"
)

// expectKindRows: a kind missing from the switch panics, a wrong row fails.
func expectKindRows(t *testing.T, yes []reflection.ReflectionKind, check func(*reflection.RunType) bool) {
	t.Helper()
	rows := map[reflection.ReflectionKind]bool{}
	for _, kind := range yes {
		rows[kind] = true
	}
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		if got := check(&reflection.RunType{Kind: kind}); got != rows[kind] {
			t.Errorf("kind %d: got %v, want %v", kind, got, rows[kind])
		}
	}
}

func TestAdmitsUndefined_EveryKindHasARow(t *testing.T) {
	renderer := &docRenderer{}
	expectKindRows(t, []reflection.ReflectionKind{reflection.KindAny, reflection.KindUnknown, reflection.KindUndefined, reflection.KindVoid}, renderer.admitsUndefined)
	union := &reflection.RunType{Kind: reflection.KindUnion, Children: []*reflection.RunType{{Kind: reflection.KindString}, {Kind: reflection.KindUndefined}}}
	if !renderer.admitsUndefined(union) {
		t.Error("a union with an `undefined` arm admits it")
	}
}

func TestHoldsOnlyPrimitives_EveryKindHasARow(t *testing.T) {
	expectKindRows(t, []reflection.ReflectionKind{
		reflection.KindNever, reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindBigInt,
		reflection.KindNull, reflection.KindLiteral, reflection.KindTemplateLiteral, reflection.KindEnum,
		reflection.KindEnumMember, reflection.KindUnion,
	}, (&docRenderer{}).holdsOnlyPrimitives)
}

// Each bare node renders its own arm's schema; a literal carries "a" so its arm shows its value.
func TestDocVisitor_EveryKindHasARow(t *testing.T) {
	const anyValue, function = "{}", "{tsFunction:{params:{type:'array',items:false},return:{jsType:'void'}}}"
	rows := map[reflection.ReflectionKind]string{
		reflection.KindNever: "{not:{}}", reflection.KindAny: "{jsType:'any'}", reflection.KindUnknown: "{}",
		reflection.KindVoid: "{type:'null',jsType:'void'}", reflection.KindObject: "{type:['object','array'],jsType:'object'}",
		reflection.KindString: "{type:'string'}", reflection.KindNumber: "{type:'number'}",
		reflection.KindBoolean: "{type:'boolean'}", reflection.KindSymbol: "{jsType:'symbol'}",
		reflection.KindBigInt: "{type:'string',pattern:'^-?[0-9]+$',jsType:'bigint'}", reflection.KindNull: "{type:'null'}",
		reflection.KindUndefined: "{type:'null',jsType:'undefined'}", reflection.KindLiteral: "{const:'a'}",
		reflection.KindPromise: "{jsType:'Promise',jsResolved:{}}", reflection.KindClass: "{type:'object'}",
		reflection.KindEnum: "{not:{}}", reflection.KindUnion: "{enum:[]}", reflection.KindArray: "{type:'array',items:{}}",
		reflection.KindTuple: "{type:'array',items:false}", reflection.KindObjectLiteral: "{type:'object'}",
		reflection.KindFunction: function, reflection.KindMethod: function, reflection.KindMethodSignature: function,
		reflection.KindCallSignature: function,
	}
	for _, kind := range []reflection.ReflectionKind{reflection.KindRef, reflection.KindRegexp,
		reflection.KindTemplateLiteral, reflection.KindProperty, reflection.KindParameter, reflection.KindTypeParameter,
		reflection.KindIntersection, reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindIndexSignature, reflection.KindPropertySignature, reflection.KindInfer} {
		rows[kind] = anyValue
	}
	for kind := reflection.KindRef; kind < reflection.NumKinds; kind++ {
		want, ok := rows[kind]
		if !ok {
			t.Errorf("kind %d has no row", kind)
			continue
		}
		node := &reflection.RunType{Kind: kind}
		if kind == reflection.KindLiteral {
			node.Literal = "a"
		}
		if doc := renderDoc(node, nil); doc.Source != want {
			t.Errorf("kind %d rendered %q, want %q", kind, doc.Source, want)
		}
	}
}

// Each kind's message name; member kinds and the reserved ones fall back to their number.
func TestKindLabel_EveryKindHasARow(t *testing.T) {
	rows := map[reflection.ReflectionKind]string{
		reflection.KindNever: "never", reflection.KindAny: "any", reflection.KindUnknown: "unknown",
		reflection.KindVoid: "void", reflection.KindObject: "object", reflection.KindString: "string",
		reflection.KindNumber: "number", reflection.KindBoolean: "boolean", reflection.KindSymbol: "symbol",
		reflection.KindBigInt: "bigint", reflection.KindNull: "null", reflection.KindUndefined: "undefined",
		reflection.KindRegexp: "regexp", reflection.KindLiteral: "a literal", reflection.KindTemplateLiteral: "a template literal",
		reflection.KindPromise: "Promise", reflection.KindClass: "a class", reflection.KindEnum: "an enum",
		reflection.KindUnion: "a union", reflection.KindIntersection: "an intersection", reflection.KindArray: "an array",
		reflection.KindTuple: "a tuple", reflection.KindObjectLiteral: "an object shape", reflection.KindFunction: "a function",
		reflection.KindRef: "a reference",
	}
	for kind := reflection.KindRef; kind <= reflection.NumKinds; kind++ {
		want, named := rows[kind]
		if !named {
			want = fmt.Sprintf("kind %d", kind)
		}
		if got := KindLabel(kind); got != want {
			t.Errorf("KindLabel(%d) = %q, want %q", kind, got, want)
		}
	}
}

// A template span gets a schema only for the kinds a template literal type interpolates, and a literal.
func TestTemplateSpanSchemaText_EveryKindHasARow(t *testing.T) {
	spelled := map[reflection.ReflectionKind]string{reflection.KindString: "{type:'string'}",
		reflection.KindNumber: "{type:'number'}", reflection.KindBigInt: "{jsType:'bigint'}",
		reflection.KindLiteral: "{const:'a'}"}
	for kind := reflection.KindRef; kind < reflection.NumKinds; kind++ {
		text, ok := TemplateSpanSchemaText(map[string]any{"kind": float64(kind), "literal": "a"})
		want, spells := spelled[kind]
		if ok != spells || text != want {
			t.Errorf("kind %d spelled %q (ok %v), want %q (ok %v)", kind, text, ok, want, spells)
		}
	}
}

// An object keeps only its property members; a signature or method is not data, any other kind is left out.
func TestKeepObjectMember_EveryKindHasARow(t *testing.T) {
	expectKindRows(t, []reflection.ReflectionKind{reflection.KindPropertySignature, reflection.KindProperty},
		(&docRenderer{}).keepObjectMember)
}

func TestVisitorContract(t *testing.T) {
	visitorcontract.Check(t, visitorcontract.Options{})
}
