// Package diagnostics is the one catalog of every diagnostic the Go binary emits, so codes, levels and messages
// are auditable in one place. Level, severity and family go on the wire as uint8, mirrored TS-side as literal
// unions; the codes_*.go files Register through init().
package diagnostics

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Level is the one field a code author writes, picked by two questions asked in order:
//
//  1. If we let this through, does the build still produce the code for this? No → LevelError.
//  2. Is the fix a change to the code the user wrote at the reported site?
//     Yes → LevelDevError: a usage rule, a type mion cannot handle, or a flag refuses it.
//     No, but the output is broken by setup, config, a dependency, a version or a mion bug → LevelRuntimeError.
//     Nothing to fix → LevelWarning (behaviour to look at) or LevelInfo (documented behaviour or advice).
//
// Turning down a DevError or RuntimeError (downgradeErrors, @mion-downgrade-error, lint severity) is at the
// user's own risk: the emitted code may throw, break, or behave unexpectedly.
//
// Question 1 is per-SITE, not per-build: only config-tsconfig-not-loaded stops a whole run, every other fatal code
// leaves one thing unbuilt while the build proceeds, which is what makes standing it down
// meaningless. Severity is DERIVED from it (severityOf): the level is the verdict, severity the
// word the printed line needs. Numeric to keep the wire compact.
type Level uint8

const (
	// LevelError: the build produced NO code for the thing this is about: a config that will not
	// load (config-tsconfig-not-loaded, the one whole-run stop), a marker whose id could not be computed (marker-in-generic-function,
	// marker-unresolved-type-parameter, marker-type-id-collision), a refused output path (config-output-outside-out-dir).
	// NEVER downgradeable and NEVER silenceable: not halting would only ship a call that throws.
	LevelError Level = 1
	// LevelRuntimeError: what the user wrote is fine, but the output is broken by something else: a type that
	// silently became `any` (marker-any-from-unresolved-import, marker-temporal-lib-missing, config-lib-missing-base),
	// a client and server on different versions, a pure fn never registered, a mion bug (internal-*). A type the
	// author DID write as `any` is not this (validate-any-accepts-all is LevelInfo).
	// Downgradeable and silenceable: emitting and exiting non-zero is legitimate for a consumer.
	LevelRuntimeError Level = 2
	// LevelWarning: expected behaviour the user should know about and look at: a non-serializable property a JSON
	// function skips, a clone sharing a value with the original, a no-op option, a suppression naming a wrong code.
	LevelWarning Level = 3
	// LevelInfo: documented behaviour (a method left out of a validator, a validator on a written `any`) or advice.
	// Hidden unless `levels: 'all'`; it never stops anything.
	LevelInfo Level = 4
	// LevelDevError: mion refuses what the user wrote (a pure fn reading an outer variable, conflicting format params,
	// a route without declared types) but still emits code so they keep working; the refused part throws or falls
	// back to defaults. Handled exactly like LevelRuntimeError, only the name differs. Appended, so 5.
	LevelDevError Level = 5
)

// KeepsOutput reports whether level is an error that still emits code, so a downgrade or directive may stand it down.
func (level Level) KeepsOutput() bool {
	return level == LevelRuntimeError || level == LevelDevError
}

// Severity is DERIVED from Level, never authored per code; the three error levels read "error", so code that must
// tell them apart reads Level. It controls nothing, the consumer decides. Numeric to keep the wire compact.
type Severity uint8

const (
	SeverityError   Severity = 1
	SeverityWarning Severity = 2
	SeverityInfo    Severity = 3
)

// severityOf projects Level onto Severity; the error levels collapse to one word the problem
// matcher knows, and telling them apart is a Level question.
func severityOf(level Level) Severity {
	switch level {
	case LevelWarning:
		return SeverityWarning
	case LevelInfo:
		return SeverityInfo
	}
	return SeverityError
}

// LevelLabel returns a Level's stable spelling, the form the generated front-end catalog and the
// website carry. NOT a tsc word: our own level name, so it keeps the error levels apart.
func LevelLabel(level Level) string {
	switch level {
	case LevelError:
		return "error"
	case LevelRuntimeError:
		return "runtimeError"
	case LevelDevError:
		return "devError"
	case LevelWarning:
		return "warning"
	case LevelInfo:
		return "info"
	}
	return "error"
}

// SeverityLabel returns the lowercase word `tsc --pretty=false` prints.
func SeverityLabel(severity Severity) string {
	switch severity {
	case SeverityError:
		return "error"
	case SeverityWarning:
		return "warning"
	case SeverityInfo:
		return "info"
	}
	return "info"
}

