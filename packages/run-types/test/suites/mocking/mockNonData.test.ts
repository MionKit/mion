// A mock holds only data, by the same rules as every other generated function.
import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import type {DataOnly} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {expectSeedsInvalid, expectSeedsValid} from '../../util/mockSeeds.ts';

const NO_VALUE = 'Cannot mock this type: no value can satisfy it.';
const tag: unique symbol = Symbol('tag');
interface Callable {
  (): string;
  label: string;
}
class NonDataHolder {
  re?: RegExp;
  bytes = new Uint8Array();
  run?: () => void;
}
interface Endless {
  p: Promise<Endless>;
}

const keysOf = (value: unknown): PropertyKey[] => Reflect.ownKeys(value as object);

describe('a type with no data in it has no mock function', () => {
  const refused = (code: string, make: () => unknown): void => {
    expect(make).toThrow(new RegExp(`^\\[${code}\\] .*the generated function will always fail`));
  };

  it('static createMockDataFn<T>()', () => {
    // @mion-downgrade-error mock-never-root
    refused('mock-never-root', () => createMockDataFn<never>());
    // @mion-downgrade-error mock-symbol-root
    refused('mock-symbol-root', () => createMockDataFn<symbol>());
    // @mion-downgrade-error mock-symbol-root
    refused('mock-symbol-root', () => createMockDataFn<typeof tag>());
    // @mion-downgrade-error mock-symbol-root
    refused('mock-symbol-root', () => createMockDataFn<symbol[]>());
    // @mion-downgrade-error mock-function-root
    refused('mock-function-root', () => createMockDataFn<() => string>());
    // @mion-downgrade-error mock-function-root
    refused('mock-function-root', () => createMockDataFn<Callable>());
    // @mion-downgrade-error mock-function-root
    refused('mock-function-root', () => createMockDataFn<Map<string, () => void>>());
    // @mion-downgrade-error mock-non-data-root
    refused('mock-non-data-root', () => createMockDataFn<RegExp>());
    // @mion-downgrade-error mock-non-data-root
    refused('mock-non-data-root', () => createMockDataFn<Promise<string>>());
    // @mion-downgrade-error mock-non-data-root
    refused('mock-non-data-root', () => createMockDataFn<Uint8Array>());
    // @mion-downgrade-error mock-non-data-root
    refused('mock-non-data-root', () => createMockDataFn<[number, RegExp]>());
    // @mion-downgrade-error mock-non-data-root
    refused('mock-non-data-root', () => createMockDataFn<Set<RegExp>>());
    // @mion-downgrade-error mock-all-members-skipped-root
    refused('mock-all-members-skipped-root', () => createMockDataFn<{s: symbol}>());
    // @mion-downgrade-error mock-all-members-skipped-root
    refused('mock-all-members-skipped-root', () => createMockDataFn<Record<string, symbol>>());
    // @mion-downgrade-error mock-all-members-skipped-root
    refused('mock-all-members-skipped-root', () => createMockDataFn<NonDataHolder>());
    // @mion-downgrade-error mock-all-members-skipped-root
    refused('mock-all-members-skipped-root', () => createMockDataFn<Endless>());
    // @mion-downgrade-error mock-all-members-skipped-root
    refused('mock-all-members-skipped-root', () => createMockDataFn<RegExp | Promise<string>>());
  });

  it('value-first createMockDataFn(value)', () => {
    // @mion-downgrade-error mock-never-root
    refused('mock-never-root', () => createMockDataFn(null as never));
    // @mion-downgrade-error mock-symbol-root
    refused('mock-symbol-root', () => createMockDataFn(Symbol('x') as symbol));
    // @mion-downgrade-error mock-symbol-root
    refused('mock-symbol-root', () => createMockDataFn(tag));
    // @mion-downgrade-error mock-symbol-root
    refused('mock-symbol-root', () => createMockDataFn([] as symbol[]));
    // @mion-downgrade-error mock-function-root
    refused('mock-function-root', () => createMockDataFn((() => 'x') as () => string));
    // @mion-downgrade-error mock-function-root
    refused('mock-function-root', () => createMockDataFn({} as Callable));
    // @mion-downgrade-error mock-function-root
    refused('mock-function-root', () => createMockDataFn(new Map() as Map<string, () => void>));
    // @mion-downgrade-error mock-non-data-root
    refused('mock-non-data-root', () => createMockDataFn(/a/ as RegExp));
    // @mion-downgrade-error mock-non-data-root
    refused('mock-non-data-root', () => createMockDataFn(Promise.resolve('x')));
    // @mion-downgrade-error mock-non-data-root
    refused('mock-non-data-root', () => createMockDataFn(new Uint8Array()));
    // @mion-downgrade-error mock-non-data-root
    refused('mock-non-data-root', () => createMockDataFn([1, /a/] as [number, RegExp]));
    // @mion-downgrade-error mock-non-data-root
    refused('mock-non-data-root', () => createMockDataFn(new Set() as Set<RegExp>));
    // @mion-downgrade-error mock-all-members-skipped-root
    refused('mock-all-members-skipped-root', () => createMockDataFn({s: tag} as {s: symbol}));
    // @mion-downgrade-error mock-all-members-skipped-root
    refused('mock-all-members-skipped-root', () => createMockDataFn({} as Record<string, symbol>));
    // @mion-downgrade-error mock-all-members-skipped-root
    refused('mock-all-members-skipped-root', () => createMockDataFn(new NonDataHolder()));
    // @mion-downgrade-error mock-all-members-skipped-root
    refused('mock-all-members-skipped-root', () => createMockDataFn({} as Endless));
    // @mion-downgrade-error mock-all-members-skipped-root
    refused('mock-all-members-skipped-root', () => createMockDataFn(/a/ as RegExp | Promise<string>));
  });

  it('value-first createMockDataFn(schema)', () => {
    // @mion-downgrade-error mock-symbol-root
    refused('mock-symbol-root', () => createMockDataFn(RT.symbol()));
    // @mion-downgrade-error mock-all-members-skipped-root
    refused('mock-all-members-skipped-root', () => createMockDataFn(RT.object({p: RT.promise(TF.string())})));
  });
});

