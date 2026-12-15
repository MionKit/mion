// cloning / Records — index-signature shapes. Signature-matched keys ARE
// declared shape: the clone copies every one of them onto a fresh object
// (values exact-shape-cloned), whether the signature stands alone or sits
// beside named properties. Case keys mirror serialization/Records.ts;
// cloning-only cases are appended at the end of the map.

import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
import type {CloneData, CloningCaseRun} from './types.ts';
import {defineCloneCase} from '../../util/cloningAsserts.ts';

// Identity-stable symbol keys: the twice-called getTestData builder must
// produce the SAME symbol keys both times (a fresh `Symbol('key3')` per call
// would make the untouched-twin comparison non-deterministic).
const key3 = Symbol('key3');
const key4 = Symbol('key4');

export const RECORDS: Readonly<Record<string, CloningCaseRun>> = {
  index_property: defineCloneCase<{[key: string]: string}>({
    title: 'Index property',
    description:
      'Root `{[key: string]: string}` dynamic-key record clones every key/value pair (and the empty object) onto a fresh plain object, the atomic string values passing by value.',
    clone: () => createRemoveUnknownKeysFn<{[key: string]: string}>(),
    getTestData: (): CloneData<{[key: string]: string}> => ({values: [{key1: 'value1', key2: 'value2'}, {}]}),
  }),
  index_property_and_prop: defineCloneCase<{a: string; [key: string]: string}>({
    title: 'Property and index',
    description:
      'Root `{a: string; [key: string]: string}` clones the declared `a` alongside any number of dynamic string keys — named and signature-matched keys are both declared shape.',
    clone: () => createRemoveUnknownKeysFn<{a: string; [key: string]: string}>(),
    getTestData: (): CloneData<{a: string; [key: string]: string}> => ({values: [{a: 'helloA'}, {a: 'helloA', b: 'helloB'}]}),
  }),
  index_property_extra: defineCloneCase<{a: string; b: number; [key: string]: string | number}>({
    title: 'Index with unions',
    description:
      'Root `{a: string; b: number; [key: string]: string | number}` clones declared props and dynamic keys alike, the atomic string-or-number values passing by value.',
    cloneNotes:
      'The `string | number` index value is an atomic-only union — it clones fine; only object-bearing unions make the clone factory throw.',
    clone: () => createRemoveUnknownKeysFn<{a: string; b: number; [key: string]: string | number}>(),
    getTestData: () => ({values: [{key1: 'value1', key2: 'value2', a: 'extra1', b: 123}]}),
  }),
  multiple_index_props: defineCloneCase<{[key: string]: string; [key: number]: string; [abc: symbol]: Date}>({
    title: 'Multiple index signatures',
    description:
      'Root `{[key: string]: string; [key: number]: string; [abc: symbol]: Date}` clones string-, number- and symbol-keyed entries onto the fresh object: the symbol signature declares every symbol key, so each one is copied.',
    cloneNotes:
      'Symbol-keyed entries keep their key and get a fresh Date; numeric keys are stored as string property keys and copy as such.',
    clone: () => createRemoveUnknownKeysFn<{[key: string]: string; [key: number]: string; [abc: symbol]: Date}>(),
    getTestData: (): CloneData<{[key: string]: string; [key: number]: string; [abc: symbol]: Date}> => {
      const objWithSymbolKeys = {
        key1: 'value1',
        key2: 'value2',
        [key3]: new Date('2000-08-06T02:13:00.000Z'),
        [key4]: new Date('2000-08-06T02:13:00.000Z'),
      };
      // Numeric keys exercise the [key: number] index signature: JS stores them
      // as string property keys and the clone copies them as string keys.
      // (`{5: 'five'}` and `{'5': 'five'}` are the same object.)
      const objWithNumericKeys = {0: 'zero', 5: 'five', key1: 'value1'};
      return {
        values: [{key1: 'value1', key2: 'value2'}, objWithSymbolKeys, objWithNumericKeys],
        expected: [
          {key1: 'value1', key2: 'value2'},
          {
            key1: 'value1',
            key2: 'value2',
            [key3]: new Date('2000-08-06T02:13:00.000Z'),
            [key4]: new Date('2000-08-06T02:13:00.000Z'),
          },
          {0: 'zero', 5: 'five', key1: 'value1'},
        ],
      };
    },
  }),
  index_property_nested: defineCloneCase<{[key: string]: {[key: string]: number}}>({
    title: 'Nested index',
    description:
      'Root `{[key: string]: {[key: string]: number}}` deep-clones both levels of dynamic keys with a fresh object per level, the atomic number values passing by value.',
    clone: () => createRemoveUnknownKeysFn<{[key: string]: {[key: string]: number}}>(),
    getTestData: () => ({values: [{key1: {nestedKey1: 1, nestedKey2: 2}}]}),
  }),
  index_property_nested_date: defineCloneCase<{[key: string]: {[key: string]: Date}}>({
    title: 'Nested Date index',
    description:
      'Root `{[key: string]: {[key: string]: Date}}` deep-clones both levels of dynamic keys and rebuilds each innermost `Date` as a fresh equal instance.',
    clone: () => createRemoveUnknownKeysFn<{[key: string]: {[key: string]: Date}}>(),
    getTestData: () => ({
      values: [
        {
          key1: {
            nestedKey1: new Date('2000-08-06T02:13:00.000Z'),
            nestedKey2: new Date('2000-08-06T02:13:00.000Z'),
          },
        },
      ],
    }),
  }),
  index_property_bigint: defineCloneCase<{[key: string]: bigint}>({
    title: 'Bigint index',
    description:
      'Root `{[key: string]: bigint}` copies every dynamic key onto a fresh object, the bigint primitives passing by value with no decimal-string round-trip.',
    clone: () => createRemoveUnknownKeysFn<{[key: string]: bigint}>(),
    getTestData: (): CloneData<{[key: string]: bigint}> => ({
      values: [
        {key1: 1n, key2: 2n},
        {hello: 1n, world: 2n},
      ],
    }),
  }),
  index_property_non_root: defineCloneCase<{b: string; c: {a: string; [key: string]: string}}>({
    title: 'Non-root index',
    description:
      'Root `{b: string; c: {...}}` with the index signature only on the nested `c` clones the fixed root shape plus every dynamic nested key beside the declared `a`.',
    clone: () => createRemoveUnknownKeysFn<{b: string; c: {a: string; [key: string]: string}}>(),
    getTestData: () => ({values: [{b: 'hello', c: {a: 'world', c: 'world'}}]}),
  }),
  atomicValues: defineCloneCase<{[key: string]: number}>({
    title: 'record of atomics',
    description: 'An index signature over atomic values copies every key onto a fresh object.',
    clone: () => createRemoveUnknownKeysFn<{[key: string]: number}>(),
    getTestData: () => ({values: [{a: 1, b: 2, anyOther: 3}]}),
  }),
  objectValues: defineCloneCase<{[key: string]: {a: string}}>({
    title: 'record of objects',
    description: 'An index signature over object values copies every key, exact-shape-cloning each value (their extras drop).',
    clone: () => createRemoveUnknownKeysFn<{[key: string]: {a: string}}>(),
    getTestData: () => ({
      values: [{k1: {a: 'x', extra: 1}, k2: {a: 'y'}}],
      expected: [{k1: {a: 'x'}, k2: {a: 'y'}}],
    }),
  }),
  mixedNamedAndSig: defineCloneCase<{name: string; [key: string]: string}>({
    title: 'named props + index signature',
    description: 'Named properties and signature-matched keys are BOTH declared shape — the clone copies both.',
    cloneNotes:
      'Regression guard: an early emit filtered atomic index signatures as "non-contributing", which silently dropped every signature-matched key from the clone.',
    clone: () => createRemoveUnknownKeysFn<{name: string; [key: string]: string}>(),
    getTestData: () => ({values: [{name: 'ada', role: 'admin', team: 'core'}]}),
  }),
};
