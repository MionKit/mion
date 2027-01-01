// The accepted values are written as plain numbers and texts: a member (`Perm.All`) would follow a wrong reading.
import {describe, expect, it} from 'vitest';
import {
  createGetValidationErrorsFn,
  createJsonDecoderFn,
  createJsonEncoderFn,
  createJsonSchemaFn,
  createParseFn,
  createValidateFn,
  getRunTypeId,
} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
import * as RT from '@mionjs/run-types/builders';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {FarPerm} from '../support/external-module-library.ts';

enum Perm {
  Read = 1,
  Write = 2,
  Exec = 4,
  All = Read | Write | Exec,
}
enum Shift {
  A = 1 << 0,
  B = 1 << 1,
  C = 1 << 2,
  D = 1 << 3,
}
enum Neg {
  Low = -1,
  Zero,
  Up,
}
enum Next {
  A = 5 + 5,
  B,
}
enum Frac {
  A = 0.5,
  B,
}
enum Text {
  A = 'a',
  B = `${A}b`,
  C = 'x' + 'y',
}
const enum Fixed {
  A = -5,
  B,
}
enum Plain {
  A,
  B = 5,
  C = 'c',
}
enum Limits {
  Max = 3,
  Four = 1 << 2,
}
declare enum Level {
  Low,
  High,
  Top = 7,
  Over,
}
declare enum Half {
  A = 0.5,
  B,
}
// The first member's value is known only when the program runs.
enum Size {
  Word = 'abc'.length,
  One = 1,
}

type Value = number | string;
type Row = {a: Perm; b: Shift; c: Neg; d: Next; e: Frac; f: Text};
type AnyOf = Perm | Shift | Neg | Next | Frac | Text | 'none';
type Keys = {
  a: Record<Perm, string>;
  b: Record<Shift, string>;
  c: Record<Neg, string>;
  d: Record<Next, string>;
  e: Record<Frac, string>;
  f: Record<Text, string>;
};

interface EnumCase {
  name: string;
  accepted: Value[];
  validators: ((value: unknown) => boolean)[];
  mock: (options: {mock: {enumIndex: number}}) => unknown;
  ids: string[];
}

const perm = Perm.All as Perm;
const shift = Shift.A as Shift;
const neg = Neg.Low as Neg;
const next = Next.A as Next;
const frac = Frac.A as Frac;
const text = Text.A as Text;
const fixed = Fixed.A as Fixed;
const far = 1 as FarPerm;
const plain = Plain.A as Plain;

const CASES: EnumCase[] = [
  {
    name: 'joined flags',
    accepted: [1, 2, 4, 7],
    validators: [createValidateFn<Perm>(), createValidateFn(perm), createValidateFn(RT.enum(Perm))],
    mock: createMockDataFn<Perm>(),
    ids: [getRunTypeId<Perm>(), getRunTypeId(perm)],
  },
  {
    name: 'shifts',
    accepted: [1, 2, 4, 8],
    validators: [createValidateFn<Shift>(), createValidateFn(shift), createValidateFn(RT.enum(Shift))],
    mock: createMockDataFn<Shift>(),
    ids: [getRunTypeId<Shift>(), getRunTypeId(shift)],
  },
  {
    name: 'a negative first value',
    accepted: [-1, 0, 1],
    validators: [createValidateFn<Neg>(), createValidateFn(neg), createValidateFn(RT.enum(Neg))],
    mock: createMockDataFn<Neg>(),
    ids: [getRunTypeId<Neg>(), getRunTypeId(neg)],
  },
  {
    name: 'a member after a sum',
    accepted: [10, 11],
    validators: [createValidateFn<Next>(), createValidateFn(next), createValidateFn(RT.enum(Next))],
    mock: createMockDataFn<Next>(),
    ids: [getRunTypeId<Next>(), getRunTypeId(next)],
  },
  {
    name: 'a member after a fraction',
    accepted: [0.5, 1.5],
    validators: [createValidateFn<Frac>(), createValidateFn(frac), createValidateFn(RT.enum(Frac))],
    mock: createMockDataFn<Frac>(),
    ids: [getRunTypeId<Frac>(), getRunTypeId(frac)],
  },
  {
    name: 'joined texts',
    accepted: ['a', 'ab', 'xy'],
    validators: [createValidateFn<Text>(), createValidateFn(text), createValidateFn(RT.enum(Text))],
    mock: createMockDataFn<Text>(),
    ids: [getRunTypeId<Text>(), getRunTypeId(text)],
  },
  {
    name: 'a const enum',
    accepted: [-5, -4],
    validators: [createValidateFn<Fixed>(), createValidateFn(fixed)],
    mock: createMockDataFn<Fixed>(),
    ids: [getRunTypeId<Fixed>(), getRunTypeId(fixed)],
  },
  {
    name: 'an imported enum',
    accepted: [1, 4, 5],
    validators: [createValidateFn<FarPerm>(), createValidateFn(far)],
    mock: createMockDataFn<FarPerm>(),
    ids: [getRunTypeId<FarPerm>(), getRunTypeId(far)],
  },
  {
    name: 'plain values',
    accepted: [0, 5, 'c'],
    validators: [createValidateFn<Plain>(), createValidateFn(plain), createValidateFn(RT.enum(Plain))],
    mock: createMockDataFn<Plain>(),
    ids: [getRunTypeId<Plain>(), getRunTypeId(plain)],
  },
  {
    name: 'a declared enum',
    accepted: [0, 1, 7, 8],
    validators: [createValidateFn<Level>(), createValidateFn(0 as Level)],
    mock: createMockDataFn<Level>(),
    ids: [getRunTypeId<Level>(), getRunTypeId(0 as Level)],
  },
  {
    name: 'a declared enum after a fraction',
    accepted: [0.5, 1.5],
    validators: [createValidateFn<Half>(), createValidateFn(0.5 as Half)],
    mock: createMockDataFn<Half>(),
    ids: [getRunTypeId<Half>(), getRunTypeId(0.5 as Half)],
  },
];

