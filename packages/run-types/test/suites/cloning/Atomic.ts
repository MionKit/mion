// cloning / Atomic mirrors the serialization suite's keys. Most rows pass through: primitives compare by value, and
// copying an opaque handle would be wrong (`overrideRemoveUnknownKeys<T>()` is the escape hatch).
// `Date` clones fresh; a `RegExp` is not data and is shared.

import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
import type {CloneData, CloningCaseRun} from './types.ts';
import {defineCloneCase, defineNeverCloneCase} from '../../util/cloningAsserts.ts';
import {untyped} from '../../util/untyped.ts';

// The serialization suite's enum, so the `enum_color` case mirrors its case.
enum Color {
  Red = 'red',
  Green = 'green',
  Blue = 'blue',
}

// Module-level const so both getTestData() calls return the SAME reference
// (functions pass through by reference; a per-call closure would break the
// untouched-twin comparison).
const opaqueFn = () => 1;

// Identity-stable symbols for the pass-through case (fresh Symbol() per
// builder call would break the untouched-twin compare).
const symA = Symbol('cloneA');
const symB = Symbol('cloneB');

export const ATOMIC: Readonly<Record<string, CloningCaseRun>> = {
  string: defineCloneCase<string>({
    title: 'string',
    description: 'Root `string` passes through by value — primitives have no identity to refresh.',
    cloneNotes: 'Primitives compare by value; `clone(x) === x` is the correct and only possible result.',
    clone: () => createRemoveUnknownKeysFn<string>(),
    getTestData: () => ({values: ['hello', '', 'world', '', '你好', 'مرحبا', 'Здравствуйте', '🌍🚀✨']}),
    passThrough: true,
  }),
  number: defineCloneCase<number>({
    title: 'number',
    description: 'Root `number` passes through by value; samples span integers, fractions, and the JS extremes.',
    clone: () => createRemoveUnknownKeysFn<number>(),
    getTestData: () => ({
      values: [
        0,
        99,
        -1,
        1.1,
        -1.1,
        1988,
        2045,
        2 ** 31,
        Number.MAX_SAFE_INTEGER,
        Number.MIN_SAFE_INTEGER,
        Number.MIN_VALUE,
        Number.MAX_VALUE,
      ],
    }),
    passThrough: true,
  }),
  number_not_supported: defineCloneCase<number>({
    title: 'number edge cases',
    description: 'Infinity / -Infinity / NaN pass through unchanged — unlike JSON serialization, which nulls them.',
    cloneNotes: 'Pass-through equality uses Object.is semantics, so the NaN sample compares fine.',
    clone: () => createRemoveUnknownKeysFn<number>(),
    getTestData: () => ({values: [Number.POSITIVE_INFINITY, Number.NEGATIVE_INFINITY, Number.NaN]}),
    passThrough: true,
  }),
  regexp: defineCloneCase<RegExp>({
    title: 'regexp',
    description:
      'Root `RegExp` passes through by reference: a RegExp is not data (DataOnly strips it), so the clone shares it like a function.',
    cloneNotes: 'Opaque atom: the pattern is code, not data, so there is nothing to rebuild; the reference is shared.',
    clone: () => createRemoveUnknownKeysFn<RegExp>(),
    getTestData: () => ({values: [/abc/, /xyz/i, /\d+/g, /^[a-z]+$/]}),
    passThrough: true,
  }),
  bigint: defineCloneCase<bigint>({
    title: 'bigint',
    description: 'Root `bigint` passes through by value (no JSON-style string projection — this is a value-level clone).',
    clone: () => createRemoveUnknownKeysFn<bigint>(),
    getTestData: () => ({values: [1n, 0n, -1n, -123456789012345678901234567890n, 18446744073709551616n]}),
    passThrough: true,
  }),
  boolean: defineCloneCase<boolean>({
    title: 'boolean',
    description: 'Root `boolean` passes through by value.',
    clone: () => createRemoveUnknownKeysFn<boolean>(),
    getTestData: () => ({values: [true, false]}),
    passThrough: true,
  }),
  any: defineCloneCase<any>({
    scriptc: {skip: 'non-strict', reason: 'marker-scriptc-any-or-unknown', version: '0.5.1'},
    title: 'any',
    description: '`any` declares no shape, so the value passes through by reference — even the object and array samples.',
    cloneNotes: 'Opaque pass-through: with nothing declared there is nothing to rebuild; declare a shape to get a fresh graph.',
    clone: () => createRemoveUnknownKeysFn<any>(),
    getTestData: () => ({values: [42, 'hello', true, null, 0, -1, 1.1, {a: 1, b: 2}, [1, 2, 3, null]]}),
    passThrough: true,
  }),
  not_supported_any: defineCloneCase<any>({
    scriptc: {skip: 'non-strict', reason: 'marker-scriptc-any-or-unknown', version: '0.5.1'},
    title: 'any edge cases',
    description: 'undefined / Date / bigint break JSON under `any`, but a clone has no wire — they pass through untouched.',
    clone: () => createRemoveUnknownKeysFn<any>(),
    getTestData: () => ({values: [undefined, [undefined, 123, null], new Date('2000-08-06T02:13:00.000Z'), BigInt(1)]}),
    passThrough: true,
  }),
  null: defineCloneCase<null>({
    title: 'null',
    description: 'Root `null` passes through.',
    clone: () => createRemoveUnknownKeysFn<null>(),
    getTestData: () => ({values: [null]}),
    passThrough: true,
  }),
  undefined: defineCloneCase<undefined>({
    title: 'undefined',
    description: 'Root `undefined` passes through — nothing to rebuild, and no wire format to lose it in.',
    clone: () => createRemoveUnknownKeysFn<undefined>(),
    getTestData: () => ({values: [undefined]}),
    passThrough: true,
  }),
  date: defineCloneCase<Date>({
    title: 'date',
    description: 'Root `Date` clones fresh — a new instance rebuilt from `getTime()`, deep-equal to the input.',
    cloneNotes: 'Object-typed atom, so not pass-through: `setTime` on the clone must never touch the input.',
    clone: () => createRemoveUnknownKeysFn<Date>(),
    getTestData: () => ({
      values: [
        new Date('2000-08-06T02:13:00.000Z'),
        new Date('2000-08-06T02:13:00.123Z'),
        new Date(0),
        new Date('1969-12-31T23:59:59.500Z'),
      ],
    }),
  }),
  enum_color: defineCloneCase<Color>({
    title: 'enum',
    description: 'String enum members are plain strings at runtime and pass through by value.',
    clone: () => createRemoveUnknownKeysFn<Color>(),
    getTestData: () => ({values: [Color.Red, Color.Green]}),
    passThrough: true,
  }),
  symbol: defineCloneCase<symbol>({
    title: 'symbol',
    description: 'Root `symbol` passes through by reference — immutable, so identity is the correct clone.',
    cloneNotes: [
      'Serializers render root symbol as alwaysThrow — identity cannot survive a wire round-trip.',
      'A value-level clone has no such limit: symbols are opaque immutable values that pass through.',
    ],
    clone: () => createRemoveUnknownKeysFn<symbol>(),
    getTestData: () => ({values: [symA, symB]}),
    passThrough: true,
  }),
  object: defineCloneCase<object>({
    title: 'object',
    description: 'The TS `object` primitive declares no shape — nothing to rebuild, so the value passes through by reference.',
    cloneNotes: 'Same category as `unknown`; the mirrored sample set includes `null`, which also passes through.',
    clone: () => createRemoveUnknownKeysFn<object>(),
    // A user's own `object` has no static layout in scriptc, so its values run dynamic, like `any` / `unknown`.
    scriptc: {skip: 'non-strict', reason: 'the TS `object` type has no static layout in scriptc', version: '0.5.1'},
    getTestData: (): CloneData<object> => ({values: [{a: 42, b: 'hello'}, untyped(null)]}),
    passThrough: true,
  }),
  void: defineCloneCase<void>({
    title: 'void',
    description: 'Root `void` holds `undefined` at runtime and passes through by value.',
    clone: () => createRemoveUnknownKeysFn<void>(),
    getTestData: () => ({values: [undefined]}),
    passThrough: true,
  }),
  never: defineNeverCloneCase({
    title: 'never',
    description: 'Root `never` has no inhabitants; the clone factory still builds an identity pass-through instead of throwing.',
    cloneNotes: [
      'Serializers render root `never` as alwaysThrow; the value-level clone treats it as opaque pass-through.',
      'With no possible values, the mirrored empty sample set is definitionally complete.',
    ],
    clone: () => createRemoveUnknownKeysFn<never>(),
    getTestData: () => ({values: []}),
    passThrough: true,
  }),
  literal_string: defineCloneCase<'hello'>({
    title: 'string literal',
    description: 'A string-literal type passes through by value.',
    clone: () => createRemoveUnknownKeysFn<'hello'>(),
    getTestData: () => ({values: ['hello']}),
    passThrough: true,
  }),
  literal_number: defineCloneCase<42>({
    title: 'number literal',
    description: 'A number-literal type passes through by value.',
    clone: () => createRemoveUnknownKeysFn<42>(),
    getTestData: () => ({values: [42]}),
    passThrough: true,
  }),
  literal_boolean: defineCloneCase<true>({
    title: 'boolean literal',
    description: 'A boolean-literal type passes through by value.',
    clone: () => createRemoveUnknownKeysFn<true>(),
    getTestData: () => ({values: [true]}),
    passThrough: true,
  }),
  // Target-only cases below: keys with no counterpart in the serialization
  // suite's atomic map, kept as-is.
  function: defineCloneCase<() => number>({
    title: 'function (opaque)',
    description: 'A function-typed root passes through by reference — functions have no declared data shape to rebuild.',
    cloneNotes: 'Opaque pass-through: copying a function (or any resource handle) would be wrong, not just slow.',
    clone: () => createRemoveUnknownKeysFn<() => number>(),
    getTestData: () => ({values: [opaqueFn]}),
    passThrough: true,
  }),
  unknown: defineCloneCase<unknown>({
    scriptc: {skip: 'non-strict', reason: 'marker-scriptc-any-or-unknown', version: '0.5.1'},
    title: 'unknown (unshaped)',
    description: '`unknown` gives the emitter no declared shape — the value passes through by reference.',
    clone: () => createRemoveUnknownKeysFn<unknown>(),
    getTestData: () => ({values: [{anything: 1}]}),
    passThrough: true,
  }),
};
