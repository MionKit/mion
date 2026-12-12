---
type: fix
spec: guidelines
status: ready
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
