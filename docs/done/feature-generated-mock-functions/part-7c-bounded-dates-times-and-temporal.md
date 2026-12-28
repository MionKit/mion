---
type: feature
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-26
---

# Generated mocks part 7c: string dates and times, bounded Date, bounded Temporal

## Size

`complex`, at the small end: one PR, no new layer, option or diagnostic. It crosses Go and TS, gives one existing
validator helper an optional argument, and bumps the disk cache format. The three groups (strings, `Date`, Temporal)
share one bound model and one test table, so splitting them would edit the same places three times.

Final size: as sized, one PR.

## What was built (2026-12-28), where it differs from the plan below

- **Names.** `mockEpochMs(r, last, first?)` draws the number and picks the 1901 start itself, `mockDateLayout`,
  `mockTimeLayout` and `mockDateTimeLayout` write the text, `mockNextMonth` moves a `YYYY-MM` limit, `mockTemporalKey`
  draws the bigint. All in `mockDateDraws-pure-fns.ts`, called by the walker too. `mockNeedsTemporal` (part 6) throws
  the polyfill message.
- **Order of the limits.** The upper limits are read before the lower ones, and a `Date` reads the clock first, as the
  walker does. Temporal reads the lower ones first.
- **Temporal's `now`** is one hoisted function: the mock's clock in UTC when seeded, `Temporal.Now.zonedDateTimeISO()` when not.
- **`PlainTime`** passes the first and the last instant of the day, so an open edge stops there.
- **`splitChar: ''`** is generated: printed as written, its limits read with a `T`, as the walker does.
- **Left to the walker**, each a row in part 10's table: a time in a limit written another way than its layout or read
  another way by the check, a `PlainYearMonth` limit with a calendar, a wrong format that was let through. A param of
  the wrong type falls under 7a's row: the date formats use its `MockReads` table.
- **The clock** of the validator takes an instant. Its body changed, so its id did: a client built with another version
  cannot use a validator with a `now` limit sent by the server. That holds for every edit of a built-in function.
  Disk cache format 55.
- **Findings.** A has its own todo (`date-bounds-leftovers-3-layouts-with-a-gap.md`), B is row 31 of
  `small-finds-of-the-generated-mocks.md`, C is a build error on main now.
- **One reader** (`readBound`) gives the check and the mock their number or clock. A Go test compares both for every layout.
- **Fuzzing.** The random types have no `Date` with limits, so the smoke test has none; the fixed cases cover it.
- **The parity suite** holds a selection of the layout and limit pairs. 9,000 random types, 1,800 of them made of these
  formats, gave main's own values when this part was built.
- **Pins.** Each value and draw count was recorded on main before a draw moved: `mockDatePins.ts`.

## Problem

After part 7b, a type with a date, a time or a bounded `Date` / Temporal still has no generated mock, and neither has any
type around it:

```ts
interface Booking {day: TF.StringDate<{min: '2020-01-01'}>; at: TF.Date<{min: 'now-P1Y'}>; open: TFT.PlainTime<{min: '08:00'}>}
createMockDataFn<Booking>()(); // one of these members keeps the whole type on the walker
```

When this part is done, each of them has a typed generated mock, with today's seeded values.

## Context

### What this part builds on

- **Precondition**: the walker's known wrong values are fixed on main, in their own PR before part 1. Two of its fixes meet
  this part: a Temporal `now` bound reads the seeded clock, and `undefined` from a registered mock function runs the
  built-in mock.
