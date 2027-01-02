import {describe, expect, it} from 'vitest';
import {
  createValidateFn,
  getRunType,
  overrideValidate,
  type CompTimeHints,
  type InjectRunTypeId,
  type InjectTypeFnArgs,
  type RunType,
} from '@mionjs/run-types';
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

  it('with only a type id, says what to declare', () => {
    const said = "In a helper, declare `id?: InjectTypeFnArgs<T, 'mock'>`, not `InjectRunTypeId<T>`.";
    expect(() => idOnly<{a: 'id only'}>()).toThrow(said);
    expect(() => idAndOptions<{b: 'id and options'}>({mock: {seed: 1}})).toThrow(said);
    expect(() => idAndOptionsLike({helper: 1}, {mock: {seed: 1}})).toThrow(said);
  });

  it('says so for a type known only at run time', () => {
    interface UnseenMock {
      unseenMock: number;
    }
    const typeOnly: RunType<unknown> = getRunType<UnseenMock>();
    expect(() => createMockDataFn(typeOnly)).toThrow(
      "No mock function was compiled for type 'UnseenMock'. Its type is only known at run time here"
    );
  });

  it('says so for `invalid: true` on a type whose validator the build did not make', () => {
    interface UnseenLoop {
      unseenLoop: string;
      held: {next?: UnseenLoop}[];
    }
    // The user's own validator leaves the one of `UnseenLoop` out, its mock stays.
    overrideValidate<{loop: UnseenLoop}>((value): value is {loop: UnseenLoop} => typeof value === 'object');
    createMockDataFn<{loop: UnseenLoop}>();
    const typeOnly: RunType<unknown> = getRunType<UnseenLoop>();
    const mock = createMockDataFn(typeOnly);
    expect(mock()).toHaveProperty('unseenLoop');
    expect(() => mock({mock: {invalid: true}})).toThrow("needs the type's validator, which this build did not make");
  });
});
