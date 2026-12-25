package schemadoc

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// expectKindRows runs a check over a bare node of every kind: a dropped label panics, a flipped row fails.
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

func TestDocVisitor_EveryKindRenders(t *testing.T) {
	for kind := reflection.KindRef; kind < reflection.NumKinds; kind++ {
		if doc := renderDoc(&reflection.RunType{Kind: kind}, nil); doc.Source == "" {
			t.Errorf("kind %d renders nothing", kind)
		}
	}
}