- **Precondition**: the date and time formats give right answers with bounds. That fix PR is merged after the one above and
  before this part, and it changes `validate`, the build check and the walker together:
  - a dateTime value is read in its declared date and time layouts (`DD-MM-YYYY`, `HH`, `mm:ss`). Its bound has an ISO
    date, then a time in the declared layout or, when it does not fit, in the first full layout that does (`HH:mm:ss`,
    `HH:mm`, `mm:ss`, `HH`);
  - years 0000 to 0099 are read as written, and a range that ends before 1901 is mocked;
  - a `now±P` bound is written in the field's layout and read back, so it sits on the layout's grid;
  - `gt` on `YYYY-MM` moves one month, and a missing bound on `MM-DD` / `DD-MM` is the edge of the year 2000;
  - `PlainYearMonth` takes weeks and days, `PlainTime` stops at midnight, a month before year 0 is built right;
  - a Temporal format with no parameter builds, and an empty bound (`min: ''`) is a build error.

  "The walker" below is the fixed one. **Read the merged fixes first**: where a table here and the code differ, the code
  is right, and generated code follows it.
- Part 1: family tag `mk`, signature `(c: MockCall) => T_<id>`, context `{r, o, d}` (random source, options, defaults; 7a adds `f`),
  pure registered helpers that draw only through `r.float()`, `CodeNS` = no entry = the walker. A draw is **moved** into a
  helper and called from its old place, never copied. `checkSameValues` compares values and draws with the walker, and
  `ALLOWED_DIFFERENCES` is its only list of exceptions.
- Part 6: the plain `Date` arm, the plain Temporal arms, the Temporal check (its message names the polyfill).
- Part 7a: "how this format mocks", an optional capability on a Go format emitter, asked before the kind's draw is made. It
  answers a draw (**one expression**), "the kind draws", or "not generated yet" (`CodeNS`). 7a prints the layers around
  it: `c.f.format?.<T>(c, '<node id>') ?? <draw>`, so a function from `registerMockingFunction` is asked first, for every
  kind. Then the hook's value check (part 8). The attempts (7d) and the format transform never apply to a date.
- 7b is only a merge order: nothing here uses it. No date or Temporal draw can fail sampling. A Temporal bound that does
  not parse is a user mistake: it throws at once, and a union does not try its next arm.
- Formatted dates and Temporal values print unbranded in `T_<id>`: `string`, `Date`, `Temporal.PlainDate`. No cast is
  needed. Read from an emitted TS type module.

### How the walker mocks them today

One model for all: the bounds become one inclusive range `[lo, hi]` on a number scale, one value is drawn on it, and
the value is written back as text or as an instance.

- `min` / `max` are inclusive. `gt` / `lt` move one **step** inward. The tightest edge wins. The JSON Schema spellings
  (`minimum`, `exclusiveMinimum`, ...) are already renamed when Go or the walker reads them.
- `hi <= lo`: the value is `lo` and **nothing is drawn**. This also covers an empty or inverted range.
- Otherwise one `float()`: `lo + floor(float * (hi - lo + 1))`.
- Reading `now` draws nothing. `r.now()` is the clock, or 1700000000000 (2023-11-14T22:13:20Z) under a seed.

| Format | Scale | Range when an edge is missing | Step of `gt` / `lt` |
| --- | --- | --- | --- |
| `date` | ms of the UTC midnight | 1901-01-01 (-2177452800000) to 9999-12-31 (253402214400000). No year in the layout, one bound or more: 2000-01-01 to 2000-12-31 | one day. `gt` on `YYYY-MM`: one month |
| `time` | ms of the day | 0 to the layout's last value | `HH` 3600000; `mm`, `HH:mm` 60000; `ss`, `mm:ss`, `HH:mm:ss` 1000; others 1 |
| `dateTime` | epoch ms | 1901-01-01 to 9999-12-31 plus the time layout's last value | the time layout's step |
| native `Date` | epoch ms | 1901-01-01 to `r.now()` | 1 |

- 1901 is not a typo: it stays, or every seeded date would change. When `hi` is below it, it is not used: `lo` is the given
  bound, else 0000-01-01, or `hi` itself for a `Date` that ends before year 0.
- Last value of a time layout: `HH` 23 h; `mm` 59 min; `ss` 59 s; `HH:mm` 23:59; `mm:ss` 59:59; `HH:mm:ss` 23:59:59; the ones
  with milliseconds 23:59:59.999. `ISO` and `HH:mm:ss[.mmm]TZ` always end in `Z` and always write the milliseconds.
