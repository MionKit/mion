package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// The fused validator families behind `{checkUnknowns: true}`: one walk answers "valid AND no undeclared keys".
// ctx.ChecksUnknownKeys() is the one switch for both, so the validator and its error twin cannot drift.
// The error twin adds one `{expected:'never'}` per undeclared key, in walk order beside its object's type errors.
// Index signatures, Maps, Sets and arrays take no key check; array elements do.
// A union has no keys of its own: each member arm checks its own, so `{kind:'cat', meows:true, barks:3}` fails on `cat`,
// and emitUnionValidationErrors must ask the STRICT validator or it reports nothing for a value that validator rejects.
// Families, not a ValidateOptions variant: a variant is never disk-cached.
// The key check runs after the property checks, so the leading guard is the only one
// (TestCheckUnknowns_ValidatorKeyCheckAddsNoGuard).
// An array reaching an OBJECT node (`[1, 2]` satisfies `{length: number}`) is undefined: the two families may disagree
// (key count vs key names, `length` is not enumerable), and a guard would cost every object for a shape nobody writes.

// emitsUnknownKeyCheck is the ONE decision both fused families ask of an object node: does it carry a key check at all?
// The validator and its error twin must answer identically at every node, or a caller gets a rejection and an empty list
// of reasons, so the decision lives here rather than once per arm.
func emitsUnknownKeyCheck(rt *reflection.RunType, ctx *EmitContext, callSigChild *reflection.RunType) bool {
	// Only the fused families check keys at all.
	if !ctx.ChecksUnknownKeys() {
		return false
	}
	return nodeTakesUnknownKeyCheck(rt, ctx, callSigChild)
}

// nodeTakesUnknownKeyCheck is the family-independent half: given that SOME family wants a key check here, can this node
// carry one at all? Split out so the union-keys families can ask it about a member arm without claiming to be fused.
func nodeTakesUnknownKeyCheck(rt *reflection.RunType, ctx *EmitContext, callSigChild *reflection.RunType) bool {
	// A callable shape is a Function, not a plain object: its extra properties are the call signature's business.
	if callSigChild != nil {
		return false
	}
	// An index signature makes every key matching it declared, so there is no parent-level "unknown" to test.
	if objectHasIndexSignature(rt, ctx) {
		return false
	}
	// Nothing declared to compare against would make every key "unknown" and reject every object.
	// collectObjectChildNames is the pure half of addObjectPropsToContext, so asking registers no key array for a node that emits nothing.
	rtNames, allNames := collectObjectChildNames(rt, ctx)
	return len(rtNames) > 0 || len(allNames) > 0
}

// strictObjectKeyAssertion goes LAST in the object's `&&` chain, after the object guard: the O(1) key count is sound only
// once every declared prop is known present (else `{a,b,x}` passes for `{a,b,c}`).
// emitParentUnknownKeyErrors gates its key report on the same count.
func strictObjectKeyAssertion(rt *reflection.RunType, ctx *EmitContext) *codenode.Node {
	scan := noUnknownKeyScan(rt, ctx)
	if n, ok := countFastPathN(rt, ctx); ok {
		return emitStrictKeyCount(ctx, ctx.Accessor(), n, scan)
	}
	return scan
}

// noUnknownKeyScan always has a name to compare with: emitsUnknownKeyCheck rejects a shape that declares none.
func noUnknownKeyScan(rt *reflection.RunType, ctx *EmitContext) *codenode.Node {
	return codenode.Not(callCheckUnknownPropertiesForHas(rt, ctx, false))
}
