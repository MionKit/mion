---
type: feature
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-18
---

# scriptc: strip format brands and metadata from user code before scriptc compiles it

## Size

complex: a new rewrite stage in the Go resolver and batch compile, plus the run-types package (the scriptc-only
collection brand goes), the scriptc suites script and the scriptc guide.

Final: complex. A new Go package (the strip rule), wired into batch compile and the transform, an internal env var,
a fuzz test, suite pins and the guide. The scriptc-only collection brand stayed (see What shipped).

## Problem

`mion compile --target scriptc` writes the user's sources as `.ts` into `outDir` and hands them to scriptc. Generated
code already holds no brands, but the user's own code keeps every format brand and metadata type as written, and
scriptc 0.5.1 cannot compile several of them:

```ts
interface User { email: TF.Email; weight: number & {unit?: ['kg']}; tags: TF.FormattedArray<string[], {minItems: 1}> }
const u: User = {...};
// scriptc: SC2009 "member 'email' has type 'Email<{}>', which does not compile"
// scriptc: SC2009 "member 'tags' has type 'FormattedArray<string[], {minItems: 1}>', which does not compile"
```

Brands and metadata are type-level only. Their values live in the run types cache, which the scan reads before any
rewrite. So the code scriptc compiles can drop them:

```ts
interface User { email: string; weight: number; tags: string[] }
```

The owner's goal: "no generated code or consumer code will have any metadata" when it reaches scriptc, without
waiting on scriptc releases.

## Context

**Owner decisions:**

- Strip in the user's code, for both primitives and collections, before scriptc compiles it. Do not wait for
  scriptc fixes: the bugs may take long to fix, and one is not even reported upstream yet.
- Scope: `--target scriptc` only. A Node build with `emitMode: 'ts'` keeps the user's brands as written.
- The two cleanups this unblocks ship in the same PR (below).
- `mockSamples` stays a literal tuple in the library's format types: the resolver reads the sample values from that
  type, and `string[]` would erase them.
- Brand and metadata types in the library stay as they are. No second scriptc-only spelling of them.

**How a scriptc build works today:**

