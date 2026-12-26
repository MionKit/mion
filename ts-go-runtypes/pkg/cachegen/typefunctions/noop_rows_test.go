package typefunctions

import (
	"fmt"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// noopColumns: every noop predicate and the restore key guard, each asked from a walker's context like the walker
// asks it. gate names the family whose noop gate the column backs (nil: no gate of its own).
var noopColumns = []struct {
	name string
	ask  func(*reflection.RunType, *EmitContext) bool
	gate Emitter
}{
	{"prepare", isNoopForPrepareJson, PrepareForJsonEmitter{}},
	{"restore", func(rt *reflection.RunType, ctx *EmitContext) bool { return jsonNoopTopLevel(rt, ctx, noopModeRestore) }, nil},
	{"droppedKey", func(rt *reflection.RunType, ctx *EmitContext) bool {
		return jsonNoopTopLevel(rt, ctx, noopModeDroppedKey)
	}, nil},
	{"restoreKeyGuard", restoreKeyGuardReachable, nil},
	{"format", isNoopForFormatTransform, FormatTransformEmitter{}},
	{"compactFromJson", isNoopForCompactFromJson, CompactFromJsonEmitter{}},
	{"restoreJsonSafe", isNoopForRestoreJsonSafe, RestoreFromJsonCloneEmitter{}},
	{"removeUnknownKeys", isNoopForRemoveUnknownKeys, RemoveUnknownKeysEmitter{shared: sharedValuesWarn}},
}

// noopAnswers asks every column over one fixture (root last).
func noopAnswers(nodes []*reflection.RunType) (root *reflection.RunType, refTable map[string]*reflection.RunType, answers []bool) {
	refTable, root = refTableOf(nodes...), nodes[len(nodes)-1]
	for _, column := range noopColumns {
		walker := NewWalker(root, "noop", ValidateEmitter{})
		walker.RefTable = refTable
		ctx := walker.getEmitContext(walker.accessor)
		answers = append(answers, column.ask(root, ctx))
		walker.putEmitContext(ctx)
	}
	return root, refTable, answers
}

// noopRows: one row per kind (kindRoot's fixtures), one verdict per noopColumns entry, in that order:
// prepare, restore, droppedKey, restoreKeyGuard, format, compactFromJson, restoreJsonSafe, removeUnknownKeys.
// restoreKeyGuard: a restored key needs a guard, so the restore is not the identity.
var noopRows = map[reflection.ReflectionKind][]bool{
	reflection.KindNever:           {false, false, false, false, true, false, false, true},
	reflection.KindAny:             {true, true, true, false, true, true, true, true},
	reflection.KindUnknown:         {true, true, true, false, true, true, true, true},
	reflection.KindVoid:            {false, false, false, false, true, false, false, true},
	reflection.KindObject:          {true, true, true, false, true, true, true, true},
	reflection.KindString:          {true, true, true, false, true, true, true, true},
	reflection.KindNumber:          {true, true, true, false, true, true, true, true},
	reflection.KindBoolean:         {true, true, true, false, true, true, true, true},
	reflection.KindSymbol:          {false, false, false, false, true, false, false, true},
	reflection.KindBigInt:          {false, false, false, false, true, false, false, true},
	reflection.KindNull:            {true, true, true, false, true, true, true, true},
	reflection.KindUndefined:       {false, false, false, false, true, false, false, true},
	reflection.KindRegexp:          {false, false, false, false, true, false, false, false},
	reflection.KindLiteral:         {true, true, true, false, true, true, true, true},
	reflection.KindTemplateLiteral: {true, true, true, false, true, true, true, true},
	// The busy child: its Date is left to JSON.stringify, restored by every decoder; its string is lowercased.
	reflection.KindProperty:      {true, false, false, false, false, false, false, false},
	reflection.KindMethod:        {false, false, false, false, true, false, false, false},
	reflection.KindFunction:      {false, false, false, false, true, false, false, false},
	reflection.KindParameter:     {false, false, false, false, true, false, false, true},
	reflection.KindPromise:       {false, false, false, false, true, false, false, false},
	reflection.KindClass:         {true, false, false, false, false, false, false, false},
	reflection.KindTypeParameter: {false, false, false, false, true, false, false, true}, // never built
	reflection.KindEnum:          {true, true, true, false, true, true, true, true},
	// busy | null: the format transform answers notYet, it does not reach inside a union yet.
	reflection.KindUnion:             {false, false, false, false, true, false, false, false},
	reflection.KindIntersection:      {true, true, true, false, true, true, true, true}, // never built
	reflection.KindArray:             {true, false, false, false, false, false, false, false},
	reflection.KindTuple:             {true, false, false, false, false, false, false, false},
	reflection.KindTupleMember:       {true, false, false, false, false, false, false, false},
	reflection.KindEnumMember:        {false, false, false, false, true, false, false, true}, // never built
	reflection.KindRest:              {false, false, false, false, true, false, false, true}, // never built
	reflection.KindObjectLiteral:     {true, false, false, false, false, false, false, false},
	reflection.KindIndexSignature:    {true, false, false, true, true, false, false, false}, // format: notYet
	reflection.KindPropertySignature: {true, false, false, false, false, false, false, false},
	reflection.KindMethodSignature:   {false, false, false, false, true, false, false, false},
	reflection.KindInfer:             {false, false, false, false, true, false, false, true}, // never built
	reflection.KindCallSignature:     {false, false, false, false, true, false, false, false},
}

// noopShapeRows: the format transform answers notYet for each, it does not reach inside them yet.
var noopShapeRows = map[string][]bool{
	"record": {true, false, false, true, true, false, false, false},
	"Map":    {false, false, false, false, true, false, false, false},
	"Set":    {false, false, false, false, true, false, false, false},
}

// TestNoopPredicates_EveryKindHasARow pins every noop verdict per kind. A column backing a family's noop gate also runs
// NoopPredicateAgreement: a noop verdict over a body that is not the identity would ship the identity (data
// corruption). The restore gate is the restore column and the key guard together, checked on RestoreFromJsonEmitter.
func TestNoopPredicates_EveryKindHasARow(t *testing.T) {
	check := func(row string, want []bool, nodes []*reflection.RunType) {
		if len(want) != len(noopColumns) {
			t.Errorf("%s: %d verdicts, want one per column (%d)", row, len(want), len(noopColumns))
			return
		}
		root, refTable, answers := noopAnswers(nodes)
		for i, column := range noopColumns {
			if answers[i] != want[i] {
				t.Errorf("%s [%s]: %v, want %v", row, column.name, answers[i], want[i])
			}
		}
		gates := []Emitter{RestoreFromJsonEmitter{}}
		for _, column := range noopColumns {
			if column.gate != nil {
				gates = append(gates, column.gate)
			}
		}
		for _, gate := range gates {
			verdict, groundTruth, comparable := NoopPredicateAgreement(gate, root, refTable, NewFactsTable(), false)
			if comparable && verdict && !groundTruth {
				t.Errorf("%s [%T]: the predicate says noop, the compiled body is not the identity", row, gate)
			}
		}
	}
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		want, ok := noopRows[kind]
		if !ok || kindRoot[kind] == nil {
			t.Errorf("kind %d has no row in noopRows or no root in kindRoot: pin every predicate's verdict", kind)
			continue
		}
		check(fmt.Sprintf("kind %d", kind), want, kindRoot[kind]())
	}
	for name, want := range noopShapeRows {
		if build, ok := gridShapes[name]; ok {
			check(name, want, build())
		} else {
			t.Errorf("%s has no fixture in gridShapes", name)
		}
	}
}
