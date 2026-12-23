package typefunctions

import (
	"runtime"
	"slices"
	"strings"
	"testing"
	"weak"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

type lifetimeVariant struct {
	name           string
	options        []string
	rejectCircular bool
	fixedTuples    bool
	// registersAcc registers class `Acc` under `acc` with a serializer, and `AccCopy` under `accCopy` without one.
	registersAcc bool
	// ts renders the graph as typed `.ts` without scriptc; the walker shape always compiles typed.
	ts      bool
	scriptc bool
	// wants are texts the compiled roots must hold between them, proving the path ran.
	wants []string
	// ctxWants are texts the roots' hoisted lines must hold between them.
	ctxWants []string
}

func lifetimeRegistrations(registersAcc bool) map[string]ClassRegistration {
	if !registersAcc {
		return nil
	}
	return map[string]ClassRegistration{"acc": {HasSerialize: true}, "accCopy": {}}
}

// lifetimeRow is one node family: the variants its walk reads while it builds nodes, and a dump holding `root`, which
// compiles, and `partial`, which stops unsupported after its siblings built their nodes.
type lifetimeRow struct {
	familyKeys []string
	variants   []lifetimeVariant
	dump       func() protocol.Dump
	// A family with no unsupported kind has no `partial`.
	rootIDs []string
	// The deepest node each shape must watch, so an empty watch cannot pass.
	walkerDepth, graphDepth int
}

var parseFamilyKeys = []string{"parseClone", "parseCloneStrict", "parseCloneUnionKeys", "parseMutate", "parseMutateStrict",
	"parseMutateUnionKeys", "parseCompact", "parseCompactUnionKeys"}

// validateAnys and unreadEntry are the `any`s and the `_` a validate body writes itself, marks included.
var validateAnys = []string{"((dtp\x02?: any\x02) => ", "pos\x02: any\x02, name\x02: any\x02;"}

const unreadEntry = "for (const \x02_\x02entry"

// lifetimeRows covers every registry family.
var lifetimeRows = []lifetimeRow{
	{
		familyKeys: []string{"validate", "validateStrict", "validateUnionKeys"},
		variants: []lifetimeVariant{
			{name: "plain", wants: validateAnys, ctxWants: []string{unreadEntry}},
			{name: "numberMode", options: []string{"numberTypeof"}},
			{name: "typedInput", options: []string{constants.TypedInputOption}, wants: []string{"(v.uni\x02 as any\x02)."}},
			{name: "rejectCircularRefs", rejectCircular: true},
			// The typed unique check glues the unique key's nodes into the format check.
			{name: "scriptcTypedInput", options: []string{constants.TypedInputOption}, scriptc: true, wants: []string{"new Set(v.uniqueArr.map((uk", "new Set(Array.from(v.uniqueMap,"}, ctxWants: []string{" as PureFnId"}},
		},
		dump:        deepValidateDump,
		rootIDs:     []string{"root", "partial"},
		walkerDepth: 12,
		graphDepth:  12,
	},
	{
		familyKeys: []string{"validationErrors", "validationErrorsStrict", "validationErrorsUnionKeys"},
		variants: []lifetimeVariant{
			// The literal and template literal arms wrap validate's nodes.
			{name: "plain", wants: append([]string{"if (!(v.lit === 'a')) ", "reTL0.test(v.tpl)))) ", unreadEntry}, validateAnys...)},
			{name: "numberMode", options: []string{"numberTypeof"}},
			{name: "typedInput", options: []string{constants.TypedInputOption}},
			{name: "rejectCircularRefs", rejectCircular: true},
			// The typed unique check glues the unique key's nodes into the format check.
			{name: "scriptcTypedInput", options: []string{constants.TypedInputOption}, scriptc: true, wants: []string{"new Set(v.uniqueArr.map((uk", "new Set(Array.from(v.uniqueMap,"}, ctxWants: []string{" as PureFnId"}},
		},
		dump:        deepValidateDump,
		rootIDs:     []string{"root", "partial"},
		walkerDepth: 19,
		graphDepth:  19,
	},
	{
		familyKeys:  []string{"formatTransform"},
		variants:    []lifetimeVariant{{name: "plain"}, {name: "ts", ts: true}, {name: "scriptc", scriptc: true, wants: []string{"as T_lower"}}},
		dump:        formatTransformDump,
		rootIDs:     []string{"root"},
		walkerDepth: 8,
		graphDepth:  8,
	},
	{
		familyKeys: []string{"prepareForJsonMutate"},
		variants: []lifetimeVariant{
			// The accessor copy and the registry lookup wrap the class's member nodes.
			{name: "plain", wants: []string{"v.acc = {...v.acc,secret:v.acc.secret}", "utl.getClassSerializer('acc', 'Acc')", "const ml0\x02: any[]\x02 = []"}},
			{name: "fixedTuples", fixedTuples: true},
			{name: "ts", ts: true},
			{name: "scriptc", scriptc: true, registersAcc: true},
		},
		dump:        jsonKeyedDump,
		rootIDs:     []string{"root", "partial"},
		walkerDepth: 12,
		graphDepth:  12,
	},
	{
		familyKeys: []string{"restoreFromJsonMutate"},
		variants: []lifetimeVariant{
			// The pair envelope glues its index local into each arm; the registry lookup wraps the class restore.
			{name: "plain", wants: []string{"const dec0 = ", "utl.getClassSerializer('acc', 'Acc')", "const ci0\x02: any\x02 = utl.newClassInstance("}},
			{name: "fixedTuples", fixedTuples: true},
			{name: "ts", ts: true},
			{name: "scriptc", scriptc: true, registersAcc: true},
		},
		dump:        jsonKeyedDump,
		rootIDs:     []string{"root", "partial"},
		walkerDepth: 9,
		graphDepth:  10,
	},
	{
		familyKeys: []string{"prepareForJsonClone"},
		variants: []lifetimeVariant{
			// The tuple trim and the rest map wrap their slots' nodes.
			{name: "plain", wants: []string{"tup:trimTuple([ctxFn", "restTup:[ctxFn"},
				ctxWants: []string{"const _r\x02: any\x02 = {named:", "const _r\x02: any\x02={k:\x02(\x02v.disc\x02 as any)\x02.k}"}},
			// A root tuple batches its null checks around each slot's node.
			{name: "fixedTuples", fixedTuples: true, wants: []string{"[(v[0] === null ? null : ctxFn0(v))"}},
			{name: "ts", ts: true},
			{name: "scriptc", scriptc: true, registersAcc: true},
		},
		dump:        jsonCloneDump,
		rootIDs:     []string{"root", "partial", "tupRoot"},
		walkerDepth: 11,
		graphDepth:  11,
	},
	{
		familyKeys: []string{"restoreFromJsonClone"},
		variants: []lifetimeVariant{
			// The pair envelope glues its index local into each arm; the registry lookup wraps the class rebuild.
			{name: "plain", wants: []string{"const sub0 = ", "utl.getClassSerializer('acc', 'Acc')"}},
			// The loose fallback wraps the class rebuild; an inherited name guards its optional slot.
			{name: "typedInput", options: []string{constants.TypedInputOption},
				wants:    []string{"if (Object.prototype.propertyIsEnumerable.call(v, 'toString')) {const el"},
				ctxWants: []string{"= v.acc;if (cs_acc_ep !== utl.csEpoch())"}},
			{name: "fixedTuples", fixedTuples: true},
			{name: "fixedTuplesTypedInput", fixedTuples: true, options: []string{constants.TypedInputOption},
				wants: []string{"if (el2 !== 0) {const el3 = el2"}},
			{name: "ts", ts: true},
			{name: "scriptc", scriptc: true, registersAcc: true, wants: []string{"p6 = __rtcs_acc.des(p6);"}},
			// Typed union arms return each object member from its own restore.
			{name: "scriptcTypedInput", options: []string{constants.TypedInputOption}, scriptc: true, registersAcc: true,
				ctxWants: []string{"return __rtcs_acc.des(v.acc);", "if (uw0.k === 'a') {const om0"}},
		},
		dump:        restoreCloneDump,
		rootIDs:     []string{"root", "partial", "tupRoot"},
		walkerDepth: 15,
		graphDepth:  15,
	},
	{
		familyKeys: []string{"compactForJson"},
		variants: []lifetimeVariant{
			// The positional array wraps each slot's node, guarding the optional one.
			{name: "plain", wants: []string{"obj:[(v.obj.date === undefined ? 0 : v.obj.date", "anon:[v.anon.big.toString()]"}},
			{name: "fixedTuples", fixedTuples: true},
			{name: "ts", ts: true},
			{name: "scriptc", scriptc: true, registersAcc: true, ctxWants: []string{"return __rtcs_acc.ser(v.acc)"}},
		},
		dump:        restoreCloneDump,
		rootIDs:     []string{"root", "partial", "tupRoot"},
		walkerDepth: 12,
		graphDepth:  12,
	},
	{
		familyKeys: []string{"compactFromJson"},
		variants: []lifetimeVariant{
			// The rebuild lists required slots' prologues, then its entries, then the optional writes.
			{name: "plain", wants: []string{"let p3 = v.obj;if (Array.isArray(p3)) {let p5 = p3[1];",
				"const r1 = {big:p5};if (p3[0] !== undefined && p3[0] !== 0) {"}},
			{name: "typedInput", options: []string{constants.TypedInputOption}, ctxWants: []string{"const r1\x02: any\x02 = {big:ctxFn3(v)};"}},
			{name: "fixedTuples", fixedTuples: true},
			{name: "fixedTuplesTypedInput", fixedTuples: true, options: []string{constants.TypedInputOption}},
			{name: "ts", ts: true},
			{name: "scriptc", scriptc: true, registersAcc: true, wants: []string{"p6 = __rtcs_acc.des(p6);"}},
			{name: "scriptcTypedInput", options: []string{constants.TypedInputOption}, scriptc: true, registersAcc: true},
		},
		dump:        restoreCloneDump,
		rootIDs:     []string{"root", "partial", "tupRoot"},
		walkerDepth: 16,
		graphDepth:  16,
	},
	{
		familyKeys:  []string{"removeUnknownKeys", "removeUnknownKeysShared"},
		variants:    unknownKeysVariants,
		dump:        func() protocol.Dump { return unknownKeysDump(true) },
		rootIDs:     unknownKeysRootIDs,
		walkerDepth: 10,
		graphDepth:  10,
	},
	// Refusing a shared value throws, so its root holds no method member.
	{
		familyKeys:  []string{"removeUnknownKeysRefuse"},
		variants:    unknownKeysVariants,
		dump:        func() protocol.Dump { return unknownKeysDump(false) },
		rootIDs:     unknownKeysRootIDs,
		walkerDepth: 10,
		graphDepth:  10,
	},
	{
		familyKeys: parseFamilyKeys,
		variants: []lifetimeVariant{
			// The registry lookup wraps the class's structural decode, then its rebuild.
			{name: "plain", wants: []string{"if (!cs_acc || !cs_acc.serialize) {if (!", "if (cs_acc) {if (cs_acc.deserialize)"}},
			{name: "numberMode", options: []string{"numberTypeof"}},
			{name: "typedInput", options: []string{constants.TypedInputOption}},
			{name: "rejectCircularRefs", rejectCircular: true},
			// A class with its own serializer reads the wire through it, then validates the instance.
			{name: "scriptc", scriptc: true, registersAcc: true, wants: []string{"el7 = __rtcs_acc.des(el7);if (!(", "el10 = __rtcs_accCopy.des(el10);"}},
			// Typed input reads the wire straight through the class's own serializer.
			{name: "typedInputScriptc", options: []string{constants.TypedInputOption}, scriptc: true, registersAcc: true,
				wants: []string{"__rtcs_acc.des(v.acc);"}},
		},
		dump:        parseDump,
		rootIDs:     []string{"root", "partial"},
		walkerDepth: 13,
		graphDepth:  13,
	},
	// The body is one text node.
	{
		familyKeys:  []string{"classSerializerReg", "jsonSchema"},
		variants:    []lifetimeVariant{{name: "plain"}, {name: "ts", ts: true}, {name: "scriptc", scriptc: true}},
		dump:        classCardDump,
		rootIDs:     []string{"root"},
		walkerDepth: 3,
		graphDepth:  3,
	},
}

var unknownKeysRootIDs = []string{"root", "partial", "rec", "acc", "accCopy", "uni", "map", "set"}

var unknownKeysVariants = []lifetimeVariant{
	{name: "plain", wants: []string{"Object.create(Object.getPrototypeOf(v))", "for (const s0 of Object.getOwnPropertySymbols(v))",
		"const _r\x02: any\x02 = {}", ".map(function(e0\x02?: any\x02){return "}},
	{name: "ts", ts: true},
	{name: "scriptc", scriptc: true, registersAcc: true, wants: []string{"__rtcs_acc.des(__rtcs_acc.ser(v))", "__rtcs_accCopy.des(ctxFn"}},
}

// unknownKeysDump's `root` holds every unknown keys arm that glues a child.
// `partial` ends in an object-bearing union, so its walk stops after its siblings built their nodes.
func unknownKeysDump(withMethod bool) protocol.Dump {
	position0, position1, position2 := 0, 1, 2
	object := func(id string, members ...string) *reflection.RunType {
		node := &reflection.RunType{ID: id, Kind: reflection.KindObjectLiteral}
		for _, member := range members {
			node.Children = append(node.Children, makeRef(member))
		}
		return node
	}
	tupleMember := func(id string, position *int, child string, optional bool, flags ...string) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindTupleMember, Position: position, Optional: optional, Flags: flags,
			Child: makeRef(child)}
	}
	nodes := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "num", Kind: reflection.KindNumber},
		{ID: "sym", Kind: reflection.KindSymbol},
		{ID: "nev", Kind: reflection.KindNever},
		{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		lifetimeProperty("pNum", "n", "num", false),
		lifetimeProperty("pDate", "date", "dat", true),
		// A non-enumerable member is read only once the enumerability guard passes.
		{ID: "pHidden", Kind: reflection.KindPropertySignature, Name: "hidden", IsSafeName: true, NonEnumerable: true,
			Child: makeRef("dat")},
		lifetimeProperty("pNamed", "named", "dat", false),
		object("inner", "pNum", "pNamed"),
		{ID: "innerArr", Kind: reflection.KindArray, Child: makeRef("inner")},
		{ID: "idx", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("inner")},
		{ID: "symIdx", Kind: reflection.KindIndexSignature, Index: makeRef("sym"), Child: makeRef("dat")},
		{ID: "rec", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pNamed"), makeRef("idx"), makeRef("symIdx")}},
		{ID: "acc", Kind: reflection.KindClass, TypeName: "Acc", Children: []*reflection.RunType{makeRef("pDate"), makeRef("pNum")}},
		{ID: "accCopy", Kind: reflection.KindClass, TypeName: "AccCopy", Children: []*reflection.RunType{makeRef("pDate"), makeRef("pNum")}},
		{ID: "arr", Kind: reflection.KindArray, Child: makeRef("innerArr")},
		tupleMember("tm0", &position0, "inner", false),
		tupleMember("tmOpt", &position1, "dat", true),
		tupleMember("tmRest", &position2, "inner", false, "rest"),
		{ID: "tup", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tm0"), makeRef("tmOpt"), makeRef("tmRest")}},
		tupleMember("tmNever", &position1, "nev", false),
		{ID: "tupNever", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tm0"), makeRef("tmNever")}},
		{ID: "uni", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("dat"), makeRef("str")}},
		{ID: "mk", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapKey, Name: "key", Position: &position0, Child: makeRef("str")},
		{ID: "mv", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Name: "value", Position: &position1, Child: makeRef("inner")},
		{ID: "map", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, TypeName: "Map", Arguments: []*reflection.RunType{makeRef("mk"), makeRef("mv")}},
		{ID: "si", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Name: "item", Position: &position0, Child: makeRef("inner")},
		{ID: "set", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, TypeName: "Set", Arguments: []*reflection.RunType{makeRef("si")}},
		{ID: "treeArr", Kind: reflection.KindArray, Child: makeRef("tree")},
		lifetimeProperty("pKids", "kids", "treeArr", true),
		{ID: "tree", Kind: reflection.KindObjectLiteral, TypeName: "Tree", IsCircular: true, Children: []*reflection.RunType{makeRef("pNum"),
			makeRef("pKids")}},
		{ID: "objUnion", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("str"), makeRef("inner")}},
		lifetimeProperty("pObj", "obj", "inner", false),
		lifetimeProperty("pRec", "rec", "rec", false),
		lifetimeProperty("pAcc", "acc", "acc", false),
		lifetimeProperty("pAccCopy", "accCopy", "accCopy", true),
		lifetimeProperty("pArr", "arr", "arr", false),
		lifetimeProperty("pTup", "tup", "tup", false),
		lifetimeProperty("pTupNever", "tupNever", "tupNever", false),
		lifetimeProperty("pUni", "uni", "uni", true),
		lifetimeProperty("pMap", "map", "map", false),
		lifetimeProperty("pSet", "set", "set", false),
		lifetimeProperty("pTree", "tree", "tree", false),
		lifetimeProperty("pObjUnion", "objUnion", "objUnion", false),
		object("partial", "pObj", "pArr", "pObjUnion"),
	}
	root := object("root", "pDate", "pHidden", "pObj", "pRec", "pAcc", "pAccCopy", "pArr", "pTup", "pTupNever", "pUni", "pMap", "pSet", "pTree")
	if withMethod {
		// A method member is shared, never copied.
		nodes = append(nodes, &reflection.RunType{ID: "mRun", Kind: reflection.KindMethodSignature, Name: "run", IsSafeName: true})
		root.Children = append(root.Children, makeRef("mRun"))
	}
	return protocol.Dump{RunTypes: append(nodes, root)}
}

