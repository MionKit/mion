package typefunctions

import (
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// emitParentUnknownKeyErrors reports at most ctx.MaxUnknownKeys() `never` errors per object, then one
// `tooManyUnknownKeys`, so a body full of extra keys stays a small report.
// ⚠️ THE CALLER OWNS THE OBJECT GUARD: a second one would emit on every object node (pinned by
// TestCheckUnknowns_DoesNotDoubleGuardObjects); strictObjectKeyAssertion avoids it on validate too.
// On the count path a node with no prop error reports keys only when validate's count is off, so both agree;
// an off count on a plain object with no unknown name (a prop the count cannot see) gets one `shapeExpected` entry.
// A node with a prop error lists every unknown name. `prologue` must run before the property checks.
func emitParentUnknownKeyErrors(rt *reflection.RunType, ctx *EmitContext, shapeExpected string) (prologue string, code *codenode.Node) {
	if objectHasIndexSignature(rt, ctx) {
		return "", nil
	}
	unknownValue := callCheckUnknownPropertiesForHas(rt, ctx, true)
	if unknownValue == nil {
		return "", nil
	}
	unknownVar := ctx.NextLocalVar("unk")
	indexVar := ctx.NextLocalVar("iu")
	limit := strconv.Itoa(ctx.MaxUnknownKeys())
	var reportBuilder codenode.Builder
	reportBuilder.Text("const ", unknownVar, " = ")
	reportBuilder.Node(unknownValue)
	reportBuilder.Text(";for (let ", indexVar, " = 0; ", indexVar, " < ", unknownVar, ".length && ", indexVar, " < ", limit, "; ", indexVar, "++) {")
	reportBuilder.Node(callRTErr(ctx, "never", textNode(unknownVar+"["+indexVar+"]")))
	reportBuilder.Text("}if (", unknownVar, ".length > ", limit, ") ")
	reportBuilder.Node(callRTErr(ctx, "tooManyUnknownKeys", nil))
	report := reportBuilder.Done()
	keyCount, ok := countFastPathN(rt, ctx)
	if !ok {
		return "", report
	}
	errArg := ctx.ArgName("εrr")
	startVar := ctx.NextLocalVar("ne")
	prologue = "const " + startVar + " = " + errArg + ".length"
	clean := errArg + ".length === " + startVar
	var check codenode.Builder
	check.Text("if (!(", clean, ") || !(")
	check.Node(emitCountKeys(ctx, ctx.Accessor(), keyCount))
	check.Text(")) {")
	check.Node(report)
	check.Add(";if ("+clean+" && ", emitPlainObject(ctx.Accessor()), ") ")
	check.Node(callRTErr(ctx, shapeExpected, nil))
	check.Text("}")
	return prologue, check.Done()
}
