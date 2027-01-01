// Read by Ajv, a document accepts all the encoder writes; one saying the whole type refuses all the validator refuses.

import {describe, expect, test} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn, createJsonSchemaFn, createValidateFn} from '@mionjs/run-types';
import type {StandardJSONSchemaV1} from '@mionjs/run-types';
import * as TF from '@mionjs/run-types/formats';
import * as RT from '@mionjs/run-types/builders';
import {VALIDATION_SUITE} from '../suites/validation/index.ts';
import {FORMAT_VALIDATION_SUITE} from '../suites/format-validation/index.ts';
import {ajv, expectAcceptsEncoded, expectSameVerdicts, type Doc} from '../util/jsonSchemaAsserts.ts';
import type {AssertableCase} from '../util/validationAsserts.ts';

enum Level {
  Low,
  High = 2,
  Named = 'named',
}

describe('a document says what the validator checks', () => {
  test('enum values', () => {
    const wires = {good: [0, 2, 'named'], bad: [1, 'Low', null]};
    expectSameVerdicts(createJsonSchemaFn<Level>()(), createJsonDecoderFn<Level>(), createValidateFn<Level>(), wires);
    const level: Level = Level.High as Level;
    expect(createJsonSchemaFn(level)()).toEqual(createJsonSchemaFn<Level>()());
  });

  test('a template or a literal joined to a format', () => {
    type ShortId = `id-${string}` & TF.String<{maxLength: 6}>;
    const wires = {good: ['id-1', 'id-'], bad: ['id-12345678', 'zz', 5]};
    expectSameVerdicts(createJsonSchemaFn<ShortId>()(), createJsonDecoderFn<ShortId>(), createValidateFn<ShortId>(), wires);
    const id = 'id-1' as ShortId;
    expect(createJsonSchemaFn(id)()).toEqual(createJsonSchemaFn<ShortId>()());
    type DigitId = `id-${string}` & TF.String<{pattern: {source: '^[a-z]+-[0-9]+$'; flags: ''; mockSamples: ['id-1']}}>;
    const digitWires = {good: ['id-1'], bad: ['ab-1', 'id-a']};
    expectSameVerdicts(createJsonSchemaFn<DigitId>()(), createJsonDecoderFn<DigitId>(), createValidateFn<DigitId>(), digitWires);
    type Fixed = 'abc' & TF.String<{maxLength: 6}>;
    const fixedWires = {good: ['abc'], bad: ['x', 'abcd']};
    expectSameVerdicts(createJsonSchemaFn<Fixed>()(), createJsonDecoderFn<Fixed>(), createValidateFn<Fixed>(), fixedWires);
  });

  test('bare object counts, keys and items', () => {
    type Filled = TF.FormattedObject<object, {minProperties: 1; maxProperties: 2}>;
    const wires = {good: [{a: 1}, [1], [1, 2]], bad: [{}, [], {a: 1, b: 2, c: 3}, [1, 2, 3], 'x', null]};
    expectSameVerdicts(createJsonSchemaFn<Filled>()(), createJsonDecoderFn<Filled>(), createValidateFn<Filled>(), wires);
    const filled = {a: 1} as unknown as Filled;
    expect(createJsonSchemaFn(filled)()).toEqual(createJsonSchemaFn<Filled>()());
  });

  test('key counts on an array and a tuple', () => {
    type List = TF.FormattedObject<string[], {minProperties: 1; maxProperties: 2}>;
    const wires = {good: [['a'], ['a', 'b']], bad: [[], ['a', 'b', 'c'], {0: 'a'}]};
    expectSameVerdicts(createJsonSchemaFn<List>()(), createJsonDecoderFn<List>(), createValidateFn<List>(), wires);
    const list = ['a'] as unknown as List;
    expect(createJsonSchemaFn(list)()).toEqual(createJsonSchemaFn<List>()());
    type Pair = TF.FormattedObject<[string, ...number[]], {minProperties: 2}>;
    const pairWires = {
      good: [
        ['a', 1],
        ['a', 1, 2],
      ],
      bad: [['a'], []],
    };
    expectSameVerdicts(createJsonSchemaFn<Pair>()(), createJsonDecoderFn<Pair>(), createValidateFn<Pair>(), pairWires);
  });

  test('number keys', () => {
    type Scores = {name: string; [id: number]: string | number};
    const wires = {
      good: [{name: 'a'}, {name: 'a', 1: 2, '-1': 'x', '1.5': 3}],
      bad: [{}, {name: 'a', 1: true}, {name: 'a', other: 1}, {name: 'a', '01': 1}],
    };
    expectSameVerdicts(createJsonSchemaFn<Scores>()(), createJsonDecoderFn<Scores>(), createValidateFn<Scores>(), wires);
    const scores: Scores = {name: 'a'};
    expect(createJsonSchemaFn(scores)()).toEqual(createJsonSchemaFn<Scores>()());
  });

  test('template keys', () => {
    type Headers = {[key: `x-${string}`]: string; [key: `n${number}`]: number};
    const wires = {good: [{}, {'x-a': 'b', n1: 2}], bad: [{'x-a': 1}, {n1: 'a'}, {other: 'a'}, {nope: 1}]};
    expectSameVerdicts(createJsonSchemaFn<Headers>()(), createJsonDecoderFn<Headers>(), createValidateFn<Headers>(), wires);
    const headers: Headers = {'x-a': 'b'};
    expect(createJsonSchemaFn(headers)()).toEqual(createJsonSchemaFn<Headers>()());
  });

  test('a string key takes what the narrower keys leave', () => {
    type Mixed = {[key: string]: string | number; [key: number]: number};
    const wires = {good: [{}, {a: 'x', b: 1, 1: 2}], bad: [{1: 'x'}, {a: true}]};
    expectSameVerdicts(createJsonSchemaFn<Mixed>()(), createJsonDecoderFn<Mixed>(), createValidateFn<Mixed>(), wires);
    const mixed: Mixed = {};
    expect(createJsonSchemaFn(mixed)()).toEqual(createJsonSchemaFn<Mixed>()());
  });

  test('closed keys with patterns, declared or not', () => {
    const closed = RT.object({a: TF.string()}, {
      patternProperties: {'^x_': TF.string()},
      closed: ['a'],
      closedPatterns: ['^x_'],
    } as const);
    const wires = {
      good: [{a: '1'}, {a: '1', x_1: 'a'}],
      bad: [
        {a: '1', b: 1},
        {a: '1', x_1: 1},
      ],
    };
    expectSameVerdicts(createJsonSchemaFn(closed)(), createJsonDecoderFn(closed), createValidateFn(closed), wires);
    type Extra = TF.FormattedObject<{a: string}, {closed: ['a', 'b']; closedPatterns: ['^y']}>;
    const extraWires = {good: [{a: '1'}, {a: '1', b: 2, y1: 3}], bad: [{a: '1', c: 1}]};
    // Not decoded: the decoder drops the keys the closed list is about.
    expectSameVerdicts(createJsonSchemaFn<Extra>()(), JSON.parse, createValidateFn<Extra>(), extraWires);
    type Sealed = TF.FormattedObject<Record<string, number>, {closed: []}>;
    const sealedWires = {good: [{}], bad: [{a: 1}]};
    expectSameVerdicts(createJsonSchemaFn<Sealed>()(), createJsonDecoderFn<Sealed>(), createValidateFn<Sealed>(), sealedWires);
  });

  test('stacked contains and propertyNames', () => {
    type Both = TF.FormattedArray<string[], {contains: 'a'}> & TF.FormattedArray<string[], {contains: 'b'}>;
    const wires = {good: [['a', 'b', 'c']], bad: [['a'], ['b'], []]};
    expectSameVerdicts(createJsonSchemaFn<Both>()(), createJsonDecoderFn<Both>(), createValidateFn<Both>(), wires);
    type Named = TF.FormattedObject<Record<string, number>, {propertyNames: TF.String<{minLength: 2}>}> &
      TF.FormattedObject<Record<string, number>, {propertyNames: TF.String<{maxLength: 3}>}>;
    const namedWires = {good: [{}, {ab: 1, abc: 2}], bad: [{a: 1}, {abcd: 1}]};
    expectSameVerdicts(createJsonSchemaFn<Named>()(), createJsonDecoderFn<Named>(), createValidateFn<Named>(), namedWires);
  });

  test('contains over a union written as pairs', () => {
    type Dated = TF.FormattedArray<(Date | string)[], {contains: Date}>;
    expectAcceptsEncoded(createJsonSchemaFn<Dated>(), createJsonEncoderFn<Dated>(), [[new Date(0), 'a'] as unknown as Dated]);
    const dated = [new Date(0)] as unknown as Dated;
    expect(createJsonSchemaFn(dated)()).toEqual(createJsonSchemaFn<Dated>()());
    type Keyed = TF.FormattedObject<{id: string}, {patternProperties: {'^x': Date | string; y$: string}}>;
    const keyed = {id: 'a', xa: new Date(0), xy: 'both', y: 'c'} as unknown as Keyed;
    expectAcceptsEncoded(createJsonSchemaFn<Keyed>(), createJsonEncoderFn<Keyed>(), [keyed]);
  });

  test('schemas that check the same value stay open together', () => {
    type Row = {a: number; b: {c: string; d: string}};
    type HasOne = TF.FormattedArray<Row[], {contains: {a: 1; b: {c: string}}}>;
    const rows = [{a: 1, b: {c: 'x', d: 'y'}}] as unknown as HasOne;
    expectAcceptsEncoded(createJsonSchemaFn<HasOne>(), createJsonEncoderFn<HasOne>(), [rows]);
    const doc = createJsonSchemaFn<HasOne>()({libraryOptions: {encoderStrategy: 'clone'}});
    expect(ajv.compile(doc)([{a: 1, b: {c: 'x', d: 'y'}, z: 1}])).toBe(false);
    expect(createJsonSchemaFn(rows)()).toEqual(createJsonSchemaFn<HasOne>()());
  });

  test('declared names a number key pattern matches', () => {
    type Listed = {7: boolean; length: number; [id: number]: boolean | string};
    const wires = {
      good: [{7: true, length: 1, 8: 'a'}],
      bad: [
        {7: 'a', length: 1},
        {7: true, length: 1, other: 1},
      ],
    };
    expectSameVerdicts(createJsonSchemaFn<Listed>()(), createJsonDecoderFn<Listed>(), createValidateFn<Listed>(), wires);
    const listed: Listed = {7: true, length: 1};
    expect(createJsonSchemaFn(listed)()).toEqual(createJsonSchemaFn<Listed>()());
    const accepts = ajv.compile(createJsonSchemaFn<{[id: number]: boolean}>()());
    for (const id of [0, 21, 1.05, 123456789012345680000, 1e21, 1.5e300, 1e-6, 1.25e-7, -3, Number.MAX_VALUE, Number.MIN_VALUE]) {
      expect(accepts({[id]: true}), String(id)).toBe(true);
    }
    for (const key of ['1e5', '1e+20', '1e-6', '0.0000001', '-0', '1.0', '1e+309'])
      expect(accepts({[key]: true}), key).toBe(false);
  });

  test('a Set of equal objects', () => {
    const encode = createJsonEncoderFn<Set<{a: number}>>();
    expectAcceptsEncoded(createJsonSchemaFn<Set<{a: number}>>(), encode, [new Set([{a: 1}, {a: 1}])]);
    const doc = createJsonSchemaFn<Set<string>>()();
    expect(doc.uniqueItems).toBe(true);
    expect(createJsonSchemaFn(new Set<string>())()).toEqual(doc);
  });

  test('whole numbers and exact lengths', () => {
    type Code = {count: TF.Number<{integer: true}>; key: TF.String<{length: 3}>};
    const wires = {
      good: [{count: 1, key: 'abc'}],
      bad: [
        {count: 1.5, key: 'abc'},
        {count: 1, key: 'ab'},
        {count: 1, key: 'abcd'},
      ],
    };
    expectSameVerdicts(createJsonSchemaFn<Code>()(), createJsonDecoderFn<Code>(), createValidateFn<Code>(), wires);
    const code = {count: 1, key: 'abc'} as unknown as Code;
    expect(createJsonSchemaFn(code)()).toEqual(createJsonSchemaFn<Code>()());
  });

  test('a branded type keeps its base check', () => {
    type UserId = string & {readonly __brand: 'UserId'};
    const wires = {good: ['a'], bad: [1, null]};
    expectSameVerdicts(createJsonSchemaFn<UserId>()(), createJsonDecoderFn<UserId>(), createValidateFn<UserId>(), wires);
    const userId = 'a' as UserId;
    expect(createJsonSchemaFn(userId)()).toEqual(createJsonSchemaFn<UserId>()());
  });

  test('a branded template literal keeps its pattern', () => {
    type OrderId = `order-${string}` & {readonly __brand: 'OrderId'};
    const wires = {good: ['order-1'], bad: ['zz', 1, null]};
    expectSameVerdicts(createJsonSchemaFn<OrderId>()(), createJsonDecoderFn<OrderId>(), createValidateFn<OrderId>(), wires);
    const orderId = 'order-1' as OrderId;
    expect(createJsonSchemaFn(orderId)()).toEqual(createJsonSchemaFn<OrderId>()());
    type Orders = {id: OrderId; list: OrderId[]; counts: Record<OrderId, number>; state: OrderId | 'none'};
    const orders = {id: 'order-1', list: ['order-2'], counts: {'order-3': 1}, state: 'none'};
    const broken = [{id: 'zz'}, {list: [1]}, {counts: {zz: 1}}, {state: 'zz'}].map((part) => ({...orders, ...part}));
    const holders = {good: [orders, {...orders, state: 'order-4'}], bad: broken};
    expectSameVerdicts(createJsonSchemaFn<Orders>()(), createJsonDecoderFn<Orders>(), createValidateFn<Orders>(), holders);
  });

  test('a union arm or member that is never sent', () => {
    type Marked = {when: Date | symbol; tag: symbol; run: () => void; codes: symbol[]; note: string};
    const wires = {good: [{when: '2020-01-01T00:00:00.000Z', note: 'x'}], bad: [{when: 1, note: 'x'}, {note: 'x'}]};
    expectSameVerdicts(createJsonSchemaFn<Marked>()(), createJsonDecoderFn<Marked>(), createValidateFn<Marked>(), wires);
    const encode = createJsonEncoderFn<Marked>();
    const marked: Marked = {when: new Date(0), tag: Symbol('t'), run: () => {}, codes: [], note: 'x'};
    expectAcceptsEncoded<Marked>(createJsonSchemaFn<Marked>(), encode, [marked]);
    expect(createJsonSchemaFn(marked)()).toEqual(createJsonSchemaFn<Marked>()());
  });
});

