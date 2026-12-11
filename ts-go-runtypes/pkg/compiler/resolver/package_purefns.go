package resolver

import (
	"sort"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnindex"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
)

// servePackagePureFns delivers the pure-fn bodies the surviving graph demands from INSTALLED packages
// (purefnindex), emitted into this render's own modules in its emit mode and layout, deps pulled along across
// packages. Runs after Cascade (demand reflects only entries that ship) and before AddMissingStubs (a served
// body never degrades to a stub). An id whose package is not installed belongs to the program (purefn-not-registered from
// validateProgramPureFnDeps); a located package shipping rows but not this id is purefn-not-registered, site-less; nothing
// to serve at all, a missing marker package included, is purefn-package-not-built once per id, so a silent stub never hides the
// edge; an artifact this compiler cannot read is purefn-artifact-unreadable, two artifacts disagreeing on a body purefn-artifact-conflict.
// emitMode is the RENDER's mode, not the session's: the bundled-API mirror renders in `functions` whatever the
// program's mode, and a code string there would be rebuilt with `new Function` at first validation, exactly
// where a bundled client is not allowed to.
func (sess *Session) servePackagePureFns(graph entrymodules.Graph, diagSink *[]diagnostics.Diagnostic, emitMode constants.EmitMode) {
	if sess.pureFnIndex == nil || sess.Program == nil {
		return
	}
	keys := make([]string, 0, len(graph))
	for key := range graph {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	demanded := map[string]bool{}
	var demands []purefnindex.Demand
	for _, key := range keys {
		for _, dep := range graph[key].SoftDeps {
			if demanded[dep] || graph[dep] != nil {
				continue
			}
			demanded[dep] = true
			demands = append(demands, purefnindex.Demand{ID: dep, FromDir: sess.Program.Cwd})
		}
	}
	if len(demands) == 0 {
		return
	}
	result := sess.pureFnIndex.Closure(demands)
	graph.Merge(purefunctions.CollectEntries(result.Entries, emitMode))
	if diagSink == nil {
		return
	}
	appendDiag := func(code string, args ...string) {
		*diagSink = append(*diagSink, diagnostics.New(code, diagnostics.Site{}, args...))
	}
	for _, problem := range result.Problems {
		appendDiag(diagnostics.CodePureFnArtifactUnreadable, problem.File, problem.Reason)
	}
	for _, untyped := range result.UntypedSrc {
		appendDiag(diagnostics.CodePureFnSrcUntyped, untyped.Package, untyped.Reason)
	}
	for _, conflict := range result.Conflicts {
		appendDiag(diagnostics.CodePureFnArtifactConflict, conflict.ID, conflict.Files[0], conflict.Files[1])
	}
	// A built-in that resolves nowhere means no marker package installed: the same unbuilt error as any other.
	for _, id := range result.Unresolved {
		if purefnids.Has(id) {
			appendDiag(diagnostics.CodePureFnDepUnbuilt, id, purefnindex.MarkerPackageName)
		}
	}
	for _, miss := range result.Missing {
		switch {
		// Built means the package ships rows but not this one: a stale reference, not an unbuilt package.
		case miss.Built:
			appendDiag(diagnostics.CodeMissingPureFnDep, miss.ID)
		default:
			appendDiag(diagnostics.CodePureFnDepUnbuilt, miss.ID, miss.Package)
		}
	}
}

// isLibraryPureFnDep reports whether id is owned by an installed package; servePackagePureFns checks such an
// edge against the package's files, so the sink-based validation must not report it as unregistered.
func (sess *Session) isLibraryPureFnDep(id string) bool {
	if sess.pureFnIndex == nil || sess.Program == nil {
		return false
	}
	packageName := purefnindex.PackageOfID(id)
	if packageName == "" {
		return false
	}
	_, ok := sess.pureFnIndex.ResolvePackage(packageName, sess.Program.Cwd)
	return ok
}
