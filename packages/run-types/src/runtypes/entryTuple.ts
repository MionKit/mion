// Runtime half of the per-entry virtual modules: the Go binary emits one ES module per cache entry, exporting a
// positional tuple. ⚠️ SYNC BOUNDARY — the `*_TUPLE_KEYS` arrays below are the single source of slot order,
// mirrored by the Go emitters in pkg/compiler/virtualmodules and
// pkg/cachegen/{runtype,typefunctions,purefunctions}, so a layout change must touch both ends together.
// Every tuple shares a fixed head: slot 0 discriminates the layout (the numeric kinds below, or the quoted
// family tag for type-fn entries), slot 1 a lazy deps thunk, slot 2 the runtype footer ini, slot 3 the cache
// key; Go trims trailing-undefined slots, which the derived tuple types model as optional tails.

import {getRTFnCaches, getRTUtils} from './rtUtils.ts';
import type {RTUtils} from './rtUtils.ts';
import type {AnyFn, CompiledFnArgs, CompiledFnData, CompiledPureFunction, CompiledTypeFn, Mutable, RunType} from './types.ts';

// Numeric slot-0 kinds (Go: constants.TupleKind*); type-fn entries carry their family tag string instead.
// Kind 0 is the standalone per-node module form, emitted only under `moduleMode: 'allModules'`.
const KIND_RUN_TYPE = 0;
const KIND_PURE_FN = 2;
const KIND_MISSING = 3;
const KIND_RUN_TYPE_BUNDLE = 4;
const KIND_RUN_TYPE_FACADE = 5;

/** Fixed character length of every fnHash, used to split `<fnHash>_<typeId>` keys. ⚠️ HAND-WRITTEN MIRROR of Go's
 *  operations.FnHashLen: it must move on BOTH ends in the same change, or the split silently misses and the
 *  factory degrades to the family noop — and only the value-first form rebuilds the key, so the type form hides
 *  it. Pinned against the generated hash table by `fnHashLength` in test/features/getFnHash.test.ts. **/
export const FN_HASH_LEN = 4;

/** Lazy dependency thunk (slot 1): the entry's DIRECT dependency entries, never itself; lazy so module-level
 *  import cycles never hit TDZ. Dep-less entries carry undefined in the slot instead. **/
export type EntryDepsThunk = () => readonly unknown[];

/** Runtype footer initializer (slot 2): patches the entry's ref slots once the whole closure is registered. **/
export type RunTypeIni = (rtu: RTUtils) => void;

// =============================================================================
// Entry records — named views of each tuple layout.
// =============================================================================

// The scalar identification fields a runtype bundle ROW carries, in WIRE ORDER. The ref-bearing slots are NOT
// here: they start undefined on the registered entry and are patched by the bundle's combined ini.
const RUN_TYPE_FIELD_KEYS = [
  'id',
  'kind',
  'subKind',
  'typeName',
  'name',
  'literal',
  'optional',
  'readonly',
  'isAbstract',
  'isStatic',
  'visibility',
  'isSafeName',
  'position',
  'isCircular',
  'flags',
  'description',
  'defaultVal',
  'enumVal',
  'values',
  'notSupported',
  'nonEnumerable',
  // Trailing, reflection ROOTS only (cachegen/jsonsize): a hole on every nested row and on an unbounded root.
  'jsonMaxBytes',
  // fixedTuples builds, optional tuple members only: the marker a missing slot is written as.
  'absent',
  // fixedTuples builds, tuples only: the tuple goes on the wire at full length.
  'fixedWire',
] as const;

/** One runtype ROW inside the data bundle. Rows carry no tuple head: the bundle module hosts the shared deps
 *  thunk and the single combined ini. **/
export type RunTypeRowRecord = Pick<RunType, (typeof RUN_TYPE_FIELD_KEYS)[number]>;

type RunTypeRelKey =
  | 'child'
  | 'children'
  | 'index'
  | 'return'
  | 'indexType'
  | 'parameters'
  | 'safeUnionChildren'
  | 'unionDiscriminators'
  | 'typeMeta'
  | 'typeArguments'
  | 'arguments'
  | 'extendsArguments'
  | 'implements'
  | 'extends';

// The ref-bearing RunType fields, in the wire order of a bundle `rels` row.
// ⚠️ MUST match Go's runtype.relationSlots (pkg/cachegen/runtype/module.go).
// child/children lead — the most common fields — so the typical relRow is one or two slots long; the fields NOT
// here (classType, literal, formatAnnotation) are JS expressions handled by the residual bundle ini.
// Not `as const`: scriptc 0.5.1 misreads an `as const` list of 11+ items by variable index (const-tuple-index-order).
const RUN_TYPE_REL_KEYS: readonly RunTypeRelKey[] = [
  'child',
  'children',
  'index',
  'return',
  'indexType',
  'parameters',
  'safeUnionChildren',
  'unionDiscriminators',
  'typeMeta',
  'typeArguments',
  'arguments',
  'extendsArguments',
  'implements',
  'extends',
];

/** One relation target inside a bundle `rels` row: a row INDEX (number), a foreign id (string — a ref whose
 *  target is not a bundle row), or an inline non-ref RunType (object). **/
type RunTypeRel = number | string | object;

/** Parallel by index to `rows`, by slot to RUN_TYPE_REL_KEYS; undefined slot = no relation, undefined row = leaf. **/
export type RunTypeRelRow = readonly (RunTypeRel | readonly RunTypeRel[] | undefined)[];

/** A standalone per-node runtype module (kind 0, `moduleMode: 'allModules'` only): the shared head plus a bundle
 *  row's fields; its own ini patches this one node's ref slots. **/
export interface RunTypeRecord extends RunTypeRowRecord {
  entryKind: typeof KIND_RUN_TYPE;
  deps: EntryDepsThunk | undefined;
  ini: RunTypeIni | undefined;
}

