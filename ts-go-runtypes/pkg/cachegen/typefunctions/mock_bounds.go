package typefunctions

import (
	"slices"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats/structural"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// mockAttempts is the walker's STRUCTURAL_MOCK_ATTEMPTS; a record's extra draws have the same limit.
const mockAttempts = 32

// mockBounds are the counts and rules of a structural format, the zero value for any other node.
type mockBounds struct {
	// format is the annotation's name, "" for none.
	format string
	// least and most are "" when not set.
	least, most string
	min, max    float64
	unique      bool
	// closed holds the `closed` params, nil when every key may stand.
	closed map[string]any
}

func mockBoundsOf(rt *reflection.RunType) mockBounds {
	annotation := rt.FormatAnnotation
	if annotation == nil {
		return mockBounds{}
	}
	bounds, least, most := mockBounds{format: annotation.Name}, "minItems", "maxItems"
	switch annotation.Name {
	case "formattedObject":
		least, most = "minProperties", "maxProperties"
		if _, isClosed := annotation.Params["closed"]; isClosed {
			bounds.closed = annotation.Params
		}
	case "formattedArray", "formattedSet", "formattedMap":
		bounds.unique = annotation.Params["uniqueItems"] == true
	default:
		return mockBounds{}
	}
	if min, ok := formats.ReadNumberParam(annotation.Params, least); ok {
		bounds.min, bounds.least = min, formats.FormatNumber(min)
	}
	if max, ok := formats.ReadNumberParam(annotation.Params, most); ok {
		bounds.max, bounds.most = max, formats.FormatNumber(max)
	}
	return bounds
}

func (bounds mockBounds) needsItems() bool { return bounds.least != "" && bounds.min > 0 }

func (bounds mockBounds) hasKeyRules() bool {
	return bounds.format == "formattedObject" && (bounds.least != "" || bounds.most != "" || bounds.closed != nil)
}

// haveCode: a count that no value meets, or a brand on a kind it is not for, stays on the walker.
func (bounds mockBounds) haveCode(rt *reflection.RunType) bool {
	if bounds.least != "" && bounds.most != "" && bounds.min > bounds.max {
		return false
	}
	switch bounds.format {
	case "formattedSet":
		return rt.SubKind == reflection.SubKindSet
	case "formattedMap":
		return rt.SubKind == reflection.SubKindMap
	}
	_, isForKind := formats.Lookup(rt.Kind, bounds.format)
	return isForKind && rt.SubKind == reflection.SubKindNone
}

// clamp keeps a drawn count inside the bounds.
func (bounds mockBounds) clamp(count *codenode.Node) *codenode.Node {
	if bounds.most != "" {
		count = codenode.Atom("Math.min("+bounds.most+",", count, ")")
	}
	if bounds.least != "" {
		count = codenode.Atom("Math.max("+bounds.least+",", count, ")")
	}
	return count
}

func (bounds mockBounds) allows(key *codenode.Node, ctx *EmitContext) *codenode.Node {
	return structural.AllowedKeyCall(ctx, bounds.closed, key)
}

// mockRefusedIndex throws for an index that must hold a value.
func mockRefusedIndex(index any, ctx *EmitContext) *codenode.Node {
	return mockSamplingThrow(ctx, codenode.Code("'Cannot mock a constrained child (closed or propertyNames refuses index '+", index,
		"+'). Supply its values with a mock hook that satisfies the constraint.'"))
}

func mockSamplingThrow(ctx *EmitContext, message *codenode.Node) *codenode.Node {
	return codenode.Code("throw ", ctx.UsePureFn(purefnids.MockSamplingError), "(", message, ")")
}

// mockBounded keeps the first draw, or registered function's value, that meets the bounds.
func mockBounded(rt *reflection.RunType, draw RTCode, bounds mockBounds, ctx *EmitContext) RTCode {
	outer, call, attempt := ctx.Accessor(), mockContext(ctx, "call"), ctx.NextLocalVar("attempt")
	given, value := ctx.element("given", nil), ctx.element("value", nil)
	drawn := draw.Node
	if codenode.ReadsLocal(drawn, outer) {
		drawn = ctx.walker.createFnInContext("", draw, []codenode.Param{{Local: outer}}, []*codenode.Accessor{call})
	} else if draw.Type != CodeE {
		drawn = ctx.walker.createFnInContext("", draw, nil, nil)
	}
	var body codeBuilder
	body.add("for(let "+attempt+"=0;"+attempt+"<"+strconv.Itoa(mockAttempts)+";"+attempt+"++){const ", call, "=",
		ctx.UsePureFn(purefnids.MockAttemptContext), "(", outer, ","+attempt+"),", given, "=", mockAsked(rt, call, ctx), ",",
		value, "=", given, "===undefined?", drawn, ":", given, ";")
	body.add("if(", mockMeets(rt, bounds, value, given, ctx), ")return ")
	if !isNoopForFormatTransform(rt, ctx) {
		// Drawn parts are rewritten already, and a second rewrite can change them again.
		value := codenode.Atom(outer.Member("f", true).Member("rewrite", true), codenode.TypeArguments(ctx.valueType(rt)), "(", value, ",", quoteJS(rt.ID), ")")
		body.add(given, "!==undefined?", value, ":")
	}
	body.add(value, "}")
	body.add(mockSamplingThrow(ctx, textNode(quoteJS("Cannot mock a structural format: "+strconv.Itoa(mockAttempts)+" candidates all failed the "+
		bounds.format+" constraints. Supply its values with a mock hook that satisfies them."))))
	return body.done(CodeRB)
}

// mockMeets is the walker's own test (structuralFormatAccepts), not the validator's: that one reads typed values.
func mockMeets(rt *reflection.RunType, bounds mockBounds, value, given *codenode.Accessor, ctx *EmitContext) *codenode.Node {
	if bounds.format == "formattedObject" {
		return mockMeetsKeyRules(rt, bounds, value, ctx)
	}
	length := value.Member("length", true)
	tests := codenode.List{Separator: "&&"}
	switch rt.SubKind {
	case reflection.SubKindSet:
		length = value.Member("size", true)
		tests.Add(value, " instanceof Set")
	case reflection.SubKindMap:
		length = value.Member("size", true)
		tests.Add(value, " instanceof Map")
	default:
		tests.Add("Array.isArray(", value, ")")
	}
	if bounds.least != "" {
		tests.Add(length, ">="+bounds.least)
	}
	if bounds.most != "" {
		tests.Add(length, "<="+bounds.most)
	}
	if !bounds.unique {
		return tests.Done()
	}
	param, item, isNew := codenode.Argument("v"), ctx.element("item", nil), ctx.element("isNew", nil)
	isUnique := formats.HoistCall(ctx, "isUnique", rt.ID, codenode.Param{Local: param, Type: ctx.walker.ts().only(ctx.valueType(rt))}, value, func() *codenode.Node {
		return codenode.Code("const ", isNew, "=", ctx.UsePureFn(purefnids.MockIsNew), "();for(const ", item, " of ", param, ")if(!", isNew, "(", item, "))return false;return true")
	})
	if rt.Kind == reflection.KindTuple {
		tests.Add(isUnique)
	} else {
		// A drawn list, Set or Map has no repeats.
		tests.Add("(", given, "===undefined||", isUnique, ")")
	}
	return tests.Done()
}

func mockMeetsKeyRules(rt *reflection.RunType, bounds mockBounds, value *codenode.Accessor, ctx *EmitContext) *codenode.Node {
	isObject := codenode.Code("typeof ", value, "==='object'&&", value, "!==null")
	if !bounds.hasKeyRules() {
		return isObject
	}
	param, keys, key := codenode.Argument("v"), ctx.element("keys", nil), ctx.element("key", nil)
	fits := formats.HoistCall(ctx, "keysFit", rt.ID, codenode.Param{Local: param, Type: ctx.walker.ts().only(ctx.valueType(rt))}, value, func() *codenode.Node {
		tests := codenode.List{Separator: "&&"}
		if bounds.least != "" {
			tests.Add(keys, ".length>="+bounds.least)
		}
		if bounds.most != "" {
			tests.Add(keys, ".length<="+bounds.most)
		}
		if bounds.closed != nil {
			tests.Add(keys, ".every((", key, codenode.Annotation(ctx.walker.ts().only(typeString), false), ")=>", bounds.allows(key.Node(), ctx), ")")
		}
		return codenode.Code("const ", keys, "=Object.keys(", param, ");return ", tests.Done())
	})
	return codenode.Code(isObject, "&&", fits)
}

// mockBoundedItems fills list up to length: a repeat is drawn again, and a refused index ends the list.
func mockBoundedItems(list *codenode.Accessor, bounds mockBounds, ctx *EmitContext) mockLoop {
	return func(index *codenode.Accessor, length, value *codenode.Node) RTCode {
		var loop codeBuilder
		if bounds.unique {
			drawn, isNew := ctx.element("value", nil), ctx.element("isNew", nil)
			loop.add("const ", isNew, "=", ctx.UsePureFn(purefnids.MockIsNew), "();")
			loop.add("for(let ", index, "=0;", list, ".length<", length, "&&", index, "<", length, "*32;", index, "++){const ", drawn, "=", value,
				";if(", isNew, "(", drawn, "))", list, ".push(", drawn, ")}")
			if bounds.needsItems() {
				loop.add("if(", list, ".length<"+bounds.least+")", mockSamplingThrow(ctx, textNode(quoteJS("Cannot mock a uniqueItems array: the element type cannot produce "+
					bounds.least+" distinct values. Supply enough distinct values with a mock hook."))), ";")
			}
			return loop.done(CodeS)
		}
		if bounds.closed != nil {
			loop.add("if(!", bounds.allows(codenode.Atom("String(", index, ")"), ctx), "){")
			if bounds.needsItems() {
				loop.add("if(", index, "<"+bounds.least+")", mockRefusedIndex(index, ctx), ";")
			}
			loop.add("break}")
		}
		loop.add(list, ".push(", value, ")")
		return countLoop(index, length, loop.done(CodeS))
	}
}

// shapesTuple: the tuple drops items after its draw. A minimum alone only draws the tuple again.
func (bounds mockBounds) shapesTuple() bool {
	return bounds.unique || bounds.most != "" || bounds.closed != nil
}

// boundedTuple holds a drawn tuple in parts, as only a rest item, or an optional slot at the end, may be dropped.
type boundedTuple struct {
	// slots are the ones before the rest, last the ones after it; rest and last are nil when there are none.
	slots, rest, last *codenode.Accessor
	// required and count are the numbers of required and of all slots, lastCount the length of last.
	required, count, lastCount int
}

// shape does what dropTupleRepeats, cutTupleToMax and the walker's closed test do, in that order.
func (tuple *boundedTuple) shape(body *codeBuilder, items *codenode.TSType, bounds mockBounds, ctx *EmitContext) *codenode.Node {
	drops := tuple.required < tuple.count
	slots, rest, last := tuple.slots, tuple.rest, tuple.last
	if bounds.unique {
		isNew, item := ctx.element("isNew", nil), ctx.element("item", nil)
		body.add("const ", isNew, "=", ctx.UsePureFn(purefnids.MockIsNew), "();")
		kept := ctx.NextLocalVar("kept")
		if drops {
			index := ctx.counter("i")
			body.add("let "+kept+"="+strconv.Itoa(tuple.required)+";for(let ", index, "=0;", index, "<", slots, ".length;", index, "++)if(",
				isNew, "(", slots.Index(index), ")&&", index, ">="+strconv.Itoa(tuple.required)+")"+kept+"=", index, "+1;")
		} else {
			body.add("for(const ", item, " of ", slots, ")", isNew, "(", item, ");")
		}
		if last != nil {
			body.add("for(const ", item, " of ", last, ")", isNew, "(", item, ");")
		}
		if rest != nil {
			body.add(rest, "=", rest, ".filter((", item, codenode.Annotation(items, false), ")=>", isNew, "(", item, "));")
		}
		if drops {
			if rest != nil {
				body.add("if(", rest, ".length<1)")
			}
			body.add(slots, "=", slots, ".slice(0,"+kept+");")
		}
	}
	if bounds.most != "" {
		if rest != nil {
			body.add(rest, "=", rest, ".slice(0,Math.max(0,"+bounds.most+"-", slots, ".length-"+strconv.Itoa(tuple.lastCount)+"));")
		}
		if drops {
			// With a rest item left the slots are already short enough.
			body.add(slots, "=", slots, ".slice(0,", formats.FormatNumber(max(bounds.max, float64(tuple.required))), ");")
		}
	}
	if bounds.closed != nil {
		return tuple.close(body, items, bounds, ctx)
	}
	joined := codenode.List{Separator: ","}
	for _, part := range []*codenode.Accessor{rest, last} {
		if part != nil {
			joined.Add(part)
		}
	}
	if more := joined.Done(); more != nil {
		return codenode.Atom(slots, ".concat(", more, ")")
	}
	return slots.Node()
}

// close drops what stands at a refused index, all after an optional slot included.
func (tuple *boundedTuple) close(body *codeBuilder, items *codenode.TSType, bounds mockBounds, ctx *EmitContext) *codenode.Node {
	shaped, item := ctx.element("shaped", nil), ctx.element("item", nil)
	refused := codenode.Code("if(!", bounds.allows(codenode.Atom("String(", shaped, ".length)"), ctx), ")")
	throws := mockRefusedIndex(shaped.Member("length", true), ctx)
	push := codenode.Code(shaped, ".push(", item, ")}")
	body.add("const ", shaped, codenode.Annotation(items.Array(), false), "=[];for(const ", item, " of ", tuple.slots, "){", refused)
	switch {
	case tuple.required == tuple.count:
		body.add(throws, ";")
	case tuple.required > 0:
		body.add("{if(", shaped, ".length<"+strconv.Itoa(tuple.required)+")", throws, ";break}")
	default:
		body.add("break;")
	}
	body.add(push)
	if tuple.rest != nil {
		body.add("if(", shaped, ".length===", tuple.slots, ".length)for(const ", item, " of ", tuple.rest, "){", refused, "break;", push)
	}
	if tuple.last != nil {
		body.add("for(const ", item, " of ", tuple.last, "){", refused, throws, ";", push)
	}
	return shaped.Node()
}

// mockBoundedObject writes the index keys to a record of their own, so each key is dropped where its type allows it.
func mockBoundedObject(rt *reflection.RunType, literal *codenode.Node, object objectMock, bounds mockBounds, ctx *EmitContext) RTCode {
	signatures := object.signatures
	if ctx.walker.Typed && mockHasHiddenKey(rt, ctx) {
		return RTCode{Type: CodeNS}
	}
	types := ctx.walker.ts()
	var body codeBuilder
	if bounds.needsItems() && mockOnLoop(rt, ctx) && slices.ContainsFunc(signatures, func(signature *reflection.RunType) bool {
		return ctx.ResolveRef(signature.Index).Kind != reflection.KindTemplateLiteral
	}) {
		body.add(ctx.UsePureFn(purefnids.MockRecordFits), "(", ctx.Accessor().Member("o", true), ",", mockVisits(ctx), ",",
			strconv.Itoa(mockDeclaredNames(rt, ctx)), ","+bounds.least+");")
	}
	var record, indexed *codenode.Accessor
	parts := codenode.List{Separator: ",..."}
	counts := codenode.List{Separator: "+"}
	if len(signatures) < len(rt.Children) {
		record = ctx.element("record", nil)
		body.add("const ", record, codenode.Annotation(types.only(codenode.GenericNameType(codenode.MockMutable, dataShapeType(rt, ctx))), false), "=", literal, ";")
		for _, drawn := range object.drawn {
			body.add(drawn, ";")
		}
		parts.Add(record)
		counts.Add("Object.keys(", record, ").length")
	}
	if len(signatures) > 0 {
		indexed = ctx.element("indexed", nil)
		body.add("const ", indexed, codenode.Annotation(types.only(mockIndexedType(signatures, ctx)), false), "={};")
		parts.Add(indexed)
		counts.Add("Object.keys(", indexed, ").length")
	}
	count, optional := counts.Done(), mockOptionalKeys(rt, ctx)
	if bounds.closed != nil {
		for _, member := range optional {
			if !slices.Contains(structural.ClosedKeys(bounds.closed), member.Name) {
				body.add("if(!", bounds.allows(textNode(quoteJS(member.Name)), ctx), ")delete ", record.Member(member.Name, member.IsSafeName), ";")
			}
		}
	}
	if indexed != nil && !mockIndexedKeys(&body, rt, indexed, signatures, count, bounds, ctx) {
		return RTCode{Type: CodeNS}
	}
	if bounds.most != "" {
		left, key := ctx.NextLocalVar("left"), ctx.element("key", nil)
		isOver := left + ">" + bounds.most
		body.add("let "+left+"=", count, ";")
		// Absent optional keys go first: one holding `undefined` still counts as a key.
		for _, member := range optional {
			held := record.Member(member.Name, member.IsSafeName)
			isKey := codenode.Code("")
			if bounds.closed != nil || leavesNoKey(member) {
				isKey = codenode.Code("&&Object.keys(", record, ").includes("+quoteJS(member.Name)+")")
			}
			body.add("if("+isOver+"&&", held, "===undefined", isKey, "){delete ", held, ";"+left+"--}")
		}
		if indexed != nil {
			body.add("for(const ", key, " of Object.keys(", indexed, "))if("+isOver+"){delete ", indexed.Index(key), ";"+left+"--}")
		}
		for _, member := range optional {
			held := record.Member(member.Name, member.IsSafeName)
			body.add("if("+isOver+"&&", held, "!==undefined){delete ", held, ";"+left+"--}")
		}
	}
	result := record
	switch {
	case record != nil && indexed != nil:
		body.add("return ", codenode.Cast(codenode.Code("{...", parts.Done(), "}"), dataShapeType(rt, ctx), 0))
		return body.done(CodeRB)
	case record == nil:
		result = indexed
	}
	body.add("return ", codenode.Cast(codenode.Code(result), dataShapeType(rt, ctx), 0))
	return body.done(CodeRB)
}

// raisedCap draws up to least keys, or more, when its test holds.
type raisedCap struct{ when, least string }

// mockIndexedKeys draws the index keys, then the last signature's again while keys are missing. False: a signature has no code.
func mockIndexedKeys(body *codeBuilder, rt *reflection.RunType, indexed *codenode.Accessor, signatures []*reflection.RunType, count *codenode.Node, bounds mockBounds, ctx *EmitContext) bool {
	names, last := collectSiblingNamedKeys(rt, ctx), len(signatures)-1
	for _, signature := range signatures[:last] {
		if !mockIndexSignature(body, indexed, signature, names, nil, ctx) {
			return false
		}
	}
	drop := codenode.Code("")
	if bounds.closed != nil {
		key := ctx.element("key", nil)
		drop = codenode.Code("for(const ", key, " of Object.keys(", indexed, "))if(!", bounds.allows(key.Node(), ctx), ")delete ", indexed.Index(key), ";")
	}
	if !bounds.needsItems() {
		drawn := mockIndexSignature(body, indexed, signatures[last], names, nil, ctx)
		body.add(";", drop)
		return drawn
	}
	round := ctx.NextLocalVar("round")
	// A record inside itself keeps the shrunk size, or each level would multiply the keys of the one above.
	raised := round + ">0"
	if mockOnLoop(rt, ctx) {
		first := ctx.NextLocalVar("isFirst")
		body.add("const "+first+"=", mockVisits(ctx), "<2;")
		raised += "&&" + first
	}
	body.add("for(let "+round+"=0;"+round+"<1||", count, "<"+bounds.least+"&&"+round+"<="+strconv.Itoa(mockAttempts)+";"+round+"++){")
	drawn := mockIndexSignature(body, indexed, signatures[last], names, &raisedCap{when: raised, least: bounds.least}, ctx)
	body.add(";", drop, "}")
	return drawn
}

// mockBoundedAnyKeys mocks `object` and `{}`, which take any key: `fresh` is the object they start from.
func mockBoundedAnyKeys(rt *reflection.RunType, fresh *codenode.Node, bounds mockBounds, ctx *EmitContext) RTCode {
	var body codeBuilder
	record, key, index := ctx.element("record", nil), ctx.element("key", nil), ctx.counter("i")
	recordType := codenode.GenericType("Record", typeString, typeUnknown)
	body.add("const ", record, codenode.Annotation(ctx.walker.ts().only(recordType), false), "=", fresh, ";")
	count := codenode.Code("Object.keys(", record, ").length")
	dropRefused := func() {
		if bounds.closed != nil {
			body.add("for(const ", key, " of Object.keys(", record, "))if(!", bounds.allows(key.Node(), ctx), ")delete ", record.Index(key), ";")
		}
	}
	dropRefused()
	if bounds.most != "" {
		body.add("for(const ", key, " of Object.keys(", record, "))if(", count, ">"+bounds.most+")delete ", record.Index(key), ";")
	}
	if bounds.needsItems() {
		body.add("for(let ", index, "=0;", count, "<"+bounds.least+"&&", index, "<"+bounds.least+";", index, "++)", record, "['key'+", index, "]=", index, ";")
		dropRefused()
	}
	body.add("return ", codenode.Cast(record.Node(), ctx.valueType(rt), 0))
	return body.done(CodeRB)
}

// mockVisits is how often the mock is inside the node whose context the accessor holds.
func mockVisits(ctx *EmitContext) *codenode.Node {
	return codenode.Group(ctx.Accessor().Member("visit", true), "?.level??1")
}

// mockDeclaredNames counts the names the walker reads as declared, methods and symbols included.
func mockDeclaredNames(rt *reflection.RunType, ctx *EmitContext) int {
	names := map[string]bool{}
	for _, ref := range rt.Children {
		if member := ctx.ResolveRef(ref); !member.IsStatic && member.Kind != reflection.KindIndexSignature && member.Kind != reflection.KindCallSignature {
			names[member.Name] = true
		}
	}
	return len(names)
}

// mockHasHiddenKey: a key that a native program drops, so its count or the value would differ there.
func mockHasHiddenKey(rt *reflection.RunType, ctx *EmitContext) bool {
	return slices.ContainsFunc(rt.Children, func(ref *reflection.RunType) bool {
		member := ctx.ResolveRef(ref)
		if member.IsStatic || member.Kind == reflection.KindIndexSignature || mockHasNoKey(member.Name) {
			return false
		}
		return isMethodMember(member.Kind) || reflection.ValueNonData(ctx.ResolveRef(member.Child), ctx.ResolveRef) != reflection.Data
	})
}

// mockOptionalKeys are the members a rule may drop, in the order JavaScript lists their keys.
func mockOptionalKeys(rt *reflection.RunType, ctx *EmitContext) []*reflection.RunType {
	var members []*reflection.RunType
	for _, ref := range rt.Children {
		if member := ctx.ResolveRef(ref); member.Optional && !member.IsStatic && !mockHasNoKey(member.Name) {
			members = append(members, member)
		}
	}
	slices.SortStableFunc(members, func(left, right *reflection.RunType) int {
		leftIsCount, rightIsCount := isLoopCount(left.Name), isLoopCount(right.Name)
		switch {
		case leftIsCount && rightIsCount && len(left.Name) != len(right.Name):
			return len(left.Name) - len(right.Name)
		case leftIsCount && rightIsCount:
			return strings.Compare(left.Name, right.Name)
		case leftIsCount:
			return -1
		case rightIsCount:
			return 1
		}
		return 0
	})
	return members
}