1. Pass 1 loads the original program, type-checks it (the user's real TypeScript errors), scans every marker site
   and generates the cache modules. Type ids come from the original types, brands included.
2. The transform rewrites only files with marker sites: it injects cache entry imports and arguments
   (`createValidateFn<User>(undefined, undefined, __rt_Eq2V_x)`) as a list of source range replacements, with a
   source map back to the original.
3. Every project source under `rootDir` is written to `outDir`: rewritten text, or the original text unchanged.
4. scriptc builds the entry with `--strict --tier static-only`. Each scriptc error is mapped back through the source
   map to the code the user wrote.

**What counts as metadata** (the resolver's rule, at intersection collapse): in an intersection with a primitive,
literal or built-in class base (`Date`, `URL`, Temporal, `Set`, `Map`, arrays), every object member is metadata:

- a format brand: recognised by its symbol-keyed members, never by name. It becomes the run type's format
  annotation.
- the opt-in nominal brand: dropped from the id.
- anything else: user metadata (`{unit?: ['kg']}`), kept on the run type as type metadata.

Collection formats (`TF.FormattedArray` / `Set` / `Map` / `Object`) are the base intersected with a collection
brand. An object×object intersection is a plain merge, not metadata.

**Probes** (scriptc 0.5.1, demo project, `scriptc build --strict --tier static-only` on the compile output):

- Unchanged user code with `TF.Email` and `TF.FormattedArray`: SC2009 on both. No binary.
- The same output with only the user file sanitized by hand: it builds, and the binary validates correctly (a bad
  email is rejected). The only finding left is SC6107 on the untyped validator input, a separate known gap.
- Sanitized user code plus the library's real collection brand (the scriptc-only plain copy swapped out): it
  builds. A `TF.FormattedArray` left in user code fails. So the scriptc-only `#collection-brand` import exists only
  because user code spells collection formats. Wrong: value-first builders infer one too (What shipped).
- An unused `import type * as TF` left in sanitized code: fine. The transform never touches imports.
- Value-first builders return branded types (`RT.array(TF.number(), {uniqueItems: true})` is
  `RunType<FormattedArrayFrom<...>>`), so an inferred value can carry a brand the transform cannot reach. For
  collections the `#collection-brand` import condition still covers it.

**Rejected options:**

- Print replacement types from the run type, or import the generated `T_<id>` into user code: loses the user's own
  type names and class identity, and adds generated imports to user files.
- A scriptc-condition plain copy of the format types, like `#collection-brand`: two files to keep in step (owner
  dislikes it), and inline user metadata (`number & {...}`) is not covered.
- Wrap user types in `StripRunTypeMeta<T>`: scriptc cannot evaluate a mapped or conditional type statically.
- Strip in every TS emit: owner chose scriptc only.

**Related work:** the work that makes emitted `T_` types plain for good is independent of this one, in either
order. If it lands first, its note that hand-written code still hits the tuple-branded string bug becomes false
here, and this PR removes that guide row.

## Blockers

None open. Each checked:

- **Ids must not change.** The scan, the type ids and the cache modules all come from pass 1 on the original
  program. Stripping only touches the text written to `outDir`. Pinned by a test (below).
- **Files with no marker are not rewritten today.** Under scriptc, the transform's file set widens to every
  project source that has something to strip (a `types.ts` holding only interfaces).
- **One rewrite, one source map.** The strip replacements join the same replacement list the transform already
  applies, so scriptc errors inside a rewritten type still map back to the original file. A second rewrite pass
  would need a second map to compose: rejected.
- **Overlapping edits.** Nested brands (`TF.FormattedSet<Set<TF.Lowercase>, P>`) give one replacement at the
  outermost node, whose text is built from its sanitized children. Marker injections sit at call argument lists,
  never inside a type node, so they never overlap.
- **Type checks differ after stripping.** Stripping only widens types (a brand gone, a nominal brand gone), so code
  that type-checked still assigns. Type-level code that branches on a brand (`T extends TF.Email ? ...`) may pick
  another branch under scriptc's own check. There is no run time effect, and the user's real type check already
  ran on the original. Any scriptc error is reported at the user's code as today.
- **The library under the scriptc suites.** The suites compile run-types' own `src/` as a project source, so it is
  sanitized too. Library definitions whose base is a type parameter (`Base & FormatBrand<...>`) are generic, not a
  use, and stay. Concrete presets (`type Email<P> = PresetFormat<...>`) become their base, which is what downstream
  code should see under scriptc anyway.
- **Docs and registry.** Bug 2 (tuple-branded strings) and bug 6 (branded collections) can no longer be hit
  through `mion compile`. Their registry entries stay (repro and upstream report) but lose their guide rows and the
  collection brand site.

## Design

**End state:**

- **The strip rule**, one function in the resolver used by the transform. It reads the original program with the
  checker and reuses the resolver's own metadata recognition (the intersection collapse split and the format brand
  check), so "what the resolver calls metadata" and "what scriptc never sees" cannot drift. Never a list of names.
  For each type node in a project source:
  - A reference whose target is a format or metadata type declared outside the project (`TF.Email`,
    `TF.String<P>`, `TFT.PlainDate<P>`, `TF.FormattedArray<B, P>`) becomes its base. For a collection format, the
    base is its base type argument, itself sanitized (`TF.FormattedSet<Set<TF.Lowercase>, P>` becomes
    `Set<string>`). For a primitive or built-in class format, it is the base's own spelling (`string`, `number`,
    `bigint`, `Date`, `URL`, `Temporal.PlainDate`).
  - An intersection written in source that collapses to base plus metadata becomes the sanitized base alone
    (`number & {unit?: ['kg']}` becomes `number`, `(string & {__tag?: 1})[]` becomes `string[]`).
  - A reference to a project alias stays a reference. The alias's own declaration is rewritten by the two rules
    above (`type UserId = TF.String<{maxLength: 9}, 'UserId'>` becomes `type UserId = string`, and `UserId` stays
    everywhere it is used).
  - Left alone: object×object intersections, generic definitions whose base is a type parameter, and every value
    expression.
