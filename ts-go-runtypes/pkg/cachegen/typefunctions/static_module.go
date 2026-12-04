package typefunctions

import (
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// renderStaticEntry renders one emitMode static module body: its context lines and ONE exported function.
func renderStaticEntry(walker *Walker, runType *reflection.RunType, settings constants.CacheModuleSettings, cacheTag, innerPrefix string,
	isNoop, diskCacheable bool, opts RenderOpts) entryRender {
	sig, _ := staticSignatureFor(walker.FamilyTag)
	if refusal := staticRefusal(sig, runType, walker); refusal != "" {
		var args []string
		if refusal == diagnostics.CodeStaticUnknownKeysStrict {
			args = []string{"<root>"}
		}
		walker.EmitDiagnostic(refusal, args...)
		return entryRender{argsText: renderStaticThrowEntry(walker, "["+refusal+"] "+settings.Tag+" has no static form"), findings: walker.findings}
	}
	if isNoop {
		argsText := "export " + renderStaticFunction(walker.FnName, sig, walker.staticTypes, walker.argNames(), walker.staticTypes.spell(sig.identity))
		if diskCacheable {
			writeCachedEntry(runType, settings, cacheTag, innerPrefix, argsText, nil, walker.elidedDependencies, nil, nil, true, walker.findings, opts)
		}
		return entryRender{argsText: argsText, isNoop: true, findings: walker.findings, elided: walker.elidedDependencies}
	}
	var body strings.Builder
	for _, line := range walker.ContextItems.liveIn(walker.Code) {
		body.WriteString(line)
		body.WriteString(";\n")
	}
	innerFn := walker.staticDecl
	body.WriteString("export ")
	body.WriteString(innerFn)
	argsText := body.String()
	deps := append([]string(nil), walker.RTDependencies...)
	crossFamilyDeps := append([]string(nil), walker.CrossFamilyDeps...)
	if opts.PureFnDepSink != nil {
		for _, dep := range walker.PureFnDependencies {
			*opts.PureFnDepSink = append(*opts.PureFnDepSink, PureFnDepUse{Dep: dep, Sites: walker.rootProvenance})
		}
	}
	pureFnDeps := pureFnDepKeys(walker.PureFnDependencies)
	if diskCacheable {
		writeCachedEntry(runType, settings, cacheTag, innerPrefix, argsText, deps, walker.elidedDependencies, crossFamilyDeps, pureFnDeps, false, walker.findings, opts)
	}
	return entryRender{argsText: argsText, deps: deps, crossFamilyDeps: crossFamilyDeps, pureFnDeps: pureFnDeps, findings: walker.findings, elided: walker.elidedDependencies}
}

// staticRefusal is the code refusing this family's live body for runType, empty when it has a static form.
func staticRefusal(sig staticSignature, runType *reflection.RunType, walker *Walker) string {
	if sig.refused == diagnostics.CodeStaticUnknownKeysStrict && !holdsDeclaredKeys(runType, walker.RefTable) {
		return ""
	}
	return sig.refused
}

// holdsDeclaredKeys reports a declared property anywhere in the type: the undeclared keys beside it are a runtime-typed read.
func holdsDeclaredKeys(root *reflection.RunType, refTable map[string]*reflection.RunType) bool {
	found := false
	reflection.WalkGraph(root, refTable, func(node *reflection.RunType) reflection.WalkAction {
		if node.Kind == reflection.KindPropertySignature || node.Kind == reflection.KindProperty {
			found = true
			return reflection.WalkStop
		}
		return reflection.WalkContinue
	})
	return found
}

// staticRefusalFinding is the first static refusal a static walker reported, the reason its function cannot be built.
func staticRefusalFinding(walker *Walker) (diskcache.CachedDiagnostic, bool) {
	if !walker.Static {
		return diskcache.CachedDiagnostic{}, false
	}
	for _, finding := range walker.findings {
		if diagnostics.Definitions[finding.Code].Family == diagnostics.FamilyStatic {
			return finding, true
		}
	}
	return diskcache.CachedDiagnostic{}, false
}

// renderStaticThrowEntry is an always-throw entry as a static function: it keeps the family's params and returns never.
func renderStaticThrowEntry(walker *Walker, message string) string {
	sig, _ := staticSignatureFor(walker.FamilyTag)
	never := sig
	never.result = "never"
	return "export " + renderStaticFunction(walker.FnName, never, walker.staticTypes, walker.argNames(), "throw new Error("+jsquote.Single(message)+")")
}
