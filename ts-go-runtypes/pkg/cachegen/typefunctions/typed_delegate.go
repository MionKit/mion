package typefunctions

import (
	"slices"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// typedDelegateOptions returns the typed-input sibling's options; false keeps the entry's own body.
// A spread tuple keeps it too: `v as W_<id>` would not check it (spread-tuple-parse-unchecked).
func typedDelegateOptions(runType *reflection.RunType, refTable map[string]*reflection.RunType, settings constants.CacheModuleSettings, family FamilyOptions, options []string, opts RenderOpts) ([]string, bool) {
	if !opts.Profile.TypedDecodeDelegates() || slices.Contains(options, constants.TypedInputOption) {
		return nil, false
	}
	if untypedSpreadWire(opts.Profile, opts.FixedTuples, runType, refTable) {
		return nil, false
	}
	op, ok := operations.ByFamilyTag(settings.Tag)
	if !ok || !op.SupportsTypedWire() {
		return nil, false
	}
	// A root undefined restore ignores its input, and the decoder hands it the `[null]` envelope, not its wire type.
	if family.typedWire == typedWireRestore && wireRootWrapped(runType) {
		return nil, false
	}
	return typedWireOptions(options), true
}

// untypedInput is the delegate's outer fn type.
var untypedInput = tsSignature{param: "v", input: rowUnknown, result: rowValue}

// renderTypedDelegate does the one checked `v as W_<id>` / `C_<id>`, so the typed sibling's body stays on scriptc's static tier.
func renderTypedDelegate(runType *reflection.RunType, settings constants.CacheModuleSettings, opts RenderOpts, innerName, typedKey string) entryRender {
	walker := &Walker{Typed: opts.EmitMode.EmitsTypes()}
	wire, value := walker.named(familyWireName(settings.Tag, runType.ID)), walker.valueRef(runType.ID)
	sig, known := lookupSignature(typedKey)
	typedFn := codenode.Const("tf", codenode.Code(rtLookup(walker.Typed && known, sig, refsOf(runType.ID), typedKey), ".fn"))
	// Only the conversion sits in the try: a TypeError the typed body raises itself (`new URL`) stays its own error.
	// The typed sibling returns T_<id>, so no `any` result or cast here.
	innerFn := codenode.Code("function "+innerName+"(v"+walker.tsAnn(": unknown")+")", walker.tsSpan(": ", value), "{let w", walker.tsSpan(": ", wire),
		";try{w = v", walker.tsSpan(" as ", wire), ";}catch(e){if(!(e instanceof TypeError))throw e;throw utl.invalidShape(e);}return ",
		typedFn.Reference(), "(w);}")
	types := ClosureTypes{Utl: walker.ts().only(typeRTUtils), Result: walker.ts().only(untypedInput.fnType(refsOf(runType.ID)))}
	delegate := newFactory(innerName, []*codenode.Node{typedFn.Node()}, innerFn, types)
	codeArg, createRTFnArg, typeNames := delegate.slots(opts.EmitMode)
	deps := []string{typedKey}
	args := []string{
		quoteJS(innerName),
		quoteJS(rtTypeName(runType)),
		codeArg,
		boolJS(false),
		rtDependenciesSlot(deps, nil),
		pureFnDepsJS(nil),
		createRTFnArg,
	}
	return entryRender{args: args, deps: deps, typeNames: typeNames}
}
