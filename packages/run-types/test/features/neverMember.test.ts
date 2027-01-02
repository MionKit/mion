// No value has a required `never` member: validate, errors and parse refuse its object, no union picks it.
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
  type InjectTypeFnArgs,
} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {expectValidationError} from '../suites/parse/oracle.ts';

type Check = (value: unknown) => boolean;
interface Readers {
  validate: Check;
  errors: (value: unknown) => unknown[];
  parse: (value: unknown) => unknown;
  jsonParse: (text: string) => unknown;
}

function readersOf<T>(fns?: InjectTypeFnArgs<T, 'validate', 'validationErrors', 'parseClone', 'jsonParseClone'>): Readers {
  return {
    validate: createValidateFn<T>(undefined, undefined, fns?.[0]) as Check,
    errors: createGetValidationErrorsFn<T>(undefined, undefined, fns?.[1]),
    parse: createParseFn<T>(undefined, undefined, fns?.[2]),
    jsonParse: createJsonParseFn<T>(undefined, undefined, fns?.[3]),
  };
}

function expectRefused(readers: Readers, values: unknown[]): void {
  for (const value of values) {
    expect(readers.validate(value), `validate ${JSON.stringify(value)}`).toBe(false);
    expect(readers.errors(value).length, `errors ${JSON.stringify(value)}`).toBeGreaterThan(0);
    expectValidationError(readers.parse, value);
    expectValidationError(readers.jsonParse, JSON.stringify(value));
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
    const readers = readersOf<{a: never}>();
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
    const readers = readersOf<Deep>();
    expectRefused(readers, [{p: {q: {}}, c: 1}, {p: {}, c: 1}, {c: 1}]);
  });

  it('beside members that hold no data', () => {
    type Beside = {p: {a: never; f(): void}; q: number};
    const readers = readersOf<Beside>();
    expectRefused(readers, [{p: {}, q: 1}, {q: 1}]);
  });

  it('in a property and a list, value-first', () => {
    const dead = RT.object({a: RT.never(), c: TF.number()});
    const held = createValidateFn(RT.object({p: dead}));
    const list = createValidateFn(RT.array(dead));
    expect([held({p: {c: 1}}), list([{c: 1}]), list([])]).toEqual([false, false, true]);
  });

  it('in a class', () => {
    class NeverMemberClass {
      a!: never;
      n = 1;
    }
    const readers = readersOf<NeverMemberClass>();
    expectRefused(readers, [{n: 1}, {a: 1, n: 1}]);
  });
});

describe('every parse strategy refuses it', () => {
  type Dead = {n: number; a: never};
  type DeadArm = Dead | {b: Date};

  it('mutate', () => {
    const parse = createParseFn<Dead>(undefined, {strategy: 'mutate'});
    for (const wire of [{n: 1}, {n: 1, a: 1}]) expect(() => parse(wire)).toThrow('expected never at $.a');
    const arm = createParseFn<DeadArm>(undefined, {strategy: 'mutate'});
    expect(arm({b: '1970-01-01T00:00:00.000Z'})).toEqual({b: new Date(0)});
    expect(() => arm({n: 1})).toThrow('expected union at $');
  });

  it('compact', () => {
    const parse = createParseFn<Dead>(undefined, {strategy: 'compact'});
    for (const wire of [[1], [1, null], [1, 1]]) expect(() => parse(wire)).toThrow('expected never at $.a');
    const arm = createParseFn<DeadArm>(undefined, {strategy: 'compact'});
    const encode = createJsonEncoderFn<DeadArm>(undefined, {strategy: 'compact'});
    expect(arm(JSON.parse(encode({b: new Date(0)})!))).toEqual({b: new Date(0)});
    for (const wire of [[123], [], {}]) expectValidationError(arm, wire);
    const plain = createParseFn<{a: never} | {b: string}>(undefined, {strategy: 'compact'});
    expect(plain(['x'])).toEqual({b: 'x'});
    expectValidationError(plain, [123]);
    const numbered = createParseFn<{a: never} | string | Date>(undefined, {strategy: 'compact'});
    expect(numbered([0, 'x'])).toBe('x');
    for (const wire of [[-1, []], []]) expectValidationError(numbered, wire);
    const tagged = createParseFn<{t: 'a'; v: never} | {t: 'b'; w: Date}>(undefined, {strategy: 'compact'});
    for (const wire of [['a'], ['a', 1]]) expectValidationError(tagged, wire);
  });

  it('compact, a key whose type is `never`', () => {
    type Tagged = {n: number; [key: `x-${string}`]: never};
    const parse = createParseFn<Tagged>(undefined, {strategy: 'compact'});
    const encode = createJsonEncoderFn<Tagged>(undefined, {strategy: 'compact'});
    const wire = JSON.parse(encode({n: 1})!);
    expect(parse(wire)).toEqual({n: 1});
    expect(() => createParseFn<Tagged>()({n: 1, 'x-a': 2})).toThrow('expected never');
    const rest = createParseFn<Record<string, never>>(undefined, {strategy: 'compact'});
    expect(rest({})).toEqual({});
    expectValidationError(rest, {a: 1});
  });
});

