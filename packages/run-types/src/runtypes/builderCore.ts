// The shared value-first BUILDER primitives every builder under `formats/` and `schema/` is constructed from.
// They live in the neutral `runtypes/` layer so neither authoring surface depends on the other and `formats/` stays self-contained.
// Runtime deps are only the registry (`rtUtils.ts`) and the entry-tuple decoder (`entryTuple.ts`).

import {getRTUtils} from './rtUtils.ts';
import {entryTupleKey, initFromTuple, isEntryTuple} from './entryTuple.ts';
import type {RunType} from './types.ts';
import type {InjectRunTypeId} from '../markers.ts';
import type {BrandArg} from './builderTypes.ts';

// ───────────────────────────── builderResult ────────────────────────
//
// Each builder is an INJECTABLE MARKER (Tier 2): @mionjs/devtools fills the trailing `id?: InjectRunTypeId<…>` with the resolved structural id.

/** The keys that tell a run-type argument from a params bag; a stand-in copies them from its carrier. **/
export const RUN_TYPE_LIKE_KEYS: readonly string[] = ['kind', 'type', '__rtType'];

/** Resolves the live RunType node for an injected id: the exact node the type compiler produces for the builder's return type. **/
// With no id (nested inside a composer, which the scanner reflects whole) or before the cache module has loaded, the `carrier` is returned instead.
// oxfmt-ignore
export function builderResult<T, C extends object>(id: InjectRunTypeId<T> | string | undefined, carrier: C): RunType<T> { // scriptc-allow SC6107
  // The plugin injects the runtype's entry: registering it brings in the type graph, children included, and yields the id.
  // A bare string id keeps working for callers that pre-resolved it.
  let resolvedId: string | undefined = typeof id === 'string' ? id : undefined;
  if (isEntryTuple(id)) {
    initFromTuple(id);
    resolvedId = entryTupleKey(id);
  }
  if (resolvedId !== undefined) {
    const runType = getRTUtils().getRunType(resolvedId);
    if (runType) return runType as RunType<T>; // scriptc-allow SC6001
  }
  // An empty `id` is the one member `RunType` requires: a scriptc build checks the cast.
  // The carrier rides under its own key: an object builder's property names can clash with RunType's.
  const members = carrier as unknown as Record<string, unknown>;
  const standIn: Record<string, unknown> = {id: '', carrier};
  for (const key of RUN_TYPE_LIKE_KEYS) if (key in members) standIn[key] = members[key]; // scriptc-allow SC6107
  return standIn as unknown as RunType<T>;
}

/** `string({…}, brand('UserId'))` opts the leaf INTO a nominal `Format*<P, 'UserId'>`, matching the type-first `String<P, 'UserId'>`. **/
// TS-only: the Go scanner reads the brand off the reflected `LeafType<…, B>`, NOT off this object, so the builder discards it at runtime.
// It rides BEFORE the trailing id slot — an object, never confused with the id string.
export function brand<const B extends string>(name: B): BrandArg<B> {
  return {__rtBrandName: name};
}

/** A builder's params bag, also the carrier's `formatParams`. **/
export type ParamsBag = Record<string, unknown>;

/** Excludes entries: in emitMode ts they are plain objects too. **/
export function isParamsBag(arg: unknown): arg is ParamsBag {
  return typeof arg === 'object' && arg !== null && !Array.isArray(arg) && !isEntryTuple(arg);
}

/** The plugin appends the resolved id as the TRAILING argument, and the params and brand slots before it are never strings, so the id is the last string. **/
// Before injection there is no string argument, so the builder falls back to the carrier.
export function lastInjectedId(first: unknown, second?: unknown, third?: unknown): string | undefined {
  return injectedIdOf(third) ?? injectedIdOf(second) ?? injectedIdOf(first);
}

function injectedIdOf(arg: unknown): string | undefined {
  if (typeof arg === 'string') return arg;
  if (!isEntryTuple(arg)) return undefined;
  // The params and brand slots before it never carry an entry's kind members, so detection is unambiguous.
  initFromTuple(arg);
  return entryTupleKey(arg);
}

/** A no-param builder for a FIXED named format `T` (`Email`, `Int8`), used by stringFormats.ts / numberFormats.ts / bigintFormats.ts. **/
// The only param is the injected `InjectRunTypeId<T>` brand, so the scanner reflects `T` and the value-first id matches the type-first alias.
// `tag` is the Go format name, carried only on the fallback carrier.
export function presetBuilder<T>(tag: string): (id?: InjectRunTypeId<T>) => RunType<T> {
  return (id?: InjectRunTypeId<T>) => builderResult(id, {type: tag}); // scriptc-allow SC6107
}