// Family classifies a Diagnostic by which subsystem produced it, for TS-side routing; no consumer
// routes per family today. Same uint8-on-the-wire scheme as Severity.
type Family uint8

const (
	FamilyPureFn  Family = 1
	FamilyMarker  Family = 2
	FamilyRunType Family = 3
	// FamilyMionRoute covers the mion route rules, run in the compiler so the checker sees a handler
	// however it is written. Emitted only on opt-in (Request.CheckRouterRules), so a build never
	// fails on a lint-only finding.
	FamilyMionRoute Family = 5
	// FamilyDrizzle covers slim schema isolation and public types.
	FamilyDrizzle Family = 6
)

// Scope says where in a marker's type a code's trigger can sit, and is what the depth gate in
// pkg/compiler/resolver/diag_examples_test.go reads. REQUIRED on every registered code
// (Register panics on the zero value), because a whole-type rule keeps getting implemented for the
// root node only; a ScopeGraph code with an Example must also carry a NestedExample firing one
// object deeper. Not on the wire.
type Scope uint8

const (
	// ScopeRoot fires for the marker's root type by design: the same trigger inside a property is a
	// different code.
	ScopeRoot Scope = 1
	// ScopeGraph fires wherever its trigger sits: a member one object deeper, an array element, a
	// Map value, a union arm. Found by a walk, never by a look at the root alone.
	ScopeGraph Scope = 2
	// ScopeNotSource is not raised from a marker's type at all (the call shape, an option, a pure-fn
	// body, the config, a mirror file), so there is no "deeper" for it.
	ScopeNotSource Scope = 3
)

// Site is a 1-based source location. Runtype-family diagnostics point at the marker call site, not
// the type declaration, and leave EndLine/EndCol zero.
type Site struct {
	FilePath  string `json:"filePath"`
	StartLine int    `json:"startLine"`
	StartCol  int    `json:"startCol"`
	EndLine   int    `json:"endLine,omitempty"`
	EndCol    int    `json:"endCol,omitempty"`
}

// Related is a second location on a Diagnostic (the "first registered here" pointer on a body-hash
// collision); it carries its own message because the relationship is asymmetric from the primary.
type Related struct {
	Site
	Message string `json:"message"`
}

// Diagnostic is the single wire shape for everything the Go binary emits; Code is the stable id (json-prepare-never-root, marker-calls-function-for-type, …).
// Messages are NOT on the wire: templates live in packages/devtools/src/core/diagnosticCatalog.ts and Args carries
// 0-2 values; runtime alwaysThrow text is the exception, rendered whole by Go. Level rides beside Severity because
// downgrade and suppression key on it, and a halt decision must not trust the generated front-end catalog, which a
// locally built binary can run ahead of. Severity stays for the label and the lint tier.
type Diagnostic struct {
	Code     string    `json:"code"`
	Family   Family    `json:"family"`
	Severity Severity  `json:"severity"`
	Level    Level     `json:"level"`
	Args     []string  `json:"args,omitempty"`
	Site     Site      `json:"site"`
	Related  []Related `json:"related,omitempty"`
	// Downgraded is set when a source-level `@mion-downgrade-error` comment claimed this finding.
	// Level and Severity stay whatever the catalog says, so a consumer deciding whether to halt reads
	// this flag alongside its own `downgradeErrors` setting.
	Downgraded bool `json:"downgraded,omitempty"`
	// RefusedFormat is why the build refuses the format of the same call, so siteFormatDiagnostics does not repeat the mistake.
	RefusedFormat string `json:"-"`
}