- **`dateTime` with no bound draws twice**: a date over the date range, then a time over the time range. With any bound it
  draws once and splits the result at midnight. Defaults: `ISO`, `ISO`, separator `T`.
- **A native `Date` never goes past `now`**, even with a later `max`: the missing `hi` is `now`, and `max` only lowers it.
- A `nativeDate` annotation with no bound (`TF.Date`) is the plain `Date` mock: `minDate` / `maxDate`, hook bounds. With a
  bound, both are ignored.

**Temporal** has the same model with bigint keys. Only the six types with an order take bounds; `PlainMonthDay` and
`Duration` have no format.

| Type | Key | Back from the key | Step |
| --- | --- | --- | --- |
| `Instant` | `epochNanoseconds` | `Instant.fromEpochNanoseconds(k)` | 1 ns |
| `ZonedDateTime` | `epochNanoseconds` | the instant in zone `UTC` | 1 ns |
| `PlainDate`, `PlainDateTime` | the value read as UTC, its `epochNanoseconds` | the UTC instant's plain date / date time | one day / 1 ns |
| `PlainTime` | the time on 1970-01-01, read as UTC | the UTC instant's plain time | 1 ns |
| `PlainYearMonth` | `year * 12 + month - 1` | `{year, month}`, `k / 12` rounded down, so it works below year 0 | 1 month |

- A missing edge is the other edge plus or minus `18250 * step`, kept inside the day for `PlainTime`. No bound at all: part 6's plain mock.
- The draw: with `n = hi - lo + 1` and `bits` its length in base 2, take 30 bits per `float()` until `bits` are covered, mask
  to `bits`, and start again while the result is `>= n`.
- A relative bound starts from now as that type, taken from `r.now()` (today's code still reads `Temporal.Now`; the fix
  above changes it), then adds or subtracts the duration. `PlainYearMonth` starts from today's `PlainDate` and takes the
  month last, in the walker and in the validator.
- A bound that does not parse throws Temporal's own `RangeError` at the call. With no Temporal, the message naming the
  polyfill is thrown at the call.

### What the validator does with the same bounds (the scale to match)

- **String dates, times, `Date`.** Go parses each absolute bound at build time and prints the key as a number. It also checks
  it: a literal that does not match the layout, `min` above `max`, or both `min` and `gt` is a build error
  (`format-invalid-params`), at mock sites too. A relative bound becomes a clock function made once by the pure function
  `relativeNowKey(spec, dateLayout, timeLayout)`, `''` for the half a format does not have, and called at each check. It
  shifts the clock, then cuts it to what the layouts write (`YYYY-MM` gives day 1, `MM-DD` the year 2000, `mm` the minute
  of its hour). `mockDateBoundKeys.test.ts` compares it with the walker's copy. It reads the live clock. The package build empties the file it
  lives in (`dateTime-pure-fns`, in the hollow list), so ordinary code such as the walker cannot call it in a consumer
  app. That is why the walker has its own two parsers, of literals and of `now±P`.
- **Temporal.** Go has no Temporal parser. It checks only the `now±P` grammar and units. Absolute bounds are parsed once by
  Temporal itself when the validator is created.

### Proofs gathered (2026-12-26, re-check in words)

- **Go's keys against the walker's own parser.** 44,316 valid literals (every date layout over 16 years, every time layout,
  dateTimes with every kind of time half) through Go's literal parser and the walker's: equal, except years 0000 to 0099
  and the dateTime time halves `HH` and `mm:ss`. The date fix PR makes those equal. Run the comparison again after it.
- **The design against the walker.** Hand written helpers and bodies in the shape of Design, 200 seeds, every date layout
  and time layout, 27 dateTime pairs, `now` with and without offsets, `Date`, and the six Temporal types: 31,800 values
  compared, 0 different. The relative keys came from the validator's `relativeNowKey` with its clock replaced.
  This was against the walker **before** the two fix PRs. The fixed rows need the comparison again: `checkSameValues`.
