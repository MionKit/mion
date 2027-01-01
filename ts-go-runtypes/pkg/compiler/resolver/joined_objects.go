package resolver

import (
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// joinedObjects reports each object joined with a primitive or a built-in that a function of root reads, once per joined type.
func (sess *Session) joinedObjects(root *reflection.RunType, refTable map[string]*reflection.RunType) []diskcache.CachedDiagnostic {
	recorder := newFormatProblemRecorder(sess, refTable)
	resolve := func(ref *reflection.RunType) *reflection.RunType { return reflection.ResolveRef(ref, refTable) }
	reported := map[string]bool{}
	report := func(member string, joined ...*reflection.RunType) {
		var objects, bases []string
		isNew := false
		for _, node := range joined {
			nodeObjects, nodeBases := node.FormatAnnotation.Join()
			objects, bases = append(objects, nodeObjects...), append(bases, nodeBases...)
			isNew = isNew || !reported[node.ID]
			reported[node.ID] = true
		}
		if isNew {
			code := diagnostics.CodeObjectJoinedWithPrimitive
			if joined[0].FormatAnnotation.Name == reflection.JoinedWithBuiltin {
				code = diagnostics.CodeObjectJoinedWithBuiltin
			}
			recorder.EmitDiagnostic(code, member+reflection.JoinText(objects, bases))
		}
	}
	reflection.WalkGraph(root, refTable, func(node *reflection.RunType) reflection.WalkAction {
		if isUnread(root, node, resolve) {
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
		return reflection.WalkSkipBrand
	})
	return recorder.findings
}

// spreadJoin returns the union's arms when the user wrote one join, nil when they wrote several.
// TypeScript spreads `({a: 1n} | {b: 1n}) & string` over the arms, so each object meets each primitive or built-in.
func spreadJoin(union *reflection.RunType, resolve func(*reflection.RunType) *reflection.RunType) []*reflection.RunType {
	if union.Kind != reflection.KindUnion {
		return nil
	}
	var arms []*reflection.RunType
	objects, bases := map[string]bool{}, map[string]bool{}
	for _, ref := range union.Children {
		arm := resolve(ref)
		if arm == nil {
			continue
		}
		if armObjects, armBases := arm.FormatAnnotation.Join(); armObjects != nil {
			// The two have a message each.
			if len(arms) > 0 && arms[0].FormatAnnotation.Name != arm.FormatAnnotation.Name {
				return nil
			}
			arms = append(arms, arm)
			objects[strings.Join(armObjects, " & ")] = true
			bases[strings.Join(armBases, " & ")] = true
		}
	}
	if len(arms) != len(objects)*len(bases) {
		return nil
	}
	return arms
}

// isUnread: no generated function of root reads what a method, a symbol key or other non-data holds.
func isUnread(root, node *reflection.RunType, resolve func(*reflection.RunType) *reflection.RunType) bool {
	// A function gives the value its Promise holds.
	isAwaited := root.Return != nil && node.Kind == reflection.KindPromise && node.ID == resolve(root.Return).ID
	if node == root || isAwaited {
		return false
	}
	class := reflection.NonDataOf(node, resolve)
	return class != reflection.Data && class != reflection.NonDataNever || reflection.MockDrops(node, resolve)
}
