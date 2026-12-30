package typefunctions

import (
	"fmt"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures/visitorcontract"
)

// everyKind is the input range of every kind switch.
func everyKind() []reflection.ReflectionKind {
	kinds := []reflection.ReflectionKind{reflection.KindRef}
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		kinds = append(kinds, kind)
	}
	return kinds
}

// TestIsInlinableLeafValidateKind_EveryKindHasARow: a dropped label panics, a flipped row fails.
func TestIsInlinableLeafValidateKind_EveryKindHasARow(t *testing.T) {
	inlinable := map[reflection.ReflectionKind]bool{
		reflection.KindString: true, reflection.KindNumber: true, reflection.KindBoolean: true,
		reflection.KindBigInt: true, reflection.KindNull: true, reflection.KindUndefined: true,
		reflection.KindVoid: true, reflection.KindRegexp: true, reflection.KindObject: true,
		reflection.KindLiteral: true, reflection.KindEnum: true, reflection.KindPromise: true,
		reflection.KindFunction: true, reflection.KindMethod: true,
		reflection.KindMethodSignature: true, reflection.KindCallSignature: true,
	}
	for _, kind := range everyKind() {
		// A class with no subkind is a user class: it recurses, so it never inlines.
		if got := isInlinableLeafValidateKind(&reflection.RunType{Kind: kind}); got != inlinable[kind] {
			t.Errorf("kind %d: inlinable = %v, want %v", kind, got, inlinable[kind])
		}
	}
}

// TestBaseKindGuard_EveryKindHasARow: a dropped label panics, a guard on a kind with none fails.
func TestBaseKindGuard_EveryKindHasARow(t *testing.T) {
	guarded := map[reflection.ReflectionKind]string{
		reflection.KindString:          "typeof v==='string'",
		reflection.KindTemplateLiteral: "typeof v==='string'",
		reflection.KindNumber:          numberBaseCheck("", codenode.Argument("v")).Src(),
		reflection.KindBigInt:          "typeof v==='bigint'",
		reflection.KindClass:           "(typeof v==='object'&&v!==null)",
		reflection.KindArray:           "Array.isArray(v)",
		reflection.KindTuple:           "Array.isArray(v)",
		reflection.KindObjectLiteral:   "typeof v==='object'&&v!==null",
		reflection.KindObject:          "typeof v==='object'&&v!==null",
	}
	for _, kind := range everyKind() {
		if got := baseKindGuard(&reflection.RunType{Kind: kind}, codenode.Argument("v"), "").Src(); got != guarded[kind] {
			t.Errorf("kind %d: guard = %q, want %q", kind, got, guarded[kind])
		}
	}
}

// TestEmitVisitor_UnwalkedKindsKeepTheirAnswer: no family emits code for these kinds, and a dropped label panics.
func TestEmitVisitor_UnwalkedKindsKeepTheirAnswer(t *testing.T) {
	unwalked := []reflection.ReflectionKind{
		reflection.KindParameter, reflection.KindTypeParameter, reflection.KindEnumMember,
		reflection.KindRest, reflection.KindInfer, reflection.KindRef,
	}
	families := []struct {
		name    string
		emitter Emitter
		want    CodeType
	}{
		{"validate", ValidateEmitter{}, CodeNS},
		{"validationErrors", ValidationErrorsEmitter{}, CodeNS},
		{"parse", ParseEmitter{}, CodeNS},
		{"prepareForJson", PrepareForJsonEmitter{}, CodeNS},
		{"prepareForJsonClone", PrepareForJsonCloneEmitter{}, CodeNS},
		{"restoreFromJson", RestoreFromJsonEmitter{}, CodeNS},
		{"restoreFromJsonClone", RestoreFromJsonCloneEmitter{}, CodeNS},
		{"compact", CompactForJsonEmitter{}, CodeNS},
		{"compactRestore", CompactFromJsonEmitter{}, CodeNS},
		{"mock", MockEmitter{}, CodeNS},
		{"formatTransform", FormatTransformEmitter{}, CodeS},
		{"removeUnknownKeys", RemoveUnknownKeysEmitter{}, CodeS},
	}
	for _, family := range families {
		for _, kind := range unwalked {
			ctx := &EmitContext{walker: &Walker{Emitter: family.emitter}, accessor: codenode.Argument("v")}
			got := family.emitter.EmitVisitor(&reflection.RunType{ID: "n", Kind: kind}, ctx, CodeS)
			if !got.IsEmpty() || got.Type != family.want {
				t.Errorf("%s kind %d: got %+v, want empty code typed %s", family.name, kind, got, family.want)
			}
		}
	}
}

