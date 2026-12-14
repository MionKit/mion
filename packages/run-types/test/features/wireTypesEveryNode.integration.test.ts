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
import {treeRows} from './wireTypesTree.rows.ts';

const PACKAGE_ROOT = path.resolve(__dirname, '../..');

// Kinds no row covers, each with its reason. A kind missing from both the rows and this list fails the contract.
const NO_ROW: Partial<Record<keyof typeof RunTypeKind, string>> = {
  ref: 'not a node: a pointer the cache resolves',
  never: 'holds no value',
  enumMember: 'only inside an enum: the enum node holds its values',
  symbol: 'not JSON data, left out of every wire',
  regexp: 'not JSON data, left out of every wire',
  method: 'not data, left out of every wire',
  callSignature: 'not data, left out of every wire',
  function: 'not data, left out of every wire',
  parameter: 'only inside a function, never on a wire',
  promise: 'not data, left out of every wire',
  typeParameter: 'resolved before the wire, never a node of it',
  infer: 'resolved before the wire, never a node of it',
  // Covered by the groups still to come.
  property: 'others group',
  intersection: 'others group',
  rest: 'others group',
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
    lines.push(
      `import type {W_${id}} from './gen/plain/types/w/${id}.ts';`,
      `import type {C_${id}} from './gen/plain/types/c/${id}.ts';`
    );
    const texts = row.texts();
    texts.clone.forEach((cloneText, sampleIndex) => {
      lines.push(
        `// ${row.name}`,
        `export const w${rowIndex}_${sampleIndex}: W_${id} = ${cloneText};`,
        `export const c${rowIndex}_${sampleIndex}: C_${id} = ${texts.compact[sampleIndex]};`
      );
    });
  });
  return lines.join('\n') + '\n';
}

/** Compiles the rows modules into `<dir>/gen/<name>` as typed modules. **/
function compileRows(dir: string, name: string, include: string[], args: string[]): void {
  const tsconfig = {
    extends: path.join(PACKAGE_ROOT, 'tsconfig.json'),
    compilerOptions: {noEmit: true, rootDir: PACKAGE_ROOT, typeRoots: [path.resolve(PACKAGE_ROOT, '../../node_modules/@types')]},
    include,
  };
  const tsconfigPath = path.join(dir, `tsconfig.${name}.json`);
  fs.writeFileSync(tsconfigPath, JSON.stringify(tsconfig));
  const genDir = path.join(dir, 'gen', name);
  const compile = spawnSync(
    BIN,
    ['compile', '--tsconfig', tsconfigPath, '--emit-mode', 'ts', '--only-data-types=false', '--gen-dir', genDir, ...args],
    {cwd: PACKAGE_ROOT, encoding: 'utf8'}
  );
  expect(compile.status, compile.stderr).toBe(0);
}

describe('wire types match the wire on every node kind', () => {
  it('every node kind holding data has a row', () => {
    const kinds = new Set<unknown>();
    const seen = new Set<RunType>();
    for (const row of [...wireRows, ...treeRows, ...looseWireRows])
      collectKinds(getRTUtils().getRunType(row.ids[0]) as RunType, kinds, seen);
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
      const rowsModule = path.join(__dirname, 'wireTypesEveryNode.rows.ts');
      const treeModule = path.join(__dirname, 'wireTypesTree.rows.ts');
      compileRows(dir, 'plain', [rowsModule, treeModule, path.join(__dirname, 'wireTypesEveryNodeJs.rows.ts')], []);
      // Only for its typed modules: the scriptc target refuses the Node-only rows.
      compileRows(dir, 'scriptc', [rowsModule, treeModule], ['--target', 'scriptc']);
      const genDir = path.join(dir, 'gen/plain');
      // A noop encoder writes the value itself, so its type prints no W_ or C_: its samples must pass through as they are.
      const allRows = [...wireRows, ...treeRows, ...looseWireRows];
      const hasWireType = (row: WireRow) => fs.existsSync(path.join(genDir, 'types/w', `${row.ids[0]}.ts`));
      for (const row of allRows.filter((item) => !hasWireType(item))) {
        for (const value of [...row.cloneResults(), ...row.compactResults()])
          expect(value.prepared === value.input, row.name).toBe(true);
      }
      const typedRows = allRows.filter(hasWireType);
      expect(typedRows.length).toBeGreaterThan(0);
      fs.writeFileSync(path.join(dir, 'wireCheck.ts'), wireCheckModule(typedRows));
      const output = strictestTypeCheck(dir, ['wireCheck.ts', 'gen/*/types/**/*.ts']);
      // The check file and the generated modules must pass: they pull in run-types' own src, checked elsewhere.
      const errors = output
        .split(/\n(?=\S)/)
        .filter((error) => error.trim() && !/^(?!wireCheck\.ts|gen\/)\S+\.ts\(\d+,\d+\): /.test(error));
      expect(errors.join('\n')).toBe('');
    } finally {
      fs.rmSync(dir, {recursive: true, force: true});
    }
  });
});
