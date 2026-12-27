import {describe, expect, it} from 'vitest';
import {createValidateFn, getRunType} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';
import {createMockDataFn, type MockNodeHook} from '@mionjs/run-types/mocking';
import {negativeFor} from '../../../src/mocking/mockInvalid.ts';
import {expectSeedsValid, expectSeedsInvalid, seedsWhere} from '../../util/mockSeeds.ts';

describe('a union arm that can never exist is never picked', () => {
  type DeadArm = {a: never} | string;
  type DeadArmDeep = {a: {b: never}; c: number} | [never] | string;
  type DeadFirst = {a: never} | string | number;
  interface MockNoValueLoop {
    a: MockNoValueLoop;
  }

  it('static createMockDataFn<T>()', () => {
    expectSeedsValid(createMockDataFn<DeadArm>(), (value) => typeof value === 'string');
    expectSeedsValid(createMockDataFn<DeadArmDeep>(), (value) => typeof value === 'string');
  });

  it('value-first createMockDataFn(schema)', () => {
    const schema = RT.union([RT.object({a: RT.never()}), TF.string()]);
    expectSeedsValid(createMockDataFn(schema), (value) => typeof value === 'string');
  });

  it('unionIndex counts the arms that are left', () => {
    const mock = createMockDataFn<DeadFirst>();
    expectSeedsValid(mock, (value) => typeof value === 'number', {unionIndex: 1});
    expect(() => mock({mock: {unionIndex: 2}})).toThrow('unionIndex must be between 0 and the number of types in the union.');
  });

  it('a union of only such arms still throws', () => {
    expect(() => createMockDataFn<{a: never} | {b: never}>()({mock: {seed: 1}})).toThrow('Cannot mock never type.');
  });

  it('invalid mocks ignore the arm too', () => {
    expectSeedsInvalid(createMockDataFn<DeadArm>(), createValidateFn<DeadArm>());
  });

  it('a type held only by its own loop throws at the last level', () => {
    const mock = createMockDataFn<MockNoValueLoop>();
    expect(() => mock({mock: {seed: 1, maxMockRecursion: 2}})).toThrow('maxMockRecursion (2) was reached');
  });
});

describe('a union arm with nothing but non-data is never picked', () => {
  type SymbolArm = {a: symbol} | string;
  type SymbolListArm = symbol[] | string;
  type DeadText = {a: never} | string;
  type PromiseArm = {p: Promise<number>} | string;

  it('static createMockDataFn<T>()', () => {
    expectSeedsValid(createMockDataFn<SymbolArm>(), createValidateFn<SymbolArm>());
    expectSeedsValid(createMockDataFn<SymbolListArm>(), createValidateFn<SymbolListArm>());
    expectSeedsValid(createMockDataFn<PromiseArm>(), createValidateFn<PromiseArm>());
  });

  it('value-first createMockDataFn(schema)', () => {
    const schema = RT.union([RT.object({a: RT.symbol()}), TF.string()]);
    expectSeedsValid(createMockDataFn(schema), (value) => typeof value === 'string');
  });

  it('nonDataTypes keeps the arm, as it carries non-data on purpose', () => {
    const picked = seedsWhere(createMockDataFn<SymbolArm>(), (value) => typeof value === 'object', {nonDataTypes: true});
    expect(picked.length).toBeGreaterThan(50);
  });

  it('invalid mocks ignore the arm too', () => {
    expectSeedsInvalid(createMockDataFn<SymbolArm>(), createValidateFn<SymbolArm>());
    expectSeedsInvalid(createMockDataFn<SymbolArm>(), createValidateFn<SymbolArm>(), {nonDataTypes: true});
    // Read as the object arm, the text would be replaced by 'not-an-object', which is a text.
    const union = getRunType<SymbolArm>();
    expect(typeof negativeFor(union, 'text')).not.toBe('string');
    expect(typeof negativeFor(getRunType<DeadText>(), 'text')).not.toBe('string');
  });
});

