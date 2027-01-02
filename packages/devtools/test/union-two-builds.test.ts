// A client and a server built apart read each other's JSON, whatever each build loaded or encoded first.
// Each build runs in its own Node process: in one process they share functions by type id, which hides a difference.
import {afterAll, beforeAll, describe, expect, it} from 'vitest';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {execFileSync} from 'node:child_process';
import {hasBinary} from './helpers/inline.ts';
import {runCli} from './helpers/cliCrash.ts';

const TSCONFIG = JSON.stringify({
  compilerOptions: {
    target: 'ES2022',
    module: 'NodeNext',
    moduleResolution: 'NodeNext',
    strict: true,
    rootDir: 'src',
    outDir: 'dist',
    types: [],
  },
  // One entry file: what it imports first decides the load order.
  files: ['src/main.ts'],
});

interface Exchange {
  files: Record<string, string>;
  /** What the second build does before anything else. */
  first: string;
  imports: string;
  /** Type and value of each exchange, as source. */
  rows: [type: string, value: string][];
  /** Keyed JSON follows the order each build met the keys in: only compact writes the same text. */
  keysReordered?: true;
}

const SHARED = `import type {Item as A} from './a.js';
import type {Item as B} from './b.js';
export type {A, B};
export type L = A[] | B[];
export type U = A | B;
`;
const sameName = (member: string, value: string): Exchange => ({
  files: {
    'a.ts': 'export interface Item {at: Date}\n',
    'b.ts': `export interface Item {${member}}\n`,
    'shared.ts': SHARED,
  },
  first: "import type {Item} from './b.js';\nexport type Used = Item;\n",
  imports: "import type {L, U} from './shared.js';\n",
  rows: [
    ['L', '[{at: new Date(0)}]'],
    ['L', `[${value}]`],
    ['U', '{at: new Date(0)}'],
    ['U', value],
  ],
});

