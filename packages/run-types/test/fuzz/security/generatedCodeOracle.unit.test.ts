// Negative controls for the generated-code oracles: every check fires on a
// deliberately broken body and stays quiet on a sound one, so a green corpus
// scan means the checks looked, not that they were blind.

import {describe, expect, it} from 'vitest';
import {checkGeneratedCode, INJECT_MARKER, type EmittedBody} from './generatedCodeOracle.ts';

const body = (code: string, family = 'val'): EmittedBody => ({key: 'k', family, code});
const oracles = (code: string, family?: string): string[] => checkGeneratedCode(body(code, family)).map((v) => v.oracle);

// One body per moved check: `spaced` with every space a reader would write, `tight` with none.
const spelledBothWays: [oracle: string, spaced: string, tight: string, family?: string][] = [
  ['GC-INJECT', `function f(v) { return ${INJECT_MARKER} === v }`, `function f(v){return ${INJECT_MARKER}===v}`],
  [
    'GC-REBUILD',
    'function f(v) { const o = {}; for (const k in v) { o[k] = v[k] } return o }',
    'function f(v){const o={};for(const k in v)o[k]=v[k];return o}',
  ],
  ['GC-REBUILD', 'function f(v) { return Object . assign ( {}, v ) }', 'function f(v){return Object.assign({},v)}'],
  ['GC-REGEXP', "function f(v) { return new RegExp( 'a' + v ) }", "function f(v){return new RegExp('a'+v)}"],
  ['GC-IDENTITY', 'function f(v) { return v instanceof Foo }', 'function f(v){return(v)instanceof Foo}'],
  ['GC-IDENTITY', 'function f(v) { return v.constructor === Foo }', 'function f(v){return v.constructor===Foo}'],
  ['GC-IDENTITY', "function f(v) { return v . constructor . name === 'F' }", "function f(v){return v.constructor.name==='F'}"],
  ['GC-GUARD', 'function f(v) { v = new Date( v ); return v }', 'function f(v){v=new Date(v);return v}', 'rj'],
  ['GC-GUARD', 'function f(v) { v = v[ 1 ]; return v }', 'function f(v){v=v[1];return v}', 'rj'],
];

const soundBothWays: [spaced: string, tight: string, family?: string][] = [
  [
    "function f(v) { const o = {}; for (const k in v) { if (k === '__proto__') continue; o[k] = v[k] } return o }",
    "function f(v){const o={};for(const k in v){if(k==='__proto__')continue;o[k]=v[k]}return o}",
  ],
  [
    "function f(v) { if (typeof v === 'string') v = new Date( v ); return v }",
    "function f(v){if(typeof v==='string')v=new Date(v);return v}",
    'rj',
  ],
  ['function f(v) { return cix_a && v?.constructor === cix_a.cls }', 'function f(v){return cix_a&&v?.constructor===cix_a.cls}'],
];

describe('generated-code oracles read the program, not its spacing', () => {
  it.each(spelledBothWays)('%s fires on %s', (oracle, spaced, tight, family) => {
    expect(oracles(spaced, family)).toContain(oracle);
    expect(oracles(tight, family)).toEqual([oracle]);
  });

  it.each(soundBothWays)('only the spacing rule fires on %s', (spaced, tight, family) => {
    expect(oracles(spaced, family)).toEqual(['GC-TERSE']);
    expect(oracles(tight, family)).toEqual([]);
  });
});

