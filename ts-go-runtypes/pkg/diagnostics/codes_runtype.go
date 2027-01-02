package diagnostics

// RunType compiler codes, one prefix per family so a build log names the family. A `-root` code is a root
// error, the factory throws on call; a `-dropped` code is a child-position drop.

// validate family.
const (
	CodeVLNonSerializableRoot     = "validate-non-data-root"
	CodeVLSymbolRoot              = "validate-symbol-root"
	CodeVLFunctionRoot            = "validate-function-root"
	CodeVLAllSkippedRoot          = "validate-all-members-skipped-root"
	CodeVLFunctionPropDropped     = "validate-function-property-dropped"
	CodeVLMethodDropped           = "validate-method-dropped"
	CodeVLStaticDropped           = "validate-static-dropped"
	CodeVLSymbolKeyedDropped      = "validate-symbol-key-dropped"
	CodeVLUnionMemberDropped      = "validate-union-member-dropped"
	CodeVLNonSerializablePropDrop = "validate-non-data-property-dropped"
	CodeVLRootAnyUnknown          = "validate-any-accepts-all"
)

// validationErrors family.
const (
	CodeVENonSerializableRoot     = "validation-errors-non-data-root"
	CodeVESymbolRoot              = "validation-errors-symbol-root"
	CodeVEFunctionRoot            = "validation-errors-function-root"
	CodeVEAllSkippedRoot          = "validation-errors-all-members-skipped-root"
	CodeVEFunctionPropDropped     = "validation-errors-function-property-dropped"
	CodeVEMethodDropped           = "validation-errors-method-dropped"
	CodeVEStaticDropped           = "validation-errors-static-dropped"
	CodeVESymbolKeyedDropped      = "validation-errors-symbol-key-dropped"
	CodeVENonSerializablePropDrop = "validation-errors-non-data-property-dropped"
	CodeVERootAnyUnknown          = "validation-errors-any-accepts-all"
)

// CodeOnlyDataTypesNonData: with onlyDataTypes on, a type-function site's type holds non-data below its root.
// Args: [type, positions].
const CodeOnlyDataTypesNonData = "data-only-types-non-data"

// CodeOnlyDataTypesNoValue: with onlyDataTypes on, a type-function site's type holds a required member typed `never`.
// CodeTypeHasNoValue is the same finding with the option off. Args: [verdict, positions].
const (
	CodeOnlyDataTypesNoValue = "data-only-types-no-value"
	CodeTypeHasNoValue       = "data-type-has-no-value"
)

// CodeDataOnlyDepthExceeded: a type-function site's type holds non-data at or past its `dataOnlyDepth`, where
// `DataOnly<T>` keeps it. Args: [type, depth, positions].
const CodeDataOnlyDepthExceeded = "data-only-depth-exceeded"

// CodeDataOnlyDepthOutOfRange: a `dataOnlyDepth` option is not a whole number from 1 to the max. Args: [value, max].
const CodeDataOnlyDepthOutOfRange = "data-only-depth-out-of-range"

// CodeObjectJoinedWithPrimitive: an object that is no brand joins a primitive and would be lost.
// Args: [the join, after the member that holds it].
const CodeObjectJoinedWithPrimitive = "data-object-joined-with-primitive"

// CodeObjectJoinedWithBuiltin: an object that is no brand joins or extends a Date, a Map, a list or another built-in.
// Args: [the join, after the member that holds it].
const CodeObjectJoinedWithBuiltin = "data-object-joined-with-builtin"

// CodePartialOfBuiltin: a mapped type makes the members of a Date, a Map or another built-in optional.
// Args: [the partial type, after the member that holds it, built-in].
const CodePartialOfBuiltin = "data-partial-of-builtin"

// CodePatchedMemberDropped: the project's own `declare global` adds a data member to a built-in a call reads.
// Args: [members, built-in].
const CodePatchedMemberDropped = "data-patched-member-dropped"

// CodeEnumValueUnknown: a type uses an enum member no generated function can check, `NaN` included.
// Args: [member, why, enum].
const CodeEnumValueUnknown = "data-enum-value-unknown"

// CodeJsonInfiniteValue: a JSON function or a JSON schema of a type with an infinite number, which JSON cannot write.
// Args: [the value after the member that holds it, which infinity, what to do].
const CodeJsonInfiniteValue = "json-infinite-value"

// CodeKeyRulesConflict: mion cannot choose between the values of two key rules of one object.
// Args: [member prefix, first key, second key, why mion cannot choose, first value, second value].
const CodeKeyRulesConflict = "data-key-rules-conflict"

// CodeCompositeMissingPrimitive: a JSON composite entry's soft-dep primitive has no rendered entry
// in the graph. Always an internal invariant breach, never a user error.
const CodeCompositeMissingPrimitive = "internal-json-primitive-missing"

// CodeWireTypeUnprintable: a typed JSON function names a wire type the printer refuses; internal bug. Args: [type].
const CodeWireTypeUnprintable = "internal-wire-type-unprintable"

// CodeValueTypeUnprintable: a typed function names a value type the printer refuses; internal bug. Args: [type].
const CodeValueTypeUnprintable = "internal-value-type-unprintable"

// CodeUnsupportedLeafNoCode: alwaysThrow code for an uncompilable kind with no root code; an internal bug. Args: [kindLabel].
const CodeUnsupportedLeafNoCode = "internal-kind-not-compilable"

// prepareForJson family.
const (
	CodePJNeverRoot               = "json-prepare-never-root"
	CodePJNonSerializableRoot     = "json-prepare-non-data-root"
	CodePJFunctionRoot            = "json-prepare-function-root"
	CodePJSymbolRoot              = "json-prepare-symbol-root"
	CodePJAllSkippedRoot          = "json-prepare-all-members-skipped-root"
	CodePJFunctionPropDropped     = "json-prepare-function-property-dropped"
	CodePJMethodDropped           = "json-prepare-method-dropped"
	CodePJStaticDropped           = "json-prepare-static-dropped"
	CodePJSymbolKeyedDropped      = "json-prepare-symbol-key-dropped"
	CodePJUnionMemberDropped      = "json-prepare-union-member-dropped"
	CodePJNonSerializablePropDrop = "json-prepare-non-data-property-dropped"
)

// prepareForJsonClone family.
const (
	CodePJSNeverRoot               = "json-prepare-clone-never-root"
	CodePJSNonSerializableRoot     = "json-prepare-clone-non-data-root"
	CodePJSFunctionRoot            = "json-prepare-clone-function-root"
	CodePJSSymbolRoot              = "json-prepare-clone-symbol-root"
	CodePJSAllSkippedRoot          = "json-prepare-clone-all-members-skipped-root"
	CodePJSFunctionPropDropped     = "json-prepare-clone-function-property-dropped"
	CodePJSMethodDropped           = "json-prepare-clone-method-dropped"
	CodePJSStaticDropped           = "json-prepare-clone-static-dropped"
	CodePJSSymbolKeyedDropped      = "json-prepare-clone-symbol-key-dropped"
	CodePJSUnionMemberDropped      = "json-prepare-clone-union-member-dropped"
	CodePJSNonSerializablePropDrop = "json-prepare-clone-non-data-property-dropped"
)

// restoreFromJsonMutate family.
const (
	CodeRJNeverRoot               = "json-restore-never-root"
	CodeRJNonSerializableRoot     = "json-restore-non-data-root"
	CodeRJFunctionRoot            = "json-restore-function-root"
	CodeRJSymbolRoot              = "json-restore-symbol-root"
	CodeRJAllSkippedRoot          = "json-restore-all-members-skipped-root"
	CodeRJFunctionPropDropped     = "json-restore-function-property-dropped"
	CodeRJMethodDropped           = "json-restore-method-dropped"
	CodeRJStaticDropped           = "json-restore-static-dropped"
	CodeRJSymbolKeyedDropped      = "json-restore-symbol-key-dropped"
	CodeRJUnionMemberDropped      = "json-restore-union-member-dropped"
	CodeRJNonSerializablePropDrop = "json-restore-non-data-property-dropped"
)

// Format family: TypeFormat (pattern / mockSample) build-time checks. Every one is LevelDevError (a refused format
// setting), since EmitDiagnostic does not change what the emitter writes and the entry
// always renders: what ships is a validator that was never verified (format-no-js-runtime, format-pattern-timeout), built from
// contradictory params (format-invalid-params) or hangable by a crafted input (format-pattern-unsafe), or a mock function that
// cannot produce a valid value (format-sample-mismatch, format-sample-out-of-bounds, format-sample-generation-failed, format-sample-conflict).
const (
	// CodeFMTSampleMismatch: a declared mockSample does not match the format's own pattern. A sample
	// is a canonical valid value, so a mismatch is always a type-definition bug. Args: [sample,
	// pattern-source].
	CodeFMTSampleMismatch = "format-sample-mismatch"

	// CodeFMTInvalidParams: a format's params violate an invariant, so the emitted validator would be
	// unreachable or wrong. Args: [violation message]. Replaces the JS-side `validateParams` throw,
	// run AOT in Go.
	CodeFMTInvalidParams = "format-invalid-params"

	// CodeFMTSampleBounds: a declared mockSample breaks a sibling checked statically (length bounds, allowedChars,
	// disallowedChars, disallowedValues), or the format's own `transform` makes it invalid, since a mock returns it rewritten.
	// A type-definition bug, like format-sample-mismatch. One diagnostic joins all: the pipeline dedups per code per walk.
	// Args: [what is wrong with which samples].
	CodeFMTSampleBounds = "format-sample-out-of-bounds"

	// CodeFMTMissingJsRuntime: a pattern (the real `new RegExp`), or samples beside a `transform`, need the
	// JS engine and none could run. Fail-closed, yet the entry still renders, so an unchecked validator ships.
	// A project with neither never needs a JS runtime. Args: [what is checked, reason].
	CodeFMTMissingJsRuntime = "format-no-js-runtime"

	// CodeFMTSampleGenFailed: a pattern declares no mockSamples and none could be generated
	// (generation off, a construct randexp cannot handle, or a retry budget that yielded nothing
	// surviving the pattern and its length bounds). A pattern without samples cannot mock, so the
	// type must declare them. Args: [pattern source, reason].
	CodeFMTSampleGenFailed = "format-sample-generation-failed"

	// CodeFMTSampleConflict: two sites share ONE cache entry (pools are not id-relevant) but declare different mockSamples.
	// The first interned wins, so reordering unrelated code could silently flip it: the build reports instead of picking.
	// Declared-vs-absent is NOT a conflict (the declared pool is adopted); a generated pool is drawn once per entry.
	// Args: [format name, the pool in use, the conflicting pool, the site that interned first].
	CodeFMTSampleConflict = "format-sample-conflict"

	// CodeFMTPatternTimeout: one sample ran out of the sidecar's budget, even on the quiet retry. An error, as with
	// format-no-js-runtime: the validator would run that same regex. TRANSIENT, never persisted or memoized, because a
	// saturated host blows the budget on a fine pattern. Args: [what is checked, reason].
	CodeFMTPatternTimeout = "format-pattern-timeout"

	// CodeFMTPatternUnsafe: a `pattern` can be made to backtrack exponentially, so the emitted
	// validator is a denial-of-service hole. Found by a STATIC check (pkg/regexsafety), so
	// unlike format-pattern-timeout it needs no JS engine and its verdict is deterministic and safe to cache. Escape
	// hatch when the check reads a pattern wrongly: `unsafePattern: true` on the pattern params.
	// Args: [pattern source, reason, offending sub-expression].
	CodeFMTPatternUnsafe = "format-pattern-unsafe"

	// CodeFMTPatternUnreadable: the validator would skip an unreadable `pattern`, e.g. a RegExp or a .d.ts `FormatPattern` const.
	// Args: [the pattern's type as written].
	CodeFMTPatternUnreadable = "format-pattern-unreadable"

	// CodeFMTGeneratorInvalid: a string format's mock `generator` cannot produce a value the format accepts, so every
	// mock call would throw. Args: [generator, the reasons joined].
	CodeFMTGeneratorInvalid = "format-generator-invalid"
)

