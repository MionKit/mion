package resolver_test

import (
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

func scanWith(t *testing.T, source string, mode constants.EmitMode) protocol.Response {
	t.Helper()
	session := setupInlineWith(t, map[string]string{"a.ts": source}, func(programOpts *program.Options, resolverOpts *resolver.Options) {
		programOpts.SingleThreaded = true
		resolverOpts.SingleThreaded = true
		resolverOpts.EmitMode = mode
	})
	resp := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
	if resp.Error != "" {
		t.Fatalf("scan (%s): %s", mode, resp.Error)
	}
	return resp
}

// wireModuleNamed finds the wire module whose doc line names typeName.
func wireModuleNamed(modules map[string]string, typeName string) (string, bool) {
	for name, module := range modules {
		if strings.HasPrefix(name, constants.WireModuleDir+"/") && strings.Contains(module, "("+typeName+") */") {
			return module, true
		}
	}
	return "", false
}

var wireRefPattern = regexp.MustCompile(`\b(WP?_)([A-Za-z0-9_-]+)\b`)

// assertWireImportsResolve: every `W_` / `WP_` a wire module names is exported by that id's wire module.
func assertWireImportsResolve(t *testing.T, modules map[string]string) {
	t.Helper()
	for name, module := range modules {
		if !strings.HasPrefix(name, constants.WireModuleDir+"/") {
			continue
		}
		for _, match := range wireRefPattern.FindAllStringSubmatch(module, -1) {
			target, ok := modules[constants.WireModuleDir+"/"+match[2]]
			if !ok {
				t.Errorf("%s names %s, which has no wire module", name, match[0])
				continue
			}
			if !strings.Contains(target, "export type "+match[0]+" ") {
				t.Errorf("%s names %s, which its module does not export:\n%s", name, match[0], target)
			}
		}
	}
}

const wireSeedStaticSource = `import {createValidateFn, createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';
export interface Sent {at: Date; big: bigint}
export interface Received {tags: Set<string>}
export interface OnlyValidated {a: string}
export interface OnlyCompact {at: Date}
export const isOnly = createValidateFn<OnlyValidated>();
export const encode = createJsonEncoderFn<Sent>();
export const decode = createJsonDecoderFn<Received>();
export const compact = createJsonEncoderFn<OnlyCompact>(undefined, {strategy: 'compact'});
`

const wireSeedValueSource = `import {createValidateFn, createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';
export interface Sent {at: Date; big: bigint}
export interface Received {tags: Set<string>}
export interface OnlyValidated {a: string}
export interface OnlyCompact {at: Date}
const sent: Sent = {at: new Date(0), big: 1n};
const received: Received = {tags: new Set()};
const only: OnlyValidated = {a: 'a'};
const onlyCompact: OnlyCompact = {at: new Date(0)};
export const isOnly = createValidateFn(only);
export const encode = createJsonEncoderFn(sent);
export const decode = createJsonDecoderFn(received);
export const compact = createJsonEncoderFn(onlyCompact, {strategy: 'compact'});
`

func assertWireSeeds(t *testing.T, source string) {
	t.Helper()
	modules := scanWith(t, source, constants.EmitTS).EntryModules
	sent, ok := wireModuleNamed(modules, "Sent")
	if !ok {
		t.Fatal("no wire module for Sent")
	}
	if !strings.Contains(sent, "= {at: string; big: string};") || !strings.Contains(sent, "export type WP_") {
		t.Errorf("Sent's wire module:\n%s", sent)
	}
	if received, ok := wireModuleNamed(modules, "Received"); !ok || !strings.Contains(received, "= {tags: string[]};") {
		t.Errorf("Received's wire module:\n%s", received)
	}
	for _, name := range []string{"OnlyValidated", "OnlyCompact"} {
		if module, ok := wireModuleNamed(modules, name); ok {
			t.Errorf("%s is on no clone / mutate JSON road, yet has a wire module:\n%s", name, module)
		}
	}
	assertWireImportsResolve(t, modules)
}

func TestWireModules_SeedOnlyFromCloneAndMutateJson_Static(t *testing.T) {
	assertWireSeeds(t, wireSeedStaticSource)
}

func TestWireModules_SeedOnlyFromCloneAndMutateJson_Value(t *testing.T) {
	assertWireSeeds(t, wireSeedValueSource)
}

// TestWireModules_SameModuleForBothCallShapes: the static and the value call shape name one type id, so one module.
func TestWireModules_SameModuleForBothCallShapes(t *testing.T) {
	static := scanWith(t, wireSeedStaticSource, constants.EmitTS).EntryModules
	value := scanWith(t, wireSeedValueSource, constants.EmitTS).EntryModules
	for _, name := range []string{"Sent", "Received"} {
		staticModule, _ := wireModuleNamed(static, name)
		valueModule, _ := wireModuleNamed(value, name)
		if staticModule == "" || staticModule != valueModule {
			t.Errorf("%s: the two call shapes print different wire modules:\n%s\n---\n%s", name, staticModule, valueModule)
		}
	}
}

const closeOverStaticSource = `import {createJsonEncoderFn} from '@mionjs/run-types';
export interface Address {street: string}
export class Account {constructor(public id: number, public opened: Date) {} close(): void {}}
export interface User {createdAt: Date; big: bigint; address: Address; lookup: Map<string, Address>; account: Account;
  friends: User[]; greet(): string}
export const encodeUser = createJsonEncoderFn<User>();
`

const closeOverValueSource = `import {createJsonEncoderFn} from '@mionjs/run-types';
export interface Address {street: string}
export class Account {constructor(public id: number, public opened: Date) {} close(): void {}}
export interface User {createdAt: Date; big: bigint; address: Address; lookup: Map<string, Address>; account: Account;
  friends: User[]; greet(): string}
declare const user: User;
export const encodeUser = createJsonEncoderFn(user);
`

// assertClosesOverReferences: a recursive type closes through references, and every name resolves.
func assertClosesOverReferences(t *testing.T, source string) {
	t.Helper()
	modules := scanWith(t, source, constants.EmitTS).EntryModules
	user, ok := wireModuleNamed(modules, "User")
	if !ok {
		t.Fatal("no wire module for User")
	}
	for _, want := range []string{"createdAt: string", "big: string", "address: W_", "lookup: [string, W_", "account: W_", "friends: W_"} {
		if !strings.Contains(user, want) {
			t.Errorf("User's wire lacks %q:\n%s", want, user)
		}
	}
	if strings.Contains(user, "greet") {
		t.Errorf("User's wire keeps a method:\n%s", user)
	}
	assertWireImportsResolve(t, modules)
}

func TestWireModules_CloseOverReferences_Static(t *testing.T) {
	assertClosesOverReferences(t, closeOverStaticSource)
}

func TestWireModules_CloseOverReferences_Value(t *testing.T) {
	assertClosesOverReferences(t, closeOverValueSource)
}

const notDataStatic = `import {createJsonEncoderFn} from '@mionjs/run-types';
export interface Job {id: string; steps: Array<() => void>}
export const encode = createJsonEncoderFn<Job>();
`

const notDataValue = `import {createJsonEncoderFn} from '@mionjs/run-types';
export interface Job {id: string; steps: Array<() => void>}
const job: Job = {id: 'a', steps: []};
export const encode = createJsonEncoderFn(job);
`

// notDataCode is the encoder's own error for a function item: it stops the build, typed or not.
const notDataCode = "json-prepare-clone-function-root"

// scanCodes lists the codes of a scan, and whether every error among them was downgraded by a comment.
func scanCodes(resp protocol.Response) (codes []string, allDowngraded bool) {
	allDowngraded = true
	for _, diagnostic := range resp.Diagnostics {
		codes = append(codes, diagnostic.Code)
		if diagnostic.Severity == diagnostics.SeverityError && !diagnostic.Downgraded {
			allDowngraded = false
		}
	}
	sort.Strings(codes)
	return codes, allDowngraded
}

// assertNotData checks a type with no wire: the typed build raises exactly what the both build raises (the
// encoder's own error) and writes no wire module for it.
func assertNotData(t *testing.T, source string, wantDowngraded bool) {
	t.Helper()
	typed := scanWith(t, source, constants.EmitTS)
	typedCodes, typedDowngraded := scanCodes(typed)
	bothCodes, _ := scanCodes(scanWith(t, source, constants.EmitBoth))
	if !hasCode(typed, notDataCode) {
		t.Fatalf("no %s; codes: %v", notDataCode, typedCodes)
	}
	if strings.Join(typedCodes, ",") != strings.Join(bothCodes, ",") {
		t.Errorf("the typed build raises %v, the both build %v", typedCodes, bothCodes)
	}
	if typedDowngraded != wantDowngraded {
		t.Errorf("every error downgraded = %v, want %v; codes: %v", typedDowngraded, wantDowngraded, typedCodes)
	}
	if module, ok := wireModuleNamed(typed.EntryModules, "Job"); ok {
		t.Errorf("Job has no wire, yet a module was written:\n%s", module)
	}
}

func TestWireModules_NotDataFailsThroughItsOwnError_Static(t *testing.T) {
	assertNotData(t, notDataStatic, false)
}

func TestWireModules_NotDataFailsThroughItsOwnError_Value(t *testing.T) {
	assertNotData(t, notDataValue, false)
}

// A comment that silences the encoder's error leaves nothing else to stop the typed build.
func TestWireModules_SilencedNotDataAddsNoError_Static(t *testing.T) {
	assertNotData(t, silenced(notDataStatic, "export const encode"), true)
}

func TestWireModules_SilencedNotDataAddsNoError_Value(t *testing.T) {
	assertNotData(t, silenced(notDataValue, "export const encode"), true)
}

func silenced(source, line string) string {
	return strings.Replace(source, line, "// @mion-downgrade-error "+notDataCode+"\n"+line, 1)
}

const overrideStaticSource = `import {createJsonEncoderFn, overrideJsonEncoder} from '@mionjs/run-types';
export interface Money {cents: bigint}
export interface Order {id: number; price: Money}
export interface Plain {at: Date}
overrideJsonEncoder<Money>((v) => '"' + String((v as Money).cents) + '"');
export const encodeOrder = createJsonEncoderFn<Order>();
export const encodeMoney = createJsonEncoderFn<Money>();
export const encodePlain = createJsonEncoderFn<Plain>();
`

const overrideValueSource = `import {createJsonEncoderFn, overrideJsonEncoder} from '@mionjs/run-types';
export interface Money {cents: bigint}
export interface Order {id: number; price: Money}
export interface Plain {at: Date}
overrideJsonEncoder<Money>((v) => '"' + String((v as Money).cents) + '"');
const money: Money = {cents: 1n};
const order: Order = {id: 1, price: money};
const plain: Plain = {at: new Date(0)};
export const encodeOrder = createJsonEncoderFn(order);
export const encodeMoney = createJsonEncoderFn(money);
export const encodePlain = createJsonEncoderFn(plain);
`

// assertOverrideWritesNothing: a json override writes a user defined wire, so neither it nor a type naming it gets
// a module, no error is raised, and every written module's imports resolve.
func assertOverrideWritesNothing(t *testing.T, source string) {
	t.Helper()
	resp := scanWith(t, source, constants.EmitTS)
	for _, name := range []string{"Money", "Order"} {
		if module, ok := wireModuleNamed(resp.EntryModules, name); ok {
			t.Errorf("%s names an override, yet has a wire module:\n%s", name, module)
		}
	}
	if _, ok := wireModuleNamed(resp.EntryModules, "Plain"); !ok {
		t.Error("Plain lost its wire module")
	}
	for _, diagnostic := range resp.Diagnostics {
		if diagnostic.Level == diagnostics.LevelError {
			t.Errorf("unexpected error %s %v", diagnostic.Code, diagnostic.Args)
		}
	}
	assertWireImportsResolve(t, resp.EntryModules)
}

func TestWireModules_OverrideWritesNothing_Static(t *testing.T) {
	assertOverrideWritesNothing(t, overrideStaticSource)
}

func TestWireModules_OverrideWritesNothing_Value(t *testing.T) {
	assertOverrideWritesNothing(t, overrideValueSource)
}
