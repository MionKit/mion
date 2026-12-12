package resolver_test

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// End-to-end coverage for the `{checkUnknowns: true}` fused validators: the
// call site must route to the vst / vest FAMILIES (not a variant of val / verr),
// those families must render their own entries for NESTED NAMED types, and the
// emitted bodies must carry the key check placed after the property checks.
//
// The nested-named-type assertion is the load-bearing one. A compile-time
// variant keeps the plain family's InnerPrefix, so a named nested type would be
// dependency-called on the PLAIN entry and its extra keys would go unchecked —
// the exact regression this design avoids.

// familyPrefix derives an entry-key prefix from the operation registry rather
// than hardcoding a hash, so a future FnHashLen bump cannot turn a real
// regression into a confusing "no entry emitted" failure.
func familyPrefix(t *testing.T, opName string) string {
	t.Helper()
	op, ok := operations.ByName(opName)
	if !ok {
		t.Fatalf("%s operation missing from the registry", opName)
	}
	return operations.PlainHash(op.Name) + "_"
}

func countEntriesWithPrefix(modules map[string]string, prefix string) int {
	count := 0
	for _, mod := range modules {
		count += strings.Count(mod, prefix)
	}
	return count
}

func TestCheckUnknowns_RoutesToFusedFamily(t *testing.T) {
	modules := scanEntryModules(t, `import {createValidateFn} from '@mionjs/run-types';
interface User {a: string; b: number}
export const isUser = createValidateFn<User>(undefined, {checkUnknowns: true});
`)
	if _, ok := findEntryWith(modules, familyPrefix(t, "validateStrict")); !ok {
		t.Fatalf("no validateStrict entry emitted\nmodules: %v", keys(modules))
	}
}

func TestCheckUnknowns_PlainCallStillUsesPlainFamily(t *testing.T) {
	modules := scanEntryModules(t, `import {createValidateFn} from '@mionjs/run-types';
interface User {a: string; b: number}
export const isUser = createValidateFn<User>();
`)
	if _, ok := findEntryWith(modules, familyPrefix(t, "validate")); !ok {
		t.Fatalf("no plain validate entry emitted\nmodules: %v", keys(modules))
	}
	if _, ok := findEntryWith(modules, familyPrefix(t, "validateStrict")); ok {
		t.Fatalf("plain call site emitted a validateStrict entry — the flag leaked\nmodules: %v", keys(modules))
	}
}

// The design's whole point: a NAMED nested type is emitted as its own entry and
// dependency-called, so the fused family must render a fused entry for it too.
// Two vst entries (the root and the nested type) prove the recursion; a variant
// would produce one.
func TestCheckUnknowns_RendersFusedEntryForNestedNamedType(t *testing.T) {
	modules := scanEntryModules(t, `import {createValidateFn} from '@mionjs/run-types';
interface Address {street: string; city: string}
interface Person {name: string; address: Address}
export const isPerson = createValidateFn<Person>(undefined, {checkUnknowns: true});
`)
	prefix := familyPrefix(t, "validateStrict")
	if got := countEntriesWithPrefix(modules, prefix); got < 2 {
		t.Fatalf("expected fused entries for BOTH Person and the nested Address, found %d occurrences of %q\nmodules: %v",
			got, prefix, keys(modules))
	}
}

// The key check must sit AFTER the property checks in the object's && chain.
// That ordering is what makes the O(1) key-count compare sound at every depth
// (every declared prop is known present by the time it runs), so it is a
// correctness property, not formatting.
func TestCheckUnknowns_AllRequiredShapeUsesKeyCountCompare(t *testing.T) {
	modules := scanEntryModules(t, `import {createValidateFn} from '@mionjs/run-types';
interface User {a: string; b: number}
export const isUser = createValidateFn<User>(undefined, {checkUnknowns: true});
`)
	name, ok := findEntryWith(modules, familyPrefix(t, "validateStrict"))
	if !ok {
		t.Fatalf("no validateStrict entry emitted\nmodules: %v", keys(modules))
	}
	body := modules[name]
	if !strings.Contains(body, "=== 2") {
		t.Errorf("all-required 2-prop shape did not use the key-count compare:\n%s", body)
	}
	// The count compare comes last: the property checks it depends on precede it.
	countAt := strings.Index(body, "=== 2")
	propAt := strings.LastIndex(body, "typeof")
	if countAt >= 0 && propAt >= 0 && countAt < propAt {
		t.Errorf("key-count compare emitted BEFORE the property checks — the fast path is unsound there:\n%s", body)
	}
}

