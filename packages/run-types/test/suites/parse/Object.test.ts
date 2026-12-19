import {describe, expect, it} from 'vitest';
import {
  createParseFn,
  createRestoreFromJsonFn,
  createValidateFn,
  getRunTypeId,
  UNSAFE_PROPERTY_NAME_MESSAGE,
} from '@mionjs/run-types';
import {registerClassSerializer} from '@mionjs/run-types/runtime';
import {unregisterClassSerializer} from '../../../src/runtypes/classSerializerRegistry.ts';
import '@mionjs/run-types/formats';
import type * as TF from '@mionjs/run-types/formats';
import {assertParseMatchesOracle, createReferenceParse, expectValidationError} from './oracle.ts';

interface Address {
  city: string;
  zip?: string;
}

interface User {
  id: number;
  name: string;
  joined: Date;
  balance: bigint;
  address: Address;
  nickname?: string;
}

interface OptionalOnly {
  a?: number;
  b?: string;
}

interface WithAnyUnknown {
  payload: unknown;
  raw: any;
  note?: unknown;
}

class Account {
  static version = 1;
  constructor(
    public owner: string,
    public createdAt: Date,
    public amount: bigint
  ) {}
  label(): string {
    return `${this.owner}:${this.amount}`;
  }
}

class Point {
  constructor(
    public x: number,
    public y: number
  ) {}
}

type BoundedObj = TF.FormattedObject<{a: string; b?: number; c?: boolean}, {minProperties: 1; maxProperties: 2}>;
type PatternObj = TF.FormattedObject<{id: string}, {patternProperties: {'^d_': Date; '^n_': number}}>;
type ShortKeyObj = TF.FormattedObject<Record<string, number>, {propertyNames: TF.String<{maxLength: 3}>}>;

