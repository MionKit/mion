package typefunctions

import (
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// StaticDataFindings lists the data a static build refuses in a site's type, skipping the members the emitters skip.
// rootParams exempts a route's root params tuple, which its functions take as the object `TP_<id>`. routeSlot marks
// a route helper's slot, a fast path no untyped data may reach.
func StaticDataFindings(node *reflection.RunType, opts RenderOpts, rootParams, routeSlot bool) []diskcache.CachedDiagnostic {
	walker := NewWalker(&reflection.RunType{}, "static", ValidateEmitter{})
	walker.RefTable = opts.RefTable
	walker.facts = opts.Facts
	walk := staticDataWalk{ctx: walker.getEmitContext(walker.Vλl), visited: map[string]bool{}, seen: map[string]bool{}, rootParams: rootParams, routeSlot: routeSlot, mionClass: opts.MionClass}
	walk.visit(node, "")
	return walk.findings
}

type staticDataWalk struct {
	ctx        *EmitContext
	rootParams bool
	routeSlot  bool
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
	if node.Kind == reflection.KindClass && IsAnyRpcError(node, walk.ctx.ResolveRef) && !walk.slotRoot(path) {
		// Checked before the visited skip: a catch-all met first at a slot root is still refused deeper.
		walk.report(diagnostics.CodeStaticDataUntyped, path+".errorData")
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
			// Untyped data needs a real type, except the AnyRpcError catch-all, checked by path above.
			untyped := untypedErrorData(node, walk.ctx.ResolveRef)
			if untyped && !IsAnyRpcError(node, walk.ctx.ResolveRef) {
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

// slotRoot reports a thrown errors slot root, the one place the AnyRpcError catch-all sends untyped errorData:
// the root itself (`mion@platformError`) or a root record's value (`@thrownErrors`), never a route helper slot.
func (walk *staticDataWalk) slotRoot(path string) bool {
	return !walk.routeSlot && walk.unionDepth == 0 && (path == "" || path == "[key]")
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
