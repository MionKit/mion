// Home for every RT-backed factory exported by this package. Each `createXxx<T>()` is a thin wrapper
// over the private `createRTFunction` generic; only the identity fallback and return type vary per
// family. The rtUtils singleton is the only cache; entries arrive as per-entry virtual module tuples
// injected at each call site (see runtypes/entryTuple.ts).

import {isRunTypeValue} from './runtypes/rtUtils.ts';
import {resolveEntryTupleFn} from './runtypes/entryTuple.ts';
import type {AnyFn, RunType} from './runtypes/types.ts';
import type {DataOnly, DataOnlyDefaultDepth, DataOnlyDepth} from './runtypes/dataOnly.ts';
import type {JSONShape} from './runtypes/jsonShape.ts';
// One-way (erased) type edge: formatErrors.ts imports TypeFormatError back
// from here, and both sides are `import type`.
import type {FormatErrorsOf} from './runtypes/formatErrors.ts';
import type {CompTimeFnArgs, InjectTypeFnArgs} from './index.ts';

// =============================================================================
// Type definitions
// =============================================================================

/** How many levels the returned `DataOnly<T>` strips non-data through: 1 to 20, default 12. Non-data deeper than that
 *  stops the build (data-only-depth-exceeded). COMPILE-TIME, diagnostics only: the generated code is the same at any
 *  depth. TypeScript cannot infer it next to an explicit `T`, so a static call names it twice,
 *  `createValidateFn<User, 14>(undefined, {dataOnlyDepth: 14})`, or as the type argument alone. **/
export interface DataOnlyDepthOption<D extends DataOnlyDepth = DataOnlyDepth> {
  dataOnlyDepth?: D;
}

/** Subset of the RunTypeOptions that parameterises the generated `validate` / `getValidationErrors`
 *  validators (NOT a property of the type itself). Pass an OBJECT LITERAL at the call site: the
 *  Go-side marker scanner reads the values at build time and routes the call to a per-option variant
 *  of the validator factory (same structural type id, distinct function id). **/
export interface ValidateOptions {
  /** A value with a reference cycle fails: `createValidateFn` returns false, `createGetValidationErrorsFn`
   *  records `{expected: 'circular'}`. COMPILE-TIME: forks the fnHash into a distinct entry with the check baked in. **/
  rejectCircularRefs?: boolean;
  /** Folds the unknown-key check INTO the validator: one walk answers "matches `T`, no undeclared keys".
   *  The key check runs after each object's property checks, so all-required shapes use a key COUNT at any depth.
   *  The errors form adds one `{expected: 'never'}` per undeclared key, interleaved per node with the type errors.
   *  Index-signature shapes (every key is declared) and arrays take no check; `createRemoveUnknownKeysFn` strips instead.
   *  Unions answer PER MATCHED BRANCH: a cat carrying a dog's `barks` fails, reported as `{path: [], expected: 'union'}`.
   *  COMPILE-TIME, and a different FAMILY: its cache key is `getFnHash('validateStrict')` / `'validationErrorsStrict'`.
   *  **/
  checkUnknowns?: boolean;
  /** The narrow half of `checkUnknowns`: checks keys on UNION MEMBER ARMS only. Default `false`.
   *
   *  A stripping decoder cannot clean a union: `prepareForJsonClone` / `compactForJson` never
   *  validate, so they pool every member's property names into one allowlist, and emit nothing at all
   *  once ANY member carries an index signature. So `{a: string} | Record<string, number>` accepts
   *  `{a: 'x', evil: 'garbage'}`, a value matching NEITHER member, and this option rejects it.
   *
   *  PER MATCHED BRANCH, not "reject anything extra": with `Record<string, string>` that same value
   *  IS a valid record and stays accepted. The check runs ONLY on a union with two or more members
   *  carrying properties by name (object literals, interfaces, records, named classes), so
   *  `{a: string} | number` answers exactly as plain `validate` does; arrays, tuples, `Date`, `Map`,
   *  `Set` and atomics do not count.
   *
   *  NOT a weaker `checkUnknowns`: a plain object nested INSIDE a member is not a union node, so its
   *  own undeclared keys go unchecked. Setting both is allowed and `checkUnknowns` wins.
   *
   *  COMPILE-TIME, and like `checkUnknowns` it selects a different compiled FAMILY rather than a
   *  variant, so resolve `getFnHash('validateUnionKeys')`, or `'validationErrorsUnionKeys'` for the
   *  errors form. **/
  checkUnionUnknowns?: boolean;
  /** How a `number` is checked, to match other libraries: `'isFinite'` (default) rejects `NaN` / `±Infinity`,
   *  `'typeof'` accepts them (as ajv / typia / JSON Schema do), `'notNaN'` rejects only `NaN`.
   *  COMPILE-TIME: forks the fnHash; the `validate.numberMode` plugin / tsconfig option sets the project default, a per-call value overrides it. **/
  numberMode?: 'isFinite' | 'typeof' | 'notNaN';
  /** Validates metadata (`TF.*`) on typed `T`, not untyped input, so `scriptc` stays on its flat-struct path.
   *  COMPILE-TIME: forks the fnHash. **/
  typedInput?: boolean;
}

