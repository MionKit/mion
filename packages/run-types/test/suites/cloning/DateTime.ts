// cloning / DateTime — Date, URL and all 8 TC39 Temporal types. Every one comes
// back as a FRESH instance (`clone(x) !== x`): Date re-wraps via
// `new Date(v.getTime())`; Temporal types — immutable, but identity
// freshness wins — re-materialize via their static `from()`
// (`globalThis.Temporal.<T>.from(v)`). The generic asserts pin freshness,
// prototype preservation, and value equality (vitest deep-equals Temporal
// instances structurally).
//
// Temporal is the runtime global (Node >= 26); types resolve from the
// TS lib as in the validation / serialization DateTime groups.

import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
import type {CloningCaseRun} from './types.ts';
import {defineCloneCase} from '../../util/cloningAsserts.ts';

const T = (globalThis as {Temporal: typeof Temporal}).Temporal;

export const DATETIME: Readonly<Record<string, CloningCaseRun>> = {
  date: defineCloneCase<Date>({
    title: 'Date',
    description: 'Dates are mutable (setTime & friends) — the clone always re-wraps: fresh instance, same instant.',
    clone: () => createRemoveUnknownKeysFn<Date>(),
    // Span whole-second, sub-second ms precision, the Unix epoch (getTime 0),
    // and a pre-1970 (negative epoch) date.
    getTestData: () => ({
      values: [
        new Date('2021-05-06T07:08:09.000Z'),
        new Date(0),
        new Date('2000-08-06T02:13:00.123Z'),
        new Date('1969-12-31T23:59:59.500Z'),
      ],
    }),
  }),
  dateInObject: defineCloneCase<{at: Date; note: string}>({
    title: 'Date property',
    description: 'A Date inside a rebuilt object is itself re-wrapped — mutating `clone.at` never touches the input.',
    clone: () => createRemoveUnknownKeysFn<{at: Date; note: string}>(),
    getTestData: () => ({
      values: [{at: new Date('2021-05-06T07:08:09.000Z'), note: 'n', extra: 1}],
      expected: [{at: new Date('2021-05-06T07:08:09.000Z'), note: 'n'}],
    }),
  }),
  url: defineCloneCase<URL>({
    title: 'URL',
    scriptc: {skip: 'no-compile', reason: 'URL does not lower (SC2009)', version: '0.5.1'},
    description: 'URLs are mutable (every part has a setter): the clone always re-wraps, a fresh instance with the same href.',
    clone: () => createRemoveUnknownKeysFn<URL>(),
    getTestData: () => ({values: [new URL('https://example.com/a?b=1#c'), new URL('mailto:someone@example.com')]}),
  }),
  urlInObject: defineCloneCase<{link: URL; note: string}>({
    title: 'URL property',
    scriptc: {skip: 'no-compile', reason: 'URL does not lower (SC2009)', version: '0.5.1'},
    description: 'A URL inside a rebuilt object is itself re-wrapped: changing `clone.link.pathname` never touches the input.',
    clone: () => createRemoveUnknownKeysFn<{link: URL; note: string}>(),
    getTestData: () => ({
      values: [{link: new URL('https://example.com/a'), note: 'n', extra: 1}],
      expected: [{link: new URL('https://example.com/a'), note: 'n'}],
    }),
  }),
  temporalInstant: defineCloneCase<Temporal.Instant>({
    title: 'Temporal.Instant',
    scriptc: {skip: 'no-compile', reason: 'Temporal has no scriptc lowering (SC2020)', version: '0.5.1'},
    description: 'Re-materialized via `Temporal.Instant.from(v)` — fresh identity, same exact point on the timeline.',
    cloneNotes:
      'Temporal objects are immutable, so sharing would be safe — but `clone(x) !== x` holds everywhere so identity-based test assertions never surprise.',
    clone: () => createRemoveUnknownKeysFn<Temporal.Instant>(),
    getTestData: () => ({values: [T.Instant.from('2020-01-15T10:30:00Z'), T.Instant.fromEpochMilliseconds(0)]}),
  }),
  temporalZonedDateTime: defineCloneCase<Temporal.ZonedDateTime>({
    title: 'Temporal.ZonedDateTime',
    scriptc: {skip: 'no-compile', reason: 'Temporal has no scriptc lowering (SC2020)', version: '0.5.1'},
    description: 'Re-materialized via `Temporal.ZonedDateTime.from(v)`, time zone and calendar preserved.',
    clone: () => createRemoveUnknownKeysFn<Temporal.ZonedDateTime>(),
    getTestData: () => ({
      values: [
        T.ZonedDateTime.from('2020-01-15T10:30:00+01:00[Europe/Madrid]'),
        T.ZonedDateTime.from('2020-01-15T10:30:00[UTC]'),
      ],
    }),
  }),
  temporalPlainDate: defineCloneCase<Temporal.PlainDate>({
    title: 'Temporal.PlainDate',
    scriptc: {skip: 'no-compile', reason: 'Temporal has no scriptc lowering (SC2020)', version: '0.5.1'},
    description: 'Re-materialized via `Temporal.PlainDate.from(v)`.',
    clone: () => createRemoveUnknownKeysFn<Temporal.PlainDate>(),
    getTestData: () => ({values: [T.PlainDate.from('2021-05-06'), T.PlainDate.from('1999-01-01')]}),
  }),
  temporalPlainDateTime: defineCloneCase<Temporal.PlainDateTime>({
    title: 'Temporal.PlainDateTime',
    scriptc: {skip: 'no-compile', reason: 'Temporal has no scriptc lowering (SC2020)', version: '0.5.1'},
    description: 'Re-materialized via `Temporal.PlainDateTime.from(v)`.',
    clone: () => createRemoveUnknownKeysFn<Temporal.PlainDateTime>(),
    getTestData: () => ({values: [T.PlainDateTime.from('2021-05-06T07:08:09')]}),
  }),
  temporalPlainTime: defineCloneCase<Temporal.PlainTime>({
    title: 'Temporal.PlainTime',
    scriptc: {skip: 'no-compile', reason: 'Temporal has no scriptc lowering (SC2020)', version: '0.5.1'},
    description: 'Re-materialized via `Temporal.PlainTime.from(v)`.',
    clone: () => createRemoveUnknownKeysFn<Temporal.PlainTime>(),
    getTestData: () => ({values: [T.PlainTime.from('07:08:09'), T.PlainTime.from('00:00:00')]}),
  }),
  temporalPlainYearMonth: defineCloneCase<Temporal.PlainYearMonth>({
    title: 'Temporal.PlainYearMonth',
    scriptc: {skip: 'no-compile', reason: 'Temporal has no scriptc lowering (SC2020)', version: '0.5.1'},
    description: 'Re-materialized via `Temporal.PlainYearMonth.from(v)`.',
    clone: () => createRemoveUnknownKeysFn<Temporal.PlainYearMonth>(),
    getTestData: () => ({values: [T.PlainYearMonth.from('2021-05')]}),
  }),
  temporalPlainMonthDay: defineCloneCase<Temporal.PlainMonthDay>({
    title: 'Temporal.PlainMonthDay',
    scriptc: {skip: 'no-compile', reason: 'Temporal has no scriptc lowering (SC2020)', version: '0.5.1'},
    description: 'Re-materialized via `Temporal.PlainMonthDay.from(v)`.',
    clone: () => createRemoveUnknownKeysFn<Temporal.PlainMonthDay>(),
    getTestData: () => ({values: [T.PlainMonthDay.from('05-06')]}),
  }),
  temporalDuration: defineCloneCase<Temporal.Duration>({
    title: 'Temporal.Duration',
    scriptc: {skip: 'no-compile', reason: 'Temporal has no scriptc lowering (SC2020)', version: '0.5.1'},
    description: 'Re-materialized via `Temporal.Duration.from(v)`.',
    clone: () => createRemoveUnknownKeysFn<Temporal.Duration>(),
    getTestData: () => ({
      values: [T.Duration.from({hours: 2, minutes: 30}), T.Duration.from('P1Y2M10DT2H30M'), T.Duration.from('PT0S')],
    }),
  }),
};
