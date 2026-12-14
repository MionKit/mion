import {describe, expect, it} from 'vitest';
import {
  createJsonDecoderFn,
  createJsonEncoderFn,
  createJsonParseFn,
  getRunTypeId,
  isParseValidationError,
  overrideParse,
  UNSAFE_PROPERTY_NAME_MESSAGE,
} from '@mionjs/run-types';
import {expectValidationError} from './oracle.ts';

interface Event {
  id: number;
  title: string;
  at: Date;
  tags?: string[];
}

interface CustomJsonParsed {
  rawJson: string;
}

overrideParse<CustomJsonParsed>((value) => ({rawJson: String(value)}));

describe('createJsonParseFn: paired static and reflection forms', () => {
  it('resolves the same type id for static and reflection forms', () => {
    const sample: Event = {id: 1, title: 'launch', at: new Date('2026-01-01T00:00:00.000Z')};
    expect(getRunTypeId<Event>()).toBe(getRunTypeId(sample));
  });

  it('static createJsonParseFn<Event>() parses valid JSON and restores Date', () => {
    const parse = createJsonParseFn<Event>();
    const iso = '2026-05-01T12:00:00.000Z';
    const result = parse(JSON.stringify({id: 7, title: 'ship', at: iso, extra: 'dropped'}));
    expect(result.id).toBe(7);
    expect(result.title).toBe('ship');
    expect(result.at instanceof Date).toBe(true);
    expect(result.at.toISOString()).toBe(iso);
    expect(result.tags).toBeUndefined();
    expect('extra' in (result as Record<string, unknown>)).toBe(false);
  });

  it('reflection createJsonParseFn(sample) parses valid JSON and restores Date', () => {
    const sample: Event = {id: 1, title: 'seed', at: new Date('2026-01-01T00:00:00.000Z')};
    const parse = createJsonParseFn(sample);
    const iso = '2026-06-15T08:30:00.000Z';
    const result = parse(JSON.stringify({id: 9, title: 'demo', at: iso, tags: ['a', 'b'], extra: 1}));
    expect(result.id).toBe(9);
    expect(result.title).toBe('demo');
    expect(result.at instanceof Date).toBe(true);
    expect(result.at.toISOString()).toBe(iso);
    expect(result.tags).toEqual(['a', 'b']);
  });

  it('static and reflection createJsonParseFn handle any and unknown as native JSON.parse', () => {
    const parseAnyStatic = createJsonParseFn<any>();
    const anyVal: any = 1;
    const parseAnyRefl = createJsonParseFn(anyVal);
    const parseUnkStatic = createJsonParseFn<unknown>();
    const unkVal: unknown = 1;
    const parseUnkRefl = createJsonParseFn(unkVal);

    expect(parseAnyStatic('{"x":1}')).toEqual({x: 1});
    expect(parseAnyRefl('[1,2,3]')).toEqual([1, 2, 3]);
    expect(parseUnkStatic('"hi"')).toBe('hi');
    expect(parseUnkRefl('true')).toBe(true);
  });

  it('static and reflection createJsonParseFn handle object keyword', () => {
    const parseStatic = createJsonParseFn<object>();
    const sample: object = {a: 1};
    const parseRefl = createJsonParseFn(sample);

    expect(parseStatic('{"a":1}')).toEqual({a: 1});
    expect(parseRefl('[1,2]')).toEqual([1, 2]);
    expectValidationError(parseStatic, 'null');
    expectValidationError(parseRefl, '"nope"');
  });
});

