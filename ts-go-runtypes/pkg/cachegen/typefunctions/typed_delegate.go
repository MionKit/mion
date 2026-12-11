package typefunctions

import (
	"slices"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// typedDelegateOptions are the typed-input (I) sibling's options for a plain wire-side entry under scriptc,
// false when the entry keeps its own body: another target, another family, already the I variant, or a spread
// tuple scriptc's `v as W_<id>` would not check (see reachesSpreadTuple).
func typedDelegateOptions(runType *reflection.RunType, refTable map[string]*reflection.RunType, settings constants.CacheModuleSettings, options []string, opts RenderOpts) ([]string, bool) {
	if !opts.Scriptc || slices.Contains(options, constants.TypedInputOption) {
		return nil, false
	}
	if !opts.FixedTuples && reachesSpreadTuple(runType, refTable) {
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
	// The typed sibling returns T_<id>, so unlike the loose plain body this one needs no `any` result or cast.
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
