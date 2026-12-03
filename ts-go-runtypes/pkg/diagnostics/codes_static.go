package diagnostics

// Static build codes (emitMode static): a static build writes plain, fully typed functions for a TypeScript to
// native compiler, and refuses what has no fully typed form. Each is LevelError: nothing is written for the thing,
// and they fire only in emitMode static, so their examples carry ExampleEmitMode.
const (
	CodeDataStaticUntyped                = "data-static-untyped"
	CodeDataStaticTupleLayout            = "data-static-tuple-layout"
	CodeDataStaticUnionOverlap           = "data-static-union-overlap"
	CodeDataStaticClassInstance          = "data-static-class-instance"
	CodeDataStaticNoWire                 = "data-static-no-wire"
	CodeMarkerStaticTypeNotPrintable     = "marker-static-type-not-printable"
	CodeJsonPrepareStaticStrategy        = "json-prepare-static-strategy"
	CodeJsonRestoreStaticStrategy        = "json-restore-static-strategy"
	CodeJsonPrepareStaticClassSerializer = "json-prepare-static-class-serializer"
	CodeUnknownKeysStaticStrict          = "unknown-keys-static-strict"
	CodeMarkerStaticCircularGuard        = "marker-static-circular-guard"
	CodePurefnStaticUntyped              = "purefn-static-untyped"
	CodeOverrideStaticUnsupported        = "override-static-unsupported"
	CodeMarkerStaticWrapperSlot          = "marker-static-wrapper-slot"
	CodeMarkerStaticReflection           = "marker-static-reflection"
	CodeMarkerStaticEntryMissing         = "marker-static-entry-missing"
)

// staticEmitMode is the emit mode every static code's examples build in.
const staticEmitMode = "static"