/** A runtype data module (`rtmod:/rt/<hash>.js`, one per source file): the nodes its roots reach as headless rows,
 *  `rels` wiring them by ROW INDEX, and an `ini` for the rare expression-specials (classType / bigint-symbol literal
 *  / formatAnnotation). `key` hashes the row ids, so the processed-keys guard re-registers new rows on HMR reload. **/
export interface RunTypeBundleRecord {
  entryKind: typeof KIND_RUN_TYPE_BUNDLE;
  deps: EntryDepsThunk | undefined;
  ini: RunTypeIni | undefined;
  key: string;
  rows: readonly RunTypeRow[];
  rels: readonly (RunTypeRelRow | undefined)[];
}

/** A per-reflection-root facade module (`rtmod:/<rootId>.js`): registers nothing, it carries the root id in the
 *  key slot and the bundle in its deps thunk, so the rewrite's binding-only injection keeps deriving ids. **/
export interface RunTypeFacadeRecord {
  entryKind: typeof KIND_RUN_TYPE_FACADE;
  deps: EntryDepsThunk | undefined;
  ini: undefined;
  key: string;
}

/** A type-fn entry tuple; slot 0 is the family tag string. `code` is widened to `| undefined` because noop and
 *  alwaysThrow rows ship without one — the register path resolves the identity / throwing factory instead. **/
export interface FnTypeRecord extends Pick<
  CompiledTypeFn,
  'rtFnHash' | 'typeName' | 'isNoop' | 'rtDependencies' | 'pureFnDependencies' | 'createRTFn' | 'alwaysThrowMessage'
> {
  familyTag: string;
  deps: EntryDepsThunk | undefined;
  ini: undefined;
  code: CompiledFnData['code'] | undefined;
}

/** A pure-fn entry tuple; `key` is the pure fn's id, which is the cache key verbatim. **/
export interface PureFnRecord extends Pick<CompiledPureFunction, 'paramNames' | 'code' | 'pureFnDependencies' | 'createPureFn'> {
  entryKind: typeof KIND_PURE_FN;
  deps: EntryDepsThunk | undefined;
  ini: undefined;
  key: string;
}

/** A KindMissing stub — emitted for demanded entries the build dropped (unsupported kinds / dangling deps);
 *  registers nothing, consumers degrade to their family identity fallback. **/
export interface MissingRecord {
  entryKind: typeof KIND_MISSING;
  deps: undefined;
  ini: undefined;
  key: string;
}

// =============================================================================
// Tuple types — derived from the records via the ordered key arrays.
// =============================================================================

// The SAME key arrays drive the runtime tuple→record conversion (tupleToRecord), so slot order has exactly one
// source of truth.
type TupleFrom<R, K extends readonly (keyof R)[]> = {[I in keyof K]: R[K[I]]};

const ENTRY_HEAD_KEYS = ['entryKind', 'deps', 'ini'] as const;

// Go's emitters render every default-valued slot as a JS array HOLE and drop the trailing run of holes; when a
// LATER slot is non-default the interior holes stay in place, and index-based access reads them back as
// undefined either way. Runtype rows always carry at least (id, kind), fn tuples at least (rtFnHash, typeName,
// code), pure-fn tuples trim only the trailing `createPureFn`, and bundle / facade / missing tuples are never
// trimmed. The REQUIRED/TRIMMED splits below mirror that so the derived tuple types accept the short forms.
type RunTypeRowRequiredKeys = readonly ['id', 'kind'];
type RunTypeRowTrimmedKeys = typeof RUN_TYPE_FIELD_KEYS extends readonly [unknown, unknown, ...infer Rest] ? Rest : never;

export const RUN_TYPE_TUPLE_KEYS = [...ENTRY_HEAD_KEYS, ...RUN_TYPE_FIELD_KEYS] as const;
export const RUN_TYPE_BUNDLE_TUPLE_KEYS = [...ENTRY_HEAD_KEYS, 'key', 'rows', 'rels'] as const;
export const RUN_TYPE_FACADE_TUPLE_KEYS = [...ENTRY_HEAD_KEYS, 'key'] as const;

// `code` sits in the trimmed half: a noop or functions-mode tuple holes it, which an optional element types as absent.
const FN_TYPE_REQUIRED_KEYS = ['familyTag', 'deps', 'ini', 'rtFnHash', 'typeName'] as const;
const FN_TYPE_TRIMMED_KEYS = [
  'code',
  'isNoop',
  'rtDependencies',
  'pureFnDependencies',
  'createRTFn',
  'alwaysThrowMessage',
] as const;
export const FN_TYPE_TUPLE_KEYS = [...FN_TYPE_REQUIRED_KEYS, ...FN_TYPE_TRIMMED_KEYS] as const;

const PURE_FN_REQUIRED_KEYS = [...ENTRY_HEAD_KEYS, 'key', 'paramNames', 'code', 'pureFnDependencies'] as const;
// Dropped in `code` mode (rebuilt at runtime from code + paramNames), present in `functions`/`both`.
const PURE_FN_TRIMMED_KEYS = ['createPureFn'] as const;
export const PURE_FN_TUPLE_KEYS = [...PURE_FN_REQUIRED_KEYS, ...PURE_FN_TRIMMED_KEYS] as const;

const MISSING_TUPLE_KEYS = [...ENTRY_HEAD_KEYS, 'key'] as const;

/** Positional row of the runtype data bundle: headless, id at slot 0, kind at slot 1, trailing slots trimmed. **/
export type RunTypeRow = readonly [
  ...TupleFrom<RunTypeRowRecord, RunTypeRowRequiredKeys>,
  ...Partial<TupleFrom<RunTypeRowRecord, RunTypeRowTrimmedKeys>>,
];

