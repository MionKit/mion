// `mion compile --emit-mode ts` over the REAL marker package: the TypeScript tree it writes type-checks under the
// strictest tsconfig, runs under plain node (type stripping), and strips back to exactly what emitMode both ships.
import {describe, expect, it} from 'vitest';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {execFileSync} from 'node:child_process';
import ts from 'typescript';
import {hasBinary} from './helpers/inline.ts';
import {runCli} from './helpers/cliCrash.ts';
import {stripParityViolation, stripTypeScript, strictestTypeCheck, typeModuleViolation} from './helpers/typedEmit.ts';

const register = hasBinary() ? it : it.skip;

// The models hold functions and a Promise on purpose (shared, not copied), so `onlyDataTypes` is off.
const TSCONFIG = `{
  "compilerOptions": {
    "target": "ES2022", "module": "ESNext", "moduleResolution": "Bundler", "lib": ["ES2023", "esnext.temporal", "DOM"], "types": [],
    "rootDir": "src", "outDir": "dist", "strict": true, "skipLibCheck": true,
    "allowImportingTsExtensions": true, "rewriteRelativeImportExtensions": true,
    "plugins": [{"name": "mion", "onlyDataTypes": false}]
  },
  "include": ["src"]
}
`;

const MODELS_TS = `export interface Address {street: string; zip: number; tags?: string[]; RTUtils?: string}
export interface Loud {text: string}
declare const brand: unique symbol;
export type UserId = string & {readonly [brand]: 'UserId'};
export class Account {
  id: number;
  opened: Date;
  constructor(id: number, opened: Date) {
    this.id = id;
    this.opened = opened;
  }
  close(): void {}
}
export class Pinned {
  id = 0;
  private secret = 'x';
  read(): string {
    return this.secret;
  }
}
export class Runner {
  id = 0;
  run = (times = 3): number => times;
}
export const mark: unique symbol = Symbol('mark');
export type Role = 'admin' | 'user';
export interface User {
  id: number;
  name: string;
  email?: string;
  createdAt: Date;
  address: Address;
  roles: Role[];
  meta: Record<string, number>;
  lookup: Map<string, Address>;
  big: bigint;
  account: Account;
  greet(): string;
}
export type Shape = {kind: 'circle'; r: number} | {kind: 'square'; side: number};
export interface TreeNode {value: string; children: TreeNode[]}
export interface NonDataHolder {
  id: number;
  readonly locked?: string;
  note?: string;
  onDone: () => void;
  pending?: Promise<string>;
  tag?: symbol;
}
export interface Tagged {tag: symbol; id: string; more?: symbol}
export interface Hidden extends Error {id?: string}
export interface HiddenSymbol {a: string; /** @nonEnumerable */ s?: symbol}
export type Json = string | Json[] | {[key: string]: Json};
export interface Author {name: string; books: Book[]}
export interface Book {title: string; author?: Author}
export interface Maybe {self: Maybe | undefined}
export type Slots = [string, Slots | null, Slots?];
export type Rest = [number, ...Rest[]];
export type Expr = {k: 'lit'; v: number} | {k: 'add'; l: Expr; r: Expr};
// Node strips types, and only a declared enum is one.
export declare enum Plan {Free = 'free', Paid = 'pa\\'id'}
export declare enum Level {Low = 1, High = 5}
`;