it('a strict check names the member once', () => {
  type Dead = {a: never; c: number};
  const errors = createGetValidationErrorsFn<Dead>(undefined, {checkUnknowns: true});
  expect(errors({a: 1, c: 1})).toEqual([{path: ['a'], expected: 'never'}]);
  expect(errors({a: 1, c: 1, z: 1})).toHaveLength(2);
  const strict = createValidateFn<Dead>(undefined, {checkUnknowns: true});
  const strictParse = createParseFn<Dead>(undefined, {checkUnknowns: true});
  const refused: unknown[] = [{c: 1}, {a: 1, c: 1}];
  for (const value of refused) {
    expect(strict(value)).toBe(false);
    expectValidationError(strictParse, value);
  }
  const unionKeys = createValidateFn<Dead | {b: string}>(undefined, {checkUnionUnknowns: true}) as Check;
  expect([unionKeys({b: 'x'}), unionKeys({c: 1}), unionKeys({a: 1, b: 'x'})]).toEqual([true, false, false]);
});

// Every test above names its type; these take it from a value.
it('the type is read from a value', () => {
  const union = JSON.parse('null') as {a: never} | {b: string};
  const record = JSON.parse('null') as Record<string, never>;
  const clash = JSON.parse('null') as {u: {k: 'x'} & {k: 'y'}};
  const member = JSON.parse('null') as {p: {a: never}; c: number};
  const list = JSON.parse('null') as {a: never}[];
  const unionIs = createValidateFn(union);
  expect([unionIs({b: 'x'}), unionIs({})]).toEqual([true, false]);
  expectValidationError(createParseFn(union), {});
  const recordIs = createValidateFn(record);
  expect([recordIs({}), recordIs({a: 1})]).toEqual([true, false]);
  expectValidationError(createParseFn(record), {a: 1});
  expect(createValidateFn(clash)({u: {k: 'x'}})).toBe(false);
  expectValidationError(createParseFn(clash), {u: {k: 'x'}});
  expect(createValidateFn(member)({p: {}, c: 1})).toBe(false);
  expectValidationError(createParseFn(member), {p: {}, c: 1});
  const listIs = createValidateFn(list);
  expect([listIs([]), listIs([{}])]).toEqual([true, false]);
  expectValidationError(createParseFn(list), [{}]);
});