/** Every kind of member that is no data, required and optional, before and between the data. */
interface Mixed {
  method(): void;
  a: string;
  run: () => void;
  sym?: symbol;
  re: RegExp;
  later?: Promise<number>;
  never: Promise<never>;
  bytes: Uint8Array;
  error?: Error;
  list: symbol[];
  slots?: [number, RegExp];
  byName: Map<string, () => void>;
  inner: {deep: {s: symbol}};
  either: symbol | (() => void);
  [tag]: number;
  z: number;
}
interface MixedData {
  a: string;
  z: number;
}
class MixedClass {
  static count = 1;
  a = '';
  re = /own/;
  z = 0;
  twice(): number {
    return this.z * 2;
  }
}
interface MixedLoop {
  s?: symbol;
  kids: MixedLoop[];
  z: number;
}

describe('a member that is no data leaves nothing', () => {
  it('no key, required or optional, in both call shapes', () => {
    const mixed = {a: 'x', z: 1} as Mixed;
    for (const mock of [createMockDataFn<Mixed>(), createMockDataFn(mixed)]) {
      expectSeedsValid(mock, (value) => keysOf(value).join() === 'a,z', {optionalProbability: 1});
      expectSeedsValid(mock, createValidateFn<Mixed>());
      expectSeedsInvalid(mock, createValidateFn<Mixed>());
    }
    for (const mock of [createMockDataFn<MixedClass>(), createMockDataFn(new MixedClass())]) {
      expectSeedsValid(mock, (value) => keysOf(value).join() === 'a,z');
    }
  });

  it('no draw: the same seed gives the mock of the type without it', () => {
    const data = createMockDataFn<MixedData>();
    const mocks = [createMockDataFn<Mixed>(), createMockDataFn({} as Mixed), createMockDataFn<DataOnly<MixedClass>>()];
    const loops = [createMockDataFn<MixedLoop>(), createMockDataFn({} as MixedLoop)];
    const plainLoop = createMockDataFn<DataOnly<MixedLoop>>();
    for (let seed = 1; seed <= 50; seed++) {
      const options = {mock: {seed, maxRandomItemsLength: 4}};
      for (const mock of mocks) expect(mock(options)).toEqual(data(options));
      for (const loop of loops) expect(loop(options)).toEqual(plainLoop(options));
    }
  });

  it('nor does a symbol or `__proto__` key', () => {
    type Named = {[tag]: string; a: string; ['__proto__']: {x: number}; [k: symbol]: unknown; z: number};
    const data = createMockDataFn<MixedData>();
    for (const mock of [createMockDataFn<Named>(), createMockDataFn({} as Named)])
      for (let seed = 1; seed <= 20; seed++) expect(mock({mock: {seed}})).toEqual(data({mock: {seed}}));
  });

  it('`values` cannot bring it back', () => {
    const values = {re: () => /mine/, error: () => new Error('mine'), a: () => 'mine'} as never;
    expect(keysOf(createMockDataFn<Mixed>()({mock: {seed: 1}, values}))).toEqual(['a', 'z']);
  });
});

