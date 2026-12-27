package typefunctions

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// MockEmitter draws in the walker's order (packages/run-types/src/mocking/mockType.ts), so a seed gives one value from either.
// Its argument is the mock call (`MockCall`), never a value. A kind with no code answers CodeNS: the walker mocks that type.
type MockEmitter struct{}

func (MockEmitter) Args() []ArgSpec {
	return []ArgSpec{{Name: "c", Default: ""}}
}

// Supports is true for every node: a child with no code must reach EmitVisitor to drop its parents' entry too.
func (MockEmitter) Supports(rt *reflection.RunType) bool {
	return rt != nil
}

func (MockEmitter) IsRTInlined(ctx *InlineContext) bool {
	return DefaultIsRTInlined(ctx)
}

// IsNoopType is false: a mock never returns its argument.
func (MockEmitter) IsNoopType(*reflection.RunType, *EmitContext) bool {
	return false
}

func (MockEmitter) Finalize(codenode.Value, *codenode.Accessor) (*codenode.Node, bool) {
	return nil, false
}

func (MockEmitter) ReturnName() string {
	return "c"
}

// EmitDependencyCall is an expression: the child returns its value.
func (MockEmitter) EmitDependencyCall(_ *reflection.RunType, childID string, ctx *EmitContext) *codenode.Node {
	return ctx.emitDepCall(childID, ctx.Accessor())
}

func (MockEmitter) EmitConstraints(_ *reflection.RunType, _ *EmitContext, base RTCode) RTCode {
	return base
}

// EmitVisitor returns CodeE or a self-returning CodeRB: after a CodeS body the walker returns the argument, the mock call.
//
//mion:visitor TestFamilyEmitters_EveryKindHasARow
func (MockEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt.FormatAnnotation != nil || graphMisspells(rt.Literal) || slices.ContainsFunc(rt.Values, graphMisspells) {
		// Formats have no code yet, whatever the kind.
		return RTCode{Type: CodeNS}
	}
	if len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0 {
		return RTCode{Type: CodeNS}
	}
	if ctx.IsRoot() && mockReachesLoop(ctx) {
		return RTCode{Type: CodeNS}
	}
	switch rt.Kind {
	case reflection.KindString:
		return RTCode{Node: mockStringDraw(ctx), Type: CodeE}

	case reflection.KindNumber:
		return RTCode{Node: mockBoundedDraw(ctx, purefnids.MockNumber), Type: CodeE}

	case reflection.KindBigInt:
		return RTCode{Node: mockBoundedDraw(ctx, purefnids.MockBigint), Type: CodeE}

	case reflection.KindBoolean:
		return RTCode{Node: mockDraw(ctx, purefnids.MockBoolean), Type: CodeE}

	case reflection.KindSymbol:
		return RTCode{Node: mockDraw(ctx, purefnids.MockSymbol, mockOption(ctx, "symbolName"), mockOption(ctx, "symbolLength"),
			codenode.Code(mockOption(ctx, "symbolCharSet"), "??", mockDefault(ctx, "stringCharSet"))), Type: CodeE}

	case reflection.KindAny, reflection.KindUnknown:
		pool := ctx.NextLocalVar("pool")
		return RTCode{Type: CodeRB, Node: codenode.Code("const "+pool+"=", mockOption(ctx, "anyValuesList"), "??", mockDefault(ctx, "anyValuesList"),
			";return "+pool+"[", mockDraw(ctx, purefnids.MockInt, textNode("0"), textNode(pool+".length-1")), "]")}

	case reflection.KindEnum:
		return mockEnum(rt, ctx)

	case reflection.KindLiteral:
		return mockLiteral(rt, ctx)

	case reflection.KindTemplateLiteral:
		return mockTemplateLiteral(rt, ctx)

	case reflection.KindNull:
		return expr("null")

	case reflection.KindUndefined, reflection.KindVoid:
		return expr("undefined")

	case reflection.KindNever:
		return mockThrow("Cannot mock never type.")

	case reflection.KindArray:
		return mockArray(rt, ctx)

	case reflection.KindTuple:
		return mockTuple(rt, ctx)

	case reflection.KindTupleMember:
		return mockTupleMember(rt, ctx)

	case reflection.KindObject, reflection.KindRegexp, reflection.KindProperty, reflection.KindMethod, reflection.KindFunction,
		reflection.KindParameter, reflection.KindPromise, reflection.KindClass, reflection.KindTypeParameter,
		reflection.KindUnion, reflection.KindIntersection, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindObjectLiteral, reflection.KindIndexSignature, reflection.KindPropertySignature,
		reflection.KindMethodSignature, reflection.KindInfer, reflection.KindCallSignature, reflection.KindRef:
		return RTCode{Type: CodeNS}
	}
	panic("unreachable")
}

