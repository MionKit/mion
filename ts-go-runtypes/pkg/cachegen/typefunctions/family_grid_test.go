package typefunctions

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// kindRoot builds one root per kind, member kinds included (a member renders as its own entry). A container wraps the
// busy object, so every family has work under it.
var kindRoot = map[reflection.ReflectionKind]func() []*reflection.RunType{
	reflection.KindNever:     bareRoot(reflection.KindNever),
	reflection.KindAny:       bareRoot(reflection.KindAny),
	reflection.KindUnknown:   bareRoot(reflection.KindUnknown),
	reflection.KindVoid:      bareRoot(reflection.KindVoid),
	reflection.KindObject:    bareRoot(reflection.KindObject),
	reflection.KindString:    bareRoot(reflection.KindString),
	reflection.KindNumber:    bareRoot(reflection.KindNumber),
	reflection.KindBoolean:   bareRoot(reflection.KindBoolean),
	reflection.KindSymbol:    bareRoot(reflection.KindSymbol),
	reflection.KindBigInt:    bareRoot(reflection.KindBigInt),
	reflection.KindNull:      bareRoot(reflection.KindNull),
	reflection.KindUndefined: bareRoot(reflection.KindUndefined),
	reflection.KindRegexp:    bareRoot(reflection.KindRegexp),
	reflection.KindLiteral:   literalFixture("a"),
	reflection.KindTemplateLiteral: func() []*reflection.RunType {
		return []*reflection.RunType{{ID: "root", Kind: reflection.KindTemplateLiteral, Literal: map[string]any{"templateLiteral": map[string]any{
			"texts": []any{"id-", ""}, "placeholders": []any{map[string]any{"kind": float64(reflection.KindNumber)}}}}}}
	},
	reflection.KindProperty:      memberRoot(reflection.KindProperty),
	reflection.KindMethod:        bareRoot(reflection.KindMethod),
	reflection.KindFunction:      bareRoot(reflection.KindFunction),
	reflection.KindParameter:     memberRoot(reflection.KindParameter),
	reflection.KindPromise:       busyRoot(&reflection.RunType{ID: "root", Kind: reflection.KindPromise, Child: makeRef("busy")}),
	reflection.KindTypeParameter: bareRoot(reflection.KindTypeParameter),
	reflection.KindClass: busyRoot(
		&reflection.RunType{ID: "prop", Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: makeRef("busy")},
		&reflection.RunType{ID: "root", Kind: reflection.KindClass, Children: []*reflection.RunType{makeRef("prop")}}),
	reflection.KindEnum:       enumFixture("a", "b"),
	reflection.KindEnumMember: bareRoot(reflection.KindEnumMember),
	reflection.KindUnion: busyRoot(&reflection.RunType{ID: "null", Kind: reflection.KindNull},
		&reflection.RunType{ID: "root", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("busy"), makeRef("null")}}),
	reflection.KindIntersection: busyRoot(&reflection.RunType{ID: "root", Kind: reflection.KindIntersection, Children: []*reflection.RunType{makeRef("busy")}}),
	reflection.KindArray:        busyRoot(&reflection.RunType{ID: "root", Kind: reflection.KindArray, Child: makeRef("busy")}),
	reflection.KindTuple: busyRoot(
		&reflection.RunType{ID: "slot", Kind: reflection.KindTupleMember, Position: new(0), Child: makeRef("busy")},
		&reflection.RunType{ID: "root", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("slot")}}),
	reflection.KindTupleMember: busyRoot(&reflection.RunType{ID: "root", Kind: reflection.KindTupleMember, Position: new(0), Child: makeRef("busy")}),
	reflection.KindRest:        busyRoot(&reflection.RunType{ID: "root", Kind: reflection.KindRest, Child: makeRef("busy")}),
	reflection.KindObjectLiteral: busyRoot(
		&reflection.RunType{ID: "prop", Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef("busy")},
		&reflection.RunType{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("prop")}}),
	reflection.KindIndexSignature:    busyRoot(&reflection.RunType{ID: "root", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("busy")}),
	reflection.KindPropertySignature: memberRoot(reflection.KindPropertySignature),
	reflection.KindMethodSignature:   bareRoot(reflection.KindMethodSignature),
	reflection.KindInfer:             bareRoot(reflection.KindInfer),
	reflection.KindCallSignature:     bareRoot(reflection.KindCallSignature),
}

