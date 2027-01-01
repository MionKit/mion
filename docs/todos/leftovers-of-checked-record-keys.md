---
type: fix
spec: guidelines
size: medium
status: ready
created: 2027-01-01
---

# Four small gaps next to the checked record keys

## Size

`medium`: four small fixes in three places, none changes the JSON format.

## Order

After `branded-templates-inside-other-types`. Row 1 changes what parse accepts, so it is best in the one breaking
release.

## Intent

The type decides, and every function follows it exactly (owner, 2026-12-31).

## Context

Found while building the record key formats, 2027-01-01, not built there:

| #   | type                                                                            | today                                                         | right                             |
| --- | ------------------------------------------------------------------------------- | ------------------------------------------------------------- | --------------------------------- |
| 1   | a `patternProperties` key beside a template record key                          | parse refuses a key that validate accepts                     | both accept it                    |
| 2   | `Record<string & {__brand: 'Code'}, number>`, `mion convert` to builders        | `Record<string, number>`, the brand is gone                   | the brand is kept, as the id      |
| 3   | ``Record<`id-${string}` & TF.String<{maxLength: 6}>, number>``                  | mock throws "Cannot mock this type: its rules cannot be read" | a key that fits both rules        |
| 4   | `{[k: TF.Email]: Date; [k: TF.UUIDv4]: bigint}`, native or generated TypeScript | does not build: both keys are printed as `[k: string]`        | one `[k: string]: Date \| bigint` |

- Row 2: the key format was kept in the same change, at `recordKeyText` in `pkg/convert/printbuilder.go`.
- Row 3 is the record key side of `template-joined-to-a-string-format`. Build it there if that one comes first.

## Direction

One commit each. The implementer plans the details.

## Docs

None.

## Done when

- Each row gives its "right" column, through both call shapes, with a test that fails on `main`.
- The simplify-comments pass ran on every touched source file, as its own commit.
