package resolver_test

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// deepType puts a function `level` levels below the root: `{l1: {l2: ... {f: () => void; n: number}}}`.
func deepType(level int) string {
	inner := "{f: () => void; n: number}"
	for i := level - 1; i >= 1; i-- {
		inner = fmt.Sprintf("{l%d: %s}", i, inner)
	}
	return inner
}

func diagsByLine(response protocol.Response, code string) map[int][]diagnostics.Diagnostic {
	byLine := map[int][]diagnostics.Diagnostic{}
	for _, diagnostic := range response.Diagnostics {
		if diagnostic.Code == code {
			byLine[diagnostic.Site.StartLine] = append(byLine[diagnostic.Site.StartLine], diagnostic)
		}
	}
	return byLine
}

// depthCalls are the call forms checked at each level; %[1]s is the type, depth is what the call asks for, 0 for a
// call that returns no DataOnly and so has no depth error.
var depthCalls = []struct {
	name, call string
	depth      int
}{
	{"static, default", "createValidateFn<%[1]s>()", 12},
	{"value, default", "createValidateFn(v as %[1]s)", 12},
	{"static, option", "createValidateFn<%[1]s, 14>(undefined, {dataOnlyDepth: 14})", 14},
	{"static, type argument alone", "createValidateFn<%[1]s, 14>()", 14},
	{"value, option", "createValidateFn(v as %[1]s, {dataOnlyDepth: 14})", 14},
	{"decoder, option", "createJsonDecoderFn<%[1]s, 13>(undefined, {dataOnlyDepth: 13, strategy: 'clone'})", 13},
	{"encoder, static", "createJsonEncoderFn<%[1]s>()", 0},
	{"encoder, value", "createJsonEncoderFn(v as %[1]s)", 0},
}

// The error fires at and past the depth whatever onlyDataTypes says; the option moves it, both call shapes. A call
// returning no DataOnly never gets it, and onlyDataTypes reports its non-data at every level.
func TestDataOnlyDepth_ExceededAtEveryLevel(t *testing.T) {
	for _, call := range depthCalls {
		for _, level := range []int{11, 12, 13, 14, 15} {
			source := "import {createValidateFn, createJsonDecoderFn, createJsonEncoderFn} from '@mionjs/run-types';\ndeclare const v: unknown;\n" +
				"export const fn = " + fmt.Sprintf(call.call, deepType(level)) + ";\n"
			for _, onlyDataTypes := range []bool{true, false} {
				response := scanOnlyData(t, source, onlyDataTypes)
				found := diagsByLine(response, diagnostics.CodeDataOnlyDepthExceeded)[3]
				past := call.depth > 0 && level >= call.depth
				if past != (len(found) == 1) || len(found) > 1 {
					t.Errorf("%s, f %d levels down, onlyDataTypes=%v: want past=%v, got %v", call.name, level, onlyDataTypes, past, found)
					continue
				}
				if past && (!strings.Contains(argsText(found[0]), fmt.Sprint(call.depth)) || !strings.Contains(argsText(found[0]), ".f` (a function)")) {
					t.Errorf("%s: message should name depth %d and the path, got %q", call.name, call.depth, argsText(found[0]))
				}
				inBudget := len(diagsByLine(response, diagnostics.CodeOnlyDataTypesNonData)[3]) == 1
				if inBudget != (onlyDataTypes && !past) {
					t.Errorf("%s, f %d levels down, onlyDataTypes=%v: data-only-types-non-data = %v", call.name, level, onlyDataTypes, inBudget)
				}
			}
		}
	}
}

// A recursive class with a method is checked at its first level only, however deep its values recurse.
func TestDataOnlyDepth_RecursiveClassNotReported(t *testing.T) {
	const source = `import {createValidateFn} from '@mionjs/run-types';
export class TreeNode { label = ''; children: TreeNode[] = []; parent?: TreeNode; walk(): void {} }
export const isTree = createValidateFn<TreeNode>();
declare const tree: TreeNode;
export const isTreeV = createValidateFn(tree, {dataOnlyDepth: 2});
`
	for _, onlyDataTypes := range []bool{true, false} {
		if found := diagsByLine(scanOnlyData(t, source, onlyDataTypes), diagnostics.CodeDataOnlyDepthExceeded); len(found) != 0 {
			t.Errorf("onlyDataTypes=%v: want no %s, got %v", onlyDataTypes, diagnostics.CodeDataOnlyDepthExceeded, found)
		}
	}
}

// outOfRangeLines checks that lines 2-4 each give one out-of-range error and nothing else does.
func outOfRangeLines(t *testing.T, source string) {
	t.Helper()
	byLine := diagsByLine(scanOnlyData(t, source, true), diagnostics.CodeDataOnlyDepthOutOfRange)
	for _, line := range []int{2, 3, 4} {
		if len(byLine[line]) != 1 {
			t.Errorf("line %d: want one %s, got %v", line, diagnostics.CodeDataOnlyDepthOutOfRange, byLine[line])
		}
	}
	if len(byLine) != 3 {
		t.Errorf("want exactly lines 2-4, got %v", byLine)
	}
}