describe('slots and items hold an object that has no value', () => {
  it('a list of them accepts only the empty list', () => {
    type List = {a: never}[];
    const readers = readersOf<List>();
    expectAccepted(readers, [[]]);
    expectRefused(readers, [[{}], [{a: 1}]]);
  });

  it('an optional member or slot can only be left out', () => {
    type Optional = {n: number; p?: {a: never}};
    const readers = readersOf<Optional>();
    expectAccepted(readers, [{n: 1}]);
    expectRefused(readers, [{n: 1, p: {}}]);
    const slot = createValidateFn<[number, {a: never}?]>();
    expect([slot([1]), slot([1, {}])]).toEqual([true, false]);
    expectValidationError(createParseFn<[number, {a: never}?]>(), [1, {}]);
  });

  it('an optional `never` still refuses only the key', () => {
    const validate = createValidateFn<{a?: never; b: string}>();
    expect([validate({b: 'x'}), validate({a: 1, b: 'x'})]).toEqual([true, false]);
  });

  it('a Map and a Set accept only the empty one', () => {
    const map = createValidateFn<Map<string, {a: never}>>();
    const set = createValidateFn<Set<{a: never}>>();
    expect([map(new Map()), map(new Map([['k', {}]])), set(new Set()), set(new Set([{}]))]).toEqual([true, false, true, false]);
    expectValidationError(createParseFn<Map<string, {a: never}>>(), [['k', {}]]);
    expectValidationError(createParseFn<Set<{a: never}>>(), [{}]);
  });
});

describe('a record of `never` accepts only an object with no matching key', () => {
  it('refuses any key', () => {
    type NoKeys = Record<string, never>;
    const readers = readersOf<NoKeys>();
    expectAccepted(readers, [{}]);
    expectRefused(readers, [{a: 1}, {a: null}]);
  });

  it('refuses any key, value-first and inside a property', () => {
    const record = createValidateFn(RT.record(TF.string(), RT.never()));
    const held = createValidateFn<{r: Record<string, never>}>();
    expect([record({}), record({a: 1}), held({r: {}}), held({r: {a: 1}})]).toEqual([true, false, true, false]);
    const list = createValidateFn<Record<string, never>[]>();
    expect([list([{}]), list([{a: 1}])]).toEqual([true, false]);
  });

  it('refuses the keys of its pattern', () => {
    const validate = createValidateFn<{n: number; [key: `x-${string}`]: never}>();
    expect([validate({n: 1}), validate({n: 1, 'x-a': 2})]).toEqual([true, false]);
  });

  it('refuses a key its pattern does not take, as every pattern record does', () => {
    type Never = {n: number; [key: `x-${string}`]: never};
    type Text = {n: number; [key: `x-${string}`]: string | number};
    expectRefused(readersOf<Never>(), [{n: 1, q: 3}]);
    expectRefused(readersOf<Text>(), [{n: 1, q: 3}]);
  });

  it('a pattern takes its key before the other signature', () => {
    type Both = {[key: `x-${string}`]: never; [key: string]: string};
    const readers = readersOf<Both>();
    expectAccepted(readers, [{a: 'b'}]);
    expectRefused(readers, [{'x-a': 'b'}]);
  });
});

