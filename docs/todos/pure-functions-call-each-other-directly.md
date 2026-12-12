---
type: feature
spec: full-plan
status: ready
created: 2026-12-12
---

# A pure function calls another pure function by importing it

## Problem

To reuse one pure function inside another, an author imports an id and writes
`const toSlug = utl.getPureFn(slugify) as (input: string) => string;` inside a factory.
That needs the factory form, a `utl` parameter and a hand cast. The direct form cannot do it at all
(`extractDeps` runs only for the factory form, `ts-go-runtypes/pkg/cachegen/purefunctions/walker.go:450-483`).

Wanted:

```ts
import {slugify} from './slug.js';
export const slugList = registerPureFn((values: string[]) => values.map(slugify));
```

Only another registered pure function may be read this way. Any other outer name still fails the build.

Chosen design: the registrar returns the function (not an id string). Only that gives the wanted syntax,
because `values.map(slugify)` needs `slugify` typed as a function. Its run-time value must be a real
function too: the built-in bodies that a native build compiles from `src` call sibling bindings directly,
and the native compiler checks a value against its type at run time.

The stored body does not change shape. The build adds one first line per pure function the body reads
(`const slugify = utl.getPureFn('<id>');`), so the text sent to browsers still finds its dependency by id.

## Plan

Go paths below are under `ts-go-runtypes/pkg/`.

### 1. Probes first (needs a host with scriptc and clang)

Write two tiny programs, run each in node and in scriptc.

- P1, type: a real function held as `F & {readonly __rtRegisteredPureFnBrand?: ID}`, returned through
  `unknown` from a generic function declaration, then called and passed to `Array.map`.
- P2, wrapper: `(...args: unknown[]) => target(...args)` cast through `unknown` to a fixed signature,
  called from top-level code and from inside another closure.

Stop rules:

- P1 fails: stop. Fallback "typed ids": keep the id return, type it `PureFnId<ID, F>` so
  `utl.getPureFn(slugify)` needs no cast. No call syntax, no direct-form dependencies. Rewrite this spec
  first.
- P2 fails: use "eager return" in step 2. The rest of the plan is unchanged.

### 2. Registrar returns the function (`packages/run-types/src/runtypes/pureFn.ts`)

- Replace `PureFnId` (`:21`) with
  `export type RegisteredPureFn<F, ID extends string = string> = F & {readonly __rtRegisteredPureFnBrand?: ID};`
- Return types (`:88-91`, `:99-102`): factory form `RegisteredPureFn<ReturnType<F>, ID>`, direct form
  `RegisteredPureFn<F, ID>`. The `.d.ts` still carries the literal id, now inside the brand.
- `registerCore` (`:37-82`) returns `unknown`:
  - `arg == null` (`:42`): one shared function that throws "this pure function has no body here".
    The emptied built-in call stays id-free, so bundle size does not grow.
  - every other lane: `lazyPureFn(id)`, a closure that looks the function up by id on first call and
    forwards.
  - "eager return" fallback: return the built function. Cost: every factory runs at import.
- Add `getPureFnId(fn): string | undefined`, backed by a module-level map filled in `lazyPureFn`.
  No property on the function, no `Object.defineProperty`.
- Export `RegisteredPureFn` and `getPureFnId` from `packages/run-types/src/runtime/index.ts:9`.

### 3. Marker kind (`compiler/marker/marker.go`)

- Replace `KindPureFnId` (`:67-70`), `DefaultPureFnIdName` (`:98`), `BrandPureFnId` (`:141`) and the spec
  row (`:158`) with `KindRegisteredPureFn`, `"RegisteredPureFn"`, `"__rtRegisteredPureFnBrand"`.
- Export a reader for the brand's type built on `trustedBrandType` (`:362-375`, it already drops the
  `undefined` of an optional brand).

### 4. One walk finds captures and dependencies (`cachegen/purefunctions/purity.go`, `deps.go`)

- `checkPurity(sourceFile, fnNode, resolve)` replaces the `exempt` ranges (`purity.go:32-46`).
  In the identifier arm, just before `CodePurityClosure` (`:129-136`), call `resolve(node)`.
  True means the name is a pure function: no diagnostic.