// Optional props make the count meaningless (a missing optional and an extra key
// both shift it), so those shapes must fall back to the key-list scan.
func TestCheckUnknowns_OptionalPropShapeUsesKeyScan(t *testing.T) {
	modules := scanEntryModules(t, `import {createValidateFn} from '@mionjs/run-types';
interface User {a: string; b?: number}
export const isUser = createValidateFn<User>(undefined, {checkUnknowns: true});
`)
	name, ok := findEntryWith(modules, familyPrefix(t, "validateStrict"))
	if !ok {
		t.Fatalf("no validateStrict entry emitted\nmodules: %v", keys(modules))
	}
	body := modules[name]
	if strings.Contains(body, purefnids.CountEnumKeys) {
		t.Errorf("optional-prop shape wrongly used the key-count fast path:\n%s", body)
	}
	if !strings.Contains(body, purefnids.HasUnknownKeysFromArray) {
		t.Errorf("optional-prop shape did not fall back to the key-list scan:\n%s", body)
	}
}

// An index signature declares every key matching it, so there is nothing to
// reject and the node takes no key check at all.
func TestCheckUnknowns_IndexSignatureTakesNoKeyCheck(t *testing.T) {
	modules := scanEntryModules(t, `import {createValidateFn} from '@mionjs/run-types';
export const isRecord = createValidateFn<Record<string, number>>(undefined, {checkUnknowns: true});
`)
	name, ok := findEntryWith(modules, familyPrefix(t, "validateStrict"))
	if !ok {
		t.Fatalf("no validateStrict entry emitted\nmodules: %v", keys(modules))
	}
	body := modules[name]
	for _, unwanted := range []string{purefnids.CountEnumKeys, purefnids.HasUnknownKeysFromArray} {
		if strings.Contains(body, unwanted) {
			t.Errorf("index-signature shape emitted %q — every matching key IS declared:\n%s", unwanted, body)
		}
	}
}

func TestCheckUnknowns_ErrorsRoutesToFusedFamily(t *testing.T) {
	modules := scanEntryModules(t, `import {createGetValidationErrorsFn} from '@mionjs/run-types';
interface User {a: string}
export const errorsOf = createGetValidationErrorsFn<User>(undefined, {checkUnknowns: true});
`)
	if _, ok := findEntryWith(modules, familyPrefix(t, "validationErrorsStrict")); !ok {
		t.Fatalf("no validationErrorsStrict entry emitted\nmodules: %v", keys(modules))
	}
}

// The fused option composes with the other compile-time options rather than
// replacing them: the axis is unchanged, so a variant of the FUSED family is
// what a combined call site must resolve to.
func TestCheckUnknowns_ComposesWithValidateOptions(t *testing.T) {
	modules := scanEntryModules(t, `import {createValidateFn} from '@mionjs/run-types';
interface User {a: number}
export const isUser = createValidateFn<User>(undefined, {checkUnknowns: true, numberMode: 'typeof'});
`)
	op, ok := operations.ByName("validateStrict")
	if !ok {
		t.Fatalf("validateStrict operation missing from the registry")
	}
	want := operations.FnHashFor(op, []string{"numberTypeof"}, "", false) + "_"
	if _, found := findEntryWith(modules, want); !found {
		t.Fatalf("no numberTypeof variant of the fused family emitted\nmodules: %v", keys(modules))
	}
}

// Paired forms follow ts-go-runtypes/AGENTS.md marker coverage.

func TestCheckUnknowns_MarkerStaticForm(t *testing.T) {
	r := setupInline(t, map[string]string{"static.ts": `import {getRunTypeId} from '@mionjs/run-types';
interface User {a: string; b: number}
export const id = getRunTypeId<User>();
`})
	resolved := resolveFile(t, r, "static.ts")
	if resolved.ID == "" {
		t.Fatalf("static getRunTypeId<User>() resolved no id")
	}
}

func TestCheckUnknowns_MarkerReflectForm(t *testing.T) {
	r := setupInline(t, map[string]string{"reflect.ts": `import {getRunTypeId} from '@mionjs/run-types';
interface User {a: string; b: number}
const v: User = {a: 'x', b: 1};
export const id = getRunTypeId(v);
`})
	resolved := resolveFile(t, r, "reflect.ts")
	if resolved.ID == "" {
		t.Fatalf("reflect getRunTypeId(v) resolved no id")
	}
}

// The hash-equivalence assertion the rule requires: both shapes of the same
// type resolve to one entry, so a fused validator built from either reaches the
// same compiled function.
func TestCheckUnknowns_MarkerFormEquivalence(t *testing.T) {
	r := setupInline(t, map[string]string{
		"static.ts": `import {getRunTypeId} from '@mionjs/run-types';
interface User {a: string; b: number}
export const id = getRunTypeId<User>();
`,
		"reflect.ts": `import {getRunTypeId} from '@mionjs/run-types';
interface User {a: string; b: number}
const v: User = {a: 'x', b: 1};
export const id = getRunTypeId(v);
`,
	})
	static := resolveFile(t, r, "static.ts")
	reflect := resolveFile(t, r, "reflect.ts")
	if static.ID != reflect.ID {
		t.Fatalf("static vs reflect form of User disagree: %q vs %q", static.ID, reflect.ID)
	}
}