// Definition is one code's catalog entry, text included (see Register).
// A `{name}` in Headline is a slot; Slots lists them in first-appearance order, the order of Diagnostic.Args.
// pkg/compiler/resolver/diag_examples_test.go asserts every non-empty Example really fires this code.
type Definition struct {
	Code   string
	Family Family
	// Level is the code's level and the field a code author
	// WRITES (see Level). Required: Register panics on the zero value.
	Level Level
	// Severity is DERIVED from Level by Register; never write it in a codes_*.go
	// literal. It is the label form the tsc-shaped line needs.
	Severity Severity
	// Completeness marks unfinished, not wrong, content; a gate promoting it to a failure keys on this bit, never Level.
	Completeness bool
	// Transient marks a verdict that depends on the build host rather than the type: today only the
	// pattern-evaluation timeout (format-pattern-timeout). The disk cache never persists an entry that emitted one,
	// so the next build re-derives it instead of replaying a load spike as a permanent error. The
	// finding still fails the build it was raised in.
	Transient bool
	// Scope is where the trigger can sit in the marker's type (see Scope).
	// Required: Register panics without it.
	Scope Scope
	// Raised narrows which passes can raise the code; the zero value is every pass. A directive naming a code
	// the pass cannot raise is never judged unused there (see PassScope).
	Raised   Raised
	Title    string
	Template string
	Headline string
	Slots    []string
	Summary  string
	Fix      string
	Example  string
	// NestedExample is the Example with its trigger moved one object deeper
	// (the same member inside a nested object literal, array, Map or union).
	// Required for a ScopeGraph code that carries an Example; the depth gate
	// feeds it through the scan and asserts the code still fires.
	NestedExample string
	// Owner is "" for mion's own codes, else the name of the extension that registers it; the generated
	// catalog lists only mion's, an extension advertises its own through the capabilities op.
	Owner string
	// Replace lets Register swap an existing code; never stored.
	Replace bool
}

// CatalogEntry is one code as the generated front-end catalog and the capabilities op carry it: Family and
// Level as labels, so the JS side never mirrors the numeric enum values. Severity stays off: it derives from
// Level, and only the live wire diagnostic needs it.
type CatalogEntry struct {
	Code         string   `json:"code"`
	Family       string   `json:"family"`
	Level        string   `json:"level"`
	Completeness bool     `json:"completeness,omitempty"`
	Internal     bool     `json:"internal,omitempty"`
	Headline     string   `json:"headline"`
	Slots        []string `json:"slots,omitempty"`
	Summary      string   `json:"summary"`
	Fix          string   `json:"fix,omitempty"`
	Example      string   `json:"example,omitempty"`
}

// Catalog lists the codes keep accepts as CatalogEntry rows, sorted by code.
func Catalog(keep func(Definition) bool) []CatalogEntry {
	entries := []CatalogEntry{}
	for _, definition := range Definitions {
		if !keep(definition) {
			continue
		}
		entries = append(entries, CatalogEntry{
			Code:         definition.Code,
			Family:       FamilyLabel(definition.Family),
			Level:        LevelLabel(definition.Level),
			Completeness: definition.Completeness,
			Internal:     strings.HasPrefix(definition.Headline, "Internal error:"),
			Headline:     definition.Headline,
			Slots:        definition.Slots,
			Summary:      definition.Summary,
			Fix:          definition.Fix,
			Example:      definition.Example,
		})
	}
	slices.SortFunc(entries, func(left, right CatalogEntry) int { return strings.Compare(left.Code, right.Code) })
	return entries
}

// Raised is a bit set of the conditions a code needs before a pass can raise it.
type Raised uint8

const (
	// RaisedWholeProgram: only a whole-program pass (generate, dump) sees it, never a per-file scan.
	RaisedWholeProgram Raised = 1 << iota
	// RaisedBundledRoutes: a per-file scan raises it only with the bundled-routes lane on (the linter runs with it off).
	RaisedBundledRoutes
	// RaisedTypedEmit: only a session writing typed modules (emitMode ts) raises it.
	RaisedTypedEmit
)

// Definitions holds every registered code, keyed by Code; the codes_*.go files fill it from init()
// and it is read-only afterwards.
var Definitions = map[string]Definition{}

// areas are the code-name prefixes, each a section of the All Diagnostics page; RegisterArea adds one.
var areas = []string{"drizzle", "config", "marker", "comment", "validate", "validation-errors", "mock", "json-prepare", "json-restore", "json-schema", "data", "unknown-keys", "format", "purefn", "override", "rpc-handler", "rpc-batch", "rpc-client", "scriptc", "internal"}

// slugRE is a kebab-case name that starts with an area prefix; built from areas, rebuilt by RegisterArea.
var slugRE = buildSlugRE()

func buildSlugRE() *regexp.Regexp {
	quoted := make([]string, len(areas))
	for i, area := range areas {
		quoted[i] = regexp.QuoteMeta(area)
	}
	return regexp.MustCompile(`^(?:` + strings.Join(quoted, "|") + `)(?:-[a-z0-9]+)+$`)
}