const mocksItself = (type: string) => `createValidateFn<${type}>()(createMockDataFn<${type}>()({mock: {seed: 1}}))`;
const LIST_TYPES = [
  'string[]',
  'number[][]',
  '[string, number]',
  'readonly [string, readonly number[]]',
  '[]',
  '[number, string?]',
  '[number, ...string[]]',
  '[number, string?, ...boolean[]]',
  'readonly [number, ...string[]]',
  '[boolean, ...string[], number]',
  '[number, [never]?]',
  'readonly [number, {x: never}?, boolean?]',
  '{a: string; b?: number}',
  '{readonly a?: string; readonly b: {c?: string}}',
  '{readonly [k: string]: string}',
  '{readonly a?: string; readonly [k: `id-${number}`]: string}',
  '{n: number; o?: boolean; [k: `id-${number}`]: string}',
  '{n: number; readonly [k: `id-${number}`]: string}',
  '{a: number; [k: string]: number}',
  '{key0?: string; [k: string]: any}',
  '{key0: "lit"; [k: string]: string}',
  '{[k: number]: string}',
  '{0: "x"; [k: number]: string}',
  '{[k: symbol]: string}',
  '{[k: string]: string; [k: symbol]: number}',
  '{[k: `id-${number}`]: string}',
  '{"id-1": string; [k: `id-${number}`]: string}',
  '{"a-b": string; 1: number; toString: string; "q\'": string}',
  '{a: string; greet(): void; b: number}',
  '{greet(): void; a: string; [k: string]: any}',
  '{greet(): void; [k: `a${number}`]: string}',
  '{["__proto__"]?: {x: number}; a: string}',
  '{a: number; b?: never; c: number}',
  '{t: [number, string?]; r: [number, ...string[]]}',
  'Record<string, {a?: string}>',
  'Record<string, Record<string, string[]>>',
  '{r: Record<string, never>; a: string}',
  '{a: string; [Symbol.toStringTag]?: string; b: string}',
  "Pick<import('./models.ts').Tagged, 'id' | 'tag' | 'more'>",
  "import('./models.ts').Hidden",
  "import('./models.ts').HiddenSymbol",
];
const PETS = "{kind: 'cat'; lives: number} | {kind: 'dog'; name?: string}";
const UNION_TYPES = [
  'string | number',
  'boolean | bigint | null | undefined',
  "'a' | 'b' | 3 | true | null",
  '`id-${number}` | number',
  "import('./models.ts').Plan | number",
  "import('./models.ts').Level | {level: import('./models.ts').Level.High}",
  PETS,
  `{pet: ${PETS}; other?: ${PETS}}`,
  `(${PETS})[]`,
  `[${PETS}, (${PETS})?]`,
  `Record<string, ${PETS}>`,
  '{ok: true; value: number} | {ok: false; error: string}',
  '{a: string} | {a: string; b: number} | {a: string; c?: boolean}',
  'string[] | (number | null)[] | null',
  'readonly string[] | {readonly a: number} | readonly [string, number?]',
  '[number, string] | Record<string, number> | boolean',
  '{a: string} | {[k: string]: number}',
  '{id: number; [k: string]: string | number}',
  '{id: string | number; [k: string]: string | number}',
  '{id: number; readonly [k: string]: string | number}',
  '{id: number; [k: string]: string | number}[]',
  '{a: string} & ({b: number} | {c: number})',
  'string | symbol',
  '{p: {b: string} | {c: number; go(): void}; q?: number | null}',
  '{a: never} | string',
];
const TEXT_TYPES = [
  'Uppercase<string>',
  "import('@mionjs/run-types').DataOnly<Uppercase<string>>",
  '{code: Uppercase<string>; at: Date; by: Record<Lowercase<string>, number>}',
  '`x-${BrandedId}`',
  '`x-${number & Mark}`',
  "`x-${('a' & Mark) | (5 & Mark)}`",
  '{id?: Partial<BrandedId>; list: Readonly<number & Mark>[]}',
  'Partial<TF.Email>',
];
const LOOP_TYPES = ['TreeNode', 'Json', 'Author', 'Book', 'Maybe', 'Slots', 'Rest', 'Expr'].map(
  (name) => `import('./models.ts').${name}`
);
const CLASS_TYPES = [
  'Date',
  '{at: Date; left?: Date}',
  'Date | string | null',
  'Map<string, number>',
  'Map<string, Set<number>>[]',
  'Map<string, never>',
  'object',
  "import('./models.ts').User",
  "import('./models.ts').Account",
  "import('./models.ts').Account | null",
  "import('./models.ts').Pinned",
  'URL',
  '{when: Temporal.PlainDate; span?: Temporal.Duration}',
  '{later: Promise<number>; pattern: RegExp; bytes: Uint8Array; run: () => void; more?: () => void; n: number}',
];
const NON_DATA_TYPES = [
  // A slot, an item or an arm that no native program can hold: only here is their text checked by TypeScript.
  'Set<undefined>',
  'string | (() => string)',
  '{a: symbol} | string',
  '{kids: Set<{name: string; run?: () => string}>; bytes: Uint8Array[]; kept: number}',
  "Set<import('./models.ts').Pinned>",
  'TF.FormattedObject<{a?: string; e?: symbol; run?(): string}, {maxProperties: 1}>',
  "TF.FormattedObject<{a: string; run?(): string}, {closed: ['a']}>",
  'TF.FormattedObject<{a: string; run(): string}, {minProperties: 1}>',
  'TF.FormattedObject<{a?: number; [key: symbol]: number}, {maxProperties: 2}>',
];
const mocksItsValue = (type: string) => `createValidateFn<${type}>()(createMockDataFn({} as ${type})())`;
const BOUND_TYPES = [
  'TF.FormattedObject<{a?: string; n?: never}, {maxProperties: 1}>',
  "TF.FormattedObject<{a?: string; n?: never}, {propertyNames: TF.String<{pattern: {source: '^[a-z]$'; flags: ''}; mockSamples: ['a', 'n']}>}>",
  'TF.FormattedArray<string[], {minItems: 2; maxItems: 3; uniqueItems: true}>',
  'TF.FormattedArray<readonly {id: number}[], {uniqueItems: true}>',
  'TF.FormattedArray<[string, number?], {maxItems: 1}>',
  'TF.FormattedArray<[number, string?, ...boolean[]], {maxItems: 2; uniqueItems: true}>',
  'TF.FormattedArray<[...string[], number], {minItems: 2}>',
  'TF.FormattedSet<Set<{id: number}>, {maxItems: 2; uniqueItems: true}>',
  'TF.FormattedMap<Map<string, number>, {minItems: 1; maxItems: 2}>',
  'TF.FormattedObject<{readonly a?: string; b?: number}, {minProperties: 1; maxProperties: 1}>',
  'TF.FormattedObject<{[key: string]: number}, {minProperties: 2; maxProperties: 3}>',
  "TF.FormattedObject<{a: string; [key: string]: string}, {closed: ['a', 'key0']}>",
  'TF.FormattedObject<{a: string; readonly [key: `id-${number}`]: string}, {maxProperties: 2}>',
  'TF.FormattedObject<object, {minProperties: 1; maxProperties: 2}>',
];
const FORMAT_TYPES = [
  'TF.String<{maxLength: 9}>',
  "TF.String<{allowedChars: {val: 'ab'}; minLength: 2}>",
  "TF.String<{mockSamples: ['Ab', 'c']; transform: {lowercase: true}}>",
  "TF.String<{mockSamples: [' ab ']; transform: {trim: true; capitalize: true}}>",
  "TF.String<{mockSamples: ['a-b']; transform: {replaceAll: {searchValue: '-'; replaceValue: '+'}}}>",
  'TF.UUIDv4',
  'TF.UUIDv7',
  'TF.CreditCard',
  'TF.IPv4',
  'TF.IP',
  'TF.Domain',
  'TF.Email',
  'TF.Url',
  "TF.String<{generator: 'city'}>",
  "TF.Uppercase<{generator: 'fullName'; minLength: 6; maxLength: 11; disallowedChars: {val: 'xyz'; ignoreCase: true}}>",
  "TF.String<{generator: 'postcode'; pattern: {source: '^[A-Z0-9]'; flags: 'i'}}>",
  "TF.String<{generator: 'state'; disallowedValues: {val: ['Texas']}}>",
  "TF.String<{generator: 'appWord'; maxLength: 4}>",
  "TF.EmailParts<{maxLength: 30; localPart: {generator: 'appWord'; maxLength: 5}}>",
  'TF.Email<{minLength: 13; maxLength: 16}>',
  'TF.UrlHttp<{minLength: 14; maxLength: 21}>',
  'TF.EmailParts<{maxLength: 8; localPart: {minLength: 1; maxLength: 5}}> | number',
  "{a: TF.String<{generator: 'city'; pattern: {source: '^[0-9]+!$'}}>} | {b: TF.String<{generator: 'state'}>}",
  'TF.Number<{min: 1; max: 9}>',
  'TF.Number<{multipleOf: 5; min: 0}>',
  'TF.Int32',
  'TF.BigInt<{min: 1n; max: 9n}>',
  'TF.BigInt<{multipleOf: 3n; min: 6n}>',
  '{name?: TF.Email; ids: Map<TF.UUIDv4, TF.Lowercase[]>; big: TF.BigInt | null}',
];
const TFT = "import('@mionjs/run-types/formats/temporal')";
// No `now` as the lower limit: a seed's clock is years behind the check's.
const DATE_TYPES = [
  "TF.StringDate<{gt: '2020-01-01'; max: 'now'}>",
  "TF.StringDate<{format: 'YYYY-MM'; gt: '2020-01'; lt: 'now-P1M'}>",
  "TF.StringTime<{format: 'HH:mm'; min: '08:00'}>",
  'TF.StringDateTime',
  "TF.StringDateTime<{splitChar: ' '; max: 'now'}>",
  "TF.Date<{min: '2020-01-01T00:00'; max: 'now-P1Y'}>",
  `${TFT}.Instant<{max: 'now-PT1H'}>`,
  `${TFT}.ZonedDateTime<{min: '2020-01-01T00:00Z[UTC]'; max: 'now'}>`,
  `${TFT}.PlainDate<{gt: '2020-01-01'; lt: 'now+P2D'}>`,
  `${TFT}.PlainTime<{min: '08:00'}>`,
  `${TFT}.PlainDateTime<{min: '2020-01-01T08:00'}>`,
  `${TFT}.PlainYearMonth<{gt: '2020-01'; lt: 'now'}>`,
  `{day: TF.StringDate; time: TF.StringTime; at: TF.Date; on: ${TFT}.PlainDate}`,
  "{day?: TF.StringDate<{min: '2020-01-01'}>; days: Map<TF.StringTime, TF.Date<{max: 'now'}>[]>}",
];
const VALUE_TYPES = [
  PETS,
  "import('./models.ts').TreeNode",
  '{a: string; b?: number}',
  '{[k: string]: number}',
  '{n: number; [k: `id-${number}`]: string}',
  "import('./models.ts').User",
  "import('./models.ts').Runner",
  'Map<string, number>',
];
const ENUM_MOCKS = `[${mocksItself("import('./models.ts').Plan")}, ${mocksItself("import('./models.ts').Level")}]`;

