// Registration module for the date / time pure fns the Go-side date/time/dateTime/nativeDate emitters
// reach via `utl.getPureFn(<the id below>)`. The Go path constant `dateTimePureFnFilePath` in
// pkg/cachegen/typefunctions/formats/datetime/shared.go MUST match this file's location or the
// pure-fn extractor won't ship these bodies. Importing this file from ../index.ts guarantees the
// registrations run before any user code references a date/time/dateTime/Date format type.

import {registerPureFnFactory} from '../../runtypes/pureFn.ts';
import {
  isDateStringId,
  isDateString_YMDId,
  isDateString_DMYId,
  isDateString_MDYId,
  isDateString_YMId,
  isDateString_MDId,
  isDateString_DMId,
  isHoursId,
  isMinutesId,
  isSecondsId,
  isSecondsWithMsId,
  isSecondsWithLeapId,
  isTimeZoneId,
  isTimeString_ISOId,
  isTimeString_ISO_TZId,
  isTimeString_HHmmssId,
  isTimeString_HHmmId,
  isTimeString_mmssId,
  dateStrToMsId,
  timeStrToMsId,
  relativeNowKeyId,
} from '../../runtypes/pure-fn-ids.generated.ts';
import type {RTUtils} from '../../runtypes/rtUtils.ts';

// The shape the base isDateString resolves to, for the getPureFn lookups in the layout wrappers below.
type IsDateStringFn = (year: string | undefined, month: string, day?: string) => boolean;
type SegmentFn = (segment: string) => boolean;

// ############### Date pure fns ###############
//
// isDateString is the base leap-year-aware validator; the six layout wrappers split on '-' and reach
// it via utl.getPureFn, so the Go extractor records the transitive dep.

export const isDateString = registerPureFnFactory(function () {
  // -1 unless exactly `len` ASCII digits. Not `Number()`, which takes '0x1F', '1e03', '+1', ' 1' and '1.' too.
  function digitsVal(part: string, len: number): number {
    if (part.length !== len) return -1;
    let val = 0;
    for (let i = 0; i < len; i++) {
      const digit = part.charCodeAt(i) - 48;
      if (digit < 0 || digit > 9) return -1;
      val = val * 10 + digit;
    }
    return val;
  }
  return function _isDateString(year: string | undefined, month: string, day?: string): boolean {
    // `undefined` means the layout has no such part; an empty string is a missing one and fails.
    const yearNum = year === undefined ? -1 : digitsVal(year, 4);
    if (year !== undefined && yearNum < 0) return false;
    const monthNum = digitsVal(month, 2);
    if (monthNum < 1 || monthNum > 12) return false;
    if (day !== undefined) {
      const dayNum = digitsVal(day, 2);
      if (dayNum < 1 || dayNum > 31) return false;
      if (monthNum === 2) {
        if (dayNum > 29) return false;
        if (yearNum >= 0 && dayNum === 29 && !(yearNum % 4 === 0 && (yearNum % 100 !== 0 || yearNum % 400 === 0))) return false;
      } else if ((monthNum === 4 || monthNum === 6 || monthNum === 9 || monthNum === 11) && dayNum > 30) {
        return false;
      }
    }
    return true;
  };
}, isDateStringId);

export const isDateString_YMD = registerPureFnFactory(function (utl: RTUtils) {
  const isDate = utl.getPureFn(isDateString) as IsDateStringFn;
  return function _is_ymd(value: string): boolean {
    const parts = value.split('-');
    return parts.length === 3 && isDate(parts[0]!, parts[1]!, parts[2]!);
  };
}, isDateString_YMDId);

export const isDateString_DMY = registerPureFnFactory(function (utl: RTUtils) {
  const isDate = utl.getPureFn(isDateString) as IsDateStringFn;
  return function _is_dmy(value: string): boolean {
    const parts = value.split('-');
    return parts.length === 3 && isDate(parts[2]!, parts[1]!, parts[0]!);
  };
}, isDateString_DMYId);