/** Positional tuple of a standalone per-node runtype module (allModules mode). **/
export type RunTypeTuple = readonly [
  ...TupleFrom<RunTypeRecord, readonly [...typeof ENTRY_HEAD_KEYS, ...RunTypeRowRequiredKeys]>,
  ...Partial<TupleFrom<RunTypeRecord, RunTypeRowTrimmedKeys>>,
];

/** Positional tuple of the runtype data-bundle module. **/
export type RunTypeBundleTuple = readonly [...TupleFrom<RunTypeBundleRecord, typeof RUN_TYPE_BUNDLE_TUPLE_KEYS>];

/** Positional tuple of a per-root facade module. **/
export type RunTypeFacadeTuple = readonly [...TupleFrom<RunTypeFacadeRecord, typeof RUN_TYPE_FACADE_TUPLE_KEYS>];

/** Positional tuple of a type-fn entry module. **/
export type FnTypeTuple = readonly [
  ...TupleFrom<FnTypeRecord, typeof FN_TYPE_REQUIRED_KEYS>,
  ...Partial<TupleFrom<FnTypeRecord, typeof FN_TYPE_TRIMMED_KEYS>>,
];

/** Positional tuple of a pure-fn entry module: trailing `createPureFn` optional (dropped in `code` mode), and
 *  `code` `| undefined` (holed out in `functions` mode). **/
export type PureFnTuple = readonly [
  ...TupleFrom<PureFnRecord, typeof PURE_FN_REQUIRED_KEYS>,
  ...Partial<TupleFrom<PureFnRecord, typeof PURE_FN_TRIMMED_KEYS>>,
];

/** Positional tuple of a KindMissing stub module. **/
export type MissingTuple = readonly [...TupleFrom<MissingRecord, typeof MISSING_TUPLE_KEYS>];

/** One emitted entry-module tuple — the union every consumer handles. **/
export type EntryTuple = RunTypeTuple | RunTypeBundleTuple | RunTypeFacadeTuple | FnTypeTuple | PureFnTuple | MissingTuple;

// =============================================================================
// Entry objects: emitMode 'ts' writes each record by member name, so a native compiler gets one layout per kind.
// =============================================================================

export interface RunTypeRowEntry extends Pick<RunTypeRowRecord, 'id' | 'kind'>, Partial<Omit<RunTypeRowRecord, 'id' | 'kind'>> {}

export type RunTypeRelEntry = Partial<Record<(typeof RUN_TYPE_REL_KEYS)[number], RunTypeRel | readonly RunTypeRel[]>>;

/** A per-node runtype module (allModules). **/
export interface RunTypeEntry extends RunTypeRowEntry, Pick<RunTypeRecord, 'entryKind'> {
  deps?: EntryDepsThunk;
  ini?: RunTypeIni;
}

export interface RunTypeBundleEntry extends Pick<RunTypeBundleRecord, 'entryKind' | 'key'> {
  deps?: EntryDepsThunk;
  ini?: RunTypeIni;
  rows: readonly RunTypeRowEntry[];
  rels: readonly (RunTypeRelEntry | undefined)[];
}

/** A per-root facade module. **/
export interface RunTypeFacadeEntry extends Pick<RunTypeFacadeRecord, 'entryKind' | 'key'> {
  deps?: EntryDepsThunk;
}

export interface FnTypeEntry
  extends
    Pick<FnTypeRecord, 'familyTag' | 'rtFnHash' | 'typeName'>,
    Partial<Pick<FnTypeRecord, (typeof FN_TYPE_TRIMMED_KEYS)[number]>> {
  deps?: EntryDepsThunk;
}

export interface PureFnEntry
  extends
    Pick<PureFnRecord, 'entryKind' | 'key' | 'paramNames' | 'pureFnDependencies'>,
    Partial<Pick<PureFnRecord, 'code' | 'createPureFn'>> {
  deps?: EntryDepsThunk;
}

export type MissingEntry = Pick<MissingRecord, 'entryKind' | 'key'>;

/** The emitMode 'ts' twin of EntryTuple. **/
export type EntryObject = RunTypeEntry | RunTypeBundleEntry | RunTypeFacadeEntry | FnTypeEntry | PureFnEntry | MissingEntry;

/** Any emitted entry: a tuple (code / functions / both) or an object (ts). **/
export type InjectedEntry = EntryTuple | EntryObject;

// Fixed-head slot indexes, pinned at compile time against every keys array so
// a layout edit that moves a head slot fails the build here, not at runtime.
const SLOT_KIND = 0;
const SLOT_DEPS = 1;
const SLOT_KEY = 3;
const SLOT_ROWS = 4;
const SLOT_RELS = 5;
const _pinBundleRels: 'rels' = RUN_TYPE_BUNDLE_TUPLE_KEYS[SLOT_RELS];
void _pinBundleRels;
const _pinBundleHead: ['entryKind', 'deps', 'ini', 'key', 'rows'] = [
  RUN_TYPE_BUNDLE_TUPLE_KEYS[SLOT_KIND],
  RUN_TYPE_BUNDLE_TUPLE_KEYS[SLOT_DEPS],
  RUN_TYPE_BUNDLE_TUPLE_KEYS[2],
  RUN_TYPE_BUNDLE_TUPLE_KEYS[SLOT_KEY],
  RUN_TYPE_BUNDLE_TUPLE_KEYS[SLOT_ROWS],
];
const _pinFacadeHead: ['entryKind', 'deps', 'ini', 'key'] = [
  RUN_TYPE_FACADE_TUPLE_KEYS[SLOT_KIND],
  RUN_TYPE_FACADE_TUPLE_KEYS[SLOT_DEPS],
  RUN_TYPE_FACADE_TUPLE_KEYS[2],
  RUN_TYPE_FACADE_TUPLE_KEYS[SLOT_KEY],
];
const _pinFnTypeHead: ['familyTag', 'deps', 'ini', 'rtFnHash'] = [
  FN_TYPE_TUPLE_KEYS[SLOT_KIND],
  FN_TYPE_TUPLE_KEYS[SLOT_DEPS],
  FN_TYPE_TUPLE_KEYS[2],
  FN_TYPE_TUPLE_KEYS[SLOT_KEY],
];
const _pinPureFnHead: ['entryKind', 'deps', 'ini', 'key'] = [
  PURE_FN_TUPLE_KEYS[SLOT_KIND],
  PURE_FN_TUPLE_KEYS[SLOT_DEPS],
  PURE_FN_TUPLE_KEYS[2],
  PURE_FN_TUPLE_KEYS[SLOT_KEY],
];
const _pinMissingHead: ['entryKind', 'deps', 'ini', 'key'] = [
  MISSING_TUPLE_KEYS[SLOT_KIND],
  MISSING_TUPLE_KEYS[SLOT_DEPS],
  MISSING_TUPLE_KEYS[2],
  MISSING_TUPLE_KEYS[SLOT_KEY],
];
void _pinBundleHead;
void _pinFacadeHead;
void _pinFnTypeHead;
void _pinPureFnHead;
void _pinMissingHead;

