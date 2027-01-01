package resolver

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// joinedObjects reports each object joined with a primitive that a function of root reads, once per member.
func (sess *Session) joinedObjects(root *reflection.RunType, refTable map[string]*reflection.RunType) []diskcache.CachedDiagnostic {
	recorder := newFormatProblemRecorder(sess, refTable)
	resolve := func(ref *reflection.RunType) *reflection.RunType { return reflection.ResolveRef(ref, refTable) }
	reportedByUnion := map[string]bool{}
	reflection.WalkGraph(root, refTable, func(node *reflection.RunType) reflection.WalkAction {
		if node != root && isDropped(node, resolve) {
			return reflection.WalkSkipChildren
		}
		member := recorder.members[node.ID]
		objects, primitives := node.FormatAnnotation.Join()
		if node.Kind == reflection.KindUnion {
			// TypeScript spreads `({a: 1n} | {b: 1n}) & string` over the arms, and the user wrote one join.
			for _, ref := range node.Children {
				if arm := resolve(ref); arm != nil {
					armObjects, armPrimitives := arm.FormatAnnotation.Join()
					objects, primitives = append(objects, armObjects...), append(primitives, armPrimitives...)
					reportedByUnion[arm.ID] = armObjects != nil
				}
			}
		}
		if len(objects) > 0 && !reportedByUnion[node.ID] {
			recorder.EmitDiagnostic(diagnostics.CodeObjectJoinedWithPrimitive, member+reflection.JoinText(objects, primitives))
		}
		recorder.nameParts(node, member)
		return reflection.WalkContinue
	})
	return recorder.findings
}

// isDropped: no function reads what a method, a symbol key or another value that is no data holds.
func isDropped(node *reflection.RunType, resolve func(*reflection.RunType) *reflection.RunType) bool {
	class := reflection.NonDataOf(node, resolve)
	return class != reflection.Data && class != reflection.NonDataNever || reflection.MockDrops(node, resolve)
}