- **Types.** The bodies pass `tsc --strict --noUncheckedIndexedAccess --exactOptionalPropertyTypes` with the
  `esnext.temporal` lib, with no cast.
- **scriptc 0.5.1** (`build --strict --tier static-only`): the string, `Date` and `relativeNowKey` code (with an optional
  argument, called with and without it) and the bigint draw build, and the binary prints the same values as Node. The
  first Temporal name stops the build with SC2020.

### Owner rules for this feature (strict, 2026-12-26)

1. No big change to the architecture beyond the umbrella. A bug fix found on the way is only the smallest fix.
2. Anything else found (bug, doubtful logic, new design, wider refactor, breaking change): describe it to the owner
   with a tiny example, do not build it.
3. Seeded mock output: **this part changes none.**
4. Every new Go kind walk is a visitor under the visitor contract test (labelled switch, row test).

Two owner decisions (2026-12-26): a clear check proves that generated functions and the walker give the same values and
draws, for fixed and random types, until part 10. And no functionality exists twice at the end.

### In flight elsewhere

PR #928 edits the restore emitters, `accessors.go` and the format count rules. This part touches none of them, but both
may bump the disk cache format: whichever merges second takes main + 1.

## Blockers

**1. Two readers of a fixed bound: the walker's own parser and the validator's in Go.** Solution, confirmed by the owner
(2026-12-26): the mock takes **the validator's keys**, printed by Go. After the date fix PR both readers agree on every bound
that builds, so no value changes, except three the walker still reads wrong: a time that fits only `mm:ss`
(`T30:15`) on another layout, a one-digit part on a layout with no hour (`T5` on `mm`), and a lowercase separator (`t10:30`). Rejected: a run time parser for generated code. It would be a second parser of the same
text and outlive the walker.

**2. A relative bound needs the seeded clock, and `relativeNowKey` reads the live one.** Solution: the clock function it
returns takes an optional instant: no argument means now. The validator's calls stay as they are; the mock calls it
with `c.r.now()`. One parser, one calendar rule and one layout rule serve both, so they cannot drift.
- Cost: the function's id is a hash of its body, so the text of every validator with a `now` bound changes. No verdict
  changes. The cache format is bumped (main + 1), because an old entry names the old id.
- Rejected: a second copy for mocks. It touches no validator, but it keeps two copies of the calendar rule for good,
  against the owner's decision above. The walker's own copy exists today, is not touched here, and goes with part 10.
- Rejected: taking the file out of the hollow list so the walker can call it too. Every bundle that uses a format would
  then ship all date and time bodies.
- Rejected: resolving `now` at build time. The same entry serves seeded and unseeded calls.

**3. Temporal bounds cannot be parsed at build time.** The grammar has time zones and calendars. Solution: the generated
code parses them, **inside the function, at each call**. Rejected: hoisting the parse like the validator does. A bad
bound or a missing Temporal would then throw when `createMockDataFn` runs, not at the call, and the polyfill message
would be lost. Rejected: a Temporal parser in Go.

**4. The missing Temporal message must come first.** `Temporal.PlainDate.from(...)` with no Temporal throws a bare
error. And a registered function must still be asked before that check, as in the walker, while 7a's layers want one
expression. Solution: the draw of a bounded Temporal is a function hoisted in the entry, `(c: MockCall) => Temporal.X`.
It starts with part 6's check, then parses. The layer calls it: `?? draw0(c)`. Rejected: statements in the body before
the layer (the check and the parse would run although the registered function answers).

**5. scriptc has no Temporal.** Solution, as in part 6: print the code as is, no `CodeNS`, no new diagnostic. The scriptc
build stops with SC2020, as it already does for any program that names a Temporal type. String dates and bounded `Date`
build static.

