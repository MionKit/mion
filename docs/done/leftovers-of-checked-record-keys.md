---
type: fix
spec: guidelines
size: complex
final-size: complex
status: ready
created: 2027-01-01
---

# Three small gaps next to the checked record keys

## Size

`complex`: three small fixes, none changes the JSON format. Parse accepts keys it refused.
Final: complex. Three commits, and row 1 covers number and text keys as well.

## Order

After `branded-templates-inside-other-types`. Row 1 changes what parse accepts, so it is best in the one breaking
release.

## Intent

The type decides, and every function follows it exactly (owner, 2026-12-31).

## Context

Found while building the record key formats, 2027-01-01, not built there:

| #   | type                                                                     | today                                                         | right                        |
| --- | ------------------------------------------------------------------------ | ------------------------------------------------------------- | ---------------------------- |
| 1   | a `patternProperties` key beside a template record key                   | parse refuses a key that validate accepts                     | both accept it               |
| 2   | `Record<string & {__brand: 'Code'}, number>`, `mion convert` to builders | `Record<string, number>`, the brand is gone                   | the brand is kept, as the id |
| 3   | ``Record<`id-${string}` & TF.String<{maxLength: 6}>, number>``           | mock throws "Cannot mock this type: its rules cannot be read" | a key that fits both rules   |

- Row 2: the key format was kept in the same change, at `recordKeyText` in `pkg/convert/printbuilder.go`.
- Row 3 is the record key side of `template-joined-to-a-string-format`. Build it there if that one comes first.

## Direction

One commit each. The implementer plans the details.

## Docs

None.

## Done when

- Each row gives its "right" column, through both call shapes, with a test that fails on `main`.
- The simplify-comments pass ran on every touched source file, as its own commit.

## Plan: record keys (approved 2027-01-01)

One plan for two todos: read it in `two-text-key-rules-in-one-object`, build order 3 to 5 and the sections Row 1 to Row 3.
