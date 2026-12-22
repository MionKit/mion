package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

type typedBodyRow struct {
	name      string
	rt        *reflection.RunType
	familyKey string
	// ts must be in the typed body; js is the same code in the untyped one.
	ts, js string
}

func expectTypedBodies(t *testing.T, refTable map[string]*reflection.RunType, rows []typedBodyRow) {
	t.Helper()
	for _, row := range rows {
		for _, typed := range []bool{true, false} {
			walker := NewWalker(row.rt, row.familyKey, FamilyByKey(row.familyKey).Emitter)
			walker.RefTable, walker.Typed = refTable, typed
			compiled := compileText(walker).all()
			want := row.js
			if typed {
				want = row.ts
				if !strings.Contains(JsText(compiled), row.js) {
					t.Errorf("%s: the JS half of the typed body has no %q in:\n%s", row.name, row.js, JsText(compiled))
				}
			}
			if !strings.Contains(TsText(compiled), want) {
				t.Errorf("%s (typed %v): no %q in:\n%s", row.name, typed, want, TsText(compiled))
			}
		}
	}
}

func collectionOf(id string, subKind reflection.ReflectionSubKind, arguments ...*reflection.RunType) *reflection.RunType {
	collection := &reflection.RunType{ID: id, Kind: reflection.KindClass, SubKind: subKind}
	for _, argument := range arguments {
		collection.Arguments = append(collection.Arguments, &reflection.RunType{Child: argument})
	}
	return collection
}

func formattedString(id, name string, params map[string]any) *reflection.RunType {
	return &reflection.RunType{ID: id, Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: name, Params: params}}
}

func TestValidateLoops_NameAnUnreadVariableWithAnUnderscore(t *testing.T) {
	anything, str := &reflection.RunType{ID: "a1", Kind: reflection.KindAny}, &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	unreadMap, readMap := collectionOf("m1", reflection.SubKindMap, anything, anything), collectionOf("m2", reflection.SubKindMap, anything, str)
	unreadSet, readSet := collectionOf("e1", reflection.SubKindSet, anything), collectionOf("e2", reflection.SubKindSet, str)
	var rows []typedBodyRow
	for _, familyKey := range []string{"validate", "validationErrors"} {
		rows = append(rows,
			typedBodyRow{familyKey + " unread Map", unreadMap, familyKey, "for (const _entry0 of v.entries()) {", "for (const entry0 of v.entries()) {"},
			typedBodyRow{familyKey + " read Map", readMap, familyKey, "for (const entry0 of v.entries()) {", "for (const entry0 of v.entries()) {"},
			typedBodyRow{familyKey + " unread Set", unreadSet, familyKey, "for (const _item0 of v.values()) {", "for (const item0 of v.values()) {"},
			typedBodyRow{familyKey + " read Set", readSet, familyKey, "for (const item0 of v.values()) {", "for (const item0 of v.values()) {"})
	}
	expectTypedBodies(t, nil, rows)
}

func TestFormatChecks_WriteTheirAny(t *testing.T) {
	json := formattedString("f1", "stringFormat", map[string]any{"contentMediaType": "application/json"})
	domain := formattedString("f2", "domain", map[string]any{"names": map[string]any{"maxLength": 5.0}, "tld": map[string]any{"maxLength": 3.0}})
	email := formattedString("f3", "email", map[string]any{"localPart": map[string]any{"maxLength": 5.0}, "domain": map[string]any{"maxLength": 9.0}})
	dateTime := formattedString("f4", "dateTime", map[string]any{"min": "2020-01-01T00:00:00Z", "date": map[string]any{"format": "ISO"},
		"time": map[string]any{"format": "ISO"}, "splitChar": "T"})
	expectTypedBodies(t, nil, []typedBodyRow{
		{"JSON content", json, "validate", "((s?: any) => {try {", "((s) => {try {"},
		{"JSON content", json, "validationErrors", "((s?: any) => {try {", "((s) => {try {"},
		{"domain", domain, "validate", "((s?: any) => {let count = 1, start = 0, pos: any, name: any;", "((s) => {let count = 1, start = 0, pos, name;"},
		{"domain", domain, "validationErrors", "let count = 0, start = 0, pos: any, name: any;", "let count = 0, start = 0, pos, name;"},
		{"email", email, "validate", "((e?: any) => {const atPos", "((e) => {const atPos"},
		{"date-time split", dateTime, "validate", "((dtp?: any) => dtp !== -1 && ", "((dtp) => dtp !== -1 && "},
		{"date-time bound", dateTime, "validate", " && (((dtp?: any) => ", " && (((dtp) => "},
		{"date-time bound", dateTime, "validationErrors", "((dtp?: any) => ", "((dtp) => "},
	})
}

func TestKeyedPrepare_WritesTheAnyOfItsEmptyList(t *testing.T) {
	date := &reflection.RunType{ID: "d1", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	big := &reflection.RunType{ID: "b1", Kind: reflection.KindBigInt}
	expectTypedBodies(t, nil, []typedBodyRow{
		{"Set", collectionOf("e1", reflection.SubKindSet, big), "prepareForJsonMutate", "const ml0: any[] = []; for (", "const ml0 = []; for ("},
		{"Map", collectionOf("m1", reflection.SubKindMap, date, big), "prepareForJsonMutate", "const ml0: any[] = []; for (", "const ml0 = []; for ("},
	})
}
