package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

var takenRulesOfKind = map[reflection.ReflectionKind]takenRules{
	reflection.KindObjectLiteral:     {object: true},
	reflection.KindObject:            {object: true},
	reflection.KindClass:             {object: true},
	reflection.KindArray:             {object: true, collection: "formattedArray"},
	reflection.KindTuple:             {object: true, collection: "formattedArray"},
	reflection.KindVoid:              {},
	reflection.KindString:            {},
	reflection.KindNumber:            {},
	reflection.KindBoolean:           {},
	reflection.KindBigInt:            {},
	reflection.KindNull:              {},
	reflection.KindUndefined:         {},
	reflection.KindLiteral:           {},
	reflection.KindTemplateLiteral:   {},
	reflection.KindEnum:              {},
	reflection.KindNever:             {unchecked: true},
	reflection.KindAny:               {unchecked: true},
	reflection.KindUnknown:           {unchecked: true},
	reflection.KindSymbol:            {unchecked: true},
	reflection.KindRegexp:            {unchecked: true},
	reflection.KindFunction:          {unchecked: true},
	reflection.KindMethod:            {unchecked: true},
	reflection.KindMethodSignature:   {unchecked: true},
	reflection.KindCallSignature:     {unchecked: true},
	reflection.KindPromise:           {unchecked: true},
	reflection.KindUnion:             {unchecked: true},
	reflection.KindIntersection:      {unchecked: true},
	reflection.KindProperty:          {unchecked: true},
	reflection.KindPropertySignature: {unchecked: true},
	reflection.KindIndexSignature:    {unchecked: true},
	reflection.KindParameter:         {unchecked: true},
	reflection.KindTypeParameter:     {unchecked: true},
	reflection.KindTupleMember:       {unchecked: true},
	reflection.KindEnumMember:        {unchecked: true},
	reflection.KindRest:              {unchecked: true},
	reflection.KindInfer:             {unchecked: true},
	reflection.KindRef:               {unchecked: true},
}

func TestTakenRules_EveryKindHasARow(t *testing.T) {
	for _, kind := range everyKind() {
		want, ok := takenRulesOfKind[kind]
		if !ok {
			t.Errorf("kind %d has no row", kind)
			continue
		}
		if got := takenRulesVisitor(&reflection.RunType{Kind: kind}); got != want {
			t.Errorf("kind %d takes %+v, want %+v", kind, got, want)
		}
	}
}

func TestRefusedRules_NonDataClassIsLeftToItsOwnError(t *testing.T) {
	format := &reflection.FormatAnnotation{Name: "formattedObject"}
	node := &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindNonSerializable, FormatAnnotation: format}
	if messages := refusedRules(node); len(messages) != 0 {
		t.Errorf("got %q, want none", messages)
	}
}