export const isDateString_MDY = registerPureFnFactory(function (utl: RTUtils) {
  const isDate = utl.getPureFn(isDateString) as IsDateStringFn;
  return function _is_mdy(value: string): boolean {
    const parts = value.split('-');
    return parts.length === 3 && isDate(parts[2]!, parts[0]!, parts[1]!);
  };
}, isDateString_MDYId);

export const isDateString_YM = registerPureFnFactory(function (utl: RTUtils) {
  const isDate = utl.getPureFn(isDateString) as IsDateStringFn;
  return function _is_ym(value: string): boolean {
    const parts = value.split('-');
    return parts.length === 2 && isDate(parts[0]!, parts[1]!);
  };
}, isDateString_YMId);

export const isDateString_MD = registerPureFnFactory(function (utl: RTUtils) {
  const isDate = utl.getPureFn(isDateString) as IsDateStringFn;
  return function _is_md(value: string): boolean {
    const parts = value.split('-');
    return parts.length === 2 && isDate(undefined, parts[0]!, parts[1]!);
  };
}, isDateString_MDId);

export const isDateString_DM = registerPureFnFactory(function (utl: RTUtils) {
  const isDate = utl.getPureFn(isDateString) as IsDateStringFn;
  return function _is_dm(value: string): boolean {
    const parts = value.split('-');
    return parts.length === 2 && isDate(undefined, parts[1]!, parts[0]!);
  };
}, isDateString_DMId);

// ############### Time pure fns ###############
//
// Every layout here is FIXED-SHAPE (two ASCII digits per segment, ':' between them), so the fns check
// character codes at fixed positions instead of splitting and regex-testing per segment: the split
// version measured 4-5x slower, all of it array allocation and per-segment regex + `Number()` calls.
// charCode arithmetic keeps the same strictness those regexes bought, since a single digit ('8:3:6'),
// whitespace and non-ASCII numerals all fail the 0-9 code range. Each factory redeclares its two-digit
// helper, because the extractor lifts factory bodies alone.

// A standalone segment is exactly TWO ASCII digits within the bound.
export const isHours = registerPureFnFactory(function () {
  return function _is_h(hours: string): boolean {
    if (hours.length !== 2) return false;
    const tens = hours.charCodeAt(0) - 48;
    const ones = hours.charCodeAt(1) - 48;
    return tens >= 0 && tens <= 9 && ones >= 0 && ones <= 9 && tens * 10 + ones <= 23;
  };
}, isHoursId);

export const isMinutes = registerPureFnFactory(function () {
  return function _is_m(mins: string): boolean {
    if (mins.length !== 2) return false;
    const tens = mins.charCodeAt(0) - 48;
    const ones = mins.charCodeAt(1) - 48;
    return tens >= 0 && tens <= 9 && ones >= 0 && ones <= 9 && tens * 10 + ones <= 59;
  };
}, isMinutesId);

export const isSeconds = registerPureFnFactory(function () {
  return function _is_s(secs: string): boolean {
    if (secs.length !== 2) return false;
    const tens = secs.charCodeAt(0) - 48;
    const ones = secs.charCodeAt(1) - 48;
    return tens >= 0 && tens <= 9 && ones >= 0 && ones <= 9 && tens * 10 + ones <= 59;
  };
}, isSecondsId);

// Seconds with an optional MILLISECOND fraction, exactly three digits, because this backs the layouts
// that name them (`HH:mm:ss.sss`). The RFC 3339 rule, where the fraction may be any length, lives in
// isSecondsWithLeap below: deliberately different questions. Only `dd` and `dd.ddd` are accepted, so
// the dot sits at index 2 or nowhere.
export const isSecondsWithMs = registerPureFnFactory(function () {
  function digitsRun(s: string, start: number, end: number): boolean {
    for (let i = start; i < end; i++) {
      const code = s.charCodeAt(i);
      if (code < 48 || code > 57) return false;
    }
    return true;
  }
  return function _is_s_ms(secsAndMs: string): boolean {
    const len = secsAndMs.length;
    if (len !== 2 && !(len === 6 && secsAndMs.charCodeAt(2) === 46)) return false;
    const tens = secsAndMs.charCodeAt(0) - 48;
    const ones = secsAndMs.charCodeAt(1) - 48;
    if (tens < 0 || tens > 9 || ones < 0 || ones > 9 || tens * 10 + ones > 59) return false;
    return len === 2 || digitsRun(secsAndMs, 3, 6);
  };
}, isSecondsWithMsId);