/** Selects the `T`-typed validator overload. **/
export type TypedValidateOptions = ValidateOptions & {typedInput: true};

/** Non-data members are excluded (AGENTS.md validate contract); unknown defaults keep untyped cache guards boolean-shaped. **/
export type ValidateFn<T = unknown, D extends DataOnlyDepth = DataOnlyDefaultDepth> = (value: unknown) => value is DataOnly<T, D>;

/** Metadata-only validator for already-typed `T`. **/
export type TypedValidateFn<T = unknown> = (value: T) => boolean;

/** Path segment for a Map / Set entry. `key` is the entry's iteration index: a Map/Set entry has no
 *  serialisable address of its own (keys/items can be objects, symbols or null), so the position is
 *  the only universal pointer, and a number is what Standard Schema's `getDotPath` can read.
 *  `failed` marks which side of the entry tripped. A valid Standard Schema `PathSegment` (it has
 *  `key: PropertyKey`); the extra `failed` is ignored by spec consumers. **/
export interface RTPathSegment {
  key: number;
  failed?: 'mapKey' | 'mapValue' | 'setKey';
}

/** One segment of a RTValidationError path: an object key (`string`), an array
 *  / tuple index (`number`), or a Map / Set entry (`RTPathSegment`). Every form
 *  is `PropertyKey | {key: PropertyKey}`, so a path is already a valid Standard
 *  Schema `path` with no transformation. **/
export type RTValidationErrorPathSegment = string | number | RTPathSegment;

/** Format-specific error detail attached to a RTValidationError when a TypeFormat constraint
 *  (pattern, length, version, …) fails. `name` is the format name (e.g. 'stringFormat', 'uuid');
 *  `formatPath` locates the failing param; `val` is the param value/marker.
 *
 *  `createGetValidationErrorsFn<T>()` returns the narrowed union for `T` (see `FormatErrorsOf`), so
 *  `switch (format.name)` narrows `errorType` per format; the bare `TypeFormatError` is the wide
 *  shape every consumer accepts. **/
export interface TypeFormatError<Name extends string = string, Mode extends string = string> {
  name: Name;
  val: RTValidationErrorPathSegment | boolean | bigint | (RTValidationErrorPathSegment | boolean | bigint)[];
  formatPath: (string | number)[];
  /** WHICH way the format failed, for a format with more than one (a card number can be the wrong
   *  shape, carry a broken checksum, or belong to a network the field does not take). Formats with a
   *  single failure mode leave it unset. Always a stable string the format documents
   *  (`CreditCardErrorType`, `EmailErrorType`, `DomainErrorType`, `IpErrorType`), so a consumer can
   *  switch on it: `formatPath` locates the failing param, this names the mode. */
  errorType?: Mode;
  /** Echoed from the number format's `isCurrency`, presentation only: a renderer can show the bound as money. */
  isCurrency?: boolean;
}

