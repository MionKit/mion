package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
	"slices"
	"strconv"
	"strings"
)

// isObjectLikeKind reports whether kind's validate emit needs the shared `typeof === 'object' && !== null` guard.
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

// isReshapedTupleMember: in the fixedTuples wire an optional or rest member's JSON slot differs from its value
// (absent marker, nested rest array).
func isReshapedTupleMember(rt *reflection.RunType, ctx *EmitContext) bool {
	return ctx.FixedTuples() && rt != nil && rt.Kind == reflection.KindTupleMember && (rt.Optional || isRestTupleMember(rt))
}

// hasReshapedTupleMember reports a tuple whose fixedTuples JSON differs from its value: an optional or rest item.
func hasReshapedTupleMember(members []*reflection.RunType, ctx *EmitContext) bool {
	for _, member := range members {
		if isReshapedTupleMember(member, ctx) {
			return true
		}
	}
	return false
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

// patternPropMembers turns rt's patternProperties entries into synthetic index signatures the codecs walk
// like any other dynamic-key member. The id derives from the parent's canonical id and the entry's position,
// so the per-member context items (sibling-key sets, hoisted regexes) stay unique and stable.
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

// indexSignatureKeyRegexVar hoists rt's key regex into the factory prologue and returns its variable name,
// or "" when the sweep filters nothing; one helper, so every codec's index-signature arm filters alike.
func indexSignatureKeyRegexVar(rt *reflection.RunType, ctx *EmitContext) string {
	regex, ok := indexSignatureKeyRegex(rt, ctx)
	if !ok {
		return ""
	}
	keyRegexVar := ctx.NextLocalVar("reIdx")
	if !ctx.HasContextItem(keyRegexVar) {
		ctx.SetContextItem(keyRegexVar, "const "+keyRegexVar+" = new RegExp("+quoteJSDouble(regex)+")")
	}
	return keyRegexVar
}

// indexSignatureTier ranks signatures narrowest-first (0 is narrowest).
func indexSignatureTier(rt *reflection.RunType, ctx *EmitContext) int {
	if _, patterned := indexSignatureKeyRegex(rt, ctx); patterned {
		return 0
	}
	if rt != nil && rt.Index != nil {
		if index := ctx.ResolveRef(rt.Index); index != nil && index.Kind == reflection.KindNumber {
			return 1
		}
	}
	return 2
}

// indexSignatureKeyGuard returns "" for a catch-all string signature.
func indexSignatureKeyGuard(rt *reflection.RunType, ctx *EmitContext, keyVar string) string {
	if regexVar := indexSignatureKeyRegexVar(rt, ctx); regexVar != "" {
		return regexVar + ".test(" + keyVar + ")"
	}
	if indexSignatureTier(rt, ctx) == 1 {
		return "(Number.isFinite(+" + keyVar + ") && String(+" + keyVar + ") === " + keyVar + ")"
	}
	return ""
}

// orderIndexSignatures sorts narrowest-first; drops matching number siblings so Record<string | number, T> stays flat.
func orderIndexSignatures(sigs []*reflection.RunType, ctx *EmitContext) []*reflection.RunType {
	if len(sigs) <= 1 {
		return sigs
	}
	var stringValueIDs map[string]bool
	for _, sig := range sigs {
		if indexSignatureTier(sig, ctx) == 2 {
			if valueID := indexSigValueID(sig, ctx); valueID != "" {
				if stringValueIDs == nil {
					stringValueIDs = map[string]bool{}
				}
				stringValueIDs[valueID] = true
			}
		}
	}
	var buckets [3][]*reflection.RunType
	var seenNum map[string]bool
	var seenStr map[string]bool
	for _, sig := range sigs {
		tier := indexSignatureTier(sig, ctx)
		valueID := indexSigValueID(sig, ctx)
		switch tier {
		case 1:
			if valueID != "" {
				if stringValueIDs[valueID] || seenNum[valueID] {
					continue
				}
				if seenNum == nil {
					seenNum = map[string]bool{}
				}
				seenNum[valueID] = true
			}
		case 2:
			if valueID != "" {
				if seenStr[valueID] {
					continue
				}
				if seenStr == nil {
					seenStr = map[string]bool{}
				}
				seenStr[valueID] = true
			}
		}
		buckets[tier] = append(buckets[tier], sig)
	}
	ordered := make([]*reflection.RunType, 0, len(buckets[0])+len(buckets[1])+len(buckets[2]))
	ordered = append(ordered, buckets[0]...)
	ordered = append(ordered, buckets[1]...)
	ordered = append(ordered, buckets[2]...)
	return ordered
}

// indexKey casts a number-keyed record's for-in string key to a numeric key type in TS only.
func indexKey(sig *reflection.RunType, ctx *EmitContext, keyVar string) string {
	if ctx.walker != nil && indexSignatureTier(sig, ctx) == 1 {
		return keyVar + ctx.walker.tsAnn(" as `${number}`")
	}
	return keyVar
}

// indexRead reads a key the for-in walk yielded, so TS may assert it present.
func indexRead(obj string, sig *reflection.RunType, ctx *EmitContext, keyVar string) string {
	read := obj + "[" + indexKey(sig, ctx, keyVar) + "]"
	if ctx.walker != nil {
		read += ctx.walker.tsAnn("!")
	}
	return read
}

// rawKeyCopy copies a key no signature admits, for validation to refuse it; a data-only value never holds one.
func rawKeyCopy(dst, src, keyVar string, ctx *EmitContext) string {
	if ctx.Profile().DataOnlyValues() {
		return ""
	}
	view := func(obj string) string {
		if ctx.walker == nil {
			return obj
		}
		return ctx.walker.tsAnn("(") + obj + ctx.walker.tsAnn(" as unknown as Record<string, unknown>)")
	}
	return view(dst) + "[" + keyVar + "] = " + view(src) + "[" + keyVar + "];"
}

// hasMixedIndexSigObject: a prop or second signature of another value type ({a: string; [k: string]: string | number})
// leaves keyed reads and writes untyped, so copies stay loose.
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

// hasTemplateKeyedIndexSig: TS indexes a template-literal-keyed record by its own key type only, which a for-in string
// is not. scriptc compiles no such record, so its codecs stay loose.
func hasTemplateKeyedIndexSig(node *reflection.RunType, resolve func(*reflection.RunType) *reflection.RunType) bool {
	if node.Kind != reflection.KindIndexSignature || node.Index == nil {
		return false
	}
	index := resolve(node.Index)
	return index != nil && index.Kind == reflection.KindTemplateLiteral
}

// untypedIndexTarget: mixed-index-signature-write and template-keyed-record refuse keyed writes, so it builds untyped.
func untypedIndexTarget(profile target.Profile, node *reflection.RunType, resolve func(*reflection.RunType) *reflection.RunType) bool {
	if node == nil {
		return false
	}
	if profile.LooseMixedIndexSignatures() && hasMixedIndexSigObject(node, resolve) {
		return true
	}
	return profile.LooseTemplateKeyedRecords() && slices.ContainsFunc(node.Children, func(ref *reflection.RunType) bool {
		child := resolve(ref)
		return child != nil && hasTemplateKeyedIndexSig(child, resolve)
	})
}

// looseIndexSig: a node template-keyed-record or mixed-index-signature-write keeps off the typed body.
func looseIndexSig(profile target.Profile, node *reflection.RunType, resolve func(*reflection.RunType) *reflection.RunType) bool {
	return (profile.LooseTemplateKeyedRecords() && hasTemplateKeyedIndexSig(node, resolve)) ||
		(profile.LooseMixedIndexSignatures() && hasMixedIndexSigObject(node, resolve))
}