describe('generated-code oracles fire on broken bodies (negative controls)', () => {
  it('GC-PARSE fires on text that is not a program, and stops there', () => {
    expect(oracles("function f(v){return v['unterminated}")).toEqual(['GC-PARSE']);
  });

  it('GC-TEXT fires on a raw control byte or line terminator', () => {
    expect(oracles("function f(v){return v['a\u0000b']}")).toEqual(['GC-TEXT']);
    expect(oracles("function f(v){return v['a\u2028b']}")).toEqual(['GC-TEXT', 'GC-TERSE']);
    expect(oracles('function f(v){\treturn v}')).toEqual(['GC-TERSE']);
  });

  it('GC-INJECT fires when the marker escapes its quotes, not when it sits inside them', () => {
    expect(oracles(`function f(v){return v['x'];${INJECT_MARKER}();return 1}`)).toEqual(['GC-INJECT']);
    expect(oracles(`function f(v){return v['${INJECT_MARKER}']==="${INJECT_MARKER}"}`)).toEqual([]);
    expect(oracles(`function f(v){return/${INJECT_MARKER}/.test(v)}`)).toEqual([]);
    expect(oracles(`const re=new RegExp("${INJECT_MARKER}");function f(v){return re.test(v)}`)).toEqual([]);
  });

  it('GC-REBUILD fires on an unguarded key-writing loop and on Object.assign', () => {
    expect(oracles('function f(v){const _r={};for(const k0 in v){_r[k0]=v[k0]}return _r}')).toEqual(['GC-REBUILD']);
    expect(oracles("function f(v){const _r={};for(const k0 in v){if(k0==='__proto__')continue;_r[k0]=v[k0]}return _r}")).toEqual(
      []
    );
    // `prototype` and `constructor` are plain own keys, so a loop that guards
    // those and not `__proto__` leaves the one real hazard unguarded.
    expect(
      oracles("function f(v){const _r={};for(const k0 in v){if(k0==='constructor')continue;_r[k0]=v[k0]}return _r}")
    ).toEqual(['GC-REBUILD']);
    // A read-only loop rebuilds nothing, and a write back onto the walked
    // object only ever hits an own key.
    expect(oracles('function f(v){for(const k0 in v){if(!v[k0])return false}return true}')).toEqual([]);
    expect(oracles('function f(v){for(const k0 in v){v[k0]=undefined}return v}')).toEqual([]);
  });

  it('GC-REGEXP fires when a RegExp is built from anything but a double-quoted literal', () => {
    expect(oracles("function f(v){return new RegExp(v.source,'g')}")).toEqual(['GC-REGEXP']);
    expect(oracles('const re=new RegExp("^a$");function f(v){return re.test(v)}')).toEqual([]);
  });

  it('GC-GUARD fires on a JSON decoder that converts a wire value without checking its shape', () => {
    expect(oracles("function f(v){v=typeof v==='string'?new Date(v):v;return v}", 'rj')).toEqual([]);
    expect(oracles('function f(v){v=BigInt(v);return v}', 'cjr')).toEqual(['GC-GUARD']);
    expect(oracles('function f(v){if(reBigWire.test(v))v=BigInt(v);return v}', 'cjr')).toEqual([]);
    expect(oracles('function f(v){v=new Set(v);return v}', 'jdCL')).toEqual(['GC-GUARD']);
    expect(oracles('function f(v){v=Array.isArray(v)?new Set(v):v;return v}', 'jdCL')).toEqual([]);
    expect(oracles('function f(v){const dec0=v[0];v=v[1];return v}', 'jdMU')).toEqual(['GC-GUARD']);
    expect(oracles('function f(v){if(Array.isArray(v)&&v.length===2){const dec0=v[0];v=v[1]}return v}', 'jdMU')).toEqual([]);
    // a tuple member read is not an unwrap
    expect(oracles('function f(v){const v1=v[1];v[1]=v1;return v}', 'jdMU')).toEqual([]);
    // the guard has to be on the SAME variable
    expect(oracles("function f(v){const v0=v.a;v0=typeof v==='string'?1:2;v.a=new Date(v0);return v}", 'rj')).toEqual([
      'GC-GUARD',
    ]);
    // a check in one function says nothing of the same name in the next
    expect(oracles("function other(v){return typeof v==='string'}function f(v){return new Date(v)}", 'rj')).toEqual(['GC-GUARD']);
    // parse* families enforce the same wire-shape guards as restore decoders
    expect(oracles('function f(v){v=new Date(v);return v}', 'prs')).toEqual(['GC-GUARD']);
    expect(oracles("function f(v){if(typeof v!=='string')throw utl.invalid('Date');return new Date(v)}", 'prs')).toEqual([]);
    // a member read is a wire value too
    expect(oracles('function f(v){v.a=new Date(v.a);return v}', 'rj')).toEqual(['GC-GUARD']);
    expect(oracles("function f(v){if(typeof v.a==='string')v.a=new Date(v.a);return v}", 'rj')).toEqual([]);
    // the same text is not a JSON decoder's problem in another family
    expect(oracles('function f(v){v=new Date(v);return v}', 'ruk')).toEqual([]);
  });

  it('GC-PARSE fires on a property access that spells a digit or a quote, never on a decimal number', () => {
    expect(oracles('function f(v){return v.9lead}')).toEqual(['GC-PARSE']);
    expect(oracles("function f(v){return v.'lead'}")).toEqual(['GC-PARSE']);
    expect(oracles("function f(v){return v['9lead']&&v.ok>1.5}")).toEqual([]);
  });

  it('GC-IDENTITY fires on instanceof against a user class', () => {
    expect(oracles('function f(v){return v instanceof MyClass}')).toEqual(['GC-IDENTITY']);
    expect(oracles('function f(v){return v instanceof cix_bas.cls}')).toEqual(['GC-IDENTITY']);
    // the built-ins the emitters really write, including a nested accessor on
    // the left and a dotted Temporal constructor on the right
    expect(oracles('function f(v){return v instanceof Date&&!isNaN(v.getTime())}')).toEqual([]);
    expect(oracles('function f(v){return v.f2 instanceof RegExp}')).toEqual([]);
    expect(oracles('function f(v){if(!(v instanceof Map))return false;return true}')).toEqual([]);
    expect(oracles('function f(v){if(!(v instanceof Set))return false;return true}')).toEqual([]);
    expect(oracles('function f(v){return v instanceof Temporal.PlainDate}')).toEqual([]);
    expect(oracles('function f(v){return v instanceof Temporal.ZonedDateTime}')).toEqual([]);
    // the JSON text check passes a full stack on instead of answering false
    expect(
      oracles('function f(v){try{JSON.parse(v);return true}catch(e){if(e instanceof RangeError)throw e;return false}}')
    ).toEqual([]);
  });

  it('GC-IDENTITY fires on a constructor compare that is not the registry lookup', () => {
    expect(oracles('function f(v){return v[v.length-1].constructor===Foo}')).toEqual(['GC-IDENTITY']);
    expect(oracles('function f(v){return v?.constructor===cs_bas.cls}')).toEqual(['GC-IDENTITY']);
    expect(oracles('function f(v){return v?.constructor===cix_bas}')).toEqual(['GC-IDENTITY']);
    // the shape the union encoders emit, optional chain and all
    expect(oracles('function f(v){return cix_bas&&v?.constructor===cix_bas.cls}')).toEqual([]);
    expect(oracles('function f(v){return v.constructor===Object}')).toEqual([]);
    expect(oracles('function f(v){return cix_a1$b&&v.a?.constructor===cix_a1$b.cls}')).toEqual([]);
  });

  it('GC-IDENTITY fires on constructor.name, and not on the name inside a literal', () => {
    expect(oracles("function f(v){return v.constructor.name==='Foo'}")).toEqual(['GC-IDENTITY']);
    // a declared-name skip spells 'constructor' inside a string literal, and the
    // loop still carries the `__proto__` guard so GC-REBUILD stays quiet too
    expect(
      oracles(
        "function f(v){const _r={};for(const k0 in v){if(k0==='__proto__'||k0==='prototype'||k0==='constructor')continue;_r[k0]=v[k0]}return _r}"
      )
    ).toEqual([]);
  });

  it('GC-TERSE fires on an empty statement, a newline and doubled parentheses', () => {
    expect(oracles('function f(v){if(v){v=1};return v}')).toEqual(['GC-TERSE']);
    expect(oracles('function f(v){v=1;;return v}')).toEqual(['GC-TERSE']);
    expect(oracles('const a=1;\nfunction f(v){return v}')).toEqual(['GC-TERSE']);
    expect(oracles('function f(v){return((v))}')).toEqual(['GC-TERSE']);
    expect(oracles('function f(v){if((v))return 1}')).toEqual([]);
    expect(oracles('function f(v){return v.a&&(v.b||v.c)}')).toEqual([]);
    expect(oracles("function f(v){return v==='((;;\\n'}")).toEqual([]);
  });

  it.each([
    'if (v)return 1',
    'if(v) return 1',
    'return v=== 1',
    'return v + 1',
    'return[v, 1]',
    'return{ a:v}',
    'const a =v;return a',
    'if(v){return 1;}',
    'for(const k in v){k;}',
    'return`${v }`',
  ])('GC-TERSE fires on the spacing of %s', (code) => {
    expect(oracles(`function f(v){${code}}`)).toEqual(['GC-TERSE']);
  });

  it.each([
    'const a=typeof v;return a in v',
    'return [v]',
    "return 'a ; }'+/ ;} /.source+`; }${v} ; }`",
    'for(const k in(v))return k instanceof Date',
    'return v- -1',
    'return v+ +1',
    'return v/ /a/',
    'return v< !--v',
    'return 5 .toFixed()',
    'for(;;){return 1}',
  ])('GC-TERSE stays quiet on %s', (code) => {
    expect(oracles(`function f(v){${code}}`)).toEqual([]);
  });
});