- **Every type position counts:** interface and type literal members, class properties and constructor parameter
  properties, function parameters and returns, type arguments (marker calls and library generics such as a
  standard schema of `TF.Email`), `as` / `satisfies`, generic constraints, aliases.
- **Where it runs:** the transform request adds the strip replacements when the target profile builds native
  (`--target scriptc`). It is a target feature, not a scriptc workaround: no registry capability, so no scriptc
  release turns it off. The batch compile asks the transform for every project source that has a strip or a
  marker site.
- **Unchanged:** Node and every non-scriptc emit (byte-identical), the bundler plugin, the cache, type ids, the
  generated modules.

**Cleanups in the same PR:**

- Delete the scriptc-only `#collection-brand` import (its two files and its `imports` entry). The collection
  formats use the brand directly on every target. The suites script stops swapping in the scriptc condition for it.
- Add the strict-lane case typed with formats in the test's own code (below). Drop every skip, pin and
  `noCompileReason` that cites the tuple-branded string bug, branded formats (SC2009 / SC2008 on a brand) or the
  branded collection bug, and lower each count to what still holds. A row that still fails for another reason
  keeps its count with the true reason.
- Close the two blocked todos this finishes: the collection brand one (stage 2 done here; owner already picked the
  metadata encoding) and the typed `TF.Email` test values one. Move each to `docs/done/` with a line naming this PR,
  or trim it to what is left (the upstream reports).

**Stages**, each leaving the tree green:

1. The strip rule with its Go tests, not wired in.
2. Wired into the transform under scriptc: the file set widens, and the strip replacements join the marker edits.
3. The strict-lane case and the suite pins: drop what now builds.
4. Delete `#collection-brand`, update the registry entries, the guide and the two closed todos.

## Tests

- **Go unit, strip rule:** one case per shape: every format family (from the format family list, so a new family
  fails the test until it has a row), the nominal brand, user metadata on a primitive, literal union and array
  element, each collection format with a format inside its base, a project alias and a generic project alias, and
  every type position above. Pins for what stays: object×object, a type-parameter base, value code, imports.
- **Go, batch compile:** under `--target scriptc` the written `outDir` file holds no brand and no metadata, and a
  brand-only file with no marker is written sanitized. Node `emitMode: 'ts'` output is byte-identical to today.
  Generated modules and type ids are identical with and without the strip.
- **Marker API:** a branded `T` through both `getRunTypeId<T>()` and `getRunTypeId(value)` gets the same id before
  and after the strip, and the rewritten call still carries it. The strip runs only in batch compile, never in the
  bundler plugin, so the JS plugin test is a pin that its output did not change.
- **Source map:** a scriptc error inside a rewritten type maps back to the user's original line.
- **End to end, strict lane** (`--strict --tier static-only`): a feature test whose own code is typed with
  `TF.Email`, `TF.Email[]`, a `TF.FormattedArray`, `FormattedSet` and `FormattedMap`, and user metadata. It builds
  and runs encode, decode, parse and validate on both the static `<T>()` and reflection (value) forms.

## Fuzzing

Yes. Oracle: for each shape from the existing fuzz type generator, wrapped in brands and metadata, the sanitized
text type-checks and its plain data-only print equals the original type's plain data-only print. The plain `T_`
printer is the trusted source.

## Docs

The scriptc guide (`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`):

- Existing section "Generated Typed Output": one line saying `mion compile --target scriptc` writes your sources
  with format brands and metadata stripped (`TF.Email` becomes `string`), while validation and ids are unchanged.
- Existing section "Generated Typed Output", strict-build list: drop the `TypeFormat` brands line.
- Existing section "Compiler Limits": drop the "Branded formats" row, or keep only what still fails.
- Existing section "Waiting on scriptc Fixes": drop the tuple-branded string row and the `TF.Formatted*` params row.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- Packages outside `rootDir` that scriptc compiles from their own source (a sibling package with branded types):
  not written by `mion compile`, so not sanitized. They keep scriptc's own error.
