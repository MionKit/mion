import {describe, it, expect} from 'vitest';
import {createValidateFn, getRunType, getRunTypeId, type RunType} from '@mionjs/run-types';
import {createMockDataFn, registerMockGenerator, type GeneratorContext, type MockNodeHook} from '@mionjs/run-types/mocking';
import * as TF from '@mionjs/run-types/formats';
import {checkSameValues} from '../util/sameValues.ts';

declare module '@mionjs/run-types/formats' {
  interface CustomMockGenerators {
    phoneNumberUk: true;
    neverRegistered: true;
    returnsNumber: true;
    alwaysUpper: true;
    tenLetters: true;
    twoLetters: true;
    emptyString: true;
    fixedSmith: true;
    keepsContext: true;
  }
}

const ukPhone = ({random}: GeneratorContext) => '+44 7' + random.string(9, '0123456789');
registerMockGenerator('phoneNumberUk', ukPhone);

type Contact = {name: string; phone: TF.String<{maxLength: 16; generator: 'phoneNumberUk'}>};
const UK = /^\+44 7\d{9}$/;

describe('custom mock generators', () => {
  it('mock a registered name, standalone and nested (static)', () => {
    const validate = createValidateFn<Contact>();
    const mock = createMockDataFn<Contact>();
    for (let i = 0; i < 50; i++) {
      const contact = mock();
      expect(validate(contact)).toBe(true);
      expect(contact.phone).toMatch(UK);
    }
    expect(createMockDataFn<TF.String<{generator: 'phoneNumberUk'}>>()()).toMatch(UK);
  });

  it('mock a registered name (value)', () => {
    const sample = {name: 'Ann', phone: '+44 7000000000'} as Contact;
    expect(createMockDataFn(sample)().phone).toMatch(UK);
  });

  it('a mock hook runs a registered generator for a plain string field', () => {
    const hook: MockNodeHook<string> = {
      root: '',
      descend: (_cursor, step) => (step.kind === 'property' ? String(step.name) : undefined),
      value: (cursor, node) => (cursor === 'phone' ? {value: node.generate('phoneNumberUk', {})} : undefined),
    };
    const mock = createMockDataFn<{phone: string}>(undefined, {hook});
    expect(mock().phone).toMatch(UK);
  });

  it('repeat under a seed', () => {
    const mock = createMockDataFn<Contact>();
    expect(mock({mock: {seed: 7}})).toEqual(mock({mock: {seed: 7}}));
  });

  it('throw on a name nobody registered', () => {
    const mock = createMockDataFn<TF.String<{generator: 'neverRegistered'}>>();
    expect(() => mock()).toThrow(/`neverRegistered` is not registered; call registerMockGenerator/);
  });

  it('throw on such a name in a union too: the next arm is not tried', () => {
    const mock = createMockDataFn<TF.String<{generator: 'neverRegistered'}> | number>();
    expect(() => {
      for (let seed = 1; seed <= 50; seed++) mock({mock: {seed}});
    }).toThrow('`neverRegistered` is not registered');
  });

  it('throw on a value that is not a string', () => {
    registerMockGenerator('returnsNumber', () => 42 as unknown as string);
    expect(() => createMockDataFn<TF.String<{generator: 'returnsNumber'}>>()()).toThrow(
      /`returnsNumber` returned a number, not a string/
    );
  });

  it("throw after 64 values the format's pattern rejects", () => {
    registerMockGenerator('alwaysUpper', () => 'ABC');
    // `^ab$` accepts no single char, so no replacement can rescue the value.
    const mock = createMockDataFn<TF.String<{pattern: {source: '^ab$'}; generator: 'alwaysUpper'}>>();
    expect(() => mock()).toThrow(/`alwaysUpper`: 64 values failed the format's pattern, allowedChars or disallowedChars/);
  });

  it('cut or pad a value outside the length bounds', () => {
    registerMockGenerator('tenLetters', () => 'abcdefghij');
    registerMockGenerator('twoLetters', () => 'ab');
    registerMockGenerator('emptyString', () => '');
    expect(createMockDataFn<TF.String<{maxLength: 3; generator: 'tenLetters'}>>()()).toBe('abc');
    const padded = createMockDataFn<TF.String<{length: 7; generator: 'twoLetters'}>>()();
    expect(padded).toBe('ab ab a');
    expect(createValidateFn<TF.String<{length: 7; generator: 'twoLetters'}>>()(padded)).toBe(true);
    // A pad that never grows the value falls back to letters.
    expect(createMockDataFn<TF.String<{length: 4; generator: 'emptyString'}>>()()).toMatch(/^[a-z]{4}$/);
  });

  it('replace a rejected char: other case, then same kind of letter, then any allowed char', () => {
    registerMockGenerator('fixedSmith', () => 'Smith');
    expect(createMockDataFn<TF.String<{allowedChars: {val: 'smith'}; generator: 'fixedSmith'}>>()()).toBe('smith');
    // `i` stays; every consonant becomes one of x, y, z.
    expect(createMockDataFn<TF.String<{allowedChars: {val: 'aeiouxyz'}; generator: 'fixedSmith'}>>()()).toMatch(
      /^[xyz]{2}i[xyz]{2}$/
    );
    expect(createMockDataFn<TF.String<{allowedChars: {val: '0123'}; generator: 'fixedSmith'}>>()()).toMatch(/^[0-3]{5}$/);
    // Same case first.
    const sameCase = createMockDataFn<TF.String<{allowedChars: {val: 'ixXyY'}; generator: 'fixedSmith'}>>();
    for (let seed = 1; seed <= 20; seed++) expect(sameCase({mock: {seed}})).toMatch(/^[XY][xy]i[xy]{2}$/);
    expect(createMockDataFn<TF.String<{disallowedChars: {val: 'S'}; generator: 'fixedSmith'}>>()()).toBe('smith');
  });

  it('refuse a registration that is not a function', () => {
    expect(() => registerMockGenerator('neverRegistered', 'nope' as never)).toThrow(/`neverRegistered` needs a function/);
  });

  it('refuse a built-in name, replace a custom one registered again', () => {
    expect(() => registerMockGenerator('lastName' as 'phoneNumberUk', ukPhone)).toThrow(/built-in generator/);
    registerMockGenerator('phoneNumberUk', () => '+44 7000000000');
    expect(createMockDataFn<TF.String<{generator: 'phoneNumberUk'}>>()()).toBe('+44 7000000000');
    registerMockGenerator('phoneNumberUk', ukPhone);
  });

  it('a union falls through to a sibling arm when the generator runs out of draws', () => {
    const mock = createMockDataFn<TF.String<{pattern: {source: '^ab$'}; generator: 'alwaysUpper'}> | number>();
    for (let seed = 1; seed <= 10; seed++) expect(typeof mock({mock: {seed}})).toBe('number');
  });

  it('an empty value under allowedChars still gets one char', () => {
    expect(createMockDataFn<TF.String<{allowedChars: {val: 'abc'}; generator: 'emptyString'}>>()()).toMatch(/^[abc]$/);
  });

  it('ask with the same lengths and the same params object in a generated mock and in the walker', async () => {
    type Asking = {
      word: TF.String<{
        minLength: 2;
        maxLength: 9;
        pattern: {source: '^[a-c]+$'};
        generator: 'keepsContext';
      }>;
      mail: TF.EmailParts<{maxLength: 40; localPart: {maxLength: 7; generator: 'keepsContext'}}>;
    };
    const asked: Omit<GeneratorContext, 'random'>[] = [];
    registerMockGenerator('keepsContext', ({random, ...context}) => (asked.push(context), random.string(4, 'abc')));
    const value = {word: 'ab', mail: 'ab@c.io'} as Asking;
    expect(getRunTypeId(value)).toBe(getRunTypeId<Asking>());
    expect(createMockDataFn(value)({mock: {seed: 1}})).toEqual(createMockDataFn<Asking>()({mock: {seed: 1}}));
    for (const runType of [getRunType<Asking>(), getRunType(value)] as RunType[]) {
      asked.length = 0;
      const report = await checkSameValues(runType, {title: 'asking', seeds: [1], calls: 1});
      expect([report.generated, report.difference]).toEqual([true, undefined]);
      const half = asked.length / 2;
      expect(asked.slice(half)).toEqual(asked.slice(0, half));
      expect(asked[0]).toMatchObject({lo: 2, hi: 9, params: {pattern: {source: '^[a-c]+$'}, generator: 'keepsContext'}});
      asked.slice(half).forEach(({params}, i) => expect(params).toBe(asked[i]!.params));
    }
  });
});
