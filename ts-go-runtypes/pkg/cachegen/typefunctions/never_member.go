package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// neverMember is the first required member typed `never`, the one no value of rt can have.
//
//mion:kind-subset
func neverMember(rt *reflection.RunType, ctx *EmitContext) *reflection.RunType {
	if rt == nil || !isPlainObjectShape(rt) {
		return nil
	}
	for _, child := range rt.Children {
		member := ctx.ResolveRef(child)
		if member == nil || member.IsStatic || member.Optional || isStrippedPropertyName(member.Name) {
			continue
		}
		if (member.Kind == reflection.KindProperty || member.Kind == reflection.KindPropertySignature) && isNeverValue(member.Child, ctx) {
			return member
		}
	}
	return nil
}

func isPlainObjectShape(rt *reflection.RunType) bool {
	return rt.Kind == reflection.KindObjectLiteral || rt.Kind == reflection.KindClass && rt.SubKind == reflection.SubKindNone
}

func isNeverValue(value *reflection.RunType, ctx *EmitContext) bool {
	resolved := ctx.ResolveRef(value)
	return resolved != nil && resolved.Kind == reflection.KindNever
}

// parsedIndexSignatures keeps a `never` value: parse must refuse its keys, where the other JSON families drop them.
func parsedIndexSignatures(rt *reflection.RunType, ctx *EmitContext) []*reflection.RunType {
	return indexSignaturesWithout(rt, ctx, func(signature *reflection.RunType, ctx *EmitContext) bool {
		return wireIndexSkipped(signature, ctx) && (isSymbolKeyedIndexSig(signature, ctx) || !isNeverValue(signature.Child, ctx))
	})
}

// looseRead reads a key the typed body's own type leaves out; scriptc reads no key from an `any`.
func looseRead(v *codenode.Accessor, ctx *EmitContext) *codenode.Accessor {
	if !ctx.TypedInput() {
		return v
	}
	record := codenode.GenericType("Record", typeString, typeUnknown)
	return v.As(typeUnknown, codenode.InParens).As(record, codenode.InParens)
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
	// Strict TypeScript wants brackets on a key of a Record.
	value := looseRead(v, ctx).Member(member.Name, member.IsSafeName && !ctx.TypedInput())
	return codenode.Code("if(", ctx.utl(), ".kindOf(", v, ")==='"+shape+"')", throwInvalidAt(ctx, "never", value))
}