describe('createJsonParseFn: errors (SyntaxError, decode throw, validation error)', () => {
  it('throws SyntaxError on broken JSON (static and reflection)', () => {
    const parseStatic = createJsonParseFn<Event>();
    const sample: Event = {id: 1, title: 'x', at: new Date()};
    const parseRefl = createJsonParseFn(sample);

    let err1: unknown;
    try {
      parseStatic('{broken');
    } catch (err) {
      err1 = err;
    }
    expect(err1 instanceof SyntaxError).toBe(true);

    let err2: unknown;
    try {
      parseRefl('not-json');
    } catch (err) {
      err2 = err;
    }
    expect(err2 instanceof SyntaxError).toBe(true);
  });

  it('propagates decode throws (unsafe key, invalid URL) and reports a bad union index as a parse error', () => {
    const parseRecord = createJsonParseFn<Record<string, number>>();
    expect(() => parseRecord('{"__proto__":1}')).toThrow(UNSAFE_PROPERTY_NAME_MESSAGE);

    const parseUrl = createJsonParseFn<URL>();
    let urlErr: unknown;
    try {
      parseUrl('"not a valid url"');
    } catch (err) {
      urlErr = err;
    }
    expect(urlErr instanceof TypeError).toBe(true);

    const parseUnion = createJsonParseFn<Date | string>();
    expect(() => parseUnion('[99,"2026-01-01T00:00:00.000Z"]')).toThrow(
      'rt-parse-validation-error: expected union at $[0], got number'
    );
  });

  it('throws rt-parse-validation-error on schema mismatch (static and reflection)', () => {
    const parseStatic = createJsonParseFn<Event>();
    const sample: Event = {id: 1, title: 'x', at: new Date()};
    const parseRefl = createJsonParseFn(sample);

    expectValidationError(parseStatic, JSON.stringify({id: 'wrong', title: 'ok', at: '2026-01-01T00:00:00.000Z'}));
    expectValidationError(parseRefl, JSON.stringify({id: 1, title: 'ok', at: 'not-a-date'}));
    try {
      parseStatic('123');
      expect.unreachable('expected parse validation error');
    } catch (err) {
      expect(isParseValidationError(err)).toBe(true);
    }
  });

  it('restores Date elements inside variadic rest tuples (static and reflection)', () => {
    type RestDateTuple = [string, ...Date[]];
    const sample: RestDateTuple = ['start', new Date('2026-01-01T00:00:00.000Z'), new Date('2026-02-02T00:00:00.000Z')];
    const encode = createJsonEncoderFn<RestDateTuple>();
    const parseStatic = createJsonParseFn<RestDateTuple>();
    const parseReflect = createJsonParseFn(sample);
    const wire = encode(sample)!;
    const a = parseStatic(wire);
    const b = parseReflect(wire);
    expect(a[0]).toBe('start');
    expect(a[1] instanceof Date).toBe(true);
    expect((a[1] as Date).getTime()).toBe((sample[1] as Date).getTime());
    expect(b[2] instanceof Date).toBe(true);
  });
});

describe('createJsonParseFn: strategies, unknown-key options, and overrides', () => {
  it('supports mutate strategy (keeps unknown keys) and checkUnknowns (rejects them)', () => {
    const parseMutate = createJsonParseFn<Event>(undefined, {strategy: 'mutate'});
    const parseStrict = createJsonParseFn<Event>(undefined, {checkUnknowns: true});
    const parseMutateStrict = createJsonParseFn<Event>(undefined, {strategy: 'mutate', checkUnknowns: true});

    const wire = JSON.stringify({id: 1, title: 'a', at: '2026-01-01T00:00:00.000Z', extra: 'kept'});
    const mutated = parseMutate(wire) as Record<string, unknown>;
    expect(mutated.extra).toBe('kept');
    expect(mutated.at).toBeInstanceOf(Date);

    expectValidationError(parseStrict, wire);
    expectValidationError(parseMutateStrict, wire);
  });

  it('supports compact strategy round-trip', () => {
    const encodeCompact = createJsonEncoderFn<Event>(undefined, {strategy: 'compact'});
    const parseCompact = createJsonParseFn<Event>(undefined, {strategy: 'compact'});
    const iso = '2026-03-04T05:06:07.000Z';
    const sample: Event = {id: 42, title: 'compact', at: new Date(iso), tags: ['x']};
    const wire = encodeCompact(sample)!;
    const result = parseCompact(wire);
    expect(result.id).toBe(42);
    expect(result.title).toBe('compact');
    expect(result.at instanceof Date).toBe(true);
    expect(result.at.toISOString()).toBe(iso);
    expect(result.tags).toEqual(['x']);
    expectValidationError(parseCompact, '[42,123,"2026-03-04T05:06:07.000Z",["x"]]');
  });

  it('supports checkUnionUnknowns', () => {
    type Pet = {kind: 'cat'; meows: boolean} | {kind: 'dog'; barks: boolean};
    const parseUnionKeys = createJsonParseFn<Pet>(undefined, {checkUnionUnknowns: true});
    expect(parseUnionKeys('{"kind":"cat","meows":true}')).toEqual({kind: 'cat', meows: true});
    expectValidationError(parseUnionKeys, '{"kind":"cat","meows":true,"barks":false}');
  });

  it('supports numberMode: typeof (accepts Infinity from JSON overflow) vs default isFinite', () => {
    const parseFinite = createJsonParseFn<number>();
    const parseTypeof = createJsonParseFn<number>(undefined, {numberMode: 'typeof'});
    expectValidationError(parseFinite, '1e500');
    expect(parseTypeof('1e500')).toBe(Infinity);
  });

  it('honors overrideParse<T>()', () => {
    const parseCustom = createJsonParseFn<CustomJsonParsed>();
    expect(parseCustom('42')).toEqual({rawJson: '42'});
  });
});

