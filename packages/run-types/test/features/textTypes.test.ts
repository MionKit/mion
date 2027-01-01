// Text types: case types, joined templates and branded text, read as the text they are.
import {describe, expect, it} from 'vitest';
import {
  createJsonDecoderFn,
  createJsonEncoderFn,
  createJsonParseFn,
  createJsonSchemaFn,
  createParseFn,
  createValidateFn,
} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
// Type-only bindings erase the named import, so this one registers the format pure fns.
import '@mionjs/run-types/formats';
import type * as TF from '@mionjs/run-types/formats';
import {expectValidationError} from '../suites/parse/oracle.ts';

interface Brand {
  readonly __brand: 'B';
}
type Id = `id-${string}` & {readonly __brand: 'Id'};
type Link = `x-${Id}`;
type Two = `${string}@${string}` & `a${string}`;
type Code = Uppercase<string>;
interface Held {
  code: Code;
  two: Two;
  id?: Partial<Id>;
  slots: [Required<Id>, Lowercase<string>?];
  links: Record<Link, number>;
  byId: Map<Id, Readonly<number & Brand>>;
}
const SEEDS = Array.from({length: 50}, (_, seed) => seed);
const held = (): Held =>
  ({
    code: 'AB',
    two: 'a@b',
    id: 'id-1',
    slots: ['id-2', 'low'],
    links: {'x-id-1': 1},
    byId: new Map([['id-3', 1]]),
  }) as unknown as Held;

describe('case types and joined templates are plain text', () => {
  it('refuses a value that is not a text, and does not check the case (static & reflection)', () => {
    const code: Code = 'AB';
    const two = 'a@b' as Two;
    for (const isText of [createValidateFn<Code>(), createValidateFn(code), createValidateFn<Two>(), createValidateFn(two)]) {
      expect(['AB', 'ab', ''].every((value) => isText(value))).toBe(true);
      expect([5, null, undefined, {}].some((value) => isText(value))).toBe(false);
    }
    for (const parse of [createParseFn<Code>(), createParseFn(code)]) {
      expect(parse('AB')).toBe('AB');
      expectValidationError(parse, 5, 'string');
    }
    expect(() => createJsonParseFn<{code: Code}>()('{"code":5}')).toThrow();
    expect(createJsonSchemaFn<Code>()()).toEqual(createJsonSchemaFn<string>()());
    expect(createJsonSchemaFn<Two>()()).toEqual(createJsonSchemaFn<string>()());
  });

  it('refuses it in a property, an array and a union (static & reflection)', () => {
    type Row<T> = {at: T; list: T[]; either: T | Date};
    const cased = {at: 'AB', list: ['AB'], either: 'AB'} as Row<Code>;
    const twoCases = cased as Row<Uppercase<string> & Lowercase<string>>;
    const twoTemplates = {at: 'a@b', list: ['a@b'], either: 'a@b'} as Row<Two>;
    const caseAndTemplate = cased as Row<Uppercase<string> & `A${string}`>;
    const casedInside = {at: 'x-A', list: ['x-A'], either: 'x-A'} as Row<`x-${Uppercase<string>}`>;
    const casedTemplate = cased as Row<Uppercase<`a${string}`>>;
    const rows: [(value: unknown) => boolean, unknown][] = [
      [createValidateFn<Row<Code>>(), cased],
      [createValidateFn(cased), cased],
      [createValidateFn<Row<Uppercase<string> & Lowercase<string>>>(), twoCases],
      [createValidateFn(twoCases), twoCases],
      [createValidateFn<Row<Two>>(), twoTemplates],
      [createValidateFn(twoTemplates), twoTemplates],
      [createValidateFn<Row<Uppercase<string> & `A${string}`>>(), caseAndTemplate],
      [createValidateFn(caseAndTemplate), caseAndTemplate],
      [createValidateFn<Row<`x-${Uppercase<string>}`>>(), casedInside],
      [createValidateFn(casedInside), casedInside],
      [createValidateFn<Row<Uppercase<`a${string}`>>>(), casedTemplate],
      [createValidateFn(casedTemplate), casedTemplate],
    ];
    for (const [isRow, good] of rows) {
      expect(isRow(good)).toBe(true);
      for (const bad of [5, null, {}]) {
        expect(isRow({...(good as object), at: bad})).toBe(false);
        expect(isRow({...(good as object), list: [bad]})).toBe(false);
        expect(isRow({...(good as object), either: bad})).toBe(false);
      }
    }
  });
});