/** One validation error. `Format` is the typed format detail (see
 *  `FormatErrorsOf<T>`); the bare `RTValidationError` is the wide shape, which
 *  every narrowed one assigns to. **/
export interface RTValidationError<Format extends TypeFormatError = TypeFormatError> {
  path: RTValidationErrorPathSegment[];
  expected: string;
  /** Present when a TypeFormat constraint failed (emitted via formatErr). */
  format?: Format;
}

/** Validator returned by `createGetValidationErrorsFn<T>()`. The optional `path` and `errors` slots
 *  let it be chained or pre-seeded, and the pre-seed slot stays wide so a chain across types keeps
 *  compiling. `Format` is the typed format detail the returned errors carry: the factory hands back
 *  `GetValidationErrorsFn<FormatErrorsOf<T>>`, and the bare `GetValidationErrorsFn` is the wide
 *  shape every narrowed one assigns to. (Parameterized over the error rather than over `T` so the
 *  parameter stays measurably covariant.) **/
export type GetValidationErrorsFn<Format extends TypeFormatError = TypeFormatError> = (
  value: unknown,
  path?: RTValidationErrorPathSegment[],
  errors?: RTValidationError[]
) => RTValidationError<Format>[];

/** Metadata-only error validator for already-typed `T`. **/
export type TypedGetValidationErrorsFn<T = unknown, Format extends TypeFormatError = TypeFormatError> = (
  value: T,
  path?: RTValidationErrorPathSegment[],
  errors?: RTValidationError[]
) => RTValidationError<Format>[];

/** Deep copy of the declared shape; a value it cannot rebuild (function, Promise, RegExp) follows `sharedValues`.
 *  `overrideRemoveUnknownKeys<T>()` is the escape hatch for custom copying. **/
export type RemoveUnknownKeysFn<T = unknown> = (value: T) => T;
/** For a value the copy cannot rebuild: absent shares and warns, `'share'` shares quietly (the unknown-keys-*-shared codes).
 *  `'refuse'` makes the function always throw (unknown-keys-shared-value-refused). Compile-time: each value is its own family. **/
export interface RemoveUnknownKeysOptions {
  sharedValues?: 'share' | 'refuse';
}

/** Reduces a type to the plain runtime value the format transform operates on: TypeFormat brands
 *  collapse to their base (string formats → `string`), nested objects / arrays recurse. The brand is
 *  erased at runtime, so callers pass and receive plain data — `createFormatTransformFn<Lowercase>()`
 *  is `(value: string) => string`, not a branded-in/branded-out fn. **/
export type FormatTransformValue<T> = T extends string
  ? string
  : T extends number
    ? number
    : T extends boolean
      ? boolean
      : T extends readonly (infer E)[]
        ? FormatTransformValue<E>[]
        : T extends object
          ? {[K in keyof T]: FormatTransformValue<T[K]>}
          : T;

/** Applies `T`'s format `transform` rewrites (identity when it declares none); mion runs it on route params via `sanitizeParams`.
 *  Never a step inside validate / encode / decode. **/
export type FormatTransformFn<T> = (value: FormatTransformValue<T>) => FormatTransformValue<T>;

// `T` defaults to `unknown`, where `JSONShape` and `DataOnly` collapse to `unknown`, so the
// bare alias is the shape `getRTFunction` hands back.
export type PrepareForJsonFn<T = unknown> = (value: T) => JSONShape<T>;
export type RestoreFromJsonFn<T = unknown, D extends DataOnlyDepth = DataOnlyDefaultDepth> = (value: unknown) => DataOnly<T, D>;

