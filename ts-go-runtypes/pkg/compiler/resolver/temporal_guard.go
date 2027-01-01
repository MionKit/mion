package resolver

import "github.com/microsoft/typescript-go/shim/checker"

// marker-temporal-lib-missing: a written `Temporal.<KnownName>` resolved to `any` (a `lib` without ESNext.Temporal), reported
// by unresolved_name_guard.go and silent_any_walk.go. Unlike marker-any-from-unresolved-name it accepts the true `any` too:
// a global stub (`type PlainDate = any`) destroys the runtype just as a missing lib does.

// temporalDegradedToAny covers every any-flavored resolution: the `any` intrinsic, the checker's error type, an alias of `any`.
func temporalDegradedToAny(refType *checker.Type) bool {
	return refType != nil && checker.Type_flags(refType)&checker.TypeFlagsAny != 0
}