// Runtime twin of TupleFrom: trimmed slots land as explicit undefined.
// Keys typed string: a native compiler has no lowering for `.length` on a `(keyof R)[]`.
// oxfmt-ignore
function tupleToRecord<R extends object>(keys: readonly string[], tuple: readonly unknown[]): R { // scriptc-allow SC6107
  const record: Record<string, unknown> = {};
  // scriptc reports its shared untyped-object helpers at the first write that uses them: this one.
  for (let index = 0; index < keys.length; index++) record[keys[index]] = tuple[index]; // scriptc-allow SC6107
  return record as R;
}

// The members every object entry may carry, read without knowing its kind.
interface EntryMembers {
  familyTag?: unknown;
  entryKind?: unknown;
  deps?: unknown;
  ini?: unknown;
  key?: unknown;
  rtFnHash?: unknown;
  id?: unknown;
}

// Object entries (emitMode 'ts') name what a tuple holds by slot; these read either form.
const asMembers = (entry: unknown): EntryMembers => entry as EntryMembers;
const asSlots = (entry: unknown): readonly unknown[] => entry as readonly unknown[];

// oxfmt-ignore
function entryKindOf(entry: unknown): unknown { // scriptc-allow SC6107
  if (Array.isArray(entry)) return asSlots(entry)[SLOT_KIND];
  const members = asMembers(entry);
  return members.familyTag !== undefined ? members.familyTag : members.entryKind;
}

// oxfmt-ignore
function entryDeps(entry: unknown): EntryDepsThunk | undefined { // scriptc-allow SC6107
  const deps: unknown = Array.isArray(entry) ? asSlots(entry)[SLOT_DEPS] : asMembers(entry).deps;
  return deps as EntryDepsThunk | undefined;
}

// oxfmt-ignore
function entryIni(entry: unknown): RunTypeIni | undefined { // scriptc-allow SC6107
  const ini: unknown = Array.isArray(entry) ? asSlots(entry)[2] : asMembers(entry).ini;
  return ini as RunTypeIni | undefined;
}

// oxfmt-ignore
function isEntryObject(value: unknown): boolean { // scriptc-allow SC6107
  if (typeof value !== 'object' || value === null || Array.isArray(value)) return false;
  const members = asMembers(value);
  const deps = members.deps;
  if (deps !== undefined && typeof deps !== 'function') return false;
  if (typeof members.familyTag === 'string') return typeof members.rtFnHash === 'string';
  if (typeof members.entryKind !== 'number') return false;
  return typeof (members.entryKind === KIND_RUN_TYPE ? members.id : members.key) === 'string';
}

/** Tells an injected entry from a value-first schema, a string id or undefined; a dep-less tuple's key decides. **/
// oxfmt-ignore
export function isEntryTuple(value: unknown): value is InjectedEntry { // scriptc-allow SC6107
  if (isMissingTuple(value)) return true;
  if (!Array.isArray(value)) return isEntryObject(value);
  const slots = asSlots(value);
  if (slots.length <= SLOT_KEY) return false;
  const deps = slots[SLOT_DEPS];
  return (typeof deps === 'function' || deps === undefined) && typeof slots[SLOT_KEY] === 'string';
}

/** The cache key an entry registers under. **/
// oxfmt-ignore
export function entryTupleKey(entry: unknown): string { // scriptc-allow SC6107
  if (Array.isArray(entry)) return asSlots(entry)[SLOT_KEY] as string;
  const members = asMembers(entry);
  const key: unknown =
    members.familyTag !== undefined ? members.rtFnHash : members.entryKind === KIND_RUN_TYPE ? members.id : members.key;
  return key as string;
}

/** True for the KindMissing stub the Go side emits for dropped entries; stubs register nothing and consumers
 *  degrade to their family identity fallback. **/
// oxfmt-ignore
export function isMissingTuple(value: unknown): boolean { // scriptc-allow SC6107
  if (Array.isArray(value)) return asSlots(value)[SLOT_KIND] === KIND_MISSING;
  return typeof value === 'object' && value !== null && asMembers(value).entryKind === KIND_MISSING;
}

// oxfmt-ignore
function bundleRows(entry: unknown): readonly unknown[] { // scriptc-allow SC6107
  const rows: unknown = Array.isArray(entry) ? asSlots(entry)[SLOT_ROWS] : (entry as RunTypeBundleEntry).rows;
  return (rows ?? []) as readonly unknown[];
}

// oxfmt-ignore
function bundleRels(entry: unknown): readonly unknown[] { // scriptc-allow SC6107
  const rels: unknown = Array.isArray(entry) ? asSlots(entry)[SLOT_RELS] : (entry as RunTypeBundleEntry).rels;
  return (rels ?? []) as readonly unknown[];
}