describe('a union never picks an arm that has no value', () => {
  it('checks the other arm', () => {
    type Union = {a: never} | {b: string};
    const readers = readersOf<Union>();
    expectAccepted(readers, [{b: 'x'}]);
    expectRefused(readers, [{b: 123}, {}, {a: 1}]);
  });

  it('checks the other arm, value-first', () => {
    const schema = RT.union([RT.object({a: RT.never()}), RT.object({b: TF.string()})]);
    const readers: Readers = {
      validate: createValidateFn(schema),
      errors: createGetValidationErrorsFn(schema),
      parse: createParseFn(schema),
      jsonParse: createJsonParseFn(schema),
    };
    expectAccepted(readers, [{b: 'x'}]);
    expectRefused(readers, [{b: 123}, {}]);
  });

  it('inside a property and a list', () => {
    type Union = {a: never} | {b: string};
    const held = createValidateFn<{u: Union}>();
    const list = createValidateFn<Union[]>();
    expect([held({u: {b: 'x'}}), held({u: {}}), list([{b: 'x'}]), list([{b: 1}])]).toEqual([true, false, true, false]);
  });

  it('an arm with no value deeper inside', () => {
    type Union = {p: {a: never}} | {b: string};
    const readers = readersOf<Union>();
    expectAccepted(readers, [{b: 'x'}]);
    expectRefused(readers, [{p: {}}, {p: {a: 1}}, {}]);
  });

  it('every arm without a value', () => {
    type Union = {a: never} | {b: {c: never}};
    const readers = readersOf<Union>();
    expectRefused(readers, [{}, {a: 1}, {b: {}}]);
  });

  it('keeps the numbers of the other arms', () => {
    type Clash = {k: 'x'} & {k: 'y'};
    const clash = createJsonEncoderFn<Clash | string | Date | bigint>();
    expect(clash(new Date(0))).toBe('[3,"1970-01-01T00:00:00.000Z"]');
    const lists = createJsonEncoderFn<Date[] | {a: never; z: string}[] | bigint[]>();
    expect(lists([new Date(0)])).toBe('[2,["1970-01-01T00:00:00.000Z"]]');
    const compact = createJsonEncoderFn<{a: never} | {a: string; x?: Date}>(undefined, {strategy: 'compact'});
    expect(compact({a: 'q'})).toBe('["q",0]');
    expect(createJsonEncoderFn<{a: never; c: string}[] | {d: string}>()({d: 'q'})).toBe('{"d":"q"}');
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
    const readers = readersOf<Clash>();
    expectRefused(readers, [{n: 'x'}, {id: 'i', n: 'x'}, {id: 1, n: 'x'}]);
    expect(createValidateFn<{p: Clash}>()({p: {id: 'i', n: 'x'}})).toBe(false);
    expect(createValidateFn<Clash[]>()([{id: 'i', n: 'x'}])).toBe(false);
  });

  it('on a literal, where TypeScript makes the whole type `never`', () => {
    type Clash = {k: 'x'} & {k: 'y'};
    const readers = readersOf<Clash>();
    expectRefused(readers, [{k: 'x'}, {k: 'y'}, {}]);
    expect(readers.errors({k: 'x'})).toEqual([{path: ['k'], expected: 'never'}]);
    const inUnion = createParseFn<Clash | {b: string}>();
    expect(inUnion({b: 'x'})).toEqual({b: 'x'});
    expectValidationError(inUnion, {k: 'x'});
  });

  it('on a literal, inside an object and beside a template literal', () => {
    type Inside = {u: Readonly<{k: 'x'; id: `a-${string}`}> & {k: 'y'}; z: number};
    const validate = createValidateFn<Inside>();
    expect([validate({u: {k: 'x', id: 'a-1'}, z: 1}), validate({u: {k: 'y', id: 'a-1'}, z: 1})]).toEqual([false, false]);
  });
});