// The same, but tolerating second 60 and a fraction of ANY length: whether that leap second is REAL
// depends on the offset, which only isTimeString_ISO_TZ knows, so this one just admits it.
export const isSecondsWithLeap = registerPureFnFactory(function () {
  return function _is_s_leap(secsAndMs: string): boolean {
    const len = secsAndMs.length;
    if (len < 2) return false;
    const tens = secsAndMs.charCodeAt(0) - 48;
    const ones = secsAndMs.charCodeAt(1) - 48;
    if (tens < 0 || tens > 9 || ones < 0 || ones > 9 || tens * 10 + ones > 60) return false;
    if (len === 2) return true;
    if (secsAndMs.charCodeAt(2) !== 46 || len === 3) return false;
    for (let i = 3; i < len; i++) {
      const code = secsAndMs.charCodeAt(i);
      if (code < 48 || code > 57) return false;
    }
    return true;
  };
}, isSecondsWithLeapId);

export const isTimeZone = registerPureFnFactory(function (utl: RTUtils) {
  const isH = utl.getPureFn(isHours) as SegmentFn;
  const isM = utl.getPureFn(isMinutes) as SegmentFn;
  return function _is_tz(timeZone: string): boolean {
    if (timeZone === 'Z' || timeZone === 'z') return true;
    const parts = timeZone.split(':');
    return parts.length === 2 && isH(parts[0]!) && isM(parts[1]!);
  };
}, isTimeZoneId);

// `HH:mm:ss` or `HH:mm:ss.mmm` — length says which, the dot confirms it.
export const isTimeString_ISO = registerPureFnFactory(function () {
  function twoDigitsLE(s: string, at: number, max: number): boolean {
    const tens = s.charCodeAt(at) - 48;
    const ones = s.charCodeAt(at + 1) - 48;
    return tens >= 0 && tens <= 9 && ones >= 0 && ones <= 9 && tens * 10 + ones <= max;
  }
  return function _is_iso(value: string): boolean {
    const len = value.length;
    if (len !== 8 && !(len === 12 && value.charCodeAt(8) === 46)) return false;
    if (value.charCodeAt(2) !== 58 || value.charCodeAt(5) !== 58) return false;
    if (!twoDigitsLE(value, 0, 23) || !twoDigitsLE(value, 3, 59) || !twoDigitsLE(value, 6, 59)) return false;
    for (let i = 9; i < len; i++) {
      const code = value.charCodeAt(i);
      if (code < 48 || code > 57) return false;
    }
    return true;
  };
}, isTimeString_ISOId);

