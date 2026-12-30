package typefunctions

import (
	"cmp"
	"math"
	"slices"
	"strconv"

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
	rules  mockRules
}

func mockBoundsOf(rt *reflection.RunType) mockBounds {
	annotation, unbounded := rt.FormatAnnotation, mockBounds{rules: mockRulesOf(rt)}
	if annotation == nil {
		return unbounded
	}
	bounds, least, most := unbounded, "minItems", "maxItems"
	bounds.format = annotation.Name
	switch annotation.Name {
	case "formattedObject":
		least, most = "minProperties", "maxProperties"
		if _, isClosed := annotation.Params["closed"]; isClosed {
			bounds.closed = annotation.Params
		}
	case "formattedArray", "formattedSet", "formattedMap":
		bounds.unique = annotation.Params["uniqueItems"] == true
	default:
		return unbounded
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
	return bounds.limitsKeys() || len(bounds.rules.patterns) > 0 || len(bounds.rules.names) > 0
}

// limitsKeys: the format counts or lists the keys, which its accept test asks for.
func (bounds mockBounds) limitsKeys() bool {
	return bounds.format == "formattedObject" && (bounds.least != "" || bounds.most != "" || bounds.closed != nil)
}

// haveCode: a count that no value meets, or a brand on a kind it is not for, stays on the walker.
func (bounds mockBounds) haveCode(rt *reflection.RunType) bool {
	return !bounds.contradict() && bounds.fitsKind(rt)
}

func (bounds mockBounds) contradict() bool {
	return bounds.least != "" && bounds.most != "" && bounds.min > bounds.max
}

func (bounds mockBounds) fitsKind(rt *reflection.RunType) bool {
	switch bounds.format {
	case "formattedSet":
		return rt.SubKind == reflection.SubKindSet
	case "formattedMap":
		return rt.SubKind == reflection.SubKindMap
	}
	_, isForKind := formats.Lookup(rt.Kind, bounds.format)
	return isForKind && rt.SubKind == reflection.SubKindNone
}

func (bounds mockBounds) clamp(count *codenode.Node) *codenode.Node {
	if bounds.most != "" {
		count = codenode.Atom("Math.min("+bounds.most+",", count, ")")
	}
	if bounds.least != "" {
		count = codenode.Atom("Math.max("+bounds.least+",", count, ")")
	}
	return count
}

func (bounds mockBounds) refusesKeys() bool {
	return bounds.closed != nil || len(bounds.rules.names) > 0
}

func (bounds mockBounds) allows(key *codenode.Node, ctx *EmitContext) *codenode.Node {
	names := bounds.rules.nameFits(key, ctx)
	switch {
	case bounds.closed == nil:
		return names
	case names.Value() == codenode.ValueTrue:
		return bounds.isListed(key, ctx)
	}
	return codenode.Group(bounds.isListed(key, ctx), "&&", names)
}

func (bounds mockBounds) isListed(key *codenode.Node, ctx *EmitContext) *codenode.Node {
	return structural.AllowedKeyCall(ctx, bounds.closed, key)
}

// mockRefusedIndex throws for an index that must hold a value.
func mockRefusedIndex(index any, ctx *EmitContext) *codenode.Node {
	return mockSamplingThrow(ctx, codenode.Code("'"+mockConstrained+mockKeyRefused+"index '+", index, "+').'"))
}

func mockSamplingThrow(ctx *EmitContext, message *codenode.Node) *codenode.Node {
	return codenode.Code("throw ", ctx.UsePureFn(purefnids.MockSamplingError), "(", message, ")")
}

// mockBounded keeps the first draw, or registered function's value, that meets the bounds.
func mockBounded(rt *reflection.RunType, draw RTCode, bounds mockBounds, ctx *EmitContext) RTCode {
	outer, call, attempt := ctx.Accessor(), mockContext(ctx, "call"), ctx.NextLocalVar("attempt")
	given, value := ctx.element("given", nil), ctx.element("value", nil)
	drawn := draw.Node
	outside := []*codenode.Accessor{outer}
	if part := ctx.mockPart(); part.isSet() {
		outside = part.at.AppendLocals(outside)
	}
	if read := codenode.LocalsRead(drawn, outside); len(read) > 0 || draw.Type != CodeE {
		params, args := make([]codenode.Param, len(read)), slices.Clone(read)
		for i, local := range read {
			params[i].Local = local
			if local == outer {
				args[i] = call
			}
		}
		drawn = ctx.walker.createFnInContext("", draw, params, args)
	}
	var body codeBuilder
	body.add("for(let "+attempt+"=0;"+attempt+"<"+strconv.Itoa(mockAttempts)+";"+attempt+"++){const ", call, "=",
		ctx.UsePureFn(purefnids.MockAttemptContext), "(", outer, ","+attempt+"),", given, "=", mockAsked(rt, call, ctx), ",",
		value, "=", given, "===undefined?", drawn, ":", given, ";")
	body.add("if(", mockMeets(rt, bounds, value, given, ctx), ")return ")
	rewritten := mockRewritten(rt, value.Node(), ctx)
	if !isNoopForFormatTransform(rt, ctx) && !TransformsByOverride(rt, ctx.ResolveRef) {
		// Drawn parts are rewritten already, and a second rewrite can change them again.
		rewritten = codenode.Code(given, "!==undefined?", rewritten, ":", value)
	}
	body.add(rewritten, "}")
	body.add(mockBoundsFailed(bounds, ctx))
	return body.done(CodeRB)
}

// mockMeets is the walker's own test (structuralFormatAccepts), not the validator's: that one reads typed values.
// given is nil for an answer of `values`.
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
	structural.AddLengthConditions(&tests, rt.FormatAnnotation.Params, length)
	if !bounds.unique {
		return tests.Done()
	}
	param, item, isNew := codenode.Argument("v"), ctx.element("item", nil), ctx.element("isNew", nil)
	isUnique := formats.HoistCall(ctx, "isUnique", rt.ID, codenode.Param{Local: param, Type: ctx.walker.ts().only(ctx.valueType(rt))}, value, func() *codenode.Node {
		return codenode.Code("const ", isNew, "=", ctx.UsePureFn(purefnids.MockIsNew), "();for(const ", item, " of ", param, ")if(!", isNew, "(", item, "))return false;return true")
	})
	if given == nil || rt.Kind == reflection.KindTuple {
		tests.Add(isUnique)
	} else {
		// A drawn list, Set or Map has no repeats.
		tests.Add("(", given, "===undefined||", isUnique, ")")
	}
	return tests.Done()
}