describe('a slot typed `undefined` takes nothing else', () => {
  type Slot = {a?: never; b: string};
  const slot: Slot = {b: 'x'};
  const parsers = (): Array<(value: unknown) => unknown> => [
    createParseFn<Slot>(),
    createParseFn(slot),
    createParseFn<Slot>(undefined, {strategy: 'mutate'}),
    createParseFn(slot, {strategy: 'mutate'}),
  ];

  it('a key that is there', () => {
    for (const parse of parsers()) {
      expect(parse({b: 'x'})).toEqual({b: 'x'});
      expect(() => parse({a: 1, b: 'x'})).toThrow('expected undefined at $.a, got number');
      expect(() => parse({a: null, b: 'x'})).toThrow('expected undefined at $.a, got null');
    }
  });

  it('a key in the JSON text', () => {
    for (const parse of [
      createJsonParseFn<Slot>(),
      createJsonParseFn(slot),
      createJsonParseFn<Slot>(undefined, {strategy: 'mutate'}),
      createJsonParseFn(slot, {strategy: 'mutate'}),
    ]) {
      expect(parse('{"b":"x"}')).toEqual({b: 'x'});
      // A native build checks the JSON kind first, and says `null`.
      expect(() => parse('{"a":1,"b":"x"}')).toThrow(/expected (undefined|null) at \$\.a, got number/);
      expect(() => parse('{"a":null,"b":"x"}')).toThrow('expected undefined at $.a, got null');
    }
  });

  it('a compact slot takes `null`, which is how it writes `undefined`', () => {
    for (const parse of [
      createJsonParseFn<Slot>(undefined, {strategy: 'compact'}),
      createJsonParseFn(slot, {strategy: 'compact'}),
    ]) {
      expect(parse('["x",null]')).toEqual({b: 'x', a: undefined});
      expect(() => parse('["x",1]')).toThrow('expected undefined at $[1], got number');
    }
  });

  it('beside a branded member, which reads as its base', () => {
    const parse = createJsonParseFn<{a?: undefined; day: Date & {__id?: 'Day'}}>();
    const text = '"1970-01-01T00:00:00.000Z"';
    expect(parse(`{"day":${text}}`).day).toEqual(new Date(0));
    expect(() => parse(`{"a":1,"day":${text}}`)).toThrow(/expected (undefined|null) at \$\.a, got number/);
    expect(() => parse('{"day":1}')).toThrow('at $.day, got number');
  });

  it('a name every object inherits', () => {
    const parse = createJsonParseFn<{constructor?: undefined; b: string}>();
    expect(parse('{"b":"x"}')).toEqual({b: 'x', constructor: undefined});
    expect(() => parse('{"constructor":1,"b":"x"}')).toThrow('expected undefined at $.constructor, got number');
  });

  it('a list, a tuple, a record and the root', () => {
    const refused: Array<[(value: unknown) => unknown, unknown, unknown, string]> = [
      [createParseFn<undefined[]>(), [null], [1], 'undefined at $[0]'],
      [createParseFn<[string, void?]>(), ['a', null], ['a', 1], 'void at $[1]'],
      [createParseFn<Record<string, undefined>>(), {}, {a: null}, 'undefined at $.a'],
      [createParseFn<void>(), [null], [1], 'void at $'],
      [createParseFn<undefined>(), null, 1, 'undefined at $'],
    ];
    for (const [parse, written, wrong, expected] of refused) {
      expect(() => parse(structuredClone(written))).not.toThrow();
      expect(() => parse(wrong)).toThrow(`expected ${expected}, got`);
    }
  });

  it('a Map and a Set', () => {
    const [parseMap, parseSet] = [createParseFn<Map<string, undefined>>(), createParseFn<Set<undefined>>()];
    expect(parseMap([['a', null]])).toEqual(new Map([['a', undefined]]));
    expect(parseSet([null])).toEqual(new Set([undefined]));
    expect(() => parseMap([['a', 1]])).toThrow('expected undefined at $[0][1], got number');
    expect(() => parseSet([1])).toThrow('expected undefined at $[0], got number');
  });

  it('mutate keeps the key the other member of a union declares', () => {
    const parse = createJsonParseFn<{a?: undefined} | {a: string}>(undefined, {strategy: 'mutate'});
    expect(parse('{"a":"x"}')).toEqual({a: 'x'});
  });
});

