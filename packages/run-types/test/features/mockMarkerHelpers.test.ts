import {describe, expect, it} from 'vitest';
import {createValidateFn, type CompTimeHints, type InjectRunTypeId, type InjectTypeFnArgs} from '@mionjs/run-types';
import {createMockDataFn, type RunTypeMockOptions} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';

type Path = `helper-${number}`;
type Lowered = TF.String<{transform: {lowercase: true}; maxLength: 916; mockSamples: ['DISPATCH']}>;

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

function idAndOptions<T>(options?: CompTimeHints<RunTypeMockOptions<T>>, id?: InjectRunTypeId<T>): unknown {
  return createMockDataFn<T>(undefined, options, id)();
}

function idAndOptionsLike<T>(_value: T, options?: CompTimeHints<RunTypeMockOptions<T>>, id?: InjectRunTypeId<T>): unknown {
  return createMockDataFn<T>(undefined, options, id)();
}

describe("a helper that declares InjectTypeFnArgs<T, 'mock'>", () => {
  it('mocks one type, from the type or from a value', () => {
    expect(fakeOf<Path>()).toMatch(/^helper-/);
    expect(like('helper-1' as Path)).toMatch(/^helper-/);
  });

  it('applies the transform of a format', () => {
    expect(fakeOf<Lowered>()).toBe('dispatch');
    expect(like('x' as Lowered)).toBe('dispatch');
    expect(fakeOf<{nested: Lowered}>()).toEqual({nested: 'dispatch'});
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

  it('gives an invalid mock with a type id and the options', () => {
    // Taken by no other call, so only the helper can load its validator.
    type Either = string | number | 'id and options';
    for (let seed = 1; seed <= 20; seed++) {
      const wrong = idAndOptions<Either>({mock: {seed, invalid: true}});
      expect(['string', 'number']).not.toContain(typeof wrong);
      expect(idAndOptionsLike({a: 'x', helper: 1}, {mock: {seed, invalid: true, invalidLeafProbability: 1}})).toBeTypeOf(
        'object'
      );
    }
  });
});