**6. A format answer replaces the kind's draw.** The compiler refuses a function that hoists a helper no code reads. The
plain `Date` draw must therefore not be compiled and then dropped. Solution: 7a's order (the format is asked first, for
classes too). `Date` is the first class kind to use it, so a test here holds it.

None found for: the wire, the public API, diagnostics (invalid bounds are already reported at mock sites), bundles that
do not mock.

## Design

### Which math runs when

| | Build time | Run time |
| --- | --- | --- |
| absolute bound of a string or a `Date` | the key, by the validator's own Go parser, step included | |
| `now±P` bound | the `relativeNowKey` call, hoisted as in the validator | `clock(c.r.now())`, step added |
| missing edge | the number from the table | only a native `Date`'s `hi`: `c.r.now()` |
| two absolute edges, or an edge and its default | one number | |
| an edge with a relative part | | `Math.max(default, ...)` / `Math.min(default, ...)` |
| the lower default when `hi` is below it | Go picks, when `max` / `lt` is absolute | a small helper, only for a relative `max` / `lt` with no lower edge above 1901 |
| `gt` on `YYYY-MM` | the next month, printed as a number | relative: the same helper the walker uses for the next month |
| Temporal | the choice of expressions, the step | parsing, the key, the open edge |

**One Go function prints a bound for both families.** The validator already has it (absolute → number, relative → clock
call). It gains the argument the clock call takes: nothing for a check, `c.r.now()` for a mock. The mock side adds what
only it needs: the defaults, the step, the merge of the edges.

### Helpers (pure, registered, next to the others, moved out of the walker, which then calls them)

- **ms draw** `(r, lo, hi)`: returns `lo` with no draw when `hi <= lo`, else one draw. It is the only place that collapses
  a range, so the generated code needs no check of its own.
- **date text** `(ms, layout)`, **time text** `(ms, layout)`, **dateTime text** `(ms, dateLayout, separator, timeLayout)`,
  the last one built from the first two. They draw nothing.
- **bigint draw** `(r, step, lo, hi)`: `lo` or `hi` may be `undefined`. It fills the missing edge, collapses, and draws as
  in Context.

Rejected: printing the layout's text code inline. Longer entries, and the layouts are already a switch.
Rejected: one helper per Temporal type. A pure function would need Temporal types in its signature.

### Generated code (sketch, names are the build's)

Only the draw is shown. 7a's layer goes around each: `c.f.format?.<Date>(c, 'id') ?? new Date(…)`.

```ts
dateText(rndMs(c.r, 1577836800000, 253402214400000), 'ISO')                             // date, min '2020-01-01'
timeText(rndMs(c.r, Math.max(0, clock0(c.r.now())), 86340000), 'HH:mm')                 // time, min 'now-PT1H'
new Date(rndMs(c.r, 1577836800000, c.r.now()))                                          // Date, min
dateText(rndMs(c.r, …), 'ISO') + 'T' + timeText(rndMs(c.r, …), 'ISO')                   // dateTime, no bound: two draws

draw0(c)                                                                                // PlainDate, gt
// hoisted in the entry:
const draw0 = (c: MockCall): Temporal.PlainDate => {
  needTemporal(globalThis.Temporal);
  const lo = Temporal.PlainDate.from('2020-01-01').toZonedDateTime('UTC').epochNanoseconds + 86400000000000n;
  return Temporal.Instant.fromEpochNanoseconds(rndBig(c.r, 86400000000000n, lo, undefined)).toZonedDateTimeISO('UTC').toPlainDate();
};
```

### Pieces

- **The three string formats, `nativeDate` and the six Temporal formats** each implement 7a's capability, in the same Go
  package as their validators. No bound on a `Date` or a Temporal: the answer is "the kind draws", and part 6's plain
  arm draws, still behind the registered function. Part 6's `CodeNS` for a formatted class goes away for these names. A
  string format always answers a draw.