describe('a branded placeholder keeps its own pattern', () => {
  it('in parse, the JSON schema and a record key (static & reflection)', () => {
    const link = 'x-id-1' as Link;
    for (const parse of [createParseFn<Link>(), createParseFn(link)]) expectValidationError(parse, 'x-zz', 'templateLiteral');
    expect(createJsonSchemaFn<Link>()()).toEqual(createJsonSchemaFn<`x-id-${string}`>()());
    const isRecord = createValidateFn<Record<Link, number>>();
    expect([isRecord({'x-id-1': 1}), isRecord({'x-zz': 1}), isRecord({'x-id-1': 'no'})]).toEqual([true, false, false]);
  });

  it('beside a brand of its own, and under a case type (static & reflection)', () => {
    const branded = 'x-id-1' as Link & Brand;
    for (const isBranded of [createValidateFn<Link & Brand>(), createValidateFn(branded)]) {
      expect([isBranded('x-id-1'), isBranded('x-zz')]).toEqual([true, false]);
    }
    const upper = 'ID-1' as Uppercase<Id>;
    for (const isUpper of [createValidateFn<Uppercase<Id>>(), createValidateFn(upper)]) {
      expect([isUpper('ID-1'), isUpper('zz')]).toEqual([true, false]);
    }
  });

  it('as a record key, beside a brand and a key format', () => {
    const anyKey = createValidateFn<Record<Code & Brand, number>>();
    expect([anyKey({zz: 1}), anyKey({AB: 'no'})]).toEqual([true, false]);
    const short = createValidateFn<Record<Link & TF.String<{maxLength: 7}>, number>>();
    expect([short({'x-id-1': 1}), short({'x-zz': 1}), short({'x-id-long': 1})]).toEqual([true, false, false]);
    const shortCode = createValidateFn<Record<Code & TF.String<{maxLength: 2}>, number>>();
    expect([shortCode({ab: 1}), shortCode({abc: 1})]).toEqual([true, false]);
    const open = createValidateFn<Record<`x-${'red' & Brand}` & TF.String<{maxLength: 5}>, number>>();
    expect([open({'x-red': 1}), open({zz: 1}), open({'x-blue': 1})]).toEqual([true, false, false]);
  });

  it('a record key with only a branded literal inside stays a pattern', () => {
    const isCounts = createValidateFn<Record<`x-${'red' & Brand}`, number>>();
    expect([isCounts({'x-red': 1}), isCounts({zzz: 1})]).toEqual([true, false]);
  });

  it('for a number, a literal and a boolean', () => {
    const isNumber = createValidateFn<`x-${number & Brand}`>();
    expect([isNumber('x-5'), isNumber('x-zz')]).toEqual([true, false]);
    const isLiteral = createValidateFn<`x-${('red' & Brand) | ('blue' & Brand)}`>();
    expect([isLiteral('x-red'), isLiteral('x-blue'), isLiteral('x-zz')]).toEqual([true, true, false]);
    const isBoolean = createValidateFn<`x-${boolean & Brand}`>();
    expect([isBoolean('x-true'), isBoolean('x-zz')]).toEqual([true, false]);
  });
});

describe('Partial, Required and Readonly give a branded primitive back', () => {
  it('for text, a number and a format (static & reflection)', () => {
    const id = 'id-1' as Partial<Id>;
    for (const isId of [createValidateFn<Partial<Id>>(), createValidateFn(id)]) {
      expect([isId('id-1'), isId('zz'), isId({})]).toEqual([true, false, false]);
    }
    const isCount = createValidateFn<Readonly<number & Brand>>();
    expect([isCount(5), isCount('5'), isCount({})]).toEqual([true, false, false]);
    const isEmail = createValidateFn<Partial<TF.Email>>();
    expect([isEmail('ann@acme.com'), isEmail('ann'), isEmail({})]).toEqual([true, false, false]);
  });
});

