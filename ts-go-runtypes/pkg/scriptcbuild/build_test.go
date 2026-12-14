package scriptcbuild

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	// Registers the format emitters, so a formatted type keeps its checks in these builds.
	_ "github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats/all"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

// realScriptc is the repo's installed scriptc, or a skip when this host has none that runs.
func realScriptc(t *testing.T) string {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := FindBinary(cwd, "")
	if err != nil {
		t.Skipf("no scriptc on this host: %v", err)
	}
	if output, err := exec.Command(binary, "--version").CombinedOutput(); err != nil {
		t.Skipf("scriptc at %s does not run (pnpm rebuild scriptc builds its native compiler): %v %s", binary, err, output)
	}
	return binary
}

// buildStrict compiles source under target scriptc against `@mionjs/run-types` as its tarball ships it, then builds
// it with the real scriptc: mion types the package's pure fns from its `src`, and scriptc compiles that `src`.
func buildStrict(t *testing.T, binary, source string) (string, []diagnostics.Diagnostic) {
	t.Helper()
	shipped, err := testfixtures.ShippedMarkerPackage()
	if err != nil {
		t.Fatal(err)
	}
	dir, result := compileScriptcWith(t, source, constants.ModuleModeDefault, shipped)
	entry := emittedEntry(t, dir, result)
	run, err := Run(binary, entry, filepath.Join(dir, "app"), dir)
	if err != nil {
		t.Fatal(err)
	}
	if run.Envelope == nil {
		t.Fatalf("scriptc printed no envelope (exit %d): %s", run.Status, run.Output)
	}
	return dir, Report(run, NewLocator(entry, result))
}

// assertShippedPackageBuilds builds source strict, expects no error, then runs the binary.
func assertShippedPackageBuilds(t *testing.T, source, wantOutput string) {
	t.Helper()
	dir, diags := buildStrict(t, realScriptc(t), source)
	for _, diag := range diags {
		if diag.Level == diagnostics.LevelError {
			t.Errorf("the shipped package must build without errors, got %s: %s", diag.Code, text(diag))
		}
	}
	app := filepath.Join(dir, "app")
	output, err := exec.Command(app).CombinedOutput()
	if err != nil {
		t.Fatalf("the native binary must run: %v %s", err, output)
	}
	if got := strings.TrimSpace(string(output)); got != wantOutput {
		t.Errorf("binary printed %q, want %q", got, wantOutput)
	}
}

func TestBuild_ShippedPackageBuilds_StaticForm(t *testing.T) {
	assertShippedPackageBuilds(t, `import {createJsonEncoderFn, createValidateFn} from '@mionjs/run-types';
interface User { id: number; name: string }
const encodeUser = createJsonEncoderFn<User>();
const isUser = createValidateFn<User>(undefined, {typedInput: true});
const user: User = {id: 1, name: 'Ada'};
console.log(isUser(user), encodeUser(user));
`, `true {"id":1,"name":"Ada"}`)
}

func TestBuild_ShippedPackageBuilds_ReflectionForm(t *testing.T) {
	assertShippedPackageBuilds(t, `import {createJsonEncoderFn, createValidateFn} from '@mionjs/run-types';
interface User { id: number; name: string }
const user: User = {id: 1, name: 'Ada'};
const encodeUser = createJsonEncoderFn(user);
const isUser = createValidateFn(user, {typedInput: true});
console.log(isUser(user), encodeUser(user));
`, `true {"id":1,"name":"Ada"}`)
}

// uniqueItemsPrelude declares uniqueItems arrays, Sets and Maps whose items are objects, so the typed key check runs.
const uniqueItemsPrelude = `import {createValidateFn} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
interface Item { id: number; note?: string; at: Date; tags: string[] }
type Items = TF.FormattedArray<Item[], {uniqueItems: true}>;
type Members = TF.FormattedSet<Set<{id: number}>, {uniqueItems: true}>;
type Pairs = TF.FormattedMap<Map<{id: number}, string>, {uniqueItems: true}>;
const a: Item = {id: 1, at: new Date(1), tags: ['x']};
const b: Item = {id: 1, at: new Date(1), tags: ['x']};
const c: Item = {id: 1, at: new Date(2), tags: ['x']};
const items: Items = [a, b];
const members: Members = new Set([{id: 1}, {id: 1}]);
const pairs: Pairs = new Map([[{id: 1}, 'a'], [{id: 2}, 'b']]);
`

const uniqueItemsRun = `console.log(isItems([a, b]), isItems([a, c]), isMembers(members), isMembers(new Set([{id: 1}, {id: 2}])), isPairs(pairs));
`

func TestBuild_UniqueItemsCompileStatically_StaticForm(t *testing.T) {
	assertShippedPackageBuilds(t, uniqueItemsPrelude+`const isItems = createValidateFn<Items>(undefined, {typedInput: true});
const isMembers = createValidateFn<Members>(undefined, {typedInput: true});
const isPairs = createValidateFn<Pairs>(undefined, {typedInput: true});
`+uniqueItemsRun, `false true false true true`)
}

