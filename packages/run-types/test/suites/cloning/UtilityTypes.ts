// cloning / UtilityTypes: utility types reach the emitter as their resolved shapes; an Exclude/Extract that
// resolves to an object-bearing union throws at creation (unknown-keys-object-union).

import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
import type {CloneData, CloningCaseRun} from './types.ts';
import {defineCloneCase} from '../../util/cloningAsserts.ts';

export const UTILITY_TYPES: Readonly<Record<string, CloningCaseRun>> = {
  awaited: defineCloneCase<Awaited<Promise<{a: string; b: number; c: Date}>>>({
    title: 'Awaited',
    description:
      '`Awaited<Promise<T>>` unwraps the promise at the type level, so the clone rebuilds the resolved object `{a: string; b: number; c: Date}` fresh, re-wrapping the Date.',
    clone: () => createRemoveUnknownKeysFn<Awaited<Promise<{a: string; b: number; c: Date}>>>(),
    getTestData: () => ({values: [{a: 'hello', b: 1, c: new Date('2000-08-06T02:13:00.000Z')}]}),
  }),
  exclude_atomic: defineCloneCase<Exclude<'name' | 'age' | number, 'age'>>({
    title: 'Exclude',
    description:
      "`Exclude<'name' | 'age' | number, 'age'>` resolves to the primitive union `'name' | number`, whose members are all immutable — the value passes through.",
    clone: () => createRemoveUnknownKeysFn<Exclude<'name' | 'age' | number, 'age'>>(),
    getTestData: () => ({values: ['name', 3, 4]}),
    passThrough: true,
  }),
  exclude_objects: defineCloneCase({
    title: 'Exclude objects',
    description:
      '`Exclude<Shape, Circle>` resolves to the object-bearing union `Square | Triangle`, which the clone factory rejects at creation (unknown-keys-object-union) — no runtime arm discrimination.',
    cloneNotes:
      'Narrow to one arm before cloning (one factory per arm), or restructure into a single object with optional props — the same workaround as any object-bearing union.',
    clone: () => {
      type Circle = {kind: 'circle'; radius: number};
      type Square = {kind: 'square'; x: number};
      type Triangle = {kind: 'triangle'; x: number; y: number};
      type Shape = Circle | Square | Triangle;
      // @mion-downgrade-error unknown-keys-object-union
      return createRemoveUnknownKeysFn<Exclude<Shape, Circle>>();
    },
    getTestData: () => ({values: []}),
    factoryThrows: true,
  }),
  required_properties: defineCloneCase<Required<{name?: string; age?: number; createdAt?: Date}>>({
    title: 'Required',
    description:
      '`Required<{name?; age?; createdAt?: Date}>` strips the `?` modifiers, and the resolved all-required object rebuilds fresh with a re-wrapped `createdAt` Date.',
    clone: () => createRemoveUnknownKeysFn<Required<{name?: string; age?: number; createdAt?: Date}>>(),
    getTestData: () => ({
      values: [{name: 'John', age: 30, createdAt: new Date('2000-08-06T02:13:00.000Z')}],
    }),
  }),
  extract_atomic: defineCloneCase<Extract<'name' | 'age' | 'createdAt', 'name' | 'createdAt'>>({
    title: 'Extract',
    description:
      "`Extract<'name' | 'age' | 'createdAt', 'name' | 'createdAt'>` resolves to the literal union `'name' | 'createdAt'` — immutable members, so the value passes through.",
    clone: () => createRemoveUnknownKeysFn<Extract<'name' | 'age' | 'createdAt', 'name' | 'createdAt'>>(),
    getTestData: () => ({values: ['name']}),
    passThrough: true,
  }),
  extract_objects: defineCloneCase({
    title: 'Extract objects',
    description:
      '`Extract<Shape, ToExtract>` resolves to the object-bearing union `Square | Triangle`, which the clone factory rejects at creation (unknown-keys-object-union) — no runtime arm discrimination.',
    cloneNotes: 'Narrow to one arm before cloning (one factory per arm) — the same workaround as any object-bearing union.',
    clone: () => {
      type Shape = {kind: 'circle'; radius: number} | {kind: 'square'; x: number} | {kind: 'triangle'; x: number; y: number};
      type ToExtract = {kind: 'square'; x: number} | {kind: 'triangle'; x: number; y: number};
      // @mion-downgrade-error unknown-keys-object-union
      return createRemoveUnknownKeysFn<Extract<Shape, ToExtract>>();
    },
    getTestData: () => ({values: []}),
    factoryThrows: true,
  }),
  partial_properties: defineCloneCase<Partial<{name: string; age: number; createdAt: Date}>>({
    title: 'Partial',
    description:
      '`Partial<{name; age; createdAt: Date}>` makes every property optional, and the clone keeps absent optionals ABSENT — no `key: undefined` placeholders — while present props copy fresh.',
    clone: () => createRemoveUnknownKeysFn<Partial<{name: string; age: number; createdAt: Date}>>(),
    getTestData: () => {
      const createdAt = new Date('2000-08-06T02:13:00.000Z');
      return {values: [{name: 'John'}, {age: 30}, {createdAt}, {}]};
    },
  }),
  pick_properties: defineCloneCase<Pick<{name: string; age: number; createdAt: Date; email: string}, 'name' | 'createdAt'>>({
    title: 'Pick',
    description:
      "`Pick<{name; age; createdAt: Date; email}, 'name' | 'createdAt'>` resolves to `{name: string; createdAt: Date}`, which rebuilds fresh — the unpicked keys are not part of the declared shape.",
    clone: () =>
      createRemoveUnknownKeysFn<Pick<{name: string; age: number; createdAt: Date; email: string}, 'name' | 'createdAt'>>(),
    getTestData: () => ({values: [{name: 'John', createdAt: new Date('2000-08-06T02:13:00.000Z')}]}),
  }),
  omit_properties: defineCloneCase<Omit<{name: string; age: number; createdAt: Date; email: string}, 'email'>>({
    title: 'Omit',
    description:
      "`Omit<{name; age; createdAt: Date; email}, 'email'>` resolves to the email-less object, which rebuilds fresh with a re-wrapped `createdAt` Date.",
    clone: () => createRemoveUnknownKeysFn<Omit<{name: string; age: number; createdAt: Date; email: string}, 'email'>>(),
    getTestData: () => ({values: [{name: 'John', age: 30, createdAt: new Date('2000-08-06T02:13:00.000Z')}]}),
  }),
  record_type: defineCloneCase<Record<string, Date>>({
    title: 'Record',
    description:
      '`Record<string, Date>` resolves to a string index signature over Date values — the clone copies every key onto a fresh object and re-wraps each Date, with the empty object as a boundary sample.',
    clone: () => createRemoveUnknownKeysFn<Record<string, Date>>(),
    getTestData: (): CloneData<Record<string, Date>> => ({
      values: [
        {
          key1: new Date('2000-08-06T02:13:00.000Z'),
          key2: new Date('2001-09-07T03:14:00.000Z'),
        },
        {},
      ],
    }),
  }),
  intersection: defineCloneCase<{a: string} & {b: number}>({
    title: 'intersection',
    description: 'An intersection of object types flattens structurally and clones like a plain object — extras drop.',
    clone: () => createRemoveUnknownKeysFn<{a: string} & {b: number}>(),
    getTestData: () => ({
      values: [{a: 'x', b: 1, extra: true}],
      expected: [{a: 'x', b: 1}],
    }),
  }),
};
