package typefunctions

import "github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"

// The FUSED validator families behind `{checkUnknowns: true}`: one function, one walk, "valid AND no undeclared keys".
// Each strict emitter embeds its plain twin; the key check is spliced only into emitObjectValidate /
// emitObjectValidationErrors, gated on ctx.ChecksUnknownKeys(), so there is one switch, not two that can drift.
// Index signatures, Maps and Sets take no check. A union has no keys of its own: each member arm carries its own check,
// so `{kind:'cat', meows:true, barks:3}` fails on the `cat` arm (pinned in checkUnknowns.test.ts), and
// emitUnionValidationErrors must pick the STRICT validator or it reports nothing for a value its validator rejects.
// A FAMILY, not a ValidateOptions variant: a variant is root-scoped (a named nested type would dep-call the PLAIN entry),
// never disk-cached, and skips user overrides. The key check runs after the property checks, so the validator's leading
// guard is the only one (TestCheckUnknowns_ValidatorKeyCheckAddsNoGuard). Arrays take no key check, their elements do.
// An array reaching an OBJECT node (`[1, 2]` satisfies `{length: number}`) is undefined: the two families may disagree
// (key count vs key names, `length` is not enumerable), and guarding it would cost every object for a shape nobody writes.

// StrictUnknownKeys marks a family whose body folds the unknown-key check into its walk and rejects undeclared keys.
// EmitContext.ChecksUnknownKeys reads it off the walker's Emitter, so the root and every child get the same verdict.
type StrictUnknownKeys interface {
	ChecksUnknownKeys()
}

// ValidateStrictEmitter is `validate` plus the unknown-key check; everything else is inherited from ValidateEmitter.
type ValidateStrictEmitter struct{ ValidateEmitter }

func (ValidateStrictEmitter) ChecksUnknownKeys() {}

// ValidationErrorsStrictEmitter is `validationErrors` plus one `{expected:'never'}` per undeclared key at its owning node,
// interleaved in walk order beside that object's type errors. Pinned by test.
type ValidationErrorsStrictEmitter struct{ ValidationErrorsEmitter }

func (ValidationErrorsStrictEmitter) ChecksUnknownKeys() {}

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

// strictObjectKeyAssertion returns the expression asserting the object at ctx.Vλl carries NO undeclared keys; whether a
// check belongs here is emitsUnknownKeyCheck's call, and children splice their own.
// It must go LAST in the object's `&&` chain, after the property checks. Then every declared prop is known present, so
// the O(1) key count holds at any depth (else `{a,b,x}` passes for `{a,b,c}`), and the leading object guard
// (or a union arm's) already ran. emitParentUnknownKeyErrors gates its key report on the same count.
func strictObjectKeyAssertion(rt *reflection.RunType, ctx *EmitContext) string {
	// Non-empty by now, since emitsUnknownKeyCheck already rejected the shapes whose scan returns "".
	scan := "!(" + callCheckUnknownPropertiesForHas(rt, ctx, false) + ")"
	if n, ok := countFastPathN(rt, ctx); ok {
		return emitStrictKeyCount(ctx, ctx.Vλl, n, scan)
	}
	return scan
}

// strictWireKeyAssertion is strictObjectKeyAssertion on JSON input: JSON drops a required key holding undefined,
// so a type with such a key leaves the key count short and takes the key scan alone.
func strictWireKeyAssertion(rt *reflection.RunType, ctx *EmitContext) string {
	if hasDroppableRequiredKey(rt, ctx) {
		return "!(" + callCheckUnknownPropertiesForHas(rt, ctx, false) + ")"
	}
	return strictObjectKeyAssertion(rt, ctx)
}

// hasDroppableRequiredKey reports a required member whose type holds undefined without a wire form of its own.
func hasDroppableRequiredKey(rt *reflection.RunType, ctx *EmitContext) bool {
	for _, child := range rt.Children {
		member := ctx.ResolveRef(child)
		if member == nil || member.Optional || member.Child == nil {
			continue
		}
		if member.Kind != reflection.KindProperty && member.Kind != reflection.KindPropertySignature {
			continue
		}
		if value := ctx.ResolveRef(member.Child); value != nil {
			switch value.Kind {
			case reflection.KindAny, reflection.KindUnknown, reflection.KindUndefined, reflection.KindVoid:
				return true
			}
		}
	}
	return false
}