/** Stringifier returned by `createJsonEncoderFn<T>()`. Returns the JSON string,
 *  OR `undefined` for top-level `undefined` inputs (matches `JSON.stringify`). **/
export type JsonEncoderFn<T = unknown> = (value: T) => string | undefined;

/** Parse function returned by `createJsonDecoderFn<T>()`. **/
export type JsonDecoderFn<T = unknown> = (serialized: string) => T;

/** JSON `strategy` for every JSON entry point; an encode / decode pair must name the SAME word.
 *  `'clone'` (default) builds a new value from the declared shape, dropping undeclared keys; `'mutate'` works in
 *  place and keeps them; `'compact'` writes objects as positional arrays. An unrecognised word compiles as `'clone'`. **/
export type JsonValueStrategy = 'clone' | 'mutate' | 'compact';
export type PrepareForJsonOptions = {strategy?: JsonValueStrategy};
export type RestoreFromJsonOptions = {strategy?: JsonValueStrategy};

/** `'compact'` cannot tell a present `null` from absent on an `any` / `unknown`-like optional. **/
export type JsonEncoderStrategy = JsonValueStrategy;
// Both options are COMPILE-TIME (see ValidateOptions.rejectCircularRefs): `strategy`
// selects the composite, and `rejectCircularRefs` forks it into an armed variant
// whose body throws a CircularReferenceError on a reference cycle.
export type JsonEncoderOptions = {strategy?: JsonEncoderStrategy; rejectCircularRefs?: boolean};

export type JsonDecoderStrategy = JsonValueStrategy;
export type JsonDecoderOptions = {strategy?: JsonDecoderStrategy};

/** Decodes and validates wire input; throws a parse validation or decode error on failure. **/
export type ParseFn<T = unknown, D extends DataOnlyDepth = DataOnlyDefaultDepth> = (value: unknown) => DataOnly<T, D>;

/** Parses a JSON string and validates it in one pass; throws SyntaxError, a decode error, or a parse validation error. **/
export type JsonParseFn<T = unknown, D extends DataOnlyDepth = DataOnlyDefaultDepth> = (json: string) => DataOnly<T, D>;

/** Compile-time options; defaults to `strategy: 'clone'`. **/
export interface ParseOptions extends Omit<ValidateOptions, 'typedInput'> {
  strategy?: JsonValueStrategy;
}

// =============================================================================
// Private generic factories
// =============================================================================

/** Resolves the compiled closure for a createX factory routed through the InjectTypeFnArgs marker.
 *  The plugin injects the entry-module tuple at the trailing slot; `resolveEntryTupleFn` registers
 *  its dep closure and resolves the exact cache key (`<fnHash>_<typeId>`, variants pre-baked at
 *  build time). Slot 0 (`val`) may be a value-first schema whose runtime `.id` overrides the
 *  injected typeId (correct even for recursive schemas); the family fnHash still comes from the
 *  injected tuple's key. **/
// oxfmt-ignore
function resolveTupleEntry<F extends AnyFn>(fnName: string, identityFn: F, val: unknown, args: unknown): F { // scriptc-allow SC6107
  const runTypeId = isRunTypeValue(val) ? val.id : undefined;
  return resolveEntryTupleFn(fnName, identityFn, runTypeId, args);
}

/** Returns the compiled closure for an option-carrying createX factory (3-arg
 *  `(val, options, args)`). The injected entry tuple sits at the trailing slot; options @slot1
 *  (`rejectCircularRefs` included) are compile-time, baked into the tuple's key, so the runtime
 *  ignores them. **/
function createTypeFnArgsFunction<F extends AnyFn>(
  fnName: string,
  identityFn: F
): (val?: unknown, options?: unknown, args?: unknown) => F {
  return (val, _options, args) => resolveTupleEntry(fnName, identityFn, val, args); // scriptc-allow SC6107
}

