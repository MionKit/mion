---
type: feature
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-26
---

# Generated mock functions part 10b: delete the walker

## Size

`complex`: one PR, nearly all deletion. Part 10a gave every shape generated code first.

## Problem

`createMockDataFn` had two ways to make a value: the function the build made for the type, and the walker, an interpreter that read
the run type graph at run time. The walker could not compile in a strict native program, and every app that mocks shipped it.

## What changed

- `createMockDataFn` runs the type's own function, and nothing else. With none it throws when the mock function is created:

  ```ts
  const mockOf = (schema: RunType<unknown>) => createMockDataFn(schema)();
  // No mock function was compiled for type 'User'. Its type is only known at run time here: ...
  ```

- Deleted: the walker, the loose matcher, the old format mocks, `MockOptions.random`, `MockOptions.maxStackDepth`, the build option that
  let a type go without a mock function, and every tool that compared the two (owner, 2026-12-30: "Lets make sure the deletion is
  aggressive, old mock code and any tools wr used to compare, etc.").
- The random draws of `MockRandom` are pure functions with one copy, shared with the generated code.
- A mock loads the format transform it needs through its own function. An own `overrideFormatTransform` applies once its call has run,
  also when the mocked type is the overridden one itself: before, there it applied without the call.
- The test table of digests (`test/util/mockDigests.ts`) is what the native suites compare a program with. It holds the groups that run natively.

## How it was proven that no value moved

The frozen table of part 10a (771 rows of seeded values, draws counted) ran one last time in a separate copy, with this change's source and
part 10a's cases: no row changed. One digit changed on purpose made it fail. The digests kept equal the old table's first column.

## Limits

- A type known only at run time cannot be mocked, and a wrapper must declare `InjectTypeFnArgs<T, 'mock'>`.
- Both errors ask whether the program holds the function: if another file mocks the same type, such a call still works.
- Every mocked type carries its own code, so an app that mocks many types and few features saves less.
- Every app that mocks still ships the word lists, for the generators of the user's `values`.
- Mock sites still carry the run type graph: registered format functions and the check for impossible types read it.

### What the scriptc strict feature needs to know

- Gone, so its plan for them is void: the shared `MockValue` type, typing the walker's node reads, the transform lookup at each node.
- Still dynamic: `anyValuesList`, `objectList`, `promiseReject`, the merge of partial options, the one untyped lookup in
  `createMockDataFn`, `MockFormatFn`, `values`, `any` and `unknown`, optional and rest tuples, Temporal and `URL`.
- Its list of mocking suites is stale: they were renamed, removed or measured again.

## Out of scope

- A value with a string `id` and a `kind` is taken for a run type: `createMockDataFn({id: 'abc', kind: 'circle', r: 1})` throws.
- A validator made from a schema typed `RunType<unknown>` accepts everything, with no diagnostic.
- Small finds on the way are in `docs/todos/small-finds-of-the-generated-mocks.md`.