describe('a document accepts what the encoder writes', () => {
  test('a key whose value may be undefined', () => {
    type Loose = {a: string; b: string | undefined; c: unknown; d: undefined};
    const loose: Loose = {a: 'x', b: undefined, c: undefined, d: undefined};
    const doc = createJsonSchemaFn<Loose>()();
    expect(doc.required).toEqual(['a']);
    expect(createJsonSchemaFn(loose)()).toEqual(doc);
    expectAcceptsEncoded(createJsonSchemaFn<Loose>(), createJsonEncoderFn<Loose>(), [
      loose,
      {a: 'x', b: 'y', c: 1, d: undefined},
    ]);
    type Merged = {a: Date; b: unknown} | {a: string; b: string};
    const encodeMerged = createJsonEncoderFn<Merged>();
    expectAcceptsEncoded(createJsonSchemaFn<Merged>(), encodeMerged, [{a: new Date(0), b: undefined}]);
  });

  test('a union of objects written with the keys of every member', () => {
    type Either = {a: number} | {b: number};
    const both: Either = {a: 1, b: 2};
    expectAcceptsEncoded(createJsonSchemaFn<Either>(), createJsonEncoderFn<Either>(), [both, {a: 1}]);
    const doc = createJsonSchemaFn<Either>()({libraryOptions: {encoderStrategy: 'clone'}});
    expect(ajv.compile(doc)({a: 1, other: 2})).toBe(false);
    expect(createJsonSchemaFn(both as Either)({libraryOptions: {encoderStrategy: 'clone'}})).toEqual(doc);
    type Paired = Date | string | {a: number} | {b: number};
    expectAcceptsEncoded(createJsonSchemaFn<Paired>(), createJsonEncoderFn<Paired>(), [{a: 1, b: 2}, new Date(0), 'x']);
    type Tree = {v: number; next?: Tree | {w: number}};
    const tree: Tree = {v: 1, next: {v: 1, w: 2}};
    expectAcceptsEncoded(createJsonSchemaFn<Tree>(), createJsonEncoderFn<Tree>(), [tree]);
    type Link = {v: number; next?: Link};
    type Chain = {first: Link | {w: number}};
    const chain: Chain = {first: {v: 1, w: 2, next: {v: 1}}};
    expectAcceptsEncoded(createJsonSchemaFn<Chain>(), createJsonEncoderFn<Chain>(), [chain]);
    expect(JSON.stringify(createJsonSchemaFn<Chain>()())).toContain('#/$defs/');
  });

  test('tuple items after a rest item', () => {
    type Tail = [...string[], number, boolean];
    const tails: Tail[] = [
      [1, true],
      ['a', 'b', 1, true],
    ];
    expectAcceptsEncoded(createJsonSchemaFn<Tail>(), createJsonEncoderFn<Tail>(), tails);
    expect(createJsonSchemaFn(tails[0])()).toEqual(createJsonSchemaFn<Tail>()());
    expect(ajv.compile(createJsonSchemaFn<Tail>()())([1])).toBe(false);
  });

  test('a tuple that starts with a literal is no pair', () => {
    type Tagged = [-1, {a: number}] | [0, {b: number}];
    const tagged: Tagged = [-1, {a: 1}];
    expectAcceptsEncoded(createJsonSchemaFn<Tagged>(), createJsonEncoderFn<Tagged>(), [tagged]);
    const doc = createJsonSchemaFn<[-1, {a: number}] | [-1, {b: number}]>()({libraryOptions: {encoderStrategy: 'clone'}});
    expect(ajv.compile(doc)([-1, {a: 1, z: 2}])).toBe(false);
  });

  test('a union with a member that keeps every key', () => {
    type Open = {a: number} | {[key: string]: string};
    expectAcceptsEncoded(createJsonSchemaFn<Open>(), createJsonEncoderFn<Open>(), [{a: 1, z: 'q'} as unknown as Open]);
    type OpenPaired = Date | string | {a: number} | {[key: string]: string};
    const paired = {a: 1, z: 'q'} as unknown as OpenPaired;
    expectAcceptsEncoded(createJsonSchemaFn<OpenPaired>(), createJsonEncoderFn<OpenPaired>(), [paired]);
  });

  test('keys beside a key pattern', () => {
    const tagged = RT.object({a: TF.string()}, {patternProperties: {'^x_': TF.string()}} as const);
    const value = {a: '1', x_1: 'a', b: 1};
    expectAcceptsEncoded(createJsonSchemaFn(tagged), createJsonEncoderFn(tagged), [value]);
  });

  test('a property named like a keyword', () => {
    type Keywords = {default: {a: 1}; jsType: string; const?: Date};
    const keywords: Keywords = {default: {a: 1}, jsType: 'x'};
    const toDoc = createJsonSchemaFn<Keywords>();
    expectAcceptsEncoded(toDoc, createJsonEncoderFn<Keywords>(), [keywords]);
    const doc = toDoc({libraryOptions: {encoderStrategy: 'clone', portable: true}});
    expect(ajv.compile(doc)({default: {a: 1, extra: 1}, jsType: 'x'})).toBe(false);
    expect(ajv.compile(doc)({default: {a: 1}, jsType: 1})).toBe(false);
  });
});