/** Option-less family: the entry tuple sits at slot 1; a value-first schema at slot 0 overrides its typeId. **/
function createRTFunction<F extends AnyFn>(fnName: string, identityFn: F): (val?: unknown, args?: unknown) => F {
  return (val, args) => resolveTupleEntry(fnName, identityFn, val, args); // scriptc-allow SC6107
}

// =============================================================================
// Standard family wrappers.
// The `as unknown as Create...Fn` cast restores the generic <T> the Go marker scanner reads at call sites.
// Interfaces, not function types: scriptc calls an inline `createX<T>()(v)` statically only through an interface.
// =============================================================================

const identityValueFn = (v: unknown) => v;
const getValidationErrorsIdentity: GetValidationErrorsFn = () => [];

// `RunType<T>` signatures first: TS tries overloads in order, and `val?: T` would take a RunType as `T = RunType<…>`.
interface CreateValidateFn {
  <T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    runType: RunType<T>,
    options: CompTimeFnArgs<TypedValidateOptions & DataOnlyDepthOption<D>>,
    id?: InjectTypeFnArgs<T, 'validate'>
  ): TypedValidateFn<T>;
  <T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    val: T | undefined,
    options: CompTimeFnArgs<TypedValidateOptions & DataOnlyDepthOption<D>>,
    id?: InjectTypeFnArgs<T, 'validate'>
  ): TypedValidateFn<T>;
  <T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    runType: RunType<T>,
    options?: CompTimeFnArgs<ValidateOptions & DataOnlyDepthOption<D>>,
    id?: InjectTypeFnArgs<T, 'validate'>
  ): ValidateFn<T, D>;
  <T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    val?: T,
    options?: CompTimeFnArgs<ValidateOptions & DataOnlyDepthOption<D>>,
    id?: InjectTypeFnArgs<T, 'validate'>
  ): ValidateFn<T, D>;
}
/** Returns a validator for `T`; `{typedInput: true}` validates RunTypes metadata only on already-typed `T`. **/
export const createValidateFn = createTypeFnArgsFunction<ValidateFn>( // scriptc-allow SC6107
  'createValidateFn',
  // Cast via `unknown`: `ValidateFn` is a type guard, so TS rejects a direct cast from a boolean fn.
  (() => true) as unknown as ValidateFn
) as unknown as CreateValidateFn;

interface CreateGetValidationErrorsFn {
  <T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    runType: RunType<T>,
    options: CompTimeFnArgs<TypedValidateOptions & DataOnlyDepthOption<D>>,
    id?: InjectTypeFnArgs<T, 'validationErrors'>
  ): TypedGetValidationErrorsFn<T, FormatErrorsOf<T>>;
  <T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    val: T | undefined,
    options: CompTimeFnArgs<TypedValidateOptions & DataOnlyDepthOption<D>>,
    id?: InjectTypeFnArgs<T, 'validationErrors'>
  ): TypedGetValidationErrorsFn<T, FormatErrorsOf<T>>;
  <T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    runType: RunType<T>,
    options?: CompTimeFnArgs<ValidateOptions & DataOnlyDepthOption<D>>,
    id?: InjectTypeFnArgs<T, 'validationErrors'>
  ): GetValidationErrorsFn<FormatErrorsOf<T>>;
  <T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    val?: T,
    options?: CompTimeFnArgs<ValidateOptions & DataOnlyDepthOption<D>>,
    id?: InjectTypeFnArgs<T, 'validationErrors'>
  ): GetValidationErrorsFn<FormatErrorsOf<T>>;
}
/** Returns an error validator for `T`; `{typedInput: true}` validates RunTypes metadata only on already-typed `T`. **/
export const createGetValidationErrorsFn = createTypeFnArgsFunction<GetValidationErrorsFn>( // scriptc-allow SC6107
  'createGetValidationErrorsFn',
  getValidationErrorsIdentity
) as unknown as CreateGetValidationErrorsFn;

