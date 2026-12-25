package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// proven is what the code around a child has already tested on the value at reads, so the child need not test it again.
type proven struct {
	at    *codenode.Accessor
	kinds jsonKinds
	// tag is the member a union's switch matched, tagValue the JS literal it equals.
	tag, tagValue string
}

// proving holds proof until end is called: around the children it covers, and never past a write to the value.
func (ctx *EmitContext) proving(proof proven) (end func()) {
	walker := ctx.walker
	if walker == nil || proof.kinds == 0 {
		return func() {}
	}
	outer := walker.proof
	walker.proof = proof
	return func() { walker.proof = outer }
}

// provingCopy carries what is proven of read over to local, a new name for the same value. Parse alone copies: its
// constructors never ask what is proven, as the MustValidateJson checks look for a test on the constructor's own name.
func (ctx *EmitContext) provingCopy(local, read *codenode.Accessor) (end func()) {
	proof := ctx.provenOf(read)
	proof.at = local
	return ctx.proving(proof)
}

func (ctx *EmitContext) provenOf(v *codenode.Accessor) proven {
	if ctx.walker == nil || !v.Node().Spells(ctx.walker.proof.at) {
		return proven{}
	}
	return ctx.walker.proof
}

// isProven reports v's JSON value known to be one of kinds.
func (ctx *EmitContext) isProven(v *codenode.Accessor, kinds jsonKinds) bool {
	proof := ctx.provenOf(v)
	return proof.kinds != 0 && proof.kinds&^kinds == 0
}

// provenTag is the literal the member name of v is known to hold, nil when unknown or when more than its value matters.
func (ctx *EmitContext) provenTag(v *codenode.Accessor, name string, member *reflection.RunType) *codenode.Node {
	proof := ctx.provenOf(v)
	// `case 0` matches -0 too.
	if proof.tagValue == "" || proof.tag != name || proof.tagValue == "0" || proof.tagValue == "-0" {
		return nil
	}
	literal := ctx.ResolveRef(member)
	if literal == nil || literal.Kind != reflection.KindLiteral || hasParsePostConstraints(literal) ||
		overrideHashForTag(literal, parseFamilyTag(ctx)) != "" {
		return nil
	}
	if text, ok := plainLiteralJS(literal); !ok || text != proof.tagValue {
		return nil
	}
	// `any`: a string enum member's type takes no plain literal.
	return codenode.Cast(textNode(proof.tagValue), ctx.AnyType(), 0)
}

// arrayUnproven tests that v is an array, nil when known.
func arrayUnproven(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	if ctx.isProven(v, jsonArray) {
		return nil
	}
	return isArray(v)
}

// objectUnproven tests that v is an object but no array, nil when known.
func objectUnproven(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	if ctx.isProven(v, jsonObject) {
		return nil
	}
	return unknownKeysObjectGuard(v)
}

func whenArray(ctx *EmitContext, v *codenode.Accessor, body RTCode) RTCode {
	return underGuard(arrayUnproven(ctx, v), body)
}

// underGuard is the block `if (guard) {body}`, or body alone with nothing to test.
func underGuard(guard *codenode.Node, body RTCode) RTCode {
	if guard == nil {
		return body
	}
	return ifCode(guard, "{", body, "}")
}