describe('inside other types', () => {
  it('a property, a tuple slot, a record key and a Map key are checked, and mocks validate', () => {
    const isHeld = createValidateFn<Held>();
    expect(isHeld(held())).toBe(true);
    expect(isHeld({...held(), code: 5})).toBe(false);
    expect(isHeld({...held(), two: null})).toBe(false);
    expect(isHeld({...held(), id: 'zz'})).toBe(false);
    expect(isHeld({...held(), slots: ['zz']})).toBe(false);
    expect(isHeld({...held(), links: {'x-id-1': 'no'}})).toBe(false);
    expect(isHeld({...held(), byId: new Map([['zz', 1]])})).toBe(false);
    const mockHeld = createMockDataFn<Held>();
    for (const seed of SEEDS) expect(isHeld(mockHeld({mock: {seed}}))).toBe(true);
  });

  it('a Map keyed by a case type', () => {
    const isCounts = createValidateFn<Map<Code, number>>();
    expect(isCounts(new Map([['AB', 1]]))).toBe(true);
    expect(isCounts(new Map([[5, 1]]))).toBe(false);
    expect(isCounts(createMockDataFn<Map<Code, number>>()({mock: {seed: 1}}))).toBe(true);
  });
});

describe('the JSON of these types is the JSON of their text', () => {
  const at = new Date(0);
  const iso = '1970-01-01T00:00:00.000Z';

  it('takes the place of a text in a union', () => {
    const forms = [
      [createJsonEncoderFn<Code | Date>(), createJsonDecoderFn<Code | Date>()],
      [
        createJsonEncoderFn<Code | Date>(undefined, {strategy: 'mutate'}),
        createJsonDecoderFn<Code | Date>(undefined, {strategy: 'mutate'}),
      ],
      [
        createJsonEncoderFn<Code | Date>(undefined, {strategy: 'compact'}),
        createJsonDecoderFn<Code | Date>(undefined, {strategy: 'compact'}),
      ],
      [createJsonEncoderFn<Two | Date>(), createJsonDecoderFn<Two | Date>()],
    ] as const;
    for (const [encode, decode] of forms) {
      expect(encode('AB' as Code & Two)).toBe('[0,"AB"]');
      expect(encode(at)).toBe(`[1,"${iso}"]`);
      expect([decode('[0,"AB"]'), decode(`[1,"${iso}"]`)]).toEqual(['AB', at]);
    }
    expect(createJsonEncoderFn<Partial<Id> | Date>()(at)).toBe(`[1,"${iso}"]`);
    expect(createJsonDecoderFn<Partial<Id> | Date>()(`[1,"${iso}"]`)).toEqual(at);
    expect(() => createJsonParseFn<Code | Date>()('[0,5]')).toThrow();
    expect(createJsonEncoderFn<Code | number>()('AB')).toBe('"AB"');
  });

  it('needs no member index beside an object', () => {
    const encode = createJsonEncoderFn<Code | {at: Date}>();
    expect([encode('AB'), encode({at})]).toEqual(['"AB"', `{"at":"${iso}"}`]);
    const decode = createJsonDecoderFn<Code | {at: Date}>();
    expect([decode('"AB"'), decode(`{"at":"${iso}"}`)]).toEqual(['AB', {at}]);
  });

  it('takes a slot in a compact object', () => {
    type Stamped = {c: Code; d: Date};
    type Maybe = {c?: Code; d: Date};
    expect(createJsonEncoderFn<Stamped>()({c: 'AB', d: at})).toBe(`{"c":"AB","d":"${iso}"}`);
    expect(createJsonEncoderFn<Stamped>(undefined, {strategy: 'compact'})({c: 'AB', d: at})).toBe(`["AB","${iso}"]`);
    expect(createJsonDecoderFn<Stamped>(undefined, {strategy: 'compact'})(`["AB","${iso}"]`)).toEqual({c: 'AB', d: at});
    expect(createJsonEncoderFn<Maybe>(undefined, {strategy: 'compact'})({d: at})).toBe(`[0,"${iso}"]`);
    expect(createJsonDecoderFn<Maybe>(undefined, {strategy: 'compact'})(`[0,"${iso}"]`)).toEqual({d: at});
    expect(() => createJsonParseFn<Stamped>(undefined, {strategy: 'compact'})(`[5,"${iso}"]`)).toThrow();
  });
});
