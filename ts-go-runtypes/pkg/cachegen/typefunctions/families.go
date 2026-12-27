package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// FamilySpec is one type-walking cache family: its constants.CacheModules key (== the wire CacheKind
// string), its settings and its emitter. Adding a family is one emitter file plus one row in Families.
type FamilySpec struct {
	Key      string
	Settings constants.CacheModuleSettings
	Emitter  Emitter
}

// FamilyOptions is copied once per walker, so the root and every child entry agree (unlike root-scoped VariantOptions).
type FamilyOptions struct {
	keyCheck           keyCheckMode
	keepsNestedNonData bool
	// Throws with a path: parse, JSON restores (union index, tuple length), typed clone.
	prefixesDepPath bool
	// An object is rebuilt from its declared keys (clone and compact strategies): any other key is gone.
	dropsUndeclaredKeys bool
	// The circular guard's skeleton follows the JSON wire shape (parse), compact positional for the compact strategy.
	wireSkeleton, compactWireSkeleton bool
	// The walk a `{typedInput: true}` variant renders instead of EmitVisitor.
	typedWire typedWireWalk
	// The family only writes or reads JSON, which a scriptc class's own `serialize` takes over (handlerOwnsWire).
	// Not parse: it also checks the class's members.
	carriesJson bool
	// The typed body the family writes, which its TS annotations and loose-body checks follow.
	typedBody typedBodyForm
	// A type holding a kind the family has no code for leaves no entry and reports nothing: its caller does without.
	partialCoverage bool
}

type typedBodyForm int

const (
	typedBodyNone    typedBodyForm = iota
	typedBodyWire                  // a typed W_ / C_ wire value (prepareForJsonClone, compactForJson)
	typedBodyValue                 // a typed T_ copy (removeUnknownKeys)
	typedBodyInPlace               // format members written back in place (formatTransform)
)

type typedWireWalk int

const (
	typedWireParse typedWireWalk = iota + 1 // zero: the family has no typed walk
	typedWireRestore
)

type keyCheckMode int

const (
	keyCheckNone         keyCheckMode = iota
	keyCheckAll                       // checkUnknowns: the fused key check at every object-ish node
	keyCheckUnionMembers              // checkUnionUnknowns: a key check on union member arms only
)

func (emitter ValidateEmitter) FamilyOptions() FamilyOptions {
	return FamilyOptions{keyCheck: emitter.keyCheck}
}
func (emitter ValidationErrorsEmitter) FamilyOptions() FamilyOptions {
	return FamilyOptions{keyCheck: emitter.keyCheck}
}
func (emitter ParseEmitter) FamilyOptions() FamilyOptions {
	return FamilyOptions{keyCheck: emitter.keyCheck, prefixesDepPath: true, dropsUndeclaredKeys: emitter.strategy != parseStrategyMutate, wireSkeleton: true, compactWireSkeleton: emitter.strategy == parseStrategyCompact, typedWire: typedWireParse}
}
func (PrepareForJsonEmitter) FamilyOptions() FamilyOptions { return FamilyOptions{carriesJson: true} }
func (RestoreFromJsonEmitter) FamilyOptions() FamilyOptions {
	return FamilyOptions{carriesJson: true, prefixesDepPath: true}
}
func (PrepareForJsonCloneEmitter) FamilyOptions() FamilyOptions {
	return FamilyOptions{carriesJson: true, dropsUndeclaredKeys: true, typedBody: typedBodyWire}
}
func (RestoreFromJsonCloneEmitter) FamilyOptions() FamilyOptions {
	return FamilyOptions{carriesJson: true, dropsUndeclaredKeys: true, prefixesDepPath: true, typedWire: typedWireRestore}
}
func (CompactForJsonEmitter) FamilyOptions() FamilyOptions {
	return FamilyOptions{carriesJson: true, dropsUndeclaredKeys: true, typedBody: typedBodyWire}
}
func (CompactFromJsonEmitter) FamilyOptions() FamilyOptions {
	return FamilyOptions{carriesJson: true, dropsUndeclaredKeys: true, prefixesDepPath: true, typedWire: typedWireRestore}
}

// removeUnknownKeys skips a value only when it is itself non-data, and shares one holding non-data deeper inside.
func (RemoveUnknownKeysEmitter) FamilyOptions() FamilyOptions {
	return FamilyOptions{keepsNestedNonData: true, typedBody: typedBodyValue}
}
func (FormatTransformEmitter) FamilyOptions() FamilyOptions {
	return FamilyOptions{typedBody: typedBodyInPlace}
}
func (JsonSchemaDocEmitter) FamilyOptions() FamilyOptions      { return FamilyOptions{} }
func (ClassSerializerRegEmitter) FamilyOptions() FamilyOptions { return FamilyOptions{} }
func (MockEmitter) FamilyOptions() FamilyOptions               { return FamilyOptions{partialCoverage: true} }

// family builds one registry row, binding Settings to the CacheModules key.
func family(key string, emitter Emitter) FamilySpec {
	return FamilySpec{Key: key, Settings: constants.CacheModules[key], Emitter: emitter}
}