func classCardDump() protocol.Dump {
	return protocol.Dump{RunTypes: []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "mName", Kind: reflection.KindProperty, Name: "name", IsSafeName: true, Child: makeRef("str")},
		{ID: "root", Kind: reflection.KindClass, TypeName: "Acc", Children: []*reflection.RunType{makeRef("mName")}},
	}}
}

func lifetimeProperty(id, name, child string, optional bool) *reflection.RunType {
	return &reflection.RunType{ID: id, Kind: reflection.KindPropertySignature, Name: name, IsSafeName: true, Optional: optional,
		Child: makeRef(child)}
}

// deepValidateDump is `root`, one object holding every validate arm that glues a child, and `partial`, an object whose
// last member cannot be validated, so its walk stops after its siblings built their nodes.
func deepValidateDump() protocol.Dump {
	position0, position1 := 0, 1
	nodes := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "num", Kind: reflection.KindNumber},
		{ID: "nul", Kind: reflection.KindNull},
		{ID: "lit", Kind: reflection.KindLiteral, Literal: "a"},
		{ID: "tpl", Kind: reflection.KindTemplateLiteral, Literal: map[string]any{"templateLiteral": map[string]any{
			"texts": []any{"id-", ""}, "placeholders": []any{map[string]any{"kind": float64(reflection.KindNumber)}}}}},
		{ID: "short", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat",
			Params: map[string]any{"maxLength": 5.0}}},
		lifetimeProperty("pName", "name", "short", false),
		lifetimeProperty("pAge", "age", "num", true),
		{ID: "inner", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pName"), makeRef("pAge")}},
		// A format on a statement-shaped base hoists the array body into a context fn.
		{ID: "arr", Kind: reflection.KindArray, Child: makeRef("inner"),
			FormatAnnotation: &reflection.FormatAnnotation{Name: "formattedArray", Params: map[string]any{"minItems": 1.0}},
			SchemaChecks:     reflection.SchemaChecks{Contains: []*reflection.ContainsCheck{{Child: makeRef("inner"), Min: 1, Max: -1}}}},
		{ID: "mk", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapKey, Name: "key", Position: &position0, Child: makeRef("short")},
		{ID: "mv", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Name: "value", Position: &position1, Child: makeRef("inner")},
		{ID: "map", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, TypeName: "Map", Arguments: []*reflection.RunType{makeRef("mk"), makeRef("mv")}},
		{ID: "si", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Name: "item", Position: &position0, Child: makeRef("inner")},
		{ID: "set", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, TypeName: "Set", Arguments: []*reflection.RunType{makeRef("si")}},
		{ID: "tm0", Kind: reflection.KindTupleMember, Position: &position0, Child: makeRef("inner")},
		{ID: "tmRest", Kind: reflection.KindTupleMember, Position: &position1, Flags: []string{"rest"}, Child: makeRef("short")},
		{ID: "tup", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tm0"), makeRef("tmRest")}},
		{ID: "uni", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("str"), makeRef("inner"), makeRef("nul")}},
		{ID: "idx", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("inner")},
		{ID: "rec", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("idx")},
			SchemaChecks: reflection.SchemaChecks{
				PatternProps: []*reflection.PatternPropCheck{{Source: "^x_", Key: makeRef("str"), Value: makeRef("inner")}},
				PropNames:    []*reflection.RunType{makeRef("short")},
			}},
		{ID: "uniqueArr", Kind: reflection.KindArray, Child: makeRef("inner"),
			FormatAnnotation: &reflection.FormatAnnotation{Name: "formattedArray", Params: map[string]any{"uniqueItems": true}}},
		{ID: "umk", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapKey, Name: "key", Position: &position0, Child: makeRef("inner")},
		{ID: "umv", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Name: "value", Position: &position1, Child: makeRef("inner")},
		{ID: "uniqueMap", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, TypeName: "Map", Arguments: []*reflection.RunType{makeRef("umk"),
			makeRef("umv")}, FormatAnnotation: &reflection.FormatAnnotation{Name: "formattedMap", Params: map[string]any{"uniqueItems": true}}},
		{ID: "treeArr", Kind: reflection.KindArray, Child: makeRef("tree")},
		lifetimeProperty("pKids", "kids", "treeArr", true),
		{ID: "tree", Kind: reflection.KindObjectLiteral, TypeName: "Tree", IsCircular: true, Children: []*reflection.RunType{makeRef("pName"),
			makeRef("pKids")}},
		// The bodies that write their own `any` and `_`.
		{ID: "any", Kind: reflection.KindAny},
		collectionOf("anyMap", reflection.SubKindMap, makeRef("any"), makeRef("any")),
		formattedString("domain", "domain", map[string]any{"names": map[string]any{"maxLength": 5.0}, "tld": map[string]any{"maxLength": 3.0}}),
		formattedString("stamp", "dateTime", map[string]any{"min": "2020-01-01T00:00:00Z", "date": map[string]any{"format": "ISO"},
			"time": map[string]any{"format": "ISO"}, "splitChar": "T"}),
		lifetimeProperty("pAnyMap", "anyMap", "anyMap", false),
		lifetimeProperty("pDomain", "domain", "domain", false),
		lifetimeProperty("pStamp", "stamp", "stamp", false),
		lifetimeProperty("pLit", "lit", "lit", false),
		lifetimeProperty("pTpl", "tpl", "tpl", false),
		lifetimeProperty("pObj", "obj", "inner", false),
		lifetimeProperty("pArr", "arr", "arr", false),
		lifetimeProperty("pMap", "map", "map", false),
		lifetimeProperty("pSet", "set", "set", false),
		lifetimeProperty("pTup", "tup", "tup", false),
		lifetimeProperty("pUni", "uni", "uni", true),
		lifetimeProperty("pRec", "rec", "rec", false),
		lifetimeProperty("pTree", "tree", "tree", false),
		lifetimeProperty("pUniqueArr", "uniqueArr", "uniqueArr", false),
		lifetimeProperty("pUniqueMap", "uniqueMap", "uniqueMap", false),
		{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pLit"), makeRef("pTpl"), makeRef("pObj"), makeRef("pArr"), makeRef("pMap"),
			makeRef("pSet"), makeRef("pTup"), makeRef("pUni"), makeRef("pRec"), makeRef("pTree"), makeRef("pUniqueArr"), makeRef("pUniqueMap"),
			makeRef("pAnyMap"), makeRef("pDomain"), makeRef("pStamp")}},
		// An intersection left unresolved is a kind validate refuses: the walk latches unsupported there.
		{ID: "odd", Kind: reflection.KindIntersection},
		lifetimeProperty("pOdd", "odd", "odd", false),
		{ID: "partial", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pObj"), makeRef("pArr"), makeRef("pOdd")}},
	}
	return protocol.Dump{RunTypes: nodes}
}