const RUN_TYPE_FIELD_KEY_LIST: readonly string[] = [...RUN_TYPE_FIELD_KEYS]; // scriptc-allow SC6001
const RUN_TYPE_TUPLE_KEY_LIST: readonly string[] = [...RUN_TYPE_TUPLE_KEYS]; // scriptc-allow SC6001
const FN_TYPE_TUPLE_KEY_LIST: readonly string[] = [...FN_TYPE_TUPLE_KEYS]; // scriptc-allow SC6001
const PURE_FN_TUPLE_KEY_LIST: readonly string[] = [...PURE_FN_TUPLE_KEYS]; // scriptc-allow SC6001

// oxfmt-ignore
function rowRecord(row: unknown): RunTypeRowRecord { // scriptc-allow SC6107
  return Array.isArray(row) ? tupleToRecord<RunTypeRowRecord>(RUN_TYPE_FIELD_KEY_LIST, asSlots(row)) : (row as RunTypeRowRecord);
}

// oxfmt-ignore
function rowId(row: unknown): string { // scriptc-allow SC6107
  const id: unknown = Array.isArray(row) ? asSlots(row)[0] : (row as RunTypeRowEntry).id;
  return id as string;
}

// oxfmt-ignore
function relAt(relRow: unknown, slot: number): unknown { // scriptc-allow SC6107
  if (Array.isArray(relRow)) return asSlots(relRow)[slot];
  // Line-level allow too: it covers the per-class read branch scriptc adds once a class instance reaches untyped code.
  return (relRow as Record<string, unknown>)[RUN_TYPE_REL_KEYS[slot]]; // scriptc-allow SC6107
}

// oxfmt-ignore
function recordOf<R extends object>(keys: readonly string[], entry: unknown): R { // scriptc-allow SC6107
  return Array.isArray(entry) ? tupleToRecord<R>(keys, asSlots(entry)) : (entry as R);
}

// =============================================================================
// Per-family entry metadata.
// =============================================================================

interface FamilyMeta {
  fnID: string;
  args: () => CompiledFnArgs;
  defaultParamValues: () => CompiledFnArgs;
  noop: AnyFn;
}

const noopTrue = () => true;
const noopIdentity = (v: unknown) => v;
const noopErrors = (_v: unknown, _pth: unknown, er: unknown) => er || []; // scriptc-allow SC6107
const noopStringify = (v: unknown) => JSON.stringify(v);
const noopParse = (s: unknown) => JSON.parse(s as string); // scriptc-allow SC6107

const noopMock = (_call: unknown): unknown => {
  throw new Error('[mion] a mock function is never a noop.');
};

const valueArgs = () => ({vλl: 'v'}) as CompiledFnArgs;
const valueDefaults = (): CompiledFnArgs => ({vλl: ''});
const errorArgs = () => ({vλl: 'v', pλth: 'pth', εrr: 'er'}) as CompiledFnArgs;
const errorDefaults = (): CompiledFnArgs => ({vλl: '', pλth: '[]', εrr: '[]'});

const mockArgs = () => ({vλl: 'c'}) as CompiledFnArgs;

const valueShaped = (fnID: string, noop: AnyFn): FamilyMeta => ({fnID, args: valueArgs, defaultParamValues: valueDefaults, noop});

const errorShaped = (fnID: string): FamilyMeta => ({fnID, args: errorArgs, defaultParamValues: errorDefaults, noop: noopErrors}); // scriptc-allow SC6107

// Keyed by the tuple's slot-0 family tag. The seven JSON-composite tags borrow the metadata of their host family
// (Go: constants.JsonCompositeHostTags) EXCEPT the noop fn: a composite's identity is native JSON, so a noop
// composite tuple must register JSON.stringify (encoder tags) / JSON.parse (decoder tags) — noopIdentity would
// silently return the raw value / unparsed string.
// Exported for the coverage test only: a missing tag silently falls back to identity, so a validator answers true.
export const familyMeta: Record<string, FamilyMeta> = {
  val: valueShaped('val', noopTrue), // scriptc-allow SC6107
  verr: errorShaped('verr'),
  // The fused validators behind `{checkUnknowns: true}` — same shapes and noops as their plain twins (a noop
  // entry is an any/unknown root, which declares no keys, so nothing can be undeclared in it either).
  vst: valueShaped('vst', noopTrue),
  vest: errorShaped('vest'),
  // The union-scoped validators behind `{checkUnionUnknowns: true}` — same shapes and noops again.
  vuk: valueShaped('vuk', noopTrue),
  veuk: errorShaped('veuk'),
  pj: valueShaped('pj', noopIdentity), // scriptc-allow SC6107
  rj: valueShaped('rj', noopIdentity),
  pjs: valueShaped('pjs', noopIdentity),
  // compact strategy: cj builds the positional array, cjr rebuilds the keyed object.
  cj: valueShaped('cj', noopIdentity),
  cjr: valueShaped('cjr', noopIdentity),
  // rjs is the clone restore.
  rjs: valueShaped('rjs', noopIdentity),
  ruk: valueShaped('ruk', noopIdentity),
  // removeUnknownKeys under `sharedValues: 'share'` / `'refuse'`: same shape and noop.
  ruks: valueShaped('ruks', noopIdentity),
  rukr: valueShaped('rukr', noopIdentity),
  // Name card: its typeName slot carries the build-time class name registerClassSerializer's name lane keys on.
  csr: valueShaped('csr', noopIdentity),
  fmt: valueShaped('fmt', noopIdentity),
  // The argument is the mock call, not a value.
  mk: {fnID: 'mk', args: mockArgs, defaultParamValues: valueDefaults, noop: noopMock},
  // jsonSchema documents: the fn RETURNS the document (its `v` arg is unused); a noop would say "any value".
  jsc: valueShaped('jsc', () => ({})), // scriptc-allow SC6107
  // JSON composites: encoder tags host on pj metadata, decoder tags on rj, but their noop is native JSON.
  jeCL: valueShaped('pj', noopStringify), // scriptc-allow SC6107
  jeMU: valueShaped('pj', noopStringify),
  jeCO: valueShaped('pj', noopStringify),
  jdCL: valueShaped('rj', noopParse),
  jdMU: valueShaped('rj', noopParse),
  jdCO: valueShaped('rj', noopParse),
  // parseClone: plain, checkUnknowns, checkUnionUnknowns.
  prs: valueShaped('prs', noopIdentity),
  prst: valueShaped('prst', noopIdentity),
  pruk: valueShaped('pruk', noopIdentity),
  // parseMutate / parseCompact strategies.
  prm: valueShaped('prm', noopIdentity),
  prmt: valueShaped('prmt', noopIdentity),
  prmk: valueShaped('prmk', noopIdentity),
  prc: valueShaped('prc', noopIdentity),
  prck: valueShaped('prck', noopIdentity),
  // JSON parse composites: host on rj metadata, noop is native JSON.parse.
  jpCL: valueShaped('rj', noopParse),
  jpCLS: valueShaped('rj', noopParse),
  jpCLU: valueShaped('rj', noopParse),
  jpMU: valueShaped('rj', noopParse),
  jpMUS: valueShaped('rj', noopParse),
  jpMUU: valueShaped('rj', noopParse),
  jpCO: valueShaped('rj', noopParse),
  jpCOU: valueShaped('rj', noopParse),
};