const MAIN_TS = `import {
  createValidateFn, createGetValidationErrorsFn, createJsonEncoderFn, createJsonDecoderFn, createRemoveUnknownKeysFn,
  getRunTypeId, createStandardSchema, type InjectTypeFnArgs,
} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
import {registerPureFn, registerPureFnFactory, getRTUtils, type RTUtils} from '@mionjs/run-types/runtime';
import {createMockDataFn, registerMockGenerator} from '@mionjs/run-types/mocking';
import {Account, type User, type Shape, type TreeNode, type NonDataHolder, type Loud, type UserId} from './models.ts';
declare const process: {stdout: {write(text: string): void}};
declare module '@mionjs/run-types/formats' {
  interface CustomMockGenerators {
    appWord: true;
  }
}
registerMockGenerator('appWord', ({random}) => random.string(9, 'abc'));

interface Mark {readonly __brand: 'Mark'}
type BrandedId = \`id-\${string}\` & {readonly __brand: 'Id'};

const isUser = createValidateFn<User>();
const strictUser = createValidateFn<User>(undefined, {checkUnknowns: true});
const userErrors = createGetValidationErrorsFn<User>();
const isShape = createValidateFn<Shape>();
const isTree = createValidateFn<TreeNode>();
const isName = createValidateFn<TF.String<{minLength: 3}>>();
const encodeUser = createJsonEncoderFn<User>();
const encodeHolder = createJsonEncoderFn<NonDataHolder>();
const decodeUser = createJsonDecoderFn<User>();
const stripUser = createRemoveUnknownKeysFn<User>();
const stripHolder = createRemoveUnknownKeysFn<NonDataHolder>();
const stripHolderShared = createRemoveUnknownKeysFn<NonDataHolder>(undefined, {sharedValues: 'share'});
const shout = registerPureFn((loud: Loud): string => loud.text.toUpperCase());
const hi: Loud = {text: 'hi'};
// Types with a key that is a symbol of their module.
const userId = 'abcd' as UserId;
const utils: RTUtils = getRTUtils();
const isShortUuid = registerPureFn((id: TF.UUIDv4): boolean => id.length < 5);
const isShortUser = registerPureFn((id: UserId): boolean => id.length < 3);
const isLongUser = registerPureFnFactory(function (utl: RTUtils) {
  const isShort = utl.getPureFn(isShortUser) as (id: UserId) => boolean;
  return function _isLongUser(id: UserId): boolean {
    return !isShort(id);
  };
});
const fitsLimit = registerPureFn((value: string): boolean => {
  const params: TF.StringParams = {maxLength: 3};
  return value.length <= (params.maxLength as number);
});
const staticId = getRunTypeId<TreeNode>();
const sample: TreeNode = {value: 'a', children: []};
const reflectedId = getRunTypeId(sample);
const userSchema = createStandardSchema<User>();
// A user wrapper whose one slot names two functions: the build injects an array of two entries.
function twoFns<T>(_value?: T, fns?: InjectTypeFnArgs<T, 'validate', 'validationErrors'>): number {
  return Array.isArray(fns) ? fns.length : -1;
}
const twoFnsSlot = twoFns<Shape>();

type Tag = \`v\${number}-\${string}\`;
const tag: Tag = 'v1-a';
const mockNever = createMockDataFn<{a: never}>();
let neverError = '';
try {
  mockNever();
} catch (error) {
  neverError = (error as Error).message;
}
const absentSlot = createMockDataFn<[number, string?]>()({mock: {optionalProbability: 0}});
// The three ways a helper around createMockDataFn declares its handle.
function fakeOf<T>(_value?: T, id?: InjectTypeFnArgs<T, 'mock'>): unknown {
  return createMockDataFn<T>(undefined, undefined, id)();
}
function fakePair<A, B>(a?: InjectTypeFnArgs<A, 'mock'>, b?: InjectTypeFnArgs<B, 'mock'>): unknown[] {
  return [createMockDataFn<A>(undefined, undefined, a)(), createMockDataFn<B>(undefined, undefined, b)()];
}
function fakeChecked<T>(fns?: InjectTypeFnArgs<T, 'validate', 'mock'>): boolean {
  return createValidateFn<T>(undefined, undefined, fns?.[0])(createMockDataFn<T>(undefined, undefined, fns?.[1])());
}
type Lowered = TF.String<{transform: {lowercase: true}; maxLength: 20}>;
const isLowered = createValidateFn<Lowered>();

const isTypedUser = createValidateFn<User>(undefined, {typedInput: true});
const typedUserErrors = createGetValidationErrorsFn<User>(undefined, {typedInput: true});
const isTypedShape = createValidateFn<Shape>(undefined, {typedInput: true});
const isTypedTree = createValidateFn<TreeNode>(undefined, {typedInput: true});

const user: User = {
  id: 1, name: 'ann', createdAt: new Date(0), address: {street: 's', zip: 1}, roles: ['admin'], meta: {a: 1},
  lookup: new Map([['home', {street: 'h', zip: 2}]]), big: 10n, account: new Account(7, new Date(1)), greet: () => 'hi',
};
const holderTag = Symbol('tag');
const holderDone = () => undefined;
const holder: NonDataHolder = {id: 1, locked: 'ok', onDone: holderDone, tag: holderTag};
const cleanHolder = stripHolder({...holder, extra: 1} as NonDataHolder);
const cleanHolderShared = stripHolderShared({...holder, extra: 1} as NonDataHolder);
const decoded = decodeUser(encodeUser(user) ?? '');
process.stdout.write('<<RT>>' + JSON.stringify({
  valid: isUser(user),
  invalid: isUser({...user, id: 'x'}),
  strictRejectsExtra: strictUser({...user, extra: true}),
  errors: userErrors({...user, id: 'x'}),
  typedValid: isTypedUser(user),
  typedErrors: typedUserErrors(user).length,
  typedShape: isTypedShape({kind: 'circle', r: 1}),
  typedTree: isTypedTree({value: 'a', children: [{value: 'b', children: []}]}),
  shapes: [isShape({kind: 'circle', r: 1}), isShape({kind: 'square', r: 1})],
  tree: isTree({value: 'a', children: [{value: 'b', children: []}]}),
  name: [isName('ann'), isName('an')],
  roundTrip: decoded.createdAt instanceof Date && decoded.big === 10n && decoded.lookup.get('home')?.zip === 2,
  holderEncoded: encodeHolder(holder) === '{"id":1,"locked":"ok"}',
  stripped: Object.keys(stripUser({...user, extra: 1} as User)).includes('extra'),
  holderStripped: !('extra' in cleanHolder) && cleanHolder.onDone === holderDone && cleanHolder.tag === holderTag,
  holderSharedStripped: !('extra' in cleanHolderShared) && cleanHolderShared.onDone === holderDone && cleanHolderShared.tag === holderTag,
  shout: getRTUtils().getPureFnByKey(shout)!(hi),
  branded: [isShortUuid, isShortUser, isLongUser, fitsLimit].map((id) => utils.getPureFnByKey(id)!(userId)),
  sameId: staticId === reflectedId,
  standard: [
    'value' in userSchema['~standard'].validate(user),
    'issues' in userSchema['~standard'].validate({...user, id: 'x'}),
  ],
  twoFnsSlot,
  enumMocks: ${ENUM_MOCKS},
  mocks: [
    typeof createMockDataFn<string>()(), typeof createMockDataFn<number>()(),

    createValidateFn<Tag>()(createMockDataFn<Tag>()()), String(createMockDataFn<12n>()()), neverError,
    createValidateFn<Tag>()(createMockDataFn(tag)()),
  ],
  unionMocks: [${UNION_TYPES.map(mocksItself).join(', ')}],
  textMocks: [${TEXT_TYPES.map(mocksItself).join(', ')}],
  listMocks: [${LIST_TYPES.map(mocksItself).join(', ')}],
  loopMocks: [${LOOP_TYPES.map(mocksItself).join(', ')}],
  boundMocks: [${BOUND_TYPES.map(mocksItself).join(', ')}],
  formatMocks: [${FORMAT_TYPES.map(mocksItself).join(', ')}],
  dateMocks: [${DATE_TYPES.map(mocksItself).join(', ')}],
  classMocks: [${CLASS_TYPES.map(mocksItself).join(', ')}],
  nonDataMocks: [${NON_DATA_TYPES.map(mocksItself).join(', ')}],
  valueMocks: [${VALUE_TYPES.map(mocksItsValue).join(', ')}],
  absentSlot: [absentSlot.length, absentSlot[1] === undefined],
  fakes: [isLowered(fakeOf<Lowered>()), fakePair<'a', 2>(), fakePair<Lowered, number>().map((fake) => typeof fake), fakeChecked<Lowered>(), createValidateFn<Tag>()(fakeOf(tag))],
}) + '<<RT>>');
`;

