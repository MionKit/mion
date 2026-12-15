// cloning / Arrays — arrays are mutable containers and are ALWAYS fresh:
// `.slice()` when the element type is immutable (a slice IS a deep clone
// then), `.map(clone)` when elements have shape. Opaque elements (symbols)
// pass through by reference INSIDE the fresh container, and circular
// element types clone recursively.

import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
import type {CloningCaseRun} from './types.ts';
import {defineCloneCase} from '../../util/cloningAsserts.ts';

// Module-level consts so both getTestData() calls return the SAME references
// (symbols pass through by reference; a per-call Symbol() would break the
// untouched-twin comparison).
const symbolA = Symbol('a');
const symbolB = Symbol('b');

export const ARRAYS: Readonly<Record<string, CloningCaseRun>> = {
  array: defineCloneCase<string[]>({
    title: 'Array',
    description: 'Root `string[]` clones to a fresh array; the immutable string elements are shared by value.',
    clone: () => createRemoveUnknownKeysFn<string[]>(),
    getTestData: () => ({values: [['hello', 'world'], []]}),
  }),
  array_date: defineCloneCase<Date[]>({
    title: 'Date array',
    description: '`Date[]` rebuilds element-wise — a fresh outer array holding a fresh Date instance per element.',
    clone: () => createRemoveUnknownKeysFn<Date[]>(),
    getTestData: () => ({
      values: [[new Date('2000-08-06T02:13:00.000Z'), new Date('2001-09-07T03:14:00.000Z')], []],
    }),
  }),
  undefined_in_array: defineCloneCase<undefined[]>({
    title: 'Undefined array elements',
    description: '`undefined[]` slots stay `undefined` in the fresh array — a value-level clone has no JSON `null` projection.',
    clone: () => createRemoveUnknownKeysFn<undefined[]>(),
    getTestData: () => ({values: [[undefined, undefined]]}),
  }),
  null_in_array: defineCloneCase<null[]>({
    title: 'Null array elements',
    description: '`null[]` elements pass through as `null` inside a fresh array.',
    clone: () => createRemoveUnknownKeysFn<null[]>(),
    getTestData: () => ({values: [[null, null], []]}),
  }),
  nullable_number_array: defineCloneCase<(number | null)[]>({
    title: 'Nullable number array',
    description: '`(number | null)[]` copies numbers and nulls by value into a fresh array.',
    clone: () => createRemoveUnknownKeysFn<(number | null)[]>(),
    getTestData: () => ({values: [[1, null, 2], [null], []]}),
  }),
  void_in_array: defineCloneCase<void[]>({
    title: 'Void array elements',
    description: '`void[]` normalises to undefined elements, which stay `undefined` in the fresh array.',
    clone: () => createRemoveUnknownKeysFn<void[]>(),
    getTestData: () => ({values: [[undefined, undefined]]}),
  }),
  multi_dimensional: defineCloneCase<string[][]>({
    title: 'Multi-dimensional array',
    description: 'Nested `string[][]` clones fresh at every depth — no inner array is shared, including the empty ones.',
    clone: () => createRemoveUnknownKeysFn<string[][]>(),
    getTestData: () => ({values: [[['hello', 'world'], ['a', 'b'], []], []]}),
  }),
  non_serializable_in_array: defineCloneCase<symbol[]>({
    title: 'Non-serializable array elements',
    description:
      'Unlike serialization, `symbol[]` does not throw — symbols are opaque and pass through by reference inside a fresh array.',
    clone: () => createRemoveUnknownKeysFn<symbol[]>(),
    getTestData: () => ({values: [[symbolA, symbolB], []]}),
  }),
  array_circular: defineCloneCase({
    title: 'Circular array',
    description: 'Self-referential `type CircularArray = CircularArray[]` clones fresh at every recursion level.',
    clone: () => {
      type CircularArray = CircularArray[];
      return createRemoveUnknownKeysFn<CircularArray>();
    },
    getTestData: () => {
      type CircularArray = CircularArray[];
      const arr: CircularArray = [];
      arr.push([]);
      arr[0].push([]);
      arr[0][0].push([]);
      return {values: [arr, []]};
    },
  }),
  atomicElements: defineCloneCase<string[]>({
    title: 'array of atomics',
    description: 'Immutable elements make `.slice()` a complete deep clone — fresh array, shared primitive values.',
    clone: () => createRemoveUnknownKeysFn<string[]>(),
    getTestData: () => ({values: [['a', 'b'], []]}),
  }),
  objectElements: defineCloneCase<Array<{a: string}>>({
    title: 'array of objects',
    description: 'Object elements rebuild element-wise with fresh identities; element extras drop.',
    clone: () => createRemoveUnknownKeysFn<Array<{a: string}>>(),
    getTestData: () => ({
      values: [
        [
          {a: 'x', extra: 1},
          {a: 'y', extra: 2},
        ],
      ],
      expected: [[{a: 'x'}, {a: 'y'}]],
    }),
  }),
  nestedArrays: defineCloneCase<string[][]>({
    title: 'array of arrays',
    description: 'Outer and inner arrays are both fresh (containers are never shared, even when the leaves are atomic).',
    clone: () => createRemoveUnknownKeysFn<string[][]>(),
    getTestData: () => ({values: [[['a'], ['b', 'c']]]}),
  }),
  readonly_array: defineCloneCase<readonly string[]>({
    title: 'readonly array',
    description: 'A `readonly` array is a compile-time view — the clone is a fresh mutable array with the same values.',
    clone: () => createRemoveUnknownKeysFn<readonly string[]>(),
    getTestData: () => ({values: [['a', 'b'] as readonly string[]]}),
  }),
};
