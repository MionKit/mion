---
type: chore
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-17
---

# Family tag string checks become family options

## Size

`complex`: one area (`cachegen/typefunctions`), but it changes how the bare probe walkers are built and grows
`FamilyOptions`, a shared abstraction, with generated output byte-identical. The owner sees both in the plan.

Final: `complex`, as planned for `FamilyOptions`; the probe walkers did not change (owner's plan review).

## Intent

Some code picks behaviour by comparing the family's short name (`w.FamilyTag == "pjs"`), not by reading an
option. Move those choices onto `FamilyOptions`, so a family's behaviour is read from its options in one place, as
part 3b of the umbrella "Visitor (the giant switch): one pattern for every type walk" does for the emitter type
tests.

## Context

- Paths are relative to `ts-go-runtypes/pkg/`; `tf/` is `cachegen/typefunctions/`. Lines at HEAD `ab2f061`:
  confirm after part 3b.
- Owner decision (umbrella planning, 2026-12-17): fix these in their own follow-up todo, not in part 3b. This is
  that todo. No prior discussion of the answer itself.
- What the checks decide: mostly how loosely the generated TS is typed (a loose inner body with dynamic guards or
  for-in copies vs a typed one), plus a few wire choices:

  ```go
  // tf/walker.go:787, inside useLooseInner
  if w.FamilyTag == "pjs" || w.FamilyTag == "cj" { ... }
  ```

- The sites part 3b lists ("nine family-tag string checks"):
  - `tf/walker.go:787` (`pjs`, `cj`), `:794` (`ruk`, `ruks`, `rukr`), `:811` (`fmt`, readonly members),
    `:815` (`rjs`, `cjr`: restore root), all in `useLooseInner`;
  - `tf/walker.go:835` `typedEncode` (`pjs`, `cj`);
  - `tf/json_prepare_clone.go:542` `keyedWriteReorders` (`cj`);
  - `tf/typed_wire.go:62` (`cj`: a plain compact decode has no `C_<id>` to cast to).
- Close cousins to classify (each: move, or say why not): `tf/typed_delegate.go:25` (`settings.Tag == "rjs" ||
  "cjr"`, reads `FamilySettings`, not a walker); `parseFamilyTag` (`tf/parse_union_group.go:14`, the tag as an
  override-hash key, not a choice); tag-keyed tables (`familyWireForm` `tf/tsmark.go:386` over `compactWireTags`,
  `familyTypedWireDecode` through `operations.ByFamilyTag`), already one lookup per tag.
- Bare probe walkers carry `FamilyTag` but no `Emitter`, so they have no options today: `compactObjectUnion`,
  `typedUnionArmsRoot`, `typedUnionArmsDecodeRoot` (`tf/walker.go:839-865`) build
  `&Walker{..., FamilyTag: w.FamilyTag}`. Part 3b keeps them bare ("copying options into them is not this
  part's move"); a tag check reached from a probe needs the options copied in, or the probe must not need them.
- Part 3b's rule: a variant of the same output is an option field read inside a `case`, never a test on which
  family is running.

## Direction

- After part 3b, list every tag comparison in `tf/` (a grep for `FamilyTag ==`, `FamilyTag !=`, `Tag ==`) and
  sort each: a family fact (an option field), a lookup table that already is one, or a key that must stay a tag.
- For each family fact, name the option field and set it in that family's `FamilyOptions()` in `tf/families.go`.
- Decide how probes get the options (copy `w.options` with the tag, or pass the answer in) without changing what
  a probe reads today; the owner sees that choice in the plan review.
- Byte-identical gate from the umbrella on both tsconfigs.
- The implementer plans the details.

## Plan (approved 2026-12-18)

### Todo check (`846d198..c87ad40`, `tf/` and `compiler/`)

- Commits since the todo: parts 3b (#826) and 3c (#827) only. Every listed site still exists; lines moved:
  `useLooseInner` `walker.go:833` (`pjs`, `cj`), `:840` (`ruk*`), `:857` (`fmt`), `:861` (`rjs`, `cjr`); `typedEncode`
  `:881`; `keyedWriteReorders` `json_prepare_clone.go:537`; `typed_wire.go:61`; `typed_delegate.go:25`; probes
  `walker.go:884-911`.
- The "nine" count is short. Three more checks of the same kind: the `cloneTypeAnn` and `cloneObjectInitCast`
  switches (`json_prepare_clone.go:298,316`: `pjs`/`cj`, `ruk*`) and `createFnInContext`'s return type
  (`walker.go:1147`: `val`/`vst`/`vuk` → `boolean`, `verr`/`vest`/`veuk` → `any`). In scope; size unchanged.
- Part 3c added `FamilyOptions.typedWire`: `typedWireRestore` is set exactly for `rjs` and `cjr`, `typedWireParse`
  for every parse family.
- Production pairs a tag with its emitter in one place only (`module.go:604-606`, fed by `families.go:149`), so a
  walker's tag and options always agree.

### Changes

- `FamilyOptions.typedBody` (`typedBodyNone`, `typedBodyWire` for `pjs`/`cj`, `typedBodyValue` for `ruk*`,
  `typedBodyInPlace` for `fmt`). `useLooseInner` switches on it; `typedEncode` reads it; `cloneTypeAnn` and
  `cloneObjectInitCast` share one switch over it; `keyedWriteReorders` reads
  `typedBody == typedBodyWire` and the compact wire form.
- `rjs`/`cjr` checks (`useLooseInner`, `typedDelegateOptions`) read `typedWire == typedWireRestore`.
  `typedDelegateOptions` takes the family's options. `op.SupportsTypedWire` / `familyTypedWireDecode` stay: parse
  mutate has `typedWireParse` but no typed variant.
- `wireTypeRefOf` (`typed_wire.go:61`): among compact walkers (`cj`, `cjr`, `prc`, `prck`), "not `cj`" is
  `typedWire != 0`.
- The ctxFn return type is a `ctxFnResult` field on `tsSignature`, set on `sigValidateTyped` and `sigErrorsTyped`.
- Probes stay bare (no options): each predicate above is picked so a zero-option probe answers as today.

### Stays a tag (table or key)

- Tables keyed by tag, also read from cache keys or settings with no walker: `familySignatures` and
  `signatureForVariant` (`tsmark.go:174-210`), `looseLookupTags`, `errorCollectorTags`, `compactWireTags` /
  `familyWireForm` / `familyWireTypeRef`; `familyTypedWireDecode` (the operations registry's per-op answer).
- Keys: `parseFamilyTag` and its `"prs"` default, `overrideHashForTag(rt, "fmt")` (`noop_types.go:494`), the
  entry-to-entry tag matching in `module.go` (`adoptsFindingsOf`), JSON composite entry tags.

### Gate

Net product lines target at most +10. Byte-identical gate after each build commit; existing tests reach the code
through `NewWalker` (the one bare `cloneTypeAnn` table walker gets an emitter column).

## What shipped

As planned, with these differences:

- The ctxFn return type is `tsSignature.ctxFnAnn`, the whole annotation (`": boolean"`, `": any"`), so
  `createFnInContext` reads it with no empty-string branch.
- `TestWalker_UseLooseInner` builds a bare walker too: it takes `options` from a tag-to-emitter map in the test.
  `TestCloneTypeAnn_TypesRemoveUnknownKeysAccumulator` gets an emitter column. No expectation changed.
- What a zero-option probe reads, each equal to today's answer: `wireTypeRefOf` (`typedWire == 0`, as `cj`; the
  decode probe is typedInput, so the check is off either way); `cloneTypeAnn` (`typedBodyNone`, `""`; today the
  tag answer was wrapped in `tsAnn`, empty on an untyped probe); `keyedWriteReorders` (stops at `!w.Typed`);
  `useLooseInner` / `typedEncode` (not reached: a probe has no root type and does not dispatch).
- Break on purpose, one test fails each time: `typedBody` dropped from prepareForJsonClone, compactForJson,
  removeUnknownKeys or formatTransform; the restore check in `typedDelegateOptions` or `useLooseInner`; the
  `wireTypeRefOf` check; the compact half of `keyedWriteReorders`; `ctxFnAnn`.
- `cloneTypeAnn` takes the annotation's prefix (`": "` or `" as unknown as "`), so `cloneObjectInitCast` reuses its
  one switch.
- Line count: product code +62 / -57, net +5: the `typedBodyForm` enum and field (+12), less the folded clone
  annotation helpers and the ctxFn switch.

## Docs

None, because the change is internal to the code families and no agent doc names these checks. If
`ts-go-runtypes/AGENTS.md` names `FamilyOptions` after part 3b and its line needs a word, update it.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- No code in `tf/` picks behaviour by comparing a family tag, except keys the plan shows must stay tags.
- Probe walkers read the same answers as before.
- Generated output byte-identical on `tsconfig.json` and `tsconfig.fixedTuples.json`;
  `go -C ts-go-runtypes test ./pkg/... ./cmd/...` and `pnpm run lint` green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
