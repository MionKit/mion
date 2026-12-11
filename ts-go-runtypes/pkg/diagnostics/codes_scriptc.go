package diagnostics

// Native build codes (scriptc-*): `mion compile --target scriptc` with an entry runs `scriptc build --strict --tier
// static-only` and reports each scriptc finding through one of these, at the code the user wrote. They are scriptc's
// own errors moved to a source location, never a second check: a finding scriptc reports as a warning keeps that level.
// Args carry scriptc's code, message and hint as it printed them; `{hint}` is empty or starts with a space: scriptc's hint, then mion's.
const (
	// CodeScriptcBuildError is a scriptc finding in a project source file.
	CodeScriptcBuildError = "scriptc-build-error"
	// CodeScriptcGeneratedCodeError is a scriptc finding in a module mion generated, reported at each call that runs it.
	CodeScriptcGeneratedCodeError = "scriptc-generated-code-error"
	// CodeScriptcBuildCrashed: scriptc printed no diagnostics envelope (a crash, an older version).
	CodeScriptcBuildCrashed = "scriptc-build-crashed"
	// CodeScriptcRuntimeError is a scriptc finding inside a `@mionjs/*` runtime file: a mion bug.
	CodeScriptcRuntimeError = "internal-scriptc-runtime-error"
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
}
