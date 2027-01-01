package resolver

import "github.com/microsoft/typescript-go/shim/checker"

// marker-temporal-lib-missing, the Temporal flavor of the silent-`any` guard family, emitted by the written-syntax walk in
// unresolved_name_guard.go for a `Temporal.<KnownName>` reference that resolved any-flavored (a
// tsconfig `lib` without ESNext.Temporal). Unlike its marker-any-from-unresolved-name sibling the predicate accepts the true
// `any` intrinsic too, not only the error type: no builtin Temporal name may legitimately mean `any`,
// and a consumer stub (`type PlainDate = any`) destroys the temporal runtype just as a missing lib does.

// temporalDegradedToAny covers every any-flavored resolution: the `any` intrinsic, the checker's error type, an alias of `any`.
func temporalDegradedToAny(refType *checker.Type) bool {
	return refType != nil && checker.Type_flags(refType)&checker.TypeFlagsAny != 0
}
