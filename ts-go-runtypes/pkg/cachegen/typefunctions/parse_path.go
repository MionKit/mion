package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
)

// throwInvalidAt is the parse throw: what was expected, where, and the kind of value found there.
func throwInvalidAt(ctx *EmitContext, expected string, at *codenode.Accessor) *codenode.Node {
	return throwInvalid(ctx, jsquote.Single(expected), at)
}

// throwInvalid takes expected as code: texts and accessors.
func throwInvalid(ctx *EmitContext, expected any, at *codenode.Accessor) *codenode.Node {
	return codenode.Code("throw ", ctx.utl(), ".invalid(", expected, ",", codenode.Path(at), ",", ctx.utl(), ".kindOf(", at, "));")
}

// wrapDepCallPath prefixes a nested parse error with where the dep read its value; anything else rethrows unchanged.
func wrapDepCallPath(ctx *EmitContext, call *codenode.Node, expression bool) RTCode {
	errVar := ctx.NextLocalVar("de")
	open, codeType := "try{", CodeS
	if expression {
		open, codeType = "try{return ", CodeRB
	}
	return RTCode{Node: codenode.Code(open, call, ";}catch("+errVar+"){throw ", ctx.utl(), ".atPath("+errVar+",", codenode.Path(ctx.Accessor()), ");}"), Type: codeType}
}
