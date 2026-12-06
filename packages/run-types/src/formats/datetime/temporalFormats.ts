// Temporal format TYPE aliases and builders, opt-in via the `@mionjs/run-types/formats/temporal`
// subpath (NOT re-exported from the root `formats` surface) so consumers who don't use Temporal never
// need the Temporal lib. This file deliberately has NO `/// <reference lib="esnext.temporal" />`: the
// Go scanner's inferred-program path cannot load that lib, so a reference
// here would make `Temporal.*` resolve to `any` DURING THE SCAN, collapse the `& {brand}` intersection
// and silently drop the bounds. Temporal must instead be globally available to the scanned program
// (the consumer's own tsconfig `lib`, or test/support/temporal-ambient.d.ts); when it is not, the
// scanner raises marker-temporal-lib-missing rather than emit a no-op validator. The brand intersection is written INLINE
// rather than through `TypeFormat` because naming `Temporal.*` in the root `runtypes/typeFormat.ts`
// would force the Temporal lib on every marker consumer, and the scanner detects a format brand
// structurally anyway. Each bound is an absolute Temporal string literal in the type's own ISO form OR
// a relative `now±P…` ISO-8601 duration; Go validates the grammar and the per-type duration-component
// restriction (Instant/PlainTime → time units, PlainDate/PlainYearMonth → date units, PlainDateTime/
// ZonedDateTime → both) and emits `Temporal.X.compare(value, bound) >= 0/<= 0`.

import type {__rtFormatName, __rtFormatParams} from '../../runtypes/sentinelKeys.ts';

import {presetFormat} from '../string/stringFormats.ts';
import type {MinMax} from './dateTimeParams.ts';
import type {RunType} from '../../runtypes/types.ts';
import type {CompTimeArgs, InjectRunTypeId} from '../../markers.ts';
import type {ExactParams, TemporalFormatByTag, TemporalBaseByTag} from '../../runtypes/builderTypes.ts';

// PlainMonthDay (no static compare) and Duration (a length, not an instant) are intentionally absent:
// they have no min/max ordering semantics.

// Guarded references to the global `Temporal.*` instance types: each resolves to the REAL type when
// the consumer's `lib` provides the Temporal namespace and degrades when it does NOT, so the published
// `.d.ts` never forces the Temporal lib on a consumer who doesn't use these formats (the root marker
// surface loads this file transitively). Reading `{prototype: infer I}` off the constructor value
// works whether `Temporal.X` is declared as a class or an interface + constructor const.
// TWO fallbacks, chosen by the POSITION the reference sits in:
//   • `unknown` (TemporalInstanceOf) for the brand aliases and the base map below — INTERSECTION
//     positions, where `unknown & {brand}` keeps the brand structurally detectable and `any` would
//     collapse it.
//   • `never` (TemporalInstanceOrNever) for the DataOnlyNativeExtra augmentation — a UNION-KEEP
//     position, where `unknown` absorbs `DataOnlyNative` and silently collapses `DataOnly<T>` to the
//     IDENTITY for every consumer without the Temporal lib; `never` vanishes from the union instead.
type TemporalInstanceOf<K extends string> = typeof globalThis extends {Temporal: Record<K, {prototype: infer I}>} ? I : unknown;
type TemporalInstanceOrNever<K extends string> = typeof globalThis extends {Temporal: Record<K, {prototype: infer I}>}
  ? I
  : never;

type TInstant = TemporalInstanceOf<'Instant'>;
type TZonedDateTime = TemporalInstanceOf<'ZonedDateTime'>;
type TPlainDate = TemporalInstanceOf<'PlainDate'>;
type TPlainTime = TemporalInstanceOf<'PlainTime'>;
type TPlainDateTime = TemporalInstanceOf<'PlainDateTime'>;
type TPlainYearMonth = TemporalInstanceOf<'PlainYearMonth'>;
type TPlainMonthDay = TemporalInstanceOf<'PlainMonthDay'>;
type TDuration = TemporalInstanceOf<'Duration'>;

export type Instant<P extends MinMax = MinMax> = TInstant & {
  readonly [__rtFormatName]?: 'temporalInstant';
  readonly [__rtFormatParams]?: P;
};

export type ZonedDateTime<P extends MinMax = MinMax> = TZonedDateTime & {
  readonly [__rtFormatName]?: 'temporalZonedDateTime';
  readonly [__rtFormatParams]?: P;
};

export type PlainDate<P extends MinMax = MinMax> = TPlainDate & {
  readonly [__rtFormatName]?: 'temporalPlainDate';
  readonly [__rtFormatParams]?: P;
};