// The second build meets each `reordered` twin first.
const REORDERED: Record<string, [body: string, reordered: string, value: string]> = {
  Plain: ['{a: string; b: string}', '{b: string; a: string}', "{a: '1', b: '2'}"],
  Optional: [
    '{z?: string; b: string; a?: string; c: string}',
    '{c: string; a?: string; b: string; z?: string}',
    "{b: 'b', c: 'c', a: 'a'}",
  ],
  MaybeUndefined: [
    '{u: undefined; b: string; a: string | undefined; n?: never}',
    '{n?: never; a: string | undefined; b: string; u: undefined}',
    "{u: undefined, b: 'b', a: 'a'}",
  ],
  NumberLike: [
    "{'01': string; 2: string; 10: string; 1: string}",
    "{1: string; 10: string; 2: string; '01': string}",
    "{'01': 'z', 2: 'two', 10: 'ten', 1: 'one'}",
  ],
  OddNames: [
    "{'a!': string; a: string; 'a b': string; é: string; Z: string; '\"': string}",
    "{'\"': string; Z: string; é: string; 'a b': string; a: string; 'a!': string}",
    "{'a!': '1', a: '2', 'a b': '3', é: '4', Z: '5', '\"': '6'}",
  ],
  Nested: [
    '{o: {p: string; q: string}; list: {r: string; s?: string}[]}',
    '{list: {s?: string; r: string}[]; o: {q: string; p: string}}',
    "{o: {p: 'p', q: 'q'}, list: [{r: 'r', s: 's'}, {r: 'r'}]}",
  ],
  Joined: ['{c: string} & {d: string}', '{d: string} & {c: string}', "{c: 'c', d: 'd'}"],
  Params: ['[{e: string; f: string}, number]', '[{f: string; e: string}, number]', "[{e: 'e', f: 'f'}, 1]"],
  Merged: ['{x: string; y: string} | {y: string; w: Date}', '{w: Date; y: string} | {y: string; x: string}', "{x: 'x', y: 'y'}"],
  Kinds: [
    "{k: 'p'; t: string; s: string} | {k: 'q'; t: bigint}",
    "{t: bigint; k: 'q'} | {s: string; t: string; k: 'p'}",
    "{k: 'p', t: '5', s: 's'}",
  ],
  Narrower: ['{a?: unknown} | {c: number; a: Date}', '{a: Date; c: number} | {a?: unknown}', '{c: 1, a: new Date(0)}'],
  Deeper: [
    '{p: {x: {id: string}; y: {id: string}}} | {p: {x: {id: string; e?: string}; y: {id: string; f?: string}}}',
    '{p: {y: {f?: string; id: string}; x: {e?: string; id: string}}} | {p: {y: {id: string}; x: {id: string}}}',
    "{p: {x: {id: 'x'}, y: {id: 'y', f: 'f'}}}",
  ],
  KeepsKeys: [
    '{b: string; a: string; [key: string]: string}',
    '{[key: string]: string; a: string; b: string}',
    "{b: 'b', a: 'a', c: 'c'}",
  ],
};
const REORDERED_NAMES = [...Object.keys(REORDERED), 'Shop'];
const reordered: Exchange = {
  files: {
    'shared.ts':
      Object.entries(REORDERED)
        .map(([name, [body]]) => `export type ${name} = ${body};\n`)
        .join('') + 'export class Shop {b = 0; a = new Date(0); c?: string}\n',
    'reordered.ts':
      Object.entries(REORDERED)
        .map(([name, [, body]]) => `export type ${name} = ${body};\n`)
        .join('') + 'export class Shop {c?: string; a = new Date(0); b = 0}\n',
  },
  first: `import type * as Other from './reordered.js';
export const early = [${REORDERED_NAMES.map((name) => `createJsonEncoderFn<Other.${name}>()`).join(', ')}];
import type * as Shared from './shared.js';
import {getRunTypeId} from '@mionjs/run-types';
const ids = [${REORDERED_NAMES.map(
    (name) =>
      `['${name}', getRunTypeId<Other.${name}>(), getRunTypeId<Shared.${name}>(), getRunTypeId(null as unknown as Shared.${name})]`
  ).join(', ')}];
for (const [name, ...same] of ids) if (new Set(same).size > 1) throw new Error(name + ' has the ids ' + same);
`,
  imports: `import {Shop, ${Object.keys(REORDERED)
    .map((name) => `type ${name}`)
    .join(', ')}} from './shared.js';
`,
  rows: [
    ...Object.entries(REORDERED).map(([name, [, , value]]): [string, string] => [name, value]),
    ['Merged', "{y: 'y', w: new Date(0)}"],
    ['Kinds', "{k: 'q', t: 5n}"],
    ['Shop', 'new Shop()'],
  ],
  keysReordered: true,
};

const exchanges: Record<string, Exchange> = {
  'types whose keys are written in another order': reordered,
  'two types of one name, told apart by JSON': sameName('qty: bigint', '{qty: 5n}'),
  'two types of one name, one of them read silently as the other': sameName('at: string', "{at: 'hello'}"),
  'a recursive union, one of its members encoded first': {
    files: {
      'shared.ts': `export interface A {next?: U; a: Date}
export interface B {next?: U; a: string; z: Date}
export type U = A | B;
`,
    },
    first: 'export const early = createJsonEncoderFn<B>();\n',
    imports: "import type {U, B} from './shared.js';\nexport type Named = B;\n",
    rows: [
      ['U', '{a: new Date(0)}'],
      ['U', "{a: 'text', z: new Date(0), next: {a: new Date(5)}}"],
    ],
  },
  'unions of plain values, tuples and classes': {
    files: {
      'shared.ts': `export class Shop {opened = new Date(0)}
export class Bank {opened = 'early'}
export type Plain = Date | string | bigint;
export type Pair = [Date] | [string];
export type Place = Shop | Bank;
`,
    },
    first: 'export const early = createJsonEncoderFn<Bank | string>();\n',
    imports: "import {Shop, Bank, type Plain, type Pair, type Place} from './shared.js';\n",
    rows: [
      ['Plain', 'new Date(0)'],
      ['Plain', "'text'"],
      ['Plain', '5n'],
      ['Pair', '[new Date(0)]'],
      ['Pair', "['text']"],
      ['Place', 'new Shop()'],
      ['Place', 'new Bank()'],
    ],
  },
};

const STRATEGIES = ['clone', 'mutate', 'compact'] as const;

