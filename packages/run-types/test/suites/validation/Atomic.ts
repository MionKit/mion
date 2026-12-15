import * as TF from '@mionjs/run-types/formats';
import type {RTValidationError} from '@mionjs/run-types';
import {createValidateFn, createGetValidationErrorsFn, createStandardSchema, type DataOnly} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import * as RT from '@mionjs/run-types/builders';
import {deserializeValidate, deserializeGetValidationErrors} from '../../util/deserializeRTFunctions.ts';
import {defineValidationCase, type ValidationCaseRun} from '../../util/validationAsserts.ts';

// One enum for every enum case: scriptc cannot build an enum object declared inside a function.
enum Color {
  Red,
  Green = 'green',
  Blue = 2,
}

export const ATOMIC = {
  any: defineValidationCase<unknown>({
    scriptc: {skip: 'non-strict', reason: 'marker-scriptc-any-or-unknown', version: '0.5.1'},
    title: 'Any',
    description: 'The `any` keyword produces a no-op validator that accepts every value.',
    validateNotes: ['No-op validator — every value passes. Equivalent to `() => true`.'],
    validate: () => createValidateFn<any>(),
    standardSchema: () => createStandardSchema<any>(),
    validateDataOnly: () => createValidateFn<DataOnly<any>>(),
    validateSchema: () => createValidateFn(RT.any()),
    deserializeValidate: () => deserializeValidate<any>(),
    validateReflect: () => {
      const v: any = null;
      return createValidateFn(v);
    },
    deserializeValidateReflect: () => {
      const v: any = null;
      return deserializeValidate(v);
    },
    getValidationErrors: () => createGetValidationErrorsFn<any>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<any>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(RT.any()),
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<any>(),
    getValidationErrorsReflect: () => {
      const v: any = null;
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrorsReflect: () => {
      const v: any = null;
      return deserializeGetValidationErrors(v);
    },
    mockType: () => createMockDataFn<any>(),
    mockTypeReflect: () => {
      const v: any = null;
      return createMockDataFn(v);
    },
    getSamples: () => ({
      valid: [null, undefined, 42, 'hello'],
      invalid: [],
    }),
    // Typed: an untyped `[]` is a `never[]`, which a scriptc build lays out as a number list.
    getExpectedErrors: (): RTValidationError[][] => [],
  }),

  bigint: defineValidationCase<bigint>({
    title: 'BigInt',
    description:
      'The `bigint` primitive uses a strict typeof gate, so plain numbers including Infinity and -Infinity are rejected.',
    validateNotes: [
      'Strict `typeof === "bigint"`. Plain `number` values (including `Infinity` / `-Infinity`) are rejected — `42` is not `42n`.',
    ],
    validate: () => createValidateFn<bigint>(undefined, {typedInput: true}),
    standardSchema: () => createStandardSchema<bigint>(),
    // One hand-authored Standard Schema expectation per file. Every other case
    // derives its expected issues from getExpectedErrors via runTypeErrorsToIssues
    // (the same mapping the factory uses), so this single case pins the real
    // consumer-facing {message, path} output independently: it trips if error
    // generation or the issue mapping changes. One case per file covers this
    // file's shapes without the ~265x maintenance of authoring every case.
    getExpectedStandardErrors: () => [
      [{message: 'Expected bigint', path: [], expected: 'bigint'}],
      [{message: 'Expected bigint', path: [], expected: 'bigint'}],
      [{message: 'Expected bigint', path: [], expected: 'bigint'}],
      [{message: 'Expected bigint', path: [], expected: 'bigint'}],
      [{message: 'Expected bigint', path: [], expected: 'bigint'}],
      [{message: 'Expected bigint', path: [], expected: 'bigint'}],
      [{message: 'Expected bigint', path: [], expected: 'bigint'}],
    ],
    validateDataOnly: () => createValidateFn<DataOnly<bigint>>(undefined, {typedInput: true}),
    validateSchema: () => createValidateFn(TF.bigInt(), {typedInput: true}),
    deserializeValidate: () => deserializeValidate<bigint>(undefined, {typedInput: true}),
    validateReflect: () => {
      const v: bigint = 1n;
      return createValidateFn(v, {typedInput: true});
    },
    deserializeValidateReflect: () => {
      const v: bigint = 1n;
      return deserializeValidate(v, {typedInput: true});
    },
    getValidationErrors: () => createGetValidationErrorsFn<bigint>(undefined, {typedInput: true}),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<bigint>>(undefined, {typedInput: true}),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(TF.bigInt(), {typedInput: true}),
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<bigint>(undefined, {typedInput: true}),
    getValidationErrorsReflect: () => {
      const v: bigint = 1n;
      return createGetValidationErrorsFn(v, {typedInput: true});
    },
    deserializeGetValidationErrorsReflect: () => {
      const v: bigint = 1n;
      return deserializeGetValidationErrors(v, {typedInput: true});
    },
    mockType: () => createMockDataFn<bigint>(),
    mockTypeReflect: () => {
      const v: bigint = 1n;
      return createMockDataFn(v);
    },
    getSamples: () => ({
      valid: [1n, BigInt(42)],
      invalid: [42, Infinity, -Infinity, 'hello', null, undefined, true],
    }),
    getExpectedErrors: () => [
      [{path: [], expected: 'bigint'}],
      [{path: [], expected: 'bigint'}],
      [{path: [], expected: 'bigint'}],
      [{path: [], expected: 'bigint'}],
      [{path: [], expected: 'bigint'}],
      [{path: [], expected: 'bigint'}],
      [{path: [], expected: 'bigint'}],
    ],
  }),

  boolean: defineValidationCase<boolean>({
    title: 'Boolean',
    description: 'The `boolean` primitive uses strict `typeof === "boolean"`.',
    validateNotes:
      'Strict typeof === "boolean". Truthy/falsy values that are not actual booleans (e.g., 0, 1, "", "true") are rejected.',
    validate: () => createValidateFn<boolean>(undefined, {typedInput: true}),
    standardSchema: () => createStandardSchema<boolean>(),
    validateDataOnly: () => createValidateFn<DataOnly<boolean>>(undefined, {typedInput: true}),
    validateSchema: () => createValidateFn(RT.boolean(), {typedInput: true}),
    deserializeValidate: () => deserializeValidate<boolean>(undefined, {typedInput: true}),
    validateReflect: () => {
      const v = true as boolean;
      return createValidateFn(v, {typedInput: true});
    },
    deserializeValidateReflect: () => {
      const v = true as boolean;
      return deserializeValidate(v, {typedInput: true});
    },
    getValidationErrors: () => createGetValidationErrorsFn<boolean>(undefined, {typedInput: true}),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<boolean>>(undefined, {typedInput: true}),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(RT.boolean(), {typedInput: true}),
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<boolean>(undefined, {typedInput: true}),
    getValidationErrorsReflect: () => {
      const v = true as boolean;
      return createGetValidationErrorsFn(v, {typedInput: true});
    },
    deserializeGetValidationErrorsReflect: () => {
      const v = true as boolean;
      return deserializeGetValidationErrors(v, {typedInput: true});
    },
    mockType: () => createMockDataFn<boolean>(),
    mockTypeReflect: () => {
      const v = true as boolean;
      return createMockDataFn(v);
    },
    getSamples: () => ({
      valid: [true, false],
      invalid: [42, 'hello', 0, 1, null, undefined],
    }),
    getExpectedErrors: () => [
      [{path: [], expected: 'boolean'}],
      [{path: [], expected: 'boolean'}],
      [{path: [], expected: 'boolean'}],
      [{path: [], expected: 'boolean'}],
      [{path: [], expected: 'boolean'}],
      [{path: [], expected: 'boolean'}],
    ],
  }),

  date: defineValidationCase<Date>({
    title: 'Date',
    description: 'A `Date` instance is required, and Invalid Date instances whose `getTime()` is NaN are rejected.',
    validateNotes: [
      'Must be an actual Date instance (instanceof Date).',
      'Invalid Date instances are rejected — e.g., `new Date("not-a-date")` or `new Date(NaN)`, whose `.getTime()` returns NaN.',
    ],
    validate: () => createValidateFn<Date>(undefined, {typedInput: true}),
    standardSchema: () => createStandardSchema<Date>(),
    validateDataOnly: () => createValidateFn<DataOnly<Date>>(undefined, {typedInput: true}),
    validateSchema: () => createValidateFn(TF.date(), {typedInput: true}),
    deserializeValidate: () => deserializeValidate<Date>(undefined, {typedInput: true}),
    validateReflect: () => {
      const v: Date = new Date();
      return createValidateFn(v, {typedInput: true});
    },
    deserializeValidateReflect: () => {
      const v: Date = new Date();
      return deserializeValidate(v, {typedInput: true});
    },
    getValidationErrors: () => createGetValidationErrorsFn<Date>(undefined, {typedInput: true}),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<Date>>(undefined, {typedInput: true}),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(TF.date(), {typedInput: true}),
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<Date>(undefined, {typedInput: true}),
    getValidationErrorsReflect: () => {
      const v: Date = new Date();
      return createGetValidationErrorsFn(v, {typedInput: true});
    },
    deserializeGetValidationErrorsReflect: () => {
      const v: Date = new Date();
      return deserializeGetValidationErrors(v, {typedInput: true});
    },
    mockType: () => createMockDataFn<Date>(),
    mockTypeReflect: () => {
      const v: Date = new Date();
      return createMockDataFn(v);
    },
    getSamples: () => ({
      valid: [new Date()],
      invalid: ['hello', new Date('invalid'), new Date(NaN)],
    }),
    getExpectedErrors: () => [[{path: [], expected: 'date'}], [{path: [], expected: 'date'}], [{path: [], expected: 'date'}]],
  }),

  enum_mixed: defineValidationCase<Color>({
    title: 'Mixed enum',
    description:
      'An `enum Color {Red, Green="green", Blue=2}` validates its underlying numeric and string values, not the member names.',
    validateNotes: [
      'Validator accepts the underlying enum VALUES (0, "green", 2 for Color {Red, Green="green", Blue=2}).',
      'Enum member NAMES as strings ("Red", "Green", "Blue") are NOT accepted — these are TS-only handles, not runtime values.',
    ],
    // The value-first `RT.enum(Color)` carries the enum's value-UNION (kind union),
    // while the type-first `createValidateFn<Color>()` is the named `KindEnum`: they
    // validate identically but are structurally distinct by design (a value-first
    // builder can't reconstruct the nominal enum's member-name metadata). See the
    // enum builder doc in src/builders/atomic.ts.
    idDivergent: true,
    validate: () => {
      return createValidateFn<Color>(undefined, {typedInput: true});
    },
    standardSchema: () => {
      return createStandardSchema<Color>();
    },
    validateDataOnly: () => {
      return createValidateFn<DataOnly<Color>>(undefined, {typedInput: true});
    },
    validateSchema: () => {
      return createValidateFn(RT.enum(Color), {typedInput: true});
    },
    deserializeValidate: () => {
      return deserializeValidate<Color>(undefined, {typedInput: true});
    },
    validateReflect: () => {
      const v = Color.Red as Color;
      return createValidateFn(v, {typedInput: true});
    },
    deserializeValidateReflect: () => {
      const v = Color.Red as Color;
      return deserializeValidate(v, {typedInput: true});
    },
    getValidationErrors: () => {
      return createGetValidationErrorsFn<Color>(undefined, {typedInput: true});
    },
    getValidationErrorsDataOnly: () => {
      return createGetValidationErrorsFn<DataOnly<Color>>(undefined, {typedInput: true});
    },
    getValidationErrorsSchema: () => {
      return createGetValidationErrorsFn(RT.enum(Color), {typedInput: true});
    },
    deserializeGetValidationErrors: () => {
      return deserializeGetValidationErrors<Color>(undefined, {typedInput: true});
    },
    getValidationErrorsReflect: () => {
      const v = Color.Red as Color;
      return createGetValidationErrorsFn(v, {typedInput: true});
    },
    deserializeGetValidationErrorsReflect: () => {
      const v = Color.Red as Color;
      return deserializeGetValidationErrors(v, {typedInput: true});
    },
    mockType: () => {
      return createMockDataFn<Color>();
    },
    mockTypeReflect: () => {
      const v = Color.Red as Color;
      return createMockDataFn(v);
    },
    getSamples: () => {
      return {
        valid: [Color.Red, Color.Green, Color.Blue, 0, 'green', 2],
        invalid: ['Red', 'Green', 'Blue', 4, 1, 3, true, null, {}],
      };
    },
    getExpectedErrors: () => [
      [{path: [], expected: 'enum'}],
      [{path: [], expected: 'enum'}],
      [{path: [], expected: 'enum'}],
      [{path: [], expected: 'enum'}],
      [{path: [], expected: 'enum'}],
      [{path: [], expected: 'enum'}],
      [{path: [], expected: 'enum'}],
      [{path: [], expected: 'enum'}],
      [{path: [], expected: 'enum'}],
    ],
  }),

  literal_2: defineValidationCase<2>({
    title: 'Numeric literal',
    description: 'The numeric literal type `2` is matched by strict `===`, so the string "2" fails.',
    validateNotes: 'Strict === equality with the literal value. The string "2" is not the number 2.',
    validate: () => createValidateFn<2>(undefined, {typedInput: true}),
    standardSchema: () => createStandardSchema<2>(),
    validateDataOnly: () => createValidateFn<DataOnly<2>>(undefined, {typedInput: true}),
    validateSchema: () => createValidateFn(RT.literal(2), {typedInput: true}),
    deserializeValidate: () => deserializeValidate<2>(undefined, {typedInput: true}),
    validateReflect: () => {
      const v = 2 as const;
      return createValidateFn(v, {typedInput: true});
    },
    deserializeValidateReflect: () => {
      const v = 2 as const;
      return deserializeValidate(v, {typedInput: true});
    },
    getValidationErrors: () => createGetValidationErrorsFn<2>(undefined, {typedInput: true}),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<2>>(undefined, {typedInput: true}),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(RT.literal(2), {typedInput: true}),
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<2>(undefined, {typedInput: true}),
    getValidationErrorsReflect: () => {
      const v = 2 as const;
      return createGetValidationErrorsFn(v, {typedInput: true});
    },
    deserializeGetValidationErrorsReflect: () => {
      const v = 2 as const;
      return deserializeGetValidationErrors(v, {typedInput: true});
    },
    mockType: () => createMockDataFn<2>(),
    mockTypeReflect: () => {
      const v = 2 as const;
      return createMockDataFn(v);
    },
    getSamples: () => ({valid: [2], invalid: [4, '2', null, undefined]}),
    getExpectedErrors: () => [
      [{path: [], expected: 'literal'}],
      [{path: [], expected: 'literal'}],
      [{path: [], expected: 'literal'}],
      [{path: [], expected: 'literal'}],
    ],
  }),

  literal_a: defineValidationCase<'a'>({
    title: 'String literal',
    description: "The string literal type `'a'` is matched by strict, case-sensitive `===`.",
    validateNotes: 'Case-sensitive — "A" does not satisfy the literal "a".',
    validate: () => createValidateFn<'a'>(undefined, {typedInput: true}),
    standardSchema: () => createStandardSchema<'a'>(),
    validateDataOnly: () => createValidateFn<DataOnly<'a'>>(undefined, {typedInput: true}),
    validateSchema: () => createValidateFn(RT.literal('a'), {typedInput: true}),
    deserializeValidate: () => deserializeValidate<'a'>(undefined, {typedInput: true}),
    validateReflect: () => {
      const v = 'a' as const;
      return createValidateFn(v, {typedInput: true});
    },
    deserializeValidateReflect: () => {
      const v = 'a' as const;
      return deserializeValidate(v, {typedInput: true});
    },
    getValidationErrors: () => createGetValidationErrorsFn<'a'>(undefined, {typedInput: true}),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<'a'>>(undefined, {typedInput: true}),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(RT.literal('a'), {typedInput: true}),
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<'a'>(undefined, {typedInput: true}),
    getValidationErrorsReflect: () => {
      const v = 'a' as const;
      return createGetValidationErrorsFn(v, {typedInput: true});
    },
    deserializeGetValidationErrorsReflect: () => {
      const v = 'a' as const;
      return deserializeGetValidationErrors(v, {typedInput: true});
    },
    mockType: () => createMockDataFn<'a'>(),
    mockTypeReflect: () => {
      const v = 'a' as const;
      return createMockDataFn(v);
    },
    getSamples: () => ({valid: ['a'], invalid: ['b', 'A', '', null, undefined]}),
    getExpectedErrors: () => [
      [{path: [], expected: 'literal'}],
      [{path: [], expected: 'literal'}],
      [{path: [], expected: 'literal'}],
      [{path: [], expected: 'literal'}],
      [{path: [], expected: 'literal'}],
    ],
  }),

  literal_true: defineValidationCase<true>({
    title: 'Boolean literal',
    description: 'The boolean literal type `true` accepts only the value `true` via strict `===`.',
    validateNotes:
      'Strict === equality. Truthy values like 1 or "true" do NOT satisfy the literal `true`; only the boolean true does.',
    validate: () => createValidateFn<true>(undefined, {typedInput: true}),
    standardSchema: () => createStandardSchema<true>(),
    validateDataOnly: () => createValidateFn<DataOnly<true>>(undefined, {typedInput: true}),
    validateSchema: () => createValidateFn(RT.literal(true), {typedInput: true}),
    deserializeValidate: () => deserializeValidate<true>(undefined, {typedInput: true}),
    validateReflect: () => {
      const v = true as const;
      return createValidateFn(v, {typedInput: true});
    },
    deserializeValidateReflect: () => {
      const v = true as const;
      return deserializeValidate(v, {typedInput: true});
    },
    getValidationErrors: () => createGetValidationErrorsFn<true>(undefined, {typedInput: true}),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<true>>(undefined, {typedInput: true}),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(RT.literal(true), {typedInput: true}),
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<true>(undefined, {typedInput: true}),
    getValidationErrorsReflect: () => {
      const v = true as const;
      return createGetValidationErrorsFn(v, {typedInput: true});
    },
    deserializeGetValidationErrorsReflect: () => {
      const v = true as const;
      return deserializeGetValidationErrors(v, {typedInput: true});
    },
    mockType: () => createMockDataFn<true>(),
    mockTypeReflect: () => {
      const v = true as const;
      return createMockDataFn(v);
    },
    getSamples: () => ({valid: [true], invalid: [false, 1, 'true', null]}),
    getExpectedErrors: () => [
      [{path: [], expected: 'literal'}],
      [{path: [], expected: 'literal'}],
      [{path: [], expected: 'literal'}],
      [{path: [], expected: 'literal'}],
    ],
  }),

  literal_1n: defineValidationCase<1n>({
    title: 'BigInt literal',
    description: 'The bigint literal type `1n` is matched by strict `===`, so the number 1 fails.',
    validateNotes: ['Strict === equality with the bigint literal. The number 1 and the string "1n" do NOT satisfy 1n.'],
    validate: () => createValidateFn<1n>(undefined, {typedInput: true}),
    standardSchema: () => createStandardSchema<1n>(),
    validateDataOnly: () => createValidateFn<DataOnly<1n>>(undefined, {typedInput: true}),
    validateSchema: () => createValidateFn(RT.literal(1n), {typedInput: true}),
    deserializeValidate: () => deserializeValidate<1n>(undefined, {typedInput: true}),
    validateReflect: () => {
      const v = 1n as const;
      return createValidateFn(v, {typedInput: true});
    },
    deserializeValidateReflect: () => {
      const v = 1n as const;
      return deserializeValidate(v, {typedInput: true});
    },
    getValidationErrors: () => createGetValidationErrorsFn<1n>(undefined, {typedInput: true}),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<1n>>(undefined, {typedInput: true}),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(RT.literal(1n), {typedInput: true}),
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<1n>(undefined, {typedInput: true}),
    getValidationErrorsReflect: () => {
      const v = 1n as const;
      return createGetValidationErrorsFn(v, {typedInput: true});
    },
    deserializeGetValidationErrorsReflect: () => {
      const v = 1n as const;
      return deserializeGetValidationErrors(v, {typedInput: true});
    },
    mockType: () => createMockDataFn<1n>(),
    mockTypeReflect: () => {
      const v = 1n as const;
      return createMockDataFn(v);
    },
    getSamples: () => ({valid: [1n], invalid: [2n, 1, '1n', 0n, null]}),
    getExpectedErrors: () => [
      [{path: [], expected: 'literal'}],
      [{path: [], expected: 'literal'}],
      [{path: [], expected: 'literal'}],
      [{path: [], expected: 'literal'}],
      [{path: [], expected: 'literal'}],
    ],
  }),

  literal_symbol: defineValidationCase<unknown>({
    title: 'Symbol literal',
    description: 'A symbol literal (`typeof sym`) is still a symbol, which is not data, so the factory throws on first call.',
    validateNotes: [
      'DataOnly strips every symbol, a named one included. The Go pipeline renders an alwaysThrow factory (validate-symbol-root / validation-errors-symbol-root), like the bare `symbol` case.',
    ],
    validate: () => {
      const sym = Symbol('hello');
      // @mion-downgrade-error validate-symbol-root
      return createValidateFn<typeof sym>();
    },
    standardSchema: () => {
      const sym = Symbol('hello');
      // @mion-downgrade-error validation-errors-symbol-root validate-symbol-root
      return createStandardSchema<typeof sym>();
    },
    validateDataOnly: () => {
      const sym = Symbol('hello');
      return createValidateFn<DataOnly<typeof sym>>();
    },
    // No value-first builder for a unique-symbol literal (matched by description);
    // `RT.symbol()` is the bare-symbol kind, which is unsupported at root anyway.
    validateSchema: 'not-supported',
    deserializeValidate: () => {
      const sym = Symbol('hello');
      // @mion-downgrade-error validate-symbol-root
      return deserializeValidate<typeof sym>();
    },
    validateReflect: () => {
      const sym = Symbol('hello');
      const v: typeof sym = sym;
      // @mion-downgrade-error validate-symbol-root
      return createValidateFn(v);
    },
    deserializeValidateReflect: () => {
      const sym = Symbol('hello');
      const v: typeof sym = sym;
      // @mion-downgrade-error validate-symbol-root
      return deserializeValidate(v);
    },
    getValidationErrors: () => {
      const sym = Symbol('hello');
      // @mion-downgrade-error validation-errors-symbol-root
      return createGetValidationErrorsFn<typeof sym>();
    },
    getValidationErrorsDataOnly: () => {
      const sym = Symbol('hello');
      return createGetValidationErrorsFn<DataOnly<typeof sym>>();
    },
    getValidationErrorsSchema: 'not-supported',
    deserializeGetValidationErrors: () => {
      const sym = Symbol('hello');
      // @mion-downgrade-error validation-errors-symbol-root
      return deserializeGetValidationErrors<typeof sym>();
    },
    getValidationErrorsReflect: () => {
      const sym = Symbol('hello');
      const v: typeof sym = sym;
      // @mion-downgrade-error validation-errors-symbol-root
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrorsReflect: () => {
      const sym = Symbol('hello');
      const v: typeof sym = sym;
      // @mion-downgrade-error validation-errors-symbol-root
      return deserializeGetValidationErrors(v);
    },
    mockType: () => {
      const sym = Symbol('hello');
      return createMockDataFn<typeof sym>();
    },
    mockTypeReflect: () => {
      const sym = Symbol('hello');
      const v: typeof sym = sym;
      return createMockDataFn(v);
    },
    factoryThrows: true,
    getSamples: () => ({valid: [], invalid: []}),
  }),

  never: defineValidationCase<unknown>({
    title: 'Never',
    scriptc: {
      skip: 'no-run',
      forms: ['validate/reflect', 'getValidationErrors/reflect', 'mockType/reflect'],
      reason: 'no value has type `never`: the reflect forms pass `null as never`, which the binary checks and rejects',
      version: '0.5.1',
    },
    description: 'The `never` keyword rejects every value, and mockType throws.',
    validateNotes: 'No value satisfies `never`. The validator is hard-coded to return `false` for every input.',
    validate: () => createValidateFn<never>(),
    standardSchema: () => createStandardSchema<never>(),
    validateDataOnly: () => createValidateFn<DataOnly<never>>(),
    validateSchema: () => createValidateFn(RT.never()),
    deserializeValidate: () => deserializeValidate<never>(),
    validateReflect: () => {
      const v: never = null as never;
      return createValidateFn(v);
    },
    deserializeValidateReflect: () => {
      const v: never = null as never;
      return deserializeValidate(v);
    },
    getValidationErrors: () => createGetValidationErrorsFn<never>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<never>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(RT.never()),
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<never>(),
    getValidationErrorsReflect: () => {
      const v: never = null as never;
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrorsReflect: () => {
      const v: never = null as never;
      return deserializeGetValidationErrors(v);
    },
    mockType: () => createMockDataFn<never>(),
    mockTypeReflect: () => {
      const v: never = null as never;
      return createMockDataFn(v);
    },
    mockTypeExpect: 'throw',
    getSamples: () => ({
      valid: [],
      invalid: [true, false, 1, '3', {}, 'hello', null, undefined, NaN, []],
    }),
    getExpectedErrors: () => [
      [{path: [], expected: 'never'}],
      [{path: [], expected: 'never'}],
      [{path: [], expected: 'never'}],
      [{path: [], expected: 'never'}],
      [{path: [], expected: 'never'}],
      [{path: [], expected: 'never'}],
      [{path: [], expected: 'never'}],
      [{path: [], expected: 'never'}],
      [{path: [], expected: 'never'}],
      [{path: [], expected: 'never'}],
    ],
  }),

  null: defineValidationCase<null>({
    title: 'Null',
    description: 'A strict `=== null` check treats null as distinct from undefined and other falsy values.',
    validateNotes:
      'Strict === null check. `undefined`, `0`, `""`, `false`, `NaN`, `{}`, `[]` and other "falsy" or "nullish-feeling" values are all rejected.',
    validate: () => createValidateFn<null>(undefined, {typedInput: true}),
    standardSchema: () => createStandardSchema<null>(),
    validateDataOnly: () => createValidateFn<DataOnly<null>>(undefined, {typedInput: true}),
    validateSchema: () => createValidateFn(RT.literal(null), {typedInput: true}),
    deserializeValidate: () => deserializeValidate<null>(undefined, {typedInput: true}),
    validateReflect: () => {
      const v: null = null;
      return createValidateFn(v, {typedInput: true});
    },
    deserializeValidateReflect: () => {
      const v: null = null;
      return deserializeValidate(v, {typedInput: true});
    },
    getValidationErrors: () => createGetValidationErrorsFn<null>(undefined, {typedInput: true}),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<null>>(undefined, {typedInput: true}),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(RT.literal(null), {typedInput: true}),
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<null>(undefined, {typedInput: true}),
    getValidationErrorsReflect: () => {
      const v: null = null;
      return createGetValidationErrorsFn(v, {typedInput: true});
    },
    deserializeGetValidationErrorsReflect: () => {
      const v: null = null;
      return deserializeGetValidationErrors(v, {typedInput: true});
    },
    mockType: () => createMockDataFn<null>(),
    mockTypeReflect: () => {
      const v: null = null;
      return createMockDataFn(v);
    },
    getSamples: () => ({
      valid: [null],
      invalid: [undefined, 42, 'hello', 0, '', false, NaN, {}, []],
    }),
    getExpectedErrors: () => [
      [{path: [], expected: 'null'}],
      [{path: [], expected: 'null'}],
      [{path: [], expected: 'null'}],
      [{path: [], expected: 'null'}],
      [{path: [], expected: 'null'}],
      [{path: [], expected: 'null'}],
      [{path: [], expected: 'null'}],
      [{path: [], expected: 'null'}],
      [{path: [], expected: 'null'}],
    ],
  }),

  number: defineValidationCase<number>({
    title: 'Number',
    description: 'The `number` primitive uses `Number.isFinite`, so NaN, Infinity, and -Infinity are rejected.',
    validateNotes: [
      'Uses `Number.isFinite(v)` rather than bare `typeof v === "number"`.',
      '`NaN`, `Infinity`, and `-Infinity` are rejected even though they pass `typeof === "number"`.',
    ],
    validate: () => createValidateFn<number>(undefined, {typedInput: true}),
    standardSchema: () => createStandardSchema<number>(),
    validateDataOnly: () => createValidateFn<DataOnly<number>>(undefined, {typedInput: true}),
    validateSchema: () => createValidateFn(TF.number(), {typedInput: true}),
    deserializeValidate: () => deserializeValidate<number>(undefined, {typedInput: true}),
    validateReflect: () => {
      const v: number = 42;
      return createValidateFn(v, {typedInput: true});
    },
    deserializeValidateReflect: () => {
      const v: number = 42;
      return deserializeValidate(v, {typedInput: true});
    },
    getValidationErrors: () => createGetValidationErrorsFn<number>(undefined, {typedInput: true}),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<number>>(undefined, {typedInput: true}),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(TF.number(), {typedInput: true}),
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<number>(undefined, {typedInput: true}),
    getValidationErrorsReflect: () => {
      const v: number = 42;
      return createGetValidationErrorsFn(v, {typedInput: true});
    },
    deserializeGetValidationErrorsReflect: () => {
      const v: number = 42;
      return deserializeGetValidationErrors(v, {typedInput: true});
    },
    mockType: () => createMockDataFn<number>(),
    mockTypeReflect: () => {
      const v: number = 42;
      return createMockDataFn(v);
    },
    getSamples: () => ({
      valid: [42],
      invalid: [Infinity, -Infinity, NaN, 'hello', null, undefined],
    }),
    getExpectedErrors: () => [
      [{path: [], expected: 'number'}],
      [{path: [], expected: 'number'}],
      [{path: [], expected: 'number'}],
      [{path: [], expected: 'number'}],
      [{path: [], expected: 'number'}],
      [{path: [], expected: 'number'}],
    ],
  }),

  object: defineValidationCase<object>({
    title: 'Object',
    description:
      'The `object` type accepts any non-null non-primitive value, rejecting null despite JS `typeof null === "object"`.',
    validateNotes: [
      'Emit is `typeof v === "object" && v !== null` — strict TS semantics (any non-primitive non-null value).',
      'Arrays, Date instances, RegExp, Map, Set, and class instances all PASS — they are TS-`object` per the spec.',
      '`null` is explicitly rejected (despite `typeof null === "object"` in JavaScript).',
      '`object` here does NOT mean "plain object literal" — if you need that semantic, use a specific object shape or an index-signature type.',
    ],
    validate: () => createValidateFn<object>(undefined, {typedInput: true}),
    standardSchema: () => createStandardSchema<object>(),
    validateDataOnly: () => createValidateFn<DataOnly<object>>(undefined, {typedInput: true}),
    // No value-first builder for the TS `object` primitive (any non-null
    // non-primitive) — `RT.object(...)` is the shape composer, a different kind.
    validateSchema: 'not-supported',
    deserializeValidate: () => deserializeValidate<object>(undefined, {typedInput: true}),
    validateReflect: () => {
      const v: object = {};
      return createValidateFn(v, {typedInput: true});
    },
    deserializeValidateReflect: () => {
      const v: object = {};
      return deserializeValidate(v, {typedInput: true});
    },
    getValidationErrors: () => createGetValidationErrorsFn<object>(undefined, {typedInput: true}),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<object>>(undefined, {typedInput: true}),
    getValidationErrorsSchema: 'not-supported',
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<object>(undefined, {typedInput: true}),
    getValidationErrorsReflect: () => {
      const v: object = {};
      return createGetValidationErrorsFn(v, {typedInput: true});
    },
    deserializeGetValidationErrorsReflect: () => {
      const v: object = {};
      return deserializeGetValidationErrors(v, {typedInput: true});
    },
    mockType: () => createMockDataFn<object>(),
    mockTypeReflect: () => {
      const v: object = {};
      return createMockDataFn(v);
    },
    getSamples: () => ({
      valid: [{}, {a: 42, b: 'hello'}, [], new Date(), /abc/],
      invalid: [null, undefined, 42, 'hello', true, Symbol()],
    }),
    // The bare `object` primitive (protocol.KindObject) reuses the `objectLiteral`
    // emit token — there is NO distinct `object`/`nonNullObject` token. The gate
    // `typeof v === 'object' && v !== null` lives at nodes/atomic/object.ts and the
    // failure surfaces as `objectLiteral` (see pkg/cachegen/typefunctions/validationerrors.go
    // KindObject case). Do not "fix" this to `object`.
    getExpectedErrors: () => [
      [{path: [], expected: 'objectLiteral'}],
      [{path: [], expected: 'objectLiteral'}],
      [{path: [], expected: 'objectLiteral'}],
      [{path: [], expected: 'objectLiteral'}],
      [{path: [], expected: 'objectLiteral'}],
      [{path: [], expected: 'objectLiteral'}],
    ],
  }),

  regexp: defineValidationCase<unknown>({
    title: 'RegExp',
    description: 'A `RegExp` is not data, so the factory throws on first call.',
    validateNotes: [
      'DataOnly strips RegExp: a pattern is code, not data. The Go pipeline renders an alwaysThrow factory (validate-non-data-root / validation-errors-non-data-root). The only regex a validator runs is a `pattern` format.',
      'The getValidationErrors and mockType REFLECT forms stay opted out: a reflect value `const v: RegExp = /abc/` narrows to the literal-regex type `/abc/`.',
    ],
    // @mion-downgrade-error validate-non-data-root
    validate: () => createValidateFn<RegExp>(),
    // @mion-downgrade-error validation-errors-non-data-root validate-non-data-root
    standardSchema: () => createStandardSchema<RegExp>(),
    validateDataOnly: () => createValidateFn<DataOnly<RegExp>>(),
    // @mion-downgrade-error validate-non-data-root
    validateSchema: () => createValidateFn(RT.regexp()),
    // @mion-downgrade-error validate-non-data-root
    deserializeValidate: () => deserializeValidate<RegExp>(),
    validateReflect: () => {
      const v: RegExp = /abc/;
      // @mion-downgrade-error validate-non-data-root
      return createValidateFn(v);
    },
    deserializeValidateReflect: () => {
      const v: RegExp = /abc/;
      // @mion-downgrade-error validate-non-data-root
      return deserializeValidate(v);
    },
    // @mion-downgrade-error validation-errors-non-data-root
    getValidationErrors: () => createGetValidationErrorsFn<RegExp>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<RegExp>>(),
    // @mion-downgrade-error validation-errors-non-data-root
    getValidationErrorsSchema: () => createGetValidationErrorsFn(RT.regexp()),
    // @mion-downgrade-error validation-errors-non-data-root
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<RegExp>(),
    // Reflect forms for the kindname-reporting paths are deliberately opted out
    // (see validateNotes): `const v: RegExp = /abc/` narrows to the literal-regex
    // type and dispatches to the regexp-literal arm, diverging from the static form.
    getValidationErrorsReflect: 'not-supported',
    deserializeGetValidationErrorsReflect: 'not-supported',
    // A RegExp is not data: a plain mock leaves it out (undefined), like a function.
    mockType: () => createMockDataFn<RegExp>(),
    mockTypeExpect: 'skip',
    mockTypeReflect: 'not-supported',
    factoryThrows: true,
    getSamples: () => ({valid: [], invalid: []}),
  }),

  string: defineValidationCase<string>({
    title: 'String',
    description: 'The `string` primitive uses strict `typeof === "string"`, accepting the empty string.',
    validateNotes: 'Strict typeof === "string". The empty string ("") is accepted.',
    validate: () => createValidateFn<string>(undefined, {typedInput: true}),
    standardSchema: () => createStandardSchema<string>(),
    validateDataOnly: () => createValidateFn<DataOnly<string>>(undefined, {typedInput: true}),
    validateSchema: () => createValidateFn(TF.string(), {typedInput: true}),
    deserializeValidate: () => deserializeValidate<string>(undefined, {typedInput: true}),
    validateReflect: () => {
      const v: string = 'hello';
      return createValidateFn(v, {typedInput: true});
    },
    deserializeValidateReflect: () => {
      const v: string = 'hello';
      return deserializeValidate(v, {typedInput: true});
    },
    getValidationErrors: () => createGetValidationErrorsFn<string>(undefined, {typedInput: true}),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<string>>(undefined, {typedInput: true}),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(TF.string(), {typedInput: true}),
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<string>(undefined, {typedInput: true}),
    getValidationErrorsReflect: () => {
      const v: string = 'hello';
      return createGetValidationErrorsFn(v, {typedInput: true});
    },
    deserializeGetValidationErrorsReflect: () => {
      const v: string = 'hello';
      return deserializeGetValidationErrors(v, {typedInput: true});
    },
    mockType: () => createMockDataFn<string>(),
    mockTypeReflect: () => {
      const v: string = 'hello';
      return createMockDataFn(v);
    },
    getSamples: () => ({
      valid: ['hello', ''],
      invalid: [2, null, undefined, true],
    }),
    getExpectedErrors: () => [
      [{path: [], expected: 'string'}],
      [{path: [], expected: 'string'}],
      [{path: [], expected: 'string'}],
      [{path: [], expected: 'string'}],
    ],
  }),

  symbol: defineValidationCase<unknown>({
    title: 'Symbol',
    description: 'The bare `symbol` primitive is unsupported at root, so the factory throws on first call.',
    validateNotes: [
      'Symbol at root is unsupported — identity does not survive across realms or round-trips, so a `typeof === "symbol"` check would give false confidence. The Go pipeline renders the factory as alwaysThrow (codes validate-symbol-root / validation-errors-symbol-root), and the very first `createXxx<symbol>()` call throws.',
    ],
    // @mion-downgrade-error validate-symbol-root
    validate: () => createValidateFn<symbol>(),
    // @mion-downgrade-error validation-errors-symbol-root validate-symbol-root
    standardSchema: () => createStandardSchema<symbol>(),
    validateDataOnly: () => createValidateFn<DataOnly<symbol>>(),
    // Bare symbol is unsupported at root — the value-first `RT.symbol()` resolves
    // the same alwaysThrow factory, so this thunk throws like the type-first form.
    // @mion-downgrade-error validate-symbol-root
    validateSchema: () => createValidateFn(RT.symbol()),
    // @mion-downgrade-error validate-symbol-root
    deserializeValidate: () => deserializeValidate<symbol>(),
    validateReflect: () => {
      const v: symbol = Symbol();
      // @mion-downgrade-error validate-symbol-root
      return createValidateFn(v);
    },
    deserializeValidateReflect: () => {
      const v: symbol = Symbol();
      // @mion-downgrade-error validate-symbol-root
      return deserializeValidate(v);
    },
    // @mion-downgrade-error validation-errors-symbol-root
    getValidationErrors: () => createGetValidationErrorsFn<symbol>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<symbol>>(),
    // @mion-downgrade-error validation-errors-symbol-root
    getValidationErrorsSchema: () => createGetValidationErrorsFn(RT.symbol()),
    // @mion-downgrade-error validation-errors-symbol-root
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<symbol>(),
    getValidationErrorsReflect: () => {
      const v: symbol = Symbol();
      // @mion-downgrade-error validation-errors-symbol-root
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrorsReflect: () => {
      const v: symbol = Symbol();
      // @mion-downgrade-error validation-errors-symbol-root
      return deserializeGetValidationErrors(v);
    },
    mockType: () => createMockDataFn<symbol>(),
    mockTypeReflect: () => {
      const v: symbol = Symbol();
      return createMockDataFn(v);
    },
    factoryThrows: true,
    getSamples: () => ({valid: [], invalid: []}),
  }),

  undefined: defineValidationCase<undefined>({
    title: 'Undefined',
    description: 'A strict `=== undefined` check treats undefined as distinct from null and other falsy values.',
    validateNotes: ['Strict === undefined check. `null`, `0`, `""`, `false`, `{}`, `[]` are all rejected.'],
    validate: () => createValidateFn<undefined>(undefined, {typedInput: true}),
    standardSchema: () => createStandardSchema<undefined>(),
    validateDataOnly: () => createValidateFn<DataOnly<undefined>>(undefined, {typedInput: true}),
    validateSchema: () => createValidateFn(RT.literal(undefined), {typedInput: true}),
    deserializeValidate: () => deserializeValidate<undefined>(undefined, {typedInput: true}),
    validateReflect: () => {
      const v: undefined = undefined;
      return createValidateFn(v, {typedInput: true});
    },
    deserializeValidateReflect: () => {
      const v: undefined = undefined;
      return deserializeValidate(v, {typedInput: true});
    },
    getValidationErrors: () => createGetValidationErrorsFn<undefined>(undefined, {typedInput: true}),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<undefined>>(undefined, {typedInput: true}),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(RT.literal(undefined), {typedInput: true}),
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<undefined>(undefined, {typedInput: true}),
    getValidationErrorsReflect: () => {
      const v: undefined = undefined;
      return createGetValidationErrorsFn(v, {typedInput: true});
    },
    deserializeGetValidationErrorsReflect: () => {
      const v: undefined = undefined;
      return deserializeGetValidationErrors(v, {typedInput: true});
    },
    mockType: () => createMockDataFn<undefined>(),
    mockTypeReflect: () => {
      const v: undefined = undefined;
      return createMockDataFn(v);
    },
    getSamples: () => ({
      valid: [undefined],
      invalid: [null, 42, 'hello', 0, '', false, {}, []],
    }),
    getExpectedErrors: () => [
      [{path: [], expected: 'undefined'}],
      [{path: [], expected: 'undefined'}],
      [{path: [], expected: 'undefined'}],
      [{path: [], expected: 'undefined'}],
      [{path: [], expected: 'undefined'}],
      [{path: [], expected: 'undefined'}],
      [{path: [], expected: 'undefined'}],
      [{path: [], expected: 'undefined'}],
    ],
  }),

  void: defineValidationCase<void>({
    title: 'Void',
    description: 'The `void` type validates like undefined, accepting undefined and a bare function return but rejecting null.',
    validateNotes: [
      'TS DIVERGENCE: `void` validates like `undefined` — it accepts `undefined` (and a bare `(): void => {}` return) but rejects `null`, unlike a `null | undefined` type.',
    ],
    validate: () => createValidateFn<void>(undefined, {typedInput: true}),
    standardSchema: () => createStandardSchema<void>(),
    validateDataOnly: () => createValidateFn<DataOnly<void>>(undefined, {typedInput: true}),
    validateSchema: () => createValidateFn(RT.void(), {typedInput: true}),
    deserializeValidate: () => deserializeValidate<void>(undefined, {typedInput: true}),
    validateReflect: () => {
      const v: void = undefined;
      return createValidateFn(v, {typedInput: true});
    },
    deserializeValidateReflect: () => {
      const v: void = undefined;
      return deserializeValidate(v, {typedInput: true});
    },
    getValidationErrors: () => createGetValidationErrorsFn<void>(undefined, {typedInput: true}),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<void>>(undefined, {typedInput: true}),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(RT.void(), {typedInput: true}),
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<void>(undefined, {typedInput: true}),
    getValidationErrorsReflect: () => {
      const v: void = undefined;
      return createGetValidationErrorsFn(v, {typedInput: true});
    },
    deserializeGetValidationErrorsReflect: () => {
      const v: void = undefined;
      return deserializeGetValidationErrors(v, {typedInput: true});
    },
    mockType: () => createMockDataFn<void>(),
    mockTypeReflect: () => {
      const v: void = undefined;
      return createMockDataFn(v);
    },
    getSamples: () => {
      function vd(): void {}
      return {
        valid: [undefined, vd()],
        invalid: [null, 42, 'hello'],
      };
    },
    getExpectedErrors: () => [[{path: [], expected: 'void'}], [{path: [], expected: 'void'}], [{path: [], expected: 'void'}]],
  }),

  // `unknown` — like `any`, every value passes. The unknown kind
  // reuses the any-kind emit (no validate emit), so both kinds
  // collapse to a noop validator. The reference suite skips this; we
  // include it here for full TS keyword coverage so a regression
  // can't silently change the always-pass semantics.
  unknown: defineValidationCase<unknown>({
    scriptc: {skip: 'non-strict', reason: 'marker-scriptc-any-or-unknown', version: '0.5.1'},
    title: 'Unknown',
    description: 'The `unknown` keyword produces a no-op validator that accepts every value, same as `any`.',
    validateNotes: 'No-op validator — `unknown` accepts every value, same as `any`. Equivalent to `() => true`.',
    validate: () => createValidateFn<unknown>(),
    standardSchema: () => createStandardSchema<unknown>(),
    validateDataOnly: () => createValidateFn<DataOnly<unknown>>(),
    validateSchema: () => createValidateFn(RT.unknown()),
    deserializeValidate: () => deserializeValidate<unknown>(),
    validateReflect: () => {
      const v: unknown = null;
      return createValidateFn(v);
    },
    deserializeValidateReflect: () => {
      const v: unknown = null;
      return deserializeValidate(v);
    },
    getValidationErrors: () => createGetValidationErrorsFn<unknown>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<unknown>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(RT.unknown()),
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<unknown>(),
    getValidationErrorsReflect: () => {
      const v: unknown = null;
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrorsReflect: () => {
      const v: unknown = null;
      return deserializeGetValidationErrors(v);
    },
    mockType: () => createMockDataFn<unknown>(),
    mockTypeReflect: () => {
      const v: unknown = null;
      return createMockDataFn(v);
    },
    getSamples: () => ({
      valid: [null, undefined, 42, 'hello', true, {}, [], Symbol(), () => null, new Date()],
      invalid: [],
    }),
    // Typed: an untyped `[]` is a `never[]`, which a scriptc build lays out as a number list.
    getExpectedErrors: (): RTValidationError[][] => [],
  }),
} satisfies Record<string, ValidationCaseRun>;