func init() {
	Register(Definition{
		Code:            CodeDataStaticUntyped,
		Family:          FamilyRunType,
		Level:           LevelError,
		Scope:           ScopeGraph,
		Title:           "A static build needs a real type: `any`, `unknown`, `object` or `{}` is refused",
		Headline:        "`{path}` is typed `any`, `unknown`, `object` or `{}`: a static build needs a real type here.",
		Summary:         "A static build compiles every value to native code, so every value needs a known shape. A member typed `any`, `unknown`, `object` or `{}` has none. Other emit modes accept it as data; a static build stops.",
		Fix:             "interface User {name: string; meta: {source: string}}",
		Example:         "import {createValidateFn} from '@mionjs/run-types';\ninterface User {name: string; meta: unknown}\nexport const isUser = createValidateFn<User>();",
		NestedExample:   "import {createValidateFn} from '@mionjs/run-types';\ninterface User {name: string; profile: {meta: unknown}}\nexport const isUser = createValidateFn<User>();",
		ExampleEmitMode: staticEmitMode,
	})
	Register(Definition{
		Code:            CodeDataStaticTupleLayout,
		Family:          FamilyRunType,
		Level:           LevelError,
		Scope:           ScopeGraph,
		Title:           "A static build refuses a tuple with an optional or rest slot as data",
		Headline:        "`{path}` is a tuple with an optional or rest slot: a static build cannot hold it as a value.",
		Summary:         "A native build cannot hold a tuple whose length changes as a value. Only a route's own params may have optional or rest slots. A rest tuple whose slots all have one type is fine: it is an array.",
		Fix:             "interface Point {x: number; y: number; label?: string}",
		Example:         "import {createValidateFn} from '@mionjs/run-types';\ntype Point = [number, number, string?];\nexport const isPoint = createValidateFn<Point>();",
		NestedExample:   "import {createValidateFn} from '@mionjs/run-types';\ninterface Shape {point: [number, number, string?]}\nexport const isShape = createValidateFn<Shape>();",
		ExampleEmitMode: staticEmitMode,
	})
	Register(Definition{
		Code:            CodeDataStaticUnionOverlap,
		Family:          FamilyRunType,
		Level:           LevelError,
		Scope:           ScopeGraph,
		Title:           "A static build refuses two object shapes in one union payload",
		Headline:        "`{path}` needs two object shapes in one JSON payload: a static build cannot parse it to one typed layout.",
		Summary:         "In JSON, this union sends two different object shapes in the same slot. A static build parses each slot into one typed layout, so it cannot tell the two apart. Object literal members are fine: they travel as one merged object.",
		Fix:             "type Item = {kind: 'a'; a: string} | {kind: 'b'; b: number} | Date;",
		Example:         "import {createJsonDecoderFn} from '@mionjs/run-types';\nclass Pet {name = '';}\ntype Item = Pet | {a: string} | Date;\nexport const decodeItem = createJsonDecoderFn<Item>();",
		NestedExample:   "import {createJsonDecoderFn} from '@mionjs/run-types';\nclass Pet {name = '';}\ninterface Box {item: Pet | {a: string} | Date}\nexport const decodeBox = createJsonDecoderFn<Box>();",
		ExampleEmitMode: staticEmitMode,
	})
	Register(Definition{
		Code:            CodeDataStaticClassInstance,
		Family:          FamilyRunType,
		Level:           LevelError,
		Scope:           ScopeGraph,
		Title:           "A static build refuses a user class as data",
		Headline:        "`{path}` is the class `{name}`: a static build takes data as interfaces or object types, not class instances.",
		Summary:         "Native code cannot hand a class instance to a function typed with a plain object, and a parsed body is never a class instance. mion's own classes (`RpcError`, `FatalError`, `HeadersSubset`) and the built in ones with a JSON form (`Date`, `URL`, `Map`, `Set`, Temporal) are fine.",
		Fix:             "interface Account {id: number; opened: Date}",
		Example:         "import {createValidateFn} from '@mionjs/run-types';\nclass Account {id = 0;}\nexport const isAccount = createValidateFn<Account>();",
		NestedExample:   "import {createValidateFn} from '@mionjs/run-types';\nclass Account {id = 0;}\ninterface User {account: Account}\nexport const isUser = createValidateFn<User>();",
		ExampleEmitMode: staticEmitMode,
	})
	Register(Definition{
		Code:            CodeDataStaticNoWire,
		Family:          FamilyRunType,
		Level:           LevelError,
		Scope:           ScopeRoot,
		Title:           "A static build refuses a type with no JSON form",
		Headline:        "This type has no JSON form: a static build writes no JSON function for it, even when its own error is silenced.",
		Summary:         "A JSON function was asked for a type that is not data (a function, a symbol, `never`). The type's own error already says why. In other emit modes that error can be silenced and the function throws when called; a static build has no such function, so it stops.",
		Fix:             "export const encode = createJsonEncoderFn<{name: string}>();",
		Example:         "import {createJsonEncoderFn} from '@mionjs/run-types';\nexport const encode = createJsonEncoderFn<() => void>();",
		ExampleEmitMode: staticEmitMode,
	})
	Register(Definition{
		Code:     CodeMarkerStaticTypeNotPrintable,
		Family:   FamilyMarker,
		Level:    LevelError,
		Scope:    ScopeGraph,
		Title:    "A static build could not spell this type",
		Headline: "The type at `{path}` cannot be written as a TypeScript type for the static build.",
		Summary:  "A static build writes every type a function takes and returns. This one could not be spelled, so its functions would not type check. Name the member, or give it a plainer type.",
	})
	Register(Definition{
		Code:            CodeJsonPrepareStaticStrategy,
		Family:          FamilyRunType,
		Level:           LevelError,
		Scope:           ScopeGraph,
		Title:           "A static build refuses the `mutate` and `compact` JSON encoders",
		Headline:        "The `{strategy}` JSON encoder changes this value in a way a static build cannot type: use the `clone` strategy.",
		Summary:         "`mutate` changes a member's type in place (a `Date` becomes a `string`), which a typed record cannot hold. The `compact` wire has no printed type. A static build writes only the `clone` encoder. A type where the encoder has nothing to change is still fine.",
		Fix:             "export const encode = createJsonEncoderFn<User>({strategy: 'clone'});",
		Example:         "import {createJsonEncoderFn} from '@mionjs/run-types';\ninterface User {createdAt: Date}\nexport const encode = createJsonEncoderFn<User>({strategy: 'mutate'});",
		NestedExample:   "import {createJsonEncoderFn} from '@mionjs/run-types';\ninterface User {profile: {createdAt: Date}}\nexport const encode = createJsonEncoderFn<User>({strategy: 'mutate'});",
		ExampleEmitMode: staticEmitMode,
	})
	Register(Definition{
		Code:            CodeJsonRestoreStaticStrategy,
		Family:          FamilyRunType,
		Level:           LevelError,
		Scope:           ScopeGraph,
		Title:           "A static build refuses the `mutate` and `compact` JSON decoders",
		Headline:        "The `{strategy}` JSON decoder changes this value in a way a static build cannot type: use the `clone` strategy.",
		Summary:         "`mutate` writes a restored value back into the parsed object, which changes a member's type in place. The `compact` wire has no printed type. A static build writes only the `clone` decoder. A type where the decoder has nothing to change is still fine.",
		Fix:             "export const decode = createJsonDecoderFn<User>({strategy: 'clone'});",
		Example:         "import {createJsonDecoderFn} from '@mionjs/run-types';\ninterface User {createdAt: Date}\nexport const decode = createJsonDecoderFn<User>({strategy: 'mutate'});",
		NestedExample:   "import {createJsonDecoderFn} from '@mionjs/run-types';\ninterface User {profile: {createdAt: Date}}\nexport const decode = createJsonDecoderFn<User>({strategy: 'mutate'});",
		ExampleEmitMode: staticEmitMode,
	})
	Register(Definition{
		Code:     CodeJsonPrepareStaticClassSerializer,
		Family:   FamilyRunType,
		Level:    LevelError,
		Scope:    ScopeNotSource,
		Title:    "A static build refuses a class serializer",
		Headline: "This class serializer has a custom `serialize`, or a handler the build cannot read: a static build refuses it.",
		Summary:  "A static build takes data as plain typed objects, and a class travels by its data members only. A custom `serialize` (or a handler that is not an object literal) changes the JSON in a way no printed type describes.",
		Fix:      "registerClassSerializer(Account, {deserialize: (data) => new Account(data.id)});",
	})
	Register(Definition{
		Code:            CodeUnknownKeysStaticStrict,
		Family:          FamilyRunType,
		Level:           LevelError,
		Scope:           ScopeGraph,
		Title:           "A static build refuses `checkUnknowns` over an object with declared keys",
		Headline:        "`checkUnknowns` lists the undeclared keys of `{path}`: a static build cannot read those from a typed object.",
		Summary:         "Listing the keys an object type does not declare means reading the value without its type, which native code cannot do. The clone JSON decoder already drops undeclared keys, so a decoded value never has any.",
		Fix:             "export const isUser = createValidateFn<User>();",
		Example:         "import {createValidateFn} from '@mionjs/run-types';\ninterface User {name: string}\nexport const isUser = createValidateFn<User>(undefined, {checkUnknowns: true});",
		NestedExample:   "import {createValidateFn} from '@mionjs/run-types';\ninterface User {profile: {name: string}}\nexport const isUser = createValidateFn<User>(undefined, {checkUnknowns: true});",
		ExampleEmitMode: staticEmitMode,
	})
	Register(Definition{
		Code:            CodeMarkerStaticCircularGuard,
		Family:          FamilyMarker,
		Level:           LevelError,
		Scope:           ScopeNotSource,
		Title:           "A static build refuses `rejectCircularRefs`",
		Headline:        "`rejectCircularRefs` walks the value without its type: a static build refuses it.",
		Summary:         "The cycle guard reads any value by a fixed path, with no type. A value parsed from JSON can never hold a cycle, so a static build loses nothing on the request path. Drop the option.",
		Fix:             "export const isNode = createValidateFn<TreeNode>();",
		Example:         "import {createValidateFn} from '@mionjs/run-types';\ninterface TreeNode {children: TreeNode[]}\nexport const isNode = createValidateFn<TreeNode>(undefined, {rejectCircularRefs: true});",
		ExampleEmitMode: staticEmitMode,
	})
	Register(Definition{
		Code:     CodePurefnStaticUntyped,
		Family:   FamilyPureFn,
		Level:    LevelError,
		Scope:    ScopeNotSource,
		Title:    "A static build needs a fully typed pure function",
		Headline: "Pure function `{name}` is not fully typed: {reason}.",
		Summary:  "A static build writes each pure function with its own types. Every parameter and the result need an annotation, and the annotations may name only primitives, built in types (`Date`, `RegExp`, `Map`, arrays) and the types of `@mionjs/run-types/static`. Generated code never imports your own types, and there is no `any`.",
		Fix:      "registerPureFn((text: string): string => text.toUpperCase());",
	})
	Register(Definition{
		Code:     CodeOverrideStaticUnsupported,
		Family:   FamilyMarker,
		Level:    LevelError,
		Scope:    ScopeNotSource,
		Title:    "A static build refuses `overrideX<T>()`",
		Headline: "`overrideX<T>()` is not supported in a static build: remove the override.",
		Summary:  "An override is typed with your own type names, which generated code never imports, and adapting it to the generated signature would need a cast through `unknown`. A static build refuses every override, a JSON one included.",
		Fix:      "// build this file without emitMode static, or drop the override",
	})
	Register(Definition{
		Code:            CodeMarkerStaticWrapperSlot,
		Family:          FamilyMarker,
		Level:           LevelError,
		Scope:           ScopeNotSource,
		Title:           "A static build fills no marker slot of a wrapper function",
		Headline:        "`{callee}` takes generated functions through a marker slot, and a static build fills none: call the `createX` factory directly.",
		Summary:         "A static build replaces each `createX` call with the function itself. A wrapper that takes the generated functions through an `InjectTypeFnArgs` slot would get `undefined`. Only mion's own route helpers are listed for the static router.",
		Fix:             "const isUser = createValidateFn<User>();",
		Example:         "import {createValidateFn} from '@mionjs/run-types';\nimport type {InjectTypeFnArgs} from '@mionjs/run-types';\nfunction check<T>(value: T, fns?: InjectTypeFnArgs<T, typeof createValidateFn>): boolean {return !!fns && !!value;}\nexport const ok = check<string>('a');",
		ExampleEmitMode: staticEmitMode,
	})
	Register(Definition{
		Code:            CodeMarkerStaticReflection,
		Family:          FamilyMarker,
		Level:           LevelError,
		Scope:           ScopeNotSource,
		Title:           "A static build refuses `getRunType`",
		Headline:        "`getRunType` reads the reflection graph, which needs the run time cache: a static build refuses it.",
		Summary:         "A static build writes no reflection cache. Read the type id with `getRunTypeId`, or build this file in another emit mode.",
		Fix:             "const id = getRunTypeId<User>();",
		Example:         "import {getRunType} from '@mionjs/run-types';\ninterface User {name: string}\nexport const userType = getRunType<User>();",
		ExampleEmitMode: staticEmitMode,
	})
	Register(Definition{
		Code:     CodeMarkerStaticEntryMissing,
		Family:   FamilyMarker,
		Level:    LevelError,
		Scope:    ScopeRoot,
		Title:    "A static build has no function for a demanded entry",
		Headline: "The function `{entry}` was not built: a static build has no run time fallback.",
		Summary:  "Another error dropped this function; that error says why. Other emit modes fall back to a function that accepts everything, a static build stops.",
	})
}