describe('rules over what is no data', () => {
  type HoldsSymbol = TF.FormattedArray<unknown[], {contains: symbol}>;
  type HoldsTagged = TF.FormattedArray<unknown[], {contains: {id: number; s: symbol}; maxItems: 4}>;
  type MayHoldSymbol = TF.FormattedArray<number[], {contains: symbol; minContains: 0; minItems: 1}>;
  type SymbolPattern = TF.FormattedObject<{a: string; [k: string]: string}, {patternProperties: {'^x': symbol}}>;
  type Named = TF.FormattedObject<{key0(): void; [k: string]: string | (() => void)}, {minProperties: 3}>;
  type Counted = TF.FormattedObject<{a: string; b?: number; run(): void}, {maxProperties: 1}>;
  type TooFew = TF.FormattedObject<{a: string; s: symbol}, {minProperties: 2}>;

  it('`contains` with a type that is no data: no value can satisfy it', () => {
    // @mion-downgrade-error format-invalid-params
    for (const mock of [createMockDataFn<HoldsSymbol>(), createMockDataFn([] as unknown as HoldsSymbol)])
      expect(() => mock({mock: {seed: 1}})).toThrow(NO_VALUE);
    // @mion-downgrade-error format-invalid-params
    for (const mock of [createMockDataFn<MayHoldSymbol>(), createMockDataFn([1] as unknown as MayHoldSymbol)])
      // @mion-downgrade-error format-invalid-params
      expectSeedsValid(mock, createValidateFn<MayHoldSymbol>());
  });

  it('`contains` with a member that is no data: the item comes without it', () => {
    const holds = (value: unknown): boolean =>
      (value as object[]).some((item) => item && typeof item === 'object' && keysOf(item).join() === 'id');
    for (const mock of [createMockDataFn<HoldsTagged>(), createMockDataFn([{id: 1}] as unknown as HoldsTagged)]) {
      expectSeedsValid(mock, holds);
      expectSeedsValid(mock, createValidateFn<HoldsTagged>());
    }
  });

  it('a pattern whose value is no data draws no key', () => {
    // @mion-downgrade-error format-invalid-params
    for (const mock of [createMockDataFn<SymbolPattern>(), createMockDataFn({a: 'x'} as unknown as SymbolPattern)]) {
      expectSeedsValid(mock, (value) => Object.keys(value as object).every((key) => !key.startsWith('x')));
      // @mion-downgrade-error format-invalid-params
      expectSeedsValid(mock, createValidateFn<SymbolPattern>());
    }
  });

  it('an index key is never named as a member that was left out', () => {
    for (const mock of [createMockDataFn<Named>(), createMockDataFn({} as unknown as Named)])
      expectSeedsValid(mock, (value) => !('key0' in (value as object)) && Object.keys(value as object).length >= 3);
  });

  it('key counts count only written keys', () => {
    for (const mock of [createMockDataFn<Counted>(), createMockDataFn({a: 'x'} as unknown as Counted)])
      expectSeedsValid(mock, (value) => Object.keys(value as object).join() === 'a', {optionalProbability: 1});
    for (const mock of [createMockDataFn<TooFew>(), createMockDataFn({a: 'x'} as unknown as TooFew)])
      expect(() => mock()).toThrow('all failed the formattedObject constraints');
  });

  it('a place that is no data never makes a type impossible, a `never` one does', () => {
    expect(createMockDataFn<{a: 'x'; p: Promise<never>}>()()).toEqual({a: 'x'});
    expect(() => createMockDataFn<{a: 'x'; n: never}>()()).toThrow(NO_VALUE);
    expect(() => createMockDataFn({a: 'x'} as {a: 'x'; n: never})()).toThrow(NO_VALUE);
  });
});