// mockReachesLoop: a type that leads to a loop stays on the walker, as generated code has no depth guard.
// Asked of the whole type: the flag sits on one node per loop, and which one depends on the scan order.
// Type arguments are left out: no value comes from them, and those of a labeled `RT.tuple` loop.
func mockReachesLoop(ctx *EmitContext) bool {
	valueNode := func(node *reflection.RunType) *reflection.RunType {
		if node == nil || len(node.TypeArguments) == 0 {
			return node
		}
		bare := *node
		bare.TypeArguments = nil
		return &bare
	}
	found := false
	reflection.WalkGraphResolved(valueNode(ctx.walker.RootType), func(ref *reflection.RunType) *reflection.RunType {
		return valueNode(ctx.walker.resolveRef(ref))
	}, func(node *reflection.RunType) reflection.WalkAction {
		if node.IsCircular {
			found = true
			return reflection.WalkStop
		}
		return reflection.WalkContinue
	})
	return found
}

// mockChild is the one way to a child's value, call being the context the child gets.
func mockChild(child *reflection.RunType, call *codenode.Accessor, ctx *EmitContext) RTCode {
	ctx.SetChildAccessor(call)
	code := ctx.CompileChild(child, CodeE)
	if code.IsEmpty() {
		return RTCode{Type: CodeNS}
	}
	return code
}

// mockHasNoValue asks what the walker reads from the node's `noValue` flag.
func mockHasNoValue(rt *reflection.RunType, ctx *EmitContext) bool {
	resolved := ctx.ResolveRef(rt)
	if resolved == nil {
		return false
	}
	nodes := map[string]*reflection.RunType{}
	reflection.WalkGraphResolved(resolved, ctx.walker.resolveRef, func(node *reflection.RunType) reflection.WalkAction {
		nodes[node.ID] = node
		return reflection.WalkContinue
	})
	return reflection.NoValueIDs(nodes)[resolved.ID]
}

// mockContext allocates the local of a child's context.
func mockContext(ctx *EmitContext, prefix string) *codenode.Accessor {
	local := ctx.element(prefix, ctx.Accessor())
	ctx.walker.setLocalType(local.Text(), ctx.walker.ts().name(codenode.MockCall))
	return local
}

func mockItemCount(ctx *EmitContext, call *codenode.Accessor) *codenode.Node {
	return codenode.Atom(ctx.UsePureFn(purefnids.MockInt), "(", call.Member("r", true), ",0,",
		call.Member("o", true).Member("maxRandomItemsLength", true), ")")
}

// mockItems takes the collection's own context as call, and answers false when item has no code.
func mockItems(body *codeBuilder, list *codenode.Accessor, item *reflection.RunType, count *codenode.Node, call *codenode.Accessor, ctx *EmitContext) bool {
	// The count is drawn all the same, so the values after an always empty list do not move.
	if mockHasNoValue(item, ctx) {
		body.add(count, ";")
		return true
	}
	itemCall, length := mockContext(ctx, "item"), textNode(ctx.NextLocalVar("n"))
	value := mockChild(item, itemCall, ctx)
	if value.Type == CodeNS {
		return false
	}
	body.add("const ", length, "=", count, ";")
	if codenode.ReadsLocal(value.Node, itemCall) {
		body.add("const ", itemCall, "=", ctx.UsePureFn(purefnids.MockItemContext), "(", call, ");")
	}
	body.code(countLoop(ctx.counter("i"), length, statements(list, ".push(", value.Node, ")")))
	return true
}

func mockArray(rt *reflection.RunType, ctx *EmitContext) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeNS}
	}
	var body codeBuilder
	list := ctx.element("items", nil)
	body.add("const ", list, codenode.Annotation(ctx.valueType(ctx.ResolveRef(rt.Child)).Array(), false), "=[];")
	count := codenode.Code(mockOption(ctx, "arrayLength"), "??", mockItemCount(ctx, ctx.Accessor()))
	if !mockItems(&body, list, rt.Child, count, ctx.Accessor(), ctx) {
		return RTCode{Type: CodeNS}
	}
	body.add("return ", list)
	return body.done(CodeRB)
}