const TRIED: Value[] = [-5, -4, -2, -1, 0, 0.5, 1, 1.5, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 'a', 'ab', 'xy', 'c', 'All', '1'];

describe('enum values are the ones TypeScript gives', () => {
  for (const testCase of CASES) {
    it(`${testCase.name}: validate`, () => {
      for (const isValid of testCase.validators) {
        expect(TRIED.filter((value) => isValid(value))).toEqual(TRIED.filter((value) => testCase.accepted.includes(value)));
      }
      expect(testCase.ids[0]).toBe(testCase.ids[1]);
    });

    it(`${testCase.name}: mocks give every member in order`, () => {
      expect(testCase.accepted.map((_, enumIndex) => testCase.mock({mock: {enumIndex}}))).toEqual(testCase.accepted);
    });
  }

  it('inside a property', () => {
    const value = {a: 7, b: 8, c: -1, d: 11, e: 1.5, f: 'ab'} as Row;
    for (const isRow of [createValidateFn<Row>(), createValidateFn(value)]) {
      expect(isRow({a: 7, b: 8, c: -1, d: 11, e: 1.5, f: 'ab'})).toBe(true);
      expect(isRow({a: 5, b: 8, c: -1, d: 11, e: 1.5, f: 'ab'})).toBe(false);
      expect(isRow({a: 7, b: 3, c: -1, d: 11, e: 1.5, f: 'ab'})).toBe(false);
      expect(isRow({a: 7, b: 8, c: 2, d: 11, e: 1.5, f: 'ab'})).toBe(false);
      expect(isRow({a: 7, b: 8, c: -1, d: 1, e: 1.5, f: 'ab'})).toBe(false);
      expect(isRow({a: 7, b: 8, c: -1, d: 11, e: 1, f: 'ab'})).toBe(false);
      expect(isRow({a: 7, b: 8, c: -1, d: 11, e: 1.5, f: 0})).toBe(false);
    }
  });

  it('in a union', () => {
    const tried = [-1, 0, 0.5, 1, 1.5, 2, 3, 4, 5, 7, 8, 10, 11, 'a', 'ab', 'xy', 'none'];
    const anyOf = 'none' as AnyOf;
    for (const isAnyOf of [createValidateFn<AnyOf>(), createValidateFn(anyOf)]) {
      expect(tried.filter((value) => !isAnyOf(value))).toEqual([3, 5]);
    }
  });

  it('as record keys, negative numbers too', () => {
    const right: Keys = {
      a: {1: 'r', 2: 'w', 4: 'x', 7: 'all'},
      b: {1: 'a', 2: 'b', 4: 'c', 8: 'd'},
      c: {'-1': 'low', 0: 'zero', 1: 'up'},
      d: {10: 'a', 11: 'b'},
      e: {'0.5': 'a', '1.5': 'b'},
      f: {a: 'a', ab: 'b', xy: 'c'},
    };
    for (const isKeys of [createValidateFn<Keys>(), createValidateFn(right)]) {
      expect(isKeys(right)).toBe(true);
      expect(isKeys({...right, a: {1: 'r', 2: 'w', 4: 'x', 5: 'all'}})).toBe(false);
      expect(isKeys({...right, c: {0: 'zero', 1: 'up'}})).toBe(false);
    }
  });

  it('errors, parse and the JSON round trip', () => {
    const getErrors = createGetValidationErrorsFn<{perm: Perm}>();
    expect(getErrors({perm: 7})).toEqual([]);
    expect(getErrors({perm: 5})).toEqual([{path: ['perm'], expected: 'enum'}]);
    const encode = createJsonEncoderFn<{perm: Perm; neg: Neg}>();
    const wire = encode({perm: Perm.All, neg: Neg.Low}) ?? '';
    expect(wire).toBe('{"perm":7,"neg":-1}');
    expect(createJsonDecoderFn<{perm: Perm; neg: Neg}>()(wire)).toEqual({perm: 7, neg: -1});
    const parsePerm = createParseFn<Perm>();
    expect(parsePerm(7)).toBe(7);
    expect(() => parsePerm(5)).toThrow();
  });

  it('the JSON schema lists the same values', () => {
    expect(createJsonSchemaFn<Perm>()()).toMatchObject({enum: [1, 2, 4, 7]});
    expect(createJsonSchemaFn<Neg>()()).toMatchObject({enum: [-1, 0, 1]});
  });

  it('a seed still gives the same members of a plain enum', () => {
    const mock = createMockDataFn<Plain>();
    expect([1, 2, 3, 4, 5, 6].map((seed) => mock({mock: {seed}}))).toEqual([0, 'c', 5, 5, 5, 5]);
  });
});

