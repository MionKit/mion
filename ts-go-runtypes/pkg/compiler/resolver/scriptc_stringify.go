package resolver

import (
	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
)

// Typed output is what scriptc builds, with or without its target. scriptc gives a data type a function slot once a value whose type has an optional function member flows into it,
// then refuses to JSON.stringify it (SC3001). A typed encoder casts JSON.stringify to an `unknown` parameter, which
// costs encode speed, so only an encoded type such a flow reaches, or one holding it, gets the cast.

// encodedRoot is one site's encoded type under the checker that resolved it.
type encodedRoot struct {
	owner        *checker.Checker
	typeArgument *checker.Type
}

// stringifyFlow is a value whose type holds an optional function member, met where the code expects `expected`;
// a nil actual is a generic value, which may hold one.
type stringifyFlow struct {
	expected, actual *checker.Type
}

// stringifyCastMemo holds one checker's scan; checkers never mix types.
type stringifyCastMemo struct {
	holders []*checker.Type
	flows   []stringifyFlow
	scanned bool
	reach   map[*checker.Type][]*checker.Type
}

// noteScriptcStringifyRoot records a site's encoded type; an id with a typeless site keeps the cast.
func (sess *Session) noteScriptcStringifyRoot(id string, owner *checker.Checker, typeArgument *checker.Type) {
	if !sess.opts.EmitMode.EmitsTypes() {
		return
	}
	if sess.scriptcEncodedRoots == nil {
		sess.scriptcEncodedRoots = map[string][]encodedRoot{}
	}
	sess.scriptcEncodedRoots[id] = append(sess.scriptcEncodedRoots[id], encodedRoot{owner, typeArgument})
}

// scriptcPlainStringifyIDs lists the ids whose every site's encoded type no optional function member flow reaches.
func (sess *Session) scriptcPlainStringifyIDs() map[string]bool {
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
	return plain
}

// mayHoldUpcastFunction reports whether an optional function member flow reaches typeArgument or a type inside it;
// with no checker or type it cannot tell, so it says yes.
func (sess *Session) mayHoldUpcastFunction(owner *checker.Checker, typeArgument *checker.Type) bool {
	if owner == nil || typeArgument == nil {
		return true
	}
	memo := sess.stringifyCastMemoFor(owner)
	if len(memo.holders) == 0 {
		return false
	}
	for _, target := range memo.reachable(sess, owner, typeArgument) {
		if checker.Type_flags(target)&checker.TypeFlagsObject == 0 || !memo.fitsAnyHolder(owner, target) {
			continue
		}
		sess.scanStringifyFlows(owner, memo)
		for _, flow := range memo.flows {
			if memo.flowReaches(sess, owner, flow, target) {
				return true
			}
		}
	}
	return false
}

func (memo *stringifyCastMemo) fitsAnyHolder(owner *checker.Checker, target *checker.Type) bool {
	for _, holder := range memo.holders {
		if holder != target && checker.Checker_isTypeAssignableTo(owner, holder, target) {
			return true
		}
	}
	return false
}

// flowReaches reports whether the flow expects target somewhere and carries a holder that fits it.
func (memo *stringifyCastMemo) flowReaches(sess *Session, owner *checker.Checker, flow stringifyFlow, target *checker.Type) bool {
	expectsTarget := false
	for _, expected := range memo.reachable(sess, owner, flow.expected) {
		if expected == target {
			expectsTarget = true
			break
		}
	}
	if !expectsTarget {
		return false
	}
	if flow.actual == nil {
		return true
	}
	for _, actual := range memo.reachable(sess, owner, flow.actual) {
		if actual != target && memo.isHolder(actual) && checker.Checker_isTypeAssignableTo(owner, actual, target) {
			return true
		}
	}
	return false
}

func (memo *stringifyCastMemo) isHolder(tsType *checker.Type) bool {
	for _, holder := range memo.holders {
		if holder == tsType {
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

// stringifyCastMemoFor collects, once per checker, the object types written outside the default lib that have an
// optional function member.
func (sess *Session) stringifyCastMemoFor(owner *checker.Checker) *stringifyCastMemo {
	if memo, ok := sess.stringifyCastMemos[owner]; ok {
		return memo
	}
	memo := &stringifyCastMemo{reach: map[*checker.Type][]*checker.Type{}}
	seen := map[*checker.Type]bool{}
	sess.forEachProgramNode(func(node *ast.Node) {
		if written := writtenTypeOf(owner, node); written != nil && !seen[written] {
			seen[written] = true
			if hasOptionalFunctionMember(owner, written) {
				memo.holders = append(memo.holders, written)
			}
		}
	})
	if sess.stringifyCastMemos == nil {
		sess.stringifyCastMemos = map[*checker.Checker]*stringifyCastMemo{}
	}
	sess.stringifyCastMemos[owner] = memo
	return memo
}

// scanStringifyFlows collects, once per checker, each expression whose value type holds a holder and that the code
// expects to be of another type (an annotated variable, a parameter, an array slot, an `as` target).
func (sess *Session) scanStringifyFlows(owner *checker.Checker, memo *stringifyCastMemo) {
	if memo.scanned {
		return
	}
	memo.scanned = true
	sess.forEachProgramNode(func(node *ast.Node) {
		if !ast.IsExpressionNode(node) {
			return
		}
		memo.noteFlow(sess, owner, checker.Checker_getContextualType(owner, node, checker.ContextFlagsNone), node)
		// `w as unknown as Data` passes `unknown` between its casts, so the chain's own type is what the value meets.
		if ast.IsAssertionExpression(node) {
			memo.noteFlow(sess, owner, owner.GetTypeAtLocation(node), ast.SkipOuterExpressions(node, ast.OEKAll))
		}
	})
}

// noteFlow keeps the flow of the value at node into expected when the value's type holds a holder.
func (memo *stringifyCastMemo) noteFlow(sess *Session, owner *checker.Checker, expected *checker.Type, node *ast.Node) {
	if expected == nil {
		return
	}
	actual := owner.GetTypeAtLocation(node)
	if actual == nil || actual == expected {
		return
	}
	// scriptc instantiates a generic per call, so a generic value may hold anything its callers pass.
	if checker.Type_flags(actual)&checker.TypeFlagsInstantiable != 0 {
		memo.flows = append(memo.flows, stringifyFlow{expected: expected})
		return
	}
	for _, member := range memo.reachable(sess, owner, actual) {
		if memo.isHolder(member) {
			memo.flows = append(memo.flows, stringifyFlow{expected: expected, actual: actual})
			return
		}
	}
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