func TestBuild_UniqueItemsCompileStatically_ReflectionForm(t *testing.T) {
	assertShippedPackageBuilds(t, uniqueItemsPrelude+`const isItems = createValidateFn(items, {typedInput: true});
const isMembers = createValidateFn(members, {typedInput: true});
const isPairs = createValidateFn(pairs, {typedInput: true});
`+uniqueItemsRun, `false true false true true`)
}

// assertPlainValidatorFails expects the plain validator's dynamic-tier error at its call, with the typedInput hint.
func assertPlainValidatorFails(t *testing.T, source, callNeedle string) {
	t.Helper()
	binary := realScriptc(t)
	dir, diags := buildStrict(t, binary, source)
	want := filepath.Join(dir, "src", "index.ts")
	for _, diag := range diags {
		if diag.Code == diagnostics.CodeScriptcGeneratedCodeError && diag.Site.FilePath == want && diag.Site.StartLine == lineOf(t, source, callNeedle) {
			if !strings.Contains(text(diag), "{typedInput: true}") {
				t.Errorf("the error at the call must name {typedInput: true}: %s", text(diag))
			}
			return
		}
	}
	t.Fatalf("want %s at the %q call, got:\n%v", diagnostics.CodeScriptcGeneratedCodeError, callNeedle, diags)
}

func TestBuild_PlainValidatorFailsAtCall_StaticForm(t *testing.T) {
	assertPlainValidatorFails(t, `import {createValidateFn} from '@mionjs/run-types';
interface User { id: number; name: string }
const isUser = createValidateFn<User>();
console.log(isUser(JSON.parse('{"id":1,"name":"Ada"}')));
`, "createValidateFn<User>()")
}

func TestBuild_PlainValidatorFailsAtCall_ReflectionForm(t *testing.T) {
	assertPlainValidatorFails(t, `import {createValidateFn} from '@mionjs/run-types';
interface User { id: number; name: string }
const sample: User = {id: 1, name: 'Ada'};
const isUser = createValidateFn(sample);
console.log(isUser(JSON.parse('{"id":1,"name":"Ada"}')));
`, "createValidateFn(sample)")
}

// typedLocalsPrelude declares types whose generated code hoists a fn taking a Map entry, a union's object payload or a
// Map value: each local is typed, so every fn builds static-only.
const typedLocalsPrelude = `import {createJsonDecoderFn, createJsonEncoderFn, createJsonParseFn, createValidateFn, createGetValidationErrorsFn} from '@mionjs/run-types';
interface Item { id: number; at: Date }
interface A { kind: 'a'; at: Date; m: Map<string, {x: bigint}> }
interface B { kind: 'b'; n: number; s: Set<{d: Date}> }
type Pairs = Map<string, Item>;
type Shape = A | B | number;
type Big = Map<string, bigint[]>;
const pairs: Pairs = new Map([['a', {id: 1, at: new Date(0)}]]);
const shape = {kind: 'a', at: new Date(0), m: new Map([['k', {x: 2n}]])} as Shape;
const big: Big = new Map([['a', [1n]]]);
const pairsJson = '[["a",{"id":1,"at":"1970-01-01T00:00:00.000Z"}]]';
`

const typedLocalsRun = `const decoded = decodePairs(pairsJson);
const parsed = parseShape(encodeShape(shape)!);
const x = typeof parsed === 'object' && parsed.kind === 'a' ? parsed.m.get('k')!.x : 0n;
console.log(decoded.get('a')!.id, parsePairs(pairsJson).size, String(x), isBig(big), bigErrors(big).length);
`

func TestBuild_TypedLocalsCompileStatically_StaticForm(t *testing.T) {
	assertShippedPackageBuilds(t, typedLocalsPrelude+`const decodePairs = createJsonDecoderFn<Pairs>();
const parsePairs = createJsonParseFn<Pairs>();
const encodeShape = createJsonEncoderFn<Shape>();
const parseShape = createJsonParseFn<Shape>();
const isBig = createValidateFn<Big>(undefined, {typedInput: true});
const bigErrors = createGetValidationErrorsFn<Big>(undefined, {typedInput: true});
`+typedLocalsRun, `1 1 2 true 0`)
}

func TestBuild_TypedLocalsCompileStatically_ReflectionForm(t *testing.T) {
	assertShippedPackageBuilds(t, typedLocalsPrelude+`const decodePairs = createJsonDecoderFn(pairs);
const parsePairs = createJsonParseFn(pairs);
const encodeShape = createJsonEncoderFn(shape);
const parseShape = createJsonParseFn(shape);
const isBig = createValidateFn(big, {typedInput: true});
const bigErrors = createGetValidationErrorsFn(big, {typedInput: true});
`+typedLocalsRun, `1 1 2 true 0`)
}