function writeProject(base: string, sources: Record<string, string> = {'models.ts': MODELS_TS, 'main.ts': MAIN_TS}): string {
  const project = path.join(base, 'app');
  fs.mkdirSync(path.join(project, 'src'), {recursive: true});
  fs.writeFileSync(path.join(project, 'package.json'), JSON.stringify({name: '@acme/typed-app', private: true, type: 'module'}));
  fs.writeFileSync(path.join(project, 'tsconfig.json'), TSCONFIG);
  const scope = path.join(project, 'node_modules', '@mionjs');
  fs.mkdirSync(scope, {recursive: true});
  fs.symlinkSync(path.resolve(__dirname, '../../run-types'), path.join(scope, 'run-types'), 'dir');
  for (const [name, source] of Object.entries(sources)) fs.writeFileSync(path.join(project, 'src', name), source);
  return project;
}

function filesUnder(dir: string, extension: string): string[] {
  if (!fs.existsSync(dir)) return [];
  return (fs.readdirSync(dir, {recursive: true}) as string[])
    .filter((name) => name.endsWith(extension))
    .map((name) => name.split(path.sep).join('/'))
    .sort();
}

// allModules writes one module per runtype node, read through the object entry's own deps and ini.
// allSingle puts every pure fn's type imports in one module scope.
describe.each(['default', 'allModules', 'allSingle'])('mion compile --emit-mode ts, --module-mode %s', (moduleMode) => {
  register(
    'writes a TypeScript tree that type-checks strictly, runs, and strips to emitMode both',
    () => {
      const base = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-compile-ts-'));
      try {
        const project = writeProject(base, {'models.ts': MODELS_TS, 'main.ts': MAIN_TS});
        const both = runCli(
          [
            'compile',
            '--cwd',
            project,
            '--tsconfig',
            'tsconfig.json',
            '--gen-dir',
            path.join(base, 'both'),
            '--emit-mode',
            'both',
            '--module-mode',
            moduleMode,
          ],
          {
            label: 'compile-cli-ts-both',
          }
        );
        expect(both.status, both.report).toBe(0);
        fs.rmSync(path.join(project, 'dist'), {recursive: true, force: true});
        const typed = runCli(
          [
            'compile',
            '--cwd',
            project,
            '--tsconfig',
            'tsconfig.json',
            '--gen-dir',
            path.join(project, '.mion'),
            '--emit-mode',
            'ts',
            '--module-mode',
            moduleMode,
          ],
          {
            label: 'compile-cli-ts',
          }
        );
        expect(typed.status, typed.report).toBe(0);

        // A TypeScript tree, no JavaScript beside the pure-fn artifact other builds read as data.
        expect(filesUnder(path.join(project, 'dist'), '.js').filter((name) => !name.startsWith('mion-pure-fns/'))).toEqual([]);
        expect(filesUnder(path.join(project, 'dist'), '.ts')).toEqual(['main.ts', 'models.ts']);
        // The pure-fn artifact other builds read stays plain JS: stripping types changes nothing.
        const pureFnFiles = filesUnder(path.join(project, 'dist', 'mion-pure-fns'), '.js');
        expect(pureFnFiles.length).toBeGreaterThan(0);
        for (const name of pureFnFiles) {
          const text = fs.readFileSync(path.join(project, 'dist', 'mion-pure-fns', name), 'utf8');
          expect(stripTypeScript(text), name).toBe(text);
        }
        const typesDir = path.join(project, '.mion', 'types');
        expect(filesUnder(typesDir, '.js')).toEqual([]);
        expect(filesUnder(typesDir, '.ts').some((name) => name.startsWith('t/'))).toBe(true);

        // No generated module escapes the type check through an `any` export.
        for (const name of filesUnder(typesDir, '.ts'))
          expect(fs.readFileSync(path.join(typesDir, name), 'utf8'), name).not.toMatch(/^export const [\w$]+: any\b/m);

        // shout's module imports its project type by the file's relative path.
        const shoutTypeImport = /^import type \* as T\$\w+ from '(\.\.\/)+src\/models\.ts';$/m;
        expect(
          filesUnder(typesDir, '.ts').some((name) => shoutTypeImport.test(fs.readFileSync(path.join(typesDir, name), 'utf8')))
        ).toBe(true);

        // (a) Zero errors under the strictest consumer tsconfig.
        expect(strictestTypeCheck(project, ['dist', '.mion'])).toBe('');

        // (b) Plain node runs the tree (type stripping), every compiled fn answering correctly.
        const stdout = execFileSync(process.execPath, [path.join(project, 'dist', 'main.ts')], {cwd: project, encoding: 'utf8'});
        const payload = /<<RT>>(.*)<<RT>>/s.exec(stdout);
        expect(payload, stdout).toBeTruthy();
        expect(JSON.parse(payload![1])).toEqual({
          valid: true,
          invalid: false,
          strictRejectsExtra: false,
          errors: [{expected: 'number', path: ['id']}],
          typedValid: true,
          typedErrors: 0,
          typedShape: true,
          typedTree: true,
          shapes: [true, false],
          tree: true,
          name: [true, false],
          roundTrip: true,
          holderEncoded: true,
          stripped: false,
          holderStripped: true,
          holderSharedStripped: true,
          shout: 'HI',
          branded: [true, false, true, false],
          sameId: true,
          standard: [true, true],
          twoFnsSlot: 2,
          enumMocks: [true, true],
          mocks: ['string', 'number', true, '12', 'Cannot mock this type: no value can satisfy it.', true],
          unionMocks: UNION_TYPES.map(() => true),
          textMocks: TEXT_TYPES.map(() => true),
          listMocks: LIST_TYPES.map(() => true),
          loopMocks: LOOP_TYPES.map(() => true),
          boundMocks: BOUND_TYPES.map(() => true),
          formatMocks: FORMAT_TYPES.map(() => true),
          dateMocks: DATE_TYPES.map(() => true),
          classMocks: CLASS_TYPES.map(() => true),
          nonDataMocks: NON_DATA_TYPES.map(() => true),
          valueMocks: VALUE_TYPES.map(() => true),
          absentSlot: [2, true],
          fakes: [true, ['a', 2], ['string', 'number'], true, true],
        });

        // (c) Strip parity: each typed module minus its types IS the module emitMode both ships, code string included,
        // and a type module strips to nothing but its doc comment.
        const bothModules = filesUnder(path.join(base, 'both', 'types'), '.js');
        const typedModules = filesUnder(typesDir, '.ts');
        expect(bothModules.length).toBeGreaterThan(5);
        const isTypeModule = (name: string) => /^[twcv]\//.test(name);
        for (const name of typedModules) {
          const typedModule = fs.readFileSync(path.join(typesDir, name), 'utf8');
          if (isTypeModule(name)) {
            expect(typeModuleViolation(name, typedModule)).toBeNull();
            continue;
          }
          const twin = name.replace(/\.ts$/, '.js');
          expect(bothModules, `${name} has no emitMode both twin`).toContain(twin);
          expect(
            stripParityViolation(name, typedModule, fs.readFileSync(path.join(base, 'both', 'types', twin), 'utf8'))
          ).toBeNull();
        }
        expect(typedModules.filter((name) => !isTypeModule(name)).length).toBe(bothModules.length);
      } finally {
        fs.rmSync(base, {recursive: true, force: true});
      }
    },
    180_000
  );
});