// =============================================================================
// Tuple registration
// =============================================================================

// Keys whose subtree already registered — prunes the recursive walk across calls. The prune holds only while the
// entry is still in the registry (`removeFromRTCache` / `removeRunType` drop one, and the next injection must
// register it again), so collectClosure re-checks the registry before trusting a processed key. Cycles inside
// one call are cut by the per-call `visiting` set instead.
const processedKeys = new Set<string>();

/** Registers `root`'s dependency closure, children first, then runs each new entry's ini. Idempotent per key. **/
// oxfmt-ignore
export function initFromTuple(root: unknown): void { // scriptc-allow SC6107
  if (isMissingTuple(root)) return;
  if (!isEntryTuple(root)) return;
  const utils = getRTUtils();
  const fresh: unknown[] = [];
  collectClosure(root, utils, fresh, new Set<string>());
  // Phase 2: every referenced entry now exists, so a ref lookup always resolves, cycles included.
  for (const entry of fresh) {
    if (entryKindOf(entry) === KIND_RUN_TYPE_BUNDLE) wireBundleRelations(utils, entry);
    const ini = entryIni(entry);
    if (typeof ini === 'function') ini(utils);
  }
}

// Runs in phase 2, after every row is registered, so a relation target always resolves; index refs have no TDZ.
// A `rels` shorter than `rows` means the tail rows are leaves.
// oxfmt-ignore
function wireBundleRelations(utils: RTUtils, bundle: unknown): void { // scriptc-allow SC6107
  const rows = bundleRows(bundle);
  const rels = bundleRels(bundle);
  const added = addedRows.get(bundle as object);
  if (rels.length === 0 || !added) return;
  const byIndex = rows.map((row) => utils.getRunType(rowId(row)));
  const resolve = (rel: unknown): unknown =>
    // oxfmt-ignore
    typeof rel === 'number' ? byIndex[rel] : typeof rel === 'string' ? utils.getRunType(rel) : rel; // scriptc-allow SC6107
  // Only the rows this module registered: a row another module already wired may be in use.
  for (const i of added) {
    const relRow = rels[i];
    if (!relRow) continue; // leaf row: no relations
    const runType = byIndex[i];
    if (!runType) continue;
    for (let slot = 0; slot < RUN_TYPE_REL_KEYS.length; slot++) {
      const value = relAt(relRow, slot);
      if (value === undefined) continue;
      // Named, as a computed key makes every scriptc class method dynamic (computed-write-class-dispatch).
      // Each cast sits in its own case because scriptc checks it at runtime.
      const key = RUN_TYPE_REL_KEYS[slot];
      switch (key) {
        case 'child': runType.child = resolve(value) as RunType; break;
        case 'children': runType.children = (value as readonly unknown[]).map(resolve) as RunType[]; break;
        case 'index': runType.index = resolve(value) as RunType; break;
        case 'return': runType.return = resolve(value) as RunType; break;
        case 'indexType': runType.indexType = resolve(value) as RunType; break;
        case 'parameters': runType.parameters = (value as readonly unknown[]).map(resolve) as RunType[]; break;
        case 'safeUnionChildren': runType.safeUnionChildren = (value as readonly unknown[]).map(resolve) as RunType[]; break;
        case 'unionDiscriminators': runType.unionDiscriminators = (value as readonly unknown[]).map(resolve); break;
        case 'typeMeta': runType.typeMeta = (value as readonly unknown[]).map(resolve); break;
        case 'typeArguments': runType.typeArguments = (value as readonly unknown[]).map(resolve) as RunType[]; break;
        case 'arguments': runType.arguments = (value as readonly unknown[]).map(resolve) as RunType[]; break;
        case 'extendsArguments': runType.extendsArguments = (value as readonly unknown[]).map(resolve) as RunType[]; break;
        case 'implements': runType.implements = (value as readonly unknown[]).map(resolve) as RunType[]; break;
        case 'extends': runType.extends = (value as readonly unknown[]).map(resolve) as RunType[]; break;
        default: { const unhandled: never = key; throw new Error(`unknown relation slot ${String(unhandled)}`); }
      }
    }
  }
}