export type PlainTime<P extends MinMax = MinMax> = TPlainTime & {
  readonly [__rtFormatName]?: 'temporalPlainTime';
  readonly [__rtFormatParams]?: P;
};

export type PlainDateTime<P extends MinMax = MinMax> = TPlainDateTime & {
  readonly [__rtFormatName]?: 'temporalPlainDateTime';
  readonly [__rtFormatParams]?: P;
};

export type PlainYearMonth<P extends MinMax = MinMax> = TPlainYearMonth & {
  readonly [__rtFormatName]?: 'temporalPlainYearMonth';
  readonly [__rtFormatParams]?: P;
};

// The type a no-params builder call (`temporal.instant()`) returns, so it converges with the
// type-first `Temporal.Instant` id instead of carrying a `FormatTemporal*` brand for empty params.
// Kept beside the branded aliases so the Temporal-lib coupling stays in this module (define.ts
// indexes this map by authoring tag and never names `Temporal.*` directly).
export interface TemporalBaseByFormatName {
  temporalInstant: TInstant;
  temporalZonedDateTime: TZonedDateTime;
  temporalPlainDate: TPlainDate;
  temporalPlainTime: TPlainTime;
  temporalPlainDateTime: TPlainDateTime;
  temporalPlainYearMonth: TPlainYearMonth;
  // PlainMonthDay / Duration have no min/max ordering, so they appear ONLY here: no `FormatTemporal*`
  // brand, no `LeafType` / `TemporalFormatByTag` row, and no-param-only value-first builders.
  temporalPlainMonthDay: TPlainMonthDay;
  temporalDuration: TDuration;
}

// The orderable subset as a map, so `keyof` drives the door's accepted `rtFormat` names.
export interface TemporalFormatParamsByName {
  temporalInstant: MinMax;
  temporalZonedDateTime: MinMax;
  temporalPlainDate: MinMax;
  temporalPlainTime: MinMax;
  temporalPlainDateTime: MinMax;
  temporalPlainYearMonth: MinMax;
}

// ─────────────────────── DataOnly augmentation ──────────────────────
// Opts the 8 TC39 Temporal types into `DataOnly`'s KEEP set: the RT validates Temporal by
// `instanceof` / native identity, NOT by structural projection. The augmentation lives HERE, in the
// lib-coupled `formats/temporal` subpath, so core `runtypes/dataOnly.ts` never forces the Temporal lib
// on non-Temporal consumers. Only the VALUE union `DataOnlyNativeExtra[keyof …]` is read by
// `DataOnly`; the keys are arbitrary labels.
// ⚠️ These members MUST use the `never`-falling guard, not the `unknown` one: in DataOnly's union
// keep-list an `unknown` member absorbs the whole union and collapses `DataOnly<T>` to the identity
// for every consumer without the Temporal lib. Pinned by test/types/dataonlyTemporalPosture.test.ts.
declare module '../../runtypes/dataOnly.ts' {
  interface DataOnlyNativeExtra {
    temporalInstant: TemporalInstanceOrNever<'Instant'>;
    temporalZonedDateTime: TemporalInstanceOrNever<'ZonedDateTime'>;
    temporalPlainDate: TemporalInstanceOrNever<'PlainDate'>;
    temporalPlainTime: TemporalInstanceOrNever<'PlainTime'>;
    temporalPlainDateTime: TemporalInstanceOrNever<'PlainDateTime'>;
    temporalPlainYearMonth: TemporalInstanceOrNever<'PlainYearMonth'>;
    temporalPlainMonthDay: TemporalInstanceOrNever<'PlainMonthDay'>;
    temporalDuration: TemporalInstanceOrNever<'Duration'>;
  }
}

// ─────────────────────────── Temporal builders ──────────────────────
//
// Value-first builders for the `@mionjs/run-types/formats/temporal` subpath, flat so a format's TYPE
// (`TFT.Instant`) and its BUILDER (`TFT.instant()`) live together. Co-located here, not under the root
// `formats` surface, so the Temporal-lib coupling stays in this one module; each converges on the same
// structural id as the type-first `createValidateFn<Temporal.X>()` surface.

