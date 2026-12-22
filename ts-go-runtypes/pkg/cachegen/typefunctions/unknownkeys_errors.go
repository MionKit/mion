package typefunctions

import (
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// emitParentUnknownKeyErrors emits the `never` errors for `validationErrorsStrict`, at most ctx.MaxUnknownKeys() per
// object, then one `tooManyUnknownKeys` entry so a body full of extra keys stays a small report.
// It returns nothing when an index signature declares every key or the shape declares no names.
// ⚠️ THE CALLER OWNS THE OBJECT GUARD: the fused family already sits inside emitObjectValidationErrors' guard, and a
// second one would emit on every object node, which strictObjectKeyAssertion also avoids on validate.
// Pinned by TestCheckUnknowns_DoesNotDoubleGuardObjects.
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
	// The segment is the key VARIABLE, the key being a runtime value.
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
