// The TypeScript project the behaviour check compiles with the base and the head `mion`: one module per type, every
// function of the site table in it. Types come from the fuzz generator, plus a fixed list of what it never draws.

import {mkdirSync, rmSync, symlinkSync, writeFileSync} from 'node:fs';
import path from 'node:path';
import * as ts from 'typescript';
import {mixSeed, withSeededRandom} from '../core/seededRng.ts';
import {
  DATA_GEN_OPTIONS,
  FORMAT_LEAF_NAMES,
  FUZZ_FORMAT_PREAMBLE_PACKAGE,
  NONDATA_GEN_OPTIONS,
  WILD_GEN_OPTIONS,
  genType,
  isRecursive,
  renderGenerated,
  type GeneratedType,
  type GenOptions,
} from '../core/typeGen.ts';
import {ALL_SITES, renderSite, siteFactories} from '../core/fnSites.ts';
import {invalidFiles} from '../type/tsValidate.ts';

export interface CorpusType {
  id: string;
  preset: string;
  /** Absent on a fixed type: only its mock and its RunType feed it. **/
  gen?: GeneratedType;
  /** The type as source, for the report. **/
  source: string;
}

const PACKAGE_ROOT = path.resolve(import.meta.dirname, '../../..');
const TYPE_PACKAGES = path.resolve(PACKAGE_ROOT, '../../node_modules/@types');

const STRUCTURAL_GEN_OPTIONS: GenOptions = {...DATA_GEN_OPTIONS, structuralFormats: true, collidingUnions: true};

/** One round of ten types: every generator preset, and a type that holds itself in each round. **/
const PRESET_ROUND: readonly {preset: string; options: GenOptions; recursive?: true}[] = [
  {preset: 'wild', options: WILD_GEN_OPTIONS},
  {preset: 'data', options: DATA_GEN_OPTIONS},
  {preset: 'nondata', options: NONDATA_GEN_OPTIONS},
  {preset: 'structural', options: STRUCTURAL_GEN_OPTIONS},
  {preset: 'recursive', options: DATA_GEN_OPTIONS, recursive: true},
  {preset: 'wild', options: WILD_GEN_OPTIONS},
  {preset: 'data', options: DATA_GEN_OPTIONS},
  {preset: 'nondata', options: NONDATA_GEN_OPTIONS},
  {preset: 'structural', options: STRUCTURAL_GEN_OPTIONS},
  {preset: 'wild', options: WILD_GEN_OPTIONS},
];

/** Kinds the type generator has no shape for. **/
const FIXED_TYPES: Readonly<Record<string, string>> = {
  temporal:
    '{instant: Temporal.Instant; date: Temporal.PlainDate; dateTime: Temporal.PlainDateTime; monthDay: Temporal.PlainMonthDay; ' +
    'time?: Temporal.PlainTime; yearMonth: Temporal.PlainYearMonth; zoned: Temporal.ZonedDateTime; duration: Temporal.Duration}',
  temporal_root: 'Temporal.PlainDate',
  temporal_union: 'Temporal.PlainDate | Temporal.Duration | number',
  temporal_nested: 'Map<string, {at: Temporal.Instant[]}>',
  template: '{id: `user-${number}`; tag?: `${string}:${string}`; flag: `is-${boolean}`}',
  template_root: '`v${number}`',
  template_union: '`a-${number}` | `b-${string}` | 1',
  object_keyword: '{anything: object; list: object[]}',
};

const MAX_REDRAWS = 500;

function drawType(seed: number, index: number): {preset: string; gen: GeneratedType} {
  const {preset, options, recursive} = PRESET_ROUND[index % PRESET_ROUND.length];
  for (let draw = 0; draw < MAX_REDRAWS; draw++) {
    const gen = withSeededRandom(mixSeed(seed, `type/${index}`, draw), () => genType(options));
    if (!recursive || isRecursive(gen)) return {preset, gen};
  }
  throw new Error(`behaviour corpus: no ${preset} type in ${MAX_REDRAWS} draws`);
}

