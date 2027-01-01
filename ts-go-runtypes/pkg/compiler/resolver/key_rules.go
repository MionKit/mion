package resolver

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// keyRuleConflicts reports each object that a function of root reads and whose key rules mion cannot tell apart.
func (sess *Session) keyRuleConflicts(root *reflection.RunType, refTable map[string]*reflection.RunType) []diskcache.CachedDiagnostic {
	recorder := newFormatProblemRecorder(sess, refTable)
	resolve := func(ref *reflection.RunType) *reflection.RunType { return reflection.ResolveRef(ref, refTable) }
	resolveRead := readPartsOnly(resolve)
	rootNode := resolveRead(root)
	reflection.WalkGraphResolved(rootNode, resolveRead, func(node *reflection.RunType) reflection.WalkAction {
		if isUnread(rootNode, node, resolve) {
			return reflection.WalkSkipChildren
		}
		member := recorder.members[node.ID]
		if conflict := typefunctions.ConflictingKeyRules(node, resolve); conflict != nil {
			first, second := conflict.First, conflict.Second
			recorder.EmitDiagnostic(diagnostics.CodeKeyRulesConflict, member, first.Key, second.Key, conflict.ReadAs, first.Value, second.Value)
		}
		recorder.nameParts(node, member)
		return reflection.WalkSkipBrand
	})
	return recorder.findings
}