// One pure fn copying 21 types, over the limit of 20.
const CHAIN_TS = Array.from(
  {length: 21},
  (_, i) => `export interface T${i + 1} { next: ${i < 20 ? `T${i + 2}` : 'string'}; }`
).join('\n');

function withProject<Result>(sources: Record<string, string>, use: (project: string) => Result): Result {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-copied-types-'));
  try {
    return use(writeProject(base, sources));
  } finally {
    fs.rmSync(base, {recursive: true, force: true});
  }
}

function compileProject(project: string, emitMode: string): ReturnType<typeof runCli> {
  const args = ['compile', '--cwd', project, '--tsconfig', 'tsconfig.json', '--gen-dir', path.join(project, '.mion')];
  return runCli([...args, '--emit-mode', emitMode], {label: 'compile-copied-types'});
}

function compileChain(emitMode: string, comment = ''): ReturnType<typeof runCli> {
  const mainTs = `import {registerPureFn} from '@mionjs/run-types/runtime';
import type {T1} from './chain.ts';
${comment}
export const walk = registerPureFn((value: T1): boolean => value !== undefined);
`;
  return withProject({'chain.ts': CHAIN_TS, 'main.ts': mainTs}, (project) => compileProject(project, emitMode));
}

describe('purefn-too-many-copied-types', () => {
  register('fails the ts build, naming the count and the first types', () => {
    const {status, stdout, stderr} = compileChain('ts');
    const output = `${stdout}${stderr}`;
    expect(status, output).not.toBe(0);
    expect(output).toContain('purefn-too-many-copied-types');
    expect(output).toContain('T1, T2, T3, T4, T5 and 16 more');
  });

  register('a js build copies no type, so it builds', () => {
    const result = compileChain('both');
    expect(result.status, result.report).toBe(0);
  });

  register('builds with @mion-expect-error or @mion-downgrade-error above the registration', () => {
    for (const directive of ['@mion-expect-error', '@mion-downgrade-error']) {
      const result = compileChain('ts', `// ${directive} purefn-too-many-copied-types`);
      expect(result.status, `${directive}\n${result.report}`).toBe(0);
    }
  });
});

