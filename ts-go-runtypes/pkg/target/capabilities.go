package target

// One method per registry entry with a capability; each reads its entry, so marking it fixed turns it off.

// StaticClassHandlers: class arms call the typed h/<id> handler and read no runtime registry.
func (profile Profile) StaticClassHandlers() bool { return profile.active("static-class-handlers") }

// DataOnlyValues: a value holds only its type's data members, so stray keys and non-data members never reach it.
func (profile Profile) DataOnlyValues() bool { return profile.active("data-only-values") }

// TypedUnionArms: unions encode and decode member by member, each through its own type.
func (profile Profile) TypedUnionArms() bool { return profile.active("typed-union-arms") }

// TypedDecodeDelegates: a plain wire-side decoder delegates to its typed-input sibling.
func (profile Profile) TypedDecodeDelegates() bool { return profile.active("typed-decode-delegates") }

// SkipsKeyCountFastPath: strict key checks scan the keys instead of comparing a key count.
func (profile Profile) SkipsKeyCountFastPath() bool {
	return profile.active("slow-constructor-compare")
}

// TypedUniqueItems: typed-input validators check uniqueItems inline instead of through the pure fns.
func (profile Profile) TypedUniqueItems() bool { return profile.active("typed-unique-items") }

// RefusesDynamicRoots: a marker site whose type is or holds any / unknown is refused.
func (profile Profile) RefusesDynamicRoots() bool { return profile.active("dynamic-roots") }

// RefusesMutateStrategy: a marker site asking for a mutate strategy is refused.
func (profile Profile) RefusesMutateStrategy() bool { return profile.active("mutate-typed-structs") }

// UntypedErrorCollectors: validation error lookups pass their path and error list untyped.
func (profile Profile) UntypedErrorCollectors() bool {
	return profile.active("typed-array-copied-into-untyped-call")
}

// LooseJsonSchemaBuilder: the JSON schema fn returns any, cast to its doc type by the factory.
func (profile Profile) LooseJsonSchemaBuilder() bool {
	return profile.active("recursive-json-union-literal")
}

// UntypedSpreadTupleDecode: a short-tuple wire reaching a spread tuple is decoded untyped.
func (profile Profile) UntypedSpreadTupleDecode() bool {
	return profile.active("spread-tuple-parse-unchecked")
}

// LooseMixedIndexSignatures: JSON and unknown-keys fns reaching a mixed index signature stay untyped.
func (profile Profile) LooseMixedIndexSignatures() bool {
	return profile.active("mixed-index-signature-write")
}

// CastsStringify: encoders of types an optional function member flowed into call JSON.stringify through an unknown cast.
func (profile Profile) CastsStringify() bool {
	return profile.active("stringify-function-tainted-data")
}

// UntypedOptionalRestTuples: a tuple with an optional or rest element is decoded untyped.
func (profile Profile) UntypedOptionalRestTuples() bool {
	return profile.active("optional-rest-tuple-value")
}

// CopiesTypedCollectionsToUnknown: a typed Set or Map passed to an unknown-typed helper is copied first.
func (profile Profile) CopiesTypedCollectionsToUnknown() bool {
	return profile.active("typed-set-as-unknown")
}

// LooseReorderedKeyedWrites: an encoder writing an optional member above a required one stays untyped.
func (profile Profile) LooseReorderedKeyedWrites() bool { return profile.active("keyed-write-order") }

// CastsDateConstructorArg: a typed parse builds a Date from its string read `as string`.
func (profile Profile) CastsDateConstructorArg() bool {
	return profile.active("date-from-narrowed-union")
}

// CastsTypeofOperand: a typed union encoder casts the typeof operand of a cast property read to `object | null`.
func (profile Profile) CastsTypeofOperand() bool {
	return profile.active("typeof-cast-read-several-arms")
}

// RebuildsRecordsAsLiterals: the scriptc format transform writes a record's values into a literal it built, not in place.
func (profile Profile) RebuildsRecordsAsLiterals() bool {
	return profile.scriptc && profile.active("computed-write-class-dispatch")
}

// MocksWithoutValidator: a mock site loads no validator, so an `invalid: true` mock is replaced whole.
func (profile Profile) MocksWithoutValidator() bool {
	return profile.active("mock-holds-no-wrong-value")
}

// RefusesMockCollectionsBehindTwoTypes: the walker mocks a Map or Set on a loop, or of a class with a hidden member.
// Any typed output asks, as for the next two: a native build of plain typed output looks the same from here.
func (profile Profile) RefusesMockCollectionsBehindTwoTypes() bool {
	return profile.active("collection-behind-two-types")
}

// RefusesMockUndefinedOrRegExpKeys: a Set item or Map key of undefined, void or RegExp is mocked by the walker.
func (profile Profile) RefusesMockUndefinedOrRegExpKeys() bool {
	return profile.active("undefined-or-regexp-collection-key")
}

// RefusesMockNonDataValues: a RegExp or function that is a root, an item or a Promise's value is mocked by the walker.
func (profile Profile) RefusesMockNonDataValues() bool {
	return profile.active("undefined-cast-to-a-member-type")
}

// RefusesMockArmsTheTypeLacks: a union with an arm its T_<id> drops is mocked by the walker.
func (profile Profile) RefusesMockArmsTheTypeLacks() bool {
	return profile.active("mock-arm-its-type-lacks")
}

// ReadsTupleKeysAsObject: a mocked tuple's keys are read through a parameter typed `object`.
func (profile Profile) ReadsTupleKeysAsObject() bool {
	return profile.active("object-keys-of-a-fixed-tuple")
}

// SettlesAnswersFirst: a function of `values` returns its answer in a statement of its own, and what is left of the
// union goes on under its own type.
func (profile Profile) SettlesAnswersFirst() bool {
	return profile.active("narrowed-union-keeps-its-type")
}

// RefusesMockCountsOfDroppedKeys: an object with key rules and a member its T_<id> drops is mocked by the walker.
func (profile Profile) RefusesMockCountsOfDroppedKeys() bool {
	return profile.active("mock-count-of-a-dropped-key")
}

// NarrowsMockedValues: a mocked value that becomes one of another object type goes through mockNarrow.
func (profile Profile) NarrowsMockedValues() bool {
	return profile.active("value-of-another-object-type")
}

// RefusesMockedCollections: a mocked Set or Map never becomes one of another type; the walker mocks what would need it.
func (profile Profile) RefusesMockedCollections() bool {
	return profile.active("value-of-another-collection-type")
}
