package typefunctions

import (
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// isHiddenAccessor reports a class `get` / `set` prop: `JSON.stringify` and a spread miss it, a write calls the setter.
// Shared so mutate copy and noop predicates cannot drift; a stripped member is off the wire, a read only runs its getter.
func isHiddenAccessor(rt *reflection.RunType, ctx *EmitContext) bool {
	return rt != nil && hasFlag(rt.Flags, reflection.FlagAccessor) && !rt.IsStatic &&
		!reflection.IsSymbolKeyedName(rt.Name) && !reflection.IsUnsafePropertyName(rt.Name) &&
		!isStrippedUnionMember(ctx.ResolveRef(rt.Child), ctx)
}

// hasNoSetter reports an accessor no function may write (typeid.HasNoUsableSetter).
func hasNoSetter(rt *reflection.RunType) bool {
	return rt != nil && hasFlag(rt.Flags, reflection.FlagAccessorNoSetter)
}

func hiddenAccessors(rt *reflection.RunType, ctx *EmitContext) []*reflection.RunType {
	var members []*reflection.RunType
	for _, child := range objectMembers(rt) {
		if resolved := ctx.ResolveRef(child); isHiddenAccessor(resolved, ctx) {
			members = append(members, resolved)
		}
	}
	return members
}

// emitAccessorCopy emits `v = {...v, id: v.id}`: a mutate encode writes a copy listing the accessors, never the instance.
// Undeclared keys stay, as mutate promises.
func emitAccessorCopy(members []*reflection.RunType, v *codenode.Accessor) *codenode.Node {
	var copied codenode.Builder
	copied.Add(v, " = {...", v)
	for _, member := range members {
		copied.Text(",", jsonObjectKeyLiteral(member.Name, member.IsSafeName), ":")
		copied.Add(v.Member(member.Name, member.IsSafeName))
	}
	copied.Text("}")
	return copied.Done()
}

// isEnumerabilityGuarded reports whether a property member's presence test and by-name write need a runtime
// own-enumerability check; the one source of truth for BOTH the serializer emitters and the noop predicates
// (the noop-soundness anti-drift rule). rt.NonEnumerable covers a lib-global-inherited member (Error's
// name/message/stack) or a `@nonEnumerable`-tagged one, projected as optional upstream so the wire may omit
// it. isInheritedPropertyName covers a name the prototype answers, derived from the name rather than carried
// on the wire (the name is part of the member id, so the two cannot drift) and NOT making the member optional.
func isEnumerabilityGuarded(rt *reflection.RunType) bool {
	return rt != nil && (rt.NonEnumerable || isInheritedPropertyName(rt.Name))
}

// isInheritedPropertyName: an absent key reads Object.prototype (`({}).toString`), so `!== undefined` calls it present.
func isInheritedPropertyName(name string) bool {
	_, inherited := objectPrototypeNames[name]
	return inherited
}

// objectPrototypeNames is `Object.getOwnPropertyNames(Object.prototype)` minus `__proto__`, never kept as a member.
var objectPrototypeNames = map[string]struct{}{
	"constructor": {}, "hasOwnProperty": {}, "isPrototypeOf": {}, "propertyIsEnumerable": {}, "toLocaleString": {},
	"toString": {}, "valueOf": {}, "__defineGetter__": {}, "__defineSetter__": {}, "__lookupGetter__": {},
	"__lookupSetter__": {},
}

// propertyPresenceTest is the JS test that rt is present on the value being walked.
func propertyPresenceTest(rt *reflection.RunType, parent, accessor *codenode.Accessor) *codenode.Node {
	if isEnumerabilityGuarded(rt) {
		return propertyIsEnumerableGuard(parent, rt.Name)
	}
	return codenode.Wrap("", accessor.Node(), " !== undefined")
}

// propertyAbsenceTest is the negation of propertyPresenceTest, for the optional arms written "absent OR valid".
func propertyAbsenceTest(rt *reflection.RunType, parent, accessor *codenode.Accessor) *codenode.Node {
	if isEnumerabilityGuarded(rt) {
		return codenode.Wrap("!", propertyIsEnumerableGuard(parent, rt.Name), "")
	}
	return codenode.Wrap("", accessor.Node(), " === undefined")
}

// namedPropertyPresenceTest is propertyPresenceTest for a flattened slot, which has a name but no RunType.
func namedPropertyPresenceTest(name string, parent, accessor *codenode.Accessor) *codenode.Node {
	if isInheritedPropertyName(name) {
		return propertyIsEnumerableGuard(parent, name)
	}
	return codenode.Wrap("", accessor.Node(), " !== undefined")
}

// namedPropertyInTest is the JS test that a key is declared on the value, for a member with no value check.
// `'constructor' in {}` is true, so an inherited name needs the own-enumerability test instead.
func namedPropertyInTest(name string, parent *codenode.Accessor) *codenode.Node {
	if isInheritedPropertyName(name) {
		return propertyIsEnumerableGuard(parent, name)
	}
	return codenode.Wrap(quoteJS(name)+" in ", parent.Node(), "")
}

// requiredAnyRead: a required any / unknown key JSON dropped reads undefined, never an Object.prototype member.
func requiredAnyRead(name string, parent, accessor *codenode.Accessor) *codenode.Node {
	if isInheritedPropertyName(name) {
		return codenode.Code("(", propertyIsEnumerableGuard(parent, name), " ? ", accessor, " : undefined)")
	}
	return accessor.Node()
}

// ownValueTest is the JS test that a class rebuild has a value to write: a set own key, so the class default stays.
func ownValueTest(name string, parent, accessor *codenode.Accessor) *codenode.Node {
	hasValue := codenode.Wrap("", accessor.Node(), " !== undefined")
	if isInheritedPropertyName(name) {
		return codenode.Code(propertyIsEnumerableGuard(parent, name), " && ", hasValue)
	}
	return hasValue
}

// propertyIsEnumerableGuard skips a non-enumerable property (an error's name/message/stack), as `JSON.stringify` does.
func propertyIsEnumerableGuard(v *codenode.Accessor, name string) *codenode.Node {
	return codenode.Wrap("Object.prototype.propertyIsEnumerable.call(", v.Node(), ", "+quoteJS(name)+")")
}

// quoteJSDouble is jsquote.Double: regex sources are dense with backslashes, double quotes keep them readable.
func quoteJSDouble(s string) string { return jsquote.Double(s) }

// positionStr is the tuple element's index; a nil Position (read as 0) cannot happen in a well-formed cache entry.
func positionStr(rt *reflection.RunType) string {
	return strconv.Itoa(positionOf(rt))
}

func positionOf(rt *reflection.RunType) int {
	if rt.Position == nil {
		return 0
	}
	return *rt.Position
}