// run-types ships an index without typed bodies and its `src`: a ts build types the built-ins it serves from that src.
describe('built-in pure fns in a ts build', () => {
  register('are typed from the src run-types ships', () => {
    const base = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-shipped-src-'));
    try {
      const mainTs = `import {createValidateFn} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
export const isId = createValidateFn<TF.UUIDv4>();
`;
      const project = writeProject(base, {'main.ts': mainTs});
      const genDir = path.join(project, '.mion');
      const result = runCli(
        ['compile', '--cwd', project, '--tsconfig', 'tsconfig.json', '--gen-dir', genDir, '--emit-mode', 'ts'],
        {
          label: 'compile-shipped-src',
        }
      );
      expect(result.status, result.report).toBe(0);
      const modules = filesUnder(genDir, '.ts').map((name) => fs.readFileSync(path.join(genDir, name), 'utf8'));
      expect(modules.some((text) => text.includes('_isUUID(value: string, params: {version: string}): boolean'))).toBe(true);
      // Callers get the written signature too, so a served built-in is not called untyped.
      expect(modules.some((text) => text.includes('= (value: string, params: {version: string}) => boolean;'))).toBe(true);
    } finally {
      fs.rmSync(base, {recursive: true, force: true});
    }
  });
});

const RUNTIME_IMPORT = "import {registerPureFn} from '@mionjs/run-types/runtime';";

