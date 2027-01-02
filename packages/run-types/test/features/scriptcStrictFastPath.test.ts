import {describe, expect, it} from 'vitest';
import {
  createJsonDecoderFn,
  createJsonEncoderFn,
  createJsonParseFn,
  createRemoveUnknownKeysFn,
  createPrepareForJsonFn,
  createValidateFn,
  createGetValidationErrorsFn,
  getRunTypeId,
  isParseValidationError,
  PARSE_VALIDATION_ERROR_PREFIX,
  type JsonEncoderFn,
} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
import {shapeSample, wrongShapeCases, type Shape} from '../suites/parse/wrongShapeCases.ts';
import {rewriteFn} from '../util/rewriteFn.ts';

interface Address {
  street: string;
  city: string;
  zip: string;
}

interface LineItem {
  sku: string;
  qty: number;
  price: number;
}

interface Order {
  id: number;
  customer: {id: string; name: string; active: boolean};
  items: LineItem[];
  shipping: Address;
  tags: [string, number];
  status: 'pending' | 'paid' | 'shipped';
  note?: string;
  createdAt: Date;
  totalCents: bigint;
  labels: Set<string>;
  counts: Map<string, number>;
}

const sampleOrder: Order = {
  id: 42,
  customer: {id: 'c-1', name: 'Ada', active: true},
  items: [
    {sku: 'A1', qty: 2, price: 9.5},
    {sku: 'B2', qty: 1, price: 4.25},
  ],
  shipping: {street: '1 Main', city: 'Paris', zip: '75001'},
  tags: ['vip', 7],
  status: 'paid',
  note: 'leave at door',
  createdAt: new Date('2026-05-01T12:00:00.000Z'),
  totalCents: 2325n,
  labels: new Set(['priority', 'gift']),
  counts: new Map([
    ['A1', 2],
    ['B2', 1],
  ]),
};

interface PlainUser {
  id: number;
  name: string;
  nested: {role: 'admin' | 'member'; level: number};
}

const samplePlainUser: PlainUser = {
  id: 7,
  name: 'Grace',
  nested: {role: 'admin', level: 3},
};

interface Member {
  handle: TF.Lowercase;
  score: number;
}

interface Team {
  lead: Member;
  members: Member[];
  byHandle: Map<string, Member>;
}

interface Roster {
  lead: Member;
  members: Member[];
}

const sampleRoster: Roster = {lead: {handle: 'ada', score: 9}, members: [{handle: 'grace', score: 7}]};

const sampleTeam: Team = {
  lead: {handle: 'ada', score: 9},
  members: [
    {handle: 'grace', score: 7},
    {handle: 'linus', score: 5},
  ],
  byHandle: new Map([['ada', {handle: 'ada', score: 9}]]),
};