interface CreateRemoveUnknownKeysFn {
  <T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    runType: RunType<T>,
    options?: CompTimeFnArgs<RemoveUnknownKeysOptions & DataOnlyDepthOption<D>>,
    id?: InjectTypeFnArgs<T, 'removeUnknownKeys'>
  ): RemoveUnknownKeysFn<T>;
  <T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    val?: T,
    options?: CompTimeFnArgs<RemoveUnknownKeysOptions & DataOnlyDepthOption<D>>,
    id?: InjectTypeFnArgs<T, 'removeUnknownKeys'>
  ): RemoveUnknownKeysFn<T>;
}
/** Returns a new value with only the declared keys (Dates, Maps, Sets, prototypes kept); never mutates the input.
 *  `options` is read by the scanner to pick the family, never at runtime. **/
export const createRemoveUnknownKeysFn = createTypeFnArgsFunction<RemoveUnknownKeysFn>( // scriptc-allow SC6107
  'createRemoveUnknownKeysFn',
  identityValueFn
) as unknown as CreateRemoveUnknownKeysFn;

// =============================================================================
// The VALUE-level JSON transforms, no string step: for a framework that parses ONE envelope per
// request and transforms many values inside it. Root `undefined` / `void` never throw (prepare
// passes the value through, restore returns `undefined`); the string encoder's `[value]` array
// envelope is a JSON-document concern the caller's own envelope replaces.
// =============================================================================

interface CreatePrepareForJsonFn {
  <T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    runType: RunType<T>,
    options?: CompTimeFnArgs<PrepareForJsonOptions & DataOnlyDepthOption<D>>,
    id?: InjectTypeFnArgs<T, 'prepareForJsonClone'>
  ): PrepareForJsonFn<T>;
  <T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    val?: T,
    options?: CompTimeFnArgs<PrepareForJsonOptions & DataOnlyDepthOption<D>>,
    id?: InjectTypeFnArgs<T, 'prepareForJsonClone'>
  ): PrepareForJsonFn<T>;
}
/** Typed value in, JSON-safe value out (bigint to string, Date preserved, Map/Set to arrays).
 *  Pair it with `createRestoreFromJsonFn<T>()` on the SAME strategy; the caller owns the
 *  `JSON.stringify`, so one stringify can cover many values. **/
export const createPrepareForJsonFn = createTypeFnArgsFunction<PrepareForJsonFn>( // scriptc-allow SC6107
  'createPrepareForJsonFn',
  identityValueFn
) as unknown as CreatePrepareForJsonFn;

interface CreateRestoreFromJsonFn {
  <T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    runType: RunType<T>,
    options?: CompTimeFnArgs<RestoreFromJsonOptions & DataOnlyDepthOption<D>>,
    id?: InjectTypeFnArgs<T, 'restoreFromJsonClone'>
  ): RestoreFromJsonFn<T, D>;
  <T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    val?: T,
    options?: CompTimeFnArgs<RestoreFromJsonOptions & DataOnlyDepthOption<D>>,
    id?: InjectTypeFnArgs<T, 'restoreFromJsonClone'>
  ): RestoreFromJsonFn<T, D>;
}
/** `JSON.parse` output in, typed value out; it does NOT check the value, so validate untrusted data. **/
export const createRestoreFromJsonFn = createTypeFnArgsFunction<RestoreFromJsonFn>( // scriptc-allow SC6107
  'createRestoreFromJsonFn',
  identityValueFn
) as unknown as CreateRestoreFromJsonFn;

interface CreateParseFn {
  <T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    runType: RunType<T>,
    options?: CompTimeFnArgs<ParseOptions & DataOnlyDepthOption<D>>,
    id?: InjectTypeFnArgs<T, 'parseClone'>
  ): ParseFn<T, D>;
  <T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    val?: T,
    options?: CompTimeFnArgs<ParseOptions & DataOnlyDepthOption<D>>,
    id?: InjectTypeFnArgs<T, 'parseClone'>
  ): ParseFn<T, D>;
}
/** Decodes and validates in one pass; throws a parse validation or `restoreFromJson` decode error. **/
export const createParseFn = createTypeFnArgsFunction<ParseFn>('createParseFn', identityValueFn) as unknown as CreateParseFn; // scriptc-allow SC6107