func mockMeetsKeyRules(rt *reflection.RunType, bounds mockBounds, value *codenode.Accessor, ctx *EmitContext) *codenode.Node {
	isObject := codenode.Code("typeof ", value, "==='object'&&", value, "!==null")
	if !bounds.limitsKeys() {
		return isObject
	}
	param, keys, key := codenode.Argument("v"), ctx.element("keys", nil), ctx.element("key", nil)
	paramType := ctx.valueType(rt)
	// object-keys-of-a-fixed-tuple
	if rt.Kind == reflection.KindTuple && ctx.Profile().ReadsTupleKeysAsObject() {
		paramType = codenode.WordType("object")
	}
	fits := formats.HoistCall(ctx, "keysFit", rt.ID, codenode.Param{Local: param, Type: ctx.walker.ts().only(paramType)}, value, func() *codenode.Node {
		tests := codenode.List{Separator: "&&"}
		if bounds.least != "" {
			tests.Add(keys, ".length>="+bounds.least)
		}
		if bounds.most != "" {
			tests.Add(keys, ".length<="+bounds.most)
		}
		if bounds.closed != nil {
			tests.Add(keys, ".every((", key, codenode.Annotation(ctx.walker.ts().only(typeString), false), ")=>", bounds.isListed(key.Node(), ctx), ")")
		}
		return codenode.Code("const ", keys, "=Object.keys(", param, ");return ", tests.Done())
	})
	return codenode.Code(isObject, "&&", fits)
}

