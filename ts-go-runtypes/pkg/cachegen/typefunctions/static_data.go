package typefunctions

import (
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// StaticDataFindings lists the data a static build refuses in a site's type, skipping the members the emitters skip.
// rootParams exempts a route's root params tuple, which its functions take as the object `TP_<id>`.
// noSlotRoot: no thrown errors slot here, as in a route helper (a fast path) or a JSON reader (the slot is only sent).
func StaticDataFindings(node *reflection.RunType, opts RenderOpts, rootParams, noSlotRoot bool) []diskcache.CachedDiagnostic {
	walker := NewWalker(&reflection.RunType{}, "static", ValidateEmitter{})
	walker.RefTable = opts.RefTable
	walker.facts = opts.Facts
	walk := staticDataWalk{ctx: walker.getEmitContext(walker.Vλl), visited: map[string]bool{}, seen: map[string]bool{}, rootParams: rootParams, noSlotRoot: noSlotRoot, mionClass: opts.MionClass}
	walk.visit(node, "")
	return walk.findings
}

type staticDataWalk struct {
	ctx        *EmitContext
	rootParams bool
	noSlotRoot bool
	// unionDepth counts the unions around the visit: a union member shares its union's path, never a slot root.
	unionDepth int
	mionClass  func(*reflection.RunType) bool
	visited    map[string]bool
	seen       map[string]bool
	findings   []diskcache.CachedDiagnostic
}

func (walk *staticDataWalk) report(code string, args ...string) {
	key := code + "\x00" + args[0]
	if walk.seen[key] {
		return
	}
	walk.seen[key] = true
	walk.findings = append(walk.findings, diskcache.CachedDiagnostic{Code: code, Args: args})
}

func staticDataPath(path string) string {
	if path == "" {
		return "(root)"
	}
	return path
}

func (walk *staticDataWalk) visit(ref *reflection.RunType, path string) {
	node := walk.ctx.ResolveRef(ref)
	if node == nil {
		return
	}
	if node.ID != "" {
		// A type seen once is reported once, at the first path that reached it.
		if walk.visited[node.ID] {
			return
		}
		walk.visited[node.ID] = true
	}
	if nonDataOf(node, walk.ctx) != reflection.Data {
		return
	}
	for _, meta := range node.TypeMeta {
		// The type module prints a brand's members, so an `any` there is as untyped as one in the data.
		if reachesNode(meta, walk.ctx.ResolveRef, isWrittenUntyped) {
			walk.report(diagnostics.CodeStaticDataUntyped, staticDataPath(path+"<brand>"))
			break
		}
	}
	switch node.Kind {
	case reflection.KindAny, reflection.KindUnknown, reflection.KindObject:
		walk.report(diagnostics.CodeStaticDataUntyped, staticDataPath(path))
	case reflection.KindProperty, reflection.KindPropertySignature, reflection.KindTupleMember:
		if node.Child != nil {
			walk.visit(node.Child, path)
		}
	case reflection.KindArray:
		if node.Child != nil {
			walk.visit(node.Child, path+"[]")
		}
	case reflection.KindUnion:
		walk.unionDepth++
		for _, member := range node.Children {
			walk.visit(member, path)
		}
		walk.unionDepth--
	case reflection.KindTuple:
		walk.visitTuple(node, path)
	case reflection.KindClass:
		switch node.SubKind {
		case reflection.SubKindMap:
			inner := iterableInnerTypes(node, walk.ctx)
			walk.visit(inner[0], path+"<key>")
			walk.visit(inner[1], path+"<value>")
		case reflection.SubKindSet:
			walk.visit(iterableInnerTypes(node, walk.ctx)[0], path+"<item>")
		case reflection.SubKindNone:
			if walk.mionClass == nil || !walk.mionClass(node) {
				walk.report(diagnostics.CodeStaticDataClassInstance, staticDataPath(path), node.TypeName)
				return
			}
			untyped := untypedErrorData(node, walk.ctx.ResolveRef)
			if untyped && !(walk.slotRoot(path) && IsAnyRpcError(node, walk.ctx.ResolveRef)) {
				walk.report(diagnostics.CodeStaticDataUntyped, path+".errorData")
			}
			// A mion error sends its wire members: a typed errorData is data like any other.
			members, _ := mionClassMembers(node, walk.ctx)
			for _, member := range members {
				if member.Child != nil && !(untyped && member.Name == "errorData") {
					walk.visit(member.Child, path+"."+member.Name)
				}
			}
		}
	case reflection.KindObjectLiteral, reflection.KindIndexSignature:
		walk.visitObject(node, path)
	}
}

// slotRoot reports where the catch-all may send untyped errorData: `mion@platformError` or an `@thrownErrors` value.
func (walk *staticDataWalk) slotRoot(path string) bool {
	return !walk.noSlotRoot && walk.unionDepth == 0 && (path == "" || path == "[key]")
}

func (walk *staticDataWalk) visitTuple(node *reflection.RunType, path string) {
	var members []*reflection.RunType
	optional, rest := false, false
	for _, childRef := range node.Children {
		if member := walk.ctx.ResolveRef(childRef); member != nil && member.Kind == reflection.KindTupleMember {
			members = append(members, member)
			optional = optional || member.Optional
			rest = rest || isRestTupleMember(member)
		}
	}
	// A rest tuple whose slots share one type is an array of that type on the wire (S6).
	if (optional || (rest && !sameSlotType(members, walk.ctx))) && !(walk.rootParams && path == "") {
		walk.report(diagnostics.CodeStaticDataTupleLayout, staticDataPath(path))
	}
	for i, member := range members {
		if member.Child != nil {
			walk.visit(member.Child, path+"["+strconv.Itoa(i)+"]")
		}
	}
}

// sameSlotType reports every slot of a tuple holding the one type.
func sameSlotType(members []*reflection.RunType, ctx *EmitContext) bool {
	id := ""
	for _, member := range members {
		child := ctx.ResolveRef(member.Child)
		if child == nil || child.ID == "" || (id != "" && child.ID != id) {
			return false
		}
		id = child.ID
	}
	return true
}

func (walk *staticDataWalk) visitObject(node *reflection.RunType, path string) {
	members := []*reflection.RunType{node}
	if node.Kind == reflection.KindObjectLiteral {
		members = objectMembers(node)
	}
	data, named, indexed := 0, false, false
	for _, memberRef := range members {
		member := walk.ctx.ResolveRef(memberRef)
		if member == nil || member.IsStatic || isMethodMember(member.Kind) || member.Child == nil {
			continue
		}
		switch member.Kind {
		case reflection.KindIndexSignature:
			// The wire drops a symbol key or a function value, as wireObject does.
			if value := walk.ctx.ResolveRef(member.Child); value == nil || isSymbolKeyedIndexSig(member, walk.ctx) || isCallableValue(value, walk.ctx) {
				continue
			}
			data++
			indexed = true
			walk.visit(member.Child, path+"[key]")
		case reflection.KindProperty, reflection.KindPropertySignature:
			value := walk.ctx.ResolveRef(member.Child)
			if value == nil || nonDataOf(value, walk.ctx) != reflection.Data {
				continue
			}
			data++
			named = true
			walk.visit(member.Child, path+"."+member.Name)
		}
	}
	if named && indexed {
		walk.report(diagnostics.CodeStaticDataMixedKeys, staticDataPath(path))
	}
	if data == 0 {
		// `{}` names no member: any non nullish value passes it, so it has no typed shape.
		walk.report(diagnostics.CodeStaticDataUntyped, staticDataPath(path))
	}
}

// reachesNode reports whether pick holds for a node reachable from ref, a brand's TypeMeta included.
func reachesNode(ref *reflection.RunType, resolve func(*reflection.RunType) *reflection.RunType, pick func(*reflection.RunType) bool) bool {
	seen := map[*reflection.RunType]bool{}
	var reach func(*reflection.RunType) bool
	reach = func(ref *reflection.RunType) bool {
		node := resolve(ref)
		if node == nil || seen[node] {
			return false
		}
		seen[node] = true
		if pick(node) {
			return true
		}
		found := false
		node.EachRefSlot(func(child *reflection.RunType) { found = found || reach(child) })
		return found
	}
	return reach(ref)
}

// isWrittenUntyped is a written `any` or `unknown`.
func isWrittenUntyped(node *reflection.RunType) bool {
	return node.Kind == reflection.KindAny || node.Kind == reflection.KindUnknown
}

// isBranded is a primitive carrying a brand, `string & {__brand: 'x'}`: its type module prints the brand's members.
func isBranded(node *reflection.RunType) bool {
	return len(node.TypeMeta) > 0
}
