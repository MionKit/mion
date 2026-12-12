package resolver

import (
	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// scriptc gives a data type a function slot once a value with an optional function member flows into it, even through
// other types first, then refuses to JSON.stringify it (SC3001). The `unknown` cast that dodges it costs encode speed,
// so only an encoded type such a flow reaches, or one holding it, gets it. Typed output is what scriptc builds, with or
// without its target.

// encodedRoot is one encoder site's type under the checker that resolved it.
type encodedRoot struct {
	owner        *checker.Checker
	typeArgument *checker.Type
}

// stringifyFlow is a value of type actual met where the code expects `expected`; a nil actual is a generic value.
type stringifyFlow struct {
	expected, actual *checker.Type
}

// stringifyCastMemo holds one checker's scan; checkers never mix types.
type stringifyCastMemo struct {
	// tainted starts as the types with an optional function member and grows with every type a flow carries one into;
	// received holds only the grown part.
	tainted, received map[*checker.Type]bool
	reach             map[*checker.Type][]*checker.Type
}

// noteScriptcStringifyRoot records an encoder site's type; an id with a typeless site keeps the cast.
func (sess *Session) noteScriptcStringifyRoot(id string, owner *checker.Checker, typeArgument *checker.Type, demand []protocol.SiteDemand) {
	if !sess.opts.EmitMode.EmitsTypes() || !demandsJsonEncoder(demand) {
		return
	}
	if sess.scriptcEncodedRoots == nil {
		sess.scriptcEncodedRoots = map[string][]encodedRoot{}
	}
	sess.scriptcEncodedRoots[id] = append(sess.scriptcEncodedRoots[id], encodedRoot{owner, typeArgument})
	sess.plainStringifyIDs = nil
}

func demandsJsonEncoder(demand []protocol.SiteDemand) bool {
	for _, siteDemand := range demand {
		if composite, ok := constants.JsonCompositeByTag(siteDemand.FamilyTag); ok && composite.OpName == "jsonEncoder" {
			return true
		}
	}
	return false
}

// scriptcPlainStringifyIDs lists the ids whose every site's encoded type no optional function member flow reaches.
func (sess *Session) scriptcPlainStringifyIDs() map[string]bool {
	if sess.plainStringifyIDs != nil {
		return sess.plainStringifyIDs
	}
	plain := map[string]bool{}
	for id, roots := range sess.scriptcEncodedRoots {
		needsCast := false
		for _, root := range roots {
			if sess.mayHoldUpcastFunction(root.owner, root.typeArgument) {
				needsCast = true
				break
			}
		}
		if !needsCast {
			plain[id] = true
		}
	}
	sess.plainStringifyIDs = plain
	return plain
}

// mayHoldUpcastFunction reports whether an optional function member flow reaches typeArgument or a type inside it.
func (sess *Session) mayHoldUpcastFunction(owner *checker.Checker, typeArgument *checker.Type) bool {
	if owner == nil || typeArgument == nil {
		return true
	}
	memo := sess.stringifyCastMemoFor(owner)
	for _, member := range memo.reachable(sess, owner, typeArgument) {
		if memo.received[member] {
			return true
		}
	}
	return false
}

// reachable lists tsType and every type inside it, memoized.
func (memo *stringifyCastMemo) reachable(sess *Session, owner *checker.Checker, tsType *checker.Type) []*checker.Type {
	if found, ok := memo.reach[tsType]; ok {
		return found
	}
	found := []*checker.Type{tsType}
	state := scanState{sess: sess, scanChecker: owner}
	state.walkTypeMembers(tsType, map[*checker.Type]bool{tsType: true}, 0, func(memberType *checker.Type, _ *ast.Symbol) {
		found = append(found, memberType)
	})
	memo.reach[tsType] = found
	return found
}

// stringifyCastMemoFor scans once per checker: the types with an optional function member, then every flow, then
// spreads the taint along the flows until no new type receives it.
func (sess *Session) stringifyCastMemoFor(owner *checker.Checker) *stringifyCastMemo {
	if memo, ok := sess.stringifyCastMemos[owner]; ok {
		return memo
	}
	memo := &stringifyCastMemo{
		tainted:  map[*checker.Type]bool{},
		received: map[*checker.Type]bool{},
		reach:    map[*checker.Type][]*checker.Type{},
	}
	if sess.stringifyCastMemos == nil {
		sess.stringifyCastMemos = map[*checker.Checker]*stringifyCastMemo{}
	}
	sess.stringifyCastMemos[owner] = memo
	seen := map[*checker.Type]bool{}
	sess.forEachProgramNode(func(node *ast.Node) {
		if written := writtenTypeOf(owner, node); written != nil && !seen[written] {
			seen[written] = true
			if hasOptionalFunctionMember(owner, written) {
				memo.tainted[written] = true
			}
		}
	})
	if len(memo.tainted) == 0 {
		return memo
	}
	flows := sess.scanStringifyFlows(owner)
	for changed := true; changed; {
		changed = false
		for _, flow := range flows {
			if memo.spread(sess, owner, flow) {
				changed = true
			}
		}
	}
	return memo
}

// spread taints each object type the flow expects that a tainted type it carries fits; a generic value may carry any.
func (memo *stringifyCastMemo) spread(sess *Session, owner *checker.Checker, flow stringifyFlow) bool {
	var carried []*checker.Type
	if flow.actual == nil {
		for tainted := range memo.tainted {
			carried = append(carried, tainted)
		}
	} else {
		for _, member := range memo.reachable(sess, owner, flow.actual) {
			if memo.tainted[member] {
				carried = append(carried, member)
			}
		}
	}
	if len(carried) == 0 {
		return false
	}
	changed := false
	for _, expected := range memo.reachable(sess, owner, flow.expected) {
		if memo.received[expected] || checker.Type_flags(expected)&checker.TypeFlagsObject == 0 {
			continue
		}
		for _, source := range carried {
			if source != expected && checker.Checker_isTypeAssignableTo(owner, source, expected) {
				memo.received[expected] = true
				memo.tainted[expected] = true
				changed = true
				break
			}
		}
	}
	return changed
}

// scanStringifyFlows lists each expression the code expects as another object type.
func (sess *Session) scanStringifyFlows(owner *checker.Checker) []stringifyFlow {
	var flows []stringifyFlow
	note := func(expected *checker.Type, node *ast.Node) {
		if expected == nil || checker.Type_flags(expected)&(checker.TypeFlagsObject|checker.TypeFlagsIntersection|checker.TypeFlagsUnion) == 0 {
			return
		}
		actual := owner.GetTypeAtLocation(node)
		if actual == nil || actual == expected {
			return
		}
		// scriptc instantiates a generic per call, so a generic value may hold anything its callers pass.
		if checker.Type_flags(actual)&checker.TypeFlagsInstantiable != 0 {
			flows = append(flows, stringifyFlow{expected: expected})
			return
		}
		if checker.Type_flags(actual)&(checker.TypeFlagsObject|checker.TypeFlagsIntersection|checker.TypeFlagsUnion) != 0 {
			flows = append(flows, stringifyFlow{expected: expected, actual: actual})
		}
	}
	sess.forEachProgramNode(func(node *ast.Node) {
		if !ast.IsExpressionNode(node) {
			return
		}
		note(checker.Checker_getContextualType(owner, node, checker.ContextFlagsNone), node)
		// `w as unknown as Data` passes `unknown` between its casts, so the chain's own type is what the value meets.
		if ast.IsAssertionExpression(node) {
			note(owner.GetTypeAtLocation(node), ast.SkipOuterExpressions(node, ast.OEKAll))
		}
	})
	return flows
}

// forEachProgramNode visits every node of every source file outside the default lib.
func (sess *Session) forEachProgramNode(visitNode func(node *ast.Node)) {
	if sess.Program == nil || sess.Program.TS == nil {
		return
	}
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		visitNode(node)
		node.ForEachChild(visit)
		return false
	}
	for _, sourceFile := range sess.Program.TS.GetSourceFiles() {
		if sess.Program.TS.IsSourceFileDefaultLibrary(sourceFile.Path()) {
			continue
		}
		sourceFile.AsNode().ForEachChild(visit)
	}
}