describe('an optional member that can never exist is always absent', () => {
  type DeadOptional = {a: number; b?: {x: never}; z: number};
  type DeadSlot = [number, {x: never}?];

  it('static createMockDataFn<T>()', () => {
    expectSeedsValid(createMockDataFn<DeadOptional>(), createValidateFn<DeadOptional>());
    expectSeedsValid(createMockDataFn<DeadOptional>(), (value) => (value as {b?: unknown}).b === undefined);
    expectSeedsValid(createMockDataFn<DeadSlot>(), createValidateFn<DeadSlot>());
    expectSeedsValid(createMockDataFn<{a: number; b?: never}>(), createValidateFn<{a: number; b?: never}>());
  });

  it('value-first createMockDataFn(schema)', () => {
    const schema = RT.object({a: TF.number(), b: RT.optional(RT.object({x: RT.never()}))});
    expectSeedsValid(createMockDataFn(schema), createValidateFn(schema));
  });

  it('keeps the presence draw, so the next member does not move', () => {
    const dead = createMockDataFn<DeadOptional>();
    const plain = createMockDataFn<{a: number; b?: null; z: number}>();
    for (let seed = 1; seed <= 20; seed++) expect(dead({mock: {seed}}).z).toBe(plain({mock: {seed}}).z);
  });

  it('a hook cannot bring it back', () => {
    const hook: MockNodeHook<number> = {root: 0, present: () => true};
    expect(createMockDataFn<DeadOptional>()({mock: {seed: 1}, hook}).b).toBeUndefined();
  });
});

describe('a list of values that can never exist is always empty', () => {
  type DeadList = {list: never[]; z: number};

  it('static createMockDataFn<T>()', () => {
    expectSeedsValid(createMockDataFn<never[]>(), (value) => Array.isArray(value) && value.length === 0);
    expectSeedsValid(createMockDataFn<never[]>(), (value) => (value as unknown[]).length === 0, {arrayLength: 3});
    expectSeedsValid(createMockDataFn<[number, ...never[]]>(), (value) => (value as unknown[]).length === 1);
  });

  it('value-first createMockDataFn(schema)', () => {
    expectSeedsValid(createMockDataFn(RT.array(RT.never())), (value) => (value as unknown[]).length === 0);
  });

  it('keeps the length draw, so the next member does not move', () => {
    const dead = createMockDataFn<DeadList>();
    const plain = createMockDataFn<{list: null[]; z: number}>();
    for (let seed = 1; seed <= 20; seed++) expect(dead({mock: {seed}}).z).toBe(plain({mock: {seed}}).z);
  });

  it('a minimum still throws', () => {
    expect(() => createMockDataFn<TF.FormattedArray<never[], {minItems: 1}>>()({mock: {seed: 1}})).toThrow(
      'Cannot mock a structural format: 32 candidates'
    );
  });
});