// gridShapes are the shapes of one kind a column must tell apart: the busy object hides a container's own answer.
var gridShapes = map[string]func() []*reflection.RunType{
	"record": busyRoot(
		&reflection.RunType{ID: "index", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("busy")},
		&reflection.RunType{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("index")}}),
	"Map": busyRoot(
		&reflection.RunType{ID: "key", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapKey, Name: "key", Position: new(0), Child: makeRef("str")},
		&reflection.RunType{ID: "value", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Name: "value", Position: new(1), Child: makeRef("busy")},
		&reflection.RunType{ID: "root", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, Arguments: []*reflection.RunType{makeRef("key"), makeRef("value")}}),
	"Set": busyRoot(
		&reflection.RunType{ID: "item", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Name: "item", Position: new(0), Child: makeRef("busy")},
		&reflection.RunType{ID: "root", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, Arguments: []*reflection.RunType{makeRef("item")}}),
	"template joined to a rewritten format": func() []*reflection.RunType {
		return []*reflection.RunType{{ID: "root", Kind: reflection.KindTemplateLiteral,
			Literal:          map[string]any{"templateLiteral": map[string]any{"texts": []any{"id-", ""}, "placeholders": []any{map[string]any{"kind": int(reflection.KindString)}}}},
			FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat", Params: map[string]any{"transform": map[string]any{"trim": true}}}}}
	},
	"class of strings": func() []*reflection.RunType {
		return []*reflection.RunType{mkStr(), {ID: "a", Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: makeRef("str")},
			{ID: "root", Kind: reflection.KindClass, Children: []*reflection.RunType{makeRef("a")}}}
	},
	"Promise of a string": func() []*reflection.RunType { return []*reflection.RunType{mkStr(), mockPromiseOf("root", "str")} },
	"Map of strings": func() []*reflection.RunType {
		return append(mockIterableOf("root", reflection.SubKindMap, "str", "str"), mkStr())
	},
	"Set of strings": func() []*reflection.RunType {
		return append(mockIterableOf("root", reflection.SubKindSet, "str"), mkStr())
	},
	"array of strings": func() []*reflection.RunType {
		return []*reflection.RunType{mkStr(), {ID: "root", Kind: reflection.KindArray, Child: makeRef("str")}}
	},
	"tuple of strings": func() []*reflection.RunType {
		return []*reflection.RunType{mkStr(), {ID: "slot", Kind: reflection.KindTupleMember, Position: new(0), Child: makeRef("str")},
			{ID: "root", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("slot")}}}
	},
	"object of strings": func() []*reflection.RunType {
		return []*reflection.RunType{mkStr(), {ID: "a", Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef("str")},
			{ID: "b", Kind: reflection.KindPropertySignature, Name: "b", IsSafeName: true, Optional: true, Child: makeRef("str")},
			{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("a"), makeRef("b")}}}
	},
	"record of strings": func() []*reflection.RunType {
		return []*reflection.RunType{mkStr(), {ID: "index", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("str")},
			{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("index")}}}
	},
	"union of atomics": func() []*reflection.RunType {
		return []*reflection.RunType{mkStr(), {ID: "nul", Kind: reflection.KindNull}, mockUnionOf("root", "nul", "str")}
	},
}

func bareRoot(kind reflection.ReflectionKind) func() []*reflection.RunType {
	return func() []*reflection.RunType { return []*reflection.RunType{{ID: "root", Kind: kind}} }
}

