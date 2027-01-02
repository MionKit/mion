package resolver

import (
	"maps"
	"slices"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype/typeid"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// patchedBuiltinDiagnostics warns where a call's functions read a built-in the project's own files add data members to.
func (sess *Session) patchedBuiltinDiagnostics(sites []protocol.Site) []diagnostics.Diagnostic {
	if sess == nil || sess.cache == nil || sess.Program == nil {
		return nil
	}
	if sess.patchedBuiltins == nil {
		sess.patchedBuiltins = typeid.PatchedBuiltins(sess.checker, func(sourceFile *ast.SourceFile) bool {
			return !sess.Program.TS.IsSourceFileFromExternalLibrary(sourceFile) &&
				!sess.Program.TS.IsSourceFileDefaultLibrary(sourceFile.Path()) && !sess.Program.EnvironmentFile(sourceFile)
		})
	}
	if len(sess.patchedBuiltins) == 0 {
		return nil
	}
	refTable := sess.cache.NodesView()
	resolve := func(ref *reflection.RunType) *reflection.RunType { return reflection.ResolveRef(ref, refTable) }
	var out []diagnostics.Diagnostic
	for _, site := range sites {
		root := refTable[site.ID]
		if root == nil || !demandsTypeFunction(site) {
			continue
		}
		read := map[string]bool{}
		reflection.WalkGraph(root, refTable, func(node *reflection.RunType) reflection.WalkAction {
			if isUnread(root, node, resolve) {
				return reflection.WalkSkipChildren
			}
			if name := reflection.BuiltinName(node); len(sess.patchedBuiltins[name]) > 0 {
				read[name] = true
			}
			return reflection.WalkSkipBrand
		})
		for _, name := range slices.Sorted(maps.Keys(read)) {
			out = append(out, diagnostics.New(diagnostics.CodePatchedMemberDropped, sess.offsetSite(site.File, site.Pos),
				"`"+strings.Join(sess.patchedBuiltins[name], "`, `")+"`", name))
		}
	}
	return out
}
