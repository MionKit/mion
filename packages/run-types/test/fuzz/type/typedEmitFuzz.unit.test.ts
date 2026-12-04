// Negative controls for the typed-emit lane: each rule is broken on purpose and must fire (red = real bug).
import {describe, expect, it} from 'vitest';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {
  envelopePayloads,
  exactToParseFile,
  markViolation,
  moduleSetViolation,
  reprintViolation,
  roundTripViolation,
  untypedViolation,
  verdictViolation,
} from './typedEmitFuzz.ts';
import {stripParityViolation, strictestTypeCheck, typeModuleViolation} from '../../../../devtools/test/helpers/typedEmit.ts';
import {wireCheckFile} from '../../../../devtools/test/helpers/wireTypes.ts';
import {staticModuleViolations} from '../../../../devtools/test/helpers/staticEmit.ts';
import {
  decodeVerdictViolation,
  documentViolation,
  errorsViolation,
  samePrintViolation,
  staticMarkViolation,
  staticRoundTripViolation,
  staticVerdictViolation,
} from './typedEmitStatic.ts';
import {staticRefusals, type GeneratedType, type TypeShape} from '../core/typeGen.ts';

const BOTH = `import {__rt_Eq2V_b} from './Eq2V_b.js';
export const __rt_Eq2V_a=['val',()=>[__rt_Eq2V_b],,'Eq2V_a','A','function Eq2V_a(v){return v === 1}return Eq2V_a',,,,function g_Eq2V_a(utl){function Eq2V_a(v){return v === 1}return Eq2V_a}];
`;
const TYPED = `import type {FnTypeTuple, RTUtils} from '@mionjs/run-types/runtime';
import {__rt_Eq2V_b} from './Eq2V_b.ts';
import type {T_a} from './t/a.ts';
export const __rt_Eq2V_a: any=['val',()=>[__rt_Eq2V_b],undefined,'Eq2V_a','A','function Eq2V_a(v){return v === 1}return Eq2V_a',,,,function g_Eq2V_a(_utl: RTUtils): (v: unknown) => v is T_a{function Eq2V_a(v: any): v is T_a{return v === 1}return Eq2V_a}] satisfies FnTypeTuple;
`;