// writtenTypeOf resolves a node that writes an object type; nil for any other node.
func writtenTypeOf(owner *checker.Checker, node *ast.Node) *checker.Type {
	switch node.Kind {
	case ast.KindInterfaceDeclaration, ast.KindTypeAliasDeclaration:
		if node.Symbol() == nil {
			return nil
		}
		return checker.Checker_getDeclaredTypeOfSymbol(owner, node.Symbol())
	case ast.KindTypeLiteral, ast.KindTypeReference, ast.KindIntersectionType, ast.KindMappedType:
		return checker.Checker_getTypeFromTypeNode(owner, node)
	}
	return nil
}

func hasOptionalFunctionMember(owner *checker.Checker, tsType *checker.Type) bool {
	if tsType == nil || checker.Type_flags(tsType)&(checker.TypeFlagsObject|checker.TypeFlagsIntersection) == 0 {
		return false
	}
	for _, property := range owner.GetPropertiesOfType(tsType) {
		if property.Flags&ast.SymbolFlagsOptional == 0 {
			continue
		}
		propertyType := owner.GetTypeOfSymbol(property)
		if propertyType == nil {
			continue
		}
		arms := []*checker.Type{propertyType}
		if checker.Type_flags(propertyType)&checker.TypeFlagsUnion != 0 {
			arms = propertyType.Types()
		}
		for _, arm := range arms {
			if len(owner.GetSignaturesOfType(arm, checker.SignatureKindCall)) > 0 {
				return true
			}
		}
	}
	return false
}
