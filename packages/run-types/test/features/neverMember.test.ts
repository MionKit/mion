// A required `never` member means no value has the type: every reader refuses it, and no union picks it.
import {describe, expect, it} from 'vitest';
import {
  createGetValidationErrorsFn,
  createJsonDecoderFn,
  createJsonEncoderFn,
  createJsonParseFn,
  createParseFn,
  createValidateFn,
  getRunTypeId,
  type DataOnly,
} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';
import {createMockDataFn} from '@mionjs/run-types/mocking';

type Check = (value: unknown) => boolean;
interface Readers {
  validate: Check;
  errors: (value: unknown) => unknown[];
  parse: (value: unknown) => unknown;
  jsonParse: (text: string) => unknown;
}

function expectRefused(readers: Readers, values: unknown[]): void {
  for (const value of values) {
    expect(readers.validate(value), `validate ${JSON.stringify(value)}`).toBe(false);
    expect(readers.errors(value).length, `errors ${JSON.stringify(value)}`).toBeGreaterThan(0);
    expect(() => readers.parse(value), `parse ${JSON.stringify(value)}`).toThrow();
    expect(() => readers.jsonParse(JSON.stringify(value)), `jsonParse ${JSON.stringify(value)}`).toThrow();
  }
}

function expectAccepted(readers: Readers, values: unknown[]): void {
  for (const value of values) {
    expect(readers.validate(value), `validate ${JSON.stringify(value)}`).toBe(true);
    expect(readers.errors(value)).toEqual([]);
    expect(readers.parse(value)).toEqual(value);
    expect(readers.jsonParse(JSON.stringify(value))).toEqual(value);
  }
}

const NO_VALUE = 'Cannot mock this type: no value can satisfy it.';

describe('an object with a required `never` member has no value', () => {
  it('alone', () => {
    const readers: Readers = {
      validate: createValidateFn<{a: never}>(),
      errors: createGetValidationErrorsFn<{a: never}>(),
      parse: createParseFn<{a: never}>(),
      jsonParse: createJsonParseFn<{a: never}>(),
    };
    expectRefused(readers, [{}, {a: 1}, {a: null}, [], null, 'x']);
  });

  it('value-first', () => {
    const schema = RT.object({a: RT.never(), c: TF.number()});
    const readers: Readers = {
      validate: createValidateFn(schema),
      errors: createGetValidationErrorsFn(schema),
      parse: createParseFn(schema),
      jsonParse: createJsonParseFn(schema),
    };
    expectRefused(readers, [{c: 1}, {a: 1, c: 1}, {}]);
  });

  it('deep inside an object', () => {
    type Deep = {p: {q: {a: never}}; c: number};
    const readers: Readers = {
      validate: createValidateFn<Deep>(),
      errors: createGetValidationErrorsFn<Deep>(),
      parse: createParseFn<Deep>(),
      jsonParse: createJsonParseFn<Deep>(),
    };
    expectRefused(readers, [{p: {q: {}}, c: 1}, {p: {}, c: 1}, {c: 1}]);
  });

  it('in a class', () => {
    class NeverMemberClass {
      a!: never;
      n = 1;
    }
    const readers: Readers = {
      validate: createValidateFn<NeverMemberClass>(),
      errors: createGetValidationErrorsFn<NeverMemberClass>(),
      parse: createParseFn<NeverMemberClass>(),
      jsonParse: createJsonParseFn<NeverMemberClass>(),
    };
    expectRefused(readers, [{n: 1}, {a: 1, n: 1}]);
  });
});

describe('slots and items hold an object that has no value', () => {
  it('a list of them accepts only the empty list', () => {
    type List = {a: never}[];
    const readers: Readers = {
      validate: createValidateFn<List>(),
      errors: createGetValidationErrorsFn<List>(),
      parse: createParseFn<List>(),
      jsonParse: createJsonParseFn<List>(),
    };
    expectAccepted(readers, [[]]);
    expectRefused(readers, [[{}], [{a: 1}]]);
  });

  it('an optional member or slot can only be left out', () => {
    type Optional = {n: number; p?: {a: never}};
    const readers: Readers = {
      validate: createValidateFn<Optional>(),
      errors: createGetValidationErrorsFn<Optional>(),
      parse: createParseFn<Optional>(),
      jsonParse: createJsonParseFn<Optional>(),
    };
    expectAccepted(readers, [{n: 1}]);
    expectRefused(readers, [{n: 1, p: {}}]);
    const slot = createValidateFn<[number, {a: never}?]>();
    expect([slot([1]), slot([1, {}])]).toEqual([true, false]);
  });

  it('an optional `never` still refuses only the key', () => {
    const validate = createValidateFn<{a?: never; b: string}>();
    expect([validate({b: 'x'}), validate({a: 1, b: 'x'})]).toEqual([true, false]);
  });

  it('a Map and a Set accept only the empty one', () => {
    const map = createValidateFn<Map<string, {a: never}>>();
    const set = createValidateFn<Set<{a: never}>>();
    expect([map(new Map()), map(new Map([['k', {}]])), set(new Set()), set(new Set([{}]))]).toEqual([true, false, true, false]);
  });
});