// Post-order, so deps register before their dependents; `visiting` ends cycles.
// processedKeys skips subtrees an earlier root registered, while the registry still holds them.
// oxfmt-ignore
function collectClosure(entry: unknown, utils: RTUtils, fresh: unknown[], visiting: Set<string>): void { // scriptc-allow SC6107
  if (!isEntryTuple(entry) || isMissingTuple(entry)) return;
  const key = entryTupleKey(entry);
  if (visiting.has(key)) return;
  visiting.add(key);
  const deps = entryDeps(entry);
  if (processedKeys.has(key) && isStillRegistered(utils, entry)) {
    // a filled entry's deps may be code-only copies too, so walk them only then: the prune stays for everything else
    if (fillLiveFactory(utils, entry, key) && deps) for (const dep of deps()) collectClosure(dep, utils, fresh, visiting);
    return;
  }
  processedKeys.add(key);
  if (deps) for (const dep of deps()) collectClosure(dep, utils, fresh, visiting);
  if (registerTuple(utils, entry)) fresh.push(entry);
  else fillLiveFactory(utils, entry, key);
}

const CREATE_RT_FN_SLOT = FN_TYPE_TUPLE_KEYS.indexOf('createRTFn');
const CREATE_PURE_FN_SLOT = PURE_FN_TUPLE_KEYS.indexOf('createPureFn');

// First registration wins: a later live factory fills a code-only copy, for hosts without `new Function`.
// oxfmt-ignore
function fillLiveFactory(utils: RTUtils, entry: unknown, key: string): boolean { // scriptc-allow SC6107
  const kind = entryKindOf(entry);
  if (typeof kind === 'string') {
    const createRTFn: unknown = Array.isArray(entry) ? asSlots(entry)[CREATE_RT_FN_SLOT] : (entry as FnTypeEntry).createRTFn;
    const existing = getRTFnCaches().rtFnsCache[key] as Mutable<CompiledTypeFn> | undefined;
    if (!createRTFn || !existing || existing.fn || existing.createRTFn) return false;
    existing.createRTFn = createRTFn as CompiledTypeFn['createRTFn'];
    return true;
  }
  if (kind !== KIND_PURE_FN) return false;
  const createPureFn: unknown = Array.isArray(entry) ? asSlots(entry)[CREATE_PURE_FN_SLOT] : (entry as PureFnEntry).createPureFn;
  const existing = utils.getCompiledPureFnByKey(key);
  if (!createPureFn || !existing || existing.fn || existing.createPureFn) return false;
  existing.createPureFn = createPureFn as CompiledPureFunction['createPureFn'];
  return true;
}

// Keeps the cross-call prune from hiding an entry a removal dropped.
// False for a facade: each file has its own under one type id, and only one that mocks the type lists its transform.
// A bundle counts by its FIRST row: a removal drops rows wholesale, and checking all would cost O(rows) per call.
// oxfmt-ignore
function isStillRegistered(utils: RTUtils, entry: unknown): boolean { // scriptc-allow SC6107
  const kind = entryKindOf(entry);
  const key = entryTupleKey(entry);
  if (typeof kind === 'string') return utils.hasRTFn(key);
  if (kind === KIND_RUN_TYPE) return utils.hasRunType(key);
  if (kind === KIND_PURE_FN) return utils.hasPureFnByKey(key);
  if (kind === KIND_RUN_TYPE_BUNDLE) {
    const rows = bundleRows(entry);
    return rows.length === 0 || utils.hasRunType(rowId(rows[0]));
  }
  return false;
}

/** True when the entry was newly added, which queues it for phase 2. **/
// oxfmt-ignore
function registerTuple(utils: RTUtils, entry: unknown): boolean { // scriptc-allow SC6107
  const kind = entryKindOf(entry);
  if (typeof kind === 'string') return registerTypeFnTuple(utils, recordOf<FnTypeRecord>(FN_TYPE_TUPLE_KEY_LIST, entry));
  if (kind === KIND_RUN_TYPE_BUNDLE) return registerRunTypeBundle(utils, entry);
  if (kind === KIND_RUN_TYPE) return registerRunTypeTuple(utils, recordOf<RunTypeRecord>(RUN_TYPE_TUPLE_KEY_LIST, entry));
  if (kind === KIND_PURE_FN) return registerPureFnTuple(utils, recordOf<PureFnRecord>(PURE_FN_TUPLE_KEY_LIST, entry));
  // A facade registers nothing: its data arrived through its bundle dep.
  return false;
}

// Ref slots start undefined until an ini patches them (the bundle footer, or the per-node ini under allModules).
// Every field written by name (computed-write-class-dispatch); row fields in wire order.
function runTypeEntryFromRecord(record: RunTypeRowRecord): RunType {
  return {
    child: undefined,
    index: undefined,
    return: undefined,
    indexType: undefined,
    parameters: undefined,
    children: undefined,
    safeUnionChildren: undefined,
    unionDiscriminators: undefined,
    typeMeta: undefined,
    typeArguments: undefined,
    arguments: undefined,
    extendsArguments: undefined,
    implements: undefined,
    extends: undefined,
    classType: undefined,
    id: record.id,
    kind: record.kind,
    subKind: record.subKind,
    typeName: record.typeName,
    name: record.name,
    literal: record.literal,
    optional: record.optional,
    readonly: record.readonly,
    isAbstract: record.isAbstract,
    isStatic: record.isStatic,
    visibility: record.visibility,
    isSafeName: record.isSafeName,
    position: record.position,
    isCircular: record.isCircular,
    flags: record.flags,
    description: record.description,
    defaultVal: record.defaultVal,
    enumVal: record.enumVal,
    values: record.values,
    notSupported: record.notSupported,
    nonEnumerable: record.nonEnumerable,
    jsonMaxBytes: record.jsonMaxBytes,
    absent: record.absent,
    fixedWire: record.fixedWire,
  } satisfies Record<keyof RunTypeRowRecord | RunTypeRelKey | 'classType', unknown>;
}