interface CreateFormatTransformFn {
  <T>(runType: RunType<T>, id?: InjectTypeFnArgs<T, 'formatTransform'>): FormatTransformFn<T>;
  <T>(val?: T, id?: InjectTypeFnArgs<T, 'formatTransform'>): FormatTransformFn<T>;
}
// Identity fallback covers both noop-format types and the no-plugin case.
export const createFormatTransformFn = createRTFunction<FormatTransformFn<unknown>>( // scriptc-allow SC6107
  'createFormatTransformFn',
  identityValueFn
) as unknown as CreateFormatTransformFn;

// =============================================================================
// JSON encode / decode: Go emits one composite entry per (typeId, strategy), so nothing branches on strategy at runtime.
// =============================================================================

const jsonStringifyFallback: JsonEncoderFn = (v) => JSON.stringify(v);
const jsonParseFallback: JsonDecoderFn = (s) => JSON.parse(s);

interface CreateJsonEncoderFn {
  <T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    runType: RunType<T>,
    options?: CompTimeFnArgs<JsonEncoderOptions & DataOnlyDepthOption<D>>,
    id?: InjectTypeFnArgs<T, 'jsonEncoder'>
  ): JsonEncoderFn<T>;
  <T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    val?: T,
    options?: CompTimeFnArgs<JsonEncoderOptions & DataOnlyDepthOption<D>>,
    id?: InjectTypeFnArgs<T, 'jsonEncoder'>
  ): JsonEncoderFn<T>;
}
/** Returns a JSON encoder for `T`; default `strategy: 'clone'` (see `JsonValueStrategy`). **/
export const createJsonEncoderFn = createTypeFnArgsFunction<JsonEncoderFn>( // scriptc-allow SC6107
  'createJsonEncoderFn',
  jsonStringifyFallback
) as unknown as CreateJsonEncoderFn;

interface CreateJsonDecoderFn {
  <T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    runType: RunType<T>,
    options?: CompTimeFnArgs<JsonDecoderOptions & DataOnlyDepthOption<D>>,
    id?: InjectTypeFnArgs<T, 'jsonDecoder'>
  ): JsonDecoderFn<DataOnly<T, D>>;
  <T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    val?: T,
    options?: CompTimeFnArgs<JsonDecoderOptions & DataOnlyDepthOption<D>>,
    id?: InjectTypeFnArgs<T, 'jsonDecoder'>
  ): JsonDecoderFn<DataOnly<T, D>>;
}
/** Returns a JSON decoder for `T`; the default `'clone'` rebuilds the declared shape, dropping undeclared keys. **/
export const createJsonDecoderFn = createTypeFnArgsFunction<JsonDecoderFn>( // scriptc-allow SC6107
  'createJsonDecoderFn',
  jsonParseFallback
) as unknown as CreateJsonDecoderFn;

interface CreateJsonParseFn {
  <T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    runType: RunType<T>,
    options?: CompTimeFnArgs<ParseOptions & DataOnlyDepthOption<D>>,
    id?: InjectTypeFnArgs<T, 'jsonParseClone'>
  ): JsonParseFn<T, D>;
  <T, D extends DataOnlyDepth = DataOnlyDefaultDepth>(
    val?: T,
    options?: CompTimeFnArgs<ParseOptions & DataOnlyDepthOption<D>>,
    id?: InjectTypeFnArgs<T, 'jsonParseClone'>
  ): JsonParseFn<T, D>;
}
/** Parses a JSON string and validates it against `T` in one pass; default `strategy: 'clone'`. **/
export const createJsonParseFn = createTypeFnArgsFunction<JsonParseFn>( // scriptc-allow SC6107
  'createJsonParseFn',
  jsonParseFallback
) as unknown as CreateJsonParseFn;

