package typefunctions

import (
	"cmp"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
	"slices"
	"strconv"
	"strings"
)

// isObjectLikeKind reports whether kind's validate emit needs the shared `typeof === 'object' && !== null` guard.
//
//mion:kind-subset
func isObjectLikeKind(kind reflection.ReflectionKind) bool {
	switch kind {
	case reflection.KindObjectLiteral, reflection.KindClass,
		reflection.KindIndexSignature, reflection.KindArray,
		reflection.KindTuple:
		return true
	}
	return false
}

// isMethodMember tests a MEMBER entry's shape (method, call signature); a member's VALUE goes through NonDataOf instead.
//
//mion:kind-subset
func isMethodMember(kind reflection.ReflectionKind) bool {
	switch kind {
	case reflection.KindFunction, reflection.KindMethod,
		reflection.KindMethodSignature, reflection.KindCallSignature:
		return true
	}
	return false
}

// isRestTupleMember reports whether a tuple member carries the "rest" flag the projection sets on `[A, ...B[]]`.
func isRestTupleMember(rt *reflection.RunType) bool {
	if rt == nil || rt.Kind != reflection.KindTupleMember {
		return false
	}
	return hasFlag(rt.Flags, "rest")
}

// tupleMembers resolves a tuple's member nodes, in position order.
func tupleMembers(rt *reflection.RunType, ctx *EmitContext) []*reflection.RunType {
	members := make([]*reflection.RunType, 0, len(rt.Children))
	for _, child := range rt.Children {
		if member := ctx.ResolveRef(child); member != nil && member.Kind == reflection.KindTupleMember {
			members = append(members, member)
		}
	}
	return members
}

// tupleRestIndex is the index of the rest member, -1 when there is none.
func tupleRestIndex(members []*reflection.RunType) int {
	for i, member := range members {
		if isRestTupleMember(member) {
			return i
		}
	}
	return -1
}

// parentTuple reads the tuple from the frame right above: tuple members are always inlined.
func parentTuple(ctx *EmitContext) wireTupleModel {
	if ctx.walker != nil && len(ctx.walker.Stack) >= 2 {
		if parent := ctx.walker.Stack[len(ctx.walker.Stack)-2].RT; parent != nil && parent.Kind == reflection.KindTuple {
			return wireTupleOf(parent, ctx)
		}
	}
	return wireTupleModel{RestIndex: -1}
}

// isSymbolKeyedIndexSig reports whether a KindIndexSignature has a symbol-typed key (`{[k: symbol]: T}`);
// every emit skips it, because a for-in loop never enumerates a symbol-keyed property.
func isSymbolKeyedIndexSig(rt *reflection.RunType, ctx *EmitContext) bool {
	if rt == nil || rt.Index == nil {
		return false
	}
	indexResolved := ctx.ResolveRef(rt.Index)
	return indexResolved != nil && indexResolved.Kind == reflection.KindSymbol
}

func hasFlag(flags []string, target string) bool {
	for _, flag := range flags {
		if flag == target {
			return true
		}
	}
	return false
}

// patternKeyFlag prefixes the flag of a synthetic index signature; the rest of the flag is the key regex source.
const patternKeyFlag = "patternKey:"

// patternPropMembers turns patternProperties entries into synthetic index signatures the codecs walk.
// The id joins the parent's id and the position, so each member's hoisted lines stay unique and stable.
func patternPropMembers(rt *reflection.RunType) []*reflection.RunType {
	if rt == nil || len(rt.PatternProps) == 0 {
		return nil
	}
	members := make([]*reflection.RunType, 0, len(rt.PatternProps))
	for i, check := range rt.PatternProps {
		if check == nil || check.Value == nil {
			continue
		}
		members = append(members, &reflection.RunType{
			ID:    rt.ID + "_pp" + strconv.Itoa(i),
			Kind:  reflection.KindIndexSignature,
			Child: check.Value,
			Flags: []string{patternKeyFlag + check.Source},
		})
	}
	return members
}

// objectMembers is THE member list a codec walks for an object or class: declared children, then the
// patternProperties entries as synthetic index signatures. Every emitter object arm and every noop / compat
// predicate iterates this, so a pattern-keyed value is encoded, decoded, cloned and counted exactly like an
// index-signature value. validate, validationErrors and the unknown-keys families read rt.PatternProps
// directly instead: they check the pattern as a constraint rather than transform its values. propertyNames
// and contains never reach a codec, neither having a value to transform.
func objectMembers(rt *reflection.RunType) []*reflection.RunType {
	if rt == nil {
		return nil
	}
	synthetic := patternPropMembers(rt)
	if len(synthetic) == 0 {
		return rt.Children
	}
	return append(append(make([]*reflection.RunType, 0, len(rt.Children)+len(synthetic)), rt.Children...), synthetic...)
}

