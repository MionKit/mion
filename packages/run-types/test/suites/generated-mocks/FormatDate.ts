import {getRunType, getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import {LISTS, MEMBERS, runTypeOf} from '../../util/generatedMockCase.ts';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

const day = new Date(0);
/** Read only by a Date with no limit. */
const DATES: GeneratedMockCase['options'] = [{minDate: new Date(0), maxDate: new Date(86400000)}, {minDate: 1000}];

type Ymd = TF.StringDate<{format: 'YYYY-MM-DD'}>;
type Dmy = TF.StringDate<{format: 'DD-MM-YYYY'}>;
type Mdy = TF.StringDate<{format: 'MM-DD-YYYY'}>;
type Ym = TF.StringDate<{format: 'YYYY-MM'}>;
type Md = TF.StringDate<{format: 'MM-DD'}>;
type Dm = TF.StringDate<{format: 'DD-MM'}>;
type IsoMin = TF.StringDate<{min: '2020-01-01'}>;
type IsoGt = TF.StringDate<{format: 'ISO'; gt: '9999-12-20'}>;
type IsoMax = TF.StringDate<{format: 'ISO'; max: '1950-03-31'}>;
type IsoLt = TF.StringDate<{format: 'ISO'; lt: '1901-01-09'}>;
type IsoBoth = TF.StringDate<{format: 'ISO'; min: '2020-02-01'; max: '2020-03-01'}>;
type IsoBetween = TF.StringDate<{format: 'ISO'; gt: '2020-02-27'; lt: '2020-03-02'}>;
type IsoOne = TF.StringDate<{format: 'ISO'; min: '2020-02-29'; max: '2020-02-29'}>;
type IsoOneExclusive = TF.StringDate<{format: 'ISO'; gt: '2020-02-28'; lt: '2020-03-01'}>;
type IsoOld = TF.StringDate<{format: 'ISO'; min: '1850-01-01'; max: '1901-06-01'}>;
type IsoOldMax = TF.StringDate<{format: 'ISO'; max: '0099-06-15'}>;
type IsoOldBoth = TF.StringDate<{format: 'ISO'; min: '1850-01-01'; max: '1850-12-31'}>;
type DmyMin = TF.StringDate<{format: 'DD-MM-YYYY'; min: '31-12-2020'}>;
type MdyMax = TF.StringDate<{format: 'MM-DD-YYYY'; max: '02-29-2020'}>;
type YmGt = TF.StringDate<{format: 'YYYY-MM'; gt: '2020-12'; lt: '2021-06'}>;
type YmLt = TF.StringDate<{format: 'YYYY-MM'; min: '2020-01'; lt: '2020-06'}>;
type MdMin = TF.StringDate<{format: 'MM-DD'; min: '06-01'}>;
type DmLt = TF.StringDate<{format: 'DD-MM'; lt: '01-03'}>;
type Now = TF.StringDate<{format: 'ISO'; min: 'now'}>;
type Past = TF.StringDate<{format: 'ISO'; lt: 'now'}>;
type NowMonth = TF.StringDate<{format: 'ISO'; min: 'now-P1M'; max: 'now+P1M'}>;
type NowWeeks = TF.StringDate<{format: 'DD-MM-YYYY'; gt: 'now-P2W3D'; max: '31-12-2024'}>;
type NowOld = TF.StringDate<{format: 'ISO'; max: 'now-P200Y'}>;
type NowOlder = TF.StringDate<{format: 'ISO'; max: 'now-P2400Y'}>;
type NowTwice = TF.StringDate<{format: 'ISO'; min: 'now'; max: 'now'}>;
type YmNow = TF.StringDate<{format: 'YYYY-MM'; gt: 'now'; max: '2025-06'}>;
type YmNowMax = TF.StringDate<{format: 'YYYY-MM'; min: '2020-02'; max: 'now'}>;
type MdNow = TF.StringDate<{format: 'MM-DD'; min: 'now'}>;
type TimeZone = TF.StringTime<{format: 'HH:mm:ss[.mmm]TZ'}>;
type TimeMs = TF.StringTime<{format: 'HH:mm:ss[.mmm]'}>;
type TimeHms = TF.StringTime<{format: 'HH:mm:ss'}>;
type TimeHm = TF.StringTime<{format: 'HH:mm'}>;
type TimeMmss = TF.StringTime<{format: 'mm:ss'}>;
type TimeHh = TF.StringTime<{format: 'HH'}>;
type TimeMm = TF.StringTime<{format: 'mm'}>;
type TimeSs = TF.StringTime<{format: 'ss'}>;
type TimeIsoMin = TF.StringTime<{min: '10:30:00.123+01:30'}>;
type TimeIsoBoth = TF.StringTime<{format: 'ISO'; gt: '08:00:00Z'; lt: '08:00:00.009Z'}>;
type TimeMsMax = TF.StringTime<{format: 'HH:mm:ss[.mmm]'; max: '00:00:01.500'}>;
type TimeHmsGt = TF.StringTime<{format: 'HH:mm:ss'; gt: '23:59:50'}>;
type TimeHmBoth = TF.StringTime<{format: 'HH:mm'; min: '08:30'; lt: '09:00'}>;
type TimeHmOne = TF.StringTime<{format: 'HH:mm'; gt: '08:00'; lt: '08:02'}>;
type TimeHmStart = TF.StringTime<{format: 'HH:mm'; max: '00:00'}>;
type TimeMmssMax = TF.StringTime<{format: 'mm:ss'; max: '10:30'}>;
type TimeHhGt = TF.StringTime<{format: 'HH'; gt: '20'}>;
type TimeMmLt = TF.StringTime<{format: 'mm'; lt: '05'}>;
type TimeSsMin = TF.StringTime<{format: 'ss'; min: '50'}>;
type TimeNow = TF.StringTime<{format: 'ISO'; min: 'now'}>;
type TimeNowHm = TF.StringTime<{format: 'HH:mm'; gt: 'now-PT1H'; lt: 'now+PT1H'}>;
type TimeNowLate = TF.StringTime<{format: 'HH:mm'; min: 'now+PT2H'}>;
type TimeNowMm = TF.StringTime<{format: 'mm'; min: 'now-PT10M5S'}>;
type MomentSpace = TF.StringDateTime<{date: {format: 'ISO'}; time: {format: 'HH:mm'}; splitChar: ' '}>;
type MomentJoined = TF.StringDateTime<{date: {format: 'YYYY-MM-DD'}; time: {format: 'HH:mm'}; splitChar: ''}>;
type MomentLong = TF.StringDateTime<{date: {format: 'DD-MM-YYYY'}; time: {format: 'HH'}; splitChar: ' T'}>;
type MomentGap = TF.StringDateTime<{date: {format: 'MM-DD'}; time: {format: 'mm:ss'}}>;
type MomentMin = TF.StringDateTime<{min: '2020-01-01T10:30:00Z'}>;
type MomentMax = TF.StringDateTime<{date: {format: 'ISO'}; time: {format: 'ISO'}; max: '1901-01-01T00:00:00.250Z'}>;
type MomentOld = TF.StringDateTime<{date: {format: 'ISO'}; time: {format: 'HH:mm:ss'}; lt: '1850-06-15T12:00:00'}>;
type MomentEnd = TF.StringDateTime<{date: {format: 'ISO'}; time: {format: 'HH:mm'}; gt: '9999-12-31T12:00'}>;
type MomentSpaceBoth = TF.StringDateTime<{
  date: {format: 'ISO'};
  time: {format: 'HH:mm:ss'};
  splitChar: ' ';
  min: '2020-01-01 10:30:00';
  max: '2020-01-01 11:30:00';
}>;
type MomentCoarse = TF.StringDateTime<{
  date: {format: 'DD-MM-YYYY'};
  time: {format: 'HH'};
  gt: '2020-01-01T10';
  lt: '2020-01-03T10';
}>;
type MomentFine = TF.StringDateTime<{
  date: {format: 'ISO'};
  time: {format: 'HH:mm'};
  min: '2020-01-01T10:30:15';
  max: '2020-01-01T10:32:15';
}>;
type MomentMinutes = TF.StringDateTime<{
  date: {format: 'ISO'};
  time: {format: 'mm:ss'};
  min: '2020-01-01T30:15';
  max: '2020-01-01T59:59';
}>;
type MomentMonth = TF.StringDateTime<{
  date: {format: 'YYYY-MM'};
  time: {format: 'ISO'};
  gt: '2020-01-01T10:20:30Z';
  lt: '2020-06-10T20:20:30Z';
}>;
type MomentYearless = TF.StringDateTime<{date: {format: 'MM-DD'}; time: {format: 'HH:mm'}; min: '2000-02-01T00:00'}>;
type MomentNow = TF.StringDateTime<{date: {format: 'ISO'}; time: {format: 'ISO'}; min: 'now'; lt: 'now+P1DT2H'}>;
type MomentNowCoarse = TF.StringDateTime<{date: {format: 'DD-MM-YYYY'}; time: {format: 'HH'}; gt: 'now-P1Y'; max: 'now'}>;
type MomentNowOld = TF.StringDateTime<{date: {format: 'ISO'}; time: {format: 'HH:mm'}; max: 'now-P200Y'}>;
type DayMin = TF.Date<{min: '2020-01-01T10'}>;
type DayMinTime = TF.Date<{min: '2020-01-01T10:30:00.123Z'}>;
type DayMax = TF.Date<{max: '1901-01-01T00:00:01Z'}>;
type DayLate = TF.Date<{min: '2023-11-14T22:13:00Z'; max: '2090-01-01T00:00:00Z'}>;
type DayBetween = TF.Date<{gt: '2020-01-01T00:00:00Z'; lt: '2020-01-01T00:00:00.009Z'}>;
type DayOne = TF.Date<{gt: '2020-01-01T00:00:00Z'; lt: '2020-01-01T00:00:00.002Z'}>;
type DayOld = TF.Date<{max: '1850-01-01T00:00:00Z'}>;
type DayLastYear = TF.Date<{gt: 'now-P1Y'; lt: 'now'}>;
type DayAhead = TF.Date<{min: 'now+P1D'}>;
type DayBeforeChrist = TF.Date<{max: 'now-P2400Y'}>;

interface Booking {
  day: IsoMin;
  at?: DayMin;
  open: TimeHmBoth;
  log: MomentNow[];
  code: string;
}
type Entry = [TF.StringDateTime, number, DayLastYear?];
type Choice = DayMin | IsoGt | null;
type ByDay = Map<IsoBoth, DayMax>;
type Days = Set<NowMonth>;
interface Diary {
  day: Now;
  next?: Diary;
}
const booking = {day: 'x', open: 'x', log: ['x'], code: 'x'};
const diary = {day: 'x'};

export const FORMAT_DATE: Record<string, GeneratedMockCase> = {
  iso: {
    title: 'a date',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TF.StringDate>(), runType: getRunType<TF.StringDate>()}),
    value: () => ({mock: createMockDataFn('x' as TF.StringDate), runType: getRunType('x' as TF.StringDate)}),
  },
  ymd: {
    title: 'YYYY-MM-DD',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Ymd>(), runType: getRunType<Ymd>()}),
    value: () => ({mock: createMockDataFn('x' as Ymd), runType: getRunType('x' as Ymd)}),
  },
  dmy: {
    title: 'DD-MM-YYYY',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Dmy>(), runType: getRunType<Dmy>()}),
    value: () => ({mock: createMockDataFn('x' as Dmy), runType: getRunType('x' as Dmy)}),
  },
  mdy: {
    title: 'MM-DD-YYYY',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Mdy>(), runType: getRunType<Mdy>()}),
    value: () => ({mock: createMockDataFn('x' as Mdy), runType: getRunType('x' as Mdy)}),
  },
  ym: {
    title: 'YYYY-MM',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Ym>(), runType: getRunType<Ym>()}),
    value: () => ({mock: createMockDataFn('x' as Ym), runType: getRunType('x' as Ym)}),
  },
  md: {
    title: 'MM-DD, any year',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Md>(), runType: getRunType<Md>()}),
    value: () => ({mock: createMockDataFn('x' as Md), runType: getRunType('x' as Md)}),
  },
  dm: {
    title: 'DD-MM, any year',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Dm>(), runType: getRunType<Dm>()}),
    value: () => ({mock: createMockDataFn('x' as Dm), runType: getRunType('x' as Dm)}),
  },
  iso_min: {
    title: 'a minimum, no layout named',
    kind: 'string',
    static: () => ({mock: createMockDataFn<IsoMin>(), runType: getRunType<IsoMin>()}),
    value: () => ({mock: createMockDataFn('x' as IsoMin), runType: getRunType('x' as IsoMin)}),
  },
  iso_gt: {
    title: 'after a day',
    kind: 'string',
    static: () => ({mock: createMockDataFn<IsoGt>(), runType: getRunType<IsoGt>()}),
    value: () => ({mock: createMockDataFn('x' as IsoGt), runType: getRunType('x' as IsoGt)}),
  },
  iso_max: {
    title: 'a maximum',
    kind: 'string',
    static: () => ({mock: createMockDataFn<IsoMax>(), runType: getRunType<IsoMax>()}),
    value: () => ({mock: createMockDataFn('x' as IsoMax), runType: getRunType('x' as IsoMax)}),
  },
  iso_lt: {
    title: 'before a day',
    kind: 'string',
    static: () => ({mock: createMockDataFn<IsoLt>(), runType: getRunType<IsoLt>()}),
    value: () => ({mock: createMockDataFn('x' as IsoLt), runType: getRunType('x' as IsoLt)}),
  },
  iso_both: {
    title: 'both limits',
    kind: 'string',
    static: () => ({mock: createMockDataFn<IsoBoth>(), runType: getRunType<IsoBoth>()}),
    value: () => ({mock: createMockDataFn('x' as IsoBoth), runType: getRunType('x' as IsoBoth)}),
  },
  iso_between: {
    title: 'both limits, exclusive',
    kind: 'string',
    static: () => ({mock: createMockDataFn<IsoBetween>(), runType: getRunType<IsoBetween>()}),
    value: () => ({mock: createMockDataFn('x' as IsoBetween), runType: getRunType('x' as IsoBetween)}),
  },
  iso_one: {
    title: 'one day left',
    kind: 'string',
    static: () => ({mock: createMockDataFn<IsoOne>(), runType: getRunType<IsoOne>()}),
    value: () => ({mock: createMockDataFn('x' as IsoOne), runType: getRunType('x' as IsoOne)}),
  },
  iso_one_exclusive: {
    title: 'one day left, exclusive',
    kind: 'string',
    static: () => ({mock: createMockDataFn<IsoOneExclusive>(), runType: getRunType<IsoOneExclusive>()}),
    value: () => ({mock: createMockDataFn('x' as IsoOneExclusive), runType: getRunType('x' as IsoOneExclusive)}),
  },
  iso_old: {
    title: 'a minimum before 1901',
    kind: 'string',
    static: () => ({mock: createMockDataFn<IsoOld>(), runType: getRunType<IsoOld>()}),
    value: () => ({mock: createMockDataFn('x' as IsoOld), runType: getRunType('x' as IsoOld)}),
  },
  iso_old_max: {
    title: 'a maximum before 1901',
    kind: 'string',
    static: () => ({mock: createMockDataFn<IsoOldMax>(), runType: getRunType<IsoOldMax>()}),
    value: () => ({mock: createMockDataFn('x' as IsoOldMax), runType: getRunType('x' as IsoOldMax)}),
  },
  iso_old_both: {
    title: 'a range before 1901',
    kind: 'string',
    static: () => ({mock: createMockDataFn<IsoOldBoth>(), runType: getRunType<IsoOldBoth>()}),
    value: () => ({mock: createMockDataFn('x' as IsoOldBoth), runType: getRunType('x' as IsoOldBoth)}),
  },
  dmy_min: {
    title: 'DD-MM-YYYY, a minimum',
    kind: 'string',
    static: () => ({mock: createMockDataFn<DmyMin>(), runType: getRunType<DmyMin>()}),
    value: () => ({mock: createMockDataFn('x' as DmyMin), runType: getRunType('x' as DmyMin)}),
  },
  mdy_max: {
    title: 'MM-DD-YYYY, a maximum',
    kind: 'string',
    static: () => ({mock: createMockDataFn<MdyMax>(), runType: getRunType<MdyMax>()}),
    value: () => ({mock: createMockDataFn('x' as MdyMax), runType: getRunType('x' as MdyMax)}),
  },
  ym_gt: {
    title: 'YYYY-MM, after a month',
    kind: 'string',
    static: () => ({mock: createMockDataFn<YmGt>(), runType: getRunType<YmGt>()}),
    value: () => ({mock: createMockDataFn('x' as YmGt), runType: getRunType('x' as YmGt)}),
  },
  ym_lt: {
    title: 'YYYY-MM, before a month',
    kind: 'string',
    static: () => ({mock: createMockDataFn<YmLt>(), runType: getRunType<YmLt>()}),
    value: () => ({mock: createMockDataFn('x' as YmLt), runType: getRunType('x' as YmLt)}),
  },
  md_min: {
    title: 'MM-DD, a minimum',
    kind: 'string',
    static: () => ({mock: createMockDataFn<MdMin>(), runType: getRunType<MdMin>()}),
    value: () => ({mock: createMockDataFn('x' as MdMin), runType: getRunType('x' as MdMin)}),
  },
  dm_lt: {
    title: 'DD-MM, before a day',
    kind: 'string',
    static: () => ({mock: createMockDataFn<DmLt>(), runType: getRunType<DmLt>()}),
    value: () => ({mock: createMockDataFn('x' as DmLt), runType: getRunType('x' as DmLt)}),
  },
  now: {
    title: 'from today',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Now>(), runType: getRunType<Now>()}),
    value: () => ({mock: createMockDataFn('x' as Now), runType: getRunType('x' as Now)}),
  },
  past: {
    title: 'before today',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Past>(), runType: getRunType<Past>()}),
    value: () => ({mock: createMockDataFn('x' as Past), runType: getRunType('x' as Past)}),
  },
  now_month: {
    title: 'the last month and the next',
    kind: 'string',
    static: () => ({mock: createMockDataFn<NowMonth>(), runType: getRunType<NowMonth>()}),
    value: () => ({mock: createMockDataFn('x' as NowMonth), runType: getRunType('x' as NowMonth)}),
  },
  now_weeks: {
    title: 'a limit in weeks and days',
    kind: 'string',
    static: () => ({mock: createMockDataFn<NowWeeks>(), runType: getRunType<NowWeeks>()}),
    value: () => ({mock: createMockDataFn('x' as NowWeeks), runType: getRunType('x' as NowWeeks)}),
  },
  now_old: {
    title: 'until 200 years ago',
    kind: 'string',
    static: () => ({mock: createMockDataFn<NowOld>(), runType: getRunType<NowOld>()}),
    value: () => ({mock: createMockDataFn('x' as NowOld), runType: getRunType('x' as NowOld)}),
  },
  now_older: {
    title: 'until year 0',
    refused: 'no four digits hold its years',
    kind: 'string',
    static: () => ({mock: createMockDataFn<NowOlder>(), runType: getRunType<NowOlder>()}),
    value: () => ({mock: createMockDataFn('x' as NowOlder), runType: getRunType('x' as NowOlder)}),
  },
  now_twice: {
    title: 'today',
    kind: 'string',
    static: () => ({mock: createMockDataFn<NowTwice>(), runType: getRunType<NowTwice>()}),
    value: () => ({mock: createMockDataFn('x' as NowTwice), runType: getRunType('x' as NowTwice)}),
  },
  ym_now: {
    title: 'YYYY-MM, after this month',
    kind: 'string',
    static: () => ({mock: createMockDataFn<YmNow>(), runType: getRunType<YmNow>()}),
    value: () => ({mock: createMockDataFn('x' as YmNow), runType: getRunType('x' as YmNow)}),
  },
  ym_now_max: {
    title: 'YYYY-MM, until this month',
    kind: 'string',
    static: () => ({mock: createMockDataFn<YmNowMax>(), runType: getRunType<YmNowMax>()}),
    value: () => ({mock: createMockDataFn('x' as YmNowMax), runType: getRunType('x' as YmNowMax)}),
  },
  md_now: {
    title: 'MM-DD from today',
    kind: 'string',
    static: () => ({mock: createMockDataFn<MdNow>(), runType: getRunType<MdNow>()}),
    value: () => ({mock: createMockDataFn('x' as MdNow), runType: getRunType('x' as MdNow)}),
  },
  time_iso: {
    title: 'a time',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TF.StringTime>(), runType: getRunType<TF.StringTime>()}),
    value: () => ({mock: createMockDataFn('x' as TF.StringTime), runType: getRunType('x' as TF.StringTime)}),
  },
  time_zone: {
    title: 'HH:mm:ss[.mmm]TZ',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeZone>(), runType: getRunType<TimeZone>()}),
    value: () => ({mock: createMockDataFn('x' as TimeZone), runType: getRunType('x' as TimeZone)}),
  },
  time_ms: {
    title: 'HH:mm:ss[.mmm]',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeMs>(), runType: getRunType<TimeMs>()}),
    value: () => ({mock: createMockDataFn('x' as TimeMs), runType: getRunType('x' as TimeMs)}),
  },
  time_hms: {
    title: 'HH:mm:ss',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeHms>(), runType: getRunType<TimeHms>()}),
    value: () => ({mock: createMockDataFn('x' as TimeHms), runType: getRunType('x' as TimeHms)}),
  },
  time_hm: {
    title: 'HH:mm',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeHm>(), runType: getRunType<TimeHm>()}),
    value: () => ({mock: createMockDataFn('x' as TimeHm), runType: getRunType('x' as TimeHm)}),
  },
  time_mmss: {
    title: 'mm:ss',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeMmss>(), runType: getRunType<TimeMmss>()}),
    value: () => ({mock: createMockDataFn('x' as TimeMmss), runType: getRunType('x' as TimeMmss)}),
  },
  time_hh: {
    title: 'HH',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeHh>(), runType: getRunType<TimeHh>()}),
    value: () => ({mock: createMockDataFn('x' as TimeHh), runType: getRunType('x' as TimeHh)}),
  },
  time_mm: {
    title: 'mm',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeMm>(), runType: getRunType<TimeMm>()}),
    value: () => ({mock: createMockDataFn('x' as TimeMm), runType: getRunType('x' as TimeMm)}),
  },
  time_ss: {
    title: 'ss',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeSs>(), runType: getRunType<TimeSs>()}),
    value: () => ({mock: createMockDataFn('x' as TimeSs), runType: getRunType('x' as TimeSs)}),
  },
  time_iso_min: {
    title: 'a time, a minimum, no layout named',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeIsoMin>(), runType: getRunType<TimeIsoMin>()}),
    value: () => ({mock: createMockDataFn('x' as TimeIsoMin), runType: getRunType('x' as TimeIsoMin)}),
  },
  time_iso_both: {
    title: 'a time, both limits',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeIsoBoth>(), runType: getRunType<TimeIsoBoth>()}),
    value: () => ({mock: createMockDataFn('x' as TimeIsoBoth), runType: getRunType('x' as TimeIsoBoth)}),
  },
  time_ms_max: {
    title: 'HH:mm:ss[.mmm], a maximum',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeMsMax>(), runType: getRunType<TimeMsMax>()}),
    value: () => ({mock: createMockDataFn('x' as TimeMsMax), runType: getRunType('x' as TimeMsMax)}),
  },
  time_hms_gt: {
    title: 'HH:mm:ss, after a second',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeHmsGt>(), runType: getRunType<TimeHmsGt>()}),
    value: () => ({mock: createMockDataFn('x' as TimeHmsGt), runType: getRunType('x' as TimeHmsGt)}),
  },
  time_hm_both: {
    title: 'HH:mm, both limits',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeHmBoth>(), runType: getRunType<TimeHmBoth>()}),
    value: () => ({mock: createMockDataFn('x' as TimeHmBoth), runType: getRunType('x' as TimeHmBoth)}),
  },
  time_hm_one: {
    title: 'HH:mm, one minute left',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeHmOne>(), runType: getRunType<TimeHmOne>()}),
    value: () => ({mock: createMockDataFn('x' as TimeHmOne), runType: getRunType('x' as TimeHmOne)}),
  },
  time_hm_start: {
    title: 'HH:mm, midnight',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeHmStart>(), runType: getRunType<TimeHmStart>()}),
    value: () => ({mock: createMockDataFn('x' as TimeHmStart), runType: getRunType('x' as TimeHmStart)}),
  },
  time_mmss_max: {
    title: 'mm:ss, a maximum',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeMmssMax>(), runType: getRunType<TimeMmssMax>()}),
    value: () => ({mock: createMockDataFn('x' as TimeMmssMax), runType: getRunType('x' as TimeMmssMax)}),
  },
  time_hh_gt: {
    title: 'HH, after an hour',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeHhGt>(), runType: getRunType<TimeHhGt>()}),
    value: () => ({mock: createMockDataFn('x' as TimeHhGt), runType: getRunType('x' as TimeHhGt)}),
  },
  time_mm_lt: {
    title: 'mm, before a minute',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeMmLt>(), runType: getRunType<TimeMmLt>()}),
    value: () => ({mock: createMockDataFn('x' as TimeMmLt), runType: getRunType('x' as TimeMmLt)}),
  },
  time_ss_min: {
    title: 'ss, a minimum',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeSsMin>(), runType: getRunType<TimeSsMin>()}),
    value: () => ({mock: createMockDataFn('x' as TimeSsMin), runType: getRunType('x' as TimeSsMin)}),
  },
  time_now: {
    title: 'a time from now',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeNow>(), runType: getRunType<TimeNow>()}),
    value: () => ({mock: createMockDataFn('x' as TimeNow), runType: getRunType('x' as TimeNow)}),
  },
  time_now_hm: {
    title: 'HH:mm, within the hour',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeNowHm>(), runType: getRunType<TimeNowHm>()}),
    value: () => ({mock: createMockDataFn('x' as TimeNowHm), runType: getRunType('x' as TimeNowHm)}),
  },
  time_now_late: {
    title: 'HH:mm, past midnight',
    refused: 'no time is after its limit',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeNowLate>(), runType: getRunType<TimeNowLate>()}),
    value: () => ({mock: createMockDataFn('x' as TimeNowLate), runType: getRunType('x' as TimeNowLate)}),
  },
  time_now_mm: {
    title: 'mm, from now',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TimeNowMm>(), runType: getRunType<TimeNowMm>()}),
    value: () => ({mock: createMockDataFn('x' as TimeNowMm), runType: getRunType('x' as TimeNowMm)}),
  },
  moment: {
    title: 'a date and time',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TF.StringDateTime>(), runType: getRunType<TF.StringDateTime>()}),
    value: () => ({mock: createMockDataFn('x' as TF.StringDateTime), runType: getRunType('x' as TF.StringDateTime)}),
  },
  moment_space: {
    title: 'a date and time, a space between',
    kind: 'string',
    static: () => ({mock: createMockDataFn<MomentSpace>(), runType: getRunType<MomentSpace>()}),
    value: () => ({mock: createMockDataFn('x' as MomentSpace), runType: getRunType('x' as MomentSpace)}),
  },
  moment_joined: {
    title: 'a date and time, nothing between',
    refused: 'it cannot be split',
    kind: 'string',
    static: () => ({mock: createMockDataFn<MomentJoined>(), runType: getRunType<MomentJoined>()}),
    value: () => ({mock: createMockDataFn('x' as MomentJoined), runType: getRunType('x' as MomentJoined)}),
  },
  moment_long: {
    title: 'a date and time, two characters between',
    refused: 'it cannot be split',
    kind: 'string',
    static: () => ({mock: createMockDataFn<MomentLong>(), runType: getRunType<MomentLong>()}),
    value: () => ({mock: createMockDataFn('x' as MomentLong), runType: getRunType('x' as MomentLong)}),
  },
  moment_gap: {
    title: 'a date and time, neither whole',
    kind: 'string',
    static: () => ({mock: createMockDataFn<MomentGap>(), runType: getRunType<MomentGap>()}),
    value: () => ({mock: createMockDataFn('x' as MomentGap), runType: getRunType('x' as MomentGap)}),
  },
  moment_min: {
    title: 'a date and time, a minimum, no layout named',
    kind: 'string',
    static: () => ({mock: createMockDataFn<MomentMin>(), runType: getRunType<MomentMin>()}),
    value: () => ({mock: createMockDataFn('x' as MomentMin), runType: getRunType('x' as MomentMin)}),
  },
  moment_max: {
    title: 'a date and time, a maximum',
    kind: 'string',
    static: () => ({mock: createMockDataFn<MomentMax>(), runType: getRunType<MomentMax>()}),
    value: () => ({mock: createMockDataFn('x' as MomentMax), runType: getRunType('x' as MomentMax)}),
  },
  moment_old: {
    title: 'a date and time before 1901',
    kind: 'string',
    static: () => ({mock: createMockDataFn<MomentOld>(), runType: getRunType<MomentOld>()}),
    value: () => ({mock: createMockDataFn('x' as MomentOld), runType: getRunType('x' as MomentOld)}),
  },
  moment_end: {
    title: 'a date and time, the last day',
    kind: 'string',
    static: () => ({mock: createMockDataFn<MomentEnd>(), runType: getRunType<MomentEnd>()}),
    value: () => ({mock: createMockDataFn('x' as MomentEnd), runType: getRunType('x' as MomentEnd)}),
  },
  moment_space_both: {
    title: 'a date and time, a space between, both limits',
    kind: 'string',
    static: () => ({mock: createMockDataFn<MomentSpaceBoth>(), runType: getRunType<MomentSpaceBoth>()}),
    value: () => ({mock: createMockDataFn('x' as MomentSpaceBoth), runType: getRunType('x' as MomentSpaceBoth)}),
  },
  moment_coarse: {
    title: 'a date and hour, both limits',
    kind: 'string',
    static: () => ({mock: createMockDataFn<MomentCoarse>(), runType: getRunType<MomentCoarse>()}),
    value: () => ({mock: createMockDataFn('x' as MomentCoarse), runType: getRunType('x' as MomentCoarse)}),
  },
  moment_fine: {
    title: 'a limit finer than the layout',
    refused: 'the layout has no seconds',
    kind: 'string',
    static: () => ({mock: createMockDataFn<MomentFine>(), runType: getRunType<MomentFine>()}),
    value: () => ({mock: createMockDataFn('x' as MomentFine), runType: getRunType('x' as MomentFine)}),
  },
  moment_minutes: {
    title: 'mm:ss, a two-part limit',
    kind: 'string',
    static: () => ({mock: createMockDataFn<MomentMinutes>(), runType: getRunType<MomentMinutes>()}),
    value: () => ({mock: createMockDataFn('x' as MomentMinutes), runType: getRunType('x' as MomentMinutes)}),
  },
  moment_month: {
    title: 'YYYY-MM, after a moment',
    refused: 'the layout has no days',
    kind: 'string',
    static: () => ({mock: createMockDataFn<MomentMonth>(), runType: getRunType<MomentMonth>()}),
    value: () => ({mock: createMockDataFn('x' as MomentMonth), runType: getRunType('x' as MomentMonth)}),
  },
  moment_yearless: {
    title: 'MM-DD, a minimum',
    kind: 'string',
    static: () => ({mock: createMockDataFn<MomentYearless>(), runType: getRunType<MomentYearless>()}),
    value: () => ({mock: createMockDataFn('x' as MomentYearless), runType: getRunType('x' as MomentYearless)}),
  },
  moment_now: {
    title: 'a date and time from now',
    kind: 'string',
    static: () => ({mock: createMockDataFn<MomentNow>(), runType: getRunType<MomentNow>()}),
    value: () => ({mock: createMockDataFn('x' as MomentNow), runType: getRunType('x' as MomentNow)}),
  },
  moment_now_coarse: {
    title: 'a date and hour, since last year',
    kind: 'string',
    static: () => ({mock: createMockDataFn<MomentNowCoarse>(), runType: getRunType<MomentNowCoarse>()}),
    value: () => ({mock: createMockDataFn('x' as MomentNowCoarse), runType: getRunType('x' as MomentNowCoarse)}),
  },
  moment_now_old: {
    title: 'a date and time, until 200 years ago',
    kind: 'string',
    static: () => ({mock: createMockDataFn<MomentNowOld>(), runType: getRunType<MomentNowOld>()}),
    value: () => ({mock: createMockDataFn('x' as MomentNowOld), runType: getRunType('x' as MomentNowOld)}),
  },
  day: {
    title: 'a Date with no limit',
    kind: 'class',
    options: DATES,
    static: () => ({mock: createMockDataFn<TF.Date>(), runType: getRunType<TF.Date>()}),
    value: () => ({mock: createMockDataFn(day as TF.Date), runType: getRunType(day as TF.Date)}),
  },
  day_min: {
    title: 'a Date, a minimum',
    kind: 'class',
    options: DATES,
    static: () => ({mock: createMockDataFn<DayMin>(), runType: getRunType<DayMin>()}),
    value: () => ({mock: createMockDataFn(day as DayMin), runType: getRunType(day as DayMin)}),
  },
  day_min_time: {
    title: 'a Date, a minimum with a time',
    kind: 'class',
    static: () => ({mock: createMockDataFn<DayMinTime>(), runType: getRunType<DayMinTime>()}),
    value: () => ({mock: createMockDataFn(day as DayMinTime), runType: getRunType(day as DayMinTime)}),
  },
  day_max: {
    title: 'a Date, a maximum',
    kind: 'class',
    static: () => ({mock: createMockDataFn<DayMax>(), runType: getRunType<DayMax>()}),
    value: () => ({mock: createMockDataFn(day as DayMax), runType: getRunType(day as DayMax)}),
  },
  day_late: {
    title: 'a Date, a maximum after now',
    kind: 'class',
    static: () => ({mock: createMockDataFn<DayLate>(), runType: getRunType<DayLate>()}),
    value: () => ({mock: createMockDataFn(day as DayLate), runType: getRunType(day as DayLate)}),
  },
  day_between: {
    title: 'a Date, both limits, exclusive',
    kind: 'class',
    static: () => ({mock: createMockDataFn<DayBetween>(), runType: getRunType<DayBetween>()}),
    value: () => ({mock: createMockDataFn(day as DayBetween), runType: getRunType(day as DayBetween)}),
  },
  day_one: {
    title: 'a Date, one instant left',
    kind: 'class',
    static: () => ({mock: createMockDataFn<DayOne>(), runType: getRunType<DayOne>()}),
    value: () => ({mock: createMockDataFn(day as DayOne), runType: getRunType(day as DayOne)}),
  },
  day_old: {
    title: 'a Date before 1901',
    kind: 'class',
    static: () => ({mock: createMockDataFn<DayOld>(), runType: getRunType<DayOld>()}),
    value: () => ({mock: createMockDataFn(day as DayOld), runType: getRunType(day as DayOld)}),
  },
  day_future: {
    title: 'a Date from now',
    kind: 'class',
    static: () => ({mock: createMockDataFn<TF.DateFuture>(), runType: getRunType<TF.DateFuture>()}),
    value: () => ({mock: createMockDataFn(day as TF.DateFuture), runType: getRunType(day as TF.DateFuture)}),
  },
  day_past: {
    title: 'a Date until now',
    kind: 'class',
    static: () => ({mock: createMockDataFn<TF.DatePast>(), runType: getRunType<TF.DatePast>()}),
    value: () => ({mock: createMockDataFn(day as TF.DatePast), runType: getRunType(day as TF.DatePast)}),
  },
  day_last_year: {
    title: 'a Date of the last year',
    kind: 'class',
    static: () => ({mock: createMockDataFn<DayLastYear>(), runType: getRunType<DayLastYear>()}),
    value: () => ({mock: createMockDataFn(day as DayLastYear), runType: getRunType(day as DayLastYear)}),
  },
  day_ahead: {
    title: 'a Date after now',
    kind: 'class',
    static: () => ({mock: createMockDataFn<DayAhead>(), runType: getRunType<DayAhead>()}),
    value: () => ({mock: createMockDataFn(day as DayAhead), runType: getRunType(day as DayAhead)}),
  },
  day_before_christ: {
    title: 'a Date before year 0',
    kind: 'class',
    static: () => ({mock: createMockDataFn<DayBeforeChrist>(), runType: getRunType<DayBeforeChrist>()}),
    value: () => ({mock: createMockDataFn(day as DayBeforeChrist), runType: getRunType(day as DayBeforeChrist)}),
  },
};

