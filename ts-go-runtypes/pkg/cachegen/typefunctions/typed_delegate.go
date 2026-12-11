package typefunctions

import (
	"slices"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// typedDelegateOptions are the typed-input (I) sibling's options for a plain wire-side entry under scriptc,
// false when the entry keeps its own body: another target, another family, or already the I variant.
func typedDelegateOptions(settings constants.CacheModuleSettings, options []string, opts RenderOpts) ([]string, bool) {
	if !opts.Scriptc || slices.Contains(options, constants.TypedInputOption) {
		return nil, false
	}
	op, ok := operations.ByFamilyTag(settings.Tag)
	if !ok || !op.SupportsTypedWire() {
		return nil, false
	}
	return typedWireOptions(options), true
}

// renderTypedDelegate is a plain wire-side entry over its I sibling: the one checked conversion `v as W_<id>`
// runs here, so the whole typed body, nested children included, stays on scriptc's static tier.
func renderTypedDelegate(runType *reflection.RunType, settings constants.CacheModuleSettings, opts RenderOpts, innerName, factoryName, typedKey string) entryRender {
	typed := opts.EmitMode.EmitsTypes()
	ann := func(text string) string { return tsAnnIf(typed, text) }
	wire := WireTypeRef(runType.ID)
	contextLines := "const tf = utl.getRT" + ann("<"+KeyLookupType(typedKey)+">") + "(" + quoteJS(typedKey) + ")" + ann("!") + ".fn"
	// Only the conversion sits in the try: a TypeError the typed body raises itself (`new URL`) stays its own error.
	body := "let w" + ann(": "+wire) + ";" +
		"try{w = v" + ann(" as "+wire) + ";}catch(e){if(!(e instanceof TypeError))throw e;throw utl.invalidShape(e);}" +
		"return tf(w);"
	innerFn := "function " + innerName + "(v" + ann(": unknown") + ")" + ann(": "+innerResultFor(settings.Tag, runType.ID, false)) + "{" + body + "}"
	createRTFn, factoryBody := WrapClosure(factoryName, innerName, innerFn, contextLines, closureTypesFor(typed, settings.Tag, runType.ID, false))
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