function pureFnFiles(rows: [name: string, imports: string, body: string][]): Record<string, string> {
  return Object.fromEntries(
    rows.map(([name, imports, body]) => [`${name}.ts`, `${RUNTIME_IMPORT}\n${imports}\nregisterPureFn(${body});\n`])
  );
}

/** Every TypeScript file a ts build of project writes, by path. **/
function compileTs(project: string): Record<string, string> {
  const result = compileProject(project, 'ts');
  expect(result.status, result.report).toBe(0);
  const written: Record<string, string> = {};
  for (const dir of ['dist', '.mion'])
    for (const name of filesUnder(path.join(project, dir), '.ts'))
      written[`${dir}/${name}`] = fs.readFileSync(path.join(project, dir, name), 'utf8');
  return written;
}

const COPIED_TYPE_MODELS = {
  'names.ts': 'export type Date = string;\n',
  'stamp.ts': 'export interface Stamp {at: Date}\n',
  'item.ts': 'export interface Item {id: number}\n',
  'box.ts': "import type {Item as Thing} from './item.ts';\nexport interface Box<Item> {free: Item; thing: Thing}\n",
  'failure.ts': `export class Failure {type = 'x'}
export type KindOf<E extends Failure> = E['type'];
type NeedsType<E extends {type: string}> = E;
type AnyFailure = Failure;
export type OfType<E extends AnyFailure, T extends E['type']> = E extends any ? (T extends E['type'] ? E : never) : never;
export type ListOf<E extends Failure> = {list: E[]};
export type Passes<E extends Failure> = NeedsType<E>;
export type Mapped<E extends Failure> = {[K in keyof E]: E[K]};
export type Narrowed<E> = E extends Failure ? E['type'] : never;
export class Holder<V> {value?: V}
export type Held<T> = T extends Holder<infer U> ? U : never;
declare const brand: unique symbol;
export type UserId = string & {readonly [brand]: 'UserId'};
export type LengthOf<E extends UserId> = E['length'];
`,
};

const DATE_IMPORTS = "import type {Date as DateText} from './names.ts';\nimport type {Stamp} from './stamp.ts';";
const BOX_IMPORTS = "import type {Item} from './item.ts';\nimport type {Box} from './box.ts';";
const NAME_ROWS: [string, string, string][] = [
  ['date-first', DATE_IMPORTS, '(text: DateText, stamp: Stamp): boolean => stamp.at.getTime() > text.length'],
  ['date-last', DATE_IMPORTS, '(stamp: Stamp, text: DateText): boolean => stamp.at.getTime() > text.length + 1'],
  ['date-silent', DATE_IMPORTS, '(text: DateText, stamp: Stamp): boolean => String(stamp.at) === text'],
  ['box-first', BOX_IMPORTS, '(one: Item, box: Box<string>): boolean => box.thing.id === one.id'],
  ['box-last', BOX_IMPORTS, '(box: Box<string>, one: Item): boolean => box.thing.id === one.id + 1'],
];
const readsType = (type: string, mark: string) =>
  `(): boolean => {\n  const read = (): ${type} | undefined => undefined;\n  return read() === undefined && '${mark}' !== undefined;\n}`;
const LIMIT_ROWS = [
  ['KindOf', 'Failure', 'KindOf<Failure>'],
  ['OfType', 'Failure', "OfType<Failure, 'x'>"],
  ['ListOf', 'Failure', 'ListOf<Failure>'],
  ['Passes', 'Failure', 'Passes<Failure>'],
  ['Mapped', 'Failure', 'Mapped<Failure>'],
  ['Narrowed', 'Failure', 'Narrowed<Failure>'],
  ['LengthOf', 'UserId', 'LengthOf<UserId>'],
  ['Held', 'Holder', 'Held<Holder<string>>'],
].map(([name, argument, type]): [string, string, string] => [
  name,
  `import type {${name}, ${argument}} from './failure.ts';`,
  readsType(type, name),
]);

