package reflection

import "sort"

// temporal.go is the single source of truth for the builtin Temporal types: every scanner / id / emitter site
// consults this table instead of hard-coding type-name switches, so adding one is a one-line edit here.
// Detection is namespace-qualified (see typeid.TemporalInfoForType), so a user type named `PlainDate` never
// collides with the builtin.

// TemporalNamespace is the namespace symbol name a builtin Temporal type's declaration sits under.
const TemporalNamespace = "Temporal"

// TemporalInfo describes one builtin Temporal type.
type TemporalInfo struct {
	// Name is the bare type name (the symbol name), e.g. "PlainDate".
	Name string
	// SubKind is the reflection sub-kind stamped on the RunType.
	SubKind ReflectionSubKind
	// Builtin is the ClassRef.Builtin value, the qualified constructor path the cache footer wires as
	// `globalThis.<Builtin>`, e.g. "Temporal.PlainDate".
	Builtin string
	// HasCompare reports whether the type ships a static `compare(a, b)` (all but PlainMonthDay), which is
	// what makes min/max bound support possible at all.
	HasCompare bool
	// IsDuration flags Temporal.Duration, a length rather than a point in time: no ordering against "now".
	IsDuration bool

	// ── FormatTemporalX<{min,max}> family metadata ──

	// Orderable reports whether min/max bound constraints are supported: a static `compare` and not Duration.
	Orderable bool
	// FormatName is the FormatAnnotation.Name the FormatTemporalX<P> brand carries and the emitter registers
	// under, e.g. "temporalPlainDate". Empty for non-orderable types.
	FormatName string
	// NowExpr is what a relative `now±P` bound shifts. Empty when non-orderable.
	NowExpr string
	// NowCast makes the shifted value this type. Only PlainYearMonth has one: it cannot add weeks or days itself.
	NowCast string
	// RelComponentKind restricts which ISO-8601 duration components a relative bound may use, mirroring the
	// string date/time rule: "date" → Y/M/W/D, "time" → T-section H/M/S, "dateTime" → both. An out-of-kind
	// component throws in `.add()` at runtime (an Instant cannot add calendar units), so it is refused at
	// build time. Empty for non-orderable types.
	RelComponentKind string

	// Mock is how a mock with limits works on this type. Zero when non-orderable.
	Mock TemporalMock
}

// TemporalMock turns values into the number a mock draws, and back. Its code reads the namespace from a local, `temporal`.
type TemporalMock struct {
	// NowPart takes this type, or what a duration can shift, from a zoned now.
	NowPart string
	// Step is the distance between two neighbouring numbers, a bigint.
	Step string
	// ToKey stands before and after a value, FromKey before and after its number.
	ToKey, FromKey [2]string
}

const temporalDayStep = "86400000000000n"

const fromEpoch = "temporal.Instant.fromEpochNanoseconds("

// temporalTypes is the registry, keyed by bare type name, in the canonical order tests and docs use.
var temporalTypes = map[string]TemporalInfo{
	"Instant": {Name: "Instant", SubKind: SubKindTemporalInstant, Builtin: "Temporal.Instant", HasCompare: true,
		Orderable: true, FormatName: "temporalInstant", NowExpr: "Temporal.Now.instant()", RelComponentKind: "time",
		Mock: TemporalMock{NowPart: ".toInstant()", Step: "1n", ToKey: [2]string{"", ".epochNanoseconds"}, FromKey: [2]string{fromEpoch, ")"}}},
	"ZonedDateTime": {Name: "ZonedDateTime", SubKind: SubKindTemporalZonedDateTime, Builtin: "Temporal.ZonedDateTime", HasCompare: true,
		Orderable: true, FormatName: "temporalZonedDateTime", NowExpr: "Temporal.Now.zonedDateTimeISO()", RelComponentKind: "dateTime",
		Mock: TemporalMock{NowPart: "", Step: "1n", ToKey: [2]string{"", ".epochNanoseconds"}, FromKey: [2]string{fromEpoch, ").toZonedDateTimeISO('UTC')"}}},
	"PlainDate": {Name: "PlainDate", SubKind: SubKindTemporalPlainDate, Builtin: "Temporal.PlainDate", HasCompare: true,
		Orderable: true, FormatName: "temporalPlainDate", NowExpr: "Temporal.Now.plainDateISO()", RelComponentKind: "date",
		Mock: TemporalMock{NowPart: ".toPlainDate()", Step: temporalDayStep, ToKey: [2]string{"", ".toZonedDateTime('UTC').epochNanoseconds"}, FromKey: [2]string{fromEpoch, ").toZonedDateTimeISO('UTC').toPlainDate()"}}},
	"PlainTime": {Name: "PlainTime", SubKind: SubKindTemporalPlainTime, Builtin: "Temporal.PlainTime", HasCompare: true,
		Orderable: true, FormatName: "temporalPlainTime", NowExpr: "Temporal.Now.plainTimeISO()", RelComponentKind: "time",
		Mock: TemporalMock{NowPart: ".toPlainTime()", Step: "1n", ToKey: [2]string{"temporal.PlainDate.from('1970-01-01').toPlainDateTime(", ").toZonedDateTime('UTC').epochNanoseconds"}, FromKey: [2]string{fromEpoch, ").toZonedDateTimeISO('UTC').toPlainTime()"}}},
	"PlainDateTime": {Name: "PlainDateTime", SubKind: SubKindTemporalPlainDateTime, Builtin: "Temporal.PlainDateTime", HasCompare: true,
		Orderable: true, FormatName: "temporalPlainDateTime", NowExpr: "Temporal.Now.plainDateTimeISO()", RelComponentKind: "dateTime",
		Mock: TemporalMock{NowPart: ".toPlainDateTime()", Step: "1n", ToKey: [2]string{"", ".toZonedDateTime('UTC').epochNanoseconds"}, FromKey: [2]string{fromEpoch, ").toZonedDateTimeISO('UTC').toPlainDateTime()"}}},
	"PlainYearMonth": {Name: "PlainYearMonth", SubKind: SubKindTemporalPlainYearMonth, Builtin: "Temporal.PlainYearMonth", HasCompare: true,
		Orderable: true, FormatName: "temporalPlainYearMonth", NowExpr: "Temporal.Now.plainDateISO()", NowCast: ".toPlainYearMonth()", RelComponentKind: "date",
		Mock: TemporalMock{NowPart: ".toPlainDate()", Step: "1n", ToKey: [2]string{"BigInt(temporal.PlainYearMonth.from('0000-01').until(", ",{largestUnit:'months'}).months)"}, FromKey: [2]string{"temporal.PlainYearMonth.from('0000-01').add({months:Number(", ")})"}}},
	"PlainMonthDay": {Name: "PlainMonthDay", SubKind: SubKindTemporalPlainMonthDay, Builtin: "Temporal.PlainMonthDay", HasCompare: false},
	"Duration":      {Name: "Duration", SubKind: SubKindTemporalDuration, Builtin: "Temporal.Duration", HasCompare: true, IsDuration: true},
}