export const FORMAT_DATE_NESTED: Record<string, GeneratedMockCase> = {
  object: {
    title: 'an object of dates',
    kind: 'objectLiteral',
    options: [...MEMBERS, ...LISTS],
    static: () => ({mock: createMockDataFn<Booking>(), runType: getRunType<Booking>()}),
    value: () => ({mock: createMockDataFn(booking as Booking), runType: getRunType(booking as Booking)}),
  },
  tuple: {
    title: 'a tuple of dates, one that draws twice',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<Entry>(), runType: getRunType<Entry>()}),
    value: () => ({mock: createMockDataFn(['x', 1] as Entry), runType: getRunType(['x', 1] as Entry)}),
  },
  union: {
    title: 'a union of dates',
    kind: 'union',
    options: [{unionIndex: 0}, {unionIndex: 1}, {unionIndex: 2}],
    static: () => ({mock: createMockDataFn<Choice>(), runType: getRunType<Choice>()}),
    value: () => ({mock: createMockDataFn(null as Choice), runType: getRunType(null as Choice)}),
  },
  map: {
    title: 'a Map of dates',
    kind: 'class',
    options: LISTS,
    static: () => ({mock: createMockDataFn<ByDay>(), runType: getRunType<ByDay>()}),
    value: () => ({
      mock: createMockDataFn(new Map<string, Date>() as ByDay),
      runType: getRunType(new Map<string, Date>() as ByDay),
    }),
  },
  set: {
    title: 'a Set of dates',
    kind: 'class',
    options: LISTS,
    static: () => ({mock: createMockDataFn<Days>(), runType: getRunType<Days>()}),
    value: () => ({mock: createMockDataFn(new Set<string>() as Days), runType: getRunType(new Set<string>() as Days)}),
  },
  loop: {
    title: 'a date on a loop',
    kind: 'objectLiteral',
    options: MEMBERS,
    static: () => ({mock: createMockDataFn<Diary>(), runType: runTypeOf(getRunTypeId<Diary>())}),
    value: () => ({mock: createMockDataFn(diary as Diary), runType: runTypeOf(getRunTypeId(diary as Diary))}),
  },
};
