---
type: fix
spec: guidelines
status: done
created: 2026-12-12
---

# Flaky Go test: TestSignatureOf_EveryTypeNameKindHasARow

## Why

`ts-go-runtypes/pkg/cachegen/purefunctions` `TestSignatureOf_EveryTypeNameKindHasARow` fails now and then on main:
3 of 30 runs with `go test -count=30 -run TestSignatureOf_EveryTypeNameKindHasARow ./pkg/cachegen/purefunctions`,
and in a full `go test ./pkg/cachegen/...` run. When it fails, almost every row is reported unseen:

```
signature_test.go:295: kind KindParenthesizedType has a row but the sample never writes one
signature_test.go:295: kind KindTypeReference has a row but the sample never writes one
...
```

So the walk never reaches the registered arrow function at all, not one missing kind.

## Direction

- Find the shared state: the overlay program (`overlayProgram`) and the sample path `a.ts` may be cached across
  tests or runs, or the walk may start from a different source file than the sample.
- Fix the cause, never retry or skip the test. Check with `-count=100` and under `-race`.

## Plan: map-ordered roots (approved 2026-12-12, shipped)

Cause: `overlayProgram` and `programForSources` built the root list `abs` by ranging over the caller's files map,
and Go map order is random. The test passes `a.ts` and `types.ts` and walked `prog.SourceFile(abs[0])`: when
`types.ts` came first, the walk never met the arrow function. 13 of 100 runs failed on main.

- `programForSources` sorts `abs`; `overlayProgram` now reuses it plus `programChecker` instead of a copy.
- `TestSignatureOf_EveryTypeNameKindHasARow` and `sampleCopier` look their file up by path, not `abs[0]`.
- Swept every Go test helper that builds roots from a map. The others already sort, look files up by path,
  or never depend on order (`comptimeargs` checkConst, `convert` convertSetWithDiags, `resolver` scanNewSites,
  `apitypes` mapValues). No other `abs[0]`-style index.
- Checked: `-count=100` and `-race -count=100` green, full `go test ./pkg/... ./cmd/...` green.
