---
type: chore
spec: guidelines
size: complex
status: blocked
created: 2026-12-17
---

# Family tag string checks become family options

## Size

`complex`: one area (`cachegen/typefunctions`), but it changes how the bare probe walkers are built and grows
`FamilyOptions`, a shared abstraction, with generated output byte-identical. The owner sees both in the plan.

## Intent

Some code picks behaviour by comparing the family's short name (`w.FamilyTag == "pjs"`), not by reading an
option. Move those choices onto `FamilyOptions`, so a family's behaviour is read from its options in one place, as
part 3b of the umbrella "Visitor (the giant switch): one pattern for every type walk" does for the emitter type
tests.

Blocked until that part 3b has merged: it adds `FamilyOptions` (`tf/families.go`), `Emitter.FamilyOptions()` and
the `Walker.options` copy made in `NewWalker`.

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
