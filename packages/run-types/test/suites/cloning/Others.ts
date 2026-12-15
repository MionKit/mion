// cloning / Others — remaining native shapes. RegExp is not data, so the
// clone shares the instance by reference (lastIndex and all), like a
// function. Non-serializable natives (Int8Array, Promise) are opaque
// handles the serializers alwaysThrow on — the value-level clone instead
// passes them through at roots and container slots and drops them from
// object shapes (the DataOnly projection): copying a handle would be
// wrong, not just slow.

import {expect} from 'vitest';
import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
import type {CloningCaseRun} from './types.ts';
import {defineCloneCase} from '../../util/cloningAsserts.ts';

// Identity-stable opaque handles (shared by reference across the twice-called
// builders, like the function consts elsewhere in the suite).
const typedA = new Int8Array([1, 2, 3]);
const typedB = new Int8Array([4, 5]);

// Module-level const so both getTestData() calls return the SAME reference
// (promises pass through by reference; a per-call Promise.resolve() would
// break the untouched-twin comparison).
const rootPromise: Promise<string> = Promise.resolve('done');

function advancedRegExp(): RegExp {
  const re = /ab/g;
  re.exec('abab'); // advance lastIndex to 2
  return re;
}

export const OTHERS: Readonly<Record<string, CloningCaseRun>> = {
  promise_jsonStringify_error: defineCloneCase<Promise<string>>({
    title: 'Root Promise',
    description: 'A root `Promise<string>` is an opaque handle with no data shape to rebuild — it passes through by reference.',
    cloneNotes:
      'Divergence from the serializers: they render a root Promise as an alwaysThrow factory, while the value-level clone shares the handle — copying a pending Promise would be wrong, not just slow.',
    clone: () => createRemoveUnknownKeysFn<Promise<string>>(),
    getTestData: () => ({values: [rootPromise]}),
    passThrough: true,
  }),
  non_serializable: defineCloneCase<Int8Array>({
    title: 'Root Int8Array',
    description: 'A root `Int8Array` is an opaque native handle — it passes through by reference.',
    cloneNotes:
      'Divergence from the serializers: they render a root Int8Array as an alwaysThrow factory, while the value-level clone shares the handle (no declared data shape to rebuild).',
    clone: () => createRemoveUnknownKeysFn<Int8Array>(),
    getTestData: () => ({values: [new Int8Array([1, 2, 3])]}),
    passThrough: true,
  }),
  non_serializable_interface: defineCloneCase<{a: Int8Array}>({
    title: 'Int8Array in interface',
    description:
      'A declared `Int8Array`-typed member is KEPT on the clone, shared by reference — opaque handles cannot be rebuilt, and declared members are never dropped.',
    cloneNotes:
      'The build emits a unknown-keys-non-data-shared advisory naming the shared member; writes through the shared handle are visible on both sides (overrideRemoveUnknownKeys is the escape hatch).',
    clone: () => createRemoveUnknownKeysFn<{a: Int8Array}>(),
    getTestData: () => ({values: [{a: typedA}]}),
  }),
  non_serializable_array: defineCloneCase<Int8Array[]>({
    title: 'Int8Array in array',
    description:
      'An `Int8Array[]` root clones to a fresh array (containers are never shared); the opaque elements ride along by reference.',
    cloneNotes:
      'Divergence from the serializers: a non-serializable element position alwaysThrows there, while the clone slices a fresh container and shares the opaque element handles.',
    clone: () => createRemoveUnknownKeysFn<Int8Array[]>(),
    // The isolation walker excludes opaque handles (typed arrays share by
    // contract), so real samples are expressible: fresh outer array, shared
    // Int8Array elements.
    getTestData: () => ({values: [[typedA, typedB], []]}),
  }),
  non_serializable_tuple: defineCloneCase<[Int8Array]>({
    title: 'Int8Array in tuple',
    description:
      'A tuple with an `Int8Array` slot clones to a fresh array (tuples ride arrays); the opaque slot value rides along by reference.',
    cloneNotes:
      'Divergence from the serializers: a non-serializable tuple slot alwaysThrows there, while the clone slices a fresh container and shares the opaque slot handle.',
    clone: () => createRemoveUnknownKeysFn<[Int8Array]>(),
    getTestData: () => ({values: [[typedA]]}),
  }),
  regexp: defineCloneCase<{re: RegExp}>({
    title: 'RegExp',
    description: 'A RegExp is not data (DataOnly strips it), so the clone shares the very same instance, like a function.',
    clone: () => createRemoveUnknownKeysFn<{re: RegExp}>(),
    getTestData: () => ({values: [{re: advancedRegExp()}]}),
    verifyClone: (out, input) => {
      const re = (out as {re: RegExp}).re;
      expect(re).toBe((input as {re: RegExp}).re);
      expect(re.lastIndex).toBe(2);
    },
  }),
  regexpRoot: defineCloneCase<RegExp>({
    title: 'RegExp root',
    description: 'A root RegExp passes through by reference.',
    clone: () => createRemoveUnknownKeysFn<RegExp>(),
    getTestData: () => ({values: [/xy+z/im]}),
    passThrough: true,
  }),
};
