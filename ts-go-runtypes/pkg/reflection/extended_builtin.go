package reflection

// BuiltinName names the built-in a node stands for, "" for a type read by its members (an `Error`, a user's class).
//
//mion:every-kind TestBuiltinName_EveryKindHasARow
func BuiltinName(node *RunType) string {
	name := ""
	switch node.Kind {
	case KindArray, KindTuple:
		name = "Array"
	case KindPromise:
		name = "Promise"
	case KindClass, KindObjectLiteral, KindRegexp:
		if node.ClassRef != nil && node.SubKind != SubKindNonSerializable {
			name = node.ClassRef.Builtin
		}
	case KindNever, KindAny, KindUnknown, KindVoid, KindObject, KindString, KindNumber, KindBoolean, KindSymbol, KindBigInt,
		KindNull, KindUndefined, KindLiteral, KindTemplateLiteral, KindProperty, KindPropertySignature, KindMethod,
		KindMethodSignature, KindFunction, KindCallSignature, KindIndexSignature, KindParameter, KindTypeParameter, KindEnum,
		KindEnumMember, KindUnion, KindIntersection, KindTupleMember, KindRest, KindInfer, KindRef:
	}
	if name != "" && node.Readonly {
		return "Readonly" + name
	}
	return name
}

// ExtendedBuiltin names the built-in a user's class extends, directly or not, also through an interface merged into it.
func ExtendedBuiltin(class *RunType, resolve func(*RunType) *RunType) string {
	// A base can have the id of the class, as a copy of a self-referencing type does.
	var seen map[string]bool
	var find func(node *RunType) string
	find = func(node *RunType) string {
		if node == nil || node.Kind != KindClass || node.SubKind != SubKindNone || len(node.ExtendsArguments) == 0 || seen[node.ID] {
			return ""
		}
		if seen == nil {
			seen = map[string]bool{}
		}
		seen[node.ID] = true
		for _, ref := range node.ExtendsArguments {
			base := resolve(ref)
			if base == nil {
				continue
			}
			if name := BuiltinName(base); name != "" {
				return name
			}
			if name := find(base); name != "" {
				return name
			}
		}
		return ""
	}
	return find(class)
}