describe('what the encoder writes for `undefined` parses back', () => {
  interface Slots {
    opt?: undefined;
    req: undefined;
    or: string | undefined;
    list: undefined[];
    pair: [undefined, string];
  }
  // Fresh each time: `mutate` writes into the value.
  const slots = (): Slots => ({
    opt: undefined,
    req: undefined,
    or: undefined,
    list: [undefined],
    pair: [undefined, 'a'],
  });

  it('in every slot', () => {
    const clone = createJsonEncoderFn<Slots>()(slots())!;
    const compact = createJsonEncoderFn<Slots>(undefined, {strategy: 'compact'})(slots())!;
    expect(createJsonParseFn<Slots>()(clone)).toEqual(slots());
    expect(createJsonParseFn<Slots>(undefined, {strategy: 'compact'})(compact)).toEqual(slots());
  });

  it('in every slot, mutate', () => {
    const text = createJsonEncoderFn<Slots>(undefined, {strategy: 'mutate'})(slots())!;
    expect(createJsonParseFn<Slots>(undefined, {strategy: 'mutate'})(text)).toEqual(slots());
  });

  it('in a Map and in a Set', () => {
    interface Held {
      map: Map<undefined, void>;
      set: Set<undefined>;
    }
    const held = (): Held => ({map: new Map([[undefined, undefined]]), set: new Set([undefined])});
    expect(createJsonParseFn<Held>()(createJsonEncoderFn<Held>()(held())!)).toEqual(held());
    const mutate = createJsonEncoderFn<Held>(undefined, {strategy: 'mutate'})(held())!;
    expect(createJsonParseFn<Held>(undefined, {strategy: 'mutate'})(mutate)).toEqual(held());
    const compact = createJsonEncoderFn<Held>(undefined, {strategy: 'compact'})(held())!;
    expect(createJsonParseFn<Held>(undefined, {strategy: 'compact'})(compact)).toEqual(held());
  });

  it('in an optional slot and in the rest of a tuple', () => {
    type Pair = [string, undefined?, void?];
    const pair: Pair = ['a', undefined, undefined];
    expect(createJsonParseFn<Pair>()(createJsonEncoderFn<Pair>()(pair)!)).toEqual(pair);
    expect(createJsonParseFn(pair, {strategy: 'mutate'})(createJsonEncoderFn(pair, {strategy: 'mutate'})([...pair])!)).toEqual(
      pair
    );
    type Rest = [string, ...undefined[]];
    expect(createJsonParseFn<Rest>()(createJsonEncoderFn<Rest>()(['a', undefined])!)).toEqual(['a', undefined]);
  });

  it('at the root', () => {
    const parseVoid = createJsonParseFn<void>() as (text: string) => unknown;
    expect(parseVoid(createJsonEncoderFn<void>()(undefined)!)).toBe(undefined);
    expect(createJsonParseFn<undefined>()(createJsonEncoderFn<undefined>()(undefined)!)).toBe(undefined);
  });
});