describe('a format name', () => {
  test.each([
    [createJsonSchemaFn<TF.StringDate>()(), 'date'],
    [createJsonSchemaFn<TF.StringDate<{format: 'DD-MM-YYYY'}>>()(), undefined],
    [createJsonSchemaFn<TF.StringTime>()(), 'time'],
    [createJsonSchemaFn<TF.StringTime<{format: 'HH:mm'}>>()(), undefined],
    [createJsonSchemaFn<TF.StringDateTime>()(), 'date-time'],
    [createJsonSchemaFn<TF.StringDateTime<{splitChar: ' '}>>()(), undefined],
    [createJsonSchemaFn<TF.StringUrl>()(), 'uri'],
    [createJsonSchemaFn<TF.StringUrlHttp>()(), 'uri'],
    [createJsonSchemaFn<TF.StringUrlFile>()(), 'uri'],
    [createJsonSchemaFn<TF.Uri>()(), 'uri'],
    [createJsonSchemaFn<TF.UriReference>()(), undefined],
    [createJsonSchemaFn<TF.Iri>()(), undefined],
    [createJsonSchemaFn<TF.UriTemplate>()(), undefined],
    [createJsonSchemaFn<TF.Hostname>()(), 'hostname'],
    [createJsonSchemaFn<TF.IdnHostname>()(), 'idn-hostname'],
    [createJsonSchemaFn<TF.Domain>()(), 'hostname'],
    [createJsonSchemaFn<TF.DomainPunycode>()(), 'hostname'],
    [createJsonSchemaFn<TF.DomainParts>()(), 'hostname'],
    [createJsonSchemaFn<TF.DomainUnicode>()(), undefined],
    [createJsonSchemaFn<TF.Email>()(), 'email'],
    [createJsonSchemaFn<TF.EmailPunycode>()(), 'email'],
    [createJsonSchemaFn<TF.EmailParts>()(), 'email'],
    [createJsonSchemaFn<TF.EmailAddress>()(), 'email'],
    [createJsonSchemaFn<TF.IdnEmail>()(), 'idn-email'],
    [createJsonSchemaFn<TF.RegexString>()(), 'regex'],
    [createJsonSchemaFn<TF.IPv4>()(), 'ipv4'],
    [createJsonSchemaFn<TF.IPv6>()(), 'ipv6'],
    [createJsonSchemaFn<TF.IPv4WithPort>()(), undefined],
  ])('is claimed only when the type means it: %j', (doc, format) => {
    expect(doc.format).toBe(format);
  });
});

