package convert

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// TestDeclKind_EveryKindAnswersEveryQuestion: a kind missing from a switch panics here, not in a build.
func TestDeclKind_EveryKindAnswersEveryQuestion(t *testing.T) {
	printer := NewDeclPrinter(func(string) *reflection.RunType { return nil })
	node := &reflection.RunType{ID: "node", Kind: reflection.KindObjectLiteral}
	for kind := DeclClass; kind < declKindCount; kind++ {
		func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					t.Errorf("DeclKind %d: %v", kind, recovered)
				}
			}()
			kind.KeepsItsName()
			kind.HasHome()
			printer.body(&PrintedDecl{Kind: kind, Name: "Named", Node: node}, nil)
			statement := (&PrintedDecl{Kind: kind, Name: "Named"}).declarationStatement("Named", "{}", false)
			if (statement == "") != (kind == DeclBuiltin) {
				t.Errorf("DeclKind %d prints %q; only a platform class prints nothing", kind, statement)
			}
		}()
	}
}
