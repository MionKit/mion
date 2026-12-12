import {describe, expect, it} from 'vitest';
// The runtime entry goes first: imported after the package entry it closes a circular import scriptc rejects (SC1016).
import {registerClassSerializer} from '@mionjs/run-types/runtime';
import {
  createJsonDecoderFn,
  createJsonEncoderFn,
  createJsonParseFn,
  createRemoveUnknownKeysFn,
  createFormatTransformFn,
  createPrepareForJsonFn,
  createValidateFn,
  getRunTypeId,
  isParseValidationError,
  PARSE_VALIDATION_ERROR_PREFIX,
  type JsonEncoderFn,
} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
import {shapeSample, wrongShapeCases, type Shape} from '../suites/parse/wrongShapeCases.ts';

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

// Not TF.Lowercase, nor a format sharing its id: its mockSamples tuple breaks `.length` on Member[] in scriptc 0.5.1.
interface Member {
  handle: TF.String<{transform: {lowercase: true; trim: true}}>;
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

let pointBuilds = 0;

export class Point {
  x = 0;
  y = 0;
}

registerClassSerializer(Point, {
  deserialize: (data) => {
    pointBuilds++;
    const point = new Point();
    point.x = data.x;
    point.y = data.y;
    return point;
  },
});

export class Money {
  constructor(public cents: number = 0) {}
}

registerClassSerializer(Money, {
  serialize: (money: Money): string => String(money.cents),
  deserialize: (cents) => new Money(Number(cents)),
});

const samplePoint = Object.assign(new Point(), {x: 3, y: 4});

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

    const formatStatic = createFormatTransformFn<Roster>();
    const formatReflect = createFormatTransformFn(sampleRoster);
    expect(formatStatic({lead: {handle: 'ADA', score: 9}, members: [{handle: 'Grace', score: 7}]}).lead.handle).toBe('ada');
    expect(formatReflect({lead: {handle: 'Ada', score: 9}, members: [{handle: 'GRACE', score: 7}]}).members[0]!.handle).toBe(
      'grace'
    );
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

  // Under scriptc the public decoders return a data copy of the class, so these check the data and that the handler ran.
  it('a registered class round-trips through its handler on static <T>() and reflection (val) forms', () => {
    const json = createJsonEncoderFn<Point>()(samplePoint)!;
    expect(json).toBe('{"x":3,"y":4}');
    expect(createJsonEncoderFn(samplePoint)(samplePoint)).toBe(json);
    const before = pointBuilds;
    expect(createJsonDecoderFn<Point>()(json)).toMatchObject({x: 3, y: 4});
    expect(createJsonDecoderFn(samplePoint)(json)).toMatchObject({x: 3, y: 4});
    expect(createJsonParseFn<Point>()(json)).toMatchObject({x: 3, y: 4});
    expect(pointBuilds - before).toBe(3);
    expect(() => createJsonParseFn(samplePoint)('{"x":"3","y":4}')).toThrow();
  });

  it('a registered serialize owns the wire on static <T>() and reflection (val) forms', () => {
    const money = new Money(250);
    const json = createJsonEncoderFn<Money>()(money)!;
    expect(json).toBe('"250"');
    expect(createJsonEncoderFn(money)(money)).toBe(json);
    expect(createJsonDecoderFn<Money>()(json).cents).toBe(250);
    expect(createJsonDecoderFn(money)(json).cents).toBe(250);
  });

  it('a registered class inside a union round-trips on static <T>() and reflection (val) forms', () => {
    type PointOrZ = Point | {z: number};
    const value = samplePoint as PointOrZ;
    const json = createJsonEncoderFn<PointOrZ>()(value)!;
    expect(createJsonEncoderFn(value)(value)).toBe(json);
    expect(createJsonDecoderFn<PointOrZ>()(json)).toMatchObject({x: 3, y: 4});
    expect(createJsonDecoderFn(value)(json)).toMatchObject({x: 3, y: 4});
    expect(createJsonDecoderFn<PointOrZ>()(createJsonEncoderFn<PointOrZ>()({z: 1})!)).toMatchObject({z: 1});
  });

  it('an unregistered class decodes and parses on static <T>() and reflection (val) forms', () => {
    class Spot {
      x = 0;
      y = 0;
    }
    const spot = new Spot();
    spot.x = 3;
    spot.y = 4;
    const spotJson = createJsonEncoderFn<Spot>()(spot)!;
    expect(spotJson).toBe('{"x":3,"y":4}');
    expect(createJsonEncoderFn(spot)(spot)).toBe(spotJson);
    expect(createJsonDecoderFn<Spot>()(spotJson)).toMatchObject({x: 3, y: 4});
    expect(createJsonDecoderFn(spot)(spotJson)).toMatchObject({x: 3, y: 4});
    const parseStatic = createJsonParseFn<Spot>();
    const parseReflect = createJsonParseFn(spot);
    expect(parseStatic(spotJson)).toMatchObject({x: 3, y: 4});
    expect(parseReflect(spotJson)).toMatchObject({x: 3, y: 4});
    expect(() => parseStatic('{"x":"3","y":4}')).toThrow();
    expect(() => parseReflect('{"x":"3","y":4}')).toThrow();
  });
});