// Families lists every type-walking cache family. Cross-family `val_<member>` edges travel on each entry's
// module deps and the resolver's fixpoint renders the foreign entries they name, so collection order does not
// affect what is rendered. It does fix the order diagnostics come out in (see resolver.collectFamilies).
var Families = []FamilySpec{
	family("validationErrors", ValidationErrorsEmitter{}),
	// The mutating JSON round-trip pair: `restoreFromJsonMutate(JSON.parse(JSON.stringify(prepareForJson(v))))`
	// must deep-equal v. Unions emit the flat wire shape (see union_flat.go).
	family("prepareForJsonMutate", PrepareForJsonEmitter{}),
	family("restoreFromJsonMutate", RestoreFromJsonEmitter{}),
	// The non-mutating prepareForJson sibling: strips undeclared properties and returns a new value.
	family("prepareForJsonClone", PrepareForJsonCloneEmitter{}),
	// The DECODE mirror of prepareForJsonClone: rebuilds each object from the declared shape, so an undeclared
	// key on the wire is gone rather than blanked. See json_restore_clone.go.
	family("restoreFromJsonClone", RestoreFromJsonCloneEmitter{}),
	// The `compact` strategy's round-trip pair: declared object props as a positional array, no key names.
	// Non-mutating clone on encode, keyed-object rebuild on decode. See json_compact.go / json_compact_restore.go.
	family("compactForJson", CompactForJsonEmitter{}),
	family("compactFromJson", CompactFromJsonEmitter{}),
	// No public mutating strip: removeUnknownKeys is 3-24x faster and avoids the delete-induced dictionary-mode deopt.
	// A deep clone of the DECLARED shape: unknown keys dropped by construction, nothing mutable shared with
	// the input (only immutables and opaque handles pass through).
	family("removeUnknownKeys", RemoveUnknownKeysEmitter{shared: sharedValuesWarn}),
	family("removeUnknownKeysShared", RemoveUnknownKeysEmitter{shared: sharedValuesShare}),
	family("removeUnknownKeysRefuse", RemoveUnknownKeysEmitter{shared: sharedValuesRefuse}),
	// The value-transform family behind createFormatTransformFn<T>.
	family("formatTransform", FormatTransformEmitter{}),
	// The per-type JSON Schema document (json_schema_doc.go): renders inline at the root, no cross-entry deps.
	family("jsonSchema", JsonSchemaDocEmitter{}),
	// registerClassSerializer's build-time class-name card (class_serializer_reg.go): inline at the root, no deps.
	family("classSerializerReg", ClassSerializerRegEmitter{}),
	// The random value generator behind createMockDataFn<T>.
	family("mock", MockEmitter{}),
	// The fused validators (`{checkUnknowns: true}`): one walk answers "valid, no undeclared keys" (validate_strict.go).
	// Placed BEFORE validate: the registry's last row must stay `validate`.
	family("validateStrict", ValidateEmitter{keyCheck: keyCheckAll}),
	family("validationErrorsStrict", ValidationErrorsEmitter{keyCheck: keyCheckAll}),
	// The union-scoped validators (`{checkUnionUnknowns: true}`): plain bodies plus a key check on union member arms only.
	family("validateUnionKeys", ValidateEmitter{keyCheck: keyCheckUnionMembers}),
	family("validationErrorsUnionKeys", ValidationErrorsEmitter{keyCheck: keyCheckUnionMembers}),
	// Fused wire decode + validate; must stay before validate.
	family("parseClone", ParseEmitter{}),
	family("parseCloneStrict", ParseEmitter{keyCheck: keyCheckAll}),
	family("parseCloneUnionKeys", ParseEmitter{keyCheck: keyCheckUnionMembers}),
	family("parseMutate", ParseEmitter{strategy: parseStrategyMutate}),
	family("parseMutateStrict", ParseEmitter{strategy: parseStrategyMutate, keyCheck: keyCheckAll}),
	family("parseMutateUnionKeys", ParseEmitter{strategy: parseStrategyMutate, keyCheck: keyCheckUnionMembers}),
	family("parseCompact", ParseEmitter{strategy: parseStrategyCompact}),
	family("parseCompactUnionKeys", ParseEmitter{strategy: parseStrategyCompact, keyCheck: keyCheckUnionMembers}),
	family("validate", ValidateEmitter{}),
}

var familiesByKey = func() map[string]FamilySpec {
	byKey := make(map[string]FamilySpec, len(Families))
	for _, spec := range Families {
		byKey[spec.Key] = spec
	}
	return byKey
}()

// FamilyByKey returns the registered family for a CacheModules key, panicking on an unknown one:
// resolver wiring is static, so a typo dies at process init.
func FamilyByKey(key string) FamilySpec {
	spec, ok := familiesByKey[key]
	if !ok {
		panic("typefns: unknown cache family key: " + key)
	}
	return spec
}

// Collect compiles the family's demanded entries into per-entry virtual-module records. extraRoots seed
// (type-id, variant) roots beyond the family's own call-site demand, the resolver's cross-family fixpoint path.
func (spec FamilySpec) Collect(dump protocol.Dump, opts RenderOpts, extraRoots []ExtraRoot) entrymodules.Graph {
	return CollectFamilyEntries(dump, spec.Settings, spec.Emitter, innerPrefix(spec.Settings), opts, extraRoots)
}
