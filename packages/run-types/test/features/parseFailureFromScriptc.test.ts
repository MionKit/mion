import {readFileSync} from 'node:fs';
import {describe, expect, it} from 'vitest';
import {invalidShape} from '../../src/runtypes/parseError.ts';

// Real TypeError texts printed by scriptc 0.5.1 for a typed `JSON.parse(s) as W` that meets wrong-shaped JSON.
// A scriptc upgrade that rewords them must update this table and invalidShape together.
const SCRIPTC_VERSION = '0.5.1';
const scriptcTexts = [
  {raw: 'expected number at $.a, got string', expected: 'number', path: '$.a', got: 'string'},
  {raw: 'expected number | undefined at $.a, got string', expected: 'number', path: '$.a', got: 'string'},
  {raw: 'expected number | string at $.a, got boolean', expected: 'union', path: '$.a', got: 'boolean'},
  {raw: 'expected array of length 2 at $.p, got array', expected: 'tuple', path: '$.p', got: 'array'},
  {raw: 'expected boolean at $.n.m, got number', expected: 'boolean', path: '$.n.m', got: 'number'},
  {raw: 'expected number at $.l[1], got string', expected: 'number', path: '$.l[1]', got: 'string'},
  {raw: 'expected object at $, got array', expected: 'object', path: '$', got: 'array'},
  {raw: 'expected number at $.a, got undefined', expected: 'number', path: '$.a', got: 'undefined'},
  {raw: 'expected map<string,date> at $.lookup, got object', expected: 'map', path: '$.lookup', got: 'object'},
  {raw: 'expected set<bigint> at $.bag, got object', expected: 'set', path: '$.bag', got: 'object'},
];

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

  it('keeps an unknown text whole as expected', () => {
    const err = invalidShape(new TypeError('something else'));
    expect(err.message).toBe('rt-parse-validation-error: expected something else');
  });
});