// A `checkUnknowns` site and a plain site for the SAME type must coexist: the
// two families are independent, so both entries ship (pay-for-use).
func TestCheckUnknowns_CoexistsWithPlainSiteForSameType(t *testing.T) {
	modules := scanEntryModules(t, `import {createValidateFn} from '@mionjs/run-types';
interface User {a: string; b: number}
export const isUser = createValidateFn<User>();
export const isUserStrict = createValidateFn<User>(undefined, {checkUnknowns: true});
`)
	for _, opName := range []string{"validate", "validateStrict"} {
		if _, ok := findEntryWith(modules, familyPrefix(t, opName)); !ok {
			t.Fatalf("no %s entry emitted when both call shapes are present\nmodules: %v", opName, keys(modules))
		}
	}
}

// Nothing about the fused families may disturb the wire: a scan carrying only a
// plain site must not gain fused demand.
func TestCheckUnknowns_NoFusedDemandWithoutTheFlag(t *testing.T) {
	r := setupInline(t, map[string]string{"a.ts": `import {createValidateFn} from '@mionjs/run-types';
interface User {a: string}
export const isUser = createValidateFn<User>();
`})
	resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
	if resp.Error != "" {
		t.Fatalf("scan: %s", resp.Error)
	}
	for _, site := range resp.Sites {
		for _, demand := range site.Demand {
			if demand.FamilyTag == "vst" || demand.FamilyTag == "vest" {
				t.Fatalf("plain site demanded the fused family %q", demand.FamilyTag)
			}
		}
	}
}

// The fused validators check keys INSIDE their own object guard; a guard moved into the shared helpers would emit twice.
func TestCheckUnknowns_DoesNotDoubleGuardObjects(t *testing.T) {
	for _, row := range []struct{ label, factory, opName string }{
		{"validate", "createValidateFn", "validateStrict"},
		{"validationErrors", "createGetValidationErrorsFn", "validationErrorsStrict"},
	} {
		t.Run(row.label, func(t *testing.T) {
			modules := scanEntryModules(t, `import {`+row.factory+`} from '@mionjs/run-types';
interface User {a: string; b?: number}
export const fn = `+row.factory+`<User>(undefined, {checkUnknowns: true});
`)
			name, ok := findEntryWith(modules, familyPrefix(t, row.opName))
			if !ok {
				t.Fatalf("no %s entry emitted\nmodules: %v", row.opName, keys(modules))
			}
			// The optional prop puts this shape on the key-SCAN path, which is the
			// one that could inherit a guard; the count-compare path emits none.
			body := modules[name]
			if got := strings.Count(body, "!==null&&!Array.isArray"); got > 1 {
				t.Errorf("%s emitted the object guard %d times, expected at most 1:\n%s", row.opName, got, body)
			}
			if got := strings.Count(body, "!== null && !Array.isArray"); got > 1 {
				t.Errorf("%s emitted the object guard %d times, expected at most 1:\n%s", row.opName, got, body)
			}
		})
	}
}

// A UNION takes no key check of its own — it has no keys. Its object MEMBERS do,
// and each compiles through the same fused emitter, which is what makes the
// fused validator answer per branch: a cat carrying `barks` is rejected because
// `barks` is undeclared on the branch that matched, even though it is declared
// somewhere in the union.
func TestCheckUnknowns_UnionChecksEachMemberSeparately(t *testing.T) {
	modules := scanEntryModules(t, `import {createValidateFn} from '@mionjs/run-types';
interface Cat {kind: 'cat'; meows: boolean}
interface Dog {kind: 'dog'; barks: number}
export const isPet = createValidateFn<Cat | Dog>(undefined, {checkUnknowns: true});
`)
	// Both members are named, so each renders its own fused entry carrying its
	// own 2-key compare. A merged allowlist would emit ONE check over 3 names.
	prefix := familyPrefix(t, "validateStrict")
	if got := countEntriesWithPrefix(modules, prefix); got < 3 {
		t.Fatalf("expected fused entries for the union and both members, got %d\nmodules: %v", got, keys(modules))
	}
	for _, typeName := range []string{"Cat", "Dog"} {
		name, ok := findEntryForType(modules, prefix, typeName)
		if !ok {
			t.Fatalf("no validateStrict entry for %s\nmodules: %v", typeName, keys(modules))
		}
		if !strings.Contains(modules[name], "=== 2") {
			t.Errorf("%s arm did not close over its OWN two keys:\n%s", typeName, modules[name])
		}
	}
}