- `deps.go` keeps one resolver, `ctx.pureFnRefOf(identifier)`, in this order:
  1. `const` in a source file whose initializer is a registrar call: `registrationIDOfBinding`
     (`:260-290`), unchanged. A cycle reports `purefn-dependency-cycle` and counts as handled.
  2. `const` in a `.d.ts` whose type carries the brand: id from the brand literal
     (`stringLiteralOfType`, `:324-342`), else `PureFnBindings.BindingID` (`declaredBindingID`,
     `:296-312`).
  3. Branded `.d.ts` name from an unbuilt package (`unbuiltPackageOf`, `:139-158`):
     `purefn-package-not-built`, handled.
  4. Anything else: not handled, so `purefn-reads-outer-variable`.
- Delete from `deps.go`: `extractDeps`, `handleCall`, `calleeFirstParamIsCompTimeArgs`,
  `resolveDepArg` paths 1, 2 and the last resort, `resolveDeclLocal`, `buildFactoryLocalTable`,
  `maxTraceDepth`, `symbolTable`.

Cases, all decided by the checker's symbol:

| Case | Result |
| --- | --- |
| `import {slugify as s}` | works, the line binds `s` |
| re-export through a barrel | works, `ResolveImportAlias` (`compiler/comptimeargs/values.go:19`) follows it |
| passed as a value, `values.map(slugify)` | works, same as a call |
| inside a nested function, or in factory setup | works, the line sits at the factory top |
| local of the same name | the local wins, no dependency |
| `import * as text` then `text.slugify` | `purefn-reads-outer-variable` on `text` |
| `const alias = slugify`, a parameter, a `let` | `purefn-reads-outer-variable` |
| self reference | `purefn-dependency-cycle` |
| package that ships nothing | `purefn-package-not-built` |

### 5. Added lines and the `utl` parameter (`cachegen/purefunctions/walker.go:444-529`)

New order in `buildPureFnEntry`: params, purity walk (collects references), code, id, typed text.

- One line per local name, sorted by name, joined by `\n`, placed before the body text:
  `const slugify = utl.getPureFn('@acme/text:9Zt1bRm4cV');`
- Factory form: use the author's first parameter name. If there is none, add one.
- Direct form with dependencies: `ParamNames` becomes one name and the code is the lines plus
  `return <fn>;` (`pureFnCode`, `:420-432`). Without dependencies nothing changes.
- The added name is the first of `utl`, `utl_1`, … that no identifier in the function and no dependency
  name uses.
- A dependency name cannot clash with a factory local: a local of that name would have captured the
  reference.
- The id is still `IDFor(pkg, CodeHash(code))` (`:493`) over the text with the lines in it.
- Delete `lowerings` from `pureFnCode` callers and `typedLowerings` (`typedtext.go:75-82`).

### 6. Typed text (`cachegen/purefunctions/typedtext.go:85-108`)

```ts
const slugify = utl.getPureFn('@acme/text:9Zt1bRm4cV') as (input: string) => string;
```

- This is the shape the built-ins write by hand today, so it is the one known to compile natively.
- Signature text: each parameter's annotation rendered through the dependent's own `typeCopier.render`
  (`:122-127`). An untyped parameter is `any`. Return type: the annotation when written, else the
  printed type when `namesNothing` accepts it (`:281-291`), else `any`.
- Order: copied declarations, added lines, body.
- Types copied for a dependency's signature count toward the dependent's limit (`walker.go:510-513`).
- `TypedStripsToCode` (`:111-119`) must still hold.

### 7. Overrides and input mappers get the same ability

- One purity rule serves every `PureFunction<F>` parameter (`compiler/resolver/scan.go:564-574`), so
  every lane that ships a body must add the lines.
- `ExtractOverrideFn` (`cachegen/purefunctions/override.go:18-37`) builds through
  `buildPureFnEntry(wrap=true)` on the session's resolver. `compiler/resolver/overrides.go:85` passes
  `sess.pureFnFileCache`.