// mockBoundedItems fills list up to length: a repeat is drawn again, and a refused index ends the list.
// step is nil for the plain draw the caller hands over.
func mockBoundedItems(list *codenode.Accessor, bounds mockBounds, step mockItemStep, ctx *EmitContext) mockLoop {
	return func(index *codenode.Accessor, length, value *codenode.Node) RTCode {
		var loop codeBuilder
		if step == nil {
			step = bounds.itemStep(value, nil, nil, ctx)
		}
		next := func(body *codeBuilder, index *codenode.Node) *codenode.Node {
			if bounds.refusesKeys() {
				bounds.endItems(body, codenode.Not(bounds.allows(codenode.Atom("String(", index, ")"), ctx)), index, mockRefusedIndex, ctx)
			}
			return step(body, index)
		}
		if bounds.unique {
			drawn, isNew := ctx.element("value", nil), ctx.element("isNew", nil)
			loop.add("const ", isNew, "=", ctx.UsePureFn(purefnids.MockIsNew), "();")
			loop.add("for(let ", index, "=0;", list, ".length<", length, "&&", index, "<", length, "*32;", index, "++){")
			item := next(&loop, list.Member("length", true).Node())
			loop.add("const ", drawn, "=", item, ";if(", isNew, "(", drawn, "))", list, ".push(", drawn, ")}")
			mockReached(&loop, list, ctx)
			if bounds.needsItems() {
				loop.add("if(", list, ".length<"+bounds.least+")", mockSamplingThrow(ctx, textNode(quoteJS("Cannot mock a uniqueItems array: the element type cannot produce "+
					bounds.least+" distinct values. Supply enough distinct values with the `values` option."))), ";")
			}
			return loop.done(CodeS)
		}
		loop.add(list, ".push(", next(&loop, index.Node()), ")")
		return countLoop(index, length, loop.done(CodeS))
	}
}

// shapesTuple: the tuple drops items after its draw. A minimum alone only draws the tuple again.
func (bounds mockBounds) shapesTuple() bool {
	return bounds.unique || bounds.most != "" || bounds.refusesKeys() || len(bounds.rules.patterns) > 0 || len(bounds.rules.contains) > 0
}

// boundedTuple holds a drawn tuple in parts, as only a rest item, or an optional slot at the end, may be dropped.
type boundedTuple struct {
	// slots are the ones before the rest, last the ones after it; rest and last are nil when there are none.
	slots, rest, last *codenode.Accessor
	// required and count are the numbers of required and of all slots, lastCount the length of last.
	required, count, lastCount int
	// held is how many slots must stay: the required ones, and all up to the last that `values` fill.
	held string
	// refit draws a slot again for the patterns of its index, nil without patterns.
	refit *codenode.Node
}