// The ERROR family cannot check a union's keys itself — its union arm delegates
// the verdict to a validator. Under the fused family that must be the STRICT
// validator, or the report comes back empty for a value its own validator
// rejects.
func TestCheckUnknowns_UnionErrorsAskTheStrictValidator(t *testing.T) {
	modules := scanEntryModules(t, `import {createGetValidationErrorsFn} from '@mionjs/run-types';
interface Cat {kind: 'cat'; meows: boolean}
interface Dog {kind: 'dog'; barks: number}
export const petErrors = createGetValidationErrorsFn<Cat | Dog>(undefined, {checkUnknowns: true});
`)
	name, ok := findEntryWith(modules, familyPrefix(t, "validationErrorsStrict"))
	if !ok {
		t.Fatalf("no validationErrorsStrict entry emitted\nmodules: %v", keys(modules))
	}
	body := modules[name]
	strictPrefix := familyPrefix(t, "validateStrict")
	plainPrefix := familyPrefix(t, "validate")
	if !strings.Contains(body, strictPrefix) {
		t.Errorf("union error arm does not consult the strict validator:\n%s", body)
	}
	if strings.Contains(body, "'"+plainPrefix) {
		t.Errorf("union error arm still reaches the PLAIN validator:\n%s", body)
	}
}

// A callable shape is a Function, not a plain object: its own extra properties
// belong to the call signature, so it takes no key check. This is the
// callSigChild != nil branch, which had no coverage.
func TestCheckUnknowns_CallableShapeTakesNoKeyCheck(t *testing.T) {
	modules := scanEntryModules(t, `import {createValidateFn} from '@mionjs/run-types';
interface Callable {(input: string): number}
export const isCallable = createValidateFn<Callable>(undefined, {checkUnknowns: true});
`)
	name, ok := findEntryWith(modules, familyPrefix(t, "validateStrict"))
	if !ok {
		t.Fatalf("no validateStrict entry emitted\nmodules: %v", keys(modules))
	}
	body := modules[name]
	for _, unwanted := range []string{purefnids.CountEnumKeys, purefnids.HasUnknownKeysFromArray} {
		if strings.Contains(body, unwanted) {
			t.Errorf("callable shape emitted %q — a Function's own props are the call signature's business:\n%s", unwanted, body)
		}
	}
}

// The fused validator's leading `typeof` / `!== null` is its only guard; an array with every declared prop fails the key check.
func TestCheckUnknowns_ValidatorKeyCheckAddsNoGuard(t *testing.T) {
	modules := scanEntryModules(t, `import {createValidateFn} from '@mionjs/run-types';
interface T {a: string; b: number}
export const isT = createValidateFn<T>(undefined, {checkUnknowns: true});
`)
	name, ok := findEntryWith(modules, familyPrefix(t, "validateStrict"))
	if !ok {
		t.Fatalf("no validateStrict entry emitted\nmodules: %v", keys(modules))
	}
	body := fnBodyOf(modules[name])
	if got := strings.Count(body, objectGuardNeedle); got != 1 {
		t.Errorf("the fused validator emits the shape guard %d times, want exactly 1:\n%s", got, body)
	}
	if strings.Contains(body, "Array.isArray") {
		t.Errorf("the fused validator emits an array test the property checks already cover:\n%s", body)
	}
}

// No array test in the error family either: it reports an array's index keys wherever the validator rejects them.
func TestCheckUnknowns_ErrorFamilyScansArraysLikeValidator(t *testing.T) {
	assertNoArraySkip(t, `import {createGetValidationErrorsFn} from '@mionjs/run-types';
interface T {a: string; b: number}
export const tErrors = createGetValidationErrorsFn<T>(undefined, {checkUnknowns: true});
`)
}

func TestCheckUnknowns_ErrorFamilyScansArraysLikeValidator_ValueFirst(t *testing.T) {
	assertNoArraySkip(t, `import {createGetValidationErrorsFn} from '@mionjs/run-types';
interface T {a: string; b: number}
const sample: T = {a: 'x', b: 1};
export const tErrors = createGetValidationErrorsFn(sample, {checkUnknowns: true});
`)
}

func assertNoArraySkip(t *testing.T, source string) {
	t.Helper()
	modules := scanEntryModules(t, source)
	name, ok := findEntryWith(modules, familyPrefix(t, "validationErrorsStrict"))
	if !ok {
		t.Fatalf("no validationErrorsStrict entry emitted\nmodules: %v", keys(modules))
	}
	body := fnBodyOf(modules[name])
	if got := strings.Count(body, objectGuardNeedle); got != 1 {
		t.Errorf("the fused error form emits the shape guard %d times, want exactly 1:\n%s", got, body)
	}
	if strings.Contains(body, "Array.isArray") {
		t.Errorf("the fused error form skips arrays, so it reports nothing for an array its validator rejects:\n%s", body)
	}
	if !strings.Contains(body, purefnids.GetUnknownKeysFromArray) {
		t.Errorf("the fused error form lost its unknown-key scan:\n%s", body)
	}
	if !strings.Contains(body, "tooManyUnknownKeys") {
		t.Errorf("the fused error form lost its cap on unknown-key errors:\n%s", body)
	}
}