const fromGen = (id: string, preset: string, gen: GeneratedType): CorpusType => {
  const {decls, rootExpr} = renderGenerated(gen, FUZZ_FORMAT_PREAMBLE_PACKAGE);
  return {id, preset, gen, source: `${decls}\ntype T = ${rootExpr};`};
};

/** `count` random types, plus every format on its own and the fixed list. A type depends on the seed and its own number
 *  alone, so a longer corpus keeps the types of a shorter one. **/
export function planCorpus(seed: number, count: number): CorpusType[] {
  return [
    ...Object.entries(FIXED_TYPES).map(([name, type]): CorpusType => ({id: name, preset: 'fixed', source: `type T = ${type};`})),
    ...FORMAT_LEAF_NAMES.map((name) => fromGen(`format_${name}`, 'format', {decls: [], root: {kind: 'format', name}})),
    ...Array.from({length: count}, (_, index) => {
      const {preset, gen} = drawType(seed, index);
      return fromGen(`t${index}`, preset, gen);
    }),
  ];
}

/** What a compiled corpus module exports. **/
export interface CorpusModule {
  sites: readonly (() => unknown)[];
  runType: () => unknown;
  mock: () => unknown;
}

/** `DataOnly` writes a class that holds itself out level by level, and `--inline-mode allInternal` puts every level in one
 *  function: at the default depth of 12, three such fields give a 59 MB function that crashes V8. **/
const DATA_ONLY_DEPTH = 3;

/** `mock.seed` is a literal so the compiler draws the samples of a string pattern from it, the same on both sides. **/
export function renderCorpusModule(source: string): string {
  return `import {${siteFactories(ALL_SITES).join(', ')}, getRunType, type DataOnly as ProjectedTo} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
type DataOnly<Type> = ProjectedTo<Type, ${DATA_ONLY_DEPTH}>;
${source}
export const sites = [
${ALL_SITES.map((site) => `  () => ${renderSite(site)},`).join('\n')}
];
export const runType = () => getRunType<T>();
export const mock = () => createMockDataFn<T>(undefined, {mock: {seed: 1}});
`;
}

export const CORPUS_TSCONFIG = {
  compilerOptions: {
    strict: true,
    target: 'ES2023',
    module: 'ESNext',
    moduleResolution: 'Bundler',
    lib: ['ES2023', 'dom', 'esnext.temporal'],
    types: ['node'],
    skipLibCheck: true,
    rootDir: 'src',
  },
  include: ['src'],
};

/** Writes the project under `dir`. A drawn type TypeScript itself refuses is left out: how mion treats it is undefined. **/
export function writeCorpus(dir: string, types: readonly CorpusType[]): {kept: CorpusType[]; invalid: Map<string, string>} {
  mkdirSync(path.join(dir, 'src'), {recursive: true});
  mkdirSync(path.join(dir, 'node_modules/@mionjs'), {recursive: true});
  symlinkSync(PACKAGE_ROOT, path.join(dir, 'node_modules/@mionjs/run-types'), 'dir');
  symlinkSync(TYPE_PACKAGES, path.join(dir, 'node_modules/@types'), 'dir');
  writeFileSync(path.join(dir, 'package.json'), '{"type": "module"}\n');
  writeFileSync(path.join(dir, 'tsconfig.json'), `${JSON.stringify(CORPUS_TSCONFIG, null, 2)}\n`);
  const fileOf = ({id}: CorpusType): string => path.join(dir, 'src', `${id}.ts`);
  for (const type of types) writeFileSync(fileOf(type), renderCorpusModule(type.source));
  const {options} = ts.parseJsonConfigFileContent(CORPUS_TSCONFIG, ts.sys, dir);
  const errors = invalidFiles(types.map(fileOf), options);
  const invalid = new Map<string, string>();
  for (const type of types) {
    const error = errors.get(fileOf(type));
    if (error === undefined) continue;
    invalid.set(type.id, error);
    rmSync(fileOf(type));
  }
  return {kept: types.filter(({id}) => !invalid.has(id)), invalid};
}
