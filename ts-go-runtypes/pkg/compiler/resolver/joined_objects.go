package resolver

import (
	"slices"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// joinedObjects reports, once per type, each object joined with a primitive or built-in, and each `Partial` built-in, that a
// function of root reads.
// A class that extends a built-in keeps its own node, so it is reported here.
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
			switch joined[0].FormatAnnotation.Name {
			case reflection.JoinedWithPrimitive:
				recorder.EmitDiagnostic(diagnostics.CodeObjectJoinedWithPrimitive, member+reflection.JoinText(objects, bases))
			case reflection.JoinedWithBuiltin:
				recorder.EmitDiagnostic(diagnostics.CodeObjectJoinedWithBuiltin, member+reflection.JoinText(objects, bases))
			case reflection.PartialOfBuiltin:
				recorder.EmitDiagnostic(diagnostics.CodePartialOfBuiltin, member+"`"+objects[0]+"`", bases[0])
			}
		}
	}
	// A class that adds only methods to a built-in has no data member, so its holder would count as unread.
	resolveAsData := func(ref *reflection.RunType) *reflection.RunType {
		node := resolve(ref)
		if node != nil && reflection.ExtendedBuiltin(node, resolve) != "" {
			return &reflection.RunType{Kind: reflection.KindObject, ID: node.ID}
		}
		return node
	}
	reflection.WalkGraph(root, refTable, func(node *reflection.RunType) reflection.WalkAction {
		if isUnread(root, node, resolveAsData) {
			return reflection.WalkSkipChildren
		}
		member := recorder.members[node.ID]
		if arms := spreadJoin(node, resolve); arms != nil {
			report(member, arms...)
		}
		if objects, _ := node.FormatAnnotation.Join(); objects != nil {
			report(member, node)
		} else if builtin := reflection.ExtendedBuiltin(node, resolve); builtin != "" && !sess.hasSerializer(node) {
			recorder.EmitDiagnostic(diagnostics.CodeObjectJoinedWithBuiltin,
				member+className(node)+" extends `"+builtin+"` and is not registered with both `serialize` and `deserialize`")
		}
		recorder.nameParts(node, member)
		return reflection.WalkSkipBrand
	})
	return recorder.findings
}

// spreadJoin returns the union's arms when the user wrote one join, nil when they wrote several.
// TypeScript spreads `({a: 1n} | {b: 1n}) & string` over the arms, so each object meets each base.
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
			// TypeScript never spreads a `Partial`, so each is one the user wrote.
			if arm.FormatAnnotation.Name == reflection.PartialOfBuiltin {
				continue
			}
			// Each kind has a message of its own.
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

func className(class *reflection.RunType) string {
	if strings.HasPrefix(class.TypeName, ast.InternalSymbolNamePrefix) {
		return "an unnamed class"
	}
	return "class `" + class.TypeName + "`"
}

// hasSerializer scans the whole program, as any file can register; without `deserialize` the class is read back empty.
// Only a generic class goes by its name: at run time one registration covers every `Range<T>`, each with its own id.
func (sess *Session) hasSerializer(class *reflection.RunType) bool {
	sess.scanAllProgramFiles()
	return slices.ContainsFunc(sess.sites, func(site protocol.Site) bool {
		if site.ClassReg == nil || !site.ClassReg.HasSerialize || !site.ClassReg.HasDeserialize {
			return false
		}
		if site.ClassReg.ClassID == class.ID {
			return true
		}
		if site.ClassReg.ImportProblem != genericClassProblem {
			return false
		}
		registered := sess.cache.NodesView()[site.ClassReg.ClassID]
		return registered != nil && registered.TypeName == class.TypeName
	})
}
