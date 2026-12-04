package typefunctions

import (
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// mionErrorBrand is the key every mion error carries on the wire.
const mionErrorBrand = "mion@isΣrrθr"

// mionWireMembers are each mion error class's enumerable members, required first; name, message, stack, cause are not.
var mionWireMembers = map[string]struct {
	required, optional []string
}{
	"TypedError": {[]string{mionErrorBrand, "type"}, nil},
	"RpcError":   {[]string{mionErrorBrand, "type", "publicMessage"}, []string{"id", "statusCode", "errorData"}},
	"FatalError": {[]string{mionErrorBrand, "type", "publicMessage"}, []string{"id", "statusCode", "errorData"}},
}

// errorDataAbsent reports an `ErrData` of `undefined`, the default: the error carries no data.
func errorDataAbsent(node *reflection.RunType, ctx *EmitContext) bool {
	if len(node.Arguments) < 2 {
		return true
	}
	data := ctx.ResolveRef(node.Arguments[1])
	return data == nil || data.Kind == reflection.KindUndefined
}

// untypedErrorData reports an `ErrData` written `any` or `unknown`.
func untypedErrorData(node *reflection.RunType, resolve func(*reflection.RunType) *reflection.RunType) bool {
	if len(node.Arguments) < 2 {
		return false
	}
	data := resolve(node.Arguments[1])
	return data != nil && (data.Kind == reflection.KindAny || data.Kind == reflection.KindUnknown)
}

// IsAnyRpcError reports core's catch-all `RpcError<string, unknown>` (or `any`), allowed untyped data at a slotRoot only.
func IsAnyRpcError(node *reflection.RunType, resolve func(*reflection.RunType) *reflection.RunType) bool {
	if node.ClassRef == nil || node.ClassRef.Name != "RpcError" || !untypedErrorData(node, resolve) {
		return false
	}
	errType := resolve(node.Arguments[0])
	return errType != nil && errType.Kind == reflection.KindString
}

// mionClassMembers lists a mion error's wire members; false for a class sent by all its data members (HeadersSubset).
func mionClassMembers(node *reflection.RunType, ctx *EmitContext) ([]*reflection.RunType, bool) {
	names, ok := mionWireMembers[node.ClassRef.Name]
	if !ok {
		return nil, false
	}
	byName := map[string]*reflection.RunType{}
	for _, ref := range objectMembers(node) {
		if member := ctx.ResolveRef(ref); member != nil {
			byName[member.Name] = member
		}
	}
	var members []*reflection.RunType
	for _, name := range append(append([]string(nil), names.required...), names.optional...) {
		member := byName[name]
		if member == nil {
			continue
		}
		if name == "errorData" && errorDataAbsent(node, ctx) {
			continue
		}
		members = append(members, member)
	}
	return members, true
}

// emitStaticMionClassPrepare writes a mion error's wire from the members mion sends.
func emitStaticMionClassPrepare(rt *reflection.RunType, ctx *EmitContext, a string) RTCode {
	members, ok := mionClassMembers(rt, ctx)
	if !ok {
		return emitStaticObjectPrepare(rt, ctx, a)
	}
	var required, optional []string
	for _, member := range members {
		safe := member.IsSafeName
		key := member.Name
		if !safe {
			key = quoteJS(member.Name)
		}
		accessor := propertyAccessor(a, member.Name, safe)
		value, ok := staticChild(member.Child, accessor, ctx)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		if !member.Optional {
			required = append(required, key+": "+value)
			continue
		}
		optional = append(optional, "if ("+accessor+" !== undefined) {%R."+member.Name+" = "+value+";}")
	}
	out, decl, ok := staticWireLocal(rt, ctx, "w", "{"+strings.Join(required, ", ")+"}")
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	return RTCode{Code: decl + strings.ReplaceAll(strings.Join(optional, ""), "%R", out) + "return " + out, Type: CodeRB}
}

// staticObjectArm reports a union member that is an object to TypeScript, which a static union arm narrows to.
func staticObjectArm(resolved *reflection.RunType) bool {
	return resolved.Kind == reflection.KindObjectLiteral || (resolved.Kind == reflection.KindClass && resolved.SubKind == reflection.SubKindNone)
}

// staticObjectArmNarrows gives each object arm the test TypeScript narrows v by: `instanceof` for a mion class; past
// those a literal tag, else `'k' in v` for each required key some other arm leaves out. Each test is implied by the
// arm's own check, so the verdict is the normal build's. inline marks an arm whose own validator would not take the
// narrowed union: its check is printed in place. False when an arm's check cannot read the narrowed union.
func staticObjectArmNarrows(arms []*reflection.RunType, v string, ctx *EmitContext) (map[int]string, map[int]bool, bool) {
	narrows := map[int]string{}
	inline := map[int]bool{}
	var plain []int
	var notClasses []string
	for index, arm := range arms {
		switch {
		case arm == nil || !staticObjectArm(arm):
		case ctx.StaticMionClass(arm):
			test := v + " instanceof " + arm.ClassRef.Name
			narrows[index] = test
			notClasses = append(notClasses, "!("+test+")")
		default:
			plain = append(plain, index)
		}
	}
	for _, index := range plain {
		tests := append([]string(nil), notClasses...)
		if len(plain) > 1 {
			if tag := staticLiteralTagTest(arms, plain, index, v, ctx); tag != "" {
				tests = append(tests, tag)
			} else {
				keys := staticNarrowingKeys(arms, plain, index, ctx)
				for _, key := range keys {
					tests = append(tests, quoteJS(key)+" in "+v)
				}
				// The arms TypeScript leaves in v once every key test passed.
				var rest []*reflection.RunType
				for _, other := range plain {
					if other != index && staticDeclaresAll(arms[other], keys, ctx) {
						rest = append(rest, arms[other])
					}
				}
				switch {
				case staticArmTakesAll(arms[index], rest, ctx):
				case staticArmReadsShared(arms[index], rest, ctx):
					inline[index] = true
				default:
					return nil, nil, false
				}
			}
		}
		narrows[index] = strings.Join(tests, " && ")
	}
	return narrows, inline, true
}

// staticLiteralTagTest is a plain object arm's literal tag test, a required key every other arm holds a literal in.
func staticLiteralTagTest(arms []*reflection.RunType, plain []int, index int, v string, ctx *EmitContext) string {
	arm := arms[index]
	for _, child := range objectMembers(arm) {
		prop := ctx.ResolveRef(child)
		if prop == nil || prop.Optional || prop.Child == nil || (prop.Kind != reflection.KindProperty && prop.Kind != reflection.KindPropertySignature) {
			continue
		}
		literal, ok := plainLiteralJS(ctx.ResolveRef(prop.Child))
		if !ok {
			continue
		}
		tagged := true
		for _, other := range plain {
			if other != index && !staticDeclaresLiteral(arms[other], prop.Name, ctx) {
				tagged = false
				break
			}
		}
		if tagged {
			return propertyAccessor(v, prop.Name, prop.IsSafeName) + " === " + literal
		}
	}
	return ""
}

// staticNarrowingKeys are an arm's required keys some other arm leaves out, minus one whose type takes undefined: the
// arm's check passes that key absent, so testing it would change the verdict.
func staticNarrowingKeys(arms []*reflection.RunType, plain []int, index int, ctx *EmitContext) []string {
	var keys []string
	for _, name := range staticDeclaredNames(arms[index], ctx) {
		if staticPropTakesUndefined(arms[index], name, ctx) {
			continue
		}
		for _, other := range plain {
			if other != index && !staticDeclares(arms[other], name, ctx) {
				keys = append(keys, name)
				break
			}
		}
	}
	return keys
}

// staticArmTakesAll reports no other arm left, or every one assignable to arm, so arm's own validator takes the narrowed union:
// each key of arm declared alike, a required one required.
func staticArmTakesAll(arm *reflection.RunType, rest []*reflection.RunType, ctx *EmitContext) bool {
	if len(rest) == 0 {
		return true
	}
	props, ok := staticArmProps(arm, ctx)
	if !ok {
		return false
	}
	for _, other := range rest {
		otherProps, ok := staticArmProps(other, ctx)
		if !ok {
			return false
		}
		for name, prop := range props {
			found := otherProps[name]
			if found == nil {
				if !prop.Optional {
					return false
				}
				continue
			}
			if staticPropTypeID(found, ctx) != staticPropTypeID(prop, ctx) || (found.Optional && !prop.Optional) {
				return false
			}
		}
	}
	return true
}

// staticArmReadsShared reports arm's check, printed in place, reads only keys every other arm left declares; a key
// typed apart across them must be an atomic one, whose `typeof` test reads the narrowed union.
func staticArmReadsShared(arm *reflection.RunType, rest []*reflection.RunType, ctx *EmitContext) bool {
	if len(rest) == 0 {
		return true
	}
	props, ok := staticArmProps(arm, ctx)
	if !ok {
		return false
	}
	for _, other := range rest {
		otherProps, ok := staticArmProps(other, ctx)
		if !ok {
			return false
		}
		for name, prop := range props {
			found := otherProps[name]
			if found == nil {
				return false
			}
			if staticPropTypeID(found, ctx) != staticPropTypeID(prop, ctx) && !staticAtomicProp(prop, ctx) {
				return false
			}
		}
	}
	return true
}

// staticArmProps maps an object arm's named members; false for an arm with an index signature or another member.
func staticArmProps(arm *reflection.RunType, ctx *EmitContext) (map[string]*reflection.RunType, bool) {
	props := map[string]*reflection.RunType{}
	for _, child := range objectMembers(arm) {
		prop := ctx.ResolveRef(child)
		if prop == nil || (prop.Kind != reflection.KindProperty && prop.Kind != reflection.KindPropertySignature) || prop.Child == nil {
			return nil, false
		}
		props[prop.Name] = prop
	}
	return props, true
}

func staticPropTypeID(prop *reflection.RunType, ctx *EmitContext) string {
	if resolved := ctx.ResolveRef(prop.Child); resolved != nil {
		return resolved.ID
	}
	return ""
}

// staticAtomicProp reports a member of a primitive or literal type, checked by one `typeof` or `===` test.
func staticAtomicProp(prop *reflection.RunType, ctx *EmitContext) bool {
	resolved := ctx.ResolveRef(prop.Child)
	if resolved == nil {
		return false
	}
	switch resolved.Kind {
	case reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindBigInt,
		reflection.KindLiteral, reflection.KindNull, reflection.KindUndefined:
		return true
	}
	return false
}

// staticPropTakesUndefined reports a member named name whose type takes undefined, directly or as a union member.
func staticPropTakesUndefined(arm *reflection.RunType, name string, ctx *EmitContext) bool {
	var prop *reflection.RunType
	for _, child := range objectMembers(arm) {
		if member := ctx.ResolveRef(child); member != nil && member.Name == name && member.Child != nil {
			prop = member
		}
	}
	if prop == nil {
		return true
	}
	resolved := ctx.ResolveRef(prop.Child)
	if resolved == nil {
		return true
	}
	takes := func(rt *reflection.RunType) bool {
		return rt == nil || rt.Kind == reflection.KindUndefined || rt.Kind == reflection.KindAny || rt.Kind == reflection.KindUnknown ||
			rt.Kind == reflection.KindVoid
	}
	if resolved.Kind != reflection.KindUnion {
		return takes(resolved)
	}
	for _, member := range resolved.Children {
		if takes(ctx.ResolveRef(member)) {
			return true
		}
	}
	return false
}

// staticDeclaresAll reports an arm declaring every name.
func staticDeclaresAll(arm *reflection.RunType, names []string, ctx *EmitContext) bool {
	for _, name := range names {
		if !staticDeclares(arm, name, ctx) {
			return false
		}
	}
	return true
}

// staticDeclaresLiteral reports a required member name holding a literal, so it can tag the member.
func staticDeclaresLiteral(rt *reflection.RunType, name string, ctx *EmitContext) bool {
	for _, child := range objectMembers(rt) {
		if prop := ctx.ResolveRef(child); prop != nil && prop.Name == name && !prop.Optional && prop.Child != nil {
			_, ok := plainLiteralJS(ctx.ResolveRef(prop.Child))
			return ok
		}
	}
	return false
}
