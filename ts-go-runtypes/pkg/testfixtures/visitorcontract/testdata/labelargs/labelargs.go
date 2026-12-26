package labelargs

import "github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"

//mion:visitor
func rootOnlyVisitor() bool { return true }

//mion:visitor TestA_EveryKindHasARow TestB_EveryKindHasARow
func twoNamesVisitor() bool { return true }

//mion:kind-subset TestC_EveryKindHasARow
func subsetWithArgs(node *reflection.RunType) bool {
	switch node.Kind {
	case reflection.KindString:
		return true
	default:
		return false
	}
}