// A depth outside 1 to 20 is its own error at the option.
func TestDataOnlyDepth_OutOfRange_Static(t *testing.T) {
	outOfRangeLines(t, `import {createValidateFn} from '@mionjs/run-types';
export const a = createValidateFn<{a: number}>(undefined, {dataOnlyDepth: 25} as never);
export const b = createValidateFn<{a: number}>(undefined, {dataOnlyDepth: 0} as never);
export const c = createValidateFn<{a: number}>(undefined, {dataOnlyDepth: 2.5} as never);
export const d = createValidateFn<{a: number}, 20>(undefined, {dataOnlyDepth: 20});
`)
}

func TestDataOnlyDepth_OutOfRange_Value(t *testing.T) {
	outOfRangeLines(t, `import {createValidateFn} from '@mionjs/run-types';
export const a = createValidateFn({a: 1}, {dataOnlyDepth: 25} as never);
export const b = createValidateFn({a: 1}, {dataOnlyDepth: 0} as never);
export const c = createValidateFn({a: 1}, {dataOnlyDepth: 2.5} as never);
export const d = createValidateFn({a: 1}, {dataOnlyDepth: 20});
`)
}

// sameModules checks the option is diagnostics only: the generated modules match the call without it.
func sameModules(t *testing.T, with, without string) {
	t.Helper()
	modules := scanOnlyData(t, with, false).EntryModules
	if len(modules) == 0 {
		t.Fatal("no generated modules")
	}
	if !maps.Equal(modules, scanOnlyData(t, without, false).EntryModules) {
		t.Error("generated modules differ with dataOnlyDepth set")
	}
}

func TestDataOnlyDepth_GeneratedCodeUnchanged_Static(t *testing.T) {
	sameModules(t, `import {createValidateFn, createParseFn} from '@mionjs/run-types';
export const isDeep = createValidateFn<{a: {b: () => void; n: number}}, 3>(undefined, {dataOnlyDepth: 3});
export const parse = createParseFn<{a: {b: () => void; n: number}}, 3>(undefined, {dataOnlyDepth: 3, strategy: 'clone'});
`, `import {createValidateFn, createParseFn} from '@mionjs/run-types';
export const isDeep = createValidateFn<{a: {b: () => void; n: number}}>(undefined);
export const parse = createParseFn<{a: {b: () => void; n: number}}>(undefined, {strategy: 'clone'});
`)
}

func TestDataOnlyDepth_GeneratedCodeUnchanged_Value(t *testing.T) {
	sameModules(t, `import {createValidateFn, createParseFn} from '@mionjs/run-types';
declare const v: {a: {b: () => void; n: number}};
export const isDeep = createValidateFn(v, {dataOnlyDepth: 3});
export const parse = createParseFn(v, {dataOnlyDepth: 3, strategy: 'clone'});
`, `import {createValidateFn, createParseFn} from '@mionjs/run-types';
declare const v: {a: {b: () => void; n: number}};
export const isDeep = createValidateFn(v);
export const parse = createParseFn(v, {strategy: 'clone'});
`)
}

// deepWith puts value 13 levels down: past the default depth.
func deepWith(value string) string {
	return strings.Replace(deepType(13), "{f: () => void; n: number}", "{v: "+value+"; n: number}", 1)
}

// pastDepthPlatformClass checks that a deep `Error` (kept by DataOnly at every depth) gives no depth error and a deep
// `ArrayBuffer` (stripped) does; lines 3 and 4 hold the two calls.
func pastDepthPlatformClass(t *testing.T, errorCall, bufferCall string) {
	t.Helper()
	source := "import {createValidateFn} from '@mionjs/run-types';\ndeclare const v: unknown;\n" +
		"export const e = " + fmt.Sprintf(errorCall, deepWith("Error")) + ";\n" +
		"export const b = " + fmt.Sprintf(bufferCall, deepWith("ArrayBuffer")) + ";\n"
	byLine := diagsByLine(scanOnlyData(t, source, false), diagnostics.CodeDataOnlyDepthExceeded)
	if len(byLine[3]) != 0 || len(byLine[4]) != 1 {
		t.Errorf("want no depth error for Error and one for ArrayBuffer, got %v", byLine)
	}
}

func TestDataOnlyDepth_PlatformClassNotPastDepth_Static(t *testing.T) {
	pastDepthPlatformClass(t, "createValidateFn<%[1]s>()", "createValidateFn<%[1]s>()")
}

func TestDataOnlyDepth_PlatformClassNotPastDepth_Value(t *testing.T) {
	pastDepthPlatformClass(t, "createValidateFn(v as %[1]s)", "createValidateFn(v as %[1]s)")
}
