---
type: fix
spec: guidelines
size: medium
status: ready
created: 2027-01-01
---

# Generated TypeScript of some types with two key rules does not compile

## Size

`medium`: the typed output and the converter print key rules in one place each.

## Order

After the breaking release, with the other todos on generated TypeScript (owner, 2026-12-31).

## Intent

Generated TypeScript always compiles (owner, 2026-12-31).

## Context

Found while building the text key rules, 2027-01-01, from the code: run each on `main` first.

| #   | type                                                    | where          | problem                                             |
| --- | ------------------------------------------------------- | -------------- | --------------------------------------------------- |
| 1   | `{1: Date; [k: Age]: number}`, `Age` a branded number   | typed output   | the field does not fit the printed `number` key     |
| 2   | `{ab: string; [k: Uppercase<string>]: Date}`            | typed output   | same, with the text key                             |
| 3   | `Record<number, Date> & Record<string, bigint>`         | typed output   | the number value does not fit the text one          |
| 4   | `{[k: Uppercase<string>]: number; [k: string]: number}` | `mion convert` | `[key: string]` twice, and the builders' id differs |

## Direction

Typed output prints each key once and widens its value (`widenedIndexTexts` in `pkg/typeprint/shape.go`): rows 1 to 3
need the same widening for a number key. Row 4 prints the key as written. The implementer plans the details.

## Docs

None.

## Done when

- Each row compiles with `tsc`, and row 4 keeps its id both ways, with a test that fails on `main`.
- Other types print as before.
- The simplify-comments pass ran on every touched source file, as its own commit.
