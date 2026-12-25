// Negative controls for the typed-emit lane: each rule is broken on purpose and must fire (red = real bug).
import {describe, expect, it} from 'vitest';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {stripParityViolation, strictestTypeCheck, typeModuleViolation} from '../../../../devtools/test/helpers/typedEmit.ts';
import {mutateWireKind, wrongShapeViolation} from './wrongShapeOracle.ts';

const BOTH = `import {__rt_Eq2V_b} from './Eq2V_b.js';
export const __rt_Eq2V_a=['val',()=>[__rt_Eq2V_b],,'Eq2V_a','A','function Eq2V_a(v){return v === 1}return Eq2V_a',,,,function g_Eq2V_a(utl){function Eq2V_a(v){return v === 1}return Eq2V_a}];
`;
const TYPED = `import type {FnTypeEntry, RTUtils} from '@mionjs/run-types/runtime';
import {__rt_Eq2V_b} from './Eq2V_b.ts';
import type {T_a} from './t/a.ts';
export const __rt_Eq2V_a: FnTypeEntry={familyTag:'val',deps:()=>[__rt_Eq2V_b],rtFnHash:'Eq2V_a',typeName:'A',code:'function Eq2V_a(v){return v === 1}return Eq2V_a',createRTFn:function g_Eq2V_a(_utl: RTUtils): (v: unknown) => v is T_a{function Eq2V_a(v: any): v is T_a{return v === 1}return Eq2V_a}};
`;