// mockTuple fills a list, not a literal, for a rest: scriptc refuses the spread (optional-rest-tuple-value).
// An optional slot with no value needs one too: TypeScript refuses the cast.
func mockTuple(rt *reflection.RunType, ctx *EmitContext) RTCode {
	members := tupleMembers(rt, ctx)
	values, calls := make([]RTCode, len(members)), make([]*codenode.Accessor, len(members))
	restIndex := tupleRestIndex(members)
	fillsList := restIndex >= 0
	var body, rest codeBuilder
	list := ctx.element("items", nil)
	for i, member := range members {
		calls[i] = mockContext(ctx, "slot")
		reads := i == restIndex
		if reads {
			if !mockItems(&rest, list, member.Child, mockItemCount(ctx, calls[i]), calls[i], ctx) {
				return RTCode{Type: CodeNS}
			}
		} else {
			values[i] = mockChild(member, calls[i], ctx)
			if values[i].Type == CodeNS {
				return values[i]
			}
			reads = codenode.ReadsLocal(values[i].Node, calls[i])
			fillsList = fillsList || member.Optional && mockHasNoValue(member.Child, ctx)
		}
		if reads {
			body.add("const ", calls[i], "=", ctx.UsePureFn(purefnids.MockSlotContext), "(", ctx.Accessor(), ","+strconv.Itoa(i)+");")
		}
	}
	tuple := ctx.valueType(rt)
	if !fillsList {
		body.add("return ", codenode.Cast(codenode.Code("[", commaCodes(values).Node, "]"), tuple, 0))
		return body.done(CodeRB)
	}
	beforeRest, afterRest := values, []RTCode(nil)
	if restIndex >= 0 {
		beforeRest, afterRest = values[:restIndex], values[restIndex+1:]
	}
	body.add("const ", list, codenode.Annotation(tuple.Items().Array(), false), "=[", commaCodes(beforeRest).Node, "];")
	body.code(rest.done(CodeS))
	for _, value := range afterRest {
		body.add(list, ".push(", value.Node, ");")
	}
	filled := list.Node()
	if rt.Readonly {
		// TypeScript refuses the direct cast from a list to a readonly tuple.
		filled = codenode.Cast(filled, codenode.GenericType("ReadonlyArray", tuple.Items()), 0)
	}
	body.add("return ", codenode.Cast(filled, tuple, 0))
	return body.done(CodeRB)
}

// mockTupleMember is a slot that holds one value; the tuple's arm writes a rest.
func mockTupleMember(rt *reflection.RunType, ctx *EmitContext) RTCode {
	if rt.Child == nil || isRestTupleMember(rt) {
		return RTCode{Type: CodeNS}
	}
	if !rt.Optional {
		return mockChild(rt.Child, ctx.Accessor(), ctx)
	}
	present := expr("undefined")
	if !mockHasNoValue(rt.Child, ctx) {
		present = mockChild(rt.Child, ctx.Accessor(), ctx)
	}
	if present.Type == CodeNS {
		return present
	}
	drawFloat := ctx.Accessor().Member("r", true).Member("float", true)
	return expr(drawFloat, "()>", mockOption(ctx, "optionalProbability"), "?undefined:", present.Node)
}

// mockOption reads one option as it is, unset included.
func mockOption(ctx *EmitContext, name string) *codenode.Node {
	return ctx.Accessor().Member("o", true).Member(name, true).Node()
}

func mockDefault(ctx *EmitContext, name string) *codenode.Node {
	return ctx.Accessor().Member("d", true).Member(name, true).Node()
}

func mockDraw(ctx *EmitContext, id string, args ...*codenode.Node) *codenode.Node {
	list := codenode.List{Separator: ","}
	list.Add(ctx.Accessor().Member("r", true))
	for _, arg := range args {
		list.Add(arg)
	}
	return codenode.Atom(ctx.UsePureFn(id), "(", list.Done(), ")")
}

func mockStringDraw(ctx *EmitContext) *codenode.Node {
	length := mockDraw(ctx, purefnids.MockInt, textNode("1"), mockOption(ctx, "maxRandomStringLength"))
	return mockDraw(ctx, purefnids.MockString,
		codenode.Code(mockOption(ctx, "stringLength"), "??", length),
		codenode.Code(mockOption(ctx, "stringCharSet"), "||", mockDefault(ctx, "stringCharSet")))
}

func mockBoundedDraw(ctx *EmitContext, id string) *codenode.Node {
	return mockDraw(ctx, id, mockOption(ctx, "minNumber"), mockOption(ctx, "maxNumber"))
}

func mockThrow(message string) RTCode {
	return RTCode{Node: textNode("throw new Error(" + quoteJS(message) + ")"), Type: CodeRB}
}

