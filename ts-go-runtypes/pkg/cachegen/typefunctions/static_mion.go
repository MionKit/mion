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

// errorDataAbsent reports an `ErrData` of `undefined` (the default, no data) or `any` / `unknown` (AnyRpcError).
// A static build reads that errorData as absent, so no untyped word reaches the output.
func errorDataAbsent(node *reflection.RunType, ctx *EmitContext) bool {
	if len(node.Arguments) < 2 {
		return true
	}
	data := ctx.ResolveRef(node.Arguments[1])
	return data == nil || data.Kind == reflection.KindAny || data.Kind == reflection.KindUnknown || data.Kind == reflection.KindUndefined
}

// untypedErrorData reports an `ErrData` written `any` or `unknown`.
func untypedErrorData(node *reflection.RunType, resolve func(*reflection.RunType) *reflection.RunType) bool {
	if len(node.Arguments) < 2 {
		return false
	}
	data := resolve(node.Arguments[1])
	return data != nil && (data.Kind == reflection.KindAny || data.Kind == reflection.KindUnknown)
}

// IsAnyRpcError reports core's catch-all `RpcError<string, unknown>` (or `any`), the only error a static build lets
// hold untyped data, which it then drops.
func IsAnyRpcError(node *reflection.RunType, resolve func(*reflection.RunType) *reflection.RunType) bool {
	if node.ClassRef == nil || node.ClassRef.Name != "RpcError" || !untypedErrorData(node, resolve) {
		return false
	}
	errType := resolve(node.Arguments[0])
	return errType != nil && errType.Kind == reflection.KindString
}

// staticDropsMember reports a mion error's absent `errorData` in emitMode static: not on the wire, so nothing reads it.
func staticDropsMember(parent, member *reflection.RunType, ctx *EmitContext) bool {
	return ctx.IsStatic() && member.Name == "errorData" && parent.Kind == reflection.KindClass &&
		ctx.StaticMionClass(parent) && errorDataAbsent(parent, ctx)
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

// staticObjectArmNarrows gives each object arm the test TypeScript narrows v by: `instanceof` for a mion class, else
// past those, a literal tag or own key; false when two object arms cannot be told apart.
func staticObjectArmNarrows(arms []*reflection.RunType, v string, ctx *EmitContext) (map[int]string, bool) {
	narrows := map[int]string{}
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
			test := staticPlainArmTest(arms, plain, index, v, ctx)
			if test == "" {
				return nil, false
			}
			tests = append(tests, test)
		}
		narrows[index] = strings.Join(tests, " && ")
	}
	return narrows, true
}

// staticPlainArmTest is a plain object arm's literal tag test, else `'k' in v` for a key only it declares, else empty.
func staticPlainArmTest(arms []*reflection.RunType, plain []int, index int, v string, ctx *EmitContext) string {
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
	for _, name := range staticDeclaredNames(arm, ctx) {
		unique := true
		for _, other := range plain {
			if other != index && staticDeclares(arms[other], name, ctx) {
				unique = false
				break
			}
		}
		if unique {
			return quoteJS(name) + " in " + v
		}
	}
	return ""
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