describe('typed-emit lane rules', () => {
  it('TE1 holds on a typed module and its both twin, and fires on a changed body or code string', () => {
    expect(stripParityViolation('Eq2V_a', TYPED, BOTH)).toBeNull();
    expect(
      stripParityViolation('Eq2V_a', TYPED.replace('{return v === 1}return Eq2V_a}}', '{return v === 2}return Eq2V_a}}'), BOTH)
    ).toMatch(/differs/);
    expect(
      stripParityViolation(
        'Eq2V_a',
        TYPED.replace("'function Eq2V_a(v){return v === 1}", "'function Eq2V_a(v){return v !== 1}"),
        BOTH
      )
    ).toMatch(/differs/);
    // A member the tuple has and the object drops, and a code string that differs only in whitespace.
    expect(stripParityViolation('Eq2V_a', TYPED.replace(",typeName:'A'", ''), BOTH)).toMatch(/differs/);
    expect(stripParityViolation('Eq2V_a', TYPED.replace('v === 1}return', 'v===1}return'), BOTH)).toMatch(/differs/);
  });

  it('TE1 drops the parens a stripped cast leaves around a typed index read, and still fires on other parens', () => {
    const both = `function f(v,k0){return {kind:v[k0].kind}}\n`;
    const typed = 'function f(v: any,k0: any): any{return {kind:(v[k0 as `${number}`]! as any).kind}}\n';
    expect(stripParityViolation('rt/x', typed, both)).toBeNull();
    expect(stripParityViolation('rt/x', typed.replace('.kind}}', '.kind+1}}'), both)).toMatch(/differs/);
  });

  it('TE1 ignores the per-build pool of a sample-less pattern but still fires when the pool is dropped', () => {
    // The shape release gate run 39249346902 diverged on: each build draws its own email pool.
    const pool = (samples: string[]) =>
      `function ini(rtu){c('yZr').formatAnnotation = {"name":"stringFormat","params":{"pattern":{"flags":"u","mockSamples":${JSON.stringify(samples)},"source":"^[a-z0-9.]+@[a-z0-9-]+[.][a-z]{2,}$"}}};}\n`;
    const both = pool(['ek459ah4d1@ix501a.dngfw', 'a\\"b@c.de']);
    expect(stripParityViolation('rt/x', pool(['nftjo@4la.fyqmeghtzeu']), both)).toBeNull();
    expect(stripParityViolation('rt/x', both.replace(/"mockSamples":\[[^\]]*\],/, ''), both)).toMatch(/differs/);
    // The blank stops at the pool's end: a changed source after it still fires.
    expect(stripParityViolation('rt/x', pool(['a@b.cd']).replace('{2,}', '{3,}'), both)).toMatch(/differs/);
    expect(stripParityViolation('rt/x', both.replace(/"mockSamples":\[[^\]]*\]/, '"mockSamples":null'), both)).toMatch(/differs/);
    // The same pool inside a code string, which else is the same byte for byte.
    const code = (samples: string) => `export const a=['const p={"mockSamples":[${samples}],"flags":"u"};return p'];`;
    expect(stripParityViolation('rt/x', code('"a@b.cd"'), code('"x@y.zw","q@r.st"'))).toBeNull();
    expect(stripParityViolation('rt/x', code('"a@b.cd"').replace('p=', 'p = '), code('"x@y.zw"'))).toMatch(/differs/);
  });

  it('TE1 ignores the parens a stripped cast leaves on a bare identifier, never a call argument', () => {
    const typed = TYPED.replace('{return v === 1}return Eq2V_a}}', '{return (v as any).k === 1}return Eq2V_a}}');
    const both = BOTH.replace(
      'function Eq2V_a(v){return v === 1}return Eq2V_a}',
      'function Eq2V_a(v){return v.k === 1}return Eq2V_a}'
    );
    expect(stripParityViolation('Eq2V_a', typed, both)).toBeNull();
    const call = TYPED.replace('{return v === 1}return Eq2V_a}}', '{return f(v).k === 1}return Eq2V_a}}');
    expect(stripParityViolation('Eq2V_a', call, both)).toMatch(/differs/);
  });

  it('TE1 ignores cast parens on a keyed, non-null member path', () => {
    const typed = TYPED.replace(
      '{return v === 1}return Eq2V_a}}',
      '{return (v[k]!.slice(2) as any[]).length === 1}return Eq2V_a}}'
    );
    const both = BOTH.replace(
      'function Eq2V_a(v){return v === 1}return Eq2V_a}',
      'function Eq2V_a(v){return v[k].slice(2).length === 1}return Eq2V_a}'
    );
    expect(stripParityViolation('Eq2V_a', typed, both)).toBeNull();
  });

  it('TE1 reads a property name full of quotes and brackets as one name', () => {
    const typed = TYPED.replace(
      '{return v === 1}return Eq2V_a}}',
      "{return (v['\\');f();(\\''].slice(3) as any[]).length === 1}return Eq2V_a}}"
    );
    const both = BOTH.replace(
      'function Eq2V_a(v){return v === 1}return Eq2V_a}',
      "function Eq2V_a(v){return v['\\');f();(\\''].slice(3).length === 1}return Eq2V_a}"
    );
    expect(stripParityViolation('Eq2V_a', typed, both)).toBeNull();
    expect(stripParityViolation('Eq2V_a', typed.replace('f();', 'g();'), both)).toMatch(/differs/);
  });

  it('TE1 ignores nested cast parens on a member path, after typeof too, never on a call', () => {
    const body = (b: string) => `{return ${b}}return Eq2V_a}}`;
    const typed = TYPED.replace(
      body('v === 1'),
      body(
        "((v as any).f as any).k === 1&&typeof(v.f as any).k==='number'&&(v.slice(3) as any[]).length>0&&[(v.f as any)].length>0"
      )
    );
    const both = BOTH.replace(
      'function Eq2V_a(v){return v === 1}return Eq2V_a}',
      "function Eq2V_a(v){return v.f.k === 1&&typeof v.f.k==='number'&&v.slice(3).length>0&&[v.f].length>0}return Eq2V_a}"
    );
    expect(stripParityViolation('Eq2V_a', typed, both)).toBeNull();
    const call = TYPED.replace(
      body('v === 1'),
      body("f(v.f).k === 1&&typeof(v.f as any).k==='number'&&(v.slice(3) as any[]).length>0&&[(v.f as any)].length>0")
    );
    expect(stripParityViolation('Eq2V_a', call, both)).toMatch(/differs/);
  });

  it('TE1 reads the two programs, not their spacing', () => {
    const both = 'export function f(v){if(typeof v!=="string")return v[0].a;return (k)=>k}';
    const typed =
      'export function f<T>(v: T, _w?: any): any { if (typeof v !== "string") return (v as any)[0]!.a; return (_k: T): T => _k }';
    const twin = both.replace('(v)', '(v,w)').replace('(k)', 'k');
    const tight = 'export function f<T>(v:T,_w?:any):any{if(typeof v!=="string")return(v as any)[0]!.a;return(_k:T):T=>_k}';
    for (const spelled of [typed, tight]) {
      expect(stripParityViolation('rt/x', spelled, twin)).toBeNull();
      for (const [from, to] of [
        ['[0]', '[1]'],
        ['!==', '==='],
        ['"string"', '"number"'],
        ['typeof v', 'typeof w'],
      ] as const)
        expect(stripParityViolation('rt/x', spelled, twin.replace(from, to)), `${from} to ${to}`).toMatch(/differs/);
    }
  });

  it('TE1 leaves out what only TypeScript declares', () => {
    const types = 'type A=string;interface B{a:A}declare function g(v:A):B;function f(v:A):B;';
    expect(stripParityViolation('rt/x', `${types}function f(v:any):any{return g(v)}`, 'function f(v){return g(v)}')).toBeNull();
  });

  it('TE1 fires on another grouping, declaration, chain, import or statement count, and on a module that does not parse', () => {
    for (const [typed, both] of [
      ['f((a as any)*b+c)', 'f(a*(b+c))'],
      ['const x: any=1', 'let x=1'],
      ['f((a?.b as any).c)', 'f(a?.b.c)'],
      ["import {a} from './b.ts'", "import {a} from './c.js'"],
      ["import {type a,b} from './b.ts'", "import {a,b} from './b.js'"],
      ['f();g()', 'f()'],
      ['f(', 'f('],
    ] as const)
      expect(stripParityViolation('rt/x', typed, both), typed).toMatch(/differs/);
  });

  it('TE1 holds on a type module and fires on one that would run code', () => {
    expect(typeModuleViolation('t/a', "import type {T_b} from './b.ts';\n/** A */\nexport type T_a = {b: T_b};\n")).toBeNull();
    for (const leaked of ['export const leaked = 1;', 'export const leaked=1;', "import {leaked} from './b.ts';", 'leaked()'])
      expect(typeModuleViolation('t/a', `export type T_a=string;\n${leaked}\n`), leaked).toMatch(/runtime code/);
    expect(typeModuleViolation('t/a', 'export type T_a={b:string')).toMatch(/does not parse/);
  });

  it('TE3 passes typed code and fires on an implicit any and an unused type import', () => {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-typed-emit-unit-'));
    try {
      fs.mkdirSync(path.join(dir, 'seed-1'));
      fs.writeFileSync(path.join(dir, 'seed-1', 'ok.ts'), 'export function ok(v: unknown): unknown {\n  return v;\n}\n');
      expect(strictestTypeCheck(dir, ['seed-*/**/*.ts'])).toBe('');
      fs.writeFileSync(path.join(dir, 'seed-1', 'bad.ts'), 'export function bad(v) {\n  return v;\n}\n');
      expect(strictestTypeCheck(dir, ['seed-*/**/*.ts'])).toMatch(/seed-1\/bad\.ts.*error TS7006/);
      fs.writeFileSync(path.join(dir, 'seed-1', 'types.ts'), 'export type RTUtils = {id: string};\n');
      fs.writeFileSync(
        path.join(dir, 'seed-1', 'unused.ts'),
        "import type {RTUtils} from './types.ts';\nexport const key = 'RTUtils';\n"
      );
      expect(strictestTypeCheck(dir, ['seed-*/**/*.ts'])).toMatch(/seed-1\/unused\.ts.*error TS6(133|196)/);
    } finally {
      fs.rmSync(dir, {recursive: true, force: true});
    }
  });
});