// kindHelperColumns: every-kind one-node helpers over a minimal node (named, optional or an index when only that
// reaches the switch); a code-returning helper answers whether it wrote a node.
var kindHelperColumns = []struct {
	name string
	ask  func(node *reflection.RunType, ctx *EmitContext) string
}{
	{"DefaultIsRTInlined (named)", func(node *reflection.RunType, _ *EmitContext) string {
		named := *node
		named.TypeName = "User"
		return fmt.Sprint(DefaultIsRTInlined(&InlineContext{RT: &named}))
	}},
	{"jsonWireSupports", func(node *reflection.RunType, _ *EmitContext) string { return fmt.Sprint(jsonWireSupports(node)) }},
	{"validationSupports", func(node *reflection.RunType, _ *EmitContext) string { return fmt.Sprint(validationSupports(node)) }},
	{"unknownKeysSupports", func(node *reflection.RunType, _ *EmitContext) string { return fmt.Sprint(unknownKeysSupports(node)) }},
	{"leafKindLabel", func(node *reflection.RunType, ctx *EmitContext) string { return leafKindLabel(node, ctx.ResolveRef) }},
	{"rtTypeName", func(node *reflection.RunType, _ *EmitContext) string { return rtTypeName(node) }},
	{"isNoopForPrepareJsonSafe", func(node *reflection.RunType, ctx *EmitContext) string {
		return fmt.Sprint(isNoopForPrepareJsonSafe(node, ctx))
	}},
	{"canMutateInPlace", func(node *reflection.RunType, _ *EmitContext) string { return fmt.Sprint(canMutateInPlace(node)) }},
	{"directBaseWireGuard", func(node *reflection.RunType, _ *EmitContext) string {
		guard, disjoint := directBaseWireGuard(node)
		return fmt.Sprintf("guard=%v disjoint=%v", guard != nil, disjoint)
	}},
	{"typedWireScalarGuard", func(node *reflection.RunType, _ *EmitContext) string {
		guard, ok := typedWireScalarGuard(node, codenode.Argument("v"))
		return fmt.Sprintf("guard=%v ok=%v", guard != nil, ok)
	}},
	{"nonDataTypeLabel", func(node *reflection.RunType, ctx *EmitContext) string { return nonDataTypeLabel(node, ctx.ResolveRef) }},
	{"indexSignatureText (index of this kind)", func(node *reflection.RunType, ctx *EmitContext) string {
		return indexSignatureText(&reflection.RunType{Kind: reflection.KindIndexSignature, Index: node}, ctx.ResolveRef)
	}},
	{"TypedUniqueItemsCheck", func(node *reflection.RunType, ctx *EmitContext) string {
		ctx.formatNode = node
		defer func() { ctx.formatNode = nil }()
		return fmt.Sprintf("check=%v", ctx.TypedUniqueItemsCheck(codenode.Argument("v")) != nil)
	}},
	{"memberIsOptional (optional)", func(node *reflection.RunType, _ *EmitContext) string {
		optional := *node
		optional.Optional = true
		return fmt.Sprint(memberIsOptional(&optional))
	}},
	{"rawJsonKinds", func(node *reflection.RunType, _ *EmitContext) string { return fmt.Sprintf("%06b", rawJsonKinds(node)) }},
	{"formatShapeOf", func(node *reflection.RunType, _ *EmitContext) string { return fmt.Sprint(formatShapeOf(node)) }},
	{"mockGapOf", func(node *reflection.RunType, ctx *EmitContext) string { return mockGapOf(node, ctx).what }},
}

// kindHelperAnswers uses a typed scriptc walker's context so TypedUniqueItemsCheck reaches its switch.
func kindHelperAnswers(kind reflection.ReflectionKind) []string {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	node := &reflection.RunType{ID: "n", Kind: kind, Child: makeRef("str"), Index: makeRef("str")}
	if kind == reflection.KindRef {
		node = makeRef("str")
	}
	walker := NewWalker(node, "helpers", ValidateEmitter{})
	walker.RefTable = map[string]*reflection.RunType{"str": str, "n": node}
	walker.Profile = scriptcProfile()
	walker.VariantOptions = map[string]bool{constants.TypedInputOption: true}
	ctx := walker.getEmitContext(walker.accessor)
	defer walker.putEmitContext(ctx)
	answers := make([]string, len(kindHelperColumns))
	for i, column := range kindHelperColumns {
		answers[i] = column.ask(node, ctx)
	}
	return answers
}