// A per-node module (allModules). Re-registration is skipped so a footer-patched entry is never reset.
function registerRunTypeTuple(utils: RTUtils, record: RunTypeRecord): boolean {
  if (utils.hasRunType(record.id)) return false;
  utils.addRunType(record.id, runTypeEntryFromRecord(record)); // scriptc-allow SC6001
  return true;
}

// The rows each data module registered itself, so its relations wire only those.
const addedRows = new WeakMap<object, number[]>();

// registerRunTypeBundle skips a row already registered, so a footer-patched entry in use is never reset.
// The combined ini re-running over it is safe: footer assignments are deterministic constants.
// A root's size limit rides only the module reflecting it as a root, so it is copied onto a row registered without one.
// oxfmt-ignore
function registerRunTypeBundle(utils: RTUtils, bundle: unknown): boolean { // scriptc-allow SC6107
  const rows = bundleRows(bundle);
  const added: number[] = [];
  // oxfmt-ignore
  rows.forEach((row, index) => { // scriptc-allow SC6107
    const record = rowRecord(row);
    const existing = utils.getRunType(record.id);
    if (!existing) {
      utils.addRunType(record.id, runTypeEntryFromRecord(record));
      added.push(index);
    } else if (existing.jsonMaxBytes === undefined && record.jsonMaxBytes !== undefined) {
      existing.jsonMaxBytes = record.jsonMaxBytes;
    }
  });
  if (added.length) addedRows.set(bundle as object, added);
  return added.length > 0;
}

function registerTypeFnTuple(utils: RTUtils, record: FnTypeRecord): boolean {
  if (utils.hasRTFn(record.rtFnHash)) return false;
  const meta = familyMeta[record.familyTag];
  if (!meta) return false; // unknown future family — leave to the identity fallback
  const isNoop = record.isNoop === true;
  const entry: CompiledTypeFn = {
    rtFnHash: record.rtFnHash,
    fnID: meta.fnID,
    familyTag: record.familyTag,
    typeName: record.typeName,
    args: meta.args(),
    defaultParamValues: meta.defaultParamValues(),
    // undefined in `functions` mode — entryCode derives it lazily from createRTFn.
    code: record.code,
    isNoop,
    rtDependencies: record.rtDependencies,
    pureFnDependencies: record.pureFnDependencies,
    createRTFn:
      record.alwaysThrowMessage !== undefined
        ? (utils.alwaysThrowFactory(record.alwaysThrowMessage) as CompiledTypeFn['createRTFn']) // scriptc-allow SC6107
        : record.createRTFn,
    fn: isNoop ? (meta.noop as CompiledTypeFn['fn']) : undefined,
    alwaysThrowMessage: record.alwaysThrowMessage,
  };
  utils.addToRTCache(entry);
  return true;
}

function registerPureFnTuple(utils: RTUtils, record: PureFnRecord): boolean {
  // Untracked lookup: the id comes off an emitted entry, so the build has no reference to track.
  if (utils.hasPureFnByKey(record.key)) return false;
  const entry: CompiledPureFunction = {
    id: record.key,
    paramNames: record.paramNames,
    // undefined in `functions` mode — nobody reads a pure fn's code at runtime.
    code: record.code,
    pureFnDependencies: record.pureFnDependencies,
    // undefined in `code` mode — initPureFunction reconstructs via new Function.
    createPureFn: record.createPureFn,
    fn: undefined,
  };
  utils.addPureFn(record.key, entry);
  return true;
}

// =============================================================================
// createX-side resolution
// =============================================================================

/** A multi-family `InjectTypeFnArgs` slot holds one entry per family, in the order the names are written. **/
// oxfmt-ignore
export function entryTupleAt(injected: unknown, index: number): unknown { // scriptc-allow SC6107
  const entries = injected as readonly unknown[] | undefined;
  return entries ? entries[index] : undefined;
}

/** `runTypeId` is a value-first schema's runtime `.id`: it replaces the injected type id, keeping the key's fnHash. */
// oxfmt-ignore
export function resolveEntryTupleFn<F extends AnyFn>( // scriptc-allow SC6107
  fnName: string,
  identityFn: F,
  runTypeId: string | undefined,
  injected: unknown
): F {
  const utils = getRTUtils();
  if (isMissingTuple(injected)) return identityFn;
  if (!isEntryTuple(injected)) {
    if (runTypeId === undefined) {
      throw new Error(
        `${fnName}(): no id injected. @mionjs/devtools must be active for ${fnName} to dispatch to a precompiled factory.`
      );
    }
    // knowsType, not hasRunType — the reflection graph is demand-driven, so fn entries must count as known too.
    if (utils.knowsType(runTypeId)) return identityFn;
    throw new Error(`${fnName}(): no RTCompiledFn entry for run-type id "${runTypeId}" in rtUtils.`);
  }
  initFromTuple(injected);
  let key = entryTupleKey(injected);
  if (runTypeId !== undefined) key = key.slice(0, FN_HASH_LEN) + '_' + runTypeId;
  const typeId = key.slice(FN_HASH_LEN + 1);
  const entry = utils.getRT(key);
  // `{rejectCircularRefs: true}` is baked into `key` at build time: an armed call resolves its own self-guarding entry.
  // Held as unknown first: a native compiler refuses casting a variadic fn type to a narrower signature.
  const fn: unknown = entry?.fn;
  if (entry) return fn as F;
  // Only the schema form's id substitution can miss: the build always renders the entry's own key.
  // knowsType counts fn entries too, so the outcome does not depend on whether anything reflected the type.
  if (utils.knowsType(typeId)) return identityFn;
  throw new Error(
    `${fnName}(): no RTCompiledFn entry for "${key}" in rtUtils. The build pipeline didn't emit a factory for that runtype.`
  );
}
