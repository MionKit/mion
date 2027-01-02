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
	if family.typedWire == typedWireParse && reachesParseOverride(runType, refTable) {
		return nil, false
	}
	// A root undefined restore ignores its input, and the decoder hands it the `[null]` envelope, not its wire type.
	if family.typedWire == typedWireRestore && wireRootWrapped(runType) {
		return nil, false
	}
	return typedWireOptions(options), true
}

// checkedWireBody takes read already cast to wire.
// Only the conversion sits in the try: a TypeError the typed body raises itself (`new URL`) stays its own error.
func checkedWireBody(utl *codenode.Accessor, wire *codenode.TSType, read, typedFn *codenode.Node) *codenode.Node {
	return codenode.Code("let w", codenode.Annotation(wire, false), ";try{w=", read,
		"}catch(e){if(!(e instanceof TypeError))throw e;throw ", utl, ".invalidShape(e)}return ", typedFn, "(w);")
}

// renderTypedDelegate does the one checked `v as W_<id>` / `C_<id>`, keeping the typed sibling on scriptc's static tier.
func renderTypedDelegate(runType *reflection.RunType, settings constants.CacheModuleSettings, opts RenderOpts, innerName, typedKey string) entryRender {
	typed, refs := opts.EmitMode.EmitsTypes(), refsOf(runType.ID)
	ts, utl, v := tsOnly(typed), newUtl(), codenode.Argument("v")
	wire := ts.name(familyWireName(settings.Tag, runType.ID))
	sig, known := lookupSignature(typedKey)
	typedFn := codenode.Const("tf", codenode.Code(rtLookup(utl, typed && known, sig, refs, typedKey), ".fn"))
	// The typed sibling returns T_<id>, so no `any` result here.
	innerFn := codenode.Function(codenode.FunctionCode{
		Name: codenode.FunctionName(innerName), Params: []codenode.Param{{Local: v, Type: ts.only(typeUnknown)}}, Result: ts.name(valueName(runType.ID)),
		Body: checkedWireBody(utl, wire, v.As(wire, 0).Node(), typedFn.Reference()),
	})
	delegate := newFactory(innerName, utl, []*codenode.Node{typedFn.Node()}, innerFn)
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