describe('createJsonDecoderFn: valid data, broken JSON, and wrong shape', () => {
  it('decodes valid JSON identically in node and native binary (static and reflection)', () => {
    const decStatic = createJsonDecoderFn<Event>();
    const sample: Event = {id: 1, title: 'seed', at: new Date('2026-01-01T00:00:00.000Z')};
    const decRefl = createJsonDecoderFn(sample);
    const iso = '2026-05-01T12:00:00.000Z';
    const wire = JSON.stringify({id: 7, title: 'ship', at: iso, tags: ['a']});

    for (const dec of [decStatic, decRefl]) {
      const result = dec(wire);
      expect(result.id).toBe(7);
      expect(result.title).toBe('ship');
      expect(result.at instanceof Date).toBe(true);
      expect(result.at.toISOString()).toBe(iso);
      expect(result.tags).toEqual(['a']);
    }
  });

  it('throws SyntaxError on broken JSON in both node and native binary', () => {
    const dec = createJsonDecoderFn<Event>();
    let err: unknown;
    try {
      dec('{broken');
    } catch (e) {
      err = e;
    }
    expect(err instanceof SyntaxError).toBe(true);
  });

  it('throws the parse error on a wrong shape native checks (Node returns a member it never converts)', () => {
    const dec = createJsonDecoderFn<Event>();
    let threw = false;
    let err: unknown;
    try {
      const result = dec('{"id":"not-a-number","title":"x","at":"2026-01-01T00:00:00.000Z"}');
      expect((result as unknown as {id: unknown}).id).toBe('not-a-number');
    } catch (e) {
      threw = true;
      err = e;
    }
    if (threw) {
      expect(isParseValidationError(err)).toBe(true);
      expect((err as Error).message).toContain(' at $.id, got ');
    }
  });
});

describe('createJsonParseFn: a required any or unknown key holding undefined round-trips', () => {
  type U = {p0: unknown; n: number};
  type A = {p0: any};
  type C = {constructor: unknown};

  it('static createJsonParseFn<U>() parses the wire JSON wrote without the key', () => {
    const wire = createJsonEncoderFn<U>()({p0: undefined, n: 1})!;
    expect(wire).toBe('{"n":1}');
    const parsers = [createJsonParseFn<U>(), createJsonParseFn<U>(undefined, {strategy: 'mutate'})];
    for (const parse of parsers) {
      const result = parse(wire);
      expect(result).toEqual({p0: undefined, n: 1});
      expect('p0' in result).toBe(true);
    }
  });

  it('checkUnknowns and checkUnionUnknowns accept the dropped key and still refuse an undeclared one', () => {
    type B = {a: undefined; n: number};
    type Either = U | {c: string};
    const strict = createJsonParseFn<U>(undefined, {checkUnknowns: true});
    const strictMutate = createJsonParseFn<U>(undefined, {strategy: 'mutate', checkUnknowns: true});
    const strictUndefined = createJsonParseFn<B>(undefined, {checkUnknowns: true});
    const unionKeys = createJsonParseFn<Either>(undefined, {checkUnionUnknowns: true});
    expect('p0' in strict('{"n":1}')).toBe(true);
    expect('p0' in strictMutate('{"n":1}')).toBe(true);
    expect(createJsonEncoderFn<B>()({a: undefined, n: 1})).toBe('{"n":1}');
    expect('a' in strictUndefined('{"n":1}')).toBe(true);
    expect('p0' in unionKeys('{"n":1}')).toBe(true);
    expectValidationError(strict, '{"n":1,"x":2}');
    expectValidationError(strictMutate, '{"n":1,"x":2}');
    expectValidationError(strictUndefined, '{"n":1,"x":2}');
    expectValidationError(unionKeys, '{"n":1,"x":2}');
  });

  it('reflection createJsonParseFn(sample) parses the wire JSON wrote without the key', () => {
    const sample: A = {p0: undefined};
    const wire = createJsonEncoderFn(sample)(sample)!;
    expect(wire).toBe('{}');
    const result = createJsonParseFn(sample)(wire);
    expect('p0' in result).toBe(true);
    expect(result.p0).toBeUndefined();
  });

  it('a missing inherited name reads undefined, not the Object.prototype member', () => {
    for (const parse of [createJsonParseFn<C>(), createJsonParseFn<C>(undefined, {strategy: 'mutate'})]) {
      const result = parse('{}');
      expect(Object.prototype.propertyIsEnumerable.call(result, 'constructor')).toBe(true);
      expect(result.constructor).toBeUndefined();
    }
  });

  it('compact goes keyed, so undefined comes back as undefined, not null', () => {
    const wire = createJsonEncoderFn<U>(undefined, {strategy: 'compact'})({p0: undefined, n: 1})!;
    expect(wire).toBe('{"n":1}');
    expect(createJsonParseFn<U>(undefined, {strategy: 'compact'})(wire)).toEqual({p0: undefined, n: 1});
  });
});