describe('TE5 wrong-shape rule', () => {
  const sequence = (values: number[]) => () => values.shift() ?? 0;
  const failWith = (err: unknown) => () => {
    throw err;
  };

  it('changes one spot to another JSON kind and names its path', () => {
    expect(mutateWireKind('{"a":[1,"b"]}', sequence([0.99]))).toEqual({wire: '{"a":[1,1]}', path: '$.a[1]', lastList: false});
    expect(mutateWireKind('{"a":1}', sequence([0]))).toEqual({wire: '"x"', path: '$', lastList: false});
    expect(mutateWireKind('[1,[]]', sequence([0.99]))).toEqual({wire: '[1,1]', path: '$[1]', lastList: true});
    expect(mutateWireKind('[[],1]', sequence([0.4]))).toEqual({wire: '[1,1]', path: '$[0]', lastList: false});
  });

  const parseErrorAt = (path: string) => new Error(`rt-parse-validation-error: expected number at ${path}, got string`);

  it('holds on a return or a parse error at or above the spot, and fires on anything else', () => {
    expect(wrongShapeViolation(() => 1, '1', '$.a')).toBeNull();
    expect(wrongShapeViolation(failWith(parseErrorAt('$.a')), '', '$.a[0]')).toBeNull();
    expect(wrongShapeViolation(failWith(parseErrorAt('$')), '', '$.a')).toBeNull();
    expect(wrongShapeViolation(failWith(new TypeError('x is not iterable')), '', '$.a')).toMatch(/non parse error/);
    expect(wrongShapeViolation(failWith(parseErrorAt('$.b')), '', '$.a')).toMatch(/not at or above/);
    expect(wrongShapeViolation(failWith(parseErrorAt('$.a')), '', '$.ab')).toMatch(/not at or above/);
    expect(wrongShapeViolation(failWith(parseErrorAt('$.line\nbreak')), '', '$.line\nbreak[0]')).toBeNull();
  });

  it('takes the URL error only for the text it wrote itself', () => {
    const absentUrl = mutateWireKind('[null]', sequence([0.99]))!;
    expect(absentUrl).toEqual({wire: '["x"]', path: '$[0]', lastList: false});
    const readUrl = (wire: string) => new URL((JSON.parse(wire) as string[])[0]!);
    expect(wrongShapeViolation(readUrl, absentUrl.wire, absentUrl.path)).toBeNull();
    expect(wrongShapeViolation(readUrl, '["another text"]', '$[0]')).toMatch(/non parse error: Invalid URL/);
    expect(wrongShapeViolation(failWith(new TypeError('Invalid URL')), '', '$[0]')).toMatch(/non parse error/);
    expect(wrongShapeViolation(failWith(null), '', '$[0]')).toMatch(/non parse error: null/);
  });

  it('takes the tuple wire form error only for a rest list that is no list', () => {
    const refuse = failWith(new Error('[mion] Can not json decode tuple: not its fixed-length wire form'));
    expect(wrongShapeViolation(refuse, '[1,1]', '$[1]', true)).toBeNull();
    expect(wrongShapeViolation(refuse, '[1,1]', '$[0]')).toMatch(/non parse error/);
    expect(wrongShapeViolation(failWith(new Error('other')), '[1,1]', '$[1]', true)).toMatch(/non parse error/);
  });
});
