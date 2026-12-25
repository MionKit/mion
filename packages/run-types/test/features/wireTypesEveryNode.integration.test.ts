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
import {allWireRows} from './wireTypesEveryNodeJs.rows.ts';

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
  'class with its own serialize handler': 'a type can not see a serializer registered in code, so JSONShape spells the props',
  'class whose wire type is wider than its serialize return':
    'a type can not see a serializer registered in code, so JSONShape spells the props',
};

// Rows whose JSONShape<T> is wider than W_, each with its reason: W_ must still fit inside it.
const SHAPE_WIDER: Record<string, string> = {
  'tuple with optional slots': 'JSONShape spells both tuple wires: a type can not see the fixedTuples build option',
  'tuple with a rest': 'JSONShape spells both tuple wires: a type can not see the fixedTuples build option',
  'required unknown prop in a union member': 'JSONShape adds the paired union arms: a type can not tell what unknown holds',
  'recursive prop holding undefined in a union': 'JSONShape widens to unknown past its depth budget, which W_ is not',
  // A type can not tell an object type from a named class, so JSONShape adds the paired wire a class could make.
  'discriminated object union': 'a type can not tell an object member from a named class, which may be paired',
  'object union with no tag': 'a type can not tell an object member from a named class, which may be paired',
  'merged prop that sub-wraps': 'a type can not tell an object member from a named class, which may be paired',
  'colliding union inside an object union': 'a type can not tell an object member from a named class, which may be paired',
  'a pair-shaped tuple and a string as one merged prop':
    'a type can not tell an object member from a named class, which may be paired',
  'an array of a class beside a string array': 'a type can not tell an object member from a named class, which may be paired',
  'a merged prop holding a class array or a string array':
    'a type can not tell an object member from a named class, which may be paired',
  'an array of an indexed class beside a string array':
    'a type can not tell an object member from a named class, which may be paired',
  'an indexed class beside a record': 'a type can not tell an object member from a named class, which may be paired',
  'a merged prop holding its own union beside a Date': 'JSONShape widens to unknown past its depth budget, which W_ is not',
  'two unions that hold each other, each beside a Date': 'JSONShape widens to unknown past its depth budget, which W_ is not',
  'a merged prop holding its own union or null beside a Date':
    'JSONShape widens to unknown past its depth budget, which W_ is not',
};

// Rows whose JSONShape<T> is normalized too: Norm reads a tuple member spelled like a pair (`[0, string]`) as one.
const NORM_BOTH: Record<string, string> = {
  'a tuple spelled like an index pair in a colliding union': 'W_ spells the tuple `[0, string]`, which Norm widens',
  'a tuple spelled like an index pair in a union with no collision': 'W_ spells the tuple `[0, string]`, which Norm widens',
};

// The arm index of a paired union member is a literal in W_ and `number` in JSONShape: a type can not read member order.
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
          : row.name in NORM_BOTH
            ? `export const s${rowIndex}: Same<Norm<JSONShape<T_${id}>>, Norm<W_${id}>> = true; // ${row.name}`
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
    for (const row of allWireRows) collectKinds(getRTUtils().getRunType(row.ids[0]) as RunType, kinds, seen);
    const missing = Object.entries(RunTypeKind)
      .filter(([name, kind]) => !kinds.has(kind) && !(name in NO_ROW))
      .map(([name]) => name);
    const listedButCovered = Object.keys(NO_ROW).filter((name) => kinds.has(RunTypeKind[name as keyof typeof RunTypeKind]));
    expect({missing, listedButCovered}).toEqual({missing: [], listedButCovered: []});
  });

  // The plain typed build keeps the rows' ids (scriptc salts them); the wire type printer reads no target.
  // The strict scriptc lane builds and runs wireTypesEveryNode.test.ts natively.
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
      // A stated wire type's own W_ module prints with no C_: only a type with both is a typed row.
      const hasWireType = (row: WireRow) =>
        ['w', 'c'].every((dir) => fs.existsSync(path.join(genDir, 'types', dir, `${row.ids[0]}.ts`)));
      for (const row of allWireRows.filter((item) => !hasWireType(item))) {
        for (const value of [...row.cloneResults(), ...row.compactResults()])
          expect(value.prepared === value.input, row.name).toBe(true);
      }
      const typedRows = allWireRows.filter(hasWireType);
      expect(typedRows.length).toBeGreaterThan(0);
      // A scriptc restore types its input as the W_ / C_ the texts check against, or never reads it; plain types none.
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
      // scriptc registers the handler at build time: the wire type is the W its registration states.
      const scriptcTypes = path.join(dir, 'gen/scriptc/types/t');
      const statedWires = {Price: 'string', Coin: '{value: number; unit: string}', Stamp: '{at: string; note?: string}'};
      const serializerCheck = Object.entries(statedWires).flatMap(([className, wire]) => {
        const classFile = fs
          .readdirSync(scriptcTypes)
          .find((file) => fs.readFileSync(path.join(scriptcTypes, file), 'utf8').includes(`/** ${className} */`));
        expect(classFile, className).toBeDefined();
        const classId = path.basename(classFile as string, '.ts');
        return [
          `import type {W_${classId}} from './gen/scriptc/types/w/${classId}.ts';`,
          `import type {C_${classId}} from './gen/scriptc/types/c/${classId}.ts';`,
          `export const wire${className}: Same<Norm<W_${classId}>, ${wire}> = true;`,
          `export const compact${className}: Same<Norm<C_${classId}>, ${wire}> = true;`,
        ];
      });
      // A noop row with a T_ module but no W_ / C_: tsc types its samples as T, the encoder hands them back and the JSON
      // copy deep equals them, so its text is a T.
      const hasType = (row: WireRow) => fs.existsSync(path.join(genDir, 'types/t', `${row.ids[0]}.ts`));
      const noopTyped = allWireRows.filter((row) => !hasWireType(row) && hasType(row));
      expect(noopTyped.length).toBeGreaterThan(0);
      const noopCheck = noopTyped.flatMap(noopCheckLines);
      fs.writeFileSync(
        path.join(dir, 'wireCheck.ts'),
        [wireCheckModule(typedRows, shapeImport), ...serializerCheck, ...noopCheck, ''].join('\n')
      );
      const output = strictestTypeCheck(dir, ['wireCheck.ts', 'gen/*/types/**/*.ts']);
      // The check file and the generated modules must pass: they pull in run-types' own src, checked elsewhere.
      const errors = output
        .split(/\n(?=\S)/)
        .filter((error) => error.trim() && !/^(?!wireCheck\.ts|gen\/)\S+\.ts\(\d+,\d+\): /.test(error));
      expect(errors.join('\n')).toBe('');
      const unknownNames = [...Object.keys(NO_SHAPE_CHECK), ...Object.keys(SHAPE_WIDER)].filter(
        (name) => !typedRows.some((row) => row.name === name)
      );
      expect(unknownNames).toEqual([]);
    } finally {
      fs.rmSync(dir, {recursive: true, force: true});
    }
  });
});