// Each builder is its own overloaded function over `presetFormat`, with the same no-params/plain ↔ params/branded
// split as the scalar leaves, not a builder a generic factory returns: scriptc cannot compile a generic function a
// call returns. The signatures name `Temporal.*` only through the tag maps, so the `.d.ts` keeps them unresolved.
/** Temporal field builder — `TFT.instant()` / `TFT.instant({min: '…'})`. **/
export function instant(
  id?: InjectRunTypeId<TemporalBaseByTag['temporal.instant']>
): RunType<TemporalBaseByTag['temporal.instant']>;
export function instant<const P extends MinMax>(
  formatParams: CompTimeArgs<ExactParams<P, MinMax>>,
  id?: InjectRunTypeId<TemporalFormatByTag<P>['temporal.instant']>
): RunType<TemporalFormatByTag<P>['temporal.instant']>;
export function instant(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('temporal.instant', formatParamsOrId, id);
}
/** Temporal field builder — `TFT.zonedDateTime()`. **/
export function zonedDateTime(
  id?: InjectRunTypeId<TemporalBaseByTag['temporal.zonedDateTime']>
): RunType<TemporalBaseByTag['temporal.zonedDateTime']>;
export function zonedDateTime<const P extends MinMax>(
  formatParams: CompTimeArgs<ExactParams<P, MinMax>>,
  id?: InjectRunTypeId<TemporalFormatByTag<P>['temporal.zonedDateTime']>
): RunType<TemporalFormatByTag<P>['temporal.zonedDateTime']>;
export function zonedDateTime(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('temporal.zonedDateTime', formatParamsOrId, id);
}
/** Temporal field builder — `TFT.plainDate()`. **/
export function plainDate(
  id?: InjectRunTypeId<TemporalBaseByTag['temporal.plainDate']>
): RunType<TemporalBaseByTag['temporal.plainDate']>;
export function plainDate<const P extends MinMax>(
  formatParams: CompTimeArgs<ExactParams<P, MinMax>>,
  id?: InjectRunTypeId<TemporalFormatByTag<P>['temporal.plainDate']>
): RunType<TemporalFormatByTag<P>['temporal.plainDate']>;
export function plainDate(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('temporal.plainDate', formatParamsOrId, id);
}
/** Temporal field builder — `TFT.plainTime()`. **/
export function plainTime(
  id?: InjectRunTypeId<TemporalBaseByTag['temporal.plainTime']>
): RunType<TemporalBaseByTag['temporal.plainTime']>;
export function plainTime<const P extends MinMax>(
  formatParams: CompTimeArgs<ExactParams<P, MinMax>>,
  id?: InjectRunTypeId<TemporalFormatByTag<P>['temporal.plainTime']>
): RunType<TemporalFormatByTag<P>['temporal.plainTime']>;
export function plainTime(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('temporal.plainTime', formatParamsOrId, id);
}
/** Temporal field builder — `TFT.plainDateTime()`. **/
export function plainDateTime(
  id?: InjectRunTypeId<TemporalBaseByTag['temporal.plainDateTime']>
): RunType<TemporalBaseByTag['temporal.plainDateTime']>;
export function plainDateTime<const P extends MinMax>(
  formatParams: CompTimeArgs<ExactParams<P, MinMax>>,
  id?: InjectRunTypeId<TemporalFormatByTag<P>['temporal.plainDateTime']>
): RunType<TemporalFormatByTag<P>['temporal.plainDateTime']>;
export function plainDateTime(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('temporal.plainDateTime', formatParamsOrId, id);
}
/** Temporal field builder — `TFT.plainYearMonth()`. **/
export function plainYearMonth(
  id?: InjectRunTypeId<TemporalBaseByTag['temporal.plainYearMonth']>
): RunType<TemporalBaseByTag['temporal.plainYearMonth']>;
export function plainYearMonth<const P extends MinMax>(
  formatParams: CompTimeArgs<ExactParams<P, MinMax>>,
  id?: InjectRunTypeId<TemporalFormatByTag<P>['temporal.plainYearMonth']>
): RunType<TemporalFormatByTag<P>['temporal.plainYearMonth']>;
export function plainYearMonth(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('temporal.plainYearMonth', formatParamsOrId, id);
}
/** Temporal field builder — `TFT.plainMonthDay()` (no ordering, so no params). **/
export function plainMonthDay(
  id?: InjectRunTypeId<TemporalBaseByTag['temporal.plainMonthDay']>
): RunType<TemporalBaseByTag['temporal.plainMonthDay']> {
  return presetFormat('temporal.plainMonthDay', id, undefined) as RunType<TemporalBaseByTag['temporal.plainMonthDay']>;
}
/** Temporal field builder — `TFT.duration()` (no ordering, so no params). **/
export function duration(
  id?: InjectRunTypeId<TemporalBaseByTag['temporal.duration']>
): RunType<TemporalBaseByTag['temporal.duration']> {
  return presetFormat('temporal.duration', id, undefined) as RunType<TemporalBaseByTag['temporal.duration']>;
}
