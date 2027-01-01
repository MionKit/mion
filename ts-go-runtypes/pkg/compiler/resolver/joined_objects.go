package resolver

import (
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// joinedObjects reports each object joined with a primitive that a function of root reads, once per joined type.
func (sess *Session) joinedObjects(root *reflection.RunType, refTable map[string]*reflection.RunType) []diskcache.CachedDiagnostic {
	recorder := newFormatProblemRecorder(sess, refTable)
	resolve := func(ref *reflection.RunType) *reflection.RunType { return reflection.ResolveRef(ref, refTable) }
	reported := map[string]bool{}
	report := func(member string, joined ...*reflection.RunType) {
		var objects, primitives []string
		isNew := false
		for _, node := range joined {
			nodeObjects, nodePrimitives := node.FormatAnnotation.Join()
			objects, primitives = append(objects, nodeObjects...), append(primitives, nodePrimitives...)
			isNew = isNew || !reported[node.ID]
			reported[node.ID] = true
		}
		if isNew {
			recorder.EmitDiagnostic(diagnostics.CodeObjectJoinedWithPrimitive, member+reflection.JoinText(objects, primitives))
		}
	}
	reflection.WalkGraph(root, refTable, func(node *reflection.RunType) reflection.WalkAction {
		// What a brand holds is never read.
		if node != root && !isAwaitedReturn(root, node, resolve) && isDropped(node, resolve) || len(node.TypeMeta) > 0 {
			return reflection.WalkSkipChildren
		}
		member := recorder.members[node.ID]
		if arms := spreadJoin(node, resolve); arms != nil {
			report(member, arms...)
		}
		if objects, _ := node.FormatAnnotation.Join(); objects != nil {
			report(member, node)
		}
		recorder.nameParts(node, member)
		return reflection.WalkContinue
	})
	return recorder.findings
}

// spreadJoin returns the union's arms when the user wrote one join, nil when they wrote several.
// TypeScript spreads `({a: 1n} | {b: 1n}) & string` over the arms, so each object meets each primitive.
func spreadJoin(union *reflection.RunType, resolve func(*reflection.RunType) *reflection.RunType) []*reflection.RunType {
	if union.Kind != reflection.KindUnion {
		return nil
	}
	var arms []*reflection.RunType
	objects, primitives := map[string]bool{}, map[string]bool{}
	for _, ref := range union.Children {
		arm := resolve(ref)
		if arm == nil {
			continue
		}
		if armObjects, armPrimitives := arm.FormatAnnotation.Join(); armObjects != nil {
			arms = append(arms, arm)
			objects[strings.Join(armObjects, " & ")] = true
			primitives[strings.Join(armPrimitives, " & ")] = true
		}
	}
	if len(arms) != len(objects)*len(primitives) {
		return nil
	}
	return arms
}

// isAwaitedReturn: a function gives the value its Promise holds.
func isAwaitedReturn(root, node *reflection.RunType, resolve func(*reflection.RunType) *reflection.RunType) bool {
	return root.Return != nil && node.Kind == reflection.KindPromise && node.ID == resolve(root.Return).ID
}

// isDropped: no generated function reads what a method, a symbol key or other non-data holds.
func isDropped(node *reflection.RunType, resolve func(*reflection.RunType) *reflection.RunType) bool {
	class := reflection.NonDataOf(node, resolve)
	return class != reflection.Data && class != reflection.NonDataNever || reflection.MockDrops(node, resolve)
}