// mockEnum casts each value: TypeScript refuses a plain string where a string enum is asked for.
func mockEnum(rt *reflection.RunType, ctx *EmitContext) RTCode {
	if len(rt.Values) == 0 {
		return mockThrow("Cannot mock enum without values.")
	}
	enumType := ctx.valueType(rt)
	values := ctx.Hoist("enumValues", rt.ID, func() *codenode.Node {
		list := codenode.List{Separator: ","}
		for _, value := range rt.Values {
			literal, err := jsLiteralFromAny(value)
			if err != nil {
				panic(fmt.Sprintf("typefns: mock enum: %v", err))
			}
			list.Add(codenode.Cast(textNode(literal), enumType, 0))
		}
		return codenode.Code("[", list.Done(), "]")
	})
	last := textNode(strconv.Itoa(len(rt.Values) - 1))
	picked := codenode.Atom(values, "[", mockOption(ctx, "enumIndex"), "??", mockDraw(ctx, purefnids.MockInt, textNode("0"), last), "]")
	// A cast, not `!`: past the end scriptc then throws instead of ending the program.
	return RTCode{Node: codenode.Cast(picked, enumType, 0), Type: CodeE}
}

// mockLiteral casts the value: TypeScript refuses a plain string where a string enum member is asked for.
func mockLiteral(rt *reflection.RunType, ctx *EmitContext) RTCode {
	if hasFlag(rt.Flags, "symbol") {
		return RTCode{Type: CodeNS}
	}
	return RTCode{Node: codenode.Cast(textNode(literalText(rt)), ctx.valueType(rt), 0), Type: CodeE}
}

// mockTemplateLiteral joins texts and placeholders left to right, the walker's draw order.
func mockTemplateLiteral(rt *reflection.RunType, ctx *EmitContext) RTCode {
	texts, placeholders, ok := schemadoc.TemplateParts(rt)
	if !ok {
		texts = []string{""}
	}
	// It always starts with a text, so every `+` joins strings.
	joined := codenode.List{Separator: "+"}
	joined.Add(textNode(quoteJS(texts[0])))
	for i, placeholder := range placeholders {
		if value := mockPlaceholder(placeholder, ctx); value != nil {
			joined.Add(value)
		}
		if text := texts[i+1]; text != "" {
			joined.Add(textNode(quoteJS(text)))
		}
	}
	return RTCode{Node: codenode.Cast(joined.Done(), ctx.valueType(rt), codenode.GroupsChild), Type: CodeE}
}

// mockPlaceholder is one placeholder's value, nil for a kind that adds no text.
//
//mion:every-kind TestMock_PlaceholderKinds
func mockPlaceholder(span map[string]any, ctx *EmitContext) *codenode.Node {
	kind, _ := schemadoc.SpanKind(span["kind"])
	switch kind {
	case reflection.KindLiteral:
		if span["literal"] == nil {
			return nil
		}
		// A number stays a number in the code: JavaScript, not Go, turns it into text.
		literal, err := jsLiteralFromAny(span["literal"])
		if err != nil {
			panic(fmt.Sprintf("typefns: mock template literal: %v", err))
		}
		return textNode(literal)
	case reflection.KindNumber:
		return mockBoundedDraw(ctx, purefnids.MockNumber)
	case reflection.KindBigInt:
		return mockBoundedDraw(ctx, purefnids.MockBigint)
	case reflection.KindString, reflection.KindAny, reflection.KindUnknown:
		return mockStringDraw(ctx)
	case reflection.KindNever, reflection.KindVoid, reflection.KindObject, reflection.KindBoolean, reflection.KindSymbol,
		reflection.KindNull, reflection.KindUndefined, reflection.KindRegexp, reflection.KindTemplateLiteral,
		reflection.KindProperty, reflection.KindMethod, reflection.KindFunction, reflection.KindParameter,
		reflection.KindPromise, reflection.KindClass, reflection.KindTypeParameter, reflection.KindEnum,
		reflection.KindUnion, reflection.KindIntersection, reflection.KindArray, reflection.KindTuple,
		reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest, reflection.KindObjectLiteral,
		reflection.KindIndexSignature, reflection.KindPropertySignature, reflection.KindMethodSignature,
		reflection.KindInfer, reflection.KindCallSignature, reflection.KindRef:
		return nil
	}
	panic("unreachable")
}

// graphMisspells: the type graph writes `\a`, `\U000e0067` and non-finite numbers in a form JavaScript reads as another value.
// Such a type stays on the walker, which gives that value too, until the graph writes it right.
func graphMisspells(literal any) bool {
	switch value := literal.(type) {
	case float64:
		return math.IsInf(value, 0) || math.IsNaN(value)
	case string:
		return !utf8.ValidString(value) || strings.ContainsFunc(value, func(char rune) bool {
			return char == '\a' || char > 0xffff && !strconv.IsPrint(char)
		})
	case []any:
		return slices.ContainsFunc(value, graphMisspells)
	case map[string]any:
		for _, member := range value {
			if graphMisspells(member) {
				return true
			}
		}
	}
	return false
}
