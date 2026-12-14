// TE6 wire-shape rule: the JSON a keyed encoder writes for `T` type-checks as the typed emit's `W_<id>`, a compact
// encoder's as `C_<id>`. Each wire lands in a `.ts` file beside the typed modules, for the strictest type check.

import fs from 'node:fs';
import path from 'node:path';
import {createJsonEncoderFn} from '@mionjs/run-types';
import {generateModules, makeTypeCheckDir, openClient, writeTypedModule} from './typeFuzzHarness.ts';
import {evalEntryModules} from '../../../../devtools/test/helpers/inline.ts';
import {strictestTypeCheck} from '../../../../devtools/test/helpers/typedEmit.ts';

/** The type id an entry key names: `tx9T_zJGHSF7` → `zJGHSF7`. **/
function typeIdOfEntry(entryKey: string): string {
  const at = entryKey.indexOf('_');
  if (at < 0) throw new Error(`entry key '${entryKey}' names no type id`);
  return entryKey.slice(at + 1);
}

/** `W` the keyed wire type, `C` the compact one. **/
type WireForm = 'W' | 'C';

/** The wire type an encoder entry's module names, or null: a noop names none. **/
export function namedWireType(entryKey: string, entryModule: string | undefined, form: WireForm = 'W'): string | null {
  const name = `${form}_${typeIdOfEntry(entryKey)}`;
  return entryModule !== undefined && new RegExp(`\\b${name}\\b`).test(entryModule) ? name : null;
}

/** The wire inside a document: a root `undefined` / `void` encoder writes its wire inside a `[x]` envelope. **/
export function wireOfDocument(entryModule: string | undefined, text: string): string {
  return entryModule?.includes('JSON.stringify([') ? JSON.stringify((JSON.parse(text) as unknown[])[0]) : text;
}

/** A module that assigns one wire, as a JSON literal, to the entry's wire type. **/
export function wireShapeFile(entryKey: string, wire: string, form: WireForm = 'W'): string {
  const id = typeIdOfEntry(entryKey);
  const dir = form.toLowerCase();
  return `import type {${form}_${id}} from './${dir}/${id}.ts';\nexport const wire: ${form}_${id} = ${wire};\n`;
}

/** A type error in a wire file breaks TE6; any other file's error is a TE3 break. **/
export function wireShapeOracleOf(errorLine: string): 'TE3' | 'TE6' {
  return /[\\/]wire-(c-)?\d+-\d+\.ts\(/.test(errorLine) ? 'TE6' : 'TE3';
}

/** One type and its values: `values` runs once per encoder, as the mutate encoder rewrites its input. **/
export interface WireShapeCase {
  name: string;
  /** Declarations the type names, written above `type T`. **/
  decls?: string;
  type: string;
  values: () => unknown[];
  /** Wires checked as they are, besides the encoded ones: a negative control passes a wrong one. **/
  extraWires?: string[];
}

export interface WireShapeResult {
  /** Type errors and setup failures, each line led by its case name. **/
  errors: string[];
  /** Anti-vacuity count of wires type-checked. **/
  wires: number;
}

/** TE6 for hand-picked types: encodes each case's values with the keyed encoders and type-checks every wire. **/
export async function checkWireShapes(cases: readonly WireShapeCase[], target?: 'scriptc'): Promise<WireShapeResult> {
  const scriptc = target === 'scriptc';
  const client = openClient('ts', scriptc, target);
  const runDir = makeTypeCheckDir('rt-wire-shape-');
  const errors: string[] = [];
  let wires = 0;
  try {
    for (const [index, wireCase] of cases.entries()) {
      const caseDir = path.join(runDir, `case-${index}`);
      const fixture = [
        `import {createJsonEncoderFn} from '@mionjs/run-types';`,
        wireCase.decls ?? '',
        `type T = ${wireCase.type};`,
        `createJsonEncoderFn<T>();`,
        // scriptc refuses `strategy: 'mutate'` by design.
        scriptc ? '' : `createJsonEncoderFn<T>(undefined, {strategy: 'mutate'});`,
      ].join('\n');
      const {modules, errors: buildErrors} = await generateModules(client, fixture);
      if (buildErrors.length > 0) {
        errors.push(`${wireCase.name}: ${buildErrors.map((error) => error.code).join(', ')}`);
        continue;
      }
      const stripped: Record<string, string> = {};
      for (const [name, code] of Object.entries(modules)) {
        const js = writeTypedModule(caseDir, name, code);
        if (js !== null) stripped[name] = js;
      }
      const tuples = evalEntryModules(stripped);
      const encoders = ['jeCL', 'jeMU'].flatMap((tag) => {
        const key = Object.keys(modules).find((name) => modules[name]!.includes(`familyTag:'${tag}'`));
        return key ? [{key, encode: createJsonEncoderFn(undefined, undefined, tuples[key] as never)}] : [];
      });
      const encodeKey = encoders[0]?.key;
      if (!encodeKey || !namedWireType(encodeKey, modules[encodeKey])) {
        errors.push(`${wireCase.name}: the encoder names no W_ type`);
        continue;
      }
      const texts = [...(wireCase.extraWires ?? [])];
      for (const {key, encode} of encoders)
        for (const value of wireCase.values()) {
          try {
            const wire = encode(value as never);
            if (typeof wire === 'string') texts.push(wire);
          } catch (err) {
            errors.push(`${wireCase.name}: ${key} threw ${err instanceof Error ? err.message : String(err)}`);
          }
        }
      for (const [k, text] of texts.entries()) {
        fs.writeFileSync(
          path.join(caseDir, `wire-0-${k}.ts`),
          wireShapeFile(encodeKey, wireOfDocument(modules[encodeKey], text))
        );
        wires++;
      }
    }
    const output = strictestTypeCheck(runDir, ['case-*/**/*.ts']);
    for (const line of output.split('\n').filter((entry) => /error TS\d+/.test(entry))) {
      const index = Number(/case-(\d+)/.exec(line)?.[1] ?? -1);
      errors.push(`${cases[index]?.name ?? '?'}: ${line}`);
    }
    return {errors, wires};
  } finally {
    client.close();
    fs.rmSync(runDir, {recursive: true, force: true});
  }
}