- Input mappers already use the registrar lane (`compiler/requestbatch/mappings.go:263-266`).
- `collectRpc` (`compiler/resolver/rpcgen.go:43-86`) reads only batch files, so a dependency in another
  file is stubbed. Take entries from `extractProgramPureFns` (`render.go:228-250`) and call
  `servePackagePureFns` before `AddMissingStubs` (`rpcgen.go:143`).

### 8. Lint path

`CheckPurity` (`cachegen/purefunctions/api.go:23-26`) calls `checkPurity` with the same resolver on its
throwaway context, as today. It returns the dependency diagnostics too, since no extractor reports them
for an override or a bare `PureFunction<F>` parameter.

### 9. One lookup family

- `packages/run-types/src/runtypes/rtUtils.ts:124-144`: `usePureFn`, `getPureFn`, `getCompiledPureFn`,
  `hasPureFn` take `string`.
- Delete `getPureFnByKey`, `hasPureFnByKey`, `getCompiledPureFnByKey` (`:149-163`) and move callers:
  `pureFn.ts:52,58`, `entryTuple.ts` (3), `packages/core/src/runtypes/inputMappers.ts`, `mionAdapter.ts`,
  `container/pre-publish-e2e/pure-fns/consumer/src/main.ts`.
- Go: drop `" as PureFnId"` at `cachegen/typefunctions/emitter.go:355`, `json_composite.go:326`,
  `override.go:79`. Drop `"PureFnId"` from `compiler/entrymodules/entrymodules.go:866`. Delete
  `isPureFnID` and its call (`compiler/resolver/scan.go:1546-1548`, `:1570-1578`).
- Reword `diagnostics/codes_marker.go:287,300`.

### 10. Built-ins

- Rewrite the 22 lookup lines in 16 factories to plain calls, under
  `packages/run-types/src`: `dateTime-pure-fns.ts:75-115,201-202`,
  `string-formats-pure-fns.ts:340-343,403-405,479,504`, `credit-card-pure-fns.ts:117,209`,
  `pure-fns-utils.ts:138,165,183`.
- Host calls at `credit-card-pure-fns.ts:242,249` become `cardNetworkRules()` and `luhnSum(body + '0')`.
  That file stays whole in dist.
- Run `pnpm miondevx core codegen builtinpurefns`: rewrites `purefnids/ids.generated.go` and
  `pure-fn-ids.generated.ts`.
- `scripts/core/hollow-builtin-purefns.mjs`: no logic change, fix the header comment (`:1-4`).

Id change, exactly: a function with no dependency keeps its id. A function with a dependency, direct or
through another, gets a new id. Every package artifact holding one must be rebuilt.

### 11. Diagnostics (`diagnostics/codes_purefn.go`)

- Delete `purefn-dependency-not-id` (`:23`, `:118-123`) and its re-export
  (`cachegen/purefunctions/api.go:59`).
- Reword `purefn-reads-outer-variable` summary and fix (`:102-107`): import a registered pure function
  by name and call it.
- Reword `purefn-not-registered` (`:114`), `purefn-dependency-cycle` (`:28`, `:68`, add: a function
  that calls itself names its inner function), `purefn-too-many-copied-types` (`:152`).
- No new code. Run `pnpm miondevx core codegen all`.

### 12. Defects in the same purity code, one commit and one test each

- (a) `async` with no `await` passes (`purity.go:93-98` reports only `await`). In the function arm
  (`:67`) report `purefn-uses-await` on an `async` function and `purefn-uses-yield` on a generator.
- (b) Method-like members open no scope and keep their return type. Add `KindMethodDeclaration`,
  `KindGetAccessor`, `KindSetAccessor`, `KindConstructor` to the function arms at `purity.go:67` and
  `striptypes.go:129`. A `class` is reported once as `purefn-forbidden-construct` and not descended
  into: `striptypes.go` has no arm for field types, modifiers or parameter properties, so its body
  would ship broken. Reword that code's title and summary (`codes_purefn.go:96-99`).