// `encode` prints one JSON text per row and strategy, `decode` prints what each text reads back as.
const mainSource = ({first, imports, rows}: Exchange, side: number): string => {
  const cells = rows.flatMap(([type, value]) =>
    STRATEGIES.map(
      (strategy) =>
        `  {value: () => (${value}) as ${type}, encode: createJsonEncoderFn<${type}>(undefined, {strategy: '${strategy}'}) as Encode, decode: createJsonDecoderFn<${type}>(undefined, {strategy: '${strategy}'}) as Decode},`
    )
  );
  return `${side ? first : ''}${imports}import {createJsonDecoderFn, createJsonEncoderFn} from '@mionjs/run-types';
declare const process: {argv: string[]};
declare const console: {log(text: string): void};
type Encode = (value: unknown) => string;
type Decode = (text: string) => unknown;
const spell = (value: unknown): unknown =>
  value instanceof Date ? 'Date ' + value.getTime()
  : typeof value === 'bigint' ? value + 'n'
  : value && typeof value === 'object' ? Object.fromEntries(Object.entries(value).map(([key, held]) => [key, spell(held)]))
  : value;
const cells = [
${cells.join('\n')}
];
const [, , job, texts] = process.argv;
if (job === 'encode') console.log(JSON.stringify(cells.map((cell) => cell.encode(cell.value()))));
if (job === 'expected') console.log(JSON.stringify(cells.map((cell) => spell(cell.value()))));
if (job === 'decode') {
  console.log(JSON.stringify((JSON.parse(texts) as string[]).map((text, i) => {
    try { return spell(cells[i].decode(text)); } catch (error) { return 'throws ' + (error as Error).message; }
  })));
}
`;
};

describe.skipIf(!hasBinary()).each(Object.entries(exchanges))('two builds of %s', (_name, exchange) => {
  let base = '';
  const mains: string[] = [];
  const run = (side: number, ...args: string[]): unknown[] =>
    JSON.parse(execFileSync(process.execPath, [mains[side], ...args], {encoding: 'utf8'}));

  beforeAll(() => {
    base = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-two-builds-'));
    for (const side of [0, 1]) {
      const dir = path.join(base, `build${side}`);
      fs.mkdirSync(path.join(dir, 'src'), {recursive: true});
      fs.mkdirSync(path.join(dir, 'node_modules/@mionjs'), {recursive: true});
      fs.symlinkSync(path.resolve(__dirname, '../../run-types'), path.join(dir, 'node_modules/@mionjs/run-types'), 'dir');
      fs.writeFileSync(path.join(dir, 'tsconfig.json'), TSCONFIG);
      fs.writeFileSync(path.join(dir, 'package.json'), JSON.stringify({name: '@acme/two-builds', private: true, type: 'module'}));
      for (const [file, source] of Object.entries({...exchange.files, 'main.ts': mainSource(exchange, side)}))
        fs.writeFileSync(path.join(dir, 'src', file), source);
      const genDir = path.join(dir, 'src/gen');
      const compiled = runCli(['compile', '--cwd', dir, '--tsconfig', 'tsconfig.json', '--gen-dir', genDir], {
        label: `union-two-builds-${side}`,
      });
      expect(compiled.status, compiled.report).toBe(0);
      mains.push(path.join(dir, 'dist/main.js'));
    }
  });
  afterAll(() => fs.rmSync(base, {recursive: true, force: true}));

  it('each writes the same JSON and reads the other’s', () => {
    const texts = [run(0, 'encode'), run(1, 'encode')] as string[][];
    const comparable = (side: string[]): unknown[] =>
      side.map((text, i) => {
        const isKeyed = STRATEGIES[i % STRATEGIES.length] !== 'compact' || text.startsWith('{');
        return exchange.keysReordered && isKeyed ? JSON.parse(text) : text;
      });
    expect(comparable(texts[1])).toEqual(comparable(texts[0]));
    const expected = run(0, 'expected');
    expect(run(1, 'decode', JSON.stringify(texts[0]))).toEqual(expected);
    expect(run(0, 'decode', JSON.stringify(texts[1]))).toEqual(expected);
  });
});
