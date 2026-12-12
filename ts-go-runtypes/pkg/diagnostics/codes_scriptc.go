package diagnostics

// scriptc's own errors from `mion compile --target scriptc`, moved to the code the user wrote: never a second check.
// scriptc's warnings never fail its build and are not reported.
// Args carry scriptc's code and message (a grouped message split per function); `{hint}` is empty or starts with a space.
const (
	// CodeScriptcBuildError is a scriptc finding in a project source file.
	CodeScriptcBuildError = "scriptc-build-error"
	// CodeScriptcGeneratedCodeError is a scriptc finding in a module mion generated, reported at each call that runs it.
	CodeScriptcGeneratedCodeError = "scriptc-generated-code-error"
	// CodeScriptcBuildCrashed: scriptc printed no diagnostics envelope (a crash, an older version).
	CodeScriptcBuildCrashed = "scriptc-build-crashed"
	// CodeScriptcRuntimeError is a scriptc finding inside a `@mionjs/*` runtime file: a mion bug.
	CodeScriptcRuntimeError = "internal-scriptc-runtime-error"
	// CodeScriptcUnionNotDiscriminated: a union of several object members with no shared literal field keeps
	// its JSON functions on scriptc's dynamic tier. Args: [0] union type label.
	CodeScriptcUnionNotDiscriminated = "scriptc-union-not-discriminated"
	// CodeScriptcUnreachedGeneratedError is a scriptc finding in generated code no marker call reaches: a mion bug.
	CodeScriptcUnreachedGeneratedError = "internal-scriptc-unreached-generated-error"
)

func init() {
	Register(Definition{
		Code:     CodeScriptcBuildError,
		Family:   FamilyMarker,
		Level:    LevelError,
		Scope:    ScopeNotSource,
		Title:    "scriptc cannot build this code as typed native code",
		Headline: "scriptc {scriptcCode}: {message}{hint}",
		Summary:  "`mion compile --target scriptc` builds the native binary with `scriptc build --strict --tier static-only`, which refuses code that would run on scriptc's slower dynamic tier (values typed `any` or `unknown`, untyped functions), conversions that copy, and constructs scriptc cannot compile. This finding is in your own code: give the values a concrete type, or follow scriptc's hint.",
		Fix: `const user = JSON.parse(text) as User;
console.log(user.name);`,
	})
	Register(Definition{
		Code:     CodeScriptcGeneratedCodeError,
		Family:   FamilyMarker,
		Level:    LevelError,
		Scope:    ScopeNotSource,
		Title:    "scriptc cannot build the code mion generated for this call as typed native code",
		Headline: "scriptc {scriptcCode} in the `{function}` code mion generated for {type}, which this call runs: {message}{hint}",
		Summary:  "scriptc found this in a module under the generated `types/` folder, and the error is reported at every call whose function runs that module. A function taking `unknown` input runs on scriptc's dynamic tier: validate a value you already typed with `{typedInput: true}`, and read JSON with `createJsonParseFn<T>()` or `createJsonDecoderFn<T>()`, which parse straight into the typed shape. Other findings in generated code are gaps in mion's typed output.",
		Fix: `import {createJsonParseFn, createValidateFn} from '@mionjs/run-types';
export const parseUser = createJsonParseFn<{id: number; name: string}>();
export const isUser = createValidateFn<{id: number; name: string}>({typedInput: true});`,
	})
	Register(Definition{
		Code:     CodeScriptcBuildCrashed,
		Family:   FamilyMarker,
		Level:    LevelError,
		Scope:    ScopeNotSource,
		Title:    "scriptc stopped without reporting its diagnostics",
		Headline: "`scriptc build` stopped without printing its diagnostics (exit code {status}): {output}",
		Summary:  "mion asks scriptc for its findings as JSON (`--print diagnostics`). scriptc printed something else, so it crashed or is an older version without that output. The text above is what scriptc printed. Check the installed version (`scriptc --version`) against the one your mion release pins.",
	})
	Register(Definition{
		Code:     CodeScriptcRuntimeError,
		Family:   FamilyMarker,
		Level:    LevelError,
		Scope:    ScopeNotSource,
		Title:    "scriptc cannot build a mion runtime file",
		Headline: "Internal error: scriptc {scriptcCode} in mion's runtime file: {message}{hint}",
		Summary:  "scriptc refused code inside a `@mionjs/*` package, not in your project. This is a bug in mion: report it with the scriptc code and the file named in the error.",
	})
	Register(Definition{
		Code:     CodeScriptcUnionNotDiscriminated,
		Family:   FamilyRunType,
		Level:    LevelWarning,
		Scope:    ScopeGraph,
		Title:    "A union of objects without a discriminant runs slower under target 'scriptc'",
		Headline: "The objects in union `{type}` share no literal field that tells them apart, so its JSON functions run on scriptc's slower dynamic tier: add one, such as `kind: 'a'`.",
		Summary:  "Under `target: 'scriptc'` mion reads each object in a union through its own type, which scriptc compiles to fast native code. It picks the object by a discriminant: a required field every object member declares with a different literal value. Without one, the JSON form merges the objects into one record that no single member type describes, so these functions stay untyped and scriptc runs them on its dynamic tier. They still work. Add a literal field to each object to make them typed.",
		Fix: `import {createJsonEncoderFn} from '@mionjs/run-types';
type Shape = {kind: 'circle'; r: number; at: Date} | {kind: 'square'; side: number; at: Date};
export const encodeShape = createJsonEncoderFn<Shape>();`,
		Example: `import {createJsonEncoderFn} from '@mionjs/run-types';
type Shape = {r: number; at: Date} | {side: number; at: Date};
export const encodeShape = createJsonEncoderFn<Shape>();`,
		NestedExample: `import {createJsonEncoderFn} from '@mionjs/run-types';
type Shape = {r: number; at: Date} | {side: number; at: Date};
export const encodeDrawing = createJsonEncoderFn<{shape: Shape}>();`,
	})
	Register(Definition{
		Code:     CodeScriptcUnreachedGeneratedError,
		Family:   FamilyMarker,
		Level:    LevelError,
		Scope:    ScopeNotSource,
		Title:    "scriptc cannot build generated code that no call reaches",
		Headline: "Internal error: scriptc {scriptcCode} in the generated module `{module}`, which no call of yours reaches: {message}{hint}",
		Summary:  "scriptc refused code in a module under the generated `types/` folder, and mion found no marker call that runs it, so it cannot point at your code. This is a bug in mion: report it with the scriptc code and the module named in the error.",
	})
}