- **The Temporal facts** (step, to the key, back from the key) go in the table that already describes each Temporal type
  for the validator, beside its `now` expression. A new type is then one row. `PlainYearMonth` needs a local for the bound
  and one for the key, since both are read twice. Its `now` keeps the walker's form (today's `PlainDate`).
- **The seam for user functions** is 7a's, unchanged. It covers a formatted `Date` and Temporal too (the class kind).
- **Temporal's `now`**: an instant from `c.r.now()`, seen as the bound's type in the same time zone the fixed walker uses.
  Read that fix first: generated code prints the same steps, or calls the same helper if the fix made one.
- **Empty and collapsed ranges** keep today's answer: the lower edge, no draw, no throw. An empty range then gives an
  invalid mock (Limits).
- **Hooks** (part 8): a bounded `Date` never asks `bounds`. The value check comes from the constraints step.
- **No new kind walk.** The capability is found by format name, and the Temporal facts by table row.

### Stages (each leaves the tree working)

1. The clock's optional argument, the cache format bump, the codegen of pure function ids.
2. The helpers and their tests.
3. String `date`, `time`, `dateTime`.
4. Bounded `Date`.
5. Bounded Temporal.
6. The two passes, each its own commit.

## Tests

- **Go, bounds.** For each layout and each of `min`, `max`, `gt`, `lt`, absolute and relative: the number or the clock call in
  the mock entry is the one in the validator's entry, plus the step. The clock is hoisted once for equal specs.
- **Go, coverage.** The date, time, `nativeDate` and Temporal names leave 7a's list of formats without the capability. A
  bounded `Date` hoists no plain `Date` draw. The test fails for a
  Temporal type that can take bounds and has no mock facts.
- **Go, typed output**, plain TS and scriptc profiles: no `any` / `unknown`, no cast, for each format, bounded and not.
- **Go, cache**: a validator and a mock with a `now` bound render the same cold and from the cache.
- **JS, the clock**: `relativeNowKey` called with an instant equals the call with no argument under fake timers
  set to that instant. Specs: `now`, each unit, both signs, `P1Y1M` from February 29, `P1M` from January 31; every
  layout, alone and in a dateTime.
- **JS, one copy of each draw.** Before stage 2, record what the walker's date, time, dateTime, `Date` and Temporal mocks give
  for a few seeds and a spread of bounds. After it, the same calls give the same values.
- **JS, helpers**: a collapsed range draws nothing (the next draw is the same), date text at 1901-01-01 and 9999-12-31,
  dateTime text before 1970 (a negative key).
