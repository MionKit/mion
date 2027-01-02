package typefunctions

import (
	"slices"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// The format transform runs before validation, so it picks a union member without running the validator of a member
// that transforms: that validator refuses the very value the transform exists to fix.

// formatShape is the JS shape a union member's value has; transforming members of one shape need more than a shape guard.
type formatShape int

const (
	shapeOther formatShape = iota
	shapeString
	shapeArray
	shapeMap
	shapeSet
	shapeObject
)

// formatShapeOf answers shapeOther for a kind no plain guard tells apart: that member is picked by its validator.
//
//mion:every-kind TestKindHelpers_EveryKindHasARow
func formatShapeOf(rt *reflection.RunType) formatShape {
	switch rt.Kind {
	case reflection.KindString, reflection.KindTemplateLiteral:
		return shapeString
	case reflection.KindArray, reflection.KindTuple:
		return shapeArray
	case reflection.KindObjectLiteral, reflection.KindIndexSignature:
		return shapeObject
	case reflection.KindClass:
		switch rt.SubKind {
		case reflection.SubKindNone:
			return shapeObject
		case reflection.SubKindMap:
			return shapeMap
		case reflection.SubKindSet:
			return shapeSet
		}
		return shapeOther
	case reflection.KindRef, reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid,
		reflection.KindObject, reflection.KindNumber, reflection.KindBoolean, reflection.KindSymbol, reflection.KindBigInt,
		reflection.KindNull, reflection.KindUndefined, reflection.KindRegexp, reflection.KindLiteral,
		reflection.KindProperty, reflection.KindMethod, reflection.KindFunction, reflection.KindParameter,
		reflection.KindPromise, reflection.KindTypeParameter, reflection.KindEnum, reflection.KindUnion,
		reflection.KindIntersection, reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindPropertySignature, reflection.KindMethodSignature, reflection.KindInfer,
		reflection.KindCallSignature:
		return shapeOther
	}
	panic("unreachable")
}

// formatUnionMember is a written union member and whether its format entry does anything.
type formatUnionMember struct {
	resolved   *reflection.RunType
	transforms bool
}

// formatUnionMembers lists the members the transform writes, in validate's order; a non-data member is left alone.
// The noop predicate asks the same list, so the two cannot disagree.
func formatUnionMembers(rt *reflection.RunType, ctx *EmitContext) []formatUnionMember {
	var members []formatUnionMember
	for _, ref := range unionSurvivors(rt, ctx) {
		resolved := ctx.ResolveRef(ref)
		if resolved == nil || isStrippedUnionMember(resolved, ctx) {
			continue
		}
		members = append(members, formatUnionMember{resolved: resolved, transforms: !isNoopForFormatTransform(resolved, ctx)})
	}
	return members
}

// emitUnionFormat: a value that fits a member with no transform stays; else the first transforming member it fits.
func emitUnionFormat(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	members := formatUnionMembers(rt, ctx)
	var transforming []*reflection.RunType
	var kinds jsonKinds
	shapeCount := map[formatShape]int{}
	for _, member := range members {
		if member.transforms {
			transforming = append(transforming, member.resolved)
			kinds |= valueKinds(member.resolved, ctx)
			shapeCount[formatShapeOf(member.resolved)]++
		}
	}
	if len(transforming) == 0 {
		return RTCode{Type: CodeS}
	}
	var chain codeBuilder
	// The guards read a local: TS narrows no index read, and scriptc throws on a `!` past a null.
	// `let`: members write their new value to it, and it is written back once.
	read := v
	if !narrowablePath(v) {
		read = ctx.element("u", v)
		chain.add("let ", read, "=", v.Unasserted().As(ctx.valueType(rt), 0), ";")
	}
	keep := codenode.List{Separator: "||"}
	for _, member := range members {
		if !member.transforms && valueKinds(member.resolved, ctx)&kinds != 0 {
			keep.Add(formatMemberFits(member.resolved, members, ctx, read))
		}
	}
	keepNode := keep.Done()
	if keepNode != nil {
		chain.ifNode(codenode.Not(keepNode))
		chain.text("{")
	}
	objectGuard := formatObjectGuard(members, read)
	discriminant := objectDiscriminant(members, shapeCount, ctx, read)
	keysApart, stringsDone := discriminant == nil && objectKeysApart(transforming, ctx), false
	for i, member := range transforming {
		shape := formatShapeOf(member)
		var guard *codenode.Node
		var body RTCode
		alternative := i > 0
		switch {
		case shape == shapeString && shapeCount[shape] > 1:
			if stringsDone {
				continue
			}
			stringsDone = true
			guard, body = typeofCheck(read, "string"), emitStringMembersFormat(transforming, ctx, read)
		case shapeCount[shape] == 1 && shape == shapeObject:
			guard = objectGuard
		case shapeCount[shape] == 1 && shape != shapeOther:
			guard = formatShapeGuard(shape, read)
		case shape == shapeObject && discriminant != nil:
			guard = codenode.Group(objectGuard, "&&", discriminant(member))
		case shape == shapeObject && keysApart:
			// Each that fits rewrites its own keys, as parse does.
			alternative = alternative && formatShapeOf(transforming[i-1]) != shapeObject
			guard = codenode.Group(unionMemberValidateCheck(member, ctx, read))
		default:
			// Limits: a value valid only once transformed fits no such member and stays as is.
			guard = formatMemberFits(member, members, ctx, read)
		}
		if body.Node == nil {
			body = emitUnionMemberFormat(member, ctx, read)
		}
		if alternative {
			chain.text("else ")
		}
		chain.ifNode(guard)
		chain.text("{")
		chain.code(body)
		chain.text("}")
	}
	if keepNode != nil {
		chain.text("}")
	}
	if read != v {
		chain.add(v.Unasserted(), "=", read, ";")
	}
	return chain.done(CodeS)
}

// objectKeysApart: no two of the objects declare the same key.
func objectKeysApart(members []*reflection.RunType, ctx *EmitContext) bool {
	seen := map[string]bool{}
	for _, member := range members {
		if formatShapeOf(member) != shapeObject {
			continue
		}
		_, names := collectObjectChildNames(member, ctx)
		if objectHasIndexSignature(member, ctx) || slices.ContainsFunc(names, func(name string) bool { return seen[name] }) {
			return false
		}
		for _, name := range names {
			seen[name] = true
		}
	}
	return true
}

// formatMemberFits: the value is valid for member and holds no key that only a transforming member declares.
func formatMemberFits(member *reflection.RunType, members []formatUnionMember, ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	fits := codenode.List{Separator: "&&"}
	fits.Add(unionMemberValidateCheck(member, ctx, v))
	if formatShapeOf(member) != shapeObject || objectHasIndexSignature(member, ctx) {
		return fits.Done()
	}
	_, declared := collectObjectChildNames(member, ctx)
	for _, other := range members {
		if !other.transforms || formatShapeOf(other.resolved) != shapeObject {
			continue
		}
		_, names := collectObjectChildNames(other.resolved, ctx)
		for _, name := range names {
			if !slices.Contains(declared, name) {
				declared = append(declared, name)
				fits.Add(codenode.Not(namedPropertyInTest(name, v)))
			}
		}
	}
	return codenode.Group(fits.Done())
}

// formatShapeGuard is the plain test of one shape.
func formatShapeGuard(shape formatShape, v *codenode.Accessor) *codenode.Node {
	switch shape {
	case shapeString:
		return typeofCheck(v, "string")
	case shapeArray:
		return isArray(v)
	case shapeMap:
		return instanceOf(v, "Map")
	case shapeSet:
		return instanceOf(v, "Set")
	}
	return nil
}

// formatObjectGuard is a plain object: not an array, nor an instance of a native class another member is.
func formatObjectGuard(members []formatUnionMember, v *codenode.Accessor) *codenode.Node {
	tests := codenode.List{Separator: "&&"}
	tests.Add(objectGuard(v, nil).Ungrouped())
	tests.Add(codenode.Not(isArray(v)))
	seen := map[string]bool{}
	for _, member := range members {
		class := ""
		switch {
		case isDate(member.resolved):
			class = "Date"
		case formatShapeOf(member.resolved) == shapeMap:
			class = "Map"
		case formatShapeOf(member.resolved) == shapeSet:
			class = "Set"
		}
		if class != "" && !seen[class] {
			seen[class] = true
			tests.Add(codenode.Not(instanceOf(v, class)))
		}
	}
	return codenode.Group(tests.Done())
}

// objectDiscriminant tests a transforming object member's tag, nil unless every object member declares one:
// TS reads no property the union does not share.
func objectDiscriminant(members []formatUnionMember, shapeCount map[formatShape]int, ctx *EmitContext, v *codenode.Accessor) func(*reflection.RunType) *codenode.Node {
	if shapeCount[shapeObject] < 2 {
		return nil
	}
	var objects []FlatObject
	for _, member := range members {
		if formatShapeOf(member.resolved) == shapeObject {
			objects = append(objects, FlatObject{Resolved: member.resolved})
		}
	}
	name, safe, values, ok := detectFlatDiscriminant(objects, ctx)
	if !ok {
		return nil
	}
	return func(member *reflection.RunType) *codenode.Node {
		for i, object := range objects {
			if object.Resolved == member {
				return discCandidateGuard(v.Member(name, safe), []string{values[i]})
			}
		}
		return nil
	}
}

// emitUnionMemberFormat: a string writes back to the read; any other member is read through its own type.
func emitUnionMemberFormat(member *reflection.RunType, ctx *EmitContext, read *codenode.Accessor) RTCode {
	accessor := read
	if formatShapeOf(member) != shapeString {
		accessor = castTS(member, read, ctx)
	}
	ctx.SetChildAccessor(accessor)
	code := ctx.CompileChild(member, CodeS)
	ctx.SetChildAccessor(nil)
	return code
}

// emitStringMembersFormat: strings are immutable, so each member transforms a copy kept only when its check passes.
func emitStringMembersFormat(transforming []*reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	local := ctx.element("t", nil)
	copied := codenode.Cast(v.Node(), ctx.walker.ts().only(typeString), 0)
	var body codeBuilder
	opened := 0
	for _, member := range transforming {
		if formatShapeOf(member) != shapeString {
			continue
		}
		if opened > 0 {
			body.add("else{", local, "=", copied, ";")
		} else {
			body.add("let ", local, codenode.Annotation(ctx.walker.ts().only(typeString), false), "=", copied, ";")
		}
		opened++
		ctx.SetChildAccessor(local)
		code := ctx.CompileChild(member, CodeS)
		ctx.SetChildAccessor(nil)
		body.code(fullStopCode(code))
		body.ifNode(unionMemberValidateCheck(member, ctx, local))
		body.add("{", v, "=", codenode.Cast(local.Node(), ctx.valueType(member), 0), "}")
	}
	for ; opened > 1; opened-- {
		body.text("}")
	}
	return body.done(CodeS)
}

// narrowablePath reports a name or a chain of named members off one: TS narrows it, and it holds no `!`.
func narrowablePath(v *codenode.Accessor) bool {
	for ; v != nil; v = v.Base() {
		if v.IsName() {
			return true
		}
		if v.Step() != codenode.StepMember {
			return false
		}
	}
	return false
}