- The untyped validator input (SC6107 on `v: any`): its own work.
- Node and the bundler plugin: no change.

## Done when

- A `--target scriptc` build of code typed with format brands, collection formats and user metadata passes
  `--strict --tier static-only` and runs correctly. No brand or metadata reaches scriptc from user or generated code.
- Type ids, cache modules and every non-scriptc output are byte-identical to before.
- `#collection-brand` is gone. Every skip, pin and count citing a branded format is removed or lowered. The two
  blocked todos are closed or trimmed.
- Registry entries for the two bugs keep their repros, with no guide row or stale site. The guide matches.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## What shipped

Approved with changes on 2026-12-18. Differences from the design above, each decided during the build:

- **Where it runs:** `--target scriptc`, plus the internal env var `MION_STRIP_METADATA=1` for a Node `emitMode: 'ts'`
  build. The suites script sets it in both lanes. With the env var unset, Node output is byte-identical.
- **Bases printed by name:** a primitive or literal base prints as itself, a builtin class base by its global name
  (`TF.Date` → `Date`, `TF.Url` → `URL`, `TFT.PlainDate` → `Temporal.PlainDate`, `RegExp`). A base that would need an
  import stays as written: a package's own alias of a format used by name, a `Map` or `Set` base not written at the
  use site. The guide says so.
- **What is metadata** comes from `typeid.SplitMetadata`, which reuses the collapse passes' base checks (one shared
  `typeid.IsBuiltinClassMember`). User metadata on a class or array base (`Date & {unit?: ['kg']}`,
  `string[] & {x?: 1}`) is stripped to the base, while the collapse merges it into an object literal. Pinned by a
  test: the stripped type is what scriptc can build, the validator still checks the original.
- **Edits, not one text per node:** the strip writes small edits around each kept node. Only kept nodes spelled out
  of source order (a package alias's union) take one edit for the whole node.
  The rewrite refuses a multi-line edit, and this keeps the source map exact inside kept types.
- **Inferred brands stay:** a type inferred from a value-first builder is never written in user code, so the
  strip cannot reach it. `email()` is `RunType<PresetFormat<'email', ...>>`, and its tuple-param brand still meets
  registry bug 2 when user code names that type. The strip does reach an indexed access or `typeof` on a package
  declaration (`LibUser['email']` becomes `string`).
- **Mixed arms stay as written:** `(string | {a: number}) & {x?: number}` is metadata on the string arm and a
  property on the object arm (TypeScript and the cache both split it per arm). Unknown metadata there is left as
  written; scriptc reports it if it cannot build it. Run-types marker brands (`InjectBatchId`) are known metadata
  and strip from every arm. An object extended with `&` beside a primitive
  (`string | ({a: number} & {x?: number})`) is its own arm and strips fine.
- **Overlap:** a strip edit fully inside another rewrite (an override's pure function) is dropped; a partial overlap
  is an internal error.
- **`#collection-brand` stays.** A value-first builder's type is inferred from the package, never written in user
  code: `createValidateFn(RT.array(TF.number(), {uniqueItems: true}))` is `RunType<FormattedArrayFrom<...>>`, which
  scriptc still refuses (SC2009). The import condition is the only fix for it, so registry bug 6 keeps its sites and
  guide row. Bug 2 loses both: user code no longer reaches it through `mion compile`.
- **Suites:** the strict lane builds `TF.Email`, `TF.Email[]`, the three collection formats, `TF.Date` and user
  metadata on both forms (`TF.Url` stays out: `globalThis.URL` is a separate scriptc limit). Dropped: the
  format-serialization/Realworld skips, the parse/Atomic URL pin, the features/brand no-run pins, the StringFormat and
  DateTime shard splits, and the guide's branded formats rows. jsonSchemaDocSuite and standardSchemaSuite now build
  past the brands and keep their counts with the true reason (`Object.values` over the case groups, `RangeError`).
- **Fuzzing:** `TestFuzz_StripMeansThePlainType` draws branded types with their plain twins; the stripped file must
  type-check and each declaration be identical to its twin (checker identity, not the data-only printer).
