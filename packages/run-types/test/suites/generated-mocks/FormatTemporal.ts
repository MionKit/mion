import {getRunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TFT from '@mionjs/run-types/formats/temporal';
import {LISTS, MEMBERS} from '../../util/generatedMockCase.ts';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

type InstantMin = TFT.Instant<{min: '2020-01-01T00:00:00Z'}>;
type InstantMax = TFT.Instant<{max: '2020-01-01T00:00:00+01:30'}>;
type InstantBoth = TFT.Instant<{gt: '2020-01-01T00:00:00Z'; lt: '2021-01-01T00:00:00Z'}>;
type InstantNow = TFT.Instant<{min: 'now-PT1H'; max: 'now'}>;
type Zoned = TFT.ZonedDateTime<{
  min: '2020-01-01T00:00:00+01:00[Europe/Madrid]';
  max: '2020-06-01T00:00:00-04:00[America/New_York]';
}>;
type ZonedNow = TFT.ZonedDateTime<{gt: 'now'; lt: 'now+P1Y'}>;
type PlainDayMin = TFT.PlainDate<{min: '2020-01-01'}>;
type PlainDayLt = TFT.PlainDate<{lt: '2020-01-01'}>;
type PlainDayOne = TFT.PlainDate<{gt: '2020-02-28'; lt: '2020-03-01'}>;
type PlainDayNow = TFT.PlainDate<{min: 'now'; max: 'now+P1M'}>;
type PlainClockMin = TFT.PlainTime<{min: '08:00'}>;
type PlainClockEnd = TFT.PlainTime<{min: '23:59:59.999999999'}>;
type PlainClockStart = TFT.PlainTime<{max: '00:00'}>;
type PlainClockLate = TFT.PlainTime<{gt: '23:59:59.999999000'}>;
type PlainClockEarly = TFT.PlainTime<{lt: '00:00:00.000001'}>;
type PlainClockNow = TFT.PlainTime<{max: 'now'}>;
type PlainClockShift = TFT.PlainTime<{min: 'now+PT1H'}>;
type PlainMoment = TFT.PlainDateTime<{min: '2020-01-01T10:30'}>;
type PlainMomentNow = TFT.PlainDateTime<{gt: 'now-P1DT2H'; max: 'now'}>;
type PlainMonth = TFT.PlainYearMonth<{min: '2020-11'}>;
type PlainMonthLt = TFT.PlainYearMonth<{gt: '2019-12'; lt: '2021-02'}>;
type PlainMonthOld = TFT.PlainYearMonth<{min: '-000003-01'; max: '-000001-12'}>;
type PlainMonthNow = TFT.PlainYearMonth<{min: 'now'; max: 'now+P1Y'}>;
type PlainMonthDays = TFT.PlainYearMonth<{gt: 'now-P40D'; lt: 'now+P400D'}>;

const instant = Temporal.Instant.from('2020-01-01T00:00:00Z');
const zonedDateTime = instant.toZonedDateTimeISO('UTC');
const plainDate = zonedDateTime.toPlainDate();
const plainTime = zonedDateTime.toPlainTime();
const plainDateTime = zonedDateTime.toPlainDateTime();
const plainYearMonth = plainDate.toPlainYearMonth();

interface Shift {
  day: PlainDayMin;
  open: PlainClockMin;
  busy: TFT.PlainTime<{min: '09:00'; lt: '17:00'}>;
  seen?: InstantNow;
  months: PlainMonthNow[];
  code: string;
}
type Either = PlainDayMin | ZonedNow | null;
const shift = {day: plainDate, open: plainTime, busy: plainTime, months: [plainYearMonth], code: 'x'};

export const FORMAT_TEMPORAL: Record<string, GeneratedMockCase> = {
  instant_plain: {
    title: 'an Instant with no limit',
    kind: 'class',
    static: () => ({mock: createMockDataFn<TFT.Instant>(), runType: getRunType<TFT.Instant>()}),
    value: () => ({mock: createMockDataFn(instant as TFT.Instant), runType: getRunType(instant as TFT.Instant)}),
  },
  instant_min: {
    title: 'an Instant, a minimum',
    kind: 'class',
    static: () => ({mock: createMockDataFn<InstantMin>(), runType: getRunType<InstantMin>()}),
    value: () => ({mock: createMockDataFn(instant as InstantMin), runType: getRunType(instant as InstantMin)}),
  },
  instant_max: {
    title: 'an Instant, a maximum',
    kind: 'class',
    static: () => ({mock: createMockDataFn<InstantMax>(), runType: getRunType<InstantMax>()}),
    value: () => ({mock: createMockDataFn(instant as InstantMax), runType: getRunType(instant as InstantMax)}),
  },
  instant_both: {
    title: 'an Instant, both limits',
    kind: 'class',
    static: () => ({mock: createMockDataFn<InstantBoth>(), runType: getRunType<InstantBoth>()}),
    value: () => ({mock: createMockDataFn(instant as InstantBoth), runType: getRunType(instant as InstantBoth)}),
  },
  instant_now: {
    title: 'an Instant, the last hour',
    kind: 'class',
    static: () => ({mock: createMockDataFn<InstantNow>(), runType: getRunType<InstantNow>()}),
    value: () => ({mock: createMockDataFn(instant as InstantNow), runType: getRunType(instant as InstantNow)}),
  },
  zoned: {
    title: 'a ZonedDateTime, a time zone in its limits',
    kind: 'class',
    static: () => ({mock: createMockDataFn<Zoned>(), runType: getRunType<Zoned>()}),
    value: () => ({mock: createMockDataFn(zonedDateTime as Zoned), runType: getRunType(zonedDateTime as Zoned)}),
  },
  zoned_now: {
    title: 'a ZonedDateTime from now',
    kind: 'class',
    static: () => ({mock: createMockDataFn<ZonedNow>(), runType: getRunType<ZonedNow>()}),
    value: () => ({mock: createMockDataFn(zonedDateTime as ZonedNow), runType: getRunType(zonedDateTime as ZonedNow)}),
  },
  plain_day: {
    title: 'a PlainDate with no limit',
    kind: 'class',
    static: () => ({mock: createMockDataFn<TFT.PlainDate>(), runType: getRunType<TFT.PlainDate>()}),
    value: () => ({mock: createMockDataFn(plainDate as TFT.PlainDate), runType: getRunType(plainDate as TFT.PlainDate)}),
  },
  plain_day_min: {
    title: 'a PlainDate, a minimum',
    kind: 'class',
    static: () => ({mock: createMockDataFn<PlainDayMin>(), runType: getRunType<PlainDayMin>()}),
    value: () => ({mock: createMockDataFn(plainDate as PlainDayMin), runType: getRunType(plainDate as PlainDayMin)}),
  },
  plain_day_lt: {
    title: 'a PlainDate, before a day',
    kind: 'class',
    static: () => ({mock: createMockDataFn<PlainDayLt>(), runType: getRunType<PlainDayLt>()}),
    value: () => ({mock: createMockDataFn(plainDate as PlainDayLt), runType: getRunType(plainDate as PlainDayLt)}),
  },
  plain_day_one: {
    title: 'a PlainDate, one day left',
    kind: 'class',
    static: () => ({mock: createMockDataFn<PlainDayOne>(), runType: getRunType<PlainDayOne>()}),
    value: () => ({mock: createMockDataFn(plainDate as PlainDayOne), runType: getRunType(plainDate as PlainDayOne)}),
  },
  plain_day_now: {
    title: 'a PlainDate from today',
    kind: 'class',
    static: () => ({mock: createMockDataFn<PlainDayNow>(), runType: getRunType<PlainDayNow>()}),
    value: () => ({mock: createMockDataFn(plainDate as PlainDayNow), runType: getRunType(plainDate as PlainDayNow)}),
  },
  plain_clock_min: {
    title: 'a PlainTime, a minimum',
    kind: 'class',
    static: () => ({mock: createMockDataFn<PlainClockMin>(), runType: getRunType<PlainClockMin>()}),
    value: () => ({mock: createMockDataFn(plainTime as PlainClockMin), runType: getRunType(plainTime as PlainClockMin)}),
  },
  plain_clock_end: {
    title: 'a PlainTime, the last of the day',
    kind: 'class',
    static: () => ({mock: createMockDataFn<PlainClockEnd>(), runType: getRunType<PlainClockEnd>()}),
    value: () => ({mock: createMockDataFn(plainTime as PlainClockEnd), runType: getRunType(plainTime as PlainClockEnd)}),
  },
  plain_clock_start: {
    title: 'a PlainTime, midnight',
    kind: 'class',
    static: () => ({mock: createMockDataFn<PlainClockStart>(), runType: getRunType<PlainClockStart>()}),
    value: () => ({mock: createMockDataFn(plainTime as PlainClockStart), runType: getRunType(plainTime as PlainClockStart)}),
  },
  plain_clock_late: {
    title: 'a PlainTime, near the end of the day',
    kind: 'class',
    static: () => ({mock: createMockDataFn<PlainClockLate>(), runType: getRunType<PlainClockLate>()}),
    value: () => ({mock: createMockDataFn(plainTime as PlainClockLate), runType: getRunType(plainTime as PlainClockLate)}),
  },
  plain_clock_early: {
    title: 'a PlainTime, near midnight',
    kind: 'class',
    static: () => ({mock: createMockDataFn<PlainClockEarly>(), runType: getRunType<PlainClockEarly>()}),
    value: () => ({mock: createMockDataFn(plainTime as PlainClockEarly), runType: getRunType(plainTime as PlainClockEarly)}),
  },
  plain_clock_now: {
    title: 'a PlainTime until now',
    kind: 'class',
    static: () => ({mock: createMockDataFn<PlainClockNow>(), runType: getRunType<PlainClockNow>()}),
    value: () => ({mock: createMockDataFn(plainTime as PlainClockNow), runType: getRunType(plainTime as PlainClockNow)}),
  },
  plain_clock_shift: {
    title: 'a PlainTime, a later hour',
    kind: 'class',
    static: () => ({mock: createMockDataFn<PlainClockShift>(), runType: getRunType<PlainClockShift>()}),
    value: () => ({mock: createMockDataFn(plainTime as PlainClockShift), runType: getRunType(plainTime as PlainClockShift)}),
  },
  plain_moment: {
    title: 'a PlainDateTime, a minimum',
    kind: 'class',
    static: () => ({mock: createMockDataFn<PlainMoment>(), runType: getRunType<PlainMoment>()}),
    value: () => ({mock: createMockDataFn(plainDateTime as PlainMoment), runType: getRunType(plainDateTime as PlainMoment)}),
  },
  plain_moment_now: {
    title: 'a PlainDateTime of the last day',
    kind: 'class',
    static: () => ({mock: createMockDataFn<PlainMomentNow>(), runType: getRunType<PlainMomentNow>()}),
    value: () => ({
      mock: createMockDataFn(plainDateTime as PlainMomentNow),
      runType: getRunType(plainDateTime as PlainMomentNow),
    }),
  },
  plain_month: {
    title: 'a PlainYearMonth, a minimum',
    kind: 'class',
    static: () => ({mock: createMockDataFn<PlainMonth>(), runType: getRunType<PlainMonth>()}),
    value: () => ({mock: createMockDataFn(plainYearMonth as PlainMonth), runType: getRunType(plainYearMonth as PlainMonth)}),
  },
  plain_month_lt: {
    title: 'a PlainYearMonth, before a month',
    kind: 'class',
    static: () => ({mock: createMockDataFn<PlainMonthLt>(), runType: getRunType<PlainMonthLt>()}),
    value: () => ({mock: createMockDataFn(plainYearMonth as PlainMonthLt), runType: getRunType(plainYearMonth as PlainMonthLt)}),
  },
  plain_month_old: {
    title: 'a PlainYearMonth before year 0',
    kind: 'class',
    static: () => ({mock: createMockDataFn<PlainMonthOld>(), runType: getRunType<PlainMonthOld>()}),
    value: () => ({
      mock: createMockDataFn(plainYearMonth as PlainMonthOld),
      runType: getRunType(plainYearMonth as PlainMonthOld),
    }),
  },
  plain_month_now: {
    title: 'a PlainYearMonth from this month',
    kind: 'class',
    static: () => ({mock: createMockDataFn<PlainMonthNow>(), runType: getRunType<PlainMonthNow>()}),
    value: () => ({
      mock: createMockDataFn(plainYearMonth as PlainMonthNow),
      runType: getRunType(plainYearMonth as PlainMonthNow),
    }),
  },
  plain_month_days: {
    title: 'a PlainYearMonth, a limit in days',
    kind: 'class',
    static: () => ({mock: createMockDataFn<PlainMonthDays>(), runType: getRunType<PlainMonthDays>()}),
    value: () => ({
      mock: createMockDataFn(plainYearMonth as PlainMonthDays),
      runType: getRunType(plainYearMonth as PlainMonthDays),
    }),
  },
};

export const FORMAT_TEMPORAL_NESTED: Record<string, GeneratedMockCase> = {
  object: {
    title: 'an object of Temporal types with limits',
    kind: 'objectLiteral',
    options: [...MEMBERS, ...LISTS],
    static: () => ({mock: createMockDataFn<Shift>(), runType: getRunType<Shift>()}),
    value: () => ({mock: createMockDataFn(shift as Shift), runType: getRunType(shift as Shift)}),
  },
  union: {
    title: 'a union of Temporal types with limits',
    kind: 'union',
    options: [{unionIndex: 0}, {unionIndex: 1}, {unionIndex: 2}],
    static: () => ({mock: createMockDataFn<Either>(), runType: getRunType<Either>()}),
    value: () => ({mock: createMockDataFn(null as Either), runType: getRunType(null as Either)}),
  },
};