// RFC 3339 full-time: HH:MM:SS[.frac] then `Z` or a ±HH:MM offset. The offset is parsed here rather
// than delegated because of the leap second: a second of 60 is only real at 23:59:60 UTC, so
// `23:59:60+01:00` (22:59 UTC) is invalid while `01:29:60+01:30` is the same instant as `23:59:60Z`
// and valid, and that answer needs the local time and the offset together.
export const isTimeString_ISO_TZ = registerPureFnFactory(function () {
  const MINUTES_PER_DAY = 1440;
  // -1 when either character is not an ASCII digit, the value otherwise.
  function twoDigitsVal(s: string, at: number): number {
    const tens = s.charCodeAt(at) - 48;
    const ones = s.charCodeAt(at + 1) - 48;
    if (tens < 0 || tens > 9 || ones < 0 || ones > 9) return -1;
    return tens * 10 + ones;
  }
  return function _is_iso_tz(value: string): boolean {
    const len = value.length;
    if (len < 9) return false;
    let timeEnd: number;
    let offsetMinutes: number;
    const last = value.charCodeAt(len - 1);
    if (last === 90 || last === 122) {
      // 'Z' / 'z'
      timeEnd = len - 1;
      offsetMinutes = 0;
    } else {
      // An offset is always exactly `±HH:MM`, so its sign sits six from the end.
      const at = len - 6;
      if (at < 8) return false;
      const sign = value.charCodeAt(at);
      if (sign !== 43 && sign !== 45) return false;
      if (value.charCodeAt(at + 3) !== 58) return false;
      const offsetHours = twoDigitsVal(value, at + 1);
      const offsetMins = twoDigitsVal(value, at + 4);
      if (offsetHours < 0 || offsetHours > 23 || offsetMins < 0 || offsetMins > 59) return false;
      offsetMinutes = (offsetHours * 60 + offsetMins) * (sign === 45 ? -1 : 1);
      timeEnd = at;
    }
    // The time half: `HH:MM:SS` at 0-8, then an optional `.` + digit fraction.
    if (timeEnd < 8) return false;
    if (value.charCodeAt(2) !== 58 || value.charCodeAt(5) !== 58) return false;
    const hours = twoDigitsVal(value, 0);
    const mins = twoDigitsVal(value, 3);
    const secs = twoDigitsVal(value, 6);
    if (hours < 0 || hours > 23 || mins < 0 || mins > 59 || secs < 0 || secs > 60) return false;
    if (timeEnd > 8) {
      if (value.charCodeAt(8) !== 46 || timeEnd === 9) return false;
      for (let i = 9; i < timeEnd; i++) {
        const code = value.charCodeAt(i);
        if (code < 48 || code > 57) return false;
      }
    }
    if (secs !== 60) return true;
    const utcMinutes = (hours * 60 + mins - offsetMinutes + MINUTES_PER_DAY * 2) % MINUTES_PER_DAY;
    return utcMinutes === 23 * 60 + 59;
  };
}, isTimeString_ISO_TZId);

export const isTimeString_HHmmss = registerPureFnFactory(function () {
  function twoDigitsLE(s: string, at: number, max: number): boolean {
    const tens = s.charCodeAt(at) - 48;
    const ones = s.charCodeAt(at + 1) - 48;
    return tens >= 0 && tens <= 9 && ones >= 0 && ones <= 9 && tens * 10 + ones <= max;
  }
  return function _is_hhmmss(value: string): boolean {
    return (
      value.length === 8 &&
      value.charCodeAt(2) === 58 &&
      value.charCodeAt(5) === 58 &&
      twoDigitsLE(value, 0, 23) &&
      twoDigitsLE(value, 3, 59) &&
      twoDigitsLE(value, 6, 59)
    );
  };
}, isTimeString_HHmmssId);

export const isTimeString_HHmm = registerPureFnFactory(function () {
  function twoDigitsLE(s: string, at: number, max: number): boolean {
    const tens = s.charCodeAt(at) - 48;
    const ones = s.charCodeAt(at + 1) - 48;
    return tens >= 0 && tens <= 9 && ones >= 0 && ones <= 9 && tens * 10 + ones <= max;
  }
  return function _is_hhmm(value: string): boolean {
    return value.length === 5 && value.charCodeAt(2) === 58 && twoDigitsLE(value, 0, 23) && twoDigitsLE(value, 3, 59);
  };
}, isTimeString_HHmmId);

export const isTimeString_mmss = registerPureFnFactory(function () {
  function twoDigitsLE(s: string, at: number, max: number): boolean {
    const tens = s.charCodeAt(at) - 48;
    const ones = s.charCodeAt(at + 1) - 48;
    return tens >= 0 && tens <= 9 && ones >= 0 && ones <= 9 && tens * 10 + ones <= max;
  }
  return function _is_mmss(value: string): boolean {
    return value.length === 5 && value.charCodeAt(2) === 58 && twoDigitsLE(value, 0, 59) && twoDigitsLE(value, 3, 59);
  };
}, isTimeString_mmssId);

// ############### Bound comparison pure fns ###############
//
// These convert a validated value (or a relative `now±P…` spec) to a numeric comparison key. The Go
// emitter bakes absolute bounds as precomputed numbers on the SAME scale, so a min/max check is a
// plain `key(value) >= bakedMin` / `<= relativeNowKey(spec, dateLayout, timeLayout)()`.
// Scales (must match pkg/cachegen/typefunctions/formats/datetime/literals.go):
//   - date / dateTime / native Date → epoch milliseconds (UTC)
//   - time                          → milliseconds-of-day
// Canonical fills for partial layouts: missing year → 2000, missing day → 1, inlined in each factory
// because pure-fn factories can't capture outer-scope bindings.

