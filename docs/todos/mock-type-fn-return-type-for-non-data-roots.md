---
type: fix
spec: guidelines
status: ready
created: 2026-12-06
---

# The mock function's return type lies for a non-data root

`createMockDataFn<T>()` returns a `MockTypeFn<T>`, typed `(options?) => T`
(`packages/run-types/src/mocking/mockTypes.ts:126`). For a root that is not data (`RegExp`, a function, a
non-serialisable native), a plain mock returns `undefined`: only `nonDataTypes: true` makes it build the value
(`src/mocking/mockType.ts:247`, `:303`, `:576`). So `createMockDataFn<RegExp>()()` is typed `RegExp` and is
`undefined` at run time.

Found by the scriptc suites: a native build checks the declared return type, so the `RegExp` case in
`test/suites/validation/Atomic.ts` carries a `no-run` flag on its `mockType/static` form only because of this.

## Direction

- Make the type say what the call returns. Candidates: the return follows the `nonDataTypes` option (an overload
  or a generic on the options), or the plain form returns `DataOnly<T>`-shaped data plus `undefined` for a root
  DataOnly strips.
- Check every caller (tests, docs examples, `mockType` in the router) against the new type; `pnpm run lint` finds
  them.
- Once fixed, drop the `RegExp` case's `scriptc` flag and lower the pinned `no-run` count in
  `scripts/core/scriptc-suites.mjs`.
- Docs: the mocking guide page, if it shows a non-data root.