// RegisterArea adds a code-name prefix; replace on an unlisted prefix panics, so a stale override is caught.
func RegisterArea(prefix string, replace bool) {
	known := slices.Contains(areas, prefix)
	switch {
	case known && !replace:
		panic("diag: duplicate registration of area " + prefix)
	case !known && replace:
		panic("diag: area " + prefix + " is not registered, so there is nothing to replace")
	case !known:
		areas = append(areas, prefix)
		slugRE = buildSlugRE()
	}
}

// familyLabels names each Family on the generated catalog and the website; RegisterFamily adds one.
var familyLabels = map[Family]string{
	FamilyPureFn:    "purefn",
	FamilyMarker:    "marker",
	FamilyRunType:   "runtype",
	FamilyMionRoute: "mionroute",
	FamilyDrizzle:   "drizzle",
}

// familyOrder is the registration order of familyLabels, which allFamilies follows.
var familyOrder = []Family{FamilyPureFn, FamilyMarker, FamilyRunType, FamilyMionRoute, FamilyDrizzle}

// RegisterFamily adds a Family with its stable lowercase label, under RegisterArea's duplicate / replace rules.
func RegisterFamily(family Family, label string, replace bool) {
	_, known := familyLabels[family]
	switch {
	case known && !replace:
		panic(fmt.Sprintf("diag: duplicate registration of family %d", family))
	case !known && replace:
		panic(fmt.Sprintf("diag: family %d is not registered, so there is nothing to replace", family))
	case !known:
		familyOrder = append(familyOrder, family)
	}
	familyLabels[family] = label
}

// FamilyLabel returns a Family's stable lowercase label, "unknown" for an unregistered one.
func FamilyLabel(family Family) string {
	if label, ok := familyLabels[family]; ok {
		return label
	}
	return "unknown"
}

// allFamilies lists every registered Family in registration order.
func allFamilies() []Family {
	return slices.Clone(familyOrder)
}

// Register adds one code. A row carries its own text: Headline (user vocabulary and the user-visible consequence,
// no compiler internals; `pnpm miondevx core codegen diag` exports it for the bundler and lint plugins) and the
// website text, Summary mandatory (what triggers it, what it means, the fix; plain language, no internals, no
// dashes chaining clauses; backticks render as code, wider examples go in Fix). pkg/compiler/resolver/
// diag_examples_test.go asserts each Example fires its code, so write it as a complete file: `mion` import, type,
// marker call.
func Register(definition Definition) {
	if !slugRE.MatchString(definition.Code) {
		panic("diag: code " + definition.Code + " is not a kebab-case name with an area prefix (slugRE)")
	}
	_, exists := Definitions[definition.Code]
	if exists && !definition.Replace {
		panic("diag: duplicate registration of code " + definition.Code)
	}
	if !exists && definition.Replace {
		panic("diag: code " + definition.Code + " is not registered, so there is nothing to replace")
	}
	if definition.Scope == 0 {
		panic("diag: code " + definition.Code + " declares no Scope (ScopeRoot / ScopeGraph / ScopeNotSource)")
	}
	if definition.Level == 0 {
		panic("diag: code " + definition.Code + " declares no Level (LevelError / LevelRuntimeError / LevelDevError / LevelWarning / LevelInfo)")
	}
	if definition.Severity != 0 {
		panic("diag: code " + definition.Code + " writes Severity; it is derived from Level")
	}
	if definition.Headline == "" {
		panic("diag: code " + definition.Code + " has no Headline")
	}
	if definition.Summary == "" {
		panic("diag: code " + definition.Code + " has no Summary")
	}
	definition.Severity = severityOf(definition.Level)
	definition.Slots = headlineSlots(definition.Headline)
	definition.Replace = false
	Definitions[definition.Code] = definition
}

// LevelOf returns a code's Level. An unregistered code fails closed as LevelError: nothing may
// downgrade or silence a finding the catalog cannot vouch for.
func LevelOf(code string) Level {
	definition, registered := Definitions[code]
	if !registered {
		return LevelError
	}
	return definition.Level
}

// ScopeOf returns a code's Scope. An unregistered code reads as the widest answer, ScopeGraph:
// narrowing one the catalog cannot vouch for would drop the finding silently.
func ScopeOf(code string) Scope {
	definition, registered := Definitions[code]
	if !registered {
		return ScopeGraph
	}
	return definition.Scope
}

// IsCompleteness reports Definition.Completeness for code; an unregistered code answers false.
func IsCompleteness(code string) bool {
	return Definitions[code].Completeness
}

// IsTransient reports whether a code's verdict depends on the build host rather than on the type
// (see Definition.Transient). The disk cache refuses to persist an entry that emitted one.
func IsTransient(code string) bool {
	return Definitions[code].Transient
}