func memberRoot(kind reflection.ReflectionKind) func() []*reflection.RunType {
	return busyRoot(&reflection.RunType{ID: "root", Kind: kind, Name: "a", IsSafeName: true, Child: makeRef("busy")})
}

// busyRoot puts the busy object `{d: Date, s: Lower, a: string[]}` under the given nodes, root last.
func busyRoot(nodes ...*reflection.RunType) func() []*reflection.RunType {
	return func() []*reflection.RunType {
		lower := &reflection.RunType{ID: "lower", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{
			Name: "stringFormat", Params: map[string]any{"transform": map[string]any{"lowercase": true}}}}
		prop := func(id, name, child string) *reflection.RunType {
			return &reflection.RunType{ID: id, Kind: reflection.KindPropertySignature, Name: name, IsSafeName: true, Child: makeRef(child)}
		}
		out := []*reflection.RunType{
			mkStr(), lower,
			{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
			{ID: "strs", Kind: reflection.KindArray, Child: makeRef("str")},
			prop("pd", "d", "date"), prop("ps", "s", "lower"), prop("pa", "a", "strs"),
			{ID: "busy", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pd"), makeRef("ps"), makeRef("pa")}},
		}
		for _, node := range nodes {
			copied := *node
			out = append(out, &copied)
		}
		return out
	}
}

// gridColumns: the base variant of every emitter, with its family key (the test checks the two match); variants read
// an option inside a case and keep their own tests.
var gridColumns = []struct {
	emitter Emitter
	key     string
}{
	{ValidateEmitter{}, "validate"},
	{ValidationErrorsEmitter{}, "validationErrors"},
	{PrepareForJsonEmitter{}, "prepareForJsonMutate"},
	{RestoreFromJsonEmitter{}, "restoreFromJsonMutate"},
	{PrepareForJsonCloneEmitter{}, "prepareForJsonClone"},
	{RestoreFromJsonCloneEmitter{}, "restoreFromJsonClone"},
	{CompactForJsonEmitter{}, "compactForJson"},
	{CompactFromJsonEmitter{}, "compactFromJson"},
	{RemoveUnknownKeysEmitter{shared: sharedValuesWarn}, "removeUnknownKeys"},
	{FormatTransformEmitter{}, "formatTransform"},
	{JsonSchemaDocEmitter{}, "jsonSchema"},
	{ClassSerializerRegEmitter{}, "classSerializerReg"},
	{ParseEmitter{}, "parseClone"},
	{MockEmitter{}, "mock"},
}

// gridAnswer reduces a family's root entry to one cell; no root entry means the family's Supports refused it.
func gridAnswer(key string, nodes []*reflection.RunType) string {
	graph := FamilyByKey(key).Collect(protocol.Dump{RunTypes: nodes}, RenderOpts{EmitMode: constants.EmitBoth}, nil)
	graph.Cascade()
	for entryKey, entry := range graph {
		if entry.Kind != entrymodules.KindTypeFn || !strings.HasSuffix(entryKey, "_root") {
			continue
		}
		switch {
		case entry.Throw != nil:
			return refused(entry.Throw.Code)
		case entry.IsNoop:
			return identity
		}
		return code
	}
	return unsupported
}

const (
	code        = "code"
	identity    = "identity"
	unsupported = "unsupported"
)

func refused(diagCode string) string { return "refused " + diagCode }

// refusedRoot: the row of a non-data root; every throwing family refuses it with its own code for the class.
func refusedRoot(class, removeUnknownKeys string) []string {
	return []string{
		refused("validate-" + class + "-root"), refused("validation-errors-" + class + "-root"),
		refused("json-prepare-" + class + "-root"), refused("json-restore-" + class + "-root"),
		refused("json-prepare-clone-" + class + "-root"), refused("json-restore-" + class + "-root"),
		refused("json-prepare-clone-" + class + "-root"), refused("json-restore-" + class + "-root"),
		removeUnknownKeys, identity, code, code, refused("json-restore-" + class + "-root"), refused("mock-" + class + "-root"),
	}
}

// rootless: the row of a kind never a root (never built, or a parameter: only a member of its function, Map or Set).
// The first nine families' Supports refuse it; format, schema and class registry answer as for any kind; parse
// compiles it to a throw with no code of its own.
var rootless = []string{
	unsupported, unsupported, unsupported, unsupported, unsupported, unsupported, unsupported, unsupported, unsupported,
	identity, code, code, refused("internal-kind-not-compilable"), refused("internal-kind-not-compilable"),
}

// gridRows: one cell per gridColumns entry, in order; never-built kinds pin today's answer, no user type reaches them.
var gridRows = map[reflection.ReflectionKind][]string{
	reflection.KindNever: {code, code, refused("json-prepare-never-root"), refused("json-restore-never-root"),
		refused("json-prepare-clone-never-root"), refused("json-restore-never-root"), refused("json-prepare-clone-never-root"),
		refused("json-restore-never-root"), identity, identity, code, code, refused("json-restore-never-root"), refused("mock-never-root")},
	reflection.KindAny:     {identity, identity, identity, identity, identity, identity, identity, identity, identity, identity, code, code, identity, code},
	reflection.KindUnknown: {identity, identity, identity, identity, identity, identity, identity, identity, identity, identity, code, code, identity, code},
	reflection.KindVoid:    {code, code, code, code, code, code, code, code, identity, identity, code, code, code, code},
	reflection.KindObject:  {code, code, identity, identity, identity, identity, identity, identity, identity, identity, code, code, code, code},
	reflection.KindString:  {code, code, identity, identity, identity, identity, identity, identity, identity, identity, code, code, code, code},
	reflection.KindNumber:  {code, code, identity, identity, identity, identity, identity, identity, identity, identity, code, code, code, code},
	reflection.KindBoolean: {code, code, identity, identity, identity, identity, identity, identity, identity, identity, code, code, code, code},
	reflection.KindSymbol:  refusedRoot("symbol", identity),
	reflection.KindBigInt:  {code, code, code, code, code, code, code, code, identity, identity, code, code, code, code},
	reflection.KindNull:    {code, code, identity, identity, identity, identity, identity, identity, identity, identity, code, code, code, code},
	// undefined: the JSON families write and read the absent marker.
	reflection.KindUndefined:       {code, code, code, code, code, code, code, code, identity, identity, code, code, code, code},
	reflection.KindRegexp:          refusedRoot("non-data", code),
	reflection.KindLiteral:         {code, code, identity, identity, identity, identity, identity, identity, identity, identity, code, code, code, code},
	reflection.KindTemplateLiteral: {code, code, identity, identity, identity, identity, identity, identity, identity, identity, code, code, code, code},
	// A member renders as its own entry: its child's work. prepareForJsonMutate leaves a Date to JSON.stringify.
	reflection.KindProperty:      {code, code, identity, code, code, code, code, code, code, code, code, code, code, code},
	reflection.KindMethod:        refusedRoot("function", code),
	reflection.KindFunction:      refusedRoot("function", code),
	reflection.KindParameter:     rootless,
	reflection.KindPromise:       refusedRoot("non-data", code),
	reflection.KindClass:         {code, code, identity, code, code, code, code, code, code, code, code, code, code, code},
	reflection.KindTypeParameter: rootless, // never built
	reflection.KindEnum:          {code, code, identity, identity, identity, identity, identity, identity, identity, identity, code, code, code, code},
	// busy | null. removeUnknownKeys refuses a union with an object member: it cannot tell which shape to rebuild.
	reflection.KindUnion: {code, code, code, code, code, code, code, code, refused("unknown-keys-object-union"), code, code, code, code, code},
	// never built: collapsed in Go before the wire.
	reflection.KindIntersection:      {unsupported, unsupported, identity, identity, identity, identity, identity, identity, identity, identity, code, code, code, refused("internal-kind-not-compilable")},
	reflection.KindArray:             {code, code, identity, code, code, code, code, code, code, code, code, code, code, code},
	reflection.KindTuple:             {code, code, identity, code, code, code, code, code, code, code, code, code, code, code},
	reflection.KindTupleMember:       {code, code, identity, code, code, code, code, code, code, code, code, code, code, code},
	reflection.KindEnumMember:        rootless, // never built
	reflection.KindRest:              rootless, // never built
	reflection.KindObjectLiteral:     {code, code, identity, code, code, code, code, code, code, code, code, code, code, code},
	reflection.KindIndexSignature:    {code, code, identity, code, code, code, code, code, code, code, code, code, code, refused("internal-kind-not-compilable")},
	reflection.KindPropertySignature: {code, code, identity, code, code, code, code, code, code, code, code, code, code, code},
	reflection.KindMethodSignature:   refusedRoot("function", code),
	reflection.KindInfer:             rootless, // never built
	reflection.KindCallSignature:     refusedRoot("function", code),
}

var gridShapeRows = map[string][]string{
	"record":              {code, code, identity, code, code, code, code, code, code, code, code, code, code, code},
	"Map":                 {code, code, code, code, code, code, code, code, code, code, code, code, code, code},
	"Set":                 {code, code, code, code, code, code, code, code, code, code, code, code, code, code},
	"class of strings":    {code, code, identity, identity, code, code, code, code, code, identity, code, code, code, code},
	"Promise of a string": refusedRoot("non-data", code),
	"Map of strings":      {code, code, code, code, code, code, code, code, code, identity, code, code, code, code},
	"Set of strings":      {code, code, code, code, code, code, code, code, code, identity, code, code, code, code},
	"array of strings":    {code, code, identity, identity, identity, identity, identity, identity, code, identity, code, code, code, code},
	"object of strings":   {code, code, identity, identity, code, code, code, code, code, identity, code, code, code, code},
	"record of strings":   {code, code, identity, code, code, code, code, code, code, identity, code, code, code, code},
	"tuple of strings":    {code, code, identity, identity, identity, identity, identity, identity, code, identity, code, code, code, code},
	"union of atomics":    {code, code, identity, identity, code, identity, code, identity, identity, identity, code, code, code, code},
}

// TestFamilyEmitters_EveryKindHasARow pins each family's base variant per kind through the walker, front door included.
func TestFamilyEmitters_EveryKindHasARow(t *testing.T) {
	for _, column := range gridColumns {
		if FamilyByKey(column.key).Emitter != column.emitter {
			t.Fatalf("column %s: the family's emitter is %#v, not %#v", column.key, FamilyByKey(column.key).Emitter, column.emitter)
		}
	}
	check := func(row string, want []string, nodes []*reflection.RunType) {
		if len(want) != len(gridColumns) {
			t.Errorf("%s: %d cells, want one per column (%d)", row, len(want), len(gridColumns))
			return
		}
		for i, column := range gridColumns {
			if got := gridAnswer(column.key, nodes); got != want[i] {
				t.Errorf("%s [%s]: %s, want %s", row, column.key, got, want[i])
			}
		}
	}
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		build, hasRoot := kindRoot[kind]
		want, hasRow := gridRows[kind]
		if !hasRoot || !hasRow {
			t.Errorf("kind %d has no root in kindRoot or no row in gridRows: build one and pin every family", kind)
			continue
		}
		check(fmt.Sprintf("kind %d", kind), want, build())
	}
	for name, want := range gridShapeRows {
		if build, ok := gridShapes[name]; ok {
			check(name, want, build())
		} else {
			t.Errorf("%s has no fixture in gridShapes", name)
		}
	}
}
