import {afterEach, describe, expect, it} from 'vitest';
import {
  createGetValidationErrorsFn,
  createJsonDecoderFn,
  createJsonEncoderFn,
  createJsonSchemaFn,
  createParseFn,
  createValidateFn,
  getRunType,
  getRunTypeId,
  type InjectTypeFnArgs,
  type TypeFormat,
} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
import {createMockDataFn, registerMockingFunction, type MockCall} from '@mionjs/run-types/mocking';
import type {MockFn} from '../../src/mocking/mockTypes.ts';
import {RunTypeKind} from '../../src/go-generated/runTypeKind.generated.ts';
import {getRTUtils} from '../../src/runtypes/rtUtils.ts';
import {pathId, wordId, type ReflectedPath, type ReflectedWord} from '../support/reflectedAtomics.ts';

type Path = `dispatch-${number}`;
interface Tree {
  name: string;
  next?: Tree;
  kids: Tree[];
}

let restore: (() => void) | undefined;

/** Counts the runs of the type's mock; a factory made before this keeps the real one. */
function countGenerated(id: string): () => number {
  const entry = getRTUtils().findRTForType('mk', id);
  if (!entry) throw new Error(`no mock for ${id}`);
  const fn = entry.fn as MockFn;
  let runs = 0;
  entry.fn = (call: MockCall, values?: unknown) => (runs++, fn(call, values));
  restore = () => (entry.fn = fn);
  return () => runs;
}

afterEach(() => restore?.());

describe('createMockDataFn runs the function of the type', () => {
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

  it('a type that holds itself, in both call shapes', () => {
    const tree = {name: 'x', kids: []} as Tree;
    expect(getRunTypeId(tree)).toBe(getRunTypeId<Tree>());
    const isTree = createValidateFn<Tree>();
    const runs = countGenerated(getRunTypeId<Tree>());
    for (const create of [() => createMockDataFn<Tree>(), () => createMockDataFn(tree)]) {
      const before = runs();
      expect(isTree(create()({mock: {seed: 1}}))).toBe(true);
      expect(runs()).toBeGreaterThan(before);
    }
  });

  it('through a helper that declares the marker', () => {
    const fakeOf = <T>(id?: InjectTypeFnArgs<T, 'mock'>): unknown => createMockDataFn<T>(undefined, undefined, id)();
    const runs = countGenerated(getRunTypeId<Path>());
    expect(fakeOf<Path>()).toMatch(/^dispatch-/);
    expect(runs()).toBe(1);
  });

  it('with `invalid`, which breaks its value', () => {
    const runs = countGenerated(getRunTypeId<Path>());
    const isPath = createValidateFn<Path>();
    expect(isPath(createMockDataFn<Path>()({mock: {invalid: true}}))).toBe(false);
    expect(isPath(createMockDataFn('dispatch-1' as Path)({mock: {invalid: true}}))).toBe(false);
    expect(runs()).toBe(2);
  });

  it('with `values`, which it reads itself', () => {
    const dispatch = 'dispatch-2' as Path;
    const runs = countGenerated(getRunTypeId<Path>());
    expect(createMockDataFn<Path>(undefined, {values: () => 'dispatch-1'})()).toBe('dispatch-1');
    expect(createMockDataFn(dispatch)({values: () => 'dispatch-1'})).toBe('dispatch-1');
    const mock = createMockDataFn<Path>();
    expect(mock({values: {misspelled: () => 'x'} as never, mock: {seed: 3}})).toBe(mock({mock: {seed: 3}}));
    expect(runs()).toBe(4);
  });
});