func (tuple *boundedTuple) holdNamed(body *codeBuilder, named []mockNamed, ctx *EmitContext) {
	var tests codeBuilder
	held := ctx.NextLocalVar("held")
	for i := tuple.required; i < tuple.count; i++ {
		if named[i].isSet() {
			tests.add("if(", named[i].isNamed(), "&&", tuple.slots.At(i), "!==undefined)"+held+"="+strconv.Itoa(i+1)+";")
		}
	}
	if code := tests.done(CodeS); !code.IsEmpty() {
		body.add("let "+held+"="+tuple.held+";", code.Node)
		tuple.held = held
	}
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
			body.add("let "+kept+"="+tuple.held+";for(let ", index, "=0;", index, "<", slots, ".length;", index, "++)if(",
				isNew, "(", slots.Index(index), ")&&", index, ">="+tuple.held+")"+kept+"=", index, "+1;")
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
			most := formats.FormatNumber(max(bounds.max, float64(tuple.required)))
			if tuple.held != strconv.Itoa(tuple.required) {
				most = "Math.max(" + most + "," + tuple.held + ")"
			}
			body.add(slots, "=", slots, ".slice(0,"+most+");")
		}
	}
	if bounds.refusesKeys() || tuple.refit != nil {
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

// close drops what stands at a refused index, all after an optional slot included, and redraws for the patterns.
func (tuple *boundedTuple) close(body *codeBuilder, items *codenode.TSType, bounds mockBounds, ctx *EmitContext) *codenode.Node {
	shaped, item, found := ctx.element("shaped", nil), ctx.element("item", nil), ctx.element("found", nil)
	size := shaped.Member("length", true)
	key := codenode.Atom("String(", size, ")")
	given := codenode.Code("")
	if part := ctx.mockPart(); part.isSet() {
		given = codenode.Code(",", part.at, ",", item)
	}
	// ends is what a slot does when no value may stand there.
	place := func(slot any, ends func(throws mockIndexThrow) *codenode.Node) {
		if bounds.refusesKeys() {
			body.add("if(!", bounds.allows(key, ctx), ")", ends(mockRefusedIndex))
		}
		if tuple.refit != nil {
			body.add("if(", bounds.rules.matches(key, ctx), "){const ", found, "=", tuple.refit, "(", slot, ",", key, ",", ctx.Accessor(), given, ");if(", found, "===undefined)",
				ends(mockUnfitIndex), shaped, ".push(", found, ".value)}else ")
		}
		body.add(shaped, ".push(", item, ")}")
	}
	throws := func(throws mockIndexThrow) *codenode.Node {
		return codenode.Code(throws(size, ctx), ";")
	}
	stops := func(mockIndexThrow) *codenode.Node { return codenode.Code("break;") }
	body.add("const ", shaped, codenode.Annotation(items.Array(), false), "=[];for(const ", item, " of ", tuple.slots, "){")
	switch {
	case tuple.required == tuple.count:
		place(size, throws)
	case tuple.held != "0":
		place(size, func(throws mockIndexThrow) *codenode.Node {
			return codenode.Code("{if(", size, "<"+tuple.held+")", throws(size, ctx), ";break}")
		})
	default:
		place(size, stops)
	}
	if tuple.rest != nil {
		body.add("if(", shaped, ".length===", tuple.slots, ".length)for(const ", item, " of ", tuple.rest, "){")
		place(strconv.Itoa(tuple.count), stops)
	}
	if tuple.last != nil {
		at := ""
		if tuple.refit != nil {
			at = ctx.NextLocalVar("at")
			body.add("let " + at + "=" + strconv.Itoa(tuple.count) + ";")
		}
		body.add("for(const ", item, " of ", tuple.last, "){")
		if tuple.refit != nil {
			body.add(at + "++;")
		}
		place(at, throws)
	}
	return shaped.Node()
}

// mockBoundedObject writes the index keys to a record of their own, so each key is dropped where its type allows it.
func mockBoundedObject(rt *reflection.RunType, literal *codenode.Node, object objectMock, bounds mockBounds, ctx *EmitContext) RTCode {
	signatures := object.signatures
	types := ctx.walker.ts()
	var body codeBuilder
	if bounds.needsItems() && mockOnLoop(rt, ctx) && slices.ContainsFunc(signatures, func(signature *reflection.RunType) bool {
		return ctx.ResolveRef(signature.Index).Kind != reflection.KindTemplateLiteral
	}) {
		body.add(ctx.UsePureFn(purefnids.MockRecordFits), "(", ctx.Accessor().Member("o", true), ",", mockVisits(ctx), ",",
			strconv.Itoa(len(collectSiblingNamedKeys(rt, ctx))), ","+bounds.least+");")
	}
	var record, indexed *codenode.Accessor
	counts := codenode.List{Separator: "+"}
	if len(signatures) < len(rt.Children) {
		record = ctx.element("record", nil)
		body.add("const ", record, codenode.Annotation(types.only(codenode.GenericNameType(codenode.MockMutable, dataShapeType(rt, ctx))), false), "=", literal, ";")
		for _, drawn := range object.drawn {
			body.add(drawn, ";")
		}
		counts.Add("Object.keys(", record, ").length")
	}
	if len(signatures) > 0 || len(bounds.rules.patterns) > 0 {
		indexed = ctx.element("indexed", nil)
		body.add("const ", indexed, codenode.Annotation(types.only(bounds.rules.openType(signatures, ctx)), false), "={};")
		counts.Add("Object.keys(", indexed, ").length")
	}
	count, optional := counts.Done(), mockOptionalKeys(rt, ctx)
	var drops codeBuilder
	if bounds.closed != nil {
		closedKeys, _ := structural.ReadClosedKeys(bounds.closed)
		for _, member := range optional {
			if !slices.Contains(closedKeys, member.Name) {
				drops.add("if(!", bounds.isListed(textNode(quoteJS(member.Name)), ctx), ")",
					mockDropNamed(mockHeldMember(record, member, ctx), object.named[member.Name], mockRefusedProperty(member.Name), ctx))
			}
		}
	}
	if len(signatures) == 0 {
		body.code(drops.done(CodeS))
	} else if !mockIndexedKeys(&body, rt, indexed, signatures, count, drops.done(CodeS).Node, bounds, ctx) {
		return RTCode{Type: CodeNS}
	}
	if bounds.most != "" {
		left, key := ctx.NextLocalVar("left"), ctx.element("key", nil)
		isOver := left + ">" + bounds.most
		body.add("let "+left+"=", count, ";")
		// Absent optional keys go first: one holding `undefined` still counts as a key.
		isKey := func(member *reflection.RunType) *codenode.Node {
			return codenode.Code("&&Object.keys(", record, ").includes("+quoteJS(member.Name)+")")
		}
		for _, member := range optional {
			held, own := mockHeldMember(record, member, ctx), codenode.Code("")
			if bounds.closed != nil || leavesNoKey(member) {
				own = isKey(member)
			}
			body.add("if("+isOver+"&&", held, "===undefined", own, "){delete ", held, ";"+left+"--}")
		}
		if indexed != nil {
			body.add("for(const ", key, " of Object.keys(", indexed, "))if("+isOver+"){delete ", indexed.Index(key), ";"+left+"--}")
		}
		for _, member := range optional {
			held, own := mockHeldMember(record, member, ctx), codenode.Code("")
			// A dropped `toString` still reads as the inherited one.
			if isInheritedPropertyName(member.Name) {
				own = isKey(member)
			}
			if named := object.named[member.Name]; named.isSet() {
				own = codenode.Code(own, "&&", named.isUnnamed())
			}
			body.add("if("+isOver+"&&", held, "!==undefined", own, "){delete ", held, ";"+left+"--}")
		}
	}
	keyed := mockKeyed{bounds: bounds, record: record, open: indexed, members: mockKeyedMembers(rt, ctx), count: count, named: object.named}
	if len(signatures) > 0 {
		keyed.base = signatures[len(signatures)-1].Child
	}
	keyed.openValue = bounds.rules.openValue(signatures, ctx)
	if !keyed.shape(&body, ctx) {
		return RTCode{Type: CodeNS}
	}
	result := record
	switch {
	case record != nil && indexed != nil:
		bounds.rules.setIndexKeys(&body, record, indexed, signatures, ctx)
	case record == nil:
		result = indexed
	}
	body.add("return ", codenode.Cast(codenode.Code(result), dataShapeType(rt, ctx), 0))
	return body.done(CodeRB)
}

// raisedCap lifts a lower key maximum to least when its test holds.
type raisedCap struct{ when, least string }

// mockIndexedKeys draws the index keys, then the last signature's again while keys are missing.
// drop deletes the declared keys that `closed` refuses. False: a signature has no code.
func mockIndexedKeys(body *codeBuilder, rt *reflection.RunType, indexed *codenode.Accessor, signatures []*reflection.RunType, count, drop *codenode.Node, bounds mockBounds, ctx *EmitContext) bool {
	names, last := collectSiblingNamedKeys(rt, ctx), len(signatures)-1
	for _, signature := range signatures[:last] {
		if !mockIndexSignature(body, indexed, signature, names, nil, ctx) {
			return false
		}
	}
	if bounds.closed != nil {
		key := ctx.element("key", nil)
		drop = codenode.Code(drop, "for(const ", key, " of Object.keys(", indexed, "))if(!", bounds.isListed(key.Node(), ctx), ")delete ", indexed.Index(key), ";")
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
			body.add("for(const ", key, " of Object.keys(", record, "))if(!", bounds.isListed(key.Node(), ctx), ")delete ", record.Index(key), ";")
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
	keyed := mockKeyed{bounds: bounds, open: record, openValue: typeUnknown, count: count}
	if !keyed.shape(&body, ctx) {
		return RTCode{Type: CodeNS}
	}
	body.add("return ", codenode.Cast(record.Node(), ctx.valueType(rt), 0))
	return body.done(CodeRB)
}

// mockVisits is how often the mock is inside the node whose context the accessor holds.
func mockVisits(ctx *EmitContext) *codenode.Node {
	return codenode.Group(ctx.Accessor().Member("visit", true), "?.level??1")
}

// mockHasHiddenKey: a key that a native program drops, so its count or the value would differ there.
func mockHasHiddenKey(rt *reflection.RunType, ctx *EmitContext) bool {
	return slices.ContainsFunc(rt.Children, func(ref *reflection.RunType) bool {
		member := ctx.ResolveRef(ref)
		if member.IsStatic || member.Kind == reflection.KindIndexSignature || mockHasNoKey(member.Name) {
			return false
		}
		return mockIsHiddenKey(member, ctx)
	})
}

// mockIsHiddenKey: the member is in the value, but `T_<id>` drops it.
func mockIsHiddenKey(member *reflection.RunType, ctx *EmitContext) bool {
	return isMethodMember(member.Kind) || reflection.ValueNonData(ctx.ResolveRef(member.Child), ctx.ResolveRef) != reflection.Data
}

// mockHeldMember reads a member of the record; `unknown` never reaches a native program, where such a type is a gap.
func mockHeldMember(record *codenode.Accessor, member *reflection.RunType, ctx *EmitContext) *codenode.Accessor {
	if ctx.EmitsTypes() && mockIsHiddenKey(member, ctx) {
		name := jsonObjectKeyLiteral(member.Name, member.IsSafeName)
		record = record.As(codenode.ObjectType(codenode.TSItem{Name: name, Type: typeUnknown, Optional: true}), 0)
	}
	return record.Member(member.Name, member.IsSafeName)
}

// mockOptionalKeys are the members a rule may drop, in the order JavaScript lists their keys.
func mockOptionalKeys(rt *reflection.RunType, ctx *EmitContext) []*reflection.RunType {
	var members []*reflection.RunType
	for _, ref := range rt.Children {
		if member := ctx.ResolveRef(ref); member.Optional && !member.IsStatic && !mockHasNoKey(member.Name) {
			members = append(members, member)
		}
	}
	// The largest index is one below MaxUint32, which stays in the order it was written.
	index := func(member *reflection.RunType) uint64 {
		if !isLoopCount(member.Name) {
			return math.MaxUint32
		}
		count, _ := strconv.ParseUint(member.Name, 10, 32)
		return count
	}
	slices.SortStableFunc(members, func(left, right *reflection.RunType) int { return cmp.Compare(index(left), index(right)) })
	return members
}
