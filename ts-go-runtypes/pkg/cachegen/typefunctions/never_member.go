package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func neverMember(rt *reflection.RunType, ctx *EmitContext) *reflection.RunType {
	if rt == nil || (rt.Kind != reflection.KindObjectLiteral && (rt.Kind != reflection.KindClass || rt.SubKind != reflection.SubKindNone)) {
		return nil
	}
	for _, child := range rt.Children {
		if member := ctx.ResolveRef(child); reflection.IsNeverMember(member, ctx.ResolveRef) {
			return member
		}
	}
	return nil
}

func isNeverValue(value *reflection.RunType, ctx *EmitContext) bool {
	return nonDataOf(ctx.ResolveRef(value), ctx) == reflection.NonDataNever
}

// readAsRecord reads a key the type of v leaves out.
func readAsRecord(v *codenode.Accessor, ctx *EmitContext) *codenode.Accessor {
	if !ctx.TypedInput() {
		return v
	}
	return v.As(ctx.walker.ts().only(typeUnknownRecord), codenode.ThroughUnknown)
}

// refuseNeverMember runs before the body: parse builds its result from the members it reads, and skips this one.
func refuseNeverMember(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	member := neverMember(rt, ctx)
	if member == nil {
		return nil
	}
	shape := "object"
	if ctx.wireForm() == wireCompact && !wireCompactKeyed(rt, ctx) {
		shape = "array"
	}
	return codenode.Code("if(", ctx.utl(), ".kindOf(", v, ")==='"+shape+"')", throwNeverMember(member, ctx, v))
}

func throwNeverMember(member *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	// Strict TypeScript wants brackets on a key of a Record.
	return throwInvalidAt(ctx, "never", readAsRecord(v, ctx).Member(member.Name, member.IsSafeName && !ctx.TypedInput()))
}

// neverItem is a `never` in a list, which is always empty, so a codec has nothing to do. Alone it is no type to encode.
func neverItem(ctx *EmitContext) RTCode {
	if ctx.IsRoot() {
		return RTCode{Type: CodeNS}
	}
	return RTCode{Type: CodeS}
}