// A declared `length` keeps the validator off the key count: an array passes the `length` check without enumerating it.
func TestCheckUnknowns_DeclaredLengthSkipsKeyCount(t *testing.T) {
	assertKeyScanNotCount(t, `import {createValidateFn} from '@mionjs/run-types';
interface Sized {id: number; length: number}
export const isSized = createValidateFn<Sized>(undefined, {checkUnknowns: true});
`)
}

func TestCheckUnknowns_DeclaredLengthSkipsKeyCount_ValueFirst(t *testing.T) {
	assertKeyScanNotCount(t, `import {createValidateFn} from '@mionjs/run-types';
interface Sized {id: number; length: number}
const sample: Sized = {id: 1, length: 0};
export const isSized = createValidateFn(sample, {checkUnknowns: true});
`)
}

func assertKeyScanNotCount(t *testing.T, source string) {
	t.Helper()
	modules := scanEntryModules(t, source)
	name, ok := findEntryWith(modules, familyPrefix(t, "validateStrict"))
	if !ok {
		t.Fatalf("no validateStrict entry emitted\nmodules: %v", keys(modules))
	}
	body := fnBodyOf(modules[name])
	if strings.Contains(body, purefnids.CountEnumKeys) {
		t.Errorf("a declared `length` took the key count, which misses an array's non-enumerable length:\n%s", body)
	}
	if !strings.Contains(body, purefnids.HasUnknownKeysFromArray) {
		t.Errorf("a declared `length` lost its key scan:\n%s", body)
	}
}

// The maxUnknownKeys knob reaches the emitted cap: the scan stops one key past it and the loop lists at most that many.
func TestCheckUnknowns_MaxUnknownKeysKnob(t *testing.T) {
	assertUnknownKeysCap(t, `import {createGetValidationErrorsFn} from '@mionjs/run-types';
interface T {a: string; b: number}
export const tErrors = createGetValidationErrorsFn<T>(undefined, {checkUnknowns: true});
`)
}

func TestCheckUnknowns_MaxUnknownKeysKnob_ValueFirst(t *testing.T) {
	assertUnknownKeysCap(t, `import {createGetValidationErrorsFn} from '@mionjs/run-types';
interface T {a: string; b: number}
const sample: T = {a: 'x', b: 1};
export const tErrors = createGetValidationErrorsFn(sample, {checkUnknowns: true});
`)
}

func assertUnknownKeysCap(t *testing.T, source string) {
	t.Helper()
	r := setupInlineWith(t, map[string]string{"a.ts": source}, func(programOpts *program.Options, resolverOpts *resolver.Options) {
		programOpts.SingleThreaded = true
		resolverOpts.SingleThreaded = true
		resolverOpts.MaxUnknownKeys = 3
	})
	resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
	if resp.Error != "" {
		t.Fatalf("scan: %s", resp.Error)
	}
	name, ok := findEntryWith(resp.EntryModules, familyPrefix(t, "validationErrorsStrict"))
	if !ok {
		t.Fatalf("no validationErrorsStrict entry emitted\nmodules: %v", keys(resp.EntryModules))
	}
	body := fnBodyOf(resp.EntryModules[name])
	for _, want := range []string{", 3)", "< 3;", ".length > 3)"} {
		if !strings.Contains(body, want) {
			t.Errorf("maxUnknownKeys 3 did not reach the emitted cap (missing %q):\n%s", want, body)
		}
	}
}

// objectGuardNeedle is the guard as it appears INSIDE an emitted module, where
// the body is a JS string literal and its quotes are backslash-escaped.
const objectGuardNeedle = `typeof v === \'object\'`

// fnBodyOf slices an entry module from its emitted `function ` onward, so an
// assertion about the BODY never matches something in the import block or the
// tuple header.
func fnBodyOf(module string) string {
	if at := strings.Index(module, "function "); at >= 0 {
		return module[at:]
	}
	return module
}