// removeUnknownKeys never drops a declared member: copied, shared (the -shared codes) or it throws (the rest).
const (
	CodeRUKUnionRoot               = "unknown-keys-object-union"
	CodeRUKSymbolKeyedMember       = "unknown-keys-symbol-key"
	CodeRUKPrivateFields           = "unknown-keys-private-fields"
	CodeRUKSharedRefused           = "unknown-keys-shared-value-refused"
	CodeRUKFunctionPropDropped     = "unknown-keys-function-shared"
	CodeRUKMethodDropped           = "unknown-keys-method-not-copied"
	CodeRUKStaticDropped           = "unknown-keys-static-dropped"
	CodeRUKNonSerializablePropDrop = "unknown-keys-non-data-shared"
	CodeRUKSharedAsAsked           = "unknown-keys-value-shared"
)

// Unsafe property name, one warning for every family: a declared `__proto__` member is
// dropped, because writing that key on a plain object swaps its prototype instead of storing a
// value. TypeScript ACCEPTS the declaration, so the type promises a value the runtime never carries,
// which is what makes the warning worth emitting; the rest of the type is unaffected. Args:
// [propertyName].
const (
	CodeUnsafePropertyName = "data-proto-property-dropped"
)

// createJsonSchemaFn family.
const (
	CodeJsonSchemaRuleLeftOut = "json-schema-rule-left-out"
)