describe('typed-emit lane rules', () => {
  it('TE1 holds on a typed module and its both twin, and fires on a changed body or code string', () => {
    expect(stripParityViolation('Eq2V_a', TYPED, BOTH)).toBeNull();
    expect(
      stripParityViolation('Eq2V_a', TYPED.replace('{return v === 1}return Eq2V_a}]', '{return v === 2}return Eq2V_a}]'), BOTH)
    ).toMatch(/differs/);
    expect(
      stripParityViolation(
        'Eq2V_a',
        TYPED.replace("'function Eq2V_a(v){return v === 1}", "'function Eq2V_a(v){return v !== 1}"),
        BOTH
      )
    ).toMatch(/differs/);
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
  });

  it('TE1 holds on a type module and fires on one that would run code', () => {
    expect(typeModuleViolation('t/a', "import type {T_b} from './b.ts';\n/** A */\nexport type T_a = {b: T_b};\n")).toBeNull();
    expect(typeModuleViolation('t/a', 'export type T_a = string;\nexport const leaked = 1;\n')).toMatch(/runtime code/);
  });

  it('TE2 holds on agreeing validators and fires on the first disagreement', () => {
    const trusted = (value: unknown) => value === 1;
    expect(verdictViolation(trusted, trusted, [1, 2, 'x'])).toBeNull();
    expect(verdictViolation(() => true, trusted, [1, 2])).toMatch(/says true, emitMode both says false/);
  });

  it('TE3 passes typed code and fires on an implicit any', () => {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-typed-emit-unit-'));
    try {
      fs.mkdirSync(path.join(dir, 'seed-1'));
      fs.writeFileSync(path.join(dir, 'seed-1', 'ok.ts'), 'export function ok(v: unknown): unknown {\n  return v;\n}\n');
      expect(strictestTypeCheck(dir, ['seed-*/**/*.ts'])).toBe('');
      fs.writeFileSync(path.join(dir, 'seed-1', 'bad.ts'), 'export function bad(v) {\n  return v;\n}\n');
      expect(strictestTypeCheck(dir, ['seed-*/**/*.ts'])).toMatch(/seed-1\/bad\.ts.*error TS7006/);
    } finally {
      fs.rmSync(dir, {recursive: true, force: true});
    }
  });

  // A wire module as emitMode ts writes it, for the rules that read one.
  const WIRE = `/** wire of T_x */\nexport type W_x = [0, string] | [1, number];\nexport type WP_x = [number, string | number];\n`;

  function typeCheck(files: Record<string, string>): string {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-typed-emit-wire-'));
    try {
      for (const [name, text] of Object.entries(files)) {
        fs.mkdirSync(path.dirname(path.join(dir, 'seed-1', name)), {recursive: true});
        fs.writeFileSync(path.join(dir, 'seed-1', name), text);
      }
      return strictestTypeCheck(dir, ['seed-*/**/*.ts']);
    } finally {
      fs.rmSync(dir, {recursive: true, force: true});
    }
  }

  it('WT1 fires on a wire module that would run code', () => {
    expect(typeModuleViolation('w/x', WIRE)).toBeNull();
    expect(typeModuleViolation('w/x', `${WIRE}export const leaked = 1;\n`)).toMatch(/runtime code/);
  });

  it('WT2 passes real documents and fires on a wrong index', () => {
    expect(typeCheck({'w/x.ts': WIRE, 'wt2.ts': wireCheckFile('./w', 'x', ['[0,"a"]', '[1,2]'], true)})).toBe('');
    expect(typeCheck({'w/x.ts': WIRE, 'wt2.ts': wireCheckFile('./w', 'x', ['[1,"a"]'], true)})).toMatch(
      /seed-1\/wt2\.ts.*error TS2322/
    );
  });

  it('WT3 fires when the exact wire does not assign to the parse form', () => {
    expect(typeCheck({'w/x.ts': WIRE, 'wt3.ts': exactToParseFile('x')})).toBe('');
    const narrow = WIRE.replace('string | number]', 'string]');
    expect(typeCheck({'w/x.ts': narrow, 'wt3.ts': exactToParseFile('x')})).toMatch(/seed-1\/wt3\.ts.*error TS2322/);
  });

  it('WT4 fires when a decoded document re-encodes differently, or throws', () => {
    expect(roundTripViolation('[0,"a"]', JSON.parse, JSON.stringify)).toBeNull();
    expect(roundTripViolation('[0,"a"]', JSON.parse, () => '[1,"a"]')).toMatch(/re-encodes to \[1,"a"\]/);
    expect(
      roundTripViolation('[0,"a"]', JSON.parse, () => {
        throw new Error('boom');
      })
    ).toMatch(/throws boom/);
  });

  it('WT5 fires on a function module only one build writes', () => {
    expect(moduleSetViolation(['a', 't/a', 'w/a'], ['a'])).toBeNull();
    expect(moduleSetViolation(['t/a', 'w/a'], ['a'])).toMatch(/misses \[a\]/);
    expect(moduleSetViolation(['a', 'b'], ['a'])).toMatch(/adds \[b\]/);
  });

  it('WT6 fires on a different text, or a module, the second print', () => {
    expect(reprintViolation({'w/x': WIRE}, {'w/x': WIRE})).toBeNull();
    expect(reprintViolation({'w/x': WIRE}, {'w/x': WIRE.replace('[1, number]', '[2, number]')})).toMatch(/differently/);
    expect(reprintViolation({'w/x': WIRE}, {})).toMatch(/only once/);
  });

  it('WT7 fires on any, and on unknown the source never wrote, in either form', () => {
    expect(untypedViolation({W: '{a: unknown}', WP: '{a: unknown}'}, true)).toBeNull();
    expect(untypedViolation({W: '{a: any}', WP: null}, true)).toMatch(/W_ says any/);
    expect(untypedViolation({W: '{a: unknown}', WP: '{a: any}'}, true)).toMatch(/WP_ says any/);
    expect(untypedViolation({W: '{a: unknown}', WP: null}, false)).toMatch(/W_ says unknown/);
    expect(untypedViolation({W: '{a: string}', WP: '{a: unknown}'}, false)).toMatch(/WP_ says unknown/);
  });

  it('WT8 fires on a wrong no-parse-form mark, in both directions', () => {
    expect(markViolation('overlap', false)).toBeNull();
    expect(markViolation(undefined, true)).toBeNull();
    expect(markViolation('overlap', true)).toMatch(/marked overlap/);
    expect(markViolation(undefined, false)).toMatch(/unmarked/);
  });

  it('the envelope count reads each top level arm payload', () => {
    expect(envelopePayloads("[0, string[]] | [1, [boolean, number]] | [-1, {a: '] | ['}]")).toEqual([
      'string[]',
      '[boolean, number]',
      "{a: '] | ['}",
    ]);
    expect(envelopePayloads('string | number')).toEqual([]);
    // An escaped quote stays inside its literal, and an unclosed one ends the text instead of looping.
    expect(envelopePayloads("[0, 'it\\'s | ['] | [1, number]")).toEqual(["'it\\'s | ['", 'number']);
    expect(envelopePayloads("[0, 'open")).toEqual([]);
  });

  describe('static rules', () => {
    const STATIC = `import type {T_a} from './t/a.ts';\nexport function __rt_Eq2V_a(v: T_a): boolean{return typeof v === 'string'}\n`;
    const staticCheck = (source: string, name = 'Eq2V_a.ts'): string[] => {
      const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-typed-emit-static-'));
      try {
        fs.mkdirSync(path.join(dir, 't'));
        fs.mkdirSync(path.join(dir, 'pf', '_rt'), {recursive: true});
        fs.writeFileSync(path.join(dir, 't', 'a.ts'), 'export type T_a = string;\n');
        fs.writeFileSync(path.join(dir, name), source);
        return staticModuleViolations([path.join(dir, name)]);
      } finally {
        fs.rmSync(dir, {recursive: true, force: true});
      }
    };

    it('SE1 holds on a typed static module and fires on any, unknown and a cast', () => {
      expect(staticCheck(STATIC)).toEqual([]);
      expect(staticCheck(STATIC.replace('v: T_a', 'v: any')).join()).toMatch(/any keyword/);
      expect(staticCheck(STATIC.replace('v: T_a', 'v: unknown')).join()).toMatch(/unknown keyword/);
      expect(staticCheck(STATIC.replace("typeof v === 'string'", '(v as string).length > 0')).join()).toMatch(/cast outside/);
    });

    it('SE1 takes a try in a pure fn helper only', () => {
      const helper =
        "export const __rt_pf: (value: string) => boolean = (function () {return function _re(value: string): boolean {try {new RegExp(value, 'u'); return true;} catch {return false;}};})();\n";
      expect(staticCheck(helper, path.join('pf', '_rt', 'a.ts'))).toEqual([]);
      expect(staticCheck(helper).join()).toMatch(/try statement/);
    });

    it('SE2 fires on a flipped verdict', () => {
      const trusted = (value: unknown) => value === 1;
      expect(staticVerdictViolation(trusted, trusted, [1, 2])).toBeNull();
      expect(staticVerdictViolation((value) => !trusted(value), trusted, [1])).toMatch(/static validator says false/);
    });

    it('SE4 fires on a different error list', () => {
      const trusted = (value: unknown) => (value === 1 ? [] : [{path: [], expected: 'number'}]);
      expect(errorsViolation(trusted, trusted, [1, 'x'])).toBeNull();
      expect(errorsViolation(() => [], trusted, ['x'])).toMatch(/static errors \[\]/);
    });

    it('SE5 fires on a different document, or a throw', () => {
      expect(documentViolation(JSON.stringify, JSON.stringify, [{a: 1}])).toBeNull();
      expect(documentViolation(() => '{"b":1}', JSON.stringify, [{a: 1}])).toMatch(/static document \{"b":1\}/);
      // a static `{i, v}` envelope is the `[index, payload]` other builds write
      expect(
        documentViolation(
          () => '{"x":{"i":"1","v":"a"}}',
          () => '{"x":[1,"a"]}',
          [{}]
        )
      ).toBeNull();
      expect(
        documentViolation(
          () => '{"x":{"i":"0","v":"a"}}',
          () => '{"x":[1,"a"]}',
          [{}]
        )
      ).toMatch(/static document/);
      // Key order is not data: required keys first (static) and sorted keys (the other modes) are the same document.
      expect(
        documentViolation(
          () => '{"z":{"b":1,"a":2},"a":0}',
          () => '{"a":0,"z":{"a":2,"b":1}}',
          [{}]
        )
      ).toBeNull();
      expect(
        documentViolation(
          () => {
            throw new Error('boom');
          },
          JSON.stringify,
          [1]
        )
      ).toMatch(/throws boom/);
    });

    it('SE6 fires on a wrong union index in the document, both halves', () => {
      const encode = (value: unknown) => JSON.stringify(typeof value === 'string' ? [0, value] : [1, value]);
      const decode = (json: string) => (JSON.parse(json) as [number, unknown])[1];
      const wrongIndex = (value: unknown) => encode(value).replace('[0,', '[1,');
      expect(staticRoundTripViolation('[0,"a"]', {jsonEncode: encode, jsonDecode: decode})).toBeNull();
      expect(staticRoundTripViolation('[0,"a"]', {jsonEncode: wrongIndex, jsonDecode: decode})).toMatch(
        /re-encodes to \[1,"a"\]/
      );
      const validate = (value: unknown) => typeof value === 'string';
      const strict = (json: string) => {
        const [index, value] = JSON.parse(json) as [number, unknown];
        if (index !== (typeof value === 'string' ? 0 : 1)) throw new TypeError('wrong index');
        return value;
      };
      expect(decodeVerdictViolation({validate, jsonDecode: strict}, {validate, jsonDecode: strict}, ['[1,"a"]'])).toBeNull();
      expect(decodeVerdictViolation({validate, jsonDecode: decode}, {validate, jsonDecode: strict}, ['[1,"a"]'])).toMatch(
        /says true, emitMode both says false/
      );
    });

    it('SE7 and SE8 fire on a changed module, or one printed once', () => {
      expect(samePrintViolation('ts', {a: 'x'}, {a: 'x'})).toBeNull();
      expect(samePrintViolation('ts', {a: 'x'}, {a: 'y'})).toMatch(/ts a prints differently/);
      expect(samePrintViolation('static', {a: 'x'}, {})).toMatch(/one of two prints/);
    });

    it('SE9 fires on a marked type that builds and an unmarked one that is refused', () => {
      expect(staticMarkViolation([], [])).toBeNull();
      expect(
        staticMarkViolation(['classInstance', 'overlap'], ['static-data-class-instance', 'static-data-union-overlap'])
      ).toBeNull();
      expect(staticMarkViolation(['untyped'], [])).toMatch(/marked untyped, but the static build reports \[\]/);
      expect(staticMarkViolation([], ['static-data-union-overlap'])).toMatch(/unmarked/);
      expect(staticMarkViolation(['tupleLayout'], ['static-data-tuple-layout', 'internal-error'])).toMatch(
        /also reports internal-error/
      );
    });

    it('the static refusal marks follow the shapes a static build refuses', () => {
      const of = (root: TypeShape, decls: GeneratedType['decls'] = []) => staticRefusals({decls, root});
      const date: TypeShape = {kind: 'date'};
      expect(of({kind: 'object', props: [{name: 'a', optional: false, readonly: false, method: false, shape: date}]})).toEqual(
        []
      );
      expect(
        of({kind: 'union', members: [{kind: 'unknown'}, {kind: 'ref', name: 'C'}]}, [{kind: 'class', name: 'C', props: []}])
      ).toEqual(['untyped']);
      expect(of({kind: 'ref', name: 'C'}, [{kind: 'class', name: 'C', props: []}])).toEqual(['classInstance']);
      expect(of({kind: 'tuple', elems: [date], optional: 1})).toEqual(['tupleLayout']);
      expect(of({kind: 'tuple', elems: [date], rest: date})).toEqual([]);
      expect(
        of({
          kind: 'union',
          members: [
            {kind: 'array', elem: date},
            {kind: 'array', elem: {kind: 'bigint'}},
          ],
        })
      ).toEqual(['overlap']);
      const tagged = (tag: string, at: TypeShape): TypeShape => ({
        kind: 'object',
        props: [
          {name: 'kind', optional: false, readonly: false, method: false, shape: {kind: 'literal', value: tag}},
          {name: 'at', optional: false, readonly: false, method: false, shape: at},
        ],
      });
      expect(of({kind: 'union', members: [tagged('a', date), tagged('b', date)]})).toEqual([]);
      expect(of({kind: 'union', members: [tagged('a', date), tagged('b', {kind: 'bigint'})]})).toEqual(['overlap']);
    });
  });
});