// The validator and its error twin must agree at every node about WHETHER a key
// check is emitted. They ask one shared predicate (emitsUnknownKeyCheck) rather
// than each spelling the conditions out, and this pins that: for every shape
// where one family emits nothing, the other must emit nothing either.
//
// A disagreement here is not cosmetic. It means a caller gets a rejection and
// then an empty list of reasons, which is exactly the bug the union arm shipped.
func TestCheckUnknowns_BothFusedFamiliesGateAlike(t *testing.T) {
	cases := []struct {
		name    string
		decl    string
		target  string
		emitted bool
	}{
		{"all required", "interface T {a: string; b: number}", "T", true},
		{"optional prop", "interface T {a: string; b?: number}", "T", true},
		{"index signature", "interface T {[k: string]: number}", "T", false},
		{"callable", "interface T {(input: string): number}", "T", false},
		{"no declared props", "interface T {}", "T", false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			modules := scanEntryModules(t, `import {createValidateFn, createGetValidationErrorsFn} from '@mionjs/run-types';
`+testCase.decl+`
export const isT = createValidateFn<`+testCase.target+`>(undefined, {checkUnknowns: true});
export const tErrors = createGetValidationErrorsFn<`+testCase.target+`>(undefined, {checkUnknowns: true});
`)
			validatorEmits := entryMentionsKeyCheck(t, modules, familyPrefix(t, "validateStrict"))
			errorsEmit := entryMentionsKeyCheck(t, modules, familyPrefix(t, "validationErrorsStrict"))
			if validatorEmits != errorsEmit {
				t.Fatalf("the two fused families disagree: validator emits=%v, errors emit=%v\nmodules: %v", validatorEmits, errorsEmit, keys(modules))
			}
			if validatorEmits != testCase.emitted {
				t.Errorf("key check emitted=%v, want %v", validatorEmits, testCase.emitted)
			}
		})
	}
}

// entryMentionsKeyCheck reports whether a family's entry carries a key check in
// ANY of its shapes. The two families spell it differently on purpose: the
// validator wants a verdict (the O(1) count compare, or the boolean scan), the
// error form wants the keys themselves so it can name them. What must match is
// whether a check is there at all.
func entryMentionsKeyCheck(t *testing.T, modules map[string]string, prefix string) bool {
	t.Helper()
	name, ok := findEntryWith(modules, prefix)
	if !ok {
		t.Fatalf("no entry emitted for prefix %q\nmodules: %v", prefix, keys(modules))
	}
	body := modules[name]
	for _, shape := range []string{purefnids.CountEnumKeys, purefnids.HasUnknownKeysFromArray, purefnids.GetUnknownKeysFromArray} {
		if strings.Contains(body, shape) {
			return true
		}
	}
	return false
}

// findOtherEntryWith is findEntryWith skipping one entry name.
func findOtherEntryWith(modules map[string]string, needle string, skip string) (string, bool) {
	for _, name := range sortedEntryNames(modules) {
		if name != skip && strings.Contains(modules[name], needle) {
			return name, true
		}
	}
	return "", false
}

// An array emits no key check of its own (a JSON array has no undeclared properties), only element traversal.
func TestCheckUnknowns_ArrayNodeOnlyTraverses(t *testing.T) {
	t.Run("elements worth checking", func(t *testing.T) {
		modules := scanEntryModules(t, `import {createValidateFn} from '@mionjs/run-types';
interface Item {a: string}
export const isItems = createValidateFn<Item[]>(undefined, {checkUnknowns: true});
`)
		prefix := familyPrefix(t, "validateStrict")
		element, ok := findEntryForType(modules, prefix, "Item")
		if !ok {
			t.Fatalf("no validateStrict entry for the element type\nmodules: %v", keys(modules))
		}
		root, ok := findEntryForType(modules, prefix, "Item[]")
		if !ok {
			// The array root may be keyed by its own printed name; fall back to the entry that is not the element type.
			root, ok = findOtherEntryWith(modules, prefix, element)
		}
		if !ok {
			t.Fatalf("expected separate entries for the array and its element type\nmodules: %v", keys(modules))
		}
		// The element carries the check; the array itself only reaches it.
		if !strings.Contains(modules[element], purefnids.CountEnumKeys) {
			t.Errorf("the element type lost its key check:\n%s", modules[element])
		}
		for _, unwanted := range []string{purefnids.CountEnumKeys, purefnids.HasUnknownKeysFromArray} {
			if strings.Contains(modules[root], unwanted) {
				t.Errorf("the array node emitted %q — an array has no undeclared properties to find:\n%s", unwanted, modules[root])
			}
		}
	})

	t.Run("elements with nothing to check", func(t *testing.T) {
		modules := scanEntryModules(t, `import {createValidateFn} from '@mionjs/run-types';
export const isNames = createValidateFn<string[]>(undefined, {checkUnknowns: true});
`)
		name, ok := findEntryWith(modules, familyPrefix(t, "validateStrict"))
		if !ok {
			t.Fatalf("no validateStrict entry emitted\nmodules: %v", keys(modules))
		}
		for _, unwanted := range []string{purefnids.CountEnumKeys, purefnids.HasUnknownKeysFromArray} {
			if strings.Contains(modules[name], unwanted) {
				t.Errorf("an array of primitives emitted %q:\n%s", unwanted, modules[name])
			}
		}
	})
}

