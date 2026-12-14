// Every row's clone and compact JSON text type checks as its W_ and C_ wire type, no cast, under the strictest tsconfig.
// Plus the contract: every node kind that holds data has a row.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {spawnSync} from 'node:child_process';
import {describe, expect, it} from 'vitest';
import {RunTypeKind, type RunType} from '@mionjs/run-types';
import {getRTUtils} from '@mionjs/run-types/runtime';
import {BIN, hasBinary} from '../../../devtools/test/helpers/inline.ts';
import {strictestTypeCheck} from '../../../devtools/test/helpers/typedEmit.ts';
import {wireRows, type WireRow} from './wireTypesEveryNode.rows.ts';
import {looseWireRows} from './wireTypesEveryNodeJs.rows.ts';

const PACKAGE_ROOT = path.resolve(__dirname, '../..');

// Kinds no row covers, each with its reason. A kind missing from both the rows and this list fails the contract.
const NO_ROW: Partial<Record<keyof typeof RunTypeKind, string>> = {
  ref: 'not a node: a pointer the cache resolves',
  never: 'holds no value',
  enumMember: 'only inside an enum: the enum node holds its values',
  symbol: 'not JSON data, left out of every wire',
  regexp: 'not JSON data, left out of every wire',
  method: 'not data, left out of every wire',
  methodSignature: 'not data, left out of every wire',
  callSignature: 'not data, left out of every wire',
  function: 'not data, left out of every wire',
  parameter: 'only inside a function, never on a wire',
  promise: 'not data, left out of every wire',
  typeParameter: 'resolved before the wire, never a node of it',
  infer: 'resolved before the wire, never a node of it',
  // Covered by the groups still to come.
  array: 'arrays group',
  objectLiteral: 'objects group',
  propertySignature: 'objects group',
  property: 'objects group',
  indexSignature: 'objects group',
  union: 'unions group',
  intersection: 'others group',
  tuple: 'others group',
  tupleMember: 'others group',
  rest: 'others group',
  class: 'others group',
};

function collectKinds(runType: RunType, kinds: Set<unknown>, seen: Set<RunType>): void {
  if (seen.has(runType)) return;
  seen.add(runType);
  kinds.add(runType.kind);
  const next = [runType.child, runType.index, runType.indexType, runType.children, runType.arguments, runType.typeArguments];
  for (const item of next.flat()) if (item) collectKinds(item, kinds, seen);
}

/** Each sample's clone and compact JSON text, assigned with no cast to the row's W_ and C_ wire types. **/
function wireCheckModule(rows: readonly WireRow[]): string {
  const lines: string[] = [];
  rows.forEach((row, rowIndex) => {
    const id = row.ids[0];
    lines.push(`import type {W_${id}} from './gen/types/w/${id}.ts';`, `import type {C_${id}} from './gen/types/c/${id}.ts';`);
    row.samples().forEach((sample, sampleIndex) => {
      lines.push(
        `// ${row.name}`,
        `export const w${rowIndex}_${sampleIndex}: W_${id} = ${JSON.stringify(row.clone[0](sample))};`
      );
      lines.push(`export const c${rowIndex}_${sampleIndex}: C_${id} = ${JSON.stringify(row.compact[0](sample))};`);
    });
  });
  return lines.join('\n') + '\n';
}

describe('wire types match the wire on every node kind', () => {
  it('every node kind holding data has a row', () => {
    const kinds = new Set<unknown>();
    const seen = new Set<RunType>();
    for (const row of [...wireRows, ...looseWireRows]) collectKinds(getRTUtils().getRunType(row.ids[0]) as RunType, kinds, seen);
    const missing = Object.entries(RunTypeKind)
      .filter(([name, kind]) => !kinds.has(kind) && !(name in NO_ROW))
      .map(([name]) => name);
    const listedButCovered = Object.keys(NO_ROW).filter((name) => kinds.has(RunTypeKind[name as keyof typeof RunTypeKind]));
    expect({missing, listedButCovered}).toEqual({missing: [], listedButCovered: []});
  });

  // The wire type printer reads no target, while the scriptc target salts every type id: the plain typed build keeps
  // the rows' ids. The strict scriptc lane builds and runs wireTypesEveryNode.test.ts natively.
  it.skipIf(!hasBinary())('every clone and compact JSON text type checks as its wire type', () => {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-wire-every-node-'));
    try {
      const scope = path.join(dir, 'node_modules', '@mionjs');
      fs.mkdirSync(scope, {recursive: true});
      fs.symlinkSync(PACKAGE_ROOT, path.join(scope, 'run-types'), 'dir');
      const tsconfig = {
        extends: path.join(PACKAGE_ROOT, 'tsconfig.json'),
        compilerOptions: {
          noEmit: true,
          rootDir: PACKAGE_ROOT,
          typeRoots: [path.resolve(PACKAGE_ROOT, '../../node_modules/@types')],
        },
        include: [path.join(__dirname, 'wireTypesEveryNode.rows.ts'), path.join(__dirname, 'wireTypesEveryNodeJs.rows.ts')],
      };
      fs.writeFileSync(path.join(dir, 'tsconfig.json'), JSON.stringify(tsconfig));
      const genDir = path.join(dir, 'gen');
      const compile = spawnSync(
        BIN,
        ['compile', '--tsconfig', path.join(dir, 'tsconfig.json'), '--emit-mode', 'ts', '--gen-dir', genDir],
        {cwd: PACKAGE_ROOT, encoding: 'utf8'}
      );
      expect(compile.status, compile.stderr).toBe(0);
      // A noop encoder writes the value itself, so its type prints no W_ or C_: its samples must pass through as they are.
      const allRows = [...wireRows, ...looseWireRows];
      const hasWireType = (row: WireRow) => fs.existsSync(path.join(genDir, 'types/w', `${row.ids[0]}.ts`));
      for (const row of allRows.filter((item) => !hasWireType(item)))
        for (const sample of row.samples()) {
          expect(row.clone[0](sample), row.name).toBe(sample);
          expect(row.compact[0](sample), row.name).toBe(sample);
        }
      const typedRows = allRows.filter(hasWireType);
      expect(typedRows.length).toBeGreaterThan(0);
      fs.writeFileSync(path.join(dir, 'wireCheck.ts'), wireCheckModule(typedRows));
      const output = strictestTypeCheck(dir, ['wireCheck.ts']);
      // Only the check file must pass: the modules it imports pull in run-types' own src.
      const errors = output
        .split(/\n(?=\S)/)
        .filter((error) => error.trim() && !/^(?!wireCheck\.ts)\S+\.ts\(\d+,\d+\): /.test(error));
      expect(errors.join('\n')).toBe('');
    } finally {
      fs.rmSync(dir, {recursive: true, force: true});
    }
  });
});