describe('a member of a declared enum', () => {
  type Branded = Level & {readonly __brand: 'level'};
  const low = 0 as Level.Low;
  const some = 0 as Level | null;
  const branded = 0 as Branded;
  const accepts = (validators: ((value: unknown) => boolean)[], values: unknown[]) => {
    for (const isValid of validators) expect([null, ...TRIED].filter((value) => isValid(value))).toEqual(values);
  };

  it('alone it is its number', () => {
    accepts([createValidateFn<Level.Low>(), createValidateFn(low)], [0]);
    expect(getRunTypeId<Level.Low>()).toBe(getRunTypeId<0>());
    expect(getRunTypeId(low)).toBe(getRunTypeId(0 as const));
    expect(createMockDataFn<Level.High>()()).toBe(1);
  });

  it('in a union and branded', () => {
    accepts([createValidateFn<Level | null>(), createValidateFn(some)], [null, 0, 1, 7, 8]);
    accepts([createValidateFn<Branded>(), createValidateFn(branded)], [0, 1, 7, 8]);
    expect(createJsonDecoderFn<Level | null>()('7')).toBe(7);
  });
});

describe('an enum with a value known only at run time, its error lowered', () => {
  const size = Size.One as Size;

  it('accepts the members with a known value, and guesses none', () => {
    // @mion-downgrade-error data-enum-value-unknown
    const validators = [createValidateFn<Size>(), createValidateFn(size)];
    for (const isSize of validators) expect([0, 1, 2, 3].filter((value) => isSize(value))).toEqual([1]);
    // @mion-downgrade-error data-enum-value-unknown
    expect(createMockDataFn<Size>()()).toBe(1);
  });

  it('a call that leaves the member out has no error', () => {
    const isOne = createValidateFn<Exclude<Size, Size.Word>>();
    expect([0, 1, 2, 3].filter((value) => isOne(value))).toEqual([1]);
  });
});

describe('an enum member as a format limit is its value', () => {
  it('text, number and list limits', () => {
    const isShort = createValidateFn<TF.String<{maxLength: Limits.Max}>>();
    expect(['abc', 'abcd', 'abcdefgh'].map((value) => isShort(value))).toEqual([true, false, false]);
    const isBig = createValidateFn<TF.Number<{min: Limits.Max; multipleOf: Limits.Four}>>();
    expect([0, 1, 4, 5, 8].map((value) => isBig(value))).toEqual([false, false, true, false, true]);
    const isShortList = createValidateFn<TF.FormattedArray<number[], {maxItems: Limits.Max}>>();
    expect(
      [
        [1, 2, 3],
        [1, 2, 3, 4],
      ].map((value) => isShortList(value))
    ).toEqual([true, false]);
  });

  it('a limit of a nested format', () => {
    const isNested = createValidateFn<{list: TF.String<{maxLength: Limits.Max}>[]}>();
    expect(isNested({list: ['abc', 'd']})).toBe(true);
    expect(isNested({list: ['abc', 'defg']})).toBe(false);
  });

  it('it is the same type as the plain number, from both call shapes', () => {
    type Named = TF.String<{maxLength: Limits.Max}>;
    const named = 'abc' as Named;
    const plainLimit = 'abc' as TF.String<{maxLength: 3}>;
    expect(getRunTypeId<Named>()).toBe(getRunTypeId<TF.String<{maxLength: 3}>>());
    expect(getRunTypeId(named)).toBe(getRunTypeId(plainLimit));
    expect(getRunTypeId(named)).toBe(getRunTypeId<Named>());
  });
});