describe('each mock site finds its own function', () => {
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

describe('a literal Go spells another way than JavaScript', () => {
  enum Bell {
    Ring = '\x07',
  }
  enum Endless {
    Up = 1e999,
  }
  const literals: [string, string, () => unknown, () => unknown, unknown][] = [
    ['bell', getRunTypeId<'\x07'>(), createMockDataFn<'\x07'>(), createMockDataFn('\x07' as const), '\x07'],
    ['tag', getRunTypeId<'\u{E0067}'>(), createMockDataFn<'\u{E0067}'>(), createMockDataFn('\u{E0067}' as const), '\u{E0067}'],
    ['enum text', getRunTypeId<Bell>(), createMockDataFn<Bell>(), createMockDataFn(Bell.Ring as Bell), '\x07'],
    ['Infinity', getRunTypeId<1e999>(), createMockDataFn<1e999>(), createMockDataFn(1e999 as const), Infinity],
    ['-Infinity', getRunTypeId<-1e999>(), createMockDataFn<-1e999>(), createMockDataFn(-1e999 as const), -Infinity],
    ['enum number', getRunTypeId<Endless>(), createMockDataFn<Endless>(), createMockDataFn(Endless.Up as Endless), Infinity],
  ];
  for (const [title, id, ofType, ofValue, value] of literals) {
    it(title, () => {
      expect(getRTUtils().findRTForType('mk', id)).toBeDefined();
      expect(ofType()).toBe(value);
      expect(ofValue()).toBe(value);
    });
  }

  it('a template text with a placeholder', () => {
    expect(getRTUtils().findRTForType('mk', getRunTypeId<`\x07${number}`>())).toBeDefined();
    expect(createMockDataFn<`\x07${number}`>()()).toMatch(/^\x07\d+$/);
    expect(createMockDataFn('\x071' as `\x07${number}`)()).toMatch(/^\x07\d+$/);
  });

  it('a list of one', () => {
    expect(getRTUtils().findRTForType('mk', getRunTypeId<'\x07'[]>())).toBeDefined();
    expect(createMockDataFn<'\x07'[]>()({mock: {arrayLength: 2}})).toEqual(['\x07', '\x07']);
    expect(createMockDataFn(['\x07'] as '\x07'[])({mock: {arrayLength: 2}})).toEqual(['\x07', '\x07']);
  });

  it('an enum of both kinds', () => {
    enum Loud {
      Bell = '\x07',
      Endless = 1e999,
    }
    expect(getRTUtils().findRTForType('mk', getRunTypeId<Loud>())).toBeDefined();
    for (const [enumIndex, value] of [Loud.Bell, Loud.Endless].entries()) {
      expect(createMockDataFn<Loud>()({mock: {enumIndex}})).toBe(value);
      expect(createMockDataFn(Loud.Bell as Loud)({mock: {enumIndex}})).toBe(value);
      expect(Object.values(getRunType<Loud>().values ?? {})[enumIndex]).toBe(value);
      expect(createValidateFn<Loud>()(value)).toBe(true);
    }
    expect(createValidateFn<Loud>()('a')).toBe(false);
  });

  it('an enum with an infinite member', () => {
    enum Endless {
      A = 1 / 0,
      B = 1,
    }
    for (const validate of [createValidateFn<Endless>(), createValidateFn(Endless.A as Endless)]) {
      const values = [Infinity, 1, -Infinity, 0, NaN, 'Infinity', undefined];
      expect(values.map((value) => validate(value))).toEqual([true, true, false, false, false, false, false]);
    }
    expect(createMockDataFn<Endless>()({mock: {enumIndex: 0}})).toBe(Infinity);
    expect(createMockDataFn(Endless.A as Endless)({mock: {enumIndex: 0}})).toBe(Infinity);
  });

  it('an enum with a NaN member, which is no accepted value', () => {
    enum Bad {
      A = 0 / 0,
      B = 1,
    }
    // @mion-downgrade-error data-enum-value-unknown
    const mocks = [createMockDataFn<Bad>(), createMockDataFn(Bad.B as Bad)];
    for (const mock of mocks) expect(mock()).toBe(1);
    // @mion-downgrade-error data-enum-value-unknown
    expect(getRTUtils().findRTForType('mk', getRunTypeId<Bad.A>())).toBeUndefined();
  });

  // Here, not in enumValues: scriptc refuses such an enum.
  it('an enum with a value known only at run time accepts the known ones, and guesses none', () => {
    enum Size {
      Word = 'abc'.length,
      One = 1,
    }
    const values = [0, 1, 2, 3, Size.Word];
    // @mion-downgrade-error data-enum-value-unknown
    const validators = [createValidateFn<Size>(), createValidateFn(Size.One as Size)];
    for (const isSize of validators) expect(values.filter((value) => isSize(value))).toEqual([1]);
    // @mion-downgrade-error data-enum-value-unknown
    const mocks = [createMockDataFn<Size>(), createMockDataFn(Size.One as Size)];
    for (const mock of mocks) expect(mock()).toBe(1);
    type Known = Exclude<Size, Size.Word>;
    for (const isOne of [createValidateFn<Known>(), createValidateFn(Size.One as Known)]) {
      expect(values.filter((value) => isOne(value))).toEqual([1]);
    }
  });

  it('the other functions of such an enum know only the known values too', () => {
    enum Size {
      Word = 'abc'.length,
      One = 1,
    }
    const size = Size.One as Size;
    // @mion-downgrade-error data-enum-value-unknown
    const errorsOf = [createGetValidationErrorsFn<Size>(), createGetValidationErrorsFn(size)];
    for (const errors of errorsOf) expect([errors(1).length, errors(Size.Word).length, errors(0).length]).toEqual([0, 1, 1]);
    // @mion-downgrade-error data-enum-value-unknown
    const parsers = [createParseFn<Size>(), createParseFn(size)];
    for (const parse of parsers) {
      expect(parse(1)).toBe(1);
      expect(() => parse(Size.Word)).toThrow();
    }
    // @mion-downgrade-error data-enum-value-unknown
    const schemas = [createJsonSchemaFn<Size>(), createJsonSchemaFn(size)];
    for (const schema of schemas) expect(schema()).toMatchObject({enum: [1]});
    // @mion-downgrade-error data-enum-value-unknown
    const encoders = [createJsonEncoderFn<{size: Size}>(), createJsonEncoderFn({size})];
    // @mion-downgrade-error data-enum-value-unknown
    const decoders = [createJsonDecoderFn<{size: Size}>(), createJsonDecoderFn({size})];
    for (const [index, encode] of encoders.entries()) expect(decoders[index](encode({size})!)).toEqual({size: 1});
  });

  it('a branded member without a value accepts nothing', () => {
    enum Bad {
      A = 0 / 0,
      B = 1,
    }
    type Branded = Bad.A & {readonly __brand: 'x'};
    // @mion-downgrade-error data-enum-value-unknown
    const validators = [createValidateFn<Branded>(), createValidateFn(Bad.A as Branded)];
    for (const isBranded of validators) expect([NaN, 0, 1].map((value) => isBranded(value))).toEqual([false, false, false]);
  });

  it('half a character', () => {
    expect(getRTUtils().findRTForType('mk', getRunTypeId<'\ud800'>())).toBeDefined();
    expect(getRTUtils().findRTForType('mk', getRunTypeId('\ud800' as const))).toBeDefined();
    expect(createMockDataFn<'\ud800'>()()).toBe('\ud800');
    expect(getRunType<'\ud800'>().literal).toBe('\ud800');
    const validate = createValidateFn<'\ud800'>();
    expect([validate('\ud800'), validate('\ud801'), validate('\ufffd\ufffd\ufffd')]).toEqual([true, false, false]);
    expect(createMockDataFn<`a\udfff${number}`>()()).toMatch(/^a\udfff\d+$/);
    const template = createValidateFn<`a\udfff${number}`>();
    expect([template('a\udfff1'), template('a\ufffd\ufffd\ufffd1')]).toEqual([true, false]);
    expect(template(createMockDataFn<`a\udfff${number}`>()())).toBe(true);
    const named = createValidateFn<{'\ud800': 1}>();
    expect([named({'\ud800': 1}), named({'\ufffd': 1} as unknown)]).toEqual([true, false]);
  });

  // Here, not beside the other formatted types: the converted suites cannot spell a brand on a template literal.
  it('a brand on a template literal key changes no key', () => {
    type Keyed = Record<TypeFormat<`id-${number}`, 'ownKey', {of: 'id'}>, TF.Lowercase<{maxLength: 25}>>;
    const keyed = {'id-1': 'a'} as Keyed;
    for (const mock of [createMockDataFn<Keyed>(), createMockDataFn(keyed)]) {
      const keys = Object.keys(mock({mock: {seed: 2, maxRandomItemsLength: 4}}));
      expect(keys.length).toBeGreaterThan(0);
      for (const key of keys) expect(key).toMatch(/^id-/);
    }
  });

  it('a sample or character set with half a character is drawn as written', () => {
    type Half = TF.String<{maxLength: 47; mockSamples: ['\uD800']}>;
    type OtherHalf = TF.String<{maxLength: 48; mockSamples: ['\uD801']}>;
    type HalfSet = TF.String<{length: 3; allowedChars: {val: '\uD800'}}>;
    for (const mock of [createMockDataFn<Half>(), createMockDataFn('x' as Half)]) expect(mock()).toBe('\uD800');
    for (const mock of [createMockDataFn<OtherHalf>(), createMockDataFn('x' as OtherHalf)]) expect(mock()).toBe('\uD801');
    for (const mock of [createMockDataFn<HalfSet>(), createMockDataFn('x' as HalfSet)]) expect(mock()).toBe('\uD800'.repeat(3));
  });

  it('rules that nobody can read throw, with their build error turned off', () => {
    type Odd = TypeFormat<string, 'stringFormat', {generator: 'city'; disallowedChars: {val: 'x'; ignoreCase: 'yes'}}>;
    type HalfRule = TF.String<{generator: 'city'; disallowedChars: {val: '\uD800'}}>;
    for (const mock of [createMockDataFn<HalfRule>(), createMockDataFn('x' as HalfRule)])
      expect(mock({mock: {seed: 1}})).toMatch(/./);
    const text = 'Cannot mock this type: its rules cannot be read, or no value meets them.';
    // @mion-downgrade-error format-invalid-params
    const [odd, oddOfValue] = [createMockDataFn<Odd>(), createMockDataFn('x' as Odd)];
    for (const mock of [odd, oddOfValue]) expect(() => mock()).toThrow(text);
    // @mion-downgrade-error format-invalid-params
    const [odds, oddsOfValue] = [createMockDataFn<Odd[]>(), createMockDataFn(['x'] as Odd[])];
    for (const mock of [odds, oddsOfValue])
      expect(mock({mock: {seed: 1}, values: {length: 1, items: () => 'mine' as Odd}})).toEqual(['mine']);
  });

  it('another error than a sampling failure leaves the union: no next arm', () => {
    type OwnError = {a: TF.String<{maxLength: 46}>} | number;
    registerMockingFunction(RunTypeKind.string, () => {
      throw new Error('mine');
    });
    try {
      for (const mock of [createMockDataFn<OwnError>(), createMockDataFn(1 as OwnError)]) {
        expect(() => {
          for (let seed = 1; seed <= 50; seed++) mock({mock: {seed}});
        }).toThrow('mine');
      }
    } finally {
      registerMockingFunction(RunTypeKind.string, () => undefined);
    }
  });

  // Here too: `TF.number()` is a plain number, no format.
  it('a format with no rules asks the registered function', () => {
    const url = new URL('https://mine.example');
    const kinds = [RunTypeKind.number, RunTypeKind.bigint, RunTypeKind.class];
    [7, 7n, url].forEach((answer, i) => registerMockingFunction(kinds[i]!, () => answer));
    try {
      for (const mock of [createMockDataFn<TF.Number<{}>>(), createMockDataFn(1 as TF.Number<{}>)]) expect(mock()).toBe(7);
      for (const mock of [createMockDataFn<TF.BigInt<{}>>(), createMockDataFn(1n as TF.BigInt<{}>)]) expect(mock()).toBe(7n);
      for (const mock of [createMockDataFn<TF.Url>(), createMockDataFn(url as TF.Url)]) expect(mock()).toBe(url);
    } finally {
      for (const kind of kinds) registerMockingFunction(kind, () => undefined);
    }
  });

  // Here too: no builder spells a brand of your own on a container.
  describe('a brand on a container', () => {
    type Twice = TF.String<{
      maxLength: 41;
      mockSamples: ['a-a'];
      transform: {replaceAll: {searchValue: 'a'; replaceValue: 'aa'}};
    }>;
    type Rewritten = {a: Twice} & TF.FormatBrand<'myBrand', {k: 1}>;
    type Kept = {a: TF.String<{maxLength: 37; mockSamples: ['A-a']}>} & TF.FormatBrand<'myBrand', {k: 1}>;
    afterEach(() => registerMockingFunction(RunTypeKind.objectLiteral, () => undefined));

    it('a rewritten string inside is rewritten once', () => {
      const value = {a: 'x'} as Rewritten;
      const mocks = [createMockDataFn<Rewritten>(), createMockDataFn(value)];
      for (const mock of mocks) expect(mock({mock: {seed: 1}})).toEqual({a: 'aa-aa'});
      registerMockingFunction(RunTypeKind.objectLiteral, () => ({a: 'a-a'}));
      for (const mock of mocks) expect(mock({mock: {seed: 1}})).toEqual({a: 'aa-aa'});
    });

    it('a generator inside, a rewritten one too', () => {
      type Named = {a: TF.String<{generator: 'city'; maxLength: 10}>} & TF.FormatBrand<'myBrand', {k: 1}>;
      type Upper = {a: TF.Uppercase<{generator: 'city'; maxLength: 10}>} & TF.FormatBrand<'myBrand', {k: 1}>;
      for (const mock of [createMockDataFn<Named>(), createMockDataFn({a: 'x'} as Named)])
        expect(mock({mock: {seed: 1}}).a).toMatch(/^.{1,10}$/);
      for (const mock of [createMockDataFn<Upper>(), createMockDataFn({a: 'x'} as Upper)])
        expect(mock({mock: {seed: 1}}).a).toMatch(/^[^a-z]{1,10}$/);
    });

    it('with none, the mock asks the registered function', () => {
      const value = {a: 'x'} as Kept;
      for (const answer of [undefined, {a: 'mine'}]) {
        registerMockingFunction(RunTypeKind.objectLiteral, () => answer);
        for (const mock of [createMockDataFn<Kept>(), createMockDataFn(value)])
          expect(mock({mock: {seed: 1}})).toEqual(answer ?? {a: 'A-a'});
      }
    });
  });
});
