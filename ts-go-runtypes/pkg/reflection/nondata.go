package reflection

import "slices"

// NonData is how DataOnly<T> (packages/run-types/src/runtypes/dataOnly.ts) treats a node: kept, or a stripped class.
// Emitters, shortcut predicates, root codes and the wire NotSupported flag all read it, so none disagree on a kind.
type NonData int

const (
	Data NonData = iota
	// NonDataFunction is a function, a method, a call signature, or an interface carrying a call signature.
	NonDataFunction
	// NonDataSymbol is `symbol` or a unique symbol.
	NonDataSymbol
	// NonDataNever has no value at all.
	NonDataNever
	// NonDataOpaque is a real value with no data form: a Promise, a RegExp or a non-serializable built-in class.
	NonDataOpaque
	// NonDataAllSkipped is an object, record, class or union every member or arm of which is skipped (ValueNonData).
	// NonDataOf never returns it: DataOnly<T> keeps such a value.
	NonDataAllSkipped
)

// NonDataOf classifies a node; resolve follows a ref to its node and may be nil when none can be followed.
//
//mion:every-kind TestKindClassifiers_EveryKindHasARow
func NonDataOf(runType *RunType, resolve func(*RunType) *RunType) NonData {
	if runType == nil {
		return Data
	}
	switch runType.Kind {
	case KindFunction, KindMethod, KindMethodSignature, KindCallSignature:
		return NonDataFunction
	case KindSymbol:
		return NonDataSymbol
	case KindLiteral:
		if slices.Contains(runType.Flags, "symbol") {
			return NonDataSymbol
		}
		return Data
	case KindNever:
		return NonDataNever
	case KindPromise, KindRegexp:
		return NonDataOpaque
	case KindClass:
		if runType.SubKind == SubKindNonSerializable {
			return NonDataOpaque
		}
		return Data
	case KindObjectLiteral:
		if hasCallSignature(runType, resolve) {
			return NonDataFunction
		}
		return Data
	case KindUnion:
		return unionNonData(runType, resolve)
	case KindAny, KindUnknown, KindVoid, KindObject, KindString, KindNumber, KindBoolean, KindBigInt, KindNull,
		KindUndefined, KindTemplateLiteral, KindProperty, KindParameter, KindTypeParameter, KindEnum, KindIntersection,
		KindArray, KindTuple, KindTupleMember, KindEnumMember, KindRest, KindIndexSignature, KindPropertySignature,
		KindInfer, KindRef:
		return Data
	}
	panic("unreachable")
}

// DataOnlyKeeps reports a not-data platform class (`Error`, `Blob`): DataOnly keeps its shape at every depth.
func DataOnlyKeeps(runType *RunType) bool {
	return runType != nil && runType.Kind == KindClass && runType.SubKind == SubKindNonSerializable &&
		runType.ClassRef != nil && !runType.ClassRef.Binary
}

// unionNonData: a union with no data member projects to `never`, so it is non-data as a whole.
func unionNonData(runType *RunType, resolve func(*RunType) *RunType) NonData {
	result := Data
	for _, member := range runType.Children {
		if member != nil && member.Kind == KindRef && resolve != nil {
			member = resolve(member)
		}
		memberClass := NonDataOf(member, resolve)
		switch {
		case member == nil || memberClass == Data:
			return Data
		case result == Data:
			result = memberClass
		case result != memberClass:
			result = NonDataOpaque
		}
	}
	return result
}

func hasCallSignature(runType *RunType, resolve func(*RunType) *RunType) bool {
	for _, child := range runType.Children {
		if child != nil && child.Kind == KindRef && resolve != nil {
			child = resolve(child)
		}
		if child != nil && child.Kind == KindCallSignature {
			return true
		}
	}
	return false
}