// An all-required error twin gates on validate's key count, or a getter leaves validate rejecting with no errors.
func strictErrorsBody(t *testing.T, source string) string {
	t.Helper()
	modules := scanEntryModules(t, source)
	name, ok := findEntryWith(modules, familyPrefix(t, "validationErrorsStrict"))
	if !ok {
		t.Fatalf("no validationErrorsStrict entry emitted\nmodules: %v", keys(modules))
	}
	return modules[name]
}

func assertErrorsGateOnKeyCount(t *testing.T, body string) {
	t.Helper()
	snapshotAt := strings.Index(body, "const ne0 = er.length;")
	gateAt := strings.Index(body, "if (!(er.length === ne0) || !(cntEK(v) === 2 && v.constructor === Object))")
	if snapshotAt < 0 || gateAt < 0 || snapshotAt > gateAt {
		t.Errorf("all-required shape's error report is not gated on the key count after an error-count snapshot:\n%s", body)
	}
	if !strings.Contains(body, `if (er.length === ne0 && v.constructor === Object) nRT(pth,er,\'objectLiteral\')`) {
		t.Errorf("an off count on a plain object with no unknown name reports nothing:\n%s", body)
	}
}

func TestCheckUnknowns_AllRequiredErrorsGateOnKeyCount_Static(t *testing.T) {
	assertErrorsGateOnKeyCount(t, strictErrorsBody(t, `import {createGetValidationErrorsFn} from '@mionjs/run-types';
interface User {a: string; b: number}
export const userErrors = createGetValidationErrorsFn<User>(undefined, {checkUnknowns: true});
`))
}

func TestCheckUnknowns_AllRequiredErrorsGateOnKeyCount_Value(t *testing.T) {
	assertErrorsGateOnKeyCount(t, strictErrorsBody(t, `import {createGetValidationErrorsFn} from '@mionjs/run-types';
const user: {a: string; b: number} = {a: 'x', b: 1};
export const userErrors = createGetValidationErrorsFn(user, {checkUnknowns: true});
`))
}

func assertErrorsTakeNoKeyCount(t *testing.T, body string) {
	t.Helper()
	if strings.Contains(body, "cntEK(") || strings.Contains(body, "er.length === ne") {
		t.Errorf("optional-prop shape's error report took the key-count gate:\n%s", body)
	}
}

func TestCheckUnknowns_OptionalPropErrorsTakeNoKeyCount_Static(t *testing.T) {
	assertErrorsTakeNoKeyCount(t, strictErrorsBody(t, `import {createGetValidationErrorsFn} from '@mionjs/run-types';
interface User {a: string; b?: number}
export const userErrors = createGetValidationErrorsFn<User>(undefined, {checkUnknowns: true});
`))
}

func TestCheckUnknowns_OptionalPropErrorsTakeNoKeyCount_Value(t *testing.T) {
	assertErrorsTakeNoKeyCount(t, strictErrorsBody(t, `import {createGetValidationErrorsFn} from '@mionjs/run-types';
const user: {a: string; b?: number} = {a: 'x'};
export const userErrors = createGetValidationErrorsFn(user, {checkUnknowns: true});
`))
}

const accessorGateClasses = `
class Plain {a = ''; b = 1}
class WithGetter {a = ''; get b(): number { return 1; }}
declare const plain: Plain;
declare const withGetter: WithGetter;
`

func assertStrictCountHoldsOnPlainObjectsOnly(t *testing.T, modules map[string]string) {
	t.Helper()
	for _, name := range []string{"Plain", "WithGetter"} {
		entry, ok := findEntryWith(modules, "'"+name+"'")
		if !ok {
			t.Fatalf("no entry for %s\nmodules: %v", name, keys(modules))
		}
		body := modules[entry]
		if !strings.Contains(body, "(v.constructor === Object ? cntEK(v) === 2 : !(hUKFA(v, ") {
			t.Errorf("%s must trust the key count on a plain object only:\n%s", name, body)
		}
	}
}

// A count cannot see a class getter, whichever type names the value.
func TestCheckUnknowns_StrictCountHoldsOnPlainObjectsOnly_Static(t *testing.T) {
	assertStrictCountHoldsOnPlainObjectsOnly(t, scanEntryModules(t, `import {createValidateFn} from '@mionjs/run-types';`+accessorGateClasses+`
export const isPlain = createValidateFn<Plain>(undefined, {checkUnknowns: true});
export const isGetter = createValidateFn<WithGetter>(undefined, {checkUnknowns: true});
`))
}