describe('a list of `never` is an empty list', () => {
  interface Collections {
    map: Map<string, never>;
    set: Set<never>;
  }
  const collections: Collections = {map: new Map<string, never>(), set: new Set<never>()};

  it('a Map and a Set go through every JSON function', () => {
    const clone = createJsonEncoderFn<Collections>()(collections)!;
    const compact = createJsonEncoderFn<Collections>(undefined, {strategy: 'compact'})(collections)!;
    expect([clone, compact]).toEqual(['{"map":[],"set":[]}', '[[],[]]']);
    expect(createJsonDecoderFn<Collections>()(clone)).toEqual(collections);
    expect(createJsonParseFn(collections)(clone)).toEqual(collections);
    expect(createJsonDecoderFn<Collections>(undefined, {strategy: 'compact'})(compact)).toEqual(collections);
    expect(createJsonParseFn(collections, {strategy: 'compact'})(compact)).toEqual(collections);
  });

  it('a Map and a Set, mutate', () => {
    const mutate = createJsonEncoderFn(collections, {strategy: 'mutate'})({...collections})!;
    expect(mutate).toBe('{"map":[],"set":[]}');
    expect(createJsonDecoderFn(collections, {strategy: 'mutate'})(mutate)).toEqual(collections);
    expect(createJsonParseFn<Collections>(undefined, {strategy: 'mutate'})(mutate)).toEqual(collections);
  });

  it('parse refuses an item of a Map and of a Set', () => {
    expect(() => createParseFn<Map<string, never>>()([['a', 1]])).toThrow('expected never at $[0][1], got number');
    expect(() => createParseFn<Set<never>>()([1])).toThrow('expected never at $[0], got number');
  });

  it('an array goes through every JSON function, in every strategy', () => {
    interface Empty {
      list: never[];
    }
    const empty: Empty = {list: []};
    const clone = createJsonEncoderFn<Empty>()(empty)!;
    const mutate = createJsonEncoderFn(empty, {strategy: 'mutate'})({...empty})!;
    const compact = createJsonEncoderFn<Empty>(undefined, {strategy: 'compact'})(empty)!;
    expect(createJsonDecoderFn<Empty>()(clone)).toEqual(empty);
    expect(createJsonParseFn(empty)(clone)).toEqual(empty);
    expect(createJsonDecoderFn(empty, {strategy: 'mutate'})(mutate)).toEqual(empty);
    expect(createJsonParseFn<Empty>(undefined, {strategy: 'mutate'})(mutate)).toEqual(empty);
    expect(createJsonDecoderFn<Empty>(undefined, {strategy: 'compact'})(compact)).toEqual(empty);
    expect(createJsonParseFn(empty, {strategy: 'compact'})(compact)).toEqual(empty);
  });

  it('parse refuses an item of an array', () => {
    const list: never[] = [];
    for (const parse of [
      createParseFn<never[]>(),
      createParseFn(list),
      createParseFn<never[]>(undefined, {strategy: 'mutate'}),
    ]) {
      expect(parse([])).toEqual([]);
      expect(() => parse([1])).toThrow('expected never at $[0], got number');
    }
    expect(() => createJsonParseFn<never[]>()('[null]')).toThrow('expected never at $[0], got null');
  });

  it('a rest of a tuple', () => {
    type Rest = [string, ...never[]];
    const rest: Rest = ['a'];
    const wires = [
      createJsonEncoderFn<Rest>()(rest)!,
      createJsonEncoderFn(rest, {strategy: 'mutate'})(['a'])!,
      createJsonEncoderFn<Rest>(undefined, {strategy: 'compact'})(rest)!,
    ];
    expect(wires).toEqual(['["a"]', '["a"]', '["a"]']);
    for (const decode of [createJsonDecoderFn<Rest>(), createJsonDecoderFn(rest), createJsonParseFn<Rest>()]) {
      expect(decode('["a"]')).toEqual(rest);
    }
    expect(() => createParseFn<Rest>()(['a', 1])).toThrow('expected never at $[1], got number');
  });

  it('an array in a union and in a record', () => {
    type Either = {k: 'a'; l: never[]} | {k: 'b'; l: Date[]};
    const dated: Either = {k: 'b', l: [new Date(0)]};
    const [encode, parse] = [createJsonEncoderFn<Either>(), createJsonParseFn<Either>()];
    for (const value of [{k: 'a', l: []}, dated] as Either[]) expect(parse(encode(value)!)).toEqual(value);
    expect(createJsonParseFn<Record<string, never[]>>()('{"a":[]}')).toEqual({a: []});
  });
});

describe('a value typed as a clash', () => {
  type Clash = {k: 0} & {k: 1};

  it('gives the same function as the type', () => {
    const value = {k: 0} as unknown as Clash;
    expect(getRunTypeId(value)).toBe(getRunTypeId<Clash>());
    for (const validate of [createValidateFn<Clash>(), createValidateFn(value)] as Check[]) {
      expect([{k: 0}, {k: 1}, {}, 'x', undefined].map(validate)).toEqual([false, false, false, false, false]);
    }
    for (const parse of [createParseFn<Clash>(), createParseFn(value)]) expectValidationError(parse, {k: 0});
  });

  it('keeps the other arms of a union', () => {
    const value = 'x' as Clash | string;
    for (const validate of [createValidateFn<Clash | string>(), createValidateFn(value)] as Check[]) {
      expect([validate('x'), validate({k: 0})]).toEqual([true, false]);
    }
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