/** Compiles every document, and answers how many samples it compared: those the validator takes back from JSON. **/
function checkValidSamples(suiteCase: AssertableCase): number {
  const schema = (suiteCase.standardSchema as () => unknown)() as StandardJSONSchemaV1;
  const doc = schema['~standard'].jsonSchema.input() as Doc;
  const accepts = ajv.compile(doc);
  // A JavaScript-only value needs its encoder, which the suite does not hand out.
  if (JSON.stringify(doc).includes('jsType') || JSON.stringify(doc).includes('bigintFormat')) return 0;
  const validate = (suiteCase.validate as () => (value: unknown) => boolean)();
  let compared = 0;
  for (const sample of suiteCase.getSamples().valid) {
    const text = JSON.stringify(sample);
    if (text === undefined || !validate(JSON.parse(text))) continue;
    expect(accepts(JSON.parse(text)), `${text} against ${JSON.stringify(doc)}`).toBe(true);
    compared++;
  }
  return compared;
}

// Fewer compared samples means the loop below skips cases it used to check.
const LEAST_COMPARED = {VALIDATION_SUITE: 200, FORMAT_VALIDATION_SUITE: 200} as const;

for (const [suiteName, suite] of Object.entries({VALIDATION_SUITE, FORMAT_VALIDATION_SUITE})) {
  describe(`${suiteName}: a document accepts every valid sample`, () => {
    let compared = 0;
    for (const [groupName, group] of Object.entries(suite)) {
      test(groupName, () => {
        for (const [caseName, suiteCase] of Object.entries(group as Record<string, AssertableCase>)) {
          if (typeof suiteCase.standardSchema !== 'function' || typeof suiteCase.validate !== 'function') continue;
          if (suiteCase.factoryThrows) continue;
          try {
            compared += checkValidSamples(suiteCase);
          } catch (error) {
            throw new Error(`${caseName}: ${(error as Error).message}`, {cause: error});
          }
        }
      });
    }
    test('enough samples were compared', () => {
      expect(compared).toBeGreaterThanOrEqual(LEAST_COMPARED[suiteName as keyof typeof LEAST_COMPARED]);
    });
  });
}
