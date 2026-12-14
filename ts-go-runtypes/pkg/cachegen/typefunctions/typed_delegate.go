package typefunctions

import (
	"slices"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// typedDelegateOptions returns the typed-input sibling's options; false keeps the entry's own body.
// A spread tuple keeps it too: `v as W_<id>` would not check it (spread-tuple-parse-unchecked).
func typedDelegateOptions(runType *reflection.RunType, refTable map[string]*reflection.RunType, settings constants.CacheModuleSettings, options []string, opts RenderOpts) ([]string, bool) {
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
	if (settings.Tag == "rjs" || settings.Tag == "cjr") && wireRootWrapped(runType) {
		return nil, false
	}
	return typedWireOptions(options), true
}

// renderTypedDelegate does the one checked `v as W_<id>` (`C_<id>` for compact), so the typed sibling's whole body stays
// on scriptc's static tier.
func renderTypedDelegate(runType *reflection.RunType, settings constants.CacheModuleSettings, opts RenderOpts, innerName, factoryName, typedKey string) entryRender {
	typed := opts.EmitMode.EmitsTypes()
	ann := func(text string) string { return tsAnnIf(typed, text) }
	wire := WireTypeRef(runType.ID)
	if familyWireForm(settings.Tag) == wireCompact {
		wire = CompactTypeRef(runType.ID)
	}
	contextLines := "const tf = utl.getRT" + ann("<"+KeyLookupType(typedKey)+">") + "(" + quoteJS(typedKey) + ")" + ann("!") + ".fn"
	// Only the conversion sits in the try: a TypeError the typed body raises itself (`new URL`) stays its own error.
	body := "let w" + ann(": "+wire) + ";" +
		"try{w = v" + ann(" as "+wire) + ";}catch(e){if(!(e instanceof TypeError))throw e;throw utl.invalidShape(e);}" +
		"return tf(w);"
	// The typed sibling returns T_<id>, so no `any` result or cast here.
	innerFn := "function " + innerName + "(v" + ann(": unknown") + ")" + ann(": "+TypeRef(runType.ID)) + "{" + body + "}"
	closure := ClosureTypes{Utl: ann(": RTUtils"), Result: ann(": (v: unknown) => " + TypeRef(runType.ID))}
	createRTFn, factoryBody := WrapClosure(factoryName, innerName, innerFn, contextLines, closure)
	codeArg, createRTFnArg := fnSlots(opts.EmitMode, factoryBody, createRTFn)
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
	return entryRender{args: args, deps: deps}
}