// jsonKeyedDump is `root`, one object holding every keyed JSON arm that glues a child, and `partial`, a tuple whose
// last slot is a function, so its walk stops after the slots before it built their nodes.
func jsonKeyedDump() protocol.Dump {
	position0, position1, position2 := 0, 1, 2
	object := func(id string, members ...string) *reflection.RunType {
		node := &reflection.RunType{ID: id, Kind: reflection.KindObjectLiteral}
		for _, member := range members {
			node.Children = append(node.Children, makeRef(member))
		}
		return node
	}
	union := func(id string, members ...string) *reflection.RunType {
		node := &reflection.RunType{ID: id, Kind: reflection.KindUnion}
		for _, member := range members {
			node.Children = append(node.Children, makeRef(member))
		}
		node.SafeUnionChildren = node.Children
		return node
	}
	nodes := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "num", Kind: reflection.KindNumber},
		{ID: "big", Kind: reflection.KindBigInt},
		{ID: "any", Kind: reflection.KindAny},
		{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		{ID: "fn", Kind: reflection.KindFunction},
		{ID: "la", Kind: reflection.KindLiteral, Literal: "a"},
		{ID: "lb", Kind: reflection.KindLiteral, Literal: "b"},
		lifetimeProperty("pDate", "date", "dat", true),
		lifetimeProperty("pBig", "big", "big", false),
		object("inner", "pDate", "pBig"),
		// A hidden accessor and a user class: the encode copies it, both ends look up the class registry.
		{ID: "pSecret", Kind: reflection.KindProperty, Name: "secret", IsSafeName: true, Flags: []string{reflection.FlagAccessor},
			Child: makeRef("dat")},
		{ID: "acc", Kind: reflection.KindClass, TypeName: "Acc", Children: []*reflection.RunType{makeRef("pSecret"), makeRef("pBig")}},
		{ID: "idx", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("inner")},
		lifetimeProperty("pNamed", "named", "dat", false),
		{ID: "rec", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pNamed"), makeRef("idx")}},
		{ID: "tm0", Kind: reflection.KindTupleMember, Position: &position0, Child: makeRef("inner")},
		{ID: "tmOpt", Kind: reflection.KindTupleMember, Position: &position1, Optional: true, Child: makeRef("dat")},
		{ID: "tmRest", Kind: reflection.KindTupleMember, Position: &position2, Flags: []string{"rest"}, Child: makeRef("big")},
		{ID: "tup", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tm0"), makeRef("tmOpt"), makeRef("tmRest")}},
		{ID: "mk", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapKey, Name: "key", Position: &position0, Child: makeRef("dat")},
		{ID: "mv", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Name: "value", Position: &position1, Child: makeRef("inner")},
		{ID: "map", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, TypeName: "Map", Arguments: []*reflection.RunType{makeRef("mk"), makeRef("mv")}},
		{ID: "si", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Name: "item", Position: &position0, Child: makeRef("big")},
		{ID: "set", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, TypeName: "Set", Arguments: []*reflection.RunType{makeRef("si")}},
		{ID: "arr", Kind: reflection.KindArray, Child: makeRef("inner")},
		// Discriminated object members; a Date beside a string pairs every member; `a` has two candidates to restore.
		lifetimeProperty("pKa", "k", "la", false),
		lifetimeProperty("pKb", "k", "lb", false),
		lifetimeProperty("pN", "n", "big", false),
		object("ma", "pKa", "pDate"),
		object("mb", "pKb", "pN"),
		union("disc", "ma", "mb"),
		union("paired", "str", "dat", "inner"),
		lifetimeProperty("pABig", "a", "big", false),
		lifetimeProperty("pADat", "a", "dat", false),
		object("ca", "pABig"),
		object("cb", "pADat"),
		union("merged", "ca", "cb"),
		{ID: "treeArr", Kind: reflection.KindArray, Child: makeRef("tree")},
		lifetimeProperty("pKids", "kids", "treeArr", true),
		{ID: "tree", Kind: reflection.KindObjectLiteral, TypeName: "Tree", IsCircular: true, Children: []*reflection.RunType{makeRef("pBig"),
			makeRef("pKids")}},
		lifetimeProperty("pAny", "any", "any", false),
		lifetimeProperty("pObj", "obj", "inner", false),
		lifetimeProperty("pAcc", "acc", "acc", false),
		lifetimeProperty("pRec", "rec", "rec", false),
		lifetimeProperty("pTup", "tup", "tup", false),
		lifetimeProperty("pMap", "map", "map", false),
		lifetimeProperty("pSet", "set", "set", false),
		lifetimeProperty("pArr", "arr", "arr", false),
		lifetimeProperty("pDisc", "disc", "disc", false),
		lifetimeProperty("pPaired", "paired", "paired", true),
		lifetimeProperty("pMerged", "merged", "merged", false),
		lifetimeProperty("pTree", "tree", "tree", false),
		object("root", "pAny", "pDate", "pBig", "pObj", "pAcc", "pRec", "pTup", "pMap", "pSet", "pArr", "pDisc", "pPaired", "pMerged", "pTree"),
		// A keyed object strips a function member, a tuple cannot: the walk latches unsupported at its last slot.
		{ID: "tmMap", Kind: reflection.KindTupleMember, Position: &position1, Child: makeRef("map")},
		{ID: "tmFn", Kind: reflection.KindTupleMember, Position: &position2, Child: makeRef("fn")},
		{ID: "partial", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tm0"), makeRef("tmMap"), makeRef("tmFn")}},
	}
	return protocol.Dump{RunTypes: nodes}
}

// jsonCloneDump adds the prepare clone arms jsonKeyedDump lacks; root tuple `tupRoot` batches null checks under fixed tuples.
func jsonCloneDump() protocol.Dump {
	position0, position1 := 0, 1
	dump := jsonKeyedDump()
	nodes := []*reflection.RunType{
		{ID: "nul", Kind: reflection.KindNull},
		{ID: "und", Kind: reflection.KindUndefined},
		{ID: "bigLit", Kind: reflection.KindLiteral, Flags: []string{"bigint"}, Literal: "1"},
		lifetimeProperty("pBigLit", "bigLit", "bigLit", false),
		// A non-enumerable member is copied only once the enumerability guard passes.
		{ID: "pHidden", Kind: reflection.KindPropertySignature, Name: "hidden", IsSafeName: true, Optional: true, NonEnumerable: true,
			Child: makeRef("dat")},
		// A number key is guarded, an undefined value writes no key.
		{ID: "numIdx", Kind: reflection.KindIndexSignature, Index: makeRef("num"), Child: makeRef("inner")},
		{ID: "undIdx", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("und")},
		{ID: "guarded", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pNamed"), makeRef("numIdx"), makeRef("undIdx")}},
		{ID: "anon", Kind: reflection.KindClass, Children: []*reflection.RunType{makeRef("pBig")}},
		{ID: "strItem", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Name: "item", Position: &position0, Child: makeRef("str")},
		{ID: "strSet", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, TypeName: "Set", Arguments: []*reflection.RunType{makeRef("strItem")}},
		{ID: "objItem", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Name: "item", Position: &position0, Child: makeRef("inner")},
		{ID: "objSet", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, TypeName: "Set", Arguments: []*reflection.RunType{makeRef("objItem")}},
		{ID: "undItem", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Name: "item", Position: &position0, Child: makeRef("und")},
		{ID: "undSet", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, TypeName: "Set", Arguments: []*reflection.RunType{makeRef("undItem")}},
		{ID: "tmRestObj", Kind: reflection.KindTupleMember, Position: &position1, Flags: []string{"rest"}, Child: makeRef("inner")},
		{ID: "restTup", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tm0"), makeRef("tmRestObj")}},
		{ID: "classUnion", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("dat"), makeRef("acc"), makeRef("nul")}},
		{ID: "openUnion", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("str"), makeRef("rec")}},
		lifetimeProperty("pGuarded", "guarded", "guarded", false),
		lifetimeProperty("pIdxAlone", "idxAlone", "numIdx", false),
		lifetimeProperty("pAnon", "anon", "anon", false),
		lifetimeProperty("pStrSet", "strSet", "strSet", false),
		lifetimeProperty("pObjSet", "objSet", "objSet", false),
		lifetimeProperty("pRestTup", "restTup", "restTup", false),
		lifetimeProperty("pClassUnion", "classUnion", "classUnion", false),
		lifetimeProperty("pOpenUnion", "openUnion", "openUnion", false),
		{ID: "tupRoot", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tm0"), makeRef("tmOpt")}},
	}
	for _, node := range dump.RunTypes {
		if node.ID == "root" {
			for _, member := range []string{"pBigLit", "pHidden", "pGuarded", "pIdxAlone", "pAnon", "pStrSet", "pObjSet", "pRestTup", "pClassUnion", "pOpenUnion"} {
				node.Children = append(node.Children, makeRef(member))
			}
		}
	}
	dump.RunTypes = append(dump.RunTypes, nodes...)
	return dump
}

// restoreCloneDump is jsonCloneDump with an optional inherited name, `toString`, and without the bare index signature
// member, which no typed restore reads.
func restoreCloneDump() protocol.Dump {
	dump := jsonCloneDump()
	// `deepArr`: `{arr: {date?: Date, big: bigint}[]}`, each level restoring its child.
	dump.RunTypes = append(dump.RunTypes, lifetimeProperty("pToString", "toString", "dat", true),
		&reflection.RunType{ID: "deepArr", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pArr")}})
	for _, node := range dump.RunTypes {
		if node.ID == "root" {
			node.Children = slices.DeleteFunc(append(node.Children, makeRef("pToString")), func(member *reflection.RunType) bool {
				return member.ID == "pIdxAlone"
			})
		}
	}
	return dump
}

// parseDump: `root` holds every parse arm that glues a child; `partial` stops at a function after earlier slots built nodes.
func parseDump() protocol.Dump {
	position0, position1, position2 := 0, 1, 2
	object := func(id string, members ...string) *reflection.RunType {
		node := &reflection.RunType{ID: id, Kind: reflection.KindObjectLiteral}
		for _, member := range members {
			node.Children = append(node.Children, makeRef(member))
		}
		return node
	}
	union := func(id string, members ...string) *reflection.RunType {
		node := &reflection.RunType{ID: id, Kind: reflection.KindUnion}
		for _, member := range members {
			node.Children = append(node.Children, makeRef(member))
		}
		return node
	}
	numberAbove := func(id string, gt float64) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindNumber,
			FormatAnnotation: &reflection.FormatAnnotation{Name: "numberFormat", Params: map[string]any{"gt": gt}}}
	}
	nodes := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "num", Kind: reflection.KindNumber},
		{ID: "big", Kind: reflection.KindBigInt},
		{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		{ID: "fn", Kind: reflection.KindFunction},
		{ID: "lit", Kind: reflection.KindLiteral, Literal: "a"},
		{ID: "enm", Kind: reflection.KindEnum, Values: []any{"A", float64(1)}},
		{ID: "tpl", Kind: reflection.KindTemplateLiteral, Literal: map[string]any{"templateLiteral": map[string]any{
			"texts": []any{"id-", ""}, "placeholders": []any{map[string]any{"kind": float64(reflection.KindNumber)}}}}},
		{ID: "short", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat",
			Params: map[string]any{"maxLength": 5.0}}},
		numberAbove("gt18", 18),
		numberAbove("gt21", 21),
		lifetimeProperty("pDate", "date", "dat", true),
		lifetimeProperty("pBig", "big", "big", false),
		object("inner", "pDate", "pBig"),
		// A hidden accessor and a user class: parse rebuilds it through the class registry.
		{ID: "pSecret", Kind: reflection.KindProperty, Name: "secret", IsSafeName: true, Flags: []string{reflection.FlagAccessor},
			Child: makeRef("dat")},
		{ID: "acc", Kind: reflection.KindClass, TypeName: "Acc", Children: []*reflection.RunType{makeRef("pSecret"), makeRef("pBig")}},
		{ID: "accCopy", Kind: reflection.KindClass, TypeName: "AccCopy", Children: []*reflection.RunType{makeRef("pDate"), makeRef("pBig")}},
		{ID: "idx", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("inner")},
		lifetimeProperty("pNamed", "named", "dat", false),
		{ID: "rec", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pNamed"), makeRef("idx")},
			SchemaChecks: reflection.SchemaChecks{
				PatternProps: []*reflection.PatternPropCheck{{Source: "^x_", Key: makeRef("str"), Value: makeRef("inner")}},
				PropNames:    []*reflection.RunType{makeRef("short")},
			}},
		// A format on a statement-shaped base runs after the array body.
		{ID: "arr", Kind: reflection.KindArray, Child: makeRef("inner"),
			FormatAnnotation: &reflection.FormatAnnotation{Name: "formattedArray", Params: map[string]any{"minItems": 1.0}}},
		{ID: "tm0", Kind: reflection.KindTupleMember, Position: &position0, Child: makeRef("inner")},
		{ID: "tmOpt", Kind: reflection.KindTupleMember, Position: &position1, Optional: true, Child: makeRef("dat")},
		{ID: "tmRest", Kind: reflection.KindTupleMember, Position: &position2, Flags: []string{"rest"}, Child: makeRef("big")},
		{ID: "tup", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tm0"), makeRef("tmOpt"), makeRef("tmRest")}},
		{ID: "mk", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapKey, Name: "key", Position: &position0, Child: makeRef("dat")},
		{ID: "mv", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Name: "value", Position: &position1, Child: makeRef("inner")},
		{ID: "map", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, TypeName: "Map", Arguments: []*reflection.RunType{makeRef("mk"), makeRef("mv")}},
		{ID: "si", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Name: "item", Position: &position0, Child: makeRef("big")},
		{ID: "set", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, TypeName: "Set", Arguments: []*reflection.RunType{makeRef("si")}},
		// Same shape, different formats: one grouped arm. A Date beside a string pairs every member.
		union("grouped", "gt18", "gt21"),
		union("paired", "str", "dat", "inner"),
		// Union shapes, each also its own depth-check root, each with at least one object or array member.
		lifetimeProperty("pKa", "k", "lit", false),
		lifetimeProperty("pKb", "k", "litB", false),
		{ID: "litB", Kind: reflection.KindLiteral, Literal: "b"},
		lifetimeProperty("pN", "n", "big", false),
		lifetimeProperty("pA18", "a", "gt18", false),
		lifetimeProperty("pA21", "a", "gt21", false),
		object("ma", "pKa", "pDate"),
		object("mb", "pKb", "pN"),
		object("o18", "pA18"),
		object("o21", "pA21"),
		object("oN", "pN"),
		{ID: "arrO18", Kind: reflection.KindArray, Child: makeRef("o18")},
		{ID: "arrO21", Kind: reflection.KindArray, Child: makeRef("o21")},
		union("uDiscEnv", "str", "dat", "ma", "mb"),
		union("uDisc", "ma", "mb"),
		union("uDiscMixed", "num", "ma", "mb"),
		// A lone member first takes the mutate probe; the same-shape run is one grouped try block.
		union("uTryObjs", "inner", "o18", "o21", "oN"),
		union("uTryEnv", "str", "dat", "inner", "oN"),
		union("uArrGroup", "arrO18", "arrO21", "str"),
		union("uArrTry", "arr", "str"),
		// Typed input only: an array element's own check sits under its object's property.
		lifetimeProperty("pB", "b", "num", false),
		object("deepEl", "pB"),
		{ID: "deepArr", Kind: reflection.KindArray, Child: makeRef("deepEl")},
		lifetimeProperty("pDeepA", "a", "deepArr", false),
		object("deep", "pDeepA"),
		// `rec` without its pattern arm: a pattern arm behind a non-empty catch-all is compiled, never written.
		{ID: "recIdx", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pNamed"), makeRef("idx")},
			SchemaChecks: reflection.SchemaChecks{PropNames: []*reflection.RunType{makeRef("short")}}},
		{ID: "treeArr", Kind: reflection.KindArray, Child: makeRef("tree")},
		lifetimeProperty("pKids", "kids", "treeArr", true),
		{ID: "tree", Kind: reflection.KindObjectLiteral, TypeName: "Tree", IsCircular: true, Children: []*reflection.RunType{makeRef("pBig"),
			makeRef("pKids")}},
		lifetimeProperty("pLit", "lit", "lit", false),
		lifetimeProperty("pEnm", "enm", "enm", false),
		lifetimeProperty("pTpl", "tpl", "tpl", false),
		lifetimeProperty("pObj", "obj", "inner", false),
		lifetimeProperty("pAcc", "acc", "acc", false),
		lifetimeProperty("pAccCopy", "accCopy", "accCopy", true),
		lifetimeProperty("pRec", "rec", "rec", false),
		lifetimeProperty("pArr", "arr", "arr", false),
		lifetimeProperty("pTup", "tup", "tup", false),
		lifetimeProperty("pMap", "map", "map", false),
		lifetimeProperty("pSet", "set", "set", false),
		lifetimeProperty("pGrouped", "grouped", "grouped", false),
		lifetimeProperty("pPaired", "paired", "paired", true),
		lifetimeProperty("pTree", "tree", "tree", false),
		lifetimeProperty("pDiscEnv", "discEnv", "uDiscEnv", false),
		lifetimeProperty("pDisc", "disc", "uDisc", false),
		lifetimeProperty("pDiscMixed", "discMixed", "uDiscMixed", false),
		lifetimeProperty("pTryObjs", "tryObjs", "uTryObjs", false),
		lifetimeProperty("pTryEnv", "tryEnv", "uTryEnv", false),
		lifetimeProperty("pArrGroup", "arrGroup", "uArrGroup", false),
		lifetimeProperty("pArrTry", "arrTry", "uArrTry", false),
		object("root", "pLit", "pEnm", "pTpl", "pDate", "pObj", "pAcc", "pAccCopy", "pRec", "pArr", "pTup", "pMap", "pSet", "pGrouped",
			"pPaired", "pTree", "pDiscEnv", "pDisc", "pDiscMixed", "pTryObjs", "pTryEnv", "pArrGroup", "pArrTry"),
		// A keyed object strips a function member, a tuple cannot: the walk latches unsupported at its last slot.
		{ID: "tmMap", Kind: reflection.KindTupleMember, Position: &position1, Child: makeRef("map")},
		{ID: "tmFn", Kind: reflection.KindTupleMember, Position: &position2, Child: makeRef("fn")},
		{ID: "partial", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tm0"), makeRef("tmMap"), makeRef("tmFn")}},
	}
	return protocol.Dump{RunTypes: nodes}
}

// A family added to the registry is watched or this test names it.
func TestCodeNodes_LifetimeRowsCoverEveryFamily(t *testing.T) {
	covered := map[string]bool{}
	for _, row := range lifetimeRows {
		for _, familyKey := range row.familyKeys {
			covered[familyKey] = true
		}
	}
	for _, spec := range Families {
		if !covered[spec.Key] {
			t.Errorf("family %q has no lifetimeRows row", spec.Key)
		}
	}
}

// allInternal inlines each tree whole, so it is as deep as the type.
func TestCodeNodes_FreedAfterPrint_WalkerKeptAlive(t *testing.T) {
	for _, row := range lifetimeRows {
		t.Run(row.familyKeys[0], func(t *testing.T) {
			refTable := map[string]*reflection.RunType{}
			for _, node := range row.dump().RunTypes {
				refTable[node.ID] = node
			}
			watch := startLifetimeWatch(t)
			var walkers []*Walker
			for _, variant := range row.variants {
				for _, familyKey := range row.familyKeys {
					var compiled, lines strings.Builder
					for _, id := range row.rootIDs {
						walker := NewWalker(refTable[id], familyKey+"_"+variant.name+"_"+id, FamilyByKey(familyKey).Emitter)
						walker.RefTable = refTable
						walker.inlineCtx.InlineAllInternal = true
						walker.Typed = true
						if variant.scriptc {
							walker.Profile = scriptcProfile()
						}
						walker.FixedTuples = variant.fixedTuples
						walker.ClassRegistrations = lifetimeRegistrations(variant.registersAcc)
						walker.VariantOptions = map[string]bool{}
						for _, option := range variant.options {
							walker.VariantOptions[option] = true
						}
						if variant.rejectCircular {
							walker.RejectCircular = true
							walker.CircularSkeleton = buildCircularSkeleton(refTable[id], refTable, walker.options.wireSkeleton,
								walker.options.compactWireSkeleton)
						}
						text := compileText(walker)
						if text.unsupported != (id == "partial") {
							t.Fatalf("%s: unsupported = %v", walker.FnName, text.unsupported)
						}
						compiled.WriteString(text.inner + "\n")
						lines.WriteString(text.lines + "\n")
						walkers = append(walkers, walker)
					}
					for _, want := range variant.wants {
						if !strings.Contains(compiled.String(), want) {
							t.Fatalf("%s_%s: want %q in:\n%s", familyKey, variant.name, want, compiled.String())
						}
					}
					for _, want := range variant.ctxWants {
						if !strings.Contains(lines.String(), want) {
							t.Fatalf("%s_%s: want %q in the hoisted lines:\n%s", familyKey, variant.name, want, lines.String())
						}
					}
				}
			}
			watch.expectFreed(t, row.walkerDepth)
			runtime.KeepAlive(walkers)
		})
	}
}

func TestCodeNodes_FreedAfterPrint_GraphKeptAlive(t *testing.T) {
	for _, row := range lifetimeRows {
		t.Run(row.familyKeys[0], func(t *testing.T) {
			dump := row.dump()
			watch := startLifetimeWatch(t)
			var graphs []any
			for _, familyKey := range row.familyKeys {
				spec := FamilyByKey(familyKey)
				// Variants sharing render options share one collect.
				type render struct{ scriptc, fixedTuples, ts, registersAcc bool }
				var renders []render
				demands := map[render][]protocol.SiteDemand{}
				for _, variant := range row.variants {
					key := render{variant.scriptc, variant.fixedTuples, variant.ts, variant.registersAcc}
					if _, seen := demands[key]; !seen {
						renders = append(renders, key)
					}
					demands[key] = append(demands[key], protocol.SiteDemand{FamilyTag: spec.Settings.Tag,
						VariantSuffix: constants.ValidateVariantSuffix(variant.options), Options: variant.options, RejectCircular: variant.rejectCircular})
				}
				for _, key := range renders {
					demand := demands[key]
					opts := RenderOpts{EmitMode: constants.EmitBoth, FixedTuples: key.fixedTuples, ClassRegistrations: lifetimeRegistrations(key.registersAcc)}
					if key.ts {
						opts.EmitMode = constants.EmitTS
					}
					if key.scriptc {
						opts.EmitMode, opts.Profile = constants.EmitTS, scriptcProfile()
					}
					dump.Sites = nil
					for i, id := range row.rootIDs {
						dump.Sites = append(dump.Sites, protocol.Site{File: "call.ts", Pos: 10 * (i + 1), ID: id, Demand: demand})
					}
					graphs = append(graphs, spec.Collect(dump, opts, nil))
				}
			}
			watch.expectFreed(t, row.graphDepth)
			runtime.KeepAlive(graphs)
		})
	}
}

// A type outlives its walk, so a node it held would stay alive.
func TestSharedTypes_HoldNoNode(t *testing.T) {
	check := func(name string, of *codenode.TSType) {
		if of == nil {
			return
		}
		if nodes := codenode.Annotation(of, false).Children(); len(nodes) > 0 {
			t.Errorf("%s holds %d nodes", name, len(nodes))
		}
	}
	for _, shared := range []*codenode.TSType{typeAny, typeUnknown, typeNever, typeUndefined, typeVoid, typeNull, typeString, typeNumber,
		typeBoolean, typeRTUtils, typePureFnId, typeStringify} {
		check(typeText(shared), shared)
	}
	for tag := range familySignatures {
		for _, typedInput := range []bool{false, true} {
			types := closureTypes(true, tag, refsOf("ab"), typedInput)
			check(tag+" utl", types.Utl)
			check(tag+" result", types.Result)
			check(tag+" return cast", types.ReturnCast)
		}
	}
}

func TestLocalTypes_FreedAfterCompile_WalkerKeptAlive(t *testing.T) {
	root := &reflection.RunType{ID: "s", Kind: reflection.KindString}
	walker := NewWalker(root, "validate_s", FamilyByKey("validate").Emitter)
	walker.Typed = true
	code := textNode("T_s")
	held := weak.Make(code)
	walker.setLocalType("e0", codenode.CodeType(code))
	code = nil
	runtime.GC()
	if held.Value() == nil {
		t.Fatal("the walker did not keep the local's type")
	}
	compileText(walker)
	runtime.GC()
	runtime.GC()
	if held.Value() != nil {
		t.Error("the local's type is still reachable after Compile")
	}
	runtime.KeepAlive(walker)
}

// parseUnionShapes hold object or array members, so a member pasted as text fails the depth, frame or glued-node check.
var parseUnionShapes = []string{"paired", "uDiscEnv", "uDisc", "uDiscMixed", "uTryObjs", "uTryEnv", "uArrGroup", "uArrTry"}

// unionMemberDepth: a member's child, under the factory.
const unionMemberDepth = 5

func TestParseUnionNodes_ListTheirMembers(t *testing.T) {
	// The parse families' other lost frames (typed input, scriptc serializers, index signatures) are not in these shapes.
	savedLostFrameFamilies := lostFrameFamilies
	lostFrameFamilies = append(slices.Clone(lostFrameFamilies), parseFamilyKeys...)
	savedTreeHook := factoryTreeHook
	var unlisted []string
	factoryTreeHook = func(fnKey string, root *codenode.Node) {
		unlisted = append(unlisted, unlistedBuildPrints(root)...)
		savedTreeHook(fnKey, root)
	}
	t.Cleanup(func() { lostFrameFamilies, factoryTreeHook = savedLostFrameFamilies, savedTreeHook })
	refTable := map[string]*reflection.RunType{}
	for _, node := range parseDump().RunTypes {
		refTable[node.ID] = node
	}
	for _, id := range parseUnionShapes {
		for _, familyKey := range parseFamilyKeys {
			t.Run(id+"_"+familyKey, func(t *testing.T) {
				unlisted = nil
				watch := startLifetimeWatch(t)
				walker := NewWalker(refTable[id], familyKey+"_"+id, FamilyByKey(familyKey).Emitter)
				walker.RefTable = refTable
				walker.inlineCtx.InlineAllInternal = true
				if compileText(walker).unsupported {
					t.Fatalf("%s: unsupported", walker.FnName)
				}
				for _, glued := range unlisted {
					t.Errorf("%s: a glued node printed at build time is not in the tree: %q", walker.FnName, glued)
				}
				watch.expectFreed(t, unionMemberDepth)
				runtime.KeepAlive(walker)
			})
		}
	}
}

// typedParseShapes: a typed-input parse child pasted as text, not nodes, fails the depth, frame or glued-node check.
// `acc` takes the loose fallback; the unions read typed arms only under scriptc.
var typedParseShapes = []struct {
	id       string
	scriptc  bool
	minDepth int
}{
	{id: "deep", minDepth: 5},
	{id: "tup", minDepth: 6},
	{id: "recIdx", minDepth: 8},
	{id: "tree", minDepth: 5},
	{id: "acc", minDepth: 5},
	{id: "uDisc", scriptc: true, minDepth: 6},
	{id: "uDiscEnv", scriptc: true, minDepth: 7},
}

func TestTypedParseNodes_ListTheirChildren(t *testing.T) {
	savedLostFrameFamilies := lostFrameFamilies
	lostFrameFamilies = append(slices.Clone(lostFrameFamilies), parseFamilyKeys...)
	savedTreeHook := factoryTreeHook
	var unlisted []string
	factoryTreeHook = func(fnKey string, root *codenode.Node) {
		unlisted = append(unlisted, unlistedBuildPrints(root)...)
		savedTreeHook(fnKey, root)
	}
	t.Cleanup(func() { lostFrameFamilies, factoryTreeHook = savedLostFrameFamilies, savedTreeHook })
	refTable := map[string]*reflection.RunType{}
	for _, node := range parseDump().RunTypes {
		refTable[node.ID] = node
	}
	for _, shape := range typedParseShapes {
		for _, familyKey := range parseFamilyKeys {
			t.Run(shape.id+"_"+familyKey, func(t *testing.T) {
				unlisted = nil
				watch := startLifetimeWatch(t)
				walker := NewWalker(refTable[shape.id], familyKey+"_typed_"+shape.id, FamilyByKey(familyKey).Emitter)
				walker.RefTable = refTable
				walker.inlineCtx.InlineAllInternal = true
				walker.Typed = true
				walker.VariantOptions = map[string]bool{constants.TypedInputOption: true}
				if shape.scriptc {
					walker.Profile = scriptcProfile()
				}
				if compileText(walker).unsupported {
					t.Fatalf("%s: unsupported", walker.FnName)
				}
				for _, glued := range unlisted {
					t.Errorf("%s: a glued node printed at build time is not in the tree: %q", walker.FnName, glued)
				}
				watch.expectFreed(t, shape.minDepth)
				runtime.KeepAlive(walker)
			})
		}
	}
}

// jsonCloneShapes: a clone or compact child pasted as text, not nodes, fails the depth, frame or glued-node check.
// `acc` takes the typed loose fallback; `disc` reads typed union arms only under scriptc. `map` and `objSet` take the
// compact entry loop. `classUnion` holds the flat union encode prologue the clone, compact and mutate encoders share.
var jsonCloneShapes = []struct {
	id, familyKey  string
	typed, scriptc bool
	minDepth       int
}{
	{id: "deepArr", familyKey: "restoreFromJsonClone", minDepth: 12},
	{id: "root", familyKey: "restoreFromJsonClone", minDepth: 12},
	{id: "acc", familyKey: "restoreFromJsonClone", typed: true, minDepth: 11},
	{id: "disc", familyKey: "restoreFromJsonClone", typed: true, scriptc: true, minDepth: 6},
	{id: "classUnion", familyKey: "prepareForJsonClone", minDepth: 9},
	{id: "undSet", familyKey: "prepareForJsonClone", minDepth: 3},
	{id: "classUnion", familyKey: "prepareForJsonMutate", minDepth: 11},
	{id: "root", familyKey: "compactForJson", minDepth: 12},
	{id: "deepArr", familyKey: "compactForJson", minDepth: 7},
	{id: "tup", familyKey: "compactForJson", minDepth: 8},
	{id: "map", familyKey: "compactForJson", minDepth: 6},
	{id: "objSet", familyKey: "compactForJson", minDepth: 5},
	{id: "disc", familyKey: "compactForJson", minDepth: 8},
	{id: "rec", familyKey: "compactForJson", minDepth: 5},
	{id: "classUnion", familyKey: "compactForJson", minDepth: 9},
	{id: "root", familyKey: "compactFromJson", minDepth: 13},
	{id: "root", familyKey: "compactFromJson", typed: true, minDepth: 13},
	{id: "deepArr", familyKey: "compactFromJson", minDepth: 14},
	{id: "tup", familyKey: "compactFromJson", minDepth: 11},
	{id: "map", familyKey: "compactFromJson", minDepth: 12},
	{id: "objSet", familyKey: "compactFromJson", minDepth: 12},
	{id: "disc", familyKey: "compactFromJson", minDepth: 8},
	{id: "rec", familyKey: "compactFromJson", minDepth: 12},
}

func TestJsonCloneNodes_ListTheirChildren(t *testing.T) {
	// A scriptc class with its own serializer drops its structural body on purpose; no shape here holds one.
	// Mutate stays out of the lost-frame check: its trims join a child as finished text.
	savedLostFrameFamilies := lostFrameFamilies
	lostFrameFamilies = append(slices.Clone(lostFrameFamilies), "restoreFromJsonClone", "prepareForJsonClone",
		"compactForJson", "compactFromJson")
	savedTreeHook := factoryTreeHook
	var unlisted []string
	factoryTreeHook = func(fnKey string, root *codenode.Node) {
		unlisted = append(unlisted, unlistedBuildPrints(root)...)
		savedTreeHook(fnKey, root)
	}
	t.Cleanup(func() { lostFrameFamilies, factoryTreeHook = savedLostFrameFamilies, savedTreeHook })
	refTable := map[string]*reflection.RunType{}
	for _, node := range restoreCloneDump().RunTypes {
		refTable[node.ID] = node
	}
	for _, shape := range jsonCloneShapes {
		name := shape.familyKey + "_" + shape.id
		if shape.typed {
			name += "_typed"
		}
		t.Run(name, func(t *testing.T) {
			unlisted = nil
			watch := startLifetimeWatch(t)
			walker := NewWalker(refTable[shape.id], name, FamilyByKey(shape.familyKey).Emitter)
			walker.RefTable = refTable
			walker.inlineCtx.InlineAllInternal = true
			walker.Typed = true
			if shape.typed {
				walker.VariantOptions = map[string]bool{constants.TypedInputOption: true}
			}
			if shape.scriptc {
				walker.Profile = scriptcProfile()
			}
			if compileText(walker).unsupported {
				t.Fatalf("%s: unsupported", walker.FnName)
			}
			for _, glued := range unlisted {
				t.Errorf("%s: a glued node printed at build time is not in the tree: %q", walker.FnName, glued)
			}
			watch.expectFreed(t, shape.minDepth)
			runtime.KeepAlive(walker)
		})
	}
}

// unlistedBuildPrints: glued nodes first printed outside any print (a full stop check, a paste), missing from the tree.
func unlistedBuildPrints(root *codenode.Node) []string {
	nodes, _ := walkTree(root)
	var unlisted []string
	for node, parent := range treeTrace.printedBy {
		if parent == nil && len(node.Children()) > 0 && !slices.Contains(nodes, node) &&
			!slices.ContainsFunc(nodes, func(listed *codenode.Node) bool { return listed.HoldsCast(node) }) {
			unlisted = append(unlisted, preview(node.Kept()))
		}
	}
	return unlisted
}

func startLifetimeWatch(t *testing.T) *treeWatch {
	t.Helper()
	lifetimeWatch = &treeWatch{}
	t.Cleanup(func() { lifetimeWatch = nil })
	return lifetimeWatch
}

// minDepth proves the watched trees are as deep as the family builds them.
func (watch *treeWatch) expectFreed(t *testing.T, minDepth int) {
	t.Helper()
	// A walk that built no factory leaves its records behind.
	clear(poppedFrames)
	resetTreeTrace()
	runtime.GC()
	runtime.GC()
	deepest := 0
	for _, tree := range watch.trees {
		live, shallowest := 0, -1
		for i, pointer := range tree.nodes {
			deepest = max(deepest, tree.depths[i])
			if pointer.Value() == nil {
				continue
			}
			live++
			if shallowest < 0 || tree.depths[i] < tree.depths[shallowest] {
				shallowest = i
			}
		}
		if live > 0 {
			t.Errorf("%d of %d nodes of %s still reachable after print, shallowest %q", live, len(tree.nodes), tree.fnKey,
				preview(tree.nodes[shallowest].Value().Kept()))
		}
	}
	if len(watch.trees) == 0 {
		t.Fatal("watched no tree")
	}
	if deepest < minDepth {
		t.Fatalf("watched %d trees, deepest node at depth %d, want at least %d", len(watch.trees), deepest, minDepth)
	}
}
