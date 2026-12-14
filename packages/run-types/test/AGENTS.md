# run-types tests: where a test goes

Read before adding a test file under `test/`. Pick the folder by what the test checks, not by the todo that adds it.

## `suites/<family>/`: a table that covers every node

- One folder per contract checked over every node kind: `validation/`, `serialization/`, `cloning/`, `parse/`, ...
- Layout, as in [`serialization/`](suites/serialization/AGENTS.md):
  - `types.ts`: the case type. `index.ts`: the spec listing every group.
  - One group file per node family (`Atomic.ts`, `Arrays.ts`, `Objects.ts`, `Unions.ts`, `Iterables.ts`, ...),
    each with a sibling `*.test.ts` runner.
  - Runners call the shared assert helper in [`util/`](util/) (`serializationAsserts.ts`, ...). The runner body is
    never copied between files.
- A new case goes into the existing group it fits.
- A new contract that has to hold on every node kind (a new function family, a new output such as wire types) gets
  a new suite folder with the same layout, never a set of `features/` files.
- Node-kind coverage (every kind has a case, or a listed reason why not) belongs to the suite: its own test.

## `features/`: one feature, one file

- `<feature>.test.ts`: one behaviour, option, API or bug, checked on the types that show it.
- A `features/` file stays a feature test when it:
  - doesn't grow per-node-family rows,
  - has no harness shared with other `features/` files,
  - doesn't need a `.rows.ts` next to it.
- When it does any of these, it is a suite: move it to `suites/`.
- Several `features/` files with one prefix (`fooAtomic`, `fooUnions`, ...) are a suite split by node family.
  Make it `suites/foo/`.

## Other folders

- `types/`: type-level checks (tsc, `@ts-expect-error`). `fuzz/`: fuzz and property tests (fuzzy-testing skill).
- `util/`: assert helpers suites share. `support/`: setup, ambient types, fixture modules.

## Rules for every test file

- Fixture classes get a name unique across `test/`.
  - Same name and shape give the same type id.
  - scriptc suites batch many files into one build, so two such classes collide there.
- Every new file in `suites/` or `features/` goes into the scriptc `SUITES` or `JS_ONLY_FILES` list
  ([scriptc suites](../../../.agents/docs/testing.md#scriptc-suites)).
