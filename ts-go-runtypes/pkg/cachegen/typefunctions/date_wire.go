package typefunctions

import "github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"

// dateFromText reads a date text without an offset as UTC, as the limits of `TF.Date` and the string formats do.
// JavaScript reads it in the zone of the machine. v must be a string already: `endsWith` throws on anything else.
func dateFromText(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	// A time with no offset after it. `endsWith` first: it is the text `toJSON` writes, and skips the regex.
	noOffset := ctx.hoistOnce("reNoOffset", `/^([+-]\d\d)?\d{4}(-\d\d){0,2}[Tt ]\d\d?:[\d:.]+$/`)
	return codenode.Code("new Date(", v, ".endsWith('Z')||!", noOffset, ".test(", v, ")?", v, ":", v, "+'Z')")
}