// kindHelperRows: one answer per kindHelperColumns entry, in that order.
var kindHelperRows = map[reflection.ReflectionKind][]string{
	reflection.KindRef:               {"true", "false", "false", "false", "Unsupported", "", "true", "true", "guard=false disjoint=false", "guard=false ok=false", "value", "[key: string]", "check=false", "true", "111111", "0", ""},
	reflection.KindNever:             {"true", "true", "true", "true", "Never", "never", "false", "false", "guard=false disjoint=false", "guard=false ok=false", "never", "[key]", "check=false", "true", "111111", "0", ""},
	reflection.KindAny:               {"true", "true", "true", "true", "Unsupported", "any", "true", "false", "guard=false disjoint=false", "guard=false ok=false", "value", "[key]", "check=false", "true", "111111", "0", ""},
	reflection.KindUnknown:           {"true", "true", "true", "true", "Unsupported", "unknown", "true", "false", "guard=false disjoint=false", "guard=false ok=false", "value", "[key]", "check=false", "true", "111111", "0", ""},
	reflection.KindVoid:              {"true", "true", "true", "true", "Unsupported", "void", "false", "false", "guard=false disjoint=false", "guard=false ok=false", "value", "[key]", "check=false", "true", "111111", "0", ""},
	reflection.KindObject:            {"true", "true", "true", "true", "Unsupported", "objectLiteral", "true", "true", "guard=false disjoint=false", "guard=false ok=false", "value", "[key]", "check=false", "true", "110000", "0", ""},
	reflection.KindString:            {"true", "true", "true", "true", "Unsupported", "string", "true", "false", "guard=true disjoint=true", "guard=true ok=true", "value", "[key: string]", "check=false", "true", "000001", "1", ""},
	reflection.KindNumber:            {"true", "true", "true", "true", "Unsupported", "number", "true", "false", "guard=true disjoint=true", "guard=true ok=true", "value", "[key: number]", "check=false", "true", "000010", "0", ""},
	reflection.KindBoolean:           {"true", "true", "true", "true", "Unsupported", "boolean", "true", "false", "guard=true disjoint=true", "guard=true ok=true", "value", "[key]", "check=false", "true", "000100", "0", ""},
	reflection.KindSymbol:            {"true", "true", "true", "true", "Symbol", "symbol", "false", "true", "guard=false disjoint=false", "guard=false ok=false", "symbol", "[key]", "check=false", "true", "111111", "0", ""},
	reflection.KindBigInt:            {"true", "true", "true", "true", "Unsupported", "bigint", "false", "false", "guard=false disjoint=false", "guard=false ok=false", "value", "[key]", "check=false", "true", "111111", "0", ""},
	reflection.KindNull:              {"true", "true", "true", "true", "Unsupported", "null", "true", "false", "guard=true disjoint=true", "guard=true ok=true", "value", "[key]", "check=false", "true", "001000", "0", ""},
	reflection.KindUndefined:         {"true", "true", "true", "true", "Unsupported", "undefined", "false", "false", "guard=false disjoint=false", "guard=false ok=false", "value", "[key]", "check=false", "true", "111111", "0", ""},
	reflection.KindRegexp:            {"true", "true", "true", "true", "RegExp", "regexp", "false", "true", "guard=false disjoint=false", "guard=false ok=false", "RegExp", "[key]", "check=false", "true", "111111", "0", mockGapBare.what},
	reflection.KindLiteral:           {"true", "true", "true", "true", "Unsupported", "literal", "true", "false", "guard=true disjoint=false", "guard=true ok=true", "value", "[key]", "check=false", "true", "001000", "0", ""},
	reflection.KindTemplateLiteral:   {"false", "true", "false", "true", "Unsupported", "templateLiteral", "true", "false", "guard=true disjoint=false", "guard=false ok=false", "value", "[key]", "check=false", "true", "000001", "1", ""},
	reflection.KindProperty:          {"true", "true", "true", "true", "Unsupported", "property", "false", "true", "guard=false disjoint=false", "guard=false ok=false", "value", "[key]", "check=false", "true", "111111", "0", ""},
	reflection.KindMethod:            {"true", "true", "true", "true", "Function", "method", "false", "true", "guard=false disjoint=false", "guard=false ok=false", "function", "[key]", "check=false", "true", "111111", "0", mockGapBare.what},
	reflection.KindFunction:          {"true", "true", "true", "true", "Function", "function", "false", "true", "guard=false disjoint=false", "guard=false ok=false", "function", "[key]", "check=false", "true", "111111", "0", mockGapBare.what},
	reflection.KindParameter:         {"true", "false", "false", "false", "Unsupported", "", "false", "true", "guard=false disjoint=false", "guard=false ok=false", "value", "[key]", "check=false", "true", "111111", "0", ""},
	reflection.KindPromise:           {"true", "true", "true", "true", "Promise", "promise", "false", "true", "guard=false disjoint=false", "guard=false ok=false", "Promise", "[key]", "check=false", "true", "111111", "0", ""},
	reflection.KindClass:             {"false", "true", "true", "true", "Class", "class", "false", "true", "guard=false disjoint=false", "guard=false ok=false", "class", "[key]", "check=false", "true", "111111", "5", ""},
	reflection.KindTypeParameter:     {"true", "false", "false", "false", "Unsupported", "", "false", "true", "guard=false disjoint=false", "guard=false ok=false", "value", "[key]", "check=false", "true", "111111", "0", ""}, // never built
	reflection.KindEnum:              {"true", "true", "true", "true", "Unsupported", "enum", "true", "false", "guard=false disjoint=false", "guard=false ok=false", "value", "[key]", "check=false", "true", "000011", "0", ""},
	reflection.KindUnion:             {"false", "false", "false", "false", "Unsupported", "union", "false", "true", "guard=false disjoint=false", "guard=false ok=false", "union", "[key]", "check=false", "true", "111111", "0", ""},
	reflection.KindIntersection:      {"false", "true", "false", "true", "Unsupported", "", "true", "true", "guard=false disjoint=false", "guard=false ok=false", "value", "[key]", "check=false", "true", "111111", "0", ""}, // never built
	reflection.KindArray:             {"false", "true", "true", "true", "Unsupported", "array", "true", "true", "guard=false disjoint=false", "guard=false ok=false", "array", "[key]", "check=true", "true", "111111", "2", ""},
	reflection.KindTuple:             {"false", "true", "true", "true", "Unsupported", "tuple", "true", "true", "guard=false disjoint=false", "guard=false ok=false", "tuple", "[key]", "check=false", "true", "111111", "2", ""},
	reflection.KindTupleMember:       {"true", "true", "true", "true", "Unsupported", "tupleMember", "false", "true", "guard=false disjoint=false", "guard=false ok=false", "value", "[key]", "check=false", "true", "111111", "0", ""},
	reflection.KindEnumMember:        {"true", "false", "false", "false", "Unsupported", "", "false", "true", "guard=false disjoint=false", "guard=false ok=false", "value", "[key]", "check=false", "true", "111111", "0", ""}, // never built
	reflection.KindRest:              {"true", "false", "false", "false", "Unsupported", "", "false", "true", "guard=false disjoint=false", "guard=false ok=false", "value", "[key]", "check=false", "true", "111111", "0", ""}, // never built
	reflection.KindObjectLiteral:     {"false", "true", "true", "true", "Unsupported", "objectLiteral", "false", "true", "guard=false disjoint=false", "guard=false ok=false", "object", "[key]", "check=false", "true", "111111", "5", ""},
	reflection.KindIndexSignature:    {"true", "true", "true", "true", "Unsupported", "indexSignature", "false", "true", "guard=false disjoint=false", "guard=false ok=false", "value", "[key]", "check=false", "false", "111111", "5", ""},
	reflection.KindPropertySignature: {"true", "true", "true", "true", "Unsupported", "propertySignature", "false", "true", "guard=false disjoint=false", "guard=false ok=false", "value", "[key]", "check=false", "true", "111111", "0", ""},
	reflection.KindMethodSignature:   {"true", "true", "true", "true", "Function", "methodSignature", "false", "true", "guard=false disjoint=false", "guard=false ok=false", "function", "[key]", "check=false", "true", "111111", "0", mockGapBare.what},
	reflection.KindInfer:             {"true", "false", "false", "false", "Unsupported", "", "false", "true", "guard=false disjoint=false", "guard=false ok=false", "value", "[key]", "check=false", "true", "111111", "0", ""}, // never built
	reflection.KindCallSignature:     {"true", "true", "true", "true", "Function", "callSignature", "false", "true", "guard=false disjoint=false", "guard=false ok=false", "function", "[key]", "check=false", "true", "111111", "0", mockGapBare.what},
}

// TestKindHelpers_EveryKindHasARow: a kind missing from a helper panics, a changed answer fails its cell.
func TestKindHelpers_EveryKindHasARow(t *testing.T) {
	for _, kind := range everyKind() {
		want, ok := kindHelperRows[kind]
		if !ok || len(want) != len(kindHelperColumns) {
			t.Errorf("kind %d has no row of %d answers in kindHelperRows: pin every helper's answer", kind, len(kindHelperColumns))
			continue
		}
		answers := kindHelperAnswers(kind)
		for i, column := range kindHelperColumns {
			if answers[i] != want[i] {
				t.Errorf("kind %d [%s]: %q, want %q", kind, column.name, answers[i], want[i])
			}
		}
	}
}

func TestVisitorContract(t *testing.T) {
	visitorcontract.Check(t, map[string]string{
		"jsonKindsVisitor": "switches on wire shapes past CheckWalk: no cycle guard, its recursion ends in unionKindsOf",
	})
}