func TestCheckUnknowns_StrictCountHoldsOnPlainObjectsOnly_Value(t *testing.T) {
	assertStrictCountHoldsOnPlainObjectsOnly(t, scanEntryModules(t, `import {createValidateFn} from '@mionjs/run-types';`+accessorGateClasses+`
export const isPlain = createValidateFn(plain, {checkUnknowns: true});
export const isGetter = createValidateFn(withGetter, {checkUnknowns: true});
`))
}

const scanOnlyShape = `interface User {a: string; b: number}
const user: User = {a: 'x', b: 1};
`

func scriptcEntryModules(t *testing.T, source string) map[string]string {
	t.Helper()
	return scanFilesWithTarget(t, map[string]string{"entry.ts": source}, constants.TargetScriptc).EntryModules
}

func assertScriptcScansKeysOnly(t *testing.T, modules map[string]string) {
	t.Helper()
	for name, body := range modules {
		if strings.Contains(body, "constructor === Object") || strings.Contains(body, "cntEK") {
			t.Errorf("%s under scriptc must skip the key-count fast path:\n%s", name, body)
		}
	}
	// The typed validator answers from hUKFA, the error report lists names from gUKFA.
	for _, scan := range []string{"!(hUKFA(v, ", "gUKFA(v, "} {
		if _, ok := findEntryWith(modules, scan); !ok {
			t.Errorf("no entry scans the key names with %q\nmodules: %v", scan, keys(modules))
		}
	}
}

// scriptc compares `v.constructor` dynamically, so its strict checks scan the key names instead.
func TestCheckUnknowns_ScriptcScansKeysOnly_Static(t *testing.T) {
	assertScriptcScansKeysOnly(t, scriptcEntryModules(t, `import {createValidateFn, createGetValidationErrorsFn} from '@mionjs/run-types';
`+scanOnlyShape+`export const isUser = createValidateFn<User>(undefined, {checkUnknowns: true, typedInput: true});
export const userErrors = createGetValidationErrorsFn<User>(undefined, {checkUnknowns: true});
`))
}

func TestCheckUnknowns_ScriptcScansKeysOnly_Value(t *testing.T) {
	assertScriptcScansKeysOnly(t, scriptcEntryModules(t, `import {createValidateFn, createGetValidationErrorsFn} from '@mionjs/run-types';
`+scanOnlyShape+`export const isUser = createValidateFn(user, {checkUnknowns: true, typedInput: true});
export const userErrors = createGetValidationErrorsFn(user, {checkUnknowns: true});
`))
}

func assertCloneNeverCountsKeys(t *testing.T, modules map[string]string) {
	t.Helper()
	for _, name := range []string{"Plain", "WithGetter"} {
		entry, ok := findEntryWith(modules, "'"+name+"'")
		if !ok {
			t.Fatalf("no entry for %s\nmodules: %v", name, keys(modules))
		}
		if body := modules[entry]; strings.Contains(body, "Object.keys(v).length") {
			t.Errorf("clone of %s must not count keys:\n%s", name, body)
		}
	}
}

func TestCloneEncode_NeverCountsKeys_Static(t *testing.T) {
	assertCloneNeverCountsKeys(t, scanEntryModules(t, `import {createJsonEncoderFn} from '@mionjs/run-types';`+accessorGateClasses+`
export const encodePlain = createJsonEncoderFn<Plain>();
export const encodeGetter = createJsonEncoderFn<WithGetter>();
`))
}

func TestCloneEncode_NeverCountsKeys_Value(t *testing.T) {
	assertCloneNeverCountsKeys(t, scanEntryModules(t, `import {createJsonEncoderFn} from '@mionjs/run-types';`+accessorGateClasses+`
export const encodePlain = createJsonEncoderFn(plain);
export const encodeGetter = createJsonEncoderFn(withGetter);
`))
}

func assertArrayBesideASetIsShared(t *testing.T, modules map[string]string) {
	t.Helper()
	for name, body := range modules {
		if strings.Contains(body, "'array'") && strings.Contains(body, ".map(") {
			t.Errorf("%s: a string array must be shared, not copied:\n%s", name, body)
		}
	}
}

// A Set element is a ref, and the verdict it reaches must not stick to `string`.
func TestCloneEncode_ArrayBesideASetIsShared_Static(t *testing.T) {
	assertArrayBesideASetIsShared(t, scanEntryModules(t, `import {createJsonEncoderFn} from '@mionjs/run-types';
export const encodeSet = createJsonEncoderFn<Set<string>>();
export const encodeArray = createJsonEncoderFn<string[]>();
`))
}

func TestCloneEncode_ArrayBesideASetIsShared_Value(t *testing.T) {
	assertArrayBesideASetIsShared(t, scanEntryModules(t, `import {createJsonEncoderFn} from '@mionjs/run-types';
const set: Set<string> = new Set();
const array: string[] = [];
export const encodeSet = createJsonEncoderFn(set);
export const encodeArray = createJsonEncoderFn(array);
`))
}