describe('a collection of values that can never exist is always empty', () => {
  const isEmpty = (value: unknown): boolean =>
    value instanceof Map || value instanceof Set ? value.size === 0 : Object.keys(value as object).length === 0;

  it('static createMockDataFn<T>()', () => {
    expectSeedsValid(createMockDataFn<Set<never>>(), isEmpty);
    expectSeedsValid(createMockDataFn<Map<string, never>>(), isEmpty);
    expectSeedsValid(createMockDataFn<Map<never, string>>(), isEmpty);
    expectSeedsValid(createMockDataFn<Record<string, never>>(), isEmpty);
    expectSeedsValid(createMockDataFn<{a: never}[]>(), isEmpty);
    expectSeedsValid(createMockDataFn<Set<{a: never}>>(), isEmpty, {arrayLength: 3});
  });

  it('value-first createMockDataFn(schema)', () => {
    expectSeedsValid(createMockDataFn(RT.set(RT.never())), isEmpty);
    expectSeedsValid(createMockDataFn(RT.map(TF.string(), RT.never())), isEmpty);
    expectSeedsValid(createMockDataFn(RT.record(TF.string(), RT.never())), isEmpty);
  });

  it('keeps the size draw, so the next member does not move', () => {
    const dead = createMockDataFn<{list: Record<string, never>; z: number}>();
    const plain = createMockDataFn<{list: Record<string, null>; z: number}>();
    for (let seed = 1; seed <= 20; seed++) expect(dead({mock: {seed}}).z).toBe(plain({mock: {seed}}).z);
  });

  it('a minimum still throws', () => {
    const minSet = createMockDataFn<TF.FormattedSet<Set<never>, {minItems: 1}>>();
    const minRecord = createMockDataFn<TF.FormattedObject<Record<string, never>, {minProperties: 1}>>();
    expect(() => minSet({mock: {seed: 1}})).toThrow('Cannot mock a structural format: 32 candidates');
    expect(() => minRecord({mock: {seed: 1}})).toThrow('Cannot mock a structural format: 32 candidates');
  });
});

describe('a member that is not data is left out', () => {
  type WithBuffer = {a: string; b: Uint8Array; z: number};
  type OptionalBuffer = {a: string; b?: Uint8Array; z: number};

  it('static createMockDataFn<T>()', () => {
    expectSeedsValid(createMockDataFn<WithBuffer>(), createValidateFn<WithBuffer>());
    expectSeedsValid(createMockDataFn<WithBuffer>(), (value) => !('b' in (value as object)));
    expectSeedsValid(createMockDataFn<OptionalBuffer>(), (value) => (value as OptionalBuffer).b === undefined);
    expectSeedsValid(createMockDataFn<OptionalBuffer>(), createValidateFn<OptionalBuffer>());
    expectSeedsValid(createMockDataFn<{a: string; l: ArrayBufferLike}>(), (value) => !('l' in (value as object)));
    expectSeedsValid(createMockDataFn<{a: string; l: Uint8Array | (() => void)}>(), (value) => !('l' in (value as object)));
  });

  it('an Error member', () => {
    expectSeedsValid(createMockDataFn<{a: string; e: Error}>(), createValidateFn<{a: string; e: Error}>());
    expectSeedsValid(createMockDataFn<{a: string; e: Error}>(), (value) => !('e' in (value as object)));
  });

  it('value-first createMockDataFn(schema)', () => {
    const schema = RT.object({a: TF.string(), b: RT.classType(Uint8Array)});
    expectSeedsValid(createMockDataFn(schema), (value) => !('b' in (value as object)));
  });

  it('a hook can supply it', () => {
    const hook: MockNodeHook<string> = {
      root: '',
      descend: (_cursor, step) => (step.kind === 'property' ? String(step.name) : ''),
      value: (cursor) => (cursor === 'b' ? {value: new Uint8Array([7])} : undefined),
      present: () => true,
    };
    const required = createMockDataFn<WithBuffer>()({mock: {seed: 1}, hook}) as {b?: unknown};
    const optional = createMockDataFn<OptionalBuffer>()({mock: {seed: 1}, hook}) as {b?: unknown};
    expect(required.b).toEqual(new Uint8Array([7]));
    expect(optional.b).toEqual(new Uint8Array([7]));
  });

  it('an optional one keeps its presence draw, so the next member does not move', () => {
    const buffer = createMockDataFn<OptionalBuffer>();
    const plain = createMockDataFn<{a: string; b?: null; z: number}>();
    for (let seed = 1; seed <= 20; seed++) expect(buffer({mock: {seed}}).z).toBe(plain({mock: {seed}}).z);
  });

  it('nonDataTypes still writes it', () => {
    const mocked = createMockDataFn<WithBuffer>()({mock: {seed: 1, nonDataTypes: true}}) as {b?: unknown};
    expect(mocked.b).toBeInstanceOf(Uint8Array);
  });
});
