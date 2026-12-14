// Every row's clone and compact JSON text type checks as its W_ and C_ wire type, no cast, under the strictest tsconfig,
// and JSONShape<T>, the library's own spelling of the clone wire, is W_.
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
import type {WireRow} from './wireRow.ts';
import {wireRows} from './wireTypesEveryNode.rows.ts';
import {looseWireRows} from './wireTypesEveryNodeJs.rows.ts';
import {treeRows} from './wireTypesTree.rows.ts';
import {classRows} from './wireTypesClasses.rows.ts';
import {unionRows} from './wireTypesUnions.rows.ts';
import {otherRows} from './wireTypesOthers.rows.ts';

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
  promise: 'not data, left out of every wire',
  typeParameter: 'resolved before the wire, never a node of it',
  infer: 'resolved before the wire, never a node of it',
  intersection: 'resolved before the wire, never a node of it',
  rest: 'resolved before the wire, never a node of it',
};

function collectKinds(runType: RunType, kinds: Set<unknown>, seen: Set<RunType>): void {
  if (seen.has(runType)) return;
  seen.add(runType);
  kinds.add(runType.kind);
  const next = [runType.child, runType.index, runType.indexType, runType.children, runType.arguments, runType.typeArguments];
  for (const item of next.flat()) if (item) collectKinds(item, kinds, seen);
}

// Rows whose JSONShape<T> is not checked against W_, each with its reason.
const NO_SHAPE_CHECK: Record<string, string> = {
  'recursive array': 'the check itself runs past the TS instantiation depth on this type',
  'recursive index signature': 'JSONShape widens to unknown past its depth budget, which W_ is not',
  'optional prop next to a template key index': 'T_ prints the template key as string, already widened',
};

// Rows whose JSONShape<T> is wider than W_, each with its reason: W_ must still fit inside it.
const SHAPE_WIDER: Record<string, string> = {
  'tuple with optional slots': 'JSONShape spells both tuple wires: a type can not see the fixedTuples build option',
  'tuple with a rest': 'JSONShape spells both tuple wires: a type can not see the fixedTuples build option',
};

// Rows whose JSON text is not checked against W_ / C_ on Node, each with its reason.
const NO_TEXT_CHECK: Record<string, string> = {
  'class with its own serialize handler': 'Node registers the handler at run time, after the build printed the declared props',
};

// The arm index of an enveloped union is a literal in W_ and `number` in JSONShape: a type can not read member order.
const SHAPE_CHECK_PRELUDE = [
  'type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false;',
  'type Norm<W> = W extends readonly [infer I, infer V]',
  '  ? [I] extends [number] ? (number extends I ? {[K in keyof W]: Norm<W[K]>} : [I] extends [-1] ? [-1, Norm<V>] : [number, Norm<V>]) : {[K in keyof W]: Norm<W[K]>}',
  '  : W extends object ? {[K in keyof W]: Norm<W[K]>} : W;',
];

