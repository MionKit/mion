package typefunctions

import "github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"

// The bigint wire form is a plain decimal string, `-?[0-9]+`; every bigint literal emitted and every
// bigint restored at runtime is held to that exact shape here.

// IsDecimalInteger reports whether text is `-?[0-9]+`, the only spelling a bigint literal or param may
// take in emitted code (a bigint literal is emitted unquoted, so its shape is asserted, never trusted).
func IsDecimalInteger(text string) bool {
	if text == "" {
		return false
	}
	start := 0
	if text[0] == '-' {
		start = 1
		if len(text) == 1 {
			return false
		}
	}
	for i := start; i < len(text); i++ {
		if text[i] < '0' || text[i] > '9' {
			return false
		}
	}
	return true
}

// bigintWireRegex hoists the bigint wire-form check into the closure prologue once.
// `BigInt()` also accepts ”, whitespace, hex and binary (`BigInt(”)` is `0n`), so the decoders convert
// only the exact wire form and leave anything else in place for validate to refuse.
func bigintWireRegex(ctx *EmitContext) *codenode.Node {
	return ctx.hoistOnce("reBigWire", "/^-?[0-9]+$/")
}

// bigintRestoreCode leaves anything but the wire string for validate; a JSON number past 2^53 is already rounded.
func bigintRestoreCode(v string, ctx *EmitContext) RTCode {
	return around(v+" = typeof "+v+" === 'string' && ", bigintWireRegex(ctx), ".test("+v+") ? BigInt("+v+") : "+v, CodeE)
}