// UTC epoch ms for a date value already known to be valid in `layout`, one of the DateFmt strings.
export const dateStrToMs = registerPureFnFactory(function () {
  return function _date_to_ms(value: string, layout: string): number {
    const parts = value.split('-');
    // Canonical fill for yearless layouts (MM-DD / DD-MM), which MUST match Go's defaultFillYear in
    // literals.go; 2000 is a leap year so '02-29' is representable. A literal, not an outer const:
    // pure-fn factories can't capture outer-scope bindings.
    let year = 2000;
    let month = 1;
    let day = 1;
    switch (layout) {
      case 'ISO':
      case 'YYYY-MM-DD':
        year = Number(parts[0]);
        month = Number(parts[1]);
        day = Number(parts[2]);
        break;
      case 'DD-MM-YYYY':
        day = Number(parts[0]);
        month = Number(parts[1]);
        year = Number(parts[2]);
        break;
      case 'MM-DD-YYYY':
        month = Number(parts[0]);
        day = Number(parts[1]);
        year = Number(parts[2]);
        break;
      case 'YYYY-MM':
        year = Number(parts[0]);
        month = Number(parts[1]);
        break;
      case 'MM-DD':
        month = Number(parts[0]);
        day = Number(parts[1]);
        break;
      case 'DD-MM':
        day = Number(parts[0]);
        month = Number(parts[1]);
        break;
    }
    // `Date.UTC` reads the years 0 to 99 as 1900 to 1999. 400 years are always the same number of ms.
    return Date.UTC(year + 400, month - 1, day, 0, 0, 0, 0) - 12622780800000;
  };
}, dateStrToMsId);

// ms of the day in UTC for a time valid in `layout`. Empty layout: an hour-first time beside a date, where an offset
// may move the date. With no date the day does not count, but a leap second still comes after 23:59:59.
export const timeStrToMs = registerPureFnFactory(function () {
  return function _time_to_ms(value: string, layout: string): number {
    let body = value;
    let offset = 0;
    if (layout === '' || layout === 'ISO' || layout === 'HH:mm:ss[.mmm]TZ') {
      const last = body.charCodeAt(body.length - 1);
      if (last === 90 || last === 122) {
        body = body.substring(0, body.length - 1);
      } else {
        const plus = body.indexOf('+');
        const minus = body.lastIndexOf('-');
        const cut = plus !== -1 ? plus : minus;
        if (cut > 0) {
          const minutes = Number(body.substring(cut + 1, cut + 3)) * 60 + Number(body.substring(cut + 4));
          // False for a broken offset too: it only adds the format error.
          if (minutes < 1440) offset = plus === -1 ? -minutes : minutes;
          body = body.substring(0, cut);
        }
      }
    }
    let hours = 0;
    let mins = 0;
    let secMs = 0;
    if (layout === 'HH') return Number(body) * 3600000;
    if (layout === 'mm') return Number(body) * 60000;
    if (layout === 'ss') return Number(body) * 1000;
    const parts = body.split(':');
    if (layout === 'HH:mm') {
      hours = Number(parts[0]);
      mins = Number(parts[1]);
    } else if (layout === 'mm:ss') {
      mins = Number(parts[0]);
      secMs = Number(parts[1]) * 1000;
    } else {
      // 'HH:mm' beside a date sends '14:30' here: absent segments are 0.
      hours = Number(parts[0]);
      mins = parts[1] ? Number(parts[1]) : 0;
      if (parts[2]) {
        const secParts = parts[2].split('.');
        const digits = secParts[1];
        secMs = Number(secParts[0]) * 1000;
        // `.5` is 500 ms, and digits after the third are dropped.
        if (digits) secMs += Number(digits.length === 3 ? digits : (digits + '00').substring(0, 3));
      }
    }
    if (offset !== 0) {
      mins += hours * 60 - offset;
      hours = 0;
      if (layout !== '') mins = (mins + 1440) % 1440;
    }
    return hours * 3600000 + mins * 60000 + secMs;
  };
}, timeStrToMsId);