// =============================================================================
// getRTFunction — recover ANY family's compiled fn from an injected marker tuple
// =============================================================================

/** Fn shape per `InjectTypeFnArgs` fnKey, so a wrapper resolves a family by the fnKey it put in the marker.
 *  Generic families (`validate` / `jsonDecoder` / `formatTransform`) get `T = unknown`; `createX<T>()` keeps `T`. **/
export interface RTFunctionByKey {
  // Validators.
  validate: ValidateFn;
  validationErrors: GetValidationErrorsFn;
  // The `{checkUnknowns: true}` fused twins — same call shapes, and additionally
  // reject (or report) undeclared properties.
  validateStrict: ValidateFn;
  validationErrorsStrict: GetValidationErrorsFn;
  // The `{checkUnionUnknowns: true}` twins: same shapes, rejecting a key the matched union member leaves undeclared.
  validateUnionKeys: ValidateFn;
  validationErrorsUnionKeys: GetValidationErrorsFn;
  // Unknown-keys group.
  removeUnknownKeys: RemoveUnknownKeysFn;
  // The `sharedValues` twins: same call shape.
  removeUnknownKeysShared: RemoveUnknownKeysFn;
  removeUnknownKeysRefuse: RemoveUnknownKeysFn;
  // Format transform.
  formatTransform: FormatTransformFn<unknown>;
  // JSON string I/O.
  jsonEncoder: JsonEncoderFn;
  jsonDecoder: JsonDecoderFn;
  // JSON value-level primitives, also reachable through their own createX factories above.
  prepareForJsonMutate: PrepareForJsonFn; // transforms in place, keeps undeclared keys
  prepareForJsonClone: PrepareForJsonFn; // builds a new value from the declared shape
  restoreFromJsonMutate: RestoreFromJsonFn; // restores in place, keeps undeclared keys
  restoreFromJsonClone: RestoreFromJsonFn; // rebuilds the declared shape, so undeclared keys are dropped
  compactForJson: PrepareForJsonFn; // compact encode (positional wire)
  compactFromJson: RestoreFromJsonFn; // compact decode
  // Fused decode + validate.
  parseClone: ParseFn;
  parseCloneStrict: ParseFn;
  parseCloneUnionKeys: ParseFn;
  parseMutate: ParseFn;
  parseMutateStrict: ParseFn;
  parseMutateUnionKeys: ParseFn;
  parseCompact: ParseFn;
  parseCompactUnionKeys: ParseFn;
  // JSON string fused decode + validate.
  jsonParseClone: JsonParseFn;
  jsonParseCloneStrict: JsonParseFn;
  jsonParseCloneUnionKeys: JsonParseFn;
  jsonParseMutate: JsonParseFn;
  jsonParseMutateStrict: JsonParseFn;
  jsonParseMutateUnionKeys: JsonParseFn;
  jsonParseCompact: JsonParseFn;
  jsonParseCompactUnionKeys: JsonParseFn;
}

/** Every fnKey nameable in an `InjectTypeFnArgs<T, Fn>` marker and recoverable
 *  via `getRTFunction`. **/
export type RTFunctionKey = keyof RTFunctionByKey;

/** Recovers a compiled fn from an injected tuple; returns `fallback` (identity) on key miss, throws if no tuple.
 *  Never applies the circular-reference guard (that stays on encoder and validator factories). **/
export function getRTFunction<K extends RTFunctionKey>(injected: unknown, fallback?: RTFunctionByKey[K]): RTFunctionByKey[K] {
  const defaultFn = (fallback ?? identityValueFn) as unknown as RTFunctionByKey[K];
  return resolveEntryTupleFn('getRTFunction', defaultFn, undefined, injected);
}