func init() {
	// LevelDevError, not LevelError: a type mion cannot handle, and the entry renders as an alwaysThrow factory.
	// ScopeRoot: the same trigger inside a property is a child-position drop (the `-dropped` codes).
	for _, definition := range []Definition{
		{Code: CodeVLNonSerializableRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be validated: the generated function will always fail.",
			Summary:  "Your type is a built-in class with no JSON form, such as `URLSearchParams`, `Intl.DateTimeFormat`, `WeakMap`, `Promise`, `RegExp`, `Buffer` or a typed array like `Uint8Array`. Only `Date`, `Map`, `Set`, `URL` and the Temporal types are supported. Validate plain data instead, or convert the value first (`params.toString()`, `Array.from(bytes)`).",
			Fix: `const bytes = Array.from(myUint8Array);
const isData = createValidateFn<number[]>();`,
			Example: `import {createValidateFn} from '@mionjs/run-types';
export const isData = createValidateFn<Uint8Array>();`,
		},
		{Code: CodeVLSymbolRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be validated: the generated function will always fail.",
			Summary:  "Your type is a `symbol`, or one named symbol such as `typeof mySymbol`. A symbol's identity is lost when it crosses a network, a worker or a process. Use a string union instead.",
			Fix:      `type Status = 'pending' | 'active' | 'done';`,
			Example: `import {createValidateFn} from '@mionjs/run-types';
export const isData = createValidateFn<symbol>();`,
		},
		{Code: CodeVLFunctionRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be validated: the generated function will always fail.",
			Summary:  "Your type is a function, a method, or an interface with a call signature. A function is code, not data. Validate what it takes or returns instead.",
			Fix: `const isArgs = createValidateFn<Parameters<typeof handler>>();
const isResult = createValidateFn<Awaited<ReturnType<typeof handler>>>();`,
			Example: `import {createValidateFn} from '@mionjs/run-types';
export const isData = createValidateFn<() => void>();`,
		},
		{Code: CodeVENonSerializableRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be validated: the generated function will always fail.",
			Summary:  "Same as `validate-non-data-root`, for `createGetValidationErrorsFn`. Your type is a built-in class with no JSON form, such as `URLSearchParams`, `Intl.DateTimeFormat`, `WeakMap`, `Promise`, `RegExp`, `Buffer` or a typed array like `Uint8Array`. Only `Date`, `Map`, `Set`, `URL` and the Temporal types are supported. Check plain data instead, or convert the value first (`params.toString()`, `Array.from(bytes)`).",
			Fix: `const bytes = Array.from(myUint8Array);
const errorsOf = createGetValidationErrorsFn<number[]>();`,
			Example: `import {createGetValidationErrorsFn} from '@mionjs/run-types';
export const errorsOf = createGetValidationErrorsFn<Uint8Array>();`,
		},
		{Code: CodeVESymbolRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be validated: the generated function will always fail.",
			Summary:  "Same as `validate-symbol-root`, for `createGetValidationErrorsFn`. Your type is a `symbol`, or one named symbol such as `typeof mySymbol`, and each symbol's identity is lost when it crosses a network, a worker or a process. Use a string union instead.",
			Fix:      "type Status = 'pending' | 'active' | 'done';",
			Example: `import {createGetValidationErrorsFn} from '@mionjs/run-types';
export const errorsOf = createGetValidationErrorsFn<symbol>();`,
		},
		{Code: CodeVEFunctionRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be validated: the generated function will always fail.",
			Summary:  "Same as `validate-function-root`, for `createGetValidationErrorsFn`. Your type is a function, a method, or an interface with a call signature, which is code, not data. Check what it takes or returns instead.",
			Fix: `const argsErrors = createGetValidationErrorsFn<Parameters<typeof handler>>();
const resultErrors = createGetValidationErrorsFn<Awaited<ReturnType<typeof handler>>>();`,
			Example: `import {createGetValidationErrorsFn} from '@mionjs/run-types';
export const errorsOf = createGetValidationErrorsFn<() => void>();`,
		},
		{Code: CodePJNeverRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be encoded to JSON: the generated function will always fail.",
			Summary:  "Your type resolves to `never`, so no value can ever match it and there is nothing to encode. Use a concrete type that matches your data, or `unknown` if you accept any value and check it before use. A required `never` property inside an object is reported too (data-only-types-no-value).",
			Fix: `type Tag = 'pending' | 'active' | 'done';
// or, to accept any value:
type AnyTag = unknown; // check it before use`,
		},
		{Code: CodePJNonSerializableRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be encoded to JSON: the generated function will always fail.",
			Summary:  "Standard library classes have no JSON form, except `Date`, `Map`, `Set`, `URL` and the Temporal types. When your type is `URLSearchParams`, `Intl.DateTimeFormat`, `WeakMap`, `Promise`, `RegExp`, a typed array or `Buffer` (or an array of them), there is nothing to encode. Convert the value to plain data, like a string for a `URLSearchParams` or a number array for a typed array. Inside an object, such a property is dropped instead (json-prepare-non-data-property-dropped).",
			Fix: `const query: string = yourParams.toString(); // not a URLSearchParams
const bytes: number[] = Array.from(yourBuffer); // not a typed array`,
		},
		{Code: CodePJFunctionRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be encoded to JSON: the generated function will always fail.",
			Summary:  "A function has no JSON form, so there is nothing to encode. Use the data the function returns. A method or function property inside an object is dropped instead (json-prepare-method-dropped, or json-prepare-function-property-dropped when optional or in a union member).",
			Fix: `interface User {
  name: string; // not getName: () => string
}`,
		},
		{Code: CodePJSymbolRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be encoded to JSON: the generated function will always fail.",
			Summary:  "A `symbol`'s identity is lost in JSON, so it cannot be encoded. Use a string instead, often a union of string literals. A symbol property inside an object is dropped instead (json-prepare-non-data-property-dropped).",
			Fix:      "type Status = 'pending' | 'active' | 'done'; // not symbol",
		},
		{Code: CodePJSNeverRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be encoded to JSON: the generated function will always fail.",
			Summary:  "Your type resolves to `never`, so no value can ever match it and there is nothing to encode. Use a concrete type that matches your data, or `unknown` if you accept any value and check it before use. A required `never` property inside an object is reported too (data-only-types-no-value).",
			Fix: `type Tag = 'pending' | 'active' | 'done';
// or, to accept any value:
type AnyTag = unknown; // check it before use`,
		},
		{Code: CodePJSNonSerializableRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be encoded to JSON: the generated function will always fail.",
			Summary:  "Standard library classes have no JSON form, except `Date`, `Map`, `Set`, `URL` and the Temporal types. When your type is `URLSearchParams`, `Intl.DateTimeFormat`, `WeakMap`, `Promise`, `RegExp`, a typed array or `Buffer` (or an array of them), there is nothing to encode. Convert the value to plain data, like a string for a `URLSearchParams` or a number array for a typed array. Inside an object, such a property is dropped instead (json-prepare-clone-non-data-property-dropped).",
			Fix: `const query: string = yourParams.toString(); // not a URLSearchParams
const bytes: number[] = Array.from(yourBuffer); // not a typed array`,
		},
		{Code: CodePJSFunctionRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be encoded to JSON: the generated function will always fail.",
			Summary:  "A function has no JSON form, so there is nothing to encode. Use the data the function returns. A method or function property inside an object is dropped instead (json-prepare-clone-method-dropped, or json-prepare-clone-function-property-dropped when optional or in a union member).",
			Fix: `interface User {
  name: string; // not getName: () => string
}`,
		},
		{Code: CodePJSSymbolRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be encoded to JSON: the generated function will always fail.",
			Summary:  "A `symbol`'s identity is lost in JSON, so it cannot be encoded. Use a string instead, often a union of string literals. A symbol property inside an object is dropped instead (json-prepare-clone-non-data-property-dropped).",
			Fix:      "type Status = 'pending' | 'active' | 'done'; // not symbol",
		},
		{Code: CodeRJNeverRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be decoded from JSON: the generated function will always fail.",
			Summary:  "Your type resolves to `never`, so no value can ever match it and there is nothing to decode. Use a concrete type that matches your data, or `unknown` if you accept any value and check it before use. A required `never` property inside an object is reported too (data-only-types-no-value).",
			Fix: `type Tag = 'pending' | 'active' | 'done';
// or, to accept any value:
type AnyTag = unknown; // check it before use`,
		},
		{Code: CodeRJNonSerializableRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be decoded from JSON: the generated function will always fail.",
			Summary:  "Standard library classes have no JSON form, except `Date`, `Map`, `Set`, `URL` and the Temporal types. When your type is `URLSearchParams`, `Intl.DateTimeFormat`, `WeakMap`, `Promise`, `RegExp`, a typed array or `Buffer` (or an array of them), there is nothing to decode. Convert the value to plain data, like a string for a `URLSearchParams` or a number array for a typed array. Inside an object, such a property is dropped instead (json-restore-non-data-property-dropped).",
			Fix: `const query: string = yourParams.toString(); // not a URLSearchParams
const bytes: number[] = Array.from(yourBuffer); // not a typed array`,
		},
		{Code: CodeRJFunctionRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be decoded from JSON: the generated function will always fail.",
			Summary:  "A function has no JSON form, so there is nothing to decode. Use the data the function returns. A method or function property inside an object is dropped instead (json-restore-method-dropped, or json-restore-function-property-dropped when optional or in a union member).",
			Fix: `interface User {
  name: string; // not getName: () => string
}`,
		},
		{Code: CodeRJSymbolRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be decoded from JSON: the generated function will always fail.",
			Summary:  "A `symbol`'s identity is lost in JSON, so it cannot be decoded. Use a string instead, often a union of string literals. A symbol property inside an object is dropped instead (json-restore-non-data-property-dropped).",
			Fix:      "type Status = 'pending' | 'active' | 'done'; // not symbol",
		},
		{Code: CodeVLAllSkippedRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be validated: every member is dropped ({members}), so the generated function will always fail.",
			Summary:  "Every member of your type is dropped because its value holds no data: functions, symbols, standard library classes with no JSON form, or values made only of those. An object, record or class with nothing left to validate is no data either, and the same goes for a union whose every member is dropped. Inside an object such a value is dropped instead (validate-non-data-property-dropped). Keep at least one data member, or validate the data the dropped members stand for. A written `{}`, an empty interface and an all-optional data interface are data.",
			Fix: `interface Tagged {
  label: string; // a data member next to the symbol
  id: symbol;
}`,
			Example: `import {createValidateFn} from '@mionjs/run-types';
export const isData = createValidateFn<{id: symbol}>();`,
		},
		{Code: CodeVEAllSkippedRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be validated: every member is dropped ({members}), so the generated function will always fail.",
			Summary:  "Every member of your type is dropped because its value holds no data: functions, symbols, standard library classes with no JSON form, or values made only of those. An object, record or class with nothing left to validate is no data either, and the same goes for a union whose every member is dropped. Inside an object such a value is dropped instead (validation-errors-non-data-property-dropped). Keep at least one data member, or validate the data the dropped members stand for. A written `{}`, an empty interface and an all-optional data interface are data.",
			Fix: `interface Tagged {
  label: string; // a data member next to the symbol
  id: symbol;
}`,
			Example: `import {createGetValidationErrorsFn} from '@mionjs/run-types';
export const errorsOf = createGetValidationErrorsFn<{id: symbol}>();`,
		},
		{Code: CodePJAllSkippedRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be encoded to JSON: every member is dropped ({members}), so the generated function will always fail.",
			Summary:  "Every member of your type is dropped because its value holds no data: functions, symbols, standard library classes with no JSON form, or values made only of those. An object, record or class with nothing left to encode is no data either, and the same goes for a union whose every member is dropped. Inside an object such a value is dropped instead (json-prepare-non-data-property-dropped). Keep at least one data member, or encode the data the dropped members stand for. A written `{}`, an empty interface and an all-optional data interface are data.",
			Fix: `interface Tagged {
  label: string; // a data member next to the symbol
  id: symbol;
}`,
			Example: `import {createJsonEncoderFn} from '@mionjs/run-types';
export const encode = createJsonEncoderFn<{id: symbol}>(undefined, {strategy: 'mutate'});`,
		},
		{Code: CodePJSAllSkippedRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be encoded to JSON: every member is dropped ({members}), so the generated function will always fail.",
			Summary:  "Every member of your type is dropped because its value holds no data: functions, symbols, standard library classes with no JSON form, or values made only of those. An object, record or class with nothing left to encode is no data either, and the same goes for a union whose every member is dropped. Inside an object such a value is dropped instead (json-prepare-clone-non-data-property-dropped). Keep at least one data member, or encode the data the dropped members stand for. A written `{}`, an empty interface and an all-optional data interface are data.",
			Fix: `interface Tagged {
  label: string; // a data member next to the symbol
  id: symbol;
}`,
			Example: `import {createJsonEncoderFn} from '@mionjs/run-types';
export const encode = createJsonEncoderFn<{id: symbol}>();`,
		},
		{Code: CodeRJAllSkippedRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "Type `{type}` can never be decoded from JSON: every member is dropped ({members}), so the generated function will always fail.",
			Summary:  "Every member of your type is dropped because its value holds no data: functions, symbols, standard library classes with no JSON form, or values made only of those. An object, record or class with nothing left to decode is no data either, and the same goes for a union whose every member is dropped. Inside an object such a value is dropped instead (json-restore-non-data-property-dropped). Keep at least one data member, or decode the data the dropped members stand for. A written `{}`, an empty interface and an all-optional data interface are data.",
			Fix: `interface Tagged {
  label: string; // a data member next to the symbol
  id: symbol;
}`,
			Example: `import {createJsonDecoderFn} from '@mionjs/run-types';
export const decode = createJsonDecoderFn<{id: symbol}>();`,
		},
		{Code: CodeRUKUnionRoot, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeRoot, Title: "RunType root-position error",
			Headline: "`removeUnknownKeys` does not support unions with object members: the emitter cannot know which declared shape to rebuild at runtime.",
			Summary:  "`removeUnknownKeys` rebuilds a value from its declared shape, and for a union of objects it cannot tell which member the value matches, so the function throws rather than keep unknown keys. Narrow the value first and use one `createRemoveUnknownKeysFn<Member>()` per member, or turn the union into one object with optional properties.",
			Fix: `const removeCatKeys = createRemoveUnknownKeysFn<Cat>();
const removeDogKeys = createRemoveUnknownKeysFn<Dog>();`,
			Example: `import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
type Pet = {kind: 'cat'; meows: boolean} | {kind: 'dog'; barks: boolean};
export const removePetKeys = createRemoveUnknownKeysFn<Pet>();`,
		},
	} {
		Register(definition)
	}

	// An internal bug: fail the build, or the `utl.getRT(key).fn` prologue of the unrendered primitive crashes at runtime.
	Register(Definition{Code: CodeCompositeMissingPrimitive, Family: FamilyRunType, Level: LevelRuntimeError, Scope: ScopeNotSource, Title: "JSON composite references an unrendered primitive entry",
		Headline: "Internal error: JSON composite `{composite}` references primitive entry `{primitive}` (type `{type}`) which was never rendered; please file an issue.",
		Summary:  "The JSON code mion generated for your type points to a piece that was never built, so it would crash when called and a production build stops. This is a bug in mion, not in your code: report it with the type and the call site named in the error.",
	})
	// An internal bug too: without it the entry was skipped and the site ran the family identity (validate accepted everything).
	Register(Definition{Code: CodeUnsupportedLeafNoCode, Family: FamilyRunType, Level: LevelRuntimeError, Scope: ScopeGraph, Title: "A type function cannot compile a kind that has no diagnostic code",
		Headline: "Internal error: type `{type}` cannot be compiled here and has no diagnostic, so the function always throws; please file an issue.",
		Summary:  "The code mion generated for your type meets a kind of value it cannot handle and has no message for, so the function always throws. This is a bug in mion, not in your code: report it with the type and the call site named in the error.",
	})

	// LevelRuntimeError: the code is written, but a mion bug leaves its type unresolved, so the type check fails.
	Register(Definition{Code: CodeWireTypeUnprintable, Family: FamilyRunType, Level: LevelRuntimeError, Scope: ScopeGraph, Title: "A JSON function's wire type cannot be printed",
		Headline: "Internal error: the JSON form of type `{type}` cannot be written as a TypeScript type, so the typed JSON functions name a missing type; please file an issue.",
		Summary:  "With typed output every JSON function names a type for its JSON form, generated next to it. mion could not write that type for this one, so the generated code refers to a type that does not exist and the type check fails. This is a bug in mion, not in your code: report it with the type named in the error.",
	})

	Register(Definition{Code: CodeValueTypeUnprintable, Family: FamilyRunType, Level: LevelRuntimeError, Scope: ScopeGraph, Title: "A type function's value type cannot be printed",
		Headline: "Internal error: type `{type}` cannot be written as a TypeScript type, so the typed functions name a missing type; please file an issue.",
		Summary:  "With typed output every generated function names the type of the value it takes or returns, generated next to it. mion could not write that type for this one, so the generated code refers to a type that does not exist and the type check fails. This is a bug in mion, not in your code: report it with the type named in the error.",
	})

	// A data-looking member's child-position drop (function, non-data value, symbol key, union member) is LevelWarning:
	// it silently goes missing. Method and static drops stay LevelInfo: never data.
	// unknown-keys-function-shared / unknown-keys-non-data-shared stay LevelWarning: a clone that SHARES a value with the original is a surprise, not a drop.
	// The `-union-member-dropped` codes are the DataOnly union-member drop (`Date | symbol` acts as `Date`);
	// validationErrors has none, its union arm delegates to validate so the user sees validate-union-member-dropped.
	// The `-non-data-property-dropped` codes drop a property whose VALUE holds no data, directly or deeper inside
	// (symbol, symbol[], Map<string, symbol>, {s: symbol}); function-valued props keep `-function-property-dropped`.
	// Args: [property, reason]. DataOnly keeps the deeper ones as `never[]`: the wire the encoders write wins.
	for _, definition := range []Definition{
		{Code: CodeVLFunctionPropDropped, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Property `{property}` is a function: `validate` does not handle function values, so this property is silently not validated.",
			Summary:  "A function holds no data, so validation skips the property and still checks the others. You see this for an optional function property or one in a union member. A required one reports `validate-method-dropped`. Remove the property, or replace it with the data it would produce.",
			Example: `import {createValidateFn} from '@mionjs/run-types';
interface Button { label: string; onClick?: () => void }
export const isButton = createValidateFn<Button>();`,
			NestedExample: `import {createValidateFn} from '@mionjs/run-types';
interface Toolbar { button: { label: string; onClick?: () => void } }
export const isToolbar = createValidateFn<Toolbar>();`,
		},
		{Code: CodeVLMethodDropped, Family: FamilyRunType, Level: LevelInfo, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Method `{method}` is silently not validated by `validate`: methods aren't data.",
			Summary:  "A method like `greet(): string`, or a function property like `onClick: () => void`, is not data. Validation skips it and still checks the rest of the type. To check its result, store that result in a data property.",
			Example: `import {createValidateFn} from '@mionjs/run-types';
interface User { name: string; greet(): string; }
export const isUser = createValidateFn<User>();`,
			NestedExample: `import {createValidateFn} from '@mionjs/run-types';
interface Account { user: { name: string; greet(): string } }
export const isAccount = createValidateFn<Account>();`,
		},
		{Code: CodeVLStaticDropped, Family: FamilyRunType, Level: LevelInfo, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Static member `{member}` is silently not validated by `validate`: statics aren't part of instance data.",
			Summary:  "Static members belong to the class, not its instances, and validation checks instance data only. The rest of the class is still checked.",
			Example: `import {createValidateFn} from '@mionjs/run-types';
class Config { static version = 1; name = ''; }
export const isConfig = createValidateFn<Config>();`,
			NestedExample: `import {createValidateFn} from '@mionjs/run-types';
class Config { static version = 1; name = ''; }
interface App { config: Config }
export const isApp = createValidateFn<App>();`,
		},
		{Code: CodeVLSymbolKeyedDropped, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Symbol-keyed property `{property}` is silently not validated by `validate`: symbol keys aren't JSON-representable.",
			Example: `import {createValidateFn} from '@mionjs/run-types';
const tag = Symbol('tag');
interface Item { id: string; [tag]: string }
export const isItem = createValidateFn<Item>();`,
			NestedExample: `import {createValidateFn} from '@mionjs/run-types';
const tag = Symbol('tag');
interface Item { id: string; [tag]: string }
interface Order { item: Item }
export const isOrder = createValidateFn<Order>();`,
			Summary: "JSON has string keys only, so validation skips a symbol-keyed property. Use a string key if the property holds real data.",
			Fix: `interface Item {
  id: string; // instead of [Symbol.for('id')]: string
}`,
		},
		{Code: CodeVLUnionMemberDropped, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Union member(s) of type `{type}` can't be represented as data: `validate` drops them, so the union is validated as its remaining members.",
			Summary:  "Validation drops union members with no data form (a symbol, a function, a `Promise`, or a built-in class that is not data), so `Date | symbol` validates as `Date`. A member holding only such values inside, like `symbol[]`, is dropped too. If no member has a data form, the whole type fails with `validate-all-members-skipped-root`.",
			Example: `import {createValidateFn} from '@mionjs/run-types';
export const isData = createValidateFn<Date | symbol>();`,
			NestedExample: `import {createValidateFn} from '@mionjs/run-types';
interface Event { at: Date | symbol }
export const isEvent = createValidateFn<Event>();`,
		},
		{Code: CodeVLNonSerializablePropDrop, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Property `{property}` {reason}, so it holds no data: `validate` drops it, so this property is silently not validated.",
			Summary:  "A property holding a symbol, a `Promise` or a built-in class with no data form (a typed array, `ArrayBuffer`, `URLSearchParams` and similar) is skipped, so `{ id: symbol }` validates as `{}`. The other properties are still checked. A value that holds only such values inside, like `symbol[]`, `Map<string, symbol>` or `{s: symbol}`, is dropped the same way, and the note says why. When every member is dropped, the whole type fails with `validate-all-members-skipped-root`.",
			Example: `import {createValidateFn} from '@mionjs/run-types';
interface Box { id: symbol; name: string; }
export const isBox = createValidateFn<Box>();`,
			NestedExample: `import {createValidateFn} from '@mionjs/run-types';
interface Shelf { box: { id: symbol; name: string } }
export const isShelf = createValidateFn<Shelf>();`,
		},
		{Code: CodeVEFunctionPropDropped, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Property `{property}` is a function: `validationErrors` does not handle function values, so this property is silently not checked.",
			Summary:  "Same as `validate-function-property-dropped`, for `createGetValidationErrorsFn`. A function holds no data, so the property is left out of the error report and the others are still checked. You see this for an optional function property or one in a union member. A required one reports `validation-errors-method-dropped`. Remove the property, or replace it with the data it would produce.",
			Example: `import {createGetValidationErrorsFn} from '@mionjs/run-types';
interface Button { label: string; onClick?: () => void }
export const getButtonErrors = createGetValidationErrorsFn<Button>();`,
			NestedExample: `import {createGetValidationErrorsFn} from '@mionjs/run-types';
interface Toolbar { button: { label: string; onClick?: () => void } }
export const getToolbarErrors = createGetValidationErrorsFn<Toolbar>();`,
		},
		{Code: CodeVEMethodDropped, Family: FamilyRunType, Level: LevelInfo, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Method `{method}` is silently not checked by `validationErrors`: methods aren't data.",
			Summary:  "Same as `validate-method-dropped`, for `createGetValidationErrorsFn`. A method like `greet(): string`, or a function property like `onClick: () => void`, is not data, so it is left out of the error report. To check its result, store that result in a data property.",
			Example: `import {createGetValidationErrorsFn} from '@mionjs/run-types';
interface User { name: string; greet(): string; }
export const errorsOf = createGetValidationErrorsFn<User>();`,
			NestedExample: `import {createGetValidationErrorsFn} from '@mionjs/run-types';
interface Account { user: { name: string; greet(): string } }
export const errorsOf = createGetValidationErrorsFn<Account>();`,
		},
		{Code: CodeVEStaticDropped, Family: FamilyRunType, Level: LevelInfo, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Static member `{member}` is silently not checked by `validationErrors`: statics aren't part of instance data.",
			Summary:  "Same as `validate-static-dropped`, for `createGetValidationErrorsFn`. Static members belong to the class, not its instances, so they are left out of the error report.",
			Example: `import {createGetValidationErrorsFn} from '@mionjs/run-types';
class Config { static version = 1; name = ''; }
export const errorsOf = createGetValidationErrorsFn<Config>();`,
			NestedExample: `import {createGetValidationErrorsFn} from '@mionjs/run-types';
class Config { static version = 1; name = ''; }
interface App { config: Config }
export const errorsOf = createGetValidationErrorsFn<App>();`,
		},
		{Code: CodeVESymbolKeyedDropped, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			// No Example, same reason as validate-symbol-key-dropped: the slot is not emitted today.
			Headline: "Symbol-keyed property `{property}` is silently not checked by `validationErrors`: symbol keys aren't JSON-representable.",
			Summary:  "Same as `validate-symbol-key-dropped`, for `createGetValidationErrorsFn`. JSON has string keys only, so a symbol-keyed property is left out of the error report. Use a string key if the property holds real data.",
			Fix: `interface Item {
  id: string; // instead of [Symbol.for('id')]: string
}`,
		},
		{Code: CodeVENonSerializablePropDrop, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Property `{property}` {reason}, so it holds no data: `validationErrors` drops it, so this property is silently not checked.",
			Summary:  "Same as `validate-non-data-property-dropped`, for `createGetValidationErrorsFn`. A property holding a symbol, a `Promise` or a built-in class with no data form (a typed array, `ArrayBuffer`, `URLSearchParams` and similar) is left out of the error report, and the other properties are still checked. A value that holds only such values inside, like `symbol[]`, `Map<string, symbol>` or `{s: symbol}`, is dropped the same way. When every member is dropped, the whole type fails with `validation-errors-all-members-skipped-root`.",
			Example: `import {createGetValidationErrorsFn} from '@mionjs/run-types';
interface Box { id: symbol; name: string; }
export const errorsOf = createGetValidationErrorsFn<Box>();`,
			NestedExample: `import {createGetValidationErrorsFn} from '@mionjs/run-types';
interface Shelf { box: { id: symbol; name: string } }
export const errorsOf = createGetValidationErrorsFn<Shelf>();`,
		},
		{Code: CodePJFunctionPropDropped, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Property `{property}` is a function: the JSON encoder does not handle function values, so this property is silently not encoded.",
			Summary:  "A function has no JSON form, so the encoder leaves this property out and encodes the rest as usual. This is expected: only data is encoded.",
		},
		{Code: CodePJMethodDropped, Family: FamilyRunType, Level: LevelInfo, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Method `{method}` is silently not encoded: methods aren't data.",
			Summary:  "Methods are not data, so the encoder leaves them out and still encodes the rest of the type. To encode a method's result, store it in a data property.",
		},
		{Code: CodePJStaticDropped, Family: FamilyRunType, Level: LevelInfo, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Static member `{member}` is silently not encoded: statics aren't part of instance data.",
			Summary:  "Static members belong to the class, not its instances, so the encoder leaves them out.",
		},
		{Code: CodePJSymbolKeyedDropped, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Symbol-keyed property `{property}` is silently not encoded: symbol keys aren't JSON-representable.",
			Summary:  "JSON only has string keys, so the encoder leaves out properties keyed by a symbol. Use a string key if you need the value encoded.",
			Fix: `interface Item {
  id: string; // not [Symbol.for('id')]: string
}`,
		},
		{Code: CodePJUnionMemberDropped, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Union member(s) of type `{type}` can't be represented as data: the JSON encoder drops them, so the union is encoded as its remaining members.",
			Summary:  "Symbols, functions, `Promise`, `RegExp` and standard library classes such as `URLSearchParams` or typed arrays have no JSON form, so the encoder drops them from the union: `Date | symbol` encodes as `Date`. A member holding only such values inside, like `symbol[]`, is dropped too. If every member is dropped, you get json-prepare-all-members-skipped-root instead, and the encoder always fails.",
		},
		{Code: CodePJNonSerializablePropDrop, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Property `{property}` {reason}, so it holds no data: the JSON encoder drops it, so this property is silently not encoded.",
			Summary:  "A property holding a symbol, a `Promise`, a `RegExp` or a standard library class such as a typed array, `ArrayBuffer`, `URLSearchParams` or `Intl.DateTimeFormat` has no JSON form, so the encoder drops it and leaves the rest of the object alone: `{a: symbol}` encodes as `{}`. A property holding only such values inside, like `symbol[]`, `Map<string, symbol>` or `{s: symbol}`, is dropped the same way, and the note says why. When every member is dropped, you get json-prepare-all-members-skipped-root instead, and the encoder always fails.",
		},
		{Code: CodePJSFunctionPropDropped, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Property `{property}` is a function: the JSON encoder does not handle function values, so this property is silently not encoded.",
			Summary:  "A function has no JSON form, so the encoder leaves this property out and encodes the rest as usual. This is expected: only data is encoded.",
		},
		{Code: CodePJSMethodDropped, Family: FamilyRunType, Level: LevelInfo, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Method `{method}` is silently not encoded: methods aren't data.",
			Summary:  "Methods are not data, so the encoder leaves them out and still encodes the rest of the type. To encode a method's result, store it in a data property.",
		},
		{Code: CodePJSStaticDropped, Family: FamilyRunType, Level: LevelInfo, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Static member `{member}` is silently not encoded: statics aren't part of instance data.",
			Summary:  "Static members belong to the class, not its instances, so the encoder leaves them out.",
		},
		{Code: CodePJSSymbolKeyedDropped, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Symbol-keyed property `{property}` is silently not encoded: symbol keys aren't JSON-representable.",
			Summary:  "JSON only has string keys, so the encoder leaves out properties keyed by a symbol. Use a string key if you need the value encoded.",
			Fix: `interface Item {
  id: string; // not [Symbol.for('id')]: string
}`,
		},
		{Code: CodePJSUnionMemberDropped, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Union member(s) of type `{type}` can't be represented as data: the JSON encoder drops them, so the union is encoded as its remaining members.",
			Summary:  "Symbols, functions, `Promise`, `RegExp` and standard library classes such as `URLSearchParams` or typed arrays have no JSON form, so the encoder drops them from the union: `Date | symbol` encodes as `Date`. A member holding only such values inside, like `symbol[]`, is dropped too. If every member is dropped, you get json-prepare-clone-all-members-skipped-root instead, and the encoder always fails.",
		},
		{Code: CodePJSNonSerializablePropDrop, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Property `{property}` {reason}, so it holds no data: the JSON encoder drops it, so this property is silently not encoded.",
			Summary:  "A property holding a symbol, a `Promise`, a `RegExp` or a standard library class such as a typed array, `ArrayBuffer`, `URLSearchParams` or `Intl.DateTimeFormat` has no JSON form, so the encoder drops it and leaves the rest of the object alone: `{a: symbol}` encodes as `{}`. A property holding only such values inside, like `symbol[]`, `Map<string, symbol>` or `{s: symbol}`, is dropped the same way, and the note says why. When every member is dropped, you get json-prepare-clone-all-members-skipped-root instead, and the encoder always fails.",
		},
		{Code: CodeRJFunctionPropDropped, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Property `{property}` is a function: the JSON decoder does not handle function values, so this property is silently not decoded.",
			Summary:  "A function has no JSON form, so the decoder leaves this property out and decodes the rest as usual. This is expected: only data is decoded.",
		},
		{Code: CodeRJMethodDropped, Family: FamilyRunType, Level: LevelInfo, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Method `{method}` is silently not decoded: methods aren't data.",
			Summary:  "Methods are not data, so the decoder leaves them out and still decodes the rest of the type. To decode a method's result, store it in a data property.",
		},
		{Code: CodeRJStaticDropped, Family: FamilyRunType, Level: LevelInfo, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Static member `{member}` is silently not decoded: statics aren't part of instance data.",
			Summary:  "Static members belong to the class, not its instances, so the decoder leaves them out.",
		},
		{Code: CodeRJSymbolKeyedDropped, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Symbol-keyed property `{property}` is silently not decoded: symbol keys aren't JSON-representable.",
			Summary:  "JSON only has string keys, so the decoder leaves out properties keyed by a symbol. Use a string key if you need the value decoded.",
			Fix: `interface Item {
  id: string; // not [Symbol.for('id')]: string
}`,
		},
		{Code: CodeRJUnionMemberDropped, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Union member(s) of type `{type}` can't be represented as data: the JSON decoder drops them, so the union is decoded as its remaining members.",
			Summary:  "Symbols, functions, `Promise`, `RegExp` and standard library classes such as `URLSearchParams` or typed arrays have no JSON form, so the decoder drops them from the union: `Date | symbol` decodes as `Date`. A member holding only such values inside, like `symbol[]`, is dropped too. If every member is dropped, you get json-restore-all-members-skipped-root instead, and the decoder always fails.",
		},
		{Code: CodeRJNonSerializablePropDrop, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Property `{property}` {reason}, so it holds no data: the JSON decoder drops it, so this property is silently not decoded.",
			Summary:  "A property holding a symbol, a `Promise`, a `RegExp` or a standard library class such as a typed array, `ArrayBuffer`, `URLSearchParams` or `Intl.DateTimeFormat` has no JSON form, so the decoder drops it and leaves the rest of the object alone: `{a: symbol}` decodes as `{}`. A property holding only such values inside, like `symbol[]`, `Map<string, symbol>` or `{s: symbol}`, is dropped the same way, and the note says why. When every member is dropped, you get json-restore-all-members-skipped-root instead, and the decoder always fails.",
		},
		{Code: CodeRUKMethodDropped, Family: FamilyRunType, Level: LevelInfo, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Method or accessor `{member}` is not copied: the copy keeps the input's prototype, so it still works.",
			Summary:  "A class copy keeps the input's prototype, so methods and get / set accessors still work without being copied. A function stored in a field (`onChange = () => ...`) is its own value and is shared instead (unknown-keys-function-shared). The constructor does not run on the copy.",
			Example: `import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
export class User { name = ''; greet(): string { return this.name; } }
export const removeUserKeys = createRemoveUnknownKeysFn<User>();`,
			NestedExample: `import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
export class User { name = ''; greet(): string { return this.name; } }
export const removeAccountKeys = createRemoveUnknownKeysFn<{user: User}>();`,
		},
		{Code: CodeRUKStaticDropped, Family: FamilyRunType, Level: LevelInfo, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "Static member `{member}` is not part of instance data: `removeUnknownKeys` skips it.",
			Summary:  "Static members belong to the class, not its instances, so the copy leaves them out.",
			Example: `import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
export class Config { static version = 1; name = ''; }
export const removeConfigKeys = createRemoveUnknownKeysFn<Config>();`,
			NestedExample: `import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
export class Config { static version = 1; name = ''; }
export const removeAppKeys = createRemoveUnknownKeysFn<{config: Config}>();`,
		},
		{Code: CodeRUKSharedAsAsked, Family: FamilyRunType, Level: LevelInfo, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "The value in {target} is shared with the input, as `sharedValues: 'share'` asks.",
			Summary:  "You passed `sharedValues: 'share'`, so a function or a value the copy cannot rebuild is shared with the input, as asked. This note is hidden unless you show all levels.",
			Example: `import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
interface Button { label: string; onClick: () => void }
export const removeButtonKeys = createRemoveUnknownKeysFn<Button>(undefined, {sharedValues: 'share'});`,
			NestedExample: `import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
interface Toolbar { button: { label: string; onClick: () => void } }
export const removeToolbarKeys = createRemoveUnknownKeysFn<Toolbar>(undefined, {sharedValues: 'share'});`,
		},
	} {
		Register(definition)
	}
	for _, definition := range []Definition{
		{Code: CodeRUKFunctionPropDropped, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "The function in {target} cannot be copied: the copy shares it with the input.",
			Summary:  "`removeUnknownKeys` never removes a declared key. A function cannot be copied, so the copy points to the same function as the input. Class methods stay on the prototype instead (unknown-keys-method-not-copied). A function type itself is shared the same way. Pass `sharedValues: 'share'` to say this is fine, or `'refuse'` to make it an error.",
			Example: `import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
interface Button { label: string; onClick: () => void }
export const removeButtonKeys = createRemoveUnknownKeysFn<Button>();`,
			NestedExample: `import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
interface Toolbar { button: { label: string; onClick: () => void } }
export const removeToolbarKeys = createRemoveUnknownKeysFn<Toolbar>();`,
		},
		{Code: CodeRUKNonSerializablePropDrop, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType child-position member dropped",
			Headline: "The value in {target} cannot be copied (a Promise, a RegExp or a built-in that is not data): the copy shares it with the input.",
			Summary:  "`removeUnknownKeys` never removes a declared property. A value it cannot copy, like a `Promise`, a `RegExp` or a built-in like `URLSearchParams`, is shared with the input, so a change through it shows on both. Pass `sharedValues: 'share'` to say this is fine, `'refuse'` to make it an error, or register `overrideRemoveUnknownKeys<T>()` to copy it yourself.",
			Example: `import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
interface Link { title: string; pattern: RegExp }
export const removeLinkKeys = createRemoveUnknownKeysFn<Link>();`,
			NestedExample: `import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
interface Page { link: { title: string; pattern: RegExp } }
export const removePageKeys = createRemoveUnknownKeysFn<Page>();`,
		},
	} {
		Register(definition)
	}

	// The removeUnknownKeys refusals keep one code at any depth: a nested trigger makes the whole function throw too.
	for _, definition := range []Definition{
		{Code: CodeRUKSymbolKeyedMember, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeGraph, Title: "removeUnknownKeys refuses a member it cannot copy",
			Headline: "Symbol-keyed {target} cannot be copied: the generated code cannot name your symbol, so the function always throws.",
			Summary:  "The copy is typed as your type, so it must have the symbol-keyed property too. The generated code cannot name a symbol from your code, and copying every symbol on the input would keep undeclared ones, so the function always throws. Use a string key, or a `[key: symbol]: V` index signature, whose keys are all copied. Symbol-keyed class methods are fine: they stay on the prototype.",
			Fix:      "interface Item { id: string; tag: string }",
			Example: `import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
const tag = Symbol('tag');
interface Item { id: string; [tag]: string }
export const removeItemKeys = createRemoveUnknownKeysFn<Item>();`,
			NestedExample: `import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
const tag = Symbol('tag');
interface Order { item: { id: string; [tag]: string } }
export const removeOrderKeys = createRemoveUnknownKeysFn<Order>();`,
		},
		{Code: CodeRUKPrivateFields, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeGraph, Title: "removeUnknownKeys refuses a member it cannot copy",
			Headline: "The {target} has `#private` fields, which only its constructor can create: a copy would break its methods, so the function always throws.",
			Summary:  "A class copy keeps the input's prototype but never runs the constructor, and only the constructor can create `#private` fields. A method reading one would throw on the copy, so the function always throws instead. Use TypeScript `private` instead of `#`, or register `overrideRemoveUnknownKeys<T>()` to build the copy yourself.",
			Fix:      `class Counter { private count = 0; }`,
			Example: `import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
export class Counter { #count = 0; label = ''; }
export const removeCounterKeys = createRemoveUnknownKeysFn<Counter>();`,
			NestedExample: `import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
export class Counter { #count = 0; label = ''; }
export const removePageKeys = createRemoveUnknownKeysFn<{counter: Counter}>();`,
		},
		{Code: CodeRUKSharedRefused, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeGraph, Title: "removeUnknownKeys refuses a member it cannot copy",
			Headline: "The value in {target} can only be shared with the input and `sharedValues: 'refuse'` is set, so the function always throws.",
			Summary:  "With `sharedValues: 'refuse'`, a value the copy cannot rebuild (a function, a `Promise`, a `RegExp` or a built-in like `URLSearchParams`) makes the function always throw instead of sharing it with the input. Remove the option to share it with a warning, or change the type.",
			Example: `import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
interface Button { label: string; onClick: () => void }
export const removeButtonKeys = createRemoveUnknownKeysFn<Button>(undefined, {sharedValues: 'refuse'});`,
			NestedExample: `import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
interface Toolbar { button: { label: string; onClick: () => void } }
export const removeToolbarKeys = createRemoveUnknownKeysFn<Toolbar>(undefined, {sharedValues: 'refuse'});`,
		},
	} {
		Register(definition)
	}

	// data-proto-property-dropped is the same child-position drop keyed on the NAME, and one code serves every family
	// because a member named `__proto__` cannot carry data on any road.
	Register(Definition{Code: CodeUnsafePropertyName, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "RunType member named `__proto__` dropped",
		Headline: "Property `{property}` can never be data and is dropped: the rest of the type still works.",
		Summary:  "A property named `__proto__` is left out of every generated function, anywhere in the type (nested objects, array items and Map values too). Setting that key changes the object's prototype instead of storing a value, so it never exists at runtime even though TypeScript accepts it. `prototype` and `constructor` are normal names and are kept. Rename the property to keep the data.",
		Fix:      `interface Settings { ok: number; parent: string }`,
		Example: `import {createValidateFn} from '@mionjs/run-types';
interface Settings { ok: number; __proto__: string }
export const isSettings = createValidateFn<Settings>();`,
		NestedExample: `import {createValidateFn} from '@mionjs/run-types';
interface Outer { inner: Map<string, { ok: number; __proto__: string }> }
export const isOuter = createValidateFn<Outer>();`,
	})

	Register(Definition{Code: CodeJsonSchemaRuleLeftOut, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "JSON Schema document is looser than the type",
		Headline: "The JSON Schema document leaves out a rule of {where}: {rule}. The document accepts values that break it.",
		Summary:  "mion cannot say this rule in the document, so another tool that checks values with it lets some wrong ones through. The usual causes are an object rule like `propertyNames` on an array, a union of objects where a `Date` and a `string` share a property name, a tuple with items after the rest item, and a type that is not data, like a symbol. Everything else in the document is still checked. Validate the value with `createValidateFn` too, or change the type.",
		Fix: `// each member its own property names
type Visit = {arrived: Date; guest: string} | {note: string; room: number};`,
		Example: `import {createJsonSchemaFn} from '@mionjs/run-types';
type Visit = {at: Date; guest: string} | {at: string; room: number};
export const visitSchema = createJsonSchemaFn<Visit>();`,
		NestedExample: `import {createJsonSchemaFn} from '@mionjs/run-types';
type Visit = {at: Date; guest: string} | {at: string; room: number};
interface Hotel { visits: Map<string, {last: Visit}> }
export const hotelSchema = createJsonSchemaFn<Hotel>();`,
	})

	// data-only-types-non-data is one code for every family: the resolver judges the site's type, not an emitted function.
	Register(Definition{Code: CodeOnlyDataTypesNonData, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeGraph, Title: "Type holds values that are not data (`onlyDataTypes`)",
		Headline: "{type} holds values that are not data: {positions}. `onlyDataTypes` refuses them instead of skipping them.",
		Summary:  "With `onlyDataTypes` on (the default), a type passed to a run-types function must be data all the way down. Everything `DataOnly<T>` leaves out is reported here: a property, method, index value, union arm, array, Set or Map item, or tuple slot holding a function, symbol, `Promise`, `RegExp`, binary data (`Uint8Array`, `SharedArrayBuffer`), a symbol key and `__proto__`. A platform class like `Error` or `Blob` is reported too: `DataOnly<T>` keeps unlisted classes by shape, but the generated code skips them. The generated function is the same as with the option off: those values are skipped. Make the member data, move it out of the type, or set `onlyDataTypes: false` to only skip such members.",
		Fix:      "interface User { name: string; avatar: number[] } // instead of avatar: Uint8Array",
		Example: `import {createValidateFn} from '@mionjs/run-types';
interface User { name: string; onSave: () => void }
export const isUser = createValidateFn<User>();`,
		NestedExample: `import {createValidateFn} from '@mionjs/run-types';
interface Team { members: Array<{ name: string; onSave: () => void }> }
export const isTeam = createValidateFn<Team>();`,
	})

	// One message text, two codes: a code has one Level, and the option decides whether the build stops.
	noValueHeadline := "{verdict}: {positions}. Validate refuses every such object and parse throws. Two joined types that disagree on a member also make it `never`."
	noValueSummary := "A required member typed `never` asks for a value that does not exist, so the object holding it cannot exist either. mion follows the type: validate answers `false`, parse throws, mocks throw. It is rarely meant, and often comes from two joined types that disagree: `{id: string} & {id: number}` makes `id` a `never`, and so does `{kind: 'a'} & {kind: 'b'}`. Remove the member, give the two types the same one, or write it optional: `id?: never` says the key must be absent. A union is fine while another of its members can have a value, and so is `Record<string, never>`, the empty object."
	noValueFix := "interface User { id: string; name?: never } // a key that must be absent"
	noValueExample := `import {createValidateFn} from '@mionjs/run-types';
type User = {id: string; name: string} & {id: number; age: number};
export const isUser = createValidateFn<User>();`
	noValueNestedExample := `import {createValidateFn} from '@mionjs/run-types';
type User = {id: string; name: string} & {id: number; age: number};
interface Team { members: User[] }
export const isTeam = createValidateFn<Team>();`
	Register(Definition{Code: CodeOnlyDataTypesNoValue, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeGraph, Title: "Type that no value can have (`onlyDataTypes`)",
		Headline: noValueHeadline, Summary: noValueSummary + " With `onlyDataTypes: false` this is a warning.", Fix: noValueFix, Example: noValueExample, NestedExample: noValueNestedExample})
	Register(Definition{Code: CodeTypeHasNoValue, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "Type that no value can have",
		Headline: noValueHeadline, Summary: noValueSummary + " With `onlyDataTypes` on (the default) this stops the build.", Fix: noValueFix, Example: noValueExample, NestedExample: noValueNestedExample})

	Register(Definition{Code: CodeObjectJoinedWithPrimitive, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeGraph, Title: "An object joined with a primitive",
		Headline: "{join}: no value is both. To brand a type, use members named `__…` (`{readonly __brand: 'Id'}`), symbol keys, or literal values only.",
		Summary:  "A type like `{a: string} & number` asks for a value that is an object and a primitive at once, and there is none. mion would check only the number and never look at `a`, so the build stops. A brand is allowed, because it only marks the type and holds no data: every member is named `__…`, is keyed by a symbol, or holds only literal values, also inside an object or a tuple (`number & {unit?: ['kg']}`). `string & {}` is allowed too. A brand of a library that follows none of these is refused as well: write your own brand, or use `TF.String<{}, 'Id'>`. If you meant two different values, use a union (`{a: string} | number`) or put the primitive in a member. A join inside a method or under a symbol key is not reported, because no function reads it.",
		Fix:      "type UserId = string & {readonly __brand: 'UserId'}; // a brand\ntype Input = {a: string} | number; // one or the other",
		Example: `import {createValidateFn} from '@mionjs/run-types';
type Weight = number & {unit: string};
export const isWeight = createValidateFn<Weight>();`,
		NestedExample: `import {createValidateFn} from '@mionjs/run-types';
type Weight = number & {unit: string};
interface Parcel { weight: Weight }
export const isParcel = createValidateFn<Parcel>();`,
	})

	Register(Definition{Code: CodeObjectJoinedWithBuiltin, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeGraph, Title: "An object joined with a built-in",
		Headline: "{join}: no JSON holds both. Keep the two in one object: `{date: Date; label: string}`. To brand a type, use members named `__…` (`{readonly __brand: 'Id'}`), symbol keys, or literal values only.",
		Summary:  "A `Date`, `URL`, `Map`, `Set`, `Temporal` type, list or tuple has one JSON form, and it has no place for more members: `Date & {name: string}` would lose `name`. `extends` follows the same rule as `&`, so `interface Meeting extends Date {name: string}` stops the build too. Two built-ins, such as `Date & Map<string, number>`, or two lists, such as `string[] & number[]`, have no common form either. A brand is allowed, because it only marks the type and holds no data: every member is named `__…`, is keyed by a symbol, or holds only literal values (`Date & {unit?: ['day']}`). An interface that adds nothing is the built-in itself. A literal value is not checked, so `string[] & {length: 3}` accepts any length. A class that extends a built-in always stops the build, also an empty one or one that extends `RegExp` or `Promise`: reading the JSON back would give a plain `Map`, not your class. Register both `serialize` and `deserialize` for it with `registerClassSerializer` and it builds. A class of a package that registers its own serializer builds after you lower this error for that call with `@mion-downgrade-error data-object-joined-with-builtin`, because mion cannot see a registration in compiled code. To keep the members, put both in one object. A join inside a method or under a symbol key is not reported, because no function reads it.",
		Fix:      "type Day = Date & {readonly __brand: 'Day'}; // a brand\ninterface Meeting { date: Date; name: string } // both kept",
		Example: `import {createValidateFn} from '@mionjs/run-types';
type Meeting = Date & {name: string};
export const isMeeting = createValidateFn<Meeting>();`,
		NestedExample: `import {createValidateFn} from '@mionjs/run-types';
type Meeting = Date & {name: string};
interface Week { meetings: Meeting[] }
export const isWeek = createValidateFn<Week>();`,
	})

	Register(Definition{Code: CodePartialOfBuiltin, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeGraph, Title: "`Partial` of a built-in",
		Headline: "{partial} makes the members of `{builtin}` optional, and only a whole one has a JSON form. Leave the built-in whole. If the value itself can be missing, make its property optional.",
		Summary:  "`Partial<Date>` is an object with every method of `Date`, each one optional. Such a value does not have to be a date, so mion cannot read or write it as one. The same goes for `URL`, `Map`, `Set`, a `Temporal` type, a branded list or tuple, and for a deep partial type of your own that reaches one of them: let it stop at the built-in. `Readonly` and `Required` are allowed, because the value is still a whole `Date`.",
		Fix:      "type Event = {at?: Date}; // the date can be missing\ntype DeepPartial<T> = T extends Date ? T : {[K in keyof T]?: DeepPartial<T[K]>}; // stops at a date",
		Example: `import {createValidateFn} from '@mionjs/run-types';
export const isDay = createValidateFn<Partial<Date>>();`,
		NestedExample: `import {createValidateFn} from '@mionjs/run-types';
interface Week { days: Partial<Date>[] }
export const isWeek = createValidateFn<Week>();`,
	})

	Register(Definition{Code: CodePatchedMemberDropped, Family: FamilyRunType, Level: LevelWarning, Scope: ScopeGraph, Title: "A member your code adds to a built-in",
		Headline: "Your code adds {members} to `{builtin}`, and no function writes, reads or checks it. Keep it in an object beside the value: `{date: Date; label: string}`.",
		Summary:  "A `declare global` block can add a member to a built-in, such as `interface Date {label: string}`. Every function still treats the value as a plain `Date`, so the JSON has the date and no `label`, and validate does not check it. You get one warning for each call that reads the built-in. An added method gives no warning, as methods are never data. Neither does a brand, or a member added by a package.",
		Fix:      "interface Meeting { date: Date; label: string } // instead of a member on every Date",
		Example: `import {createJsonEncoderFn} from '@mionjs/run-types';
declare global { interface Date { label: string } }
export const dateToJson = createJsonEncoderFn<Date>();`,
		NestedExample: `import {createJsonEncoderFn} from '@mionjs/run-types';
declare global { interface Date { label: string } }
interface Week { days: Date[] }
export const weekToJson = createJsonEncoderFn<Week>();`,
	})

	Register(Definition{Code: CodeEnumValueUnknown, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeGraph, Title: "An enum member has no value the build can check",
		Headline: "`{member}` {why}. Give it a plain number or text. Not your enum? Leave the member out: `Exclude<{enum}, {member}>`.",
		Summary:  "mion writes each enum value into the function it builds. `enum Size { Word = 'abc'.length }` gets its value only when the program runs, so there is nothing to write. The same goes for a value read from a call, from a `let`, or from a `const` with a written type (`const size: number = 7`): drop the `: number` and TypeScript knows it. A member that is `NaN` (`0 / 0`) is reported too, because `NaN` equals nothing, not even itself. The error shows at each call that uses the enum and points to the member. A `declare enum` member without a value is counted the way TypeScript counts: 0, 1, 2. If you lower this error to a warning, the function accepts only the members with a known value.",
		Fix:      "enum Size { Word = 3, One = 1 } // instead of Word = 'abc'.length",
		Example: `import {createValidateFn} from '@mionjs/run-types';
enum Size { Word = 'abc'.length, One = 1 }
export const isSize = createValidateFn<Size>();`,
		NestedExample: `import {createValidateFn} from '@mionjs/run-types';
enum Size { Word = 'abc'.length, One = 1 }
interface Shirt { size: Size }
export const isShirt = createValidateFn<Shirt>();`,
	})

	Register(Definition{Code: CodeJsonInfiniteValue, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeGraph, Title: "An infinite number has no JSON form",
		Headline: "{name} is `{value}`, which JSON writes as `null`, so it cannot be read back. {fix}",
		Summary:  "JSON has no way to write an infinite number. `JSON.stringify` turns it into `null`, and the other side gets `null` instead of the number. So the JSON encoder, decoder, `createJsonParseFn` and JSON schema of a type that names one stop the build. A number past the largest one, like `1e999`, is `Infinity`, and so is an enum member like `Big = 1 / 0`. The other functions of the type work: validate, `createParseFn`, mock and the rest. A plain `number` is fine, as validate refuses `Infinity` there. If you lower this error to a warning, the value is written as `null`.",
		Fix:      "type Limit = {max: number | 'none'}; // instead of {max: number | 1e999}\nenum Size { Small = 1, Big = 'big' } // instead of Big = 1 / 0",
		Example: `import {createJsonEncoderFn} from '@mionjs/run-types';
export const limitToJson = createJsonEncoderFn<1e999 | 'none'>();`,
		NestedExample: `import {createJsonEncoderFn} from '@mionjs/run-types';
enum Size { Small = 1, Big = 1 / 0 }
interface Shirt { size: Size }
export const shirtToJson = createJsonEncoderFn<Shirt>();`,
	})

	Register(Definition{Code: CodeKeyRulesConflict, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeGraph, Title: "Two key rules mion cannot tell apart",
		Headline: "{member}Keys `{first}` and `{second}` {why}, but their values differ: `{firstValue}` and `{secondValue}`. mion cannot tell which one such a key asks for. Write one rule whose value fits both, or two properties.",
		Summary:  "An object can have several key rules, one for `id-…` keys and one for the rest. A key that fits two rules must hold a value both take, as TypeScript asks. So mion asks the narrower value: when `id-…` keys hold `number | string` and `…-1` keys hold `number`, `id-1` must be a number. When neither value is the narrower one (`Date` and `string`), no value fits both and the build stops. The same holds for two keys mion checks in one and the same way, whatever their values: a case type (`Uppercase<string>`) and a brand (`string & {readonly __brand: 'Code'}`) check nothing of a key, so beside a `string` key both are read as any text. Rules no key can share are fine, like `a-…` beside `b-…`, a number beside `id-…`, or an email beside a uuid. Of two other formats, or a template beside a format, mion cannot tell, so it takes them as shared. Two rules with the same value are always fine. Such an object inside a method or under a symbol key is not reported, because no function reads it. With the error turned into a warning, a shared key follows one rule only: templates first, then formats, numbers and any text.",
		Fix:      "type Prices = {[key: `id-${string}`]: number; [key: string]: number | string}; // number fits both\ntype Codes = {[key: Uppercase<string>]: number; [key: string]: number}; // one value for both",
		Example: `import {createValidateFn} from '@mionjs/run-types';
type Prices = {[key: Uppercase<string>]: number; [key: string]: number | string};
export const isPrices = createValidateFn<Prices>();`,
		NestedExample: `import {createValidateFn} from '@mionjs/run-types';
type Prices = {[key: Uppercase<string>]: number; [key: string]: number | string};
interface Shop { prices: Prices }
export const isShop = createValidateFn<Shop>();`,
	})

	// data-only-depth-exceeded is always on: the returned `DataOnly<T>` type lists members the value will not have.
	Register(Definition{Code: CodeDataOnlyDepthExceeded, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeGraph, Title: "Values that are not data sit past the `DataOnly` depth limit",
		Headline: "{type} holds values that are not data {depth} or more levels deep: {positions}. `DataOnly<T>` stops removing them at that depth, so the returned type lists them.",
		Summary:  "Validate, parse, restore, JSON decode and Standard Schema functions return `DataOnly<T>`: your type without functions, symbols, promises and other values that are not data. To stay fast, `DataOnly<T>` only looks 12 levels deep, and keeps anything deeper as written. The generated code has no such limit: it skips those values at any depth. So past the limit the type promises members the value will not have. This error names them, whatever `onlyDataTypes` says. A recursive type is checked once, at the first level it appears. `Error`, `Blob` and other platform classes are never named: `DataOnly<T>` keeps them at every depth. Raise the limit for one call with the `dataOnlyDepth` option (up to 20), make the member data, or flatten the type. The generated code stays the same.",
		Fix:      "const isTree = createValidateFn<Tree, 16>(undefined, {dataOnlyDepth: 16});",
		Example: `import {createValidateFn} from '@mionjs/run-types';
interface Deep { a: { b: { c: { d: { e: { f: { g: { h: { i: { j: { k: { l: { onSave: () => void } } } } } } } } } } } } }
export const isDeep = createValidateFn<Deep>();`,
		NestedExample: `import {createValidateFn} from '@mionjs/run-types';
interface Deep { a: { b: { c: { d: { e: { f: { g: { h: { i: { j: { k: { l: { onSave: () => void } } } } } } } } } } } } }
interface Outer { inner: Deep }
export const isOuter = createValidateFn<Outer>();`,
	})

	Register(Definition{Code: CodeDataOnlyDepthOutOfRange, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeNotSource, Title: "`dataOnlyDepth` out of range",
		Headline: "`dataOnlyDepth: {value}` is not a whole number from 1 to {max}.",
		Summary:  "`dataOnlyDepth` sets how many levels `DataOnly<T>` removes values that are not data through. It takes a whole number from 1 to 20; the default is 12. Deeper limits make type checking slower.",
		Fix:      "createValidateFn<Tree, 16>(undefined, {dataOnlyDepth: 16});",
		Example: `import {createValidateFn} from '@mionjs/run-types';
interface User { name: string }
// @ts-expect-error 25 is past the limit
export const isUser = createValidateFn<User>(undefined, {dataOnlyDepth: 25});`,
	})

	// Root any/unknown noop validators are LevelInfo: the author wrote `any`, so accepting everything was asked for.
	// A type that BECAME any through a failed name, import or lib is the RuntimeError (marker-any-from-unresolved-*, marker-temporal-lib-missing, config-lib-missing-base).
	// The user is told because no schema is enforced, not because it is wrong.
	Register(Definition{Code: CodeVERootAnyUnknown, Family: FamilyRunType, Level: LevelInfo, Scope: ScopeRoot, Title: "validationErrors root any/unknown: identity fallback",
		Headline: "`validationErrors` on `any` / `unknown` always returns an empty error array: nothing is checked.",
		Summary:  "Same as `validate-any-accepts-all`, for `createGetValidationErrorsFn`. `any` and `unknown` have nothing to check, so the error list is always empty. Narrow the type to the shape you expect.",
		Fix:      "const errorsOf = createGetValidationErrorsFn<User>(); // instead of <unknown>",
		Example: `import {createGetValidationErrorsFn} from '@mionjs/run-types';
export const errorsOf = createGetValidationErrorsFn<unknown>();`,
	})
	Register(Definition{Code: CodeVLRootAnyUnknown, Family: FamilyRunType, Level: LevelInfo, Scope: ScopeRoot, Title: "validate root any/unknown: identity fallback",
		Headline: "`validate` on `any` / `unknown` always returns true: the validator accepts every value.",
		Summary:  "`any` and `unknown` have no shape to check, so the validator accepts every value, including ones you meant to reject. Narrow the type to the shape you expect.",
		Fix:      `const isUser = createValidateFn<User>(); // instead of <unknown>`,
		Example: `import {createValidateFn} from '@mionjs/run-types';
export const isAnything = createValidateFn<unknown>();`,
	})

	// A format is checked wherever it sits (ScopeGraph); the missing-runtime code is about the host, hence ScopeNotSource.
	Register(Definition{Code: CodeFMTSampleMismatch, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeGraph, Title: "format mockSample does not match pattern",
		Headline: "TypeFormat mockSample \"{sample}\" does not match its pattern /{pattern}/; fix the sample or the pattern.",
		Summary:  "A `mockSample` does not match its `pattern` (checked with the same regex your validator uses), so mock data built from it would fail validation. Change the sample or the pattern so they agree.",
		Fix:      "type Slug = String<{pattern: {source: '^[a-z]+$'; mockSamples: ['abc', 'xyz']}}>;",
	})
	Register(Definition{Code: CodeFMTInvalidParams, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeGraph, Title: "invalid type-format params",
		Headline: "Invalid type-format params: {reason}",
		Summary:  "A format's settings break one of its rules. The message names the rule, for example `length` used with `minLength` or `maxLength`, `maxLength` below `minLength`, more than 100 `allowedValues`, `mockSamples` of the wrong type, or a `pattern` that is not a valid JavaScript regex. A string format takes only one of `pattern`, `allowedChars`, `disallowedChars`, `allowedValues` or `disallowedValues`, and `disallowedChars` or `disallowedValues` need `mockSamples` or a `generator`. Two different formats on one value (`TF.Email & TF.String<{maxLength: 20}>`) and one param with two values (`TF.Number<{min: 5}> & TF.Number<{min: 8}>`) are refused: put every param in one format, `TF.Email<{maxLength: 20}>`. Each param needs one exact value, so `{min: number}`, `{max: 1 | 2}` and `{max?: 5}` are refused too: write the value, or `undefined` for no limit. An unknown param (`{maxLenght: 5}`) and options a builder does not take (`TF.int8({min: 1})`) are refused too. A format cannot sit inside a template or a case type (`x-${TF.Email}`, `Uppercase<TF.Email>`), because mion cannot check a part of a text: leave it out, or give it a field of its own. A fixed value must fit the format joined to it, so `'abc' & TF.String<{maxLength: 2}>` and `'ABC' & TF.Lowercase` are refused. So is a `transform` beside a plain member of a union (`TF.Lowercase | string`), because the plain member takes every text. `minContains` and `maxContains` need `contains`, and `contains` needs a type an entry can have, or `minContains: 0`, so `TF.FormattedArray<string[], {contains: number}>` is refused. A `TF.FormatBrand` with your own name takes any param. Change the settings the message names.",
	})
	Register(Definition{Code: CodeFMTSampleBounds, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeGraph, Title: "format mockSample violates a sibling constraint",
		Headline: "TypeFormat mockSample violates a sibling constraint: {reason}",
		Summary:  "A `mockSample` breaks another setting of the same format: `length`, `minLength`, `maxLength`, `allowedChars`, `disallowedChars` or `disallowedValues`. Or the `transform` of the format turns it into a value the format refuses, such as `'  x  '` with `trim` and `minLength: 3`. Mock data would then be invalid, or `createMockDataFn` would drop every sample and throw. Lengths count code points, the same as the validator: `💩` is one. Change the sample or relax the setting.",
		Fix:      "type B = String<{minLength: 1; pattern: {source: '^b+$'; mockSamples: ['b', 'bb']}}>;",
	})
	Register(Definition{Code: CodeFMTMissingJsRuntime, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeNotSource, Title: "format checks need a JS runtime and none was found",
		Headline: "TypeFormat {check} cannot be checked: {reason}; this check requires a JavaScript runtime; install one or pass --js-runtime.",
		Summary:  "mion checks each `pattern` on a real JavaScript engine (that it compiles and that its `mockSamples` match), and each sample of a format with a `transform`, and no JavaScript runtime could be started. Install node or bun (both found on your PATH), or point `--js-runtime` or `MION_JS_RUNTIME` at another runtime such as deno. Projects with neither never need this.",
	})
	Register(Definition{Code: CodeFMTSampleGenFailed, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeGraph, Title: "format pattern mockSamples could not be auto-generated",
		Headline: "Cannot auto-generate mockSamples for pattern /{pattern}/: {reason}; declare mockSamples explicitly.",
		Summary:  "A `pattern` with no `mockSamples` gets samples generated at build time, and none came out. Either generation is off (`patternSampleCount` is 0), the pattern uses something the generator cannot handle (usually a lookaround), or all `patternSampleCount` times `patternSampleRetries` tries failed the pattern or its length limits. Declare `mockSamples` yourself (they are still checked against the pattern), or set `patternSampleCount` above 0 and raise `patternSampleRetries` for a heavily constrained pattern.",
		Fix:      "type Y = String<{pattern: {source: '(?<=x)y'; mockSamples: ['xy']}}>;",
	})
	Register(Definition{Code: CodeFMTSampleConflict, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeGraph, Title: "two sites declare different mockSamples for one shared format entry",
		Headline: "Two sites share one cache entry for format `{format}` but declare different mockSamples: `{samples}` here vs `{otherSamples}` at {otherSite}. Make the pools identical, or declare one and leave the other out.",
		Summary:  "Two formats that differ only in their `mockSamples` share one validator entry, which keeps only one sample list. Which list wins would depend on the order your code is read, so the build stops. Use the same `mockSamples` in both, or declare them in one and leave them out of the other. If the two types really differ, give them a different pattern, bound or brand.",
		Fix: `type A = String<{maxLength: 5; mockSamples: ['aaa']}>;
type B = String<{maxLength: 5; mockSamples: ['aaa']}>; // same samples
// or leave them out: type B = String<{maxLength: 5}>;`,
	})
	Register(Definition{Code: CodeFMTPatternTimeout, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeGraph, Transient: true, Title: "format pattern evaluation timed out",
		Headline: "TypeFormat {check} could not be evaluated in time: {reason}; the build was not able to check it.",
		Summary:  "Each `mockSample` runs through your pattern with a time limit, and this one ran out of time even on a longer retry. Either the pattern backtracks without end (nested repeats such as `(a+)+` on a long input are the usual cause), or the machine was too busy. The next build checks again, so a one-off slowdown clears by itself. If it keeps failing on an idle machine, rewrite the pattern without nested repeats, or shorten the sample it times out on.",
	})
	Register(Definition{Code: CodeFMTPatternUnsafe, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeGraph, Title: "format pattern can be made to backtrack exponentially",
		Headline: "TypeFormat pattern /{pattern}/ can be made to backtrack exponentially: {reason} (`{input}`); a crafted input would hang the validator.",
		Summary:  "The `pattern` can match the same text in more than one way, and JavaScript tries every way before it gives up, so a few dozen almost-matching characters can hang your validator. Make each repeat match one way only, usually by giving the repeated part a boundary the rest cannot match. If the pattern is safe and the check is wrong, add `unsafePattern: true` to the pattern.",
		Fix: `type Words = String<{pattern: {source: '^\\w+(?:\\s\\w+)*$'}}>;
// only if the check is wrong:
type Safe = String<{pattern: {source: '...'; unsafePattern: true}}>;`,
	})
	Register(Definition{Code: CodeFMTPatternUnreadable, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeGraph, Title: "format pattern is a value the build cannot read",
		Headline: "TypeFormat pattern `{pattern}` is a value the build cannot read, so the validator would not check it.",
		Summary:  "The build reads a `pattern` from its type. A RegExp value, or a const typed as plain `FormatPattern`, keeps no source in its type, and a `.d.ts` keeps only the type. The validator would then not check the pattern at all. Use a `registerFormatPattern` const without a type annotation, or write the source as a literal.",
		Fix: `const sku = registerFormatPattern({source: '^[A-Z]{3}-[0-9]{4}$'});
type Sku = String<{pattern: typeof sku}>;
// or
type Sku = String<{pattern: {source: '^[A-Z]{3}-[0-9]{4}$'}}>;`,
		Example: `import {createValidateFn} from '@mionjs/run-types';
import * as TF from '@mionjs/run-types/formats';
declare const sku: {readonly source: string};
export const isSku = createValidateFn<TF.String<{pattern: typeof sku}>>();`,
		NestedExample: `import {createValidateFn} from '@mionjs/run-types';
import * as TF from '@mionjs/run-types/formats';
declare const sku: {readonly source: string};
export const isOrder = createValidateFn<{item: {sku: TF.String<{pattern: typeof sku}>}}>();`,
	})
	Register(Definition{Code: CodeFMTGeneratorInvalid, Family: FamilyRunType, Level: LevelDevError, Scope: ScopeGraph, Title: "mock generator cannot produce a value the format accepts",
		Headline: "TypeFormat mock generator `{generator}` cannot mock this format: {reason}",
		Summary:  "A `generator` picks realistic mock values, so it must be one generator name and not sit next to `allowedValues`, `contentMediaType` or `isRegex`, which already decide the value or that no generated value meets (beside `mockSamples` the types refuse it). The mock fits each value to the format: it pads or cuts it to the length limits and replaces a char `allowedChars`, `disallowedChars` or a preset like `Alpha` rejects. So the build only fails when that leaves nothing to build from, like `length: 0` with `allowedChars`. The message names the problem.",
		Fix:      "type LastName = TF.String<{maxLength: 40; generator: 'lastName'}>;",
		Example: `import {createValidateFn} from '@mionjs/run-types';
import * as TF from '@mionjs/run-types/formats';
export const isCode = createValidateFn<TF.String<{allowedValues: {val: ['Lee']}; generator: 'lastName'}>>();`,
		NestedExample: `import {createValidateFn} from '@mionjs/run-types';
import * as TF from '@mionjs/run-types/formats';
export const isUser = createValidateFn<{user: {name: TF.String<{allowedValues: {val: ['Lee']}; generator: 'lastName'}>}}>();`,
	})
}
