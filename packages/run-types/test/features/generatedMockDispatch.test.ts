import {afterEach, describe, expect, it} from 'vitest';
import {getRunType, getRunTypeId, type InjectRunTypeId, type InjectTypeFnArgs, createValidateFn} from '@mionjs/run-types';
import {createMockDataFn, type MockCall} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import {getRTUtils} from '../../src/runtypes/rtUtils.ts';
import {mockRunType} from '../../src/mocking/mockType.ts';
import {MockRandom} from '../../src/mocking/mockRandom.ts';
import {defaultMockOptions} from '../../src/mocking/constants.mock.ts';
import {pathId, wordId, type ReflectedPath, type ReflectedWord} from '../support/reflectedAtomics.ts';

type Path = `dispatch-${number}`;
type Lowered = TF.String<{transform: {lowercase: true}; maxLength: 916; mockSamples: ['DISPATCH']}>;

let restore: (() => void) | undefined;

/** Counts the runs of the type's generated mock; a factory made before this keeps the real one. */
function countGenerated(id: string): () => number {
  const entry = getRTUtils().findRTForType('mk', id);
  if (!entry) throw new Error(`no generated mock for ${id}`);
  const fn = entry.fn as (call: MockCall) => unknown;
  let runs = 0;
  entry.fn = (call: MockCall) => (runs++, fn(call));
  restore = () => (entry.fn = fn);
  return () => runs;
}

afterEach(() => restore?.());

describe('createMockDataFn runs the generated function', () => {
  it('static: createMockDataFn<T>()', () => {
    const runs = countGenerated(getRunTypeId<Path>());
    expect(createMockDataFn<Path>()()).toMatch(/^dispatch-/);
    expect(runs()).toBe(1);
  });

  it('value: createMockDataFn(value)', () => {
    const value = 'dispatch-1' as Path;
    const runs = countGenerated(getRunTypeId(value));
    expect(createMockDataFn(value)()).toMatch(/^dispatch-/);
    expect(runs()).toBe(1);
  });

  it('not with a hook or `invalid`, whose values come from the walker', () => {
    const runs = countGenerated(getRunTypeId<Path>());
    const hooked = createMockDataFn<Path>(undefined, {hook: {root: 'root', value: () => ({value: 'hooked'})}});
    expect(hooked()).toBe('hooked');
    const mock = createMockDataFn<Path>();
    expect(createValidateFn<Path>()(mock({mock: {invalid: true}}))).toBe(false);
    expect(runs()).toBe(0);
    const walked = mockRunType(getRunType<Path>(), {mock: {...defaultMockOptions, random: new MockRandom(3)}}, []);
    expect(mock({hook: {root: 'root'}, mock: {seed: 3}})).toBe(walked);
    expect(runs()).toBe(0);
    expect(mock({mock: {seed: 3}})).toBe(walked);
    expect(runs()).toBe(1);
  });
});

describe('each mock site finds its own generated function', () => {
  it('in a file that mocks several types', () => {
    const mocks = [createMockDataFn<1>(), createMockDataFn<'two'>(), createMockDataFn<3n>()];
    expect(mocks.map((mock) => mock())).toEqual([1, 'two', 3n]);
    for (const id of [getRunTypeId<1>(), getRunTypeId<'two'>(), getRunTypeId<3n>()]) {
      expect(getRTUtils().findRTForType('mk', id)).toBeDefined();
    }
  });

  it('when another file reflected the type first', () => {
    expect([getRTUtils().hasRunType(pathId), getRTUtils().hasRunType(wordId)]).toEqual([true, true]);
    // Creating a mock loads its function.
    createMockDataFn<ReflectedPath>();
    const paths = countGenerated(pathId);
    expect(createMockDataFn<ReflectedPath>()()).toMatch(/^reflected-/);
    expect(paths()).toBe(1);
    restore?.();
    createMockDataFn('x-reflected' as ReflectedWord);
    const words = countGenerated(wordId);
    expect(createMockDataFn('x-reflected' as ReflectedWord)()).toMatch(/-reflected$/s);
    expect(words()).toBe(1);
  });
});

function fakeOf<T>(id?: InjectTypeFnArgs<T, 'mock'>): unknown {
  return createMockDataFn<T>(undefined, undefined, id)();
}

function like<T>(_value: T, id?: InjectTypeFnArgs<T, 'mock'>): unknown {
  return createMockDataFn<T>(undefined, undefined, id)();
}

function pair<A, B>(a?: InjectTypeFnArgs<A, 'mock'>, b?: InjectTypeFnArgs<B, 'mock'>): unknown[] {
  return [createMockDataFn<A>(undefined, undefined, a)(), createMockDataFn<B>(undefined, undefined, b)()];
}

function check<T>(fns?: InjectTypeFnArgs<T, 'validate', 'mock'>): boolean {
  const mock = createMockDataFn<T>(undefined, undefined, fns?.[1]);
  return createValidateFn<T>(undefined, undefined, fns?.[0])(mock());
}

function idOnly<T>(id?: InjectRunTypeId<T>): unknown {
  return createMockDataFn<T>(undefined, undefined, id)();
}

describe("a helper that declares InjectTypeFnArgs<T, 'mock'>", () => {
  it('mocks one type, from the type or from a value', () => {
    const runs = countGenerated(getRunTypeId<Path>());
    expect(fakeOf<Path>()).toMatch(/^dispatch-/);
    expect(like('dispatch-1' as Path)).toMatch(/^dispatch-/);
    expect(runs()).toBe(2);
  });

  it('applies the transform of a format', () => {
    expect(fakeOf<Lowered>()).toBe('dispatch');
    expect(like('x' as Lowered)).toBe('dispatch');
  });

  it('mocks two types, one marker each', () => {
    expect(pair<4, Lowered>()).toEqual([4, 'dispatch']);
  });

  it('takes the handles in the order of the names', () => {
    expect(check<Path>()).toBe(true);
    expect(check<Lowered>()).toBe(true);
  });

  it('mocks with only a type id, as before', () => {
    expect(idOnly<{a: 'id only'}>()).toEqual({a: 'id only'});
  });
});