- (c) `cachegen/typefunctions/printclosure.go:11-12` names `validateFactoryPreambleLines`, which does
  not exist. Point the comment at the real place.
- (d) `addBodyDeclarations` (`purity.go:163-205`) puts block-scoped names in the function scope, so an
  outer read after an inner block of the same name is missed. With this change that is also a missed
  dependency. Open a scope per block, `for`, `catch` and `switch`.

## Tests

Go, `ts-go-runtypes/pkg/cachegen/purefunctions`:

- `deps_test.go`: rewrite. One test per row of the step 4 table, plus the `.d.ts` brand literal, the
  index fallback, unbuilt package, and exactly one diagnostic on a cycle name. Delete the lookup-method,
  local-const and string-literal tests.
- `walker_test.go`, `registration_test.go`: direct form with a dependency gets one param and the line;
  without one, id and code are byte-identical to today; the `utl` name avoids a clash.
- `typedtext_test.go`: typed line, copied signature type, limit counted, strip parity.
- `purity_test.go`: (a), (b), (d). New `TestPurity_EveryDeclarationKindHasARow`, modelled on
  `TestTypedCode_EveryReservedKindHasARow` (`typedtext_test.go:383`). Break one row, watch it fail.
- `striptypes_test.go`: method return type and type parameters stripped.

Go, elsewhere: `resolver/purefn_registration_test.go:21` and `pure_fn_dep_validation_test.go:28` (type
stubs), override test with a dependency, rpc test with a mapper dependency in another file,
`batchcompile/compile_declarations_test.go:67` (id still in the `.d.ts`),
`diagnostics/testdata/slots.json`.

JS:

- `packages/run-types/test/features/pureFn.test.ts` and `pureFnHelpers.ts`: the registrar returns a
  function that runs; `getPureFnId` matches the id shape; same-file and cross-file dependency by plain
  call; the emptied call returns a function that throws.
- `entryTuplePureFn.test.ts`, `entryTupleLiveFactoryFill.test.ts`, `creditCardLuhn.unit.test.ts`,
  `mockCreditCard.test.ts`, `test/third_party/*pure-fn*`: new names.
- `test/types/markerSlotTypes.test.ts`: pin the return type and that `ID` infers the literal.
- `packages/devtools/test`: `pure-fns-cache.test.ts`, `pure-fn-artifact.test.ts`,
  `hollow-builtin-purefns.test.ts`, `wrapper-zero-config.test.ts`, `compile-cli-mion.test.ts`,
  `compile-cli-ts.test.ts` (a direct-form pure function calling an imported one compiles and runs).
- `packages/core/test/runtypes/inputMappers.spec.ts`, `mionAdapter.spec.ts`,
  `packages/rpc-router/test/batches.spec.ts`: lookup names.
- scriptc suite `features/pureFn` (`scripts/core/scriptc-suites.mjs:244`) must stay at 0 skips.

These tests use the pure-function markers. Any new test that also calls `getRunTypeId` or a `createX`
covers both call shapes as paired tests.

## Docs

`container/website/content/02.runtypes/02.guide/09.pure-functions.md`:

- existing section "Registering a Pure Function": drop "composes another pure fn".
- existing section "Registering a Pure Function Without Setup": drop "nor another pure fn".
- existing section "Pure Function Rules": one sentence for the imported pure function, `async`, `class`.
- existing section "Copied Type Limit": a called pure function's types count.
- existing section "Reusing One Pure Function From Another": rewrite, import and call.
- existing section "Wrapping the Registrar in Your Own API": returns the function.
- existing section "Using Pure Functions From a Package": "importing one of its ids" wording.
- existing section "Looking Up a Pure Function at Runtime": one lookup family, plus `getPureFnId`.

Examples in `packages/private-examples/src/guide`: `pure-fn-compose.ts` (rewrite), `custom-pure-fn.ts:3`
and `pure-fn-wrapper.ts:12` (comments). Generated diagnostics catalog by codegen.
Refresh the client size if the shown number moves.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