// indexSignatureKeyRegex returns the regex source a dynamic-key sweep over rt filters its keys with: a
// template-literal key or a patternProperties source. ok is false for a plain string / number key.
func indexSignatureKeyRegex(rt *reflection.RunType, ctx *EmitContext) (string, bool) {
	for _, flag := range rt.Flags {
		if strings.HasPrefix(flag, patternKeyFlag) {
			return strings.TrimPrefix(flag, patternKeyFlag), true
		}
	}
	if rt.Index != nil {
		if indexResolved := ctx.ResolveRef(rt.Index); indexResolved != nil && indexResolved.Kind == reflection.KindTemplateLiteral {
			return buildTemplateLiteralRegex(indexResolved)
		}
	}
	return "", false
}

// Narrowest first; patternProperties beats the object's own signatures for every key it matches, as in validate.
const (
	tierPatternProp = iota
	tierTemplate
	tierFormat
	tierNumber
	tierCatchAll
	tierCount
)

func indexSignatureTier(rt *reflection.RunType, ctx *EmitContext) int {
	if isSyntheticPatternPropSig(rt) {
		return tierPatternProp
	}
	if _, isTemplate := indexSignatureKeyRegex(rt, ctx); isTemplate {
		return tierTemplate
	}
	if checkedKeyFormat(rt, ctx) != nil {
		return tierFormat
	}
	if isNumberKeyed(rt, ctx) {
		return tierNumber
	}
	return tierCatchAll
}

// indexSignatureKeyGuard is the one key filter of every codec's index-signature arm, nil for a catch-all string one.
func indexSignatureKeyGuard(rt *reflection.RunType, ctx *EmitContext, key *codenode.Accessor) *codenode.Node {
	var base *codenode.Node
	if regex, ok := indexSignatureKeyRegex(rt, ctx); ok {
		base = codenode.Atom(ctx.hoistRegex(regex), ".test(", key, ")")
	} else if isNumberKeyed(rt, ctx) {
		base = isNumberText(key)
	}
	index := checkedKeyFormat(rt, ctx)
	switch {
	case index == nil:
		return base
	case base == nil:
		return codenode.Group(keyFormatCheck(index, ctx, key))
	}
	return codenode.Group(base, "&&", keyFormatCheck(index, ctx, key))
}

// sortIndexSignatures puts first, for any key, the rule with the value it asks for: narrowest key first, but a narrower
// value before a wider one. Ties go by key id, so the written order changes nothing.
func sortIndexSignatures(sigs []*reflection.RunType, ctx *EmitContext) []*reflection.RunType {
	if len(sigs) <= 1 {
		return sigs
	}
	ordered := slices.Clone(sigs)
	slices.SortStableFunc(ordered, func(a, b *reflection.RunType) int {
		tier := indexSignatureTier(a, ctx)
		if order := cmp.Compare(tier, indexSignatureTier(b, ctx)); order != 0 || tier == tierPatternProp {
			return order
		}
		return cmp.Compare(a.Index.ID, b.Index.ID)
	})
	ordered, _ = schemadoc.OrderKeyRules(ordered, ctx.ResolveRef)
	return ordered
}

// orderIndexSignatures is sortIndexSignatures without the rules no key reaches, so Record<string | number, T> stays flat.
func orderIndexSignatures(sigs []*reflection.RunType, ctx *EmitContext) []*reflection.RunType {
	if len(sigs) <= 1 {
		return sigs
	}
	ordered := sortIndexSignatures(sigs, ctx)
	catchAll := slices.IndexFunc(ordered, func(sig *reflection.RunType) bool { return indexSignatureTier(sig, ctx) == tierCatchAll })
	if catchAll >= 0 {
		ordered = ordered[:catchAll+1]
	}
	numberValues := map[string]bool{}
	if catchAll >= 0 {
		numberValues[indexSigValueID(ordered[catchAll], ctx)] = true
	}
	ordered = slices.DeleteFunc(ordered, func(sig *reflection.RunType) bool {
		valueID := indexSigValueID(sig, ctx)
		if indexSignatureTier(sig, ctx) != tierNumber || valueID == "" {
			return false
		}
		repeated := numberValues[valueID]
		numberValues[valueID] = true
		return repeated
	})
	if catchAll < 0 {
		return ordered
	}
	// A format just before a catch-all of its value refuses no key.
	last := len(ordered) - 1
	narrower := withoutIdleTail(ordered[:last:last], func(sig *reflection.RunType) bool {
		return indexSignatureTier(sig, ctx) == tierFormat && indexSigValueID(sig, ctx) == indexSigValueID(ordered[last], ctx)
	})
	return append(narrower, ordered[last])
}

// indexLoopArm's guard is nil for a catch-all.
type indexLoopArm struct{ guard, code *codenode.Node }

// indexLoopArms is what one index loop writes: a key runs the first guarded arm that takes it, else the catch-all.
type indexLoopArms struct {
	guarded  []indexLoopArm
	catchAll *indexLoopArm
	// refusesRest: the type's own signatures are all guarded, so a key no arm takes is refused.
	refusesRest bool
	// keyFormat is the type's one own key format, if it has just one, so the error names it.
	keyFormat *reflection.RunType
}

