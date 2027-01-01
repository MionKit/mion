import {readFileSync} from 'node:fs';
import {describe, expect, it} from 'vitest';
import {atPath, invalidShape, isError, parseError} from '../../src/runtypes/parseError.ts';

// Real scriptc TypeError texts for a typed `JSON.parse(s) as W` that meets wrong-shaped JSON.
// A scriptc upgrade that rewords them must update this table and invalidShape together.
const SCRIPTC_VERSION = '0.6.1';
const scriptcTexts = [
  {raw: 'expected number at $.a, got string', expected: 'number', path: '$.a', got: 'string'},
  {raw: 'expected number | undefined at $.a, got string', expected: 'number', path: '$.a', got: 'string'},
  {raw: 'expected number | string at $.a, got boolean', expected: 'union', path: '$.a', got: 'boolean'},
  {raw: 'expected array of length 2 at $.p, got array', expected: 'tuple', path: '$.p', got: 'array'},
  {raw: 'expected boolean at $.n.m, got number', expected: 'boolean', path: '$.n.m', got: 'number'},
  {raw: 'expected number at $.l[1], got string', expected: 'number', path: '$.l[1]', got: 'string'},
  {raw: 'expected object at $, got array', expected: 'object', path: '$', got: 'array'},
  {raw: 'expected number at $.a, got undefined', expected: 'number', path: '$.a', got: 'undefined'},
  {raw: 'expected map<string,date> at $.lookup, got object', expected: 'array', path: '$.lookup', got: 'object'},
  {raw: 'expected set<bigint> at $.bag, got object', expected: 'array', path: '$.bag', got: 'object'},
];

// First in the file: the regexes compile on first use, and a first compile this deep is what overflowed.
describe('atPath at the stack limit', () => {
  it('passes a stack overflow through as itself, even with no stack left for its own checks', () => {
    // Each frame adds its path while unwinding, like nested decoders: the frames nearest the overflow have
    // almost no stack, and a check run there would overflow again as another error.
    function descend(): never {
      try {
        return descend();
      } catch (err) {
        throw atPath(err, '$.next');
      }
    }
    expect(() => descend()).toThrow(RangeError);
  });
});

describe('scriptc shape TypeError to the parse error', () => {
  it(`the texts below come from scriptc ${SCRIPTC_VERSION}, the version the workspace pins`, () => {
    const rootPkg = JSON.parse(readFileSync(new URL('../../../../package.json', import.meta.url), 'utf8'));
    expect(rootPkg.devDependencies.scriptc).toBe(SCRIPTC_VERSION);
  });

  it.each(scriptcTexts)('$raw', ({raw, expected, path, got}) => {
    const cause = new TypeError(raw);
    const err = invalidShape(cause);
    expect(err.message).toBe(`rt-parse-validation-error: expected ${expected} at ${path}, got ${got}`);
    expect(err.cause).toBe(cause);
  });

  it('keeps an unknown text as it is', () => {
    const err = invalidShape(new TypeError('expected tuple at $.p, got array of length 3'));
    expect(err.message).toBe('rt-parse-validation-error: expected tuple at $.p, got array of length 3');
  });
});

describe('isError', () => {
  class Own extends Error {}
  const rows: [string, unknown, boolean][] = [
    ['an Error', new Error('a'), true],
    ['a subclass', new Own('a'), true],
    ['an object on its prototype', Object.create(Error.prototype), true],
    ['an object of its shape', {name: 'Error', message: 'a'}, false],
    ['a string', 'a', false],
    ['null', null, false],
    ['undefined', undefined, false],
  ];
  it.each(rows)('answers as `instanceof Error` for %s', (_name, value, answer) => {
    expect(isError(value)).toBe(answer);
    expect(value instanceof Error).toBe(answer);
  });
});

describe('atPath', () => {
  it('prefixes the child path with each parent', () => {
    const err = parseError('number', '$.a', 'string');
    expect(atPath(atPath(err, '$[2]'), '$.list')).toBe(err);
    expect(err.message).toBe('rt-parse-validation-error: expected number at $.list[2].a, got string');
  });

  it('a scriptc shape TypeError from a nested read becomes the parse error', () => {
    const cause = new TypeError('expected number at $.a, got string');
    const err = atPath(cause, '$.item') as Error;
    expect(err.message).toBe('rt-parse-validation-error: expected number at $.item.a, got string');
    expect(err.cause).toBe(cause);
  });

  it('never gives a location to a child error with none, nor keeps one under an unknown parent', () => {
    expect((atPath(parseError('date', undefined, 'string'), '$.ev') as Error).message).toBe(
      'rt-parse-validation-error: expected date, got string'
    );
    expect((atPath(parseError('date', '$.a', 'string'), undefined) as Error).message).toBe(
      'rt-parse-validation-error: expected date, got string'
    );
  });

  it('reads a parse error it did not build back from its message', () => {
    const err = new Error('rt-parse-validation-error: expected string at $.b, got number');
    parseError('other', '$', 'null');
    expect((atPath(err, '$.a') as Error).message).toBe('rt-parse-validation-error: expected string at $.a.b, got number');
  });

  it('passes any other error through', () => {
    const urlErr = new TypeError('Invalid URL');
    expect(atPath(urlErr, '$.a')).toBe(urlErr);
  });

  it('a deep unwind stays linear in the depth', () => {
    const depth = 20000;
    const err = parseError('number', '$.v', 'string');
    const start = performance.now();
    let thrown: unknown = err;
    for (let i = 0; i < depth; i++) thrown = atPath(thrown, '$.next');
    expect((thrown as Error).message.endsWith('.next.next.v, got string')).toBe(true);
    expect(performance.now() - start).toBeLessThan(1000);
  });
});
