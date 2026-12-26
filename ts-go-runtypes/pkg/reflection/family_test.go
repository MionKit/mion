package reflection

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures/visitorcontract"
)

// classifierRow is one node per kind with the answer each one-node classifier gives it.
type classifierRow struct {
	node         *RunType
	family       Family
	nonData      NonData
	mustValidate bool
}

func classifierRows() map[ReflectionKind]classifierRow {
	plain := func(kind ReflectionKind, family Family, nonData NonData) classifierRow {
		return classifierRow{&RunType{Kind: kind}, family, nonData, false}
	}
	rows := map[ReflectionKind]classifierRow{
		KindRef:   plain(KindRef, FamilyUnknown, Data),
		KindNever: plain(KindNever, FamilyAtomic, NonDataNever),
		KindLiteral: {&RunType{Kind: KindLiteral, Literal: "1", Flags: []string{"bigint"}},
			FamilyAtomic, Data, true},
		KindBigInt:          {&RunType{Kind: KindBigInt}, FamilyAtomic, Data, true},
		KindSymbol:          plain(KindSymbol, FamilyAtomic, NonDataSymbol),
		KindRegexp:          plain(KindRegexp, FamilyAtomic, NonDataOpaque),
		KindClass:           {&RunType{Kind: KindClass, SubKind: SubKindDate}, FamilyCollection, Data, true},
		KindUnion:           {&RunType{Kind: KindUnion}, FamilyCollection, Data, true},
		KindObjectLiteral:   {&RunType{Kind: KindObjectLiteral, Children: []*RunType{{Kind: KindCallSignature}}}, FamilyCollection, NonDataFunction, false},
		KindIntersection:    plain(KindIntersection, FamilyCollection, Data),
		KindTuple:           plain(KindTuple, FamilyCollection, Data),
		KindTemplateLiteral: plain(KindTemplateLiteral, FamilyCollection, Data),
		KindPromise:         plain(KindPromise, FamilyMember, NonDataOpaque),
		KindTypeParameter:   plain(KindTypeParameter, FamilyUnknown, Data),
		KindInfer:           plain(KindInfer, FamilyUnknown, Data),
	}
	for _, kind := range []ReflectionKind{KindAny, KindUnknown, KindVoid, KindNull, KindUndefined, KindString, KindNumber,
		KindBoolean, KindObject, KindEnum, KindEnumMember} {
		rows[kind] = plain(kind, FamilyAtomic, Data)
	}
	for _, kind := range []ReflectionKind{KindProperty, KindPropertySignature, KindParameter, KindArray, KindRest,
		KindIndexSignature, KindTupleMember} {
		rows[kind] = plain(kind, FamilyMember, Data)
	}
	for _, kind := range []ReflectionKind{KindFunction, KindMethod, KindMethodSignature, KindCallSignature} {
		rows[kind] = plain(kind, FamilyFunction, NonDataFunction)
	}
	return rows
}

// Every kind, KindRef included, has a row, and each classifier gives the row's answer. The per-kind gates (nondata
// agreement, the diagnostics grid) skip FamilyUnknown kinds, so only refs and the reserved kinds may answer it.
func TestKindClassifiers_EveryKindHasARow(t *testing.T) {
	rows := classifierRows()
	for kind := KindRef; kind < NumKinds; kind++ {
		row, ok := rows[kind]
		if !ok {
			t.Errorf("kind %d has no row in classifierRows", kind)
			continue
		}
		var family Family
		var nonData NonData
		var mustValidate bool
		if panicked(func() {
			family, nonData, mustValidate = FamilyOf(kind), NonDataOf(row.node, nil), MustValidateJson(row.node)
		}) {
			t.Errorf("kind %d has no case in FamilyOf, NonDataOf or MustValidateJson", kind)
			continue
		}
		if family != row.family {
			t.Errorf("kind %d: FamilyOf = %q, want %q", kind, family, row.family)
		}
		if nonData != row.nonData {
			t.Errorf("kind %d: NonDataOf = %v, want %v", kind, nonData, row.nonData)
		}
		if mustValidate != row.mustValidate {
			t.Errorf("kind %d: MustValidateJson = %v, want %v", kind, mustValidate, row.mustValidate)
		}
	}
}

func TestVisitorContract(t *testing.T) {
	visitorcontract.Check(t, visitorcontract.Options{})
}
