package metastrip_test

import (
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

// typeNodeRow is how the strip treats one syntax kind, with a sample holding it and a brand under it.
type typeNodeRow struct {
	how    string
	sample string
}

var typeNodeRows = map[ast.Kind]typeNodeRow{
	ast.KindTypeReference:               {"arm: stripReference", "type A = TF.Email;"},
	ast.KindImportType:                  {"arm: stripReference", "type A = import('@mionjs/run-types/formats').Email;"},
	ast.KindTypeQuery:                   {"arm: a package value only; a project value's declaration is stripped", "const own = '' as TF.Email; type A = typeof own;"},
	ast.KindIntersectionType:            {"arm: stripIntersection", "type A = number & {unit?: 1};"},
	ast.KindExpressionWithTypeArguments: {"walked: its type arguments", "class B<T> {} class A extends B<TF.Email> {}"},
	ast.KindIndexedAccessType:           {"arm: a package type only; a project type's declaration is stripped", "type U = {a: TF.Email}; type A = U['a'];"},
	ast.KindParenthesizedType:           {"walked", "type A = (TF.Email)[];"},
	ast.KindTypePredicate:               {"walked", "declare function isA(x: unknown): x is TF.Email;"},
	ast.KindFunctionType:                {"walked", "type A = (x: TF.Email) => void;"},
	ast.KindConstructorType:             {"walked", "type A = new (x: TF.Email) => object;"},
	ast.KindTypeLiteral:                 {"walked", "type A = {a: TF.Email};"},
	ast.KindArrayType:                   {"walked", "type A = TF.Email[];"},
	ast.KindTupleType:                   {"walked", "type A = [TF.Email];"},
	ast.KindOptionalType:                {"walked", "type A = [TF.Email?];"},
	ast.KindRestType:                    {"walked", "type A = [...TF.Email[]];"},
	ast.KindUnionType:                   {"walked", "type A = TF.Email | 1;"},
	ast.KindConditionalType:             {"walked", "type A<T> = T extends TF.Email ? 1 : 0;"},
	ast.KindInferType:                   {"walked", "type A<T> = T extends Array<infer U extends TF.Email> ? U : 0;"},
	ast.KindThisType:                    {"walked", "interface A { me(): this; e: TF.Email }"},
	ast.KindTypeOperator:                {"walked", "type A = readonly TF.Email[];"},
	ast.KindMappedType:                  {"walked", "type A = {[K in 'a']: TF.Email};"},
	ast.KindLiteralType:                 {"walked", "type A = 'x' | TF.Email;"},
	ast.KindNamedTupleMember:            {"walked", "type A = [email: TF.Email];"},
	ast.KindTemplateLiteralType:         {"walked: a format inside a template is a plain string to scriptc", "type A = `a${TF.Email}`;"},
	ast.KindTemplateLiteralTypeSpan:     {"walked", "type A = `a${TF.Email}b`;"},
}

// TestStrip_EveryTypeNodeKindHasARow: each type node kind says how the strip treats it, and a brand under it goes.
func TestStrip_EveryTypeNodeKindHasARow(t *testing.T) {
	kinds := []ast.Kind{ast.KindExpressionWithTypeArguments}
	for kind := ast.KindFirstTypeNode; kind <= ast.KindLastTypeNode; kind++ {
		kinds = append(kinds, kind)
	}
	for _, kind := range kinds {
		row, ok := typeNodeRows[kind]
		if !ok {
			t.Errorf("syntax kind %v has no row in typeNodeRows: say how the strip treats it", kind)
			continue
		}
		text, seen := stripSourcesWithKinds(t, map[string]string{"main.ts": header + row.sample + "\n", "temporal.d.ts": testfixtures.TemporalDTS})
		if !seen[kind] {
			t.Errorf("syntax kind %v: its sample never writes one: %s", kind, row.sample)
		}
		if body := strings.TrimPrefix(text, header); strings.Contains(body, "TF.") {
			t.Errorf("syntax kind %v (%s): a brand under it stays: %s", kind, row.how, body)
		}
	}
}