/** Each sample's clone and compact JSON text, assigned with no cast to the row's W_ and C_ wire types. **/
function wireCheckModule(rows: readonly WireRow[], shapeImport: string): string {
  const lines: string[] = [`import type {JSONShape} from '${shapeImport}';`, ...SHAPE_CHECK_PRELUDE];
  rows.forEach((row, rowIndex) => {
    if (row.name in NO_TEXT_CHECK) return;
    const id = row.ids[0];
    lines.push(
      `import type {W_${id}} from './gen/plain/types/w/${id}.ts';`,
      `import type {C_${id}} from './gen/plain/types/c/${id}.ts';`
    );
    if (!(row.name in NO_SHAPE_CHECK)) {
      lines.push(
        `import type {T_${id}} from './gen/plain/types/t/${id}.ts';`,
        row.name in SHAPE_WIDER
          ? `export const s${rowIndex}: [Norm<W_${id}>] extends [JSONShape<T_${id}>] ? true : false = true; // ${row.name}`
          : `export const s${rowIndex}: Same<JSONShape<T_${id}>, Norm<W_${id}>> = true; // ${row.name}`
      );
    }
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

/** A noop encoder's wire is its T_: each sample's JSON text, assigned with no cast to the row's T_. **/
function noopCheckLines(row: WireRow, rowIndex: number): string[] {
  const id = row.ids[0];
  const texts = row.texts();
  return [
    `// ${row.name}`,
    `import type {T_${id}} from './gen/plain/types/t/${id}.ts';`,
    ...texts.clone.map((text, index) => `export const n${rowIndex}_${index}: T_${id} = ${text};`),
    ...texts.compact.map((text, index) => `export const m${rowIndex}_${index}: T_${id} = ${text};`),
  ];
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
    for (const row of [...wireRows, ...treeRows, ...classRows, ...unionRows, ...otherRows, ...looseWireRows])
      collectKinds(getRTUtils().getRunType(row.ids[0]) as RunType, kinds, seen);
    const missing = Object.entries(RunTypeKind)
      .filter(([name, kind]) => !kinds.has(kind) && !(name in NO_ROW))
      .map(([name]) => name);
    const listedButCovered = Object.keys(NO_ROW).filter((name) => kinds.has(RunTypeKind[name as keyof typeof RunTypeKind]));
    expect({missing, listedButCovered}).toEqual({missing: [], listedButCovered: []});
  });

  // The wire type printer reads no target, while the scriptc target salts every type id: the plain typed build keeps
  // the rows' ids. The strict scriptc lane builds and runs wireTypesEveryNode.test.ts natively.
  it.skipIf(!hasBinary())('every clone and compact JSON text type checks as its wire type, and JSONShape is it', () => {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-wire-every-node-'));
    try {
      const scope = path.join(dir, 'node_modules', '@mionjs');
      fs.mkdirSync(scope, {recursive: true});
      fs.symlinkSync(PACKAGE_ROOT, path.join(scope, 'run-types'), 'dir');
      const rowsModule = path.join(__dirname, 'wireTypesEveryNode.rows.ts');
      const treeModule = path.join(__dirname, 'wireTypesTree.rows.ts');
      const classModule = path.join(__dirname, 'wireTypesClasses.rows.ts');
      const unionModule = path.join(__dirname, 'wireTypesUnions.rows.ts');
      const otherModule = path.join(__dirname, 'wireTypesOthers.rows.ts');
      compileRows(
        dir,
        'plain',
        [rowsModule, treeModule, classModule, unionModule, otherModule, path.join(__dirname, 'wireTypesEveryNodeJs.rows.ts')],
        []
      );
      // Only for its typed modules: the scriptc target refuses the Node-only rows.
      compileRows(dir, 'scriptc', [rowsModule, treeModule, classModule, unionModule, otherModule], ['--target', 'scriptc']);
      const genDir = path.join(dir, 'gen/plain');
      // A noop encoder writes the value itself, so its type prints no W_ or C_: its samples must pass through as they are.
      const allRows = [...wireRows, ...treeRows, ...classRows, ...unionRows, ...otherRows, ...looseWireRows];
      const hasWireType = (row: WireRow) => fs.existsSync(path.join(genDir, 'types/w', `${row.ids[0]}.ts`));
      for (const row of allRows.filter((item) => !hasWireType(item))) {
        for (const value of [...row.cloneResults(), ...row.compactResults()])
          expect(value.prepared === value.input, row.name).toBe(true);
      }
      const typedRows = allRows.filter(hasWireType);
      expect(typedRows.length).toBeGreaterThan(0);
      // Under scriptc each restore reads its JSON input as the same W_ / C_ the texts type check against, or never reads
      // it; the plain target types no restore input.
      const scriptcGen = path.join(dir, 'gen/scriptc/types');
      const restores = fs.readdirSync(scriptcGen).filter((file) => /^(Ky89|FFsn)_.*\.ts$/.test(file));
      expect(restores.length).toBeGreaterThan(0);
      for (const file of restores) {
        const [hash, id] = path.basename(file, '.ts').split('_');
        const text = fs.readFileSync(path.join(scriptcGen, file), 'utf8');
        const wire = `${hash === 'Ky89' ? 'W' : 'C'}_${id}`;
        expect(text.includes('isNoop:true') || text.includes(`v as ${wire}`) || text.includes('(_v: '), file).toBe(true);
      }
      // From src: the package's types entry is its build, which may be stale.
      const shapeImport = path.relative(dir, path.join(PACKAGE_ROOT, 'src/runtypes/jsonShape.ts'));
      // scriptc registers the handler at build time: the wire type is what its serialize declares to return.
      const scriptcTypes = path.join(dir, 'gen/scriptc/types/t');
      const moneyFile = fs
        .readdirSync(scriptcTypes)
        .find((file) => fs.readFileSync(path.join(scriptcTypes, file), 'utf8').includes('/** Money */'));
      expect(moneyFile).toBeDefined();
      const moneyId = path.basename(moneyFile!, '.ts');
      const serializerCheck = [
        `import type {W_${moneyId}} from './gen/scriptc/types/w/${moneyId}.ts';`,
        `import type {C_${moneyId}} from './gen/scriptc/types/c/${moneyId}.ts';`,
        `export const moneyWire: Same<W_${moneyId}, string> = true;`,
        `export const moneyCompact: Same<C_${moneyId}, string> = true;`,
      ].join('\n');
      // A noop row with no T_ module either: tsc types its samples as T, the encoder hands them back, and the JSON copy
      // deep equals them, so its text is a T.
      const hasType = (row: WireRow) => fs.existsSync(path.join(genDir, 'types/t', `${row.ids[0]}.ts`));
      const noopTyped = allRows.filter((row) => !hasWireType(row) && hasType(row));
      expect(noopTyped.length).toBeGreaterThan(0);
      const noopCheck = noopTyped.flatMap(noopCheckLines);
      fs.writeFileSync(
        path.join(dir, 'wireCheck.ts'),
        [wireCheckModule(typedRows, shapeImport), serializerCheck, ...noopCheck, ''].join('\n')
      );
      const output = strictestTypeCheck(dir, ['wireCheck.ts', 'gen/*/types/**/*.ts']);
      // The check file and the generated modules must pass: they pull in run-types' own src, checked elsewhere.
      const errors = output
        .split(/\n(?=\S)/)
        .filter((error) => error.trim() && !/^(?!wireCheck\.ts|gen\/)\S+\.ts\(\d+,\d+\): /.test(error));
      expect(errors.join('\n')).toBe('');
      const unknownNames = [...Object.keys(NO_SHAPE_CHECK), ...Object.keys(SHAPE_WIDER), ...Object.keys(NO_TEXT_CHECK)].filter(
        (name) => !typedRows.some((row) => row.name === name)
      );
      expect(unknownNames).toEqual([]);
    } finally {
      fs.rmSync(dir, {recursive: true, force: true});
    }
  });
});
