package typefunctions

import "github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"

// dateFromText reads a date text without an offset as UTC, as date limits do; JavaScript uses the machine's zone.
// v must be a string already: `endsWith` throws on anything else.
func dateFromText(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	// Matches a time with no offset. `endsWith` goes first, so the text `toJSON` writes skips the regex.
	noOffset := ctx.hoistOnce("reNoOffset", `/^([+-]\d\d)?\d{4}(-\d\d){0,2}[Tt ]\d\d?:[\d:.]+$/`)
	return codenode.Code("new Date(", v, ".endsWith('Z')||!", noOffset, ".test(", v, ")?", v, ":", v, "+'Z')")
}