// Parses a `now` or `now±P…` spec once; the returned fn is hoisted and called per check, or by a mock with its own clock.
// The result is cut to what the layouts can write, so the current month passes `min: 'now'` on YYYY-MM.
// An empty layout is an absent half. With no date half, date components are ignored: the build rejects them.
export const relativeNowKey = registerPureFnFactory(function () {
  function parseDuration(tail: string) {
    const out = {years: 0, months: 0, weeks: 0, days: 0, hours: 0, minutes: 0, seconds: 0};
    const body = tail.substring(1); // drop leading 'P'
    const tIdx = body.indexOf('T');
    const datePart = tIdx === -1 ? body : body.substring(0, tIdx);
    const timePart = tIdx === -1 ? '' : body.substring(tIdx + 1);
    const re = /(\d+)([A-Z])/g;
    let match: RegExpExecArray | null;
    while ((match = re.exec(datePart)) !== null) {
      const val = Number(match[1]);
      if (match[2] === 'Y') out.years = val;
      else if (match[2] === 'M') out.months = val;
      else if (match[2] === 'W') out.weeks = val;
      else if (match[2] === 'D') out.days = val;
    }
    re.lastIndex = 0;
    while ((match = re.exec(timePart)) !== null) {
      const val = Number(match[1]);
      if (match[2] === 'H') out.hours = val;
      else if (match[2] === 'M') out.minutes = val;
      else if (match[2] === 'S') out.seconds = val;
    }
    return out;
  }
  // Keeps only the units the layout writes: mm:ss drops the hour, HH the minutes.
  function cutTime(ms: number, layout: string): number {
    const hidden = layout === 'ss' ? 60000 : layout === 'mm' || layout === 'mm:ss' ? 3600000 : 0;
    const shownMs = hidden === 0 ? ms : ((ms % hidden) + hidden) % hidden;
    let unit = 1;
    if (layout === 'HH') unit = 3600000;
    else if (layout === 'HH:mm' || layout === 'mm') unit = 60000;
    else if (layout === 'HH:mm:ss' || layout === 'mm:ss' || layout === 'ss') unit = 1000;
    return Math.floor(shownMs / unit) * unit;
  }
  function msOfDay(date: Date): number {
    return date.getUTCHours() * 3600000 + date.getUTCMinutes() * 60000 + date.getUTCSeconds() * 1000 + date.getUTCMilliseconds();
  }
  return function _relative_now_key(spec: string, dateLayout: string, timeLayout: string): (at?: number) => number {
    const isPlainNow = spec === 'now';
    const sign = spec[3] === '-' ? -1 : 1;
    const duration = parseDuration(spec.substring(4));
    const timeMs = sign * (duration.hours * 3600000 + duration.minutes * 60000 + duration.seconds * 1000);
    if (dateLayout === '') {
      return function (at?: number) {
        return cutTime(msOfDay(at === undefined ? new Date() : new Date(at)) + timeMs, timeLayout);
      };
    }
    const isExact = dateLayout === 'ISO' && timeLayout === 'ISO';
    return function (at?: number) {
      const result = at === undefined ? new Date() : new Date(at);
      if (!isPlainNow) {
        // Calendar-correct: Y/M first (months vary in length), then W/D and time as fixed offsets.
        result.setUTCFullYear(result.getUTCFullYear() + sign * duration.years);
        result.setUTCMonth(result.getUTCMonth() + sign * duration.months);
        result.setUTCDate(result.getUTCDate() + sign * (duration.weeks * 7 + duration.days));
        result.setTime(result.getTime() + timeMs);
      }
      if (isExact) return result.getTime();
      const time = timeLayout === '' ? 0 : cutTime(msOfDay(result), timeLayout);
      // The same fills as dateStrToMs.
      if (dateLayout === 'MM-DD' || dateLayout === 'DD-MM') result.setUTCFullYear(2000);
      else if (dateLayout === 'YYYY-MM') result.setUTCDate(1);
      result.setUTCHours(0, 0, 0, 0);
      return result.getTime() + time;
    };
  };
}, relativeNowKeyId);