describe('parse phase 3: objects, interfaces, and classes (paired static and reflection)', () => {
  it('resolves static and reflection forms to the same run-type id and compiled fn', () => {
    const sample: User = {
      id: 1,
      name: 'Ada',
      joined: new Date('2026-01-01T00:00:00.000Z'),
      balance: 42n,
      address: {city: 'London'},
    };
    expect(getRunTypeId<User>()).toBe(getRunTypeId(sample));
    expect(createParseFn<User>()).toBe(createParseFn(sample));
  });

  it('keys and literals with two spaces or semicolons in a row are read, written and reported as written', () => {
    type Spaced = {'first  name': Date; 'a;;b': 'x  y;;z'};
    const parse = createParseFn<Spaced>();
    const oracle = createReferenceParse<Spaced>(createRestoreFromJsonFn<Spaced>(), createValidateFn<Spaced>());
    const iso = '2026-03-10T12:00:00.000Z';
    const valid = {'first  name': iso, 'a;;b': 'x  y;;z'};
    const inputs: unknown[] = [
      valid,
      {'first name': iso, 'a;;b': 'x  y;;z'},
      {'first  name': iso, 'a;b': 'x  y;;z'},
      {'first  name': iso, 'a;;b': 'x y;z'},
      {'first  name': 'not-a-date', 'a;;b': 'x  y;;z'},
    ];
    for (const input of inputs) {
      assertParseMatchesOracle(parse, oracle, input);
    }
    expect(parse(valid)).toEqual({'first  name': new Date(iso), 'a;;b': 'x  y;;z'});
    expectValidationError(parse, {'first  name': 'not-a-date', 'a;;b': 'x  y;;z'}, 'date');
    expect(() => parse({'first  name': 'not-a-date', 'a;;b': 'x  y;;z'})).toThrow(/ at \$\.first {2}name, got /);
    expectValidationError(parse, {'first  name': iso, 'a;;b': 'x y;z'}, 'literal');
  });

  it('nested interface with required, optional, Date, bigint, and unknown-key stripping (static)', () => {
    const parse = createParseFn<User>();
    const oracle = createReferenceParse<User>(createRestoreFromJsonFn<User>(), createValidateFn<User>());
    const iso = '2026-03-10T12:00:00.000Z';
    const valid = {
      id: 1,
      name: 'Ada',
      joined: iso,
      balance: '9007199254740993',
      address: {city: 'London', zip: 'SW1A', extraNested: true},
      extraTop: 'dropped',
    };
    const minimal = {
      id: 2,
      name: 'Grace',
      joined: iso,
      balance: '0',
      address: {city: 'NYC'},
    };

    const inputs: unknown[] = [
      valid,
      minimal,
      {...minimal, nickname: 'G'},
      {...minimal, nickname: undefined},
      {...minimal, id: 'wrong'},
      {...minimal, joined: 'not-a-date'},
      {...minimal, joined: 123},
      {...minimal, balance: '12.3'},
      {...minimal, address: {city: 42}},
      {...minimal, address: null},
      null,
      undefined,
      [],
      'str',
    ];
    for (const input of inputs) {
      assertParseMatchesOracle(parse, oracle, input);
    }

    const parsed = parse(valid);
    expect(parsed).toEqual({
      id: 1,
      name: 'Ada',
      joined: new Date(iso),
      balance: 9007199254740993n,
      address: {city: 'London', zip: 'SW1A'},
    });
    expect('extraTop' in parsed).toBe(false);
    expect('extraNested' in parsed.address).toBe(false);
    expect(parsed).not.toBe(valid);
    expect(parsed.address).not.toBe(valid.address);
    expectValidationError(parse, null, 'object');
    expectValidationError(parse, [], 'object');
    expectValidationError(parse, {...minimal, joined: 'not-a-date'}, 'date');
  });

  it('nested interface (reflection)', () => {
    const sample: User = {
      id: 1,
      name: 'Ada',
      joined: new Date('2026-01-01T00:00:00.000Z'),
      balance: 10n,
      address: {city: 'Paris'},
    };
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<User>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    const iso = '2026-04-01T00:00:00.000Z';
    const reflInputs: unknown[] = [
      {id: 3, name: 'Linus', joined: iso, balance: '7', address: {city: 'Helsinki'}, extra: 1},
      {id: 3, name: 'Linus', joined: 'bad', balance: '7', address: {city: 'Helsinki'}},
      {id: 'x', name: 'Linus', joined: iso, balance: '7', address: {city: 'Helsinki'}},
      [],
    ];
    for (const input of reflInputs) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('all-optional and empty objects reject non-plain objects (static and reflection)', () => {
    const parseOpt = createParseFn<OptionalOnly>();
    const oracleOpt = createReferenceParse<OptionalOnly>(
      createRestoreFromJsonFn<OptionalOnly>(),
      createValidateFn<OptionalOnly>()
    );
    const oracleOptBrand = createReferenceParse<OptionalOnly>(
      createRestoreFromJsonFn<OptionalOnly>(undefined, {strategy: 'mutate'}),
      createValidateFn<OptionalOnly>()
    );
    const sampleOpt: OptionalOnly = {};
    const parseOptRefl = createParseFn(sampleOpt);

    const optInputs: unknown[] = [{}, {a: 1}, {a: 1, extra: 'x'}, {a: 'bad'}, [], null];
    for (const input of optInputs) {
      assertParseMatchesOracle(parseOpt, oracleOpt, input);
      assertParseMatchesOracle(parseOptRefl, oracleOpt, input);
    }
    const nonPlainInputs: unknown[] = [new Date(), new Map(), new Set()];
    for (const nonPlain of nonPlainInputs) {
      assertParseMatchesOracle(parseOpt, oracleOptBrand, nonPlain);
      assertParseMatchesOracle(parseOptRefl, oracleOptBrand, nonPlain);
      expectValidationError(parseOpt, nonPlain, 'object');
      expectValidationError(parseOptRefl, nonPlain, 'object');
    }
    expectValidationError(parseOpt, [], 'object');
  });

  it('a missing required any/unknown key parses as undefined, as JSON drops it (static and reflection)', () => {
    const parse = createParseFn<WithAnyUnknown>();
    const oracle = createReferenceParse<WithAnyUnknown>(
      createRestoreFromJsonFn<WithAnyUnknown>(),
      createValidateFn<WithAnyUnknown>()
    );
    const sample: WithAnyUnknown = {payload: 1, raw: 'a'};
    const parseRefl = createParseFn(sample);

    const anyInputs: unknown[] = [
      {payload: null, raw: undefined},
      {payload: 1, raw: 2, note: 'ok', extra: 'drop'},
    ];
    for (const input of anyInputs) {
      assertParseMatchesOracle(parse, oracle, input);
      assertParseMatchesOracle(parseRefl, oracle, input);
    }
    for (const parseFn of [parse, parseRefl]) {
      for (const missing of [{payload: 1}, {raw: 2}, {}]) {
        const result = parseFn(missing);
        expect('payload' in result && 'raw' in result).toBe(true);
        expect(result).toEqual({payload: undefined, raw: undefined, ...missing});
      }
    }
  });

  it('checkUnknowns: true rejects undeclared keys at root and nested objects (static and reflection)', () => {
    const parseStrict = createParseFn<User>(undefined, {checkUnknowns: true});
    const oracleStrict = createReferenceParse<User>(
      createRestoreFromJsonFn<User>(undefined, {strategy: 'mutate'}),
      createValidateFn<User>(undefined, {checkUnknowns: true})
    );
    const sample: User = {
      id: 1,
      name: 'Ada',
      joined: new Date('2026-01-01T00:00:00.000Z'),
      balance: 1n,
      address: {city: 'London'},
    };
    const parseStrictRefl = createParseFn(sample, {checkUnknowns: true});

    const iso = '2026-05-01T00:00:00.000Z';
    const base = {id: 1, name: 'Ada', joined: iso, balance: '5', address: {city: 'London'}};
    for (const input of [
      base,
      {...base, extra: 1},
      {...base, address: {city: 'London', extraNested: 2}},
      {...base, id: 'wrong', extra: 1},
    ]) {
      assertParseMatchesOracle(parseStrict, oracleStrict, input);
      assertParseMatchesOracle(parseStrictRefl, oracleStrict, input);
    }
    expectValidationError(parseStrict, {...base, extra: 1}, 'never');
    expectValidationError(parseStrict, {...base, address: {city: 'London', extraNested: 2}}, 'never');
    expectValidationError(parseStrict, {...base, id: 'wrong', extra: 1}, 'number');
  });

  it('classes: DataOnly method/static skipping and custom class serializers (static and reflection)', () => {
    const iso = '2026-06-01T00:00:00.000Z';
    const parsePlain = createParseFn<Account>();
    const sampleAccount = new Account('Ada', new Date(iso), 100n);
    const parsePlainRefl = createParseFn(sampleAccount);
    const oracleAccount = createReferenceParse<Account>(createRestoreFromJsonFn<Account>(), createValidateFn<Account>());

    const wire = {owner: 'Ada', createdAt: iso, amount: '100', extra: 'drop'};
    assertParseMatchesOracle(parsePlain, oracleAccount, wire);
    assertParseMatchesOracle(parsePlainRefl, oracleAccount, wire);

    registerClassSerializer(Account, {
      deserialize: (data) => new Account(data.owner, data.createdAt, data.amount),
    });
    try {
      const restored = parsePlain(wire);
      expect(restored instanceof Account).toBe(true);
      if (restored instanceof Account) expect(restored.label()).toBe('Ada:100');
      assertParseMatchesOracle(parsePlain, oracleAccount, wire);
      assertParseMatchesOracle(parsePlainRefl, oracleAccount, wire);
      expectValidationError(parsePlain, {owner: 'Ada', createdAt: 'bad-date', amount: '100'}, 'date');
    } finally {
      unregisterClassSerializer(Account);
    }

    const parsePoint = createParseFn<Point>();
    const parsePointRefl = createParseFn(new Point(1, 2));
    const oraclePoint = createReferenceParse<Point>(createRestoreFromJsonFn<Point>(), createValidateFn<Point>());
    registerClassSerializer<Point, string>(Point, {
      serialize: (point) => `${point.x}:${point.y}`,
      deserialize: (raw) => {
        const [x, y] = raw.split(':').map(Number);
        return new Point(x, y);
      },
    });
    try {
      const pt = parsePoint('3:4');
      expect(pt).toBeInstanceOf(Point);
      expect(pt.x).toBe(3);
      expect(pt.y).toBe(4);
      const ptRefl = parsePointRefl('5:6');
      expect(ptRefl).toBeInstanceOf(Point);
      expect(ptRefl.x).toBe(5);
      expect(ptRefl.y).toBe(6);
      for (const input of ['3:4', 'a:b', '1:']) {
        assertParseMatchesOracle(parsePoint, oraclePoint, input);
        assertParseMatchesOracle(parsePointRefl, oraclePoint, input);
      }
      expectValidationError(parsePoint, 'a:b', 'object');
    } finally {
      unregisterClassSerializer(Point);
    }
  });

  it('FormattedObject minProperties/maxProperties, patternProperties, and propertyNames (static and reflection)', () => {
    const parseBounded = createParseFn<BoundedObj>();
    const oracleBounded = createReferenceParse<BoundedObj>(createRestoreFromJsonFn<BoundedObj>(), createValidateFn<BoundedObj>());
    const sampleBounded: BoundedObj = {a: 'ok'};
    const parseBoundedRefl = createParseFn(sampleBounded);

    const boundedInputs: unknown[] = [{a: 'ok'}, {a: 'ok', b: 1}, {a: 'ok', b: 1, c: true}, {a: 123}];
    for (const input of boundedInputs) {
      assertParseMatchesOracle(parseBounded, oracleBounded, input);
      assertParseMatchesOracle(parseBoundedRefl, oracleBounded, input);
    }
    expectValidationError(parseBounded, {a: 'ok', b: 1, c: true});

    const parsePattern = createParseFn<PatternObj>();
    const oraclePattern = createReferenceParse<PatternObj>(createRestoreFromJsonFn<PatternObj>(), createValidateFn<PatternObj>());
    const samplePattern: PatternObj = {id: 'x'};
    const parsePatternRefl = createParseFn(samplePattern);

    const iso = '2026-07-01T00:00:00.000Z';
    const patternInputs: unknown[] = [
      {id: 'x', d_created: iso, n_score: 10, other: 'kept'},
      {id: 'x', d_created: 'bad-date'},
      {id: 'x', d_created: 123},
      {id: 'x', n_score: 'nope'},
      {id: 123, n_score: 1},
    ];
    for (const input of patternInputs) {
      assertParseMatchesOracle(parsePattern, oraclePattern, input);
      assertParseMatchesOracle(parsePatternRefl, oraclePattern, input);
    }
    const parsedPat = parsePattern({id: 'x', d_created: iso, n_score: 10, other: 'kept'}) as Record<string, unknown>;
    expect(parsedPat.d_created).toEqual(new Date(iso));
    expect(parsedPat.other).toBe('kept');

    type NestedPatternObj = TF.FormattedObject<Record<string, unknown>, {patternProperties: {'^o_': Record<string, number>}}>;
    const parseNestedPattern = createParseFn<NestedPatternObj>();
    const oracleNestedPattern = createReferenceParse<NestedPatternObj>(
      createRestoreFromJsonFn<NestedPatternObj>(),
      createValidateFn<NestedPatternObj>()
    );
    const sampleNestedPattern: NestedPatternObj = {o_1: {a: 1}};
    const parseNestedPatternRefl = createParseFn(sampleNestedPattern);
    const unsafeNested = JSON.parse('{"o_1":{"__proto__":1}}');
    assertParseMatchesOracle(parseNestedPattern, oracleNestedPattern, unsafeNested);
    assertParseMatchesOracle(parseNestedPatternRefl, oracleNestedPattern, unsafeNested);
    expect(() => parseNestedPattern(unsafeNested)).toThrow(`${UNSAFE_PROPERTY_NAME_MESSAGE}__proto__`);

    const parseShort = createParseFn<ShortKeyObj>();
    const oracleShort = createReferenceParse<ShortKeyObj>(
      createRestoreFromJsonFn<ShortKeyObj>(),
      createValidateFn<ShortKeyObj>()
    );
    const sampleShort: ShortKeyObj = {ab: 1};
    const parseShortRefl = createParseFn(sampleShort);

    const shortInputs: unknown[] = [{}, {a: 1, abc: 2}, {abcd: 1}, {a: 'bad'}];
    for (const input of shortInputs) {
      assertParseMatchesOracle(parseShort, oracleShort, input);
      assertParseMatchesOracle(parseShortRefl, oracleShort, input);
    }
    expect(() => parseShort({abcd: 1})).toThrow('expected stringFormat at $.abcd, got string');
  });
});