// New builds a Diagnostic from the catalog entry, and panics on an unknown code: every code MUST be
// registered before use. `args` are the positional values `{0}`, `{1}`, … resolve to.
func New(code string, site Site, args ...string) Diagnostic {
	definition, ok := Definitions[code]
	if !ok {
		panic("diag: unknown code " + code)
	}
	out := Diagnostic{
		Code:     code,
		Family:   definition.Family,
		Severity: definition.Severity,
		Level:    definition.Level,
		Site:     site,
	}
	if len(args) > 0 {
		out.Args = args
	}
	return out
}

// NewWithRelated is New with Related sites attached; args turns into a slice because Go allows only
// one variadic parameter.
func NewWithRelated(code string, site Site, args []string, related ...Related) Diagnostic {
	definition, ok := Definitions[code]
	if !ok {
		panic("diag: unknown code " + code)
	}
	out := Diagnostic{
		Code:     code,
		Family:   definition.Family,
		Severity: definition.Severity,
		Level:    definition.Level,
		Site:     site,
	}
	if len(args) > 0 {
		out.Args = args
	}
	if len(related) > 0 {
		out.Related = related
	}
	return out
}

var headlineSlotRE = regexp.MustCompile(`\{([A-Za-z]\w*)\}`)

// headlineSlots lists a headline's slot names in first-appearance order, each once.
func headlineSlots(headline string) []string {
	var slots []string
	for _, match := range headlineSlotRE.FindAllStringSubmatch(headline, -1) {
		if !slices.Contains(slots, match[1]) {
			slots = append(slots, match[1])
		}
	}
	return slots
}

// renderHeadline is the Go twin of renderHeadline in packages/devtools/src/core/diagnosticCatalog.ts.
func renderHeadline(code string, args []string) string {
	definition, ok := Definitions[code]
	if !ok {
		return "Unrecognised diagnostic code (" + code + ") — please file an issue."
	}
	return fillSlots(definition.Headline, definition.Slots, args)
}

// fillSlots puts each slot's arg in place; a slot with no arg renders empty.
func fillSlots(headline string, slots, args []string) string {
	return headlineSlotRE.ReplaceAllStringFunc(headline, func(placeholder string) string {
		if index := slices.Index(slots, placeholder[1:len(placeholder)-1]); index >= 0 && index < len(args) {
			return args[index]
		}
		return ""
	})
}

// Format renders the line `mion compile` prints, the same shape as formatTscDiagnostic in the bundler plugin.
func Format(diagnostic Diagnostic, downgraded bool) string {
	severity, suffix := diagnostic.Severity, ""
	if downgraded {
		severity, suffix = SeverityWarning, " "+DowngradedNote
	}
	var builder strings.Builder
	fmt.Fprintf(&builder, "%s(%d,%d): %s %s: %s%s",
		diagnostic.Site.FilePath,
		diagnostic.Site.StartLine,
		diagnostic.Site.StartCol,
		SeverityLabel(severity),
		diagnostic.Code,
		renderHeadline(diagnostic.Code, diagnostic.Args),
		suffix,
	)
	for _, related := range diagnostic.Related {
		fmt.Fprintf(&builder, "\n  Related: %s(%d,%d): %s", related.FilePath, related.StartLine, related.StartCol, related.Message)
	}
	return builder.String()
}

// FormatDebug renders a Diagnostic for Go-side debug logs and test assertions.
// NOT the user-facing message: packages/devtools/src/core/diagnosticCatalog.ts owns user wording.
//
//	<absPath>(<line>,<col>): <severity> <code>(<arg0>, <arg1>, …)
//	  Related: <absPath>(<line>,<col>): <message>
func FormatDebug(diagnostic Diagnostic) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "%s(%d,%d): %s %s",
		diagnostic.Site.FilePath,
		diagnostic.Site.StartLine,
		diagnostic.Site.StartCol,
		SeverityLabel(diagnostic.Severity),
		diagnostic.Code,
	)
	if len(diagnostic.Args) > 0 {
		fmt.Fprintf(&builder, "(%s)", strings.Join(diagnostic.Args, ", "))
	}
	for _, related := range diagnostic.Related {
		fmt.Fprintf(&builder, "\n  Related: %s(%d,%d): %s",
			related.FilePath,
			related.StartLine,
			related.StartCol,
			related.Message,
		)
	}
	return builder.String()
}