describe('types copied into a typed pure fn module', () => {
  register('mean there what they mean in their own module', () => {
    withProject({...COPIED_TYPE_MODELS, ...pureFnFiles([...NAME_ROWS, ...LIMIT_ROWS])}, (project) => {
      const written = compileTs(project);
      expect(strictestTypeCheck(project, ['dist', '.mion'])).toBe('');
      const modules = Object.keys(written)
        .filter((name) => name.startsWith('.mion'))
        .map((name) => written[name])
        .join('\n');
      expect(modules).toContain('type ListOf<E extends any> = {list: E[]}');
      expect(modules).not.toContain('KindOf<');
    });
  });

  register('are written the same again, in whatever order the files are listed', () => {
    withProject({...COPIED_TYPE_MODELS, ...pureFnFiles([...NAME_ROWS, ...LIMIT_ROWS])}, (project) => {
      const first = compileTs(project);
      const clean = () => ['dist', '.mion'].forEach((dir) => fs.rmSync(path.join(project, dir), {recursive: true}));
      clean();
      expect(compileTs(project)).toEqual(first);
      clean();
      const files = filesUnder(path.join(project, 'src'), '.ts').map((name) => `src/${name}`);
      const tsconfig = JSON.parse(TSCONFIG);
      delete tsconfig.include;
      fs.writeFileSync(path.join(project, 'tsconfig.json'), JSON.stringify({...tsconfig, files: files.reverse()}));
      expect(compileTs(project)).toEqual(first);
    });
  });
});

// [file, its imports, the same imports in the ts tree, the pure fn]
const IMPORT_ROWS: [string, string, string, string][] = [
  ['type', "import type {A} from './types.ts';", '', "(x: A): boolean => x.a === 'type'"],
  ['value', "import {A} from './types.ts';", "import {} from './types.ts';", "(x: A): boolean => x.a === 'value'"],
  [
    'type-specifier',
    "import {type A} from './types.ts';",
    "import {} from './types.ts';",
    "(x: A): boolean => x.a === 'specifier'",
  ],
  ['namespace', "import type * as T from './types.ts';", '', "(x: T.A): boolean => x.a === 'namespace'"],
  ['two-names', "import type {A, B} from './types.ts';", '', '(x: A, y: B): boolean => x.a === y.b'],
  [
    'other-used',
    "import type {A, B} from './types.ts';\nexport const b: B = {b: ''};",
    "import type {B} from './types.ts';\nexport const b: B = {b: ''};",
    "(x: A): boolean => x.a === 'other'",
  ],
  [
    'value-used',
    "import {A, val} from './types.ts';\nexport const kept: number = val;",
    "import {val} from './types.ts';\nexport const kept: number = val;",
    "(x: A): boolean => x.a === 'val'",
  ],
  ...[
    ['type', "import type {A} from './types.ts';\nexport const a: A = {a: ''};", "(x: A): boolean => x.a === 'outside'"],
    ['exported', "import type {A} from './types.ts';\nexport type {A};", "(x: A): boolean => x.a === 'exported'"],
    [
      'value',
      "import {C} from './types.ts';\nexport const made: C = new C();\nexport {C};",
      "(x: C): boolean => x.c === 'value'",
    ],
  ].map(([name, imports, body]): [string, string, string, string] => [`used-outside-${name}`, imports, imports, body]),
];
const IMPORTED_TYPES = `export interface A {a: string}
export interface B {b: string}
export class C {c: string = ''}
export const val: number = 1;
`;

describe('imports a ts build leaves unused', () => {
  register('lose the names only a pure fn used, and nothing else', () => {
    const rows = IMPORT_ROWS.map(([name, imports, , body]): [string, string, string] => [name, imports, body]);
    withProject({'types.ts': IMPORTED_TYPES, ...pureFnFiles(rows)}, (project) => {
      const written = compileTs(project);
      for (const [name, , imports] of IMPORT_ROWS)
        expect(written[`dist/${name}.ts`], name).toContain(`${RUNTIME_IMPORT}\n${imports}\nregisterPureFn(`);
      expect(strictestTypeCheck(project, ['dist', '.mion'])).toBe('');
    });
  });

  register('run the modules the source runs, in the same order, with verbatimModuleSyntax on or off', () => {
    const effect = (name: string) => `console.log('${name} ran');\nexport interface A {a: string}\n`;
    const sources: Record<string, string> = {
      'first.ts': effect('first'),
      'second.ts': effect('second'),
      'third.ts': effect('third'),
      ...pureFnFiles([
        [
          'main',
          "import {type A} from './first.ts';\nimport type {A as Second} from './second.ts';\nimport {type A as Third} from './third.ts';",
          '(x: A, y: Second, z: Third): boolean => x.a + y.a === z.a',
        ],
      ]),
    };
    withProject(sources, (project) => {
      const main = compileTs(project)['dist/main.ts'];
      const run = execFileSync(process.execPath, [path.join(project, 'dist', 'main.ts')], {cwd: project, encoding: 'utf8'});
      expect(run).toBe('first ran\nthird ran\n');
      const runs = (code: string, verbatimModuleSyntax: boolean) => {
        const compilerOptions = {module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022, verbatimModuleSyntax};
        const {importedFiles} = ts.preProcessFile(ts.transpileModule(code, {compilerOptions}).outputText);
        return importedFiles.map((file) => file.fileName).filter((name) => name.startsWith('./'));
      };
      expect(runs(main, true)).toEqual(runs(sources['main.ts'], true));
      expect(runs(main, true)).toEqual(['./first.ts', './third.ts']);
      expect(runs(main, false)).toEqual(runs(sources['main.ts'], false));
      expect(runs(main, false)).toEqual([]);
    });
  });
});