Grow `TestFuzz_LoweringRoundTrip` (`cachegen/purefunctions/fuzz_ids_test.go:137`). Random bodies reach N
imported pure functions as a call, a value, in a nested function or in setup, with the existing noise.
Rules:

- the body parses as JavaScript (`parsesAsJS`, `:229`);
- one line per local name, each id quoted once, N dependencies recorded;
- strong rule: the purity walk over the emitted body reports no outer read.

Negative control: drop one added line and watch the last rule fail.

## Out of scope

- Cycles: two pure functions that call each other stay a build error.
- Namespace imports of pure functions.
- Classes inside a pure function.
- Calling an emptied built-in from host code.
- Any change to the entry layout or the `mion-pure-fns/` format.

## Done when

- The goal snippet builds in both forms, in `code` and `ts` emit modes, and runs.
- No author-facing lookup by id is left: one lookup family, `purefn-dependency-not-id` gone without a
  trace.
- A function with no dependency keeps its id, pinned by a test.
- Overrides and input mappers accept the same import, pinned by tests.
- Defects (a) to (d) are fixed, each with its own test.
- Go tests, `pnpm test`, `pnpm run lint`, `pnpm run check:builds`,
  `pnpm miondevx core codegen all --check` and the scriptc lane pass.
- the simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source
  file, each committed on its own

## Blockers checked

- **Can the registrar keep returning a string typed as a function?** No. The native compiler checks a
  value against its type at run time, and built-in bodies that are not rewritten would call a string.
- **Does an emptied built-in with no id break a consumer?** No. Built-in bindings are not exported from
  the package (`packages/run-types/src/index.ts:48`, `src/formats/index.ts:3-6` are side-effect imports
  only).
- **Does the client bundle grow?** Only by the wrapper code. The emptied call still drops the id
  (`scripts/core/hollow-builtin-purefns.mjs:223`).
- **Does the `.d.ts` still carry the id?** Expected yes: `ID` infers the same way, and it is pinned by
  `batchcompile/compile_declarations_test.go:67`.
- **Can Go read the id off an optional brand?** Yes, `trustedBrandType` (`marker.go:362-375`).
- **Is the typed line a new native shape?** No. Built-ins already ship `utl.getPureFn(id) as Fn`
  (`dateTime-pure-fns.ts:75`), and `features/pureFn` runs natively today (`scriptc-suites.mjs:244`).
- **Do mapper dependencies already ship?** No. `collectRpc` walks batch files only (`rpcgen.go:51-55`).
- **Do overrides report dependency problems today?** No. `ExtractOverrideFn` is quiet by design
  (`override.go:16-17`), and `CheckPurity` drops them (`api.go:17-19`).
- **Does the artifact format change?** No. A row is id, binding, file and typed text
  (`purefnindex/artifact.go:44-50`).
- **Defect (a):** real. No `async` check anywhere in `purefunctions` or `comptimeargs`.
- **Defect (b):** real, and wider than first thought. Object-literal methods have it too, and classes
  cannot be stripped (`striptypes.go:129`).
- **Defect (c):** real. The symbol appears only in that comment.

## Not settled here

The planning host had no built compiler and no native compiler, so nothing could be run. The planner was
also stopped before finishing its reading, so these are open, not guessed.

- P1 and P2: need a scriptc run.
- Whether a map keyed by a function compiles in scriptc (for `getPureFnId`).
- The compiler-shim names for the async flag, the generator star and "call signatures of a type".
- How `diagnostics.Dedupe` keys duplicates between the lint path and the extractor (seen only as a
  comment at `compiler/resolver/dispatch.go:32-33`).
- Where `'use strict'` is really emitted, for the comment fix in (c).
- Whether type-function fixtures or disk-cache tests hard-code built-in ids that will move.
- The measured client size change.
- The exact `.d.ts` text tsc prints for the new return type (alias or expanded).
- Type cost in the editor: not measured.
- Whether `ResolveLiteralString` follows the imported `…Id` constant when regenerating built-in ids (it
  decides if a stale id blocks the generator).
- `packages/devtools/src/lint` routing and any other consumer of the removed code beyond the files a
  search listed.