describe('a record of `never` accepts only an object with no matching key', () => {
  it('refuses any key', () => {
    type NoKeys = Record<string, never>;
    const readers: Readers = {
      validate: createValidateFn<NoKeys>(),
      errors: createGetValidationErrorsFn<NoKeys>(),
      parse: createParseFn<NoKeys>(),
      jsonParse: createJsonParseFn<NoKeys>(),
    };
    expectAccepted(readers, [{}]);
    expectRefused(readers, [{a: 1}, {a: null}]);
  });

  it('refuses the keys of its pattern', () => {
    const validate = createValidateFn<{n: number; [key: `x-${string}`]: never}>();
    expect([validate({n: 1}), validate({n: 1, 'x-a': 2})]).toEqual([true, false]);
  });
});

describe('a union never picks an arm that has no value', () => {
  it('checks the other arm', () => {
    type Union = {a: never} | {b: string};
    const readers: Readers = {
      validate: createValidateFn<Union>(),
      errors: createGetValidationErrorsFn<Union>(),
      parse: createParseFn<Union>(),
      jsonParse: createJsonParseFn<Union>(),
    };
    expectAccepted(readers, [{b: 'x'}]);
    expectRefused(readers, [{b: 123}, {}, {a: 1}]);
  });

  it('checks the other arm, value-first', () => {
    const schema = RT.union([RT.object({a: RT.never()}), RT.object({b: TF.string()})]);
    const validate = createValidateFn(schema);
    expect([validate({b: 'x'}), validate({b: 123}), validate({})]).toEqual([true, false, false]);
  });

  it('an arm with no value deeper inside', () => {
    type Union = {p: {a: never}} | {b: string};
    const readers: Readers = {
      validate: createValidateFn<Union>(),
      errors: createGetValidationErrorsFn<Union>(),
      parse: createParseFn<Union>(),
      jsonParse: createJsonParseFn<Union>(),
    };
    expectAccepted(readers, [{b: 'x'}]);
    expectRefused(readers, [{p: {}}, {p: {a: 1}}, {}]);
  });

  it('every arm without a value', () => {
    type Union = {a: never} | {b: {c: never}};
    const readers: Readers = {
      validate: createValidateFn<Union>(),
      errors: createGetValidationErrorsFn<Union>(),
      parse: createParseFn<Union>(),
      jsonParse: createJsonParseFn<Union>(),
    };
    expectRefused(readers, [{}, {a: 1}, {b: {}}]);
  });

  it('keeps the number of the arm it writes', () => {
    type Union = {a: never}[] | {b: Date}[];
    const encode = createJsonEncoderFn<Union>();
    const text = encode([{b: new Date(0)}]);
    expect(text).toBe('[1,[{"b":"1970-01-01T00:00:00.000Z"}]]');
    expect(createJsonDecoderFn<Union>()(text!)).toEqual([{b: new Date(0)}]);
  });
});

describe('joined types that disagree on a member', () => {
  it('on its type', () => {
    type Clash = {id: string; n: string} & {id: number; n: string};
    const readers: Readers = {
      validate: createValidateFn<Clash>(),
      errors: createGetValidationErrorsFn<Clash>(),
      parse: createParseFn<Clash>(),
      jsonParse: createJsonParseFn<Clash>(),
    };
    expectRefused(readers, [{n: 'x'}, {id: 'i', n: 'x'}, {id: 1, n: 'x'}]);
  });

  it('on a literal, where TypeScript makes the whole type `never`', () => {
    type Clash = {k: 'x'} & {k: 'y'};
    const readers: Readers = {
      validate: createValidateFn<Clash>() as Check,
      errors: createGetValidationErrorsFn<Clash>(),
      parse: createParseFn<Clash>(),
      jsonParse: createJsonParseFn<Clash>(),
    };
    expectRefused(readers, [{k: 'x'}, {k: 'y'}, {}]);
    expect(readers.errors({k: 'x'})).toEqual([{path: ['k'], expected: 'never'}]);
  });

  it('on a literal, inside an object and beside a template literal', () => {
    type Inside = {u: Readonly<{k: 'x'; id: `a-${string}`}> & {k: 'y'}; z: number};
    const validate = createValidateFn<Inside>();
    expect([validate({u: {k: 'x', id: 'a-1'}, z: 1}), validate({u: {k: 'y', id: 'a-1'}, z: 1})]).toEqual([false, false]);
  });
});

describe('`DataOnly<T>` keeps the member, so both read the same', () => {
  type Union = {a: never; f: () => void} | {b: string; f: () => void};

  it('static: one id', () => {
    expect(getRunTypeId<DataOnly<{a: never; c: number}>>()).toBe(getRunTypeId<{a: never; c: number}>());
    const plain = createValidateFn<Union>();
    const projected = createValidateFn<DataOnly<Union>>();
    for (const value of [{b: 'x'}, {b: 1}, {a: 1}, {}]) expect(projected(value)).toBe(plain(value));
  });

  it('value-first: one id', () => {
    const schema = RT.object({a: RT.never(), c: TF.number()});
    expect(getRunTypeId(schema)).toBe(getRunTypeId<DataOnly<{a: never; c: number}>>());
  });

  it('a mock refuses both', () => {
    type Joined = {a: never} & {b: Set<'x'>[]};
    expect(() => createMockDataFn<Joined>()({mock: {seed: 1}})).toThrow(NO_VALUE);
    expect(() => createMockDataFn<DataOnly<Joined>>()({mock: {seed: 1}})).toThrow(NO_VALUE);
  });
});