// temporalBySubKind is the reverse lookup (SubKind → info), built once.
var temporalBySubKind = func() map[ReflectionSubKind]TemporalInfo {
	out := make(map[ReflectionSubKind]TemporalInfo, len(temporalTypes))
	for _, info := range temporalTypes {
		out[info.SubKind] = info
	}
	return out
}()

// TemporalInfoByName returns the registry entry for a bare Temporal type name, the caller having already
// confirmed the namespace, or ok=false.
func TemporalInfoByName(name string) (TemporalInfo, bool) {
	info, ok := temporalTypes[name]
	return info, ok
}

// TemporalInfoByFormatName returns the registry entry whose FormatName matches, for callers holding a format
// annotation rather than a SubKind. ok=false for a non-temporal name and for PlainMonthDay / Duration, which
// carry no FormatName.
func TemporalInfoByFormatName(formatName string) (TemporalInfo, bool) {
	if formatName == "" {
		return TemporalInfo{}, false
	}
	for _, info := range temporalTypes {
		if info.FormatName == formatName {
			return info, true
		}
	}
	return TemporalInfo{}, false
}

// TemporalInfoBySubKind returns the registry entry for a SubKind, or ok=false when it isn't a Temporal type.
func TemporalInfoBySubKind(subKind ReflectionSubKind) (TemporalInfo, bool) {
	info, ok := temporalBySubKind[subKind]
	return info, ok
}

// WireFormat is this type's registered 2020-12 `format`, and WirePattern its regex; exactly one is set.
//
// Only three types land on a registered format, and the pattern for the other five is not a shortcut:
// ZonedDateTime.toJSON() produces RFC 9557 (`2020-01-01T00:00:00+01:00[Europe/Madrid]`), which a `date-time`
// checker REJECTS, and PlainTime / PlainDateTime / PlainYearMonth / PlainMonthDay carry no offset where the
// registered formats require one. Claiming a format for those would make a validator reject valid data.
//
// Both live in the registry rather than in the converter so validate, serialize and convert can never disagree
// about what a temporal value looks like on the wire.
func (info TemporalInfo) WireFormat() string {
	switch info.Name {
	case "Instant":
		return "date-time"
	case "PlainDate":
		return "date"
	case "Duration":
		return "duration"
	}
	return ""
}

// WirePattern is the anchored regex matching this type's `toJSON()` output. Empty when WireFormat covers it.
func (info TemporalInfo) WirePattern() string {
	switch info.Name {
	case "ZonedDateTime":
		// RFC 9557: an RFC 3339 timestamp with a bracketed time-zone suffix.
		return `^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})\[[^\]]+\]$`
	case "PlainTime":
		return `^\d{2}:\d{2}:\d{2}(?:\.\d+)?$`
	case "PlainDateTime":
		return `^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?$`
	case "PlainYearMonth":
		return `^\d{4}-\d{2}$`
	case "PlainMonthDay":
		// toJSON() emits the RFC 3339 "--MM-DD" month-day form.
		return `^--\d{2}-\d{2}$`
	}
	return ""
}

// DialectName is the name the json-schema dialect spells this temporal type with: the QUALIFIED JavaScript
// global (`Temporal.Instant`), the same way the Date / Map / Set / RegExp rows spell theirs. It is what
// `Builtin` already holds, so it is a rename rather than a second table. (An earlier pass used the reflected
// format name to keep the characters `Temporal.` out of the published `.d.ts`; the D1 guard now strips string
// literals before it scans, since a quoted name cannot force a lib, only a type reference can.)
func (info TemporalInfo) DialectName() string {
	return info.Builtin
}

// IsTemporalSubKind reports whether subKind is one of the Temporal types.
func IsTemporalSubKind(subKind ReflectionSubKind) bool {
	_, ok := temporalBySubKind[subKind]
	return ok
}

// OrderableTemporalInfos returns every Temporal type that supports min/max bounds, sorted by SubKind.
func OrderableTemporalInfos() []TemporalInfo {
	out := make([]TemporalInfo, 0, len(temporalTypes))
	for _, info := range temporalTypes {
		if info.Orderable {
			out = append(out, info)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SubKind < out[j].SubKind })
	return out
}