- **JS, parity suite** (part 1's), every case through `checkSameValues`, both call shapes:
  - each date layout and time layout with no bound, with each bound alone and with two; `gt` and `lt` one step apart;
    `min` equal to `max`; an empty range;
  - dateTime with no bound (two draws: an object with a member after it proves the count), bounds with a space separator, a
    coarse time layout, an open end;
  - `Date`: no bound with `minDate` / `maxDate`, a `max` after `now`, a `min` after `now`, relative bounds;
  - every bounded Temporal type with one bound and with two, absolute and relative, a time zone in a `ZonedDateTime` bound;
  - a bounded date inside an object, an array, a Map key and a union, so the containers become generated;
  - what the date fix PR changed: each of its cases, plus a relative `max` before 1901 (`now-P200Y`) and `gt: 'now'` on
    `YYYY-MM`;
- **JS, one test each**: a bad Temporal bound throws at the call, not when the factory is made; the missing Temporal message
  is unchanged; a function registered for the class kind still wins for a bounded `Date`, an unbounded `TF.Date` and a bounded Temporal
  (with a bound that does not parse, too), and its `undefined` falls back.
- **Existing, unchanged**: `formatRelativeBounds`, `nativeDateFormat`, `nativeDateFormatRelative`, `temporalFormat`,
  `mockSeed`, the format validation suites' mock passes, the splitChar test.
- **Strict typed output** (`compile-cli-ts`): a mock site for each format, bounded and not.
- **scriptc suites**: no pin raised. `nativeDateFormat` is at 0 and must stay there with generated mocks. New Temporal cases
  sit in their own file, marked `noCompile` with the usual SC2020 reason.

## Docs

Docs: none, because the options, the formats and the values stay the same.

## Fuzzing

The oracle is the walker, through `checkSameValues` on random types in the `types` and `nondata` lanes (part 1). Those lanes
already draw `StringDate`, `StringTime` and `StringDateTime` with no bounds, so more random types get an entry with no
change to the fixture: move the three shapes in the smoke test, with a bounded `Date` beside them, and raise the
`nondata` floor to what the lane then measures. No random bounds: the invalid mocks left in the Limits would fail the
lanes' own validity check.

## Out of scope

- Other string formats, formatted URL, the seam for user functions, the transform: part 7a. Generators: 7b.
- `contains` over dates, with the loose matcher's wrong answers (`'2020-99-99'` accepted as a date): 7e.
- Hook values and bounds: part 8. `invalid: true`: part 9. Deleting the walker's date and Temporal mocks: part 10.
- The walker's own date and Temporal parsers: they stay for the walker until part 10 deletes them with it.
- Findings: nobody, until the owner decides.

## Limits

Kept as today:

- An empty range gives its lower edge, an invalid mock: `StringDate<{gt: '2020-01-01'; lt: '2020-01-02'}>` always gives
  `2020-01-02`.
- Without a bound, dates before 1901 are never drawn.
- A bounded dateTime with a gap in its layout (a date with no day or no year, a time with no hour) can mock an invalid value
  (finding A).
- A `time` bound that passes midnight: `HH:mm` with `gt: '23:59'` gives `24:00`, and `min: 'now+PT2H'` gives `24:13` under a
  seed.
- A seeded mock with a `now` bound uses 2023-11-14 as now, so today's validator may refuse it.
- Open Temporal bounds stay within 18250 steps, about 18 microseconds for an `Instant`.
- A Temporal type does not build with scriptc 0.5.1, mocked or not.

## Done when

- Every string date, time and dateTime format, every bounded `Date` and every bounded Temporal type, but for the rows in
  part 10, runs a generated,
  typed `mk` function, alone and nested.
- One Go function prints the bounds for the validator and for the mock, and one `relativeNowKey` resolves `now` for both.
- `checkSameValues` finds no difference, in values or draws, for fixed and random types. This part adds nothing to
  `ALLOWED_DIFFERENCES`. The smoke test and the raised floor pass.
- The draws and the layout texts exist once, called by the walker and by generated code.
- The entries hold no `any` / `unknown` and type-check under the strictest tsconfig. No scriptc pin was raised.
- Every existing mocking, validation and fuzz test passes unchanged. The cache format is bumped, with its history line.
- No page or example was touched, so no simplify-docs pass; if one was, it ran, in its own commit. The
  simplify-comments pass ran on every touched source file, committed on its own.

## Owner questions

None left.

## Findings for the owner (rule 2, not built)

- **A: a bounded dateTime with a gap in its layout.** One number is drawn, then the part the layout does not show is lost.
  `{date: {format: 'YYYY-MM'}; time: {format: 'ISO'}; gt: '2020-01-01T10:20:30Z'; lt: '2020-06-10T20:20:30Z'}` mocks a
  `2020-01T07:41…` below its bound, 16 of 200, and more with a `now` bound. A fix draws the two halves apart: a new design.
- **B: a `Date` with a `min` at or after now always gives the same value.** `TF.DateFuture` always mocks the current
  instant, and `TF.Date<{min: 'now+P1D'}>` is refused 2 of 200 times, when the clock moves between the mock and the check.
- **C: a bound inside the `date` or `time` part of a dateTime** (`date: {format: 'ISO'; min: '2020-01-01'}`) is ignored by
  the validator and the mock, with no diagnostic.