func (arms indexLoopArms) throwBadKey(ctx *EmitContext, v, key *codenode.Accessor) *codenode.Node {
	if arms.keyFormat != nil {
		return throwBadKeyAt(ctx, arms.keyFormat, v.Index(key))
	}
	return throwInvalidAt(ctx, "never", v)
}

// withoutIdleTail drops the last signatures whose arm writes nothing, for a loop that writes nothing for the rest.
func withoutIdleTail(signatures []*reflection.RunType, isIdle func(sig *reflection.RunType) bool) []*reflection.RunType {
	for len(signatures) > 0 && isIdle != nil && isIdle(signatures[len(signatures)-1]) {
		signatures = signatures[:len(signatures)-1]
	}
	return signatures
}

// compileIndexLoopArms needs orderIndexSignatures order; false for a signature with no emit.
// isIdle reports a signature whose arm writes nothing; nil when every arm writes.
func compileIndexLoopArms(signatures []*reflection.RunType, ctx *EmitContext, isIdle func(sig *reflection.RunType) bool, compile func(sig *reflection.RunType) (arm indexLoopArm, ok bool)) (indexLoopArms, bool) {
	var arms indexLoopArms
	var guarded, own []*reflection.RunType
	var catchAll *reflection.RunType
	for _, sig := range signatures {
		tier := indexSignatureTier(sig, ctx)
		if tier == tierCatchAll {
			catchAll = sig
			continue
		}
		guarded = append(guarded, sig)
		if tier != tierPatternProp {
			own = append(own, sig)
		}
	}
	arms.refusesRest = catchAll == nil && len(own) > 0
	if arms.refusesRest && len(own) == 1 {
		arms.keyFormat = checkedKeyFormat(own[0], ctx)
	}
	if !arms.refusesRest && (catchAll == nil || isIdle != nil && isIdle(catchAll)) {
		guarded = withoutIdleTail(guarded, isIdle)
	}
	for _, sig := range guarded {
		arm, ok := compile(sig)
		if !ok {
			return arms, false
		}
		arms.guarded = append(arms.guarded, arm)
	}
	if catchAll != nil {
		arm, ok := compile(catchAll)
		if !ok {
			return arms, false
		}
		arms.catchAll = &arm
	}
	return arms, true
}

// indexKey casts a number-keyed record's for-in string key to a numeric key type in TS only.
func indexKey(sig *reflection.RunType, ctx *EmitContext, key *codenode.Accessor) *codenode.Accessor {
	if ctx.walker != nil && isNumberKeyed(sig, ctx) {
		return key.As(ctx.walker.ts().only(typeNumberKey), 0)
	}
	return key
}

// indexRead reads a key the for-in walk yielded, so TS may assert it present.
func indexRead(obj *codenode.Accessor, sig *reflection.RunType, ctx *EmitContext, key *codenode.Accessor) *codenode.Accessor {
	return ctx.nonNull(obj.Index(indexKey(sig, ctx, key)))
}

// rawKeyCopy copies a key no signature admits, for validation to refuse it; a data-only value never holds one.
func rawKeyCopy(dst, src, key *codenode.Accessor, ctx *EmitContext) *codenode.Node {
	if ctx.Profile().DataOnlyValues() {
		return nil
	}
	item := func(obj *codenode.Accessor) *codenode.Accessor {
		return obj.As(ctx.walker.ts().only(typeUnknownRecord), codenode.ThroughUnknown).Index(key)
	}
	return codenode.Code(item(dst), "=", item(src), ";")
}

// hasMixedIndexSigObject: a prop or second signature of another value type ({a: string; [k: string]: string | number})
// leaves keyed reads and writes untyped, so copies stay loose.
//
//mion:kind-subset
func hasMixedIndexSigObject(node *reflection.RunType, resolve func(*reflection.RunType) *reflection.RunType) bool {
	if node.Kind != reflection.KindObjectLiteral && node.Kind != reflection.KindClass {
		return false
	}
	var sigValues, propValues []string
	for _, ref := range node.Children {
		child := resolve(ref)
		if child == nil || child.IsStatic || child.Child == nil {
			continue
		}
		value := resolve(child.Child)
		if value == nil {
			continue
		}
		switch child.Kind {
		case reflection.KindIndexSignature:
			sigValues = append(sigValues, value.ID)
		case reflection.KindProperty, reflection.KindPropertySignature:
			propValues = append(propValues, value.ID)
		}
	}
	if len(sigValues) == 0 {
		return false
	}
	if slices.ContainsFunc(sigValues, func(id string) bool { return id != sigValues[0] }) {
		return true
	}
	for _, prop := range propValues {
		if !slices.Contains(sigValues, prop) {
			return true
		}
	}
	return false
}

// looseIndexSig: node refuses keyed writes, so it keeps off the typed body. A patternProperties object prints
// no index signature in its T or W; mixed-index-signature-write refuses the others.
func looseIndexSig(profile target.Profile, node *reflection.RunType, resolve func(*reflection.RunType) *reflection.RunType) bool {
	if node == nil {
		return false
	}
	return len(node.PatternProps) > 0 || (profile.LooseMixedIndexSignatures() && hasMixedIndexSigObject(node, resolve))
}