describe('scriptc strict typed fast path', () => {
  it('generic JsonEncoderFn<T> infers T on both static <T>() and reflection (val) forms', () => {
    const encStatic: JsonEncoderFn<PlainUser> = createJsonEncoderFn<PlainUser>();
    const encReflect: JsonEncoderFn<PlainUser> = createJsonEncoderFn(samplePlainUser);
    expect(getRunTypeId<PlainUser>()).toBe(getRunTypeId(samplePlainUser));
    expect(encStatic(samplePlainUser)).toBe(encReflect(samplePlainUser));
  });

  // oxfmt-ignore
  it('static <T>() JSON encode/decode round-trips nested objects, arrays, tuples, Date, bigint, Map, Set', () => { // scriptc-allow SC6107
    const encode = createJsonEncoderFn<Order>();
    const decode = createJsonDecoderFn<Order>();
    const json = encode(sampleOrder);
    expect(typeof json).toBe('string');
    const decoded = decode(json!);
    expect(decoded.id).toBe(42);
    expect(decoded.customer).toStrictEqual({id: 'c-1', name: 'Ada', active: true});
    expect(decoded.items).toStrictEqual(sampleOrder.items);
    expect(decoded.shipping).toStrictEqual(sampleOrder.shipping);
    expect(decoded.tags).toStrictEqual(['vip', 7]);
    expect(decoded.status).toBe('paid');
    expect(decoded.note).toBe('leave at door');
    expect(decoded.createdAt instanceof Date).toBe(true);
    expect(decoded.createdAt.getTime()).toBe(sampleOrder.createdAt.getTime());
    expect(decoded.totalCents).toBe(2325n);
    expect(decoded.labels instanceof Set).toBe(true);
    expect(decoded.labels.size).toBe(2);
    expect(decoded.labels.has('priority')).toBe(true);
    expect(decoded.labels.has('gift')).toBe(true);
    expect(decoded.counts instanceof Map).toBe(true);
    expect(decoded.counts.size).toBe(2);
    expect(decoded.counts.get('A1')).toBe(2);
    expect(decoded.counts.get('B2')).toBe(1);
  });

  it('reflection (val) JSON encode/decode matches static <T>()', () => {
    const encode = createJsonEncoderFn(sampleOrder);
    const decode = createJsonDecoderFn(sampleOrder);
    const json = encode(sampleOrder);
    expect(typeof json).toBe('string');
    const decoded = decode(json!);
    expect(decoded.id).toBe(42);
    expect(decoded.createdAt.getTime()).toBe(sampleOrder.createdAt.getTime());
    expect(decoded.totalCents).toBe(2325n);
  });

  it('createJsonParseFn<T>() and createJsonParseFn(val) validate and decode valid JSON and reject wrong shapes', () => {
    const parseStatic = createJsonParseFn<Order>();
    const parseReflect = createJsonParseFn(sampleOrder);
    const encode = createJsonEncoderFn<Order>();
    const json = encode(sampleOrder)!;

    const a = parseStatic(json);
    const b = parseReflect(json);
    expect(a.id).toBe(42);
    expect(b.id).toBe(42);
    expect(a.totalCents).toBe(2325n);
    expect(b.createdAt.getTime()).toBe(sampleOrder.createdAt.getTime());

    // Wrong-shape payloads exercise the TypeError catch fallback in scriptc and must throw on both Node and scriptc.
    expect(() => parseStatic('{"id":"not-a-number"}')).toThrow();
    expect(() => parseReflect('{"id":"not-a-number"}')).toThrow();
    expect(() => parseStatic('null')).toThrow();
    expect(() => parseStatic('[1,2,3]')).toThrow();
  });

  it('createJsonParseFn with checkUnknowns: true rejects top-level and nested undeclared keys', () => {
    const parseStrictStatic = createJsonParseFn<PlainUser>(undefined, {checkUnknowns: true});
    const parseStrictReflect = createJsonParseFn(samplePlainUser, {checkUnknowns: true});

    const validJson = '{"id":7,"name":"Grace","nested":{"role":"admin","level":3}}';
    expect(parseStrictStatic(validJson)).toStrictEqual(samplePlainUser);
    expect(parseStrictReflect(validJson)).toStrictEqual(samplePlainUser);

    const extraTop = '{"id":7,"name":"Grace","nested":{"role":"admin","level":3},"extra":1}';
    expect(() => parseStrictStatic(extraTop)).toThrow();
    expect(() => parseStrictReflect(extraTop)).toThrow();

    const extraNested = '{"id":7,"name":"Grace","nested":{"role":"admin","level":3,"sneaky":true}}';
    expect(() => parseStrictStatic(extraNested)).toThrow();
    expect(() => parseStrictReflect(extraNested)).toThrow();
  });

  it('createJsonDecoderFn handles wrong-shape payloads via catch fallback', () => {
    const decode = createJsonDecoderFn<PlainUser>();
    const decoded = decode('{"id":7,"name":"Grace","nested":{"role":"admin","level":3,"drop":1},"topDrop":2}');
    expect(decoded).toStrictEqual(samplePlainUser);
    expect(JSON.stringify(decoded)).toBe('{"id":7,"name":"Grace","nested":{"role":"admin","level":3}}');
  });

  it('createValidateFn({typedInput: true}) and createRemoveUnknownKeysFn work on typed values', () => {
    const validateStatic = createValidateFn<PlainUser>(undefined, {typedInput: true});
    const validateReflect = createValidateFn(samplePlainUser, {typedInput: true});
    expect(validateStatic(samplePlainUser)).toBe(true);
    expect(validateReflect(samplePlainUser)).toBe(true);

    const cleanStatic = createRemoveUnknownKeysFn<PlainUser>();
    const cleanReflect = createRemoveUnknownKeysFn(samplePlainUser);
    expect(cleanStatic(samplePlainUser)).toStrictEqual(samplePlainUser);
    expect(cleanReflect(samplePlainUser)).toStrictEqual(samplePlainUser);
  });

  it('typed-wire decode and parse handle undefined slots, non-scalar unions, bigint literals, and URL', () => {
    interface WithUndefined {
      label: string;
      u: undefined;
    }
    const sampleUndef: WithUndefined = {label: 'ok', u: undefined};
    const decUndefStatic = createJsonDecoderFn<WithUndefined>();
    const decUndefReflect = createJsonDecoderFn(sampleUndef);
    expect(decUndefStatic('{"label":"ok","u":null}')).toStrictEqual(sampleUndef);
    expect(decUndefReflect('{"label":"ok","u":null}')).toStrictEqual(sampleUndef);

    type DateOrString = Date | string;
    const sampleDateUnion = new Date('2026-03-03T00:00:00.000Z') as DateOrString;
    const encUnion = createJsonEncoderFn<DateOrString>();
    const parseUnionStatic = createJsonParseFn<DateOrString>();
    const parseUnionReflect = createJsonParseFn(sampleDateUnion);
    const unionWire = encUnion(sampleDateUnion)!;
    const parsedUnionA = parseUnionStatic(unionWire);
    const parsedUnionB = parseUnionReflect(unionWire);
    expect(parsedUnionA instanceof Date).toBe(true);
    expect((parsedUnionA as Date).getTime()).toBe((sampleDateUnion as Date).getTime());
    expect(parsedUnionB instanceof Date).toBe(true);

    interface WithBigIntLitAndUrl {
      version: 42n;
      homepage: URL;
    }
    const sampleExtras: WithBigIntLitAndUrl = {version: 42n, homepage: new URL('https://mion.io/docs')};
    const encExtras = createJsonEncoderFn<WithBigIntLitAndUrl>();
    const parseExtrasStatic = createJsonParseFn<WithBigIntLitAndUrl>();
    const parseExtrasReflect = createJsonParseFn(sampleExtras);
    const extrasWire = encExtras(sampleExtras)!;
    const parsedExtrasA = parseExtrasStatic(extrasWire);
    const parsedExtrasB = parseExtrasReflect(extrasWire);
    expect(parsedExtrasA.version).toBe(42n);
    expect(parsedExtrasA.homepage.href).toBe('https://mion.io/docs');
    expect(parsedExtrasB.version).toBe(42n);
    expect(parsedExtrasB.homepage.href).toBe('https://mion.io/docs');
    expect(() => parseExtrasStatic('{"version":"99","homepage":"https://mion.io/docs"}')).toThrow();
  });
  it('a void root and a no-data union property encode on static <T>() and reflection (val) forms', () => {
    const encVoid = createJsonEncoderFn<void>();
    expect(encVoid(undefined)).toBe('[null]');

    type Buffered = {x: ArrayBufferLike; y: number};
    const buffered: Buffered = {x: new ArrayBuffer(2), y: 5};
    const encBufferedStatic = createJsonEncoderFn<Buffered>();
    const encBufferedReflect = createJsonEncoderFn(buffered);
    expect(encBufferedStatic(buffered)).toBe('{"y":5}');
    expect(encBufferedReflect(buffered)).toBe('{"y":5}');
  });

  it('a decoder with a non-data tuple slot always throws, on static <T>() and reflection (val) forms', () => {
    type Pair = [DataView, boolean];
    const pair: Pair = [new DataView(new ArrayBuffer(1)), true];
    // @mion-downgrade-error json-restore-non-data-root
    expect(() => createJsonDecoderFn<Pair>()).toThrow('json-restore-non-data-root');
    // @mion-downgrade-error json-restore-non-data-root
    expect(() => createJsonDecoderFn(pair)).toThrow('json-restore-non-data-root');
  });

  it('typed-input validators run format pure fns (UUID, date string) on both static <T>() and reflection (val) forms', () => {
    interface Ticket {
      id: TF.UUIDv4;
      day: TF.StringDate<{format: 'YYYY-MM-DD'}>;
    }
    const sampleTicket: Ticket = {id: '3b241101-e2bb-4255-8caf-4136c566a962', day: '2026-02-28'};
    const validateStatic = createValidateFn<Ticket>(undefined, {typedInput: true});
    const validateReflect = createValidateFn(sampleTicket, {typedInput: true});
    expect(validateStatic(sampleTicket)).toBe(true);
    expect(validateReflect(sampleTicket)).toBe(true);
    const badId = {...sampleTicket, id: '3b241101-e2bb-1255-8caf-4136c566a962'};
    const badDay = {...sampleTicket, day: '2026-02-30'};
    for (const bad of [badId, badDay]) {
      expect(validateStatic(bad)).toBe(false);
      expect(validateReflect(bad)).toBe(false);
    }
  });

  // oxfmt-ignore
  it('code typed with format brands, collection formats and user metadata encodes, decodes, parses and validates on static <T>() and reflection (val) forms', () => { // scriptc-allow SC6107
    interface Account {
      email: TF.Email;
      backups: TF.Email[];
      tags: TF.FormattedArray<TF.Lowercase[], {maxItems: 3}>;
      roles: TF.FormattedSet<Set<string>, {minItems: 1}>;
      limits: TF.FormattedMap<Map<string, number>, {maxItems: 2}>;
      weight: number & {unit?: ['kg']};
      joined: TF.Date<{min: '2020-01-01T00:00:00Z'}>;
    }
    const account: Account = {
      email: 'ada@example.com',
      backups: ['grace@example.com'],
      tags: ['admin'],
      roles: new Set(['owner']),
      limits: new Map([['api', 10]]),
      weight: 60,
      joined: new Date('2026-05-01T12:00:00.000Z'),
    };
    const forms = [
      [createValidateFn<Account>(undefined, {typedInput: true}), createJsonEncoderFn<Account>(), createJsonDecoderFn<Account>(), createJsonParseFn<Account>()],
      [createValidateFn(account, {typedInput: true}), createJsonEncoderFn(account), createJsonDecoderFn(account), createJsonParseFn(account)],
    ] as const;
    expect(getRunTypeId<Account>()).toBe(getRunTypeId(account));
    for (const [validate, encode, decode, parse] of forms) {
      expect(validate(account)).toBe(true);
      expect(validate({...account, email: 'not-an-email'})).toBe(false);
      expect(validate({...account, tags: ['a', 'b', 'c', 'd']})).toBe(false);
      expect(validate({...account, roles: new Set()})).toBe(false);
      expect(validate({...account, joined: new Date('2019-01-01T00:00:00.000Z')})).toBe(false);
      const json = encode(account)!;
      const decoded = decode(json);
      expect(decoded.email).toBe(account.email);
      expect([...decoded.roles]).toEqual(['owner']);
      expect(decoded.limits.get('api')).toBe(10);
      expect(decoded.joined.getTime()).toBe(account.joined.getTime());
      expect(parse(json).weight).toBe(60);
      expect(() => parse(json.replace('ada@example.com', 'not-an-email'))).toThrow(PARSE_VALIDATION_ERROR_PREFIX);
    }
  });

  it('createValidateFn({typedInput: true, checkUnknowns: true}) accepts declared keys and rejects extra ones', () => {
    const validateStatic = createValidateFn<PlainUser>(undefined, {typedInput: true, checkUnknowns: true});
    const validateReflect = createValidateFn(samplePlainUser, {typedInput: true, checkUnknowns: true});
    expect(validateStatic(samplePlainUser)).toBe(true);
    expect(validateReflect(samplePlainUser)).toBe(true);
    const extra = JSON.parse('{"id":7,"name":"Grace","nested":{"role":"admin","level":3},"extra":1}') as PlainUser;
    expect(validateStatic(extra)).toBe(false);
    expect(validateReflect(extra)).toBe(false);
  });

  // Map stays out of remove-unknown-keys and the decoders here: both still take their loose any-typed path for it.
  it('nested object, array and Map of objects run typed through validate, prepareForJson, the encoder, removeUnknownKeys and format on static <T>() and reflection (val) forms', () => {
    const validateStatic = createValidateFn<Team>(undefined, {typedInput: true});
    const validateReflect = createValidateFn(sampleTeam, {typedInput: true});
    expect(validateStatic(sampleTeam)).toBe(true);
    expect(validateReflect(sampleTeam)).toBe(true);

    const wireStatic = createPrepareForJsonFn<Team>();
    const wireReflect = createPrepareForJsonFn(sampleTeam);
    expect(JSON.stringify(wireStatic(sampleTeam))).toBe(JSON.stringify(wireReflect(sampleTeam)));

    const encodeStatic = createJsonEncoderFn<Team>();
    const encodeReflect = createJsonEncoderFn(sampleTeam);
    expect(encodeStatic(sampleTeam)).toBe(encodeReflect(sampleTeam));

    const cleanStatic = createRemoveUnknownKeysFn<Roster>();
    const cleanReflect = createRemoveUnknownKeysFn(sampleRoster);
    expect(cleanStatic(sampleRoster)).toStrictEqual(sampleRoster);
    expect(cleanReflect(sampleRoster)).toStrictEqual(sampleRoster);

    const formatStatic: (value: Roster) => Roster = rewriteFn<Roster>(); // scriptc-allow SC6107
    const formatReflect: (value: Roster) => Roster = rewriteFn(sampleRoster); // scriptc-allow SC6107
    const lowered = {lead: {handle: 'ada', score: 9}, members: [{handle: 'grace', score: 7}]};
    expect(formatStatic({lead: {handle: 'ADA', score: 9}, members: [{handle: 'Grace', score: 7}]})).toStrictEqual(lowered);
    expect(formatReflect({lead: {handle: 'Ada', score: 9}, members: [{handle: 'GRACE', score: 7}]})).toStrictEqual(lowered);
  });

  it('wrong-shape JSON throws the parse error with the same expected, path and got as Node on static <T>() and reflection (val) forms', () => {
    const parseStatic = createJsonParseFn<Shape>();
    const parseReflect = createJsonParseFn(shapeSample);
    const decodeStatic = createJsonDecoderFn<Shape>();
    for (const testCase of wrongShapeCases) {
      for (const run of [parseStatic, parseReflect, decodeStatic]) {
        let err: unknown = undefined;
        try {
          run(testCase.json);
        } catch (e) {
          err = e;
        }
        // A Node decoder checks only what it converts; native checks the whole wire, so it always throws.
        if (err === undefined && run === decodeStatic && !testCase.nodeDecoderThrows) continue;
        expect(isParseValidationError(err)).toBe(true);
        expect((err as Error).message).toBe(
          `${PARSE_VALIDATION_ERROR_PREFIX}: expected ${testCase.expected} at ${testCase.path}, got ${testCase.got}`
        );
      }
    }
  });

  // One case per shape that used to run untyped under scriptc: encode, decode, parse and removeUnknownKeys.
  // No optional or rest tuple: scriptc 0.6.1 cannot hold one in user code (SC2001).
  it('a discriminated union of objects and a string encodes, decodes and parses typed on static <T>() and reflection (val) forms', () => {
    type Figure = string | {kind: 'circle'; r: number} | {kind: 'square'; side: number; at?: Date};
    const values: Figure[] = [
      'none',
      {kind: 'circle', r: 2},
      {kind: 'square', side: 3, at: new Date('2026-01-02T00:00:00.000Z')},
    ];
    const sample = values[1]!;
    for (const value of values) {
      const json = createJsonEncoderFn<Figure>()(value)!;
      expect(createJsonEncoderFn(sample)(value)).toBe(json);
      expect(createJsonDecoderFn<Figure>()(json)).toStrictEqual(value);
      expect(createJsonDecoderFn(sample)(json)).toStrictEqual(value);
      expect(createJsonParseFn<Figure>()(json)).toStrictEqual(value);
      expect(createJsonParseFn(sample)(json)).toStrictEqual(value);
    }
  });

  it('a wrong member of a tagged object beside a string is named by its wire path on static <T>() and reflection (val) forms', () => {
    interface Drawing {
      figure: string | {kind: 'circle'; r: number; at: Date} | {kind: 'square'; side: number; at: Date};
    }
    const at = '2026-01-01T00:00:00.000Z';
    const sample: Drawing = {figure: {kind: 'circle', r: 1, at: new Date(at)}};
    const parseStatic = createJsonParseFn<Drawing>();
    const parseReflect = createJsonParseFn(sample);
    // A Date that is a string, but no date: native reports any other mismatch before the generated code runs.
    const wrongWires = ['{"figure":{"kind":"circle","r":1,"at":"never"}}', '{"figure":{"kind":"square","side":1,"at":"never"}}'];
    for (const run of [parseStatic, parseReflect]) {
      expect(run(`{"figure":{"kind":"circle","r":1,"at":"${at}"}}`)).toStrictEqual(sample);
      for (const wrong of wrongWires) {
        let err: unknown = undefined;
        try {
          run(wrong);
        } catch (e) {
          err = e;
        }
        expect((err as Error).message).toBe(`${PARSE_VALIDATION_ERROR_PREFIX}: expected date at $.figure.at, got string`);
      }
    }
  });

  // A compact union of objects sends one merged wire, so its walk stays untyped: only a scalar union here.
  it('compact encode, decode and parse round-trip typed on static <T>() and reflection (val) forms', () => {
    interface Item {
      sku: string;
      qty?: number;
      at: Date;
    }
    interface Cart {
      id: bigint;
      owner: {name: string; tag?: string};
      items: Item[];
      byKey: Map<string, Item>;
      nested: Map<string, Map<string, Item>>;
      seen: Set<Item>;
      code: bigint | string;
    }
    const item: Item = {sku: 'A1', at: new Date('2026-01-02T00:00:00.000Z')};
    const value: Cart = {
      id: 9n,
      owner: {name: 'Ada'},
      items: [item, {sku: 'B2', qty: 3, at: new Date('2026-02-03T00:00:00.000Z')}],
      byKey: new Map([['A1', item]]),
      nested: new Map([['x', new Map([['A1', item]])]]),
      seen: new Set([item]),
      code: 4n,
    };
    const json = createJsonEncoderFn<Cart>(undefined, {strategy: 'compact'})(value)!;
    expect(createJsonEncoderFn(value, {strategy: 'compact'})(value)).toBe(json);
    expect(Array.isArray(JSON.parse(json))).toBe(true);
    expect(createJsonDecoderFn<Cart>(undefined, {strategy: 'compact'})(json)).toStrictEqual(value);
    expect(createJsonDecoderFn(value, {strategy: 'compact'})(json)).toStrictEqual(value);
    expect(createJsonParseFn<Cart>(undefined, {strategy: 'compact'})(json)).toStrictEqual(value);
    expect(createJsonParseFn(value, {strategy: 'compact'})(json)).toStrictEqual(value);
  });

  // A compact optional Date slot reads `string | 0`, which scriptc only builds a Date from once cast to string.
  it('a compact object with an optional Date parses typed on static <T>() and reflection (val) forms', () => {
    interface Visit {
      at?: Date;
    }
    const values: Visit[] = [{at: new Date('2026-01-02T00:00:00.000Z')}, {}];
    const sample = values[0]!;
    for (const value of values) {
      const json = createJsonEncoderFn<Visit>(undefined, {strategy: 'compact'})(value)!;
      expect(createJsonParseFn<Visit>(undefined, {strategy: 'compact'})(json)).toStrictEqual(value);
      expect(createJsonParseFn(sample, {strategy: 'compact'})(json)).toStrictEqual(value);
    }
  });

  // A Date passes an object member's `typeof === 'object'` guard, so the member arm reads its discriminant typed.
  it('a union of a Date and discriminated objects encodes, decodes and parses typed on static <T>() and reflection (val) forms', () => {
    type Stamp = Date | {kind: 'circle'; r: number} | {kind: 'square'; side: number; note?: string};
    const values: Stamp[] = [new Date('2026-01-02T00:00:00.000Z'), {kind: 'circle', r: 2}, {kind: 'square', side: 3, note: 'n'}];
    const sample = values[1]!;
    for (const value of values) {
      const json = createJsonEncoderFn<Stamp>()(value)!;
      expect(createJsonEncoderFn(sample)(value)).toBe(json);
      expect(createJsonDecoderFn<Stamp>()(json)).toStrictEqual(value);
      expect(createJsonDecoderFn(sample)(json)).toStrictEqual(value);
      expect(createJsonParseFn<Stamp>()(json)).toStrictEqual(value);
      expect(createJsonParseFn(sample)(json)).toStrictEqual(value);
    }
  });

  // A cast property read never narrows, so its union guard casts the typeof operand and asserts the tag read.
  it('a nullable union of discriminated objects in a property encodes, decodes and parses typed on static <T>() and reflection (val) forms', () => {
    interface Link {
      next: null | {kind: 'a'; n: number} | {kind: 'b'; n: number};
    }
    const values: Link[] = [{next: null}, {next: {kind: 'a', n: 1}}, {next: {kind: 'b', n: 2}}];
    const sample = values[1]!;
    for (const value of values) {
      const json = createJsonEncoderFn<Link>()(value)!;
      expect(createJsonEncoderFn(sample)(value)).toBe(json);
      expect(createJsonDecoderFn<Link>()(json)).toStrictEqual(value);
      expect(createJsonDecoderFn(sample)(json)).toStrictEqual(value);
      expect(createJsonParseFn<Link>()(json)).toStrictEqual(value);
      expect(createJsonParseFn(sample)(json)).toStrictEqual(value);
    }
  });

  // A union writes its undefined member as the `null` JSON holds, never the value itself.
  it('a union with an undefined member encodes, decodes and parses typed on static <T>() and reflection (val) forms', () => {
    interface Note {
      text: string | undefined | null;
    }
    const values: Note[] = [{text: 'x'}, {text: null}, {text: undefined}];
    const sample = values[0]!;
    for (const value of values) {
      const json = createJsonEncoderFn<Note>()(value)!;
      expect(createJsonEncoderFn(sample)(value)).toBe(json);
      expect(createJsonDecoderFn<Note>()(json)).toStrictEqual(value);
      expect(createJsonDecoderFn(sample)(json)).toStrictEqual(value);
      expect(createJsonParseFn<Note>()(json)).toStrictEqual(value);
      expect(createJsonParseFn(sample)(json)).toStrictEqual(value);
    }
  });

  // An inherited name such as `constructor` needs an own-property check, which scriptc runs dynamic: not here.
  it('an optional quoted property name round-trips on static <T>() and reflection (val) forms', () => {
    interface Labeled {
      id: number;
      'two words'?: number;
    }
    const value: Labeled = {id: 1, 'two words': 2};
    const json = createJsonEncoderFn<Labeled>()(value)!;
    expect(createJsonEncoderFn(value)(value)).toBe(json);
    expect(createJsonDecoderFn<Labeled>()(json)['two words']).toBe(2);
    expect(createJsonDecoderFn(value)(json)['two words']).toBe(2);
    expect(createJsonParseFn<Labeled>()(json)['two words']).toBe(2);
    expect(createJsonParseFn(value)(json)['two words']).toBe(2);
    expect(createRemoveUnknownKeysFn<Labeled>()(value)).toStrictEqual(value);
    expect(createRemoveUnknownKeysFn(value)(value)).toStrictEqual(value);
  });

  it('a branded string root decodes and parses typed on static <T>() and reflection (val) forms', () => {
    const id: TF.UUIDv4 = '3b241101-e2bb-4255-8caf-4136c566a962';
    const json = createJsonEncoderFn<TF.UUIDv4>()(id)!;
    expect(createJsonDecoderFn<TF.UUIDv4>()(json)).toBe(id);
    expect(createJsonDecoderFn(id)(json)).toBe(id);
    expect(createJsonParseFn<TF.UUIDv4>()(json)).toBe(id);
    expect(createJsonParseFn(id)(json)).toBe(id);
  });

  it('a format check on a nullable array item type-checks typed on static <T>() and reflection (val) forms', () => {
    type Cards = {cc: (TF.String<{maxLength: 5}> | null)[]};
    const value: Cards = {cc: ['abc', null]};
    const long: Cards = {cc: ['abcdef']};
    expect(createValidateFn<Cards>(undefined, {typedInput: true})(value)).toBe(true);
    expect(createValidateFn(value, {typedInput: true})(long)).toBe(false);
    expect(createGetValidationErrorsFn<Cards>(undefined, {typedInput: true})(value).length).toBe(0);
    expect(createGetValidationErrorsFn(value, {typedInput: true})(long).length).toBe(1);
  });

  it('a string-keyed record round-trips typed on static <T>() and reflection (val) forms', () => {
    type Stock = Record<string, LineItem>;
    const value: Stock = {a: {sku: 'A1', qty: 2, price: 9.5}, b: {sku: 'B2', qty: 1, price: 4.25}};
    const json = createJsonEncoderFn<Stock>()(value)!;
    expect(createJsonEncoderFn(value)(value)).toBe(json);
    expect(createJsonDecoderFn<Stock>()(json)).toStrictEqual(value);
    expect(createJsonDecoderFn(value)(json)).toStrictEqual(value);
    expect(createJsonParseFn<Stock>()(json)).toStrictEqual(value);
    expect(createJsonParseFn(value)(json)).toStrictEqual(value);
    expect(createRemoveUnknownKeysFn<Stock>()(value)).toStrictEqual(value);
    expect(createRemoveUnknownKeysFn(value)(value)).toStrictEqual(value);
  });

  it('removeUnknownKeys copies Map, Set and optional properties typed on static <T>() and reflection (val) forms', () => {
    interface Basket {
      tags: Set<string>;
      counts: Map<string, LineItem>;
      note?: string;
    }
    const value: Basket = {tags: new Set(['x']), counts: new Map([['a', {sku: 'A1', qty: 2, price: 9.5}]]), note: 'n'};
    expect(createRemoveUnknownKeysFn<Basket>()(value)).toStrictEqual(value);
    expect(createRemoveUnknownKeysFn(value)(value)).toStrictEqual(value);
  });

  it('undefined and no-data union properties decode on static <T>() and reflection (val) forms', () => {
    expect(createJsonDecoderFn<undefined>()('[null]')).toBe(undefined);
    expect(createJsonDecoderFn(undefined)('[null]')).toBe(undefined);
    type Buffered = {x: ArrayBufferLike; y: number};
    const buffered: Buffered = {x: new ArrayBuffer(2), y: 5};
    expect(createJsonDecoderFn<Buffered>()('{"y":5}').y).toBe(5);
    expect(createJsonDecoderFn(buffered)('{"y":5}').y).toBe(5);
  });

  // One case per factory: scriptc counts a dynamic call once per function.
  // Reuses types and options from the cases above, so the strict pin measures the call, not new generated code.
  it('inline createJsonEncoderFn<T>()(v) and createJsonEncoderFn(val)(v)', () => {
    expect(createJsonEncoderFn<PlainUser>()(samplePlainUser)).toBe(createJsonEncoderFn(samplePlainUser)(samplePlainUser));
  });

  it('inline createJsonDecoderFn<T>()(json) and createJsonDecoderFn(val)(json)', () => {
    const json = '{"id":7,"name":"Grace","nested":{"role":"admin","level":3}}';
    expect(createJsonDecoderFn<PlainUser>()(json)).toStrictEqual(samplePlainUser);
    expect(createJsonDecoderFn(samplePlainUser)(json)).toStrictEqual(samplePlainUser);
  });

  it('inline createJsonParseFn<T>()(json) and createJsonParseFn(val)(json)', () => {
    const json = createJsonEncoderFn<Order>()(sampleOrder)!;
    expect(createJsonParseFn<Order>()(json).id).toBe(42);
    expect(createJsonParseFn(sampleOrder)(json).totalCents).toBe(2325n);
  });

  it('inline createValidateFn<T>(undefined, {typedInput: true})(v) and createValidateFn(val, {typedInput: true})(v)', () => {
    expect(createValidateFn<PlainUser>(undefined, {typedInput: true})(samplePlainUser)).toBe(true);
    expect(createValidateFn(samplePlainUser, {typedInput: true})(samplePlainUser)).toBe(true);
  });

  it('inline createRemoveUnknownKeysFn<T>()(v) and createRemoveUnknownKeysFn(val)(v)', () => {
    expect(createRemoveUnknownKeysFn<PlainUser>()(samplePlainUser)).toStrictEqual(samplePlainUser);
    expect(createRemoveUnknownKeysFn(samplePlainUser)(samplePlainUser)).toStrictEqual(samplePlainUser);
  });
});
