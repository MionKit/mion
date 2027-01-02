package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsengine"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

const (
	objectRulesRefused = "object rules (`minProperties`, `maxProperties`, `patternProperties`, `propertyNames`, `closed`) need an object, record, " +
		"class, array or tuple: a Map, Set, Date, URL or Temporal type has no data keys"
	collectionRulesRefused = "collection rules (`minItems`, `maxItems`, `uniqueItems`, `contains`) need an array, tuple, Set or Map: " +
		"a class or interface that extends one is checked by its members, not as a collection"
	unreachableMinimum = "`minProperties` asks for more keys than the type declares, and this function drops undeclared keys, so no value can pass: " +
		"use `object`, an index signature or the `mutate` strategy"
)

// InvalidParams lists a node's contradicting params, the rules its type never checks and the ones no data can meet.
func InvalidParams(rt *reflection.RunType, resolve RefResolver) []string {
	// A refused format has its own message at each call (siteFormatDiagnostics).
	if rt == nil || rt.FormatAnnotation.Refused() != "" {
		return nil
	}
	var messages []string
	if emitter, ok := formats.LookupForRunType(rt); ok {
		if validator, ok := emitter.(formats.ParamValidator); ok {
			messages = append(messages, validator.ValidateParams(rt.FormatAnnotation)...)
		}
	}
	messages = append(messages, containsContradictions(rt)...)
	messages = append(messages, refusedRules(rt)...)
	return append(messages, nonDataRules(rt, resolve)...)
}

// ContainsNoValue says which `contains` no entry can match: a list that must hold one is never valid.
func ContainsNoValue(rt *reflection.RunType, noValue map[string]bool, resolve RefResolver) string {
	types := mockTypes{resolve: resolve}
	for _, check := range rt.Contains {
		if check.Min <= 0 || check.Child == nil {
			continue
		}
		if noValue[check.Child.ID] {
			return structuralWrapperName(rt) + ": `contains` is a type no value can have, so no value passes. Write a type an entry can match"
		}
		// Min 1: only an entry of the wrong kind is refused here, not a count the entries cannot reach.
		one := &reflection.ContainsCheck{Child: check.Child, Min: 1}
		if !isOverridden(rt) && types.itemsOf(rt, mockBounds{}).takeFewer(one, types) {
			return structuralWrapperName(rt) + ": no entry can match `contains`, so no value passes. Write a type an entry can have, or `minContains: 0`"
		}
	}
	return ""
}

func reportInvalidParams(rt *reflection.RunType, ctx *EmitContext) {
	for _, message := range InvalidParams(rt, ctx.ResolveRef) {
		ctx.EmitDiagnostic(diagnostics.CodeFMTInvalidParams, message)
	}
}

func reportWithin(rt *reflection.RunType, ctx *EmitContext, report func(node *reflection.RunType, ctx *EmitContext)) {
	reflection.WalkGraphResolved(rt, ctx.ResolveRef, func(node *reflection.RunType) reflection.WalkAction {
		report(node, ctx)
		return reflection.WalkContinue
	})
}

// unbuiltCheck keeps the diagnostics of a format check and none of its code.
type unbuiltCheck struct {
	*formats.ScratchEmitContext
	ctx *EmitContext
}

func (check unbuiltCheck) EmitDiagnostic(code string, args ...string) {
	check.ctx.EmitDiagnostic(code, args...)
}
func (check unbuiltCheck) JSEngine() jsengine.Engine { return check.ctx.JSEngine() }
func (check unbuiltCheck) PatternSampleCount() int   { return check.ctx.PatternSampleCount() }
func (check unbuiltCheck) PatternGenFailure(source, flags string) formats.PatternGenFailure {
	return check.ctx.PatternGenFailure(source, flags)
}

// reportUnbuiltCheck reports what building the checks of rt would.
func reportUnbuiltCheck(rt *reflection.RunType, ctx *EmitContext) {
	reportInvalidParams(rt, ctx)
	if emitter, ok := formats.LookupForRunType(rt); ok {
		emitter.EmitValidateCheck(rt.FormatAnnotation, codenode.Argument("v"), unbuiltCheck{formats.NewScratchEmitContext(), ctx})
	}
}

// reportUnreachableMinimum is for the families that drop undeclared keys: their result can never hold enough keys.
// A union reports its arms here, since merged arms never get a walk of their own.
// Not a class: its registered serializer may add keys on restore, which the build cannot see.
func reportUnreachableMinimum(rt *reflection.RunType, ctx *EmitContext) {
	if rt.Kind == reflection.KindUnion {
		for _, arm := range rt.Children {
			if arm = ctx.ResolveRef(arm); arm != nil && arm.Kind != reflection.KindUnion {
				reportUnreachableMinimum(arm, ctx)
			}
		}
		return
	}
	if rt.Kind != reflection.KindObjectLiteral || rt.FormatAnnotation == nil {
		return
	}
	minimum, found := formats.ReadNumberParam(rt.FormatAnnotation.Params, "minProperties")
	object := wireObjectOf(rt, ctx, wireKeyed)
	if !found || object.HasIndex() {
		return
	}
	kept := 0
	for _, member := range object.Members {
		// A required roleAbsent key comes back holding `undefined`.
		if member.Role == roleProp || member.Role == roleAbsent {
			kept++
		}
	}
	if float64(kept) < minimum {
		ctx.EmitDiagnostic(diagnostics.CodeFMTInvalidParams, unreachableMinimum)
	}
}

// nonDataRules: a non-data child matches nothing. `never` says so on purpose; ContainsNoValue checks it in `contains`.
func nonDataRules(rt *reflection.RunType, resolve RefResolver) []string {
	var messages []string
	refuse := func(rule string, child *reflection.RunType) {
		switch reflection.ValueNonData(resolve(child), resolve) {
		case reflection.Data, reflection.NonDataNever:
		default:
			messages = append(messages, "`"+rule+"` names a type that is not data (a symbol, a function, a `Promise`), so nothing can match it")
		}
	}
	for _, check := range rt.Contains {
		refuse("contains", check.Child)
	}
	for _, check := range rt.PatternProps {
		refuse("patternProperties", check.Value)
	}
	return messages
}

func refusedRules(rt *reflection.RunType) []string {
	objectRules := len(rt.PatternProps) > 0 || len(rt.PropNames) > 0
	collection := ""
	if rt.FormatAnnotation != nil {
		switch rt.FormatAnnotation.Name {
		case "formattedObject":
			objectRules = true
		case "formattedArray", "formattedSet", "formattedMap":
			collection = rt.FormatAnnotation.Name
		}
	}
	if !objectRules && collection == "" && len(rt.Contains) == 0 {
		return nil
	}
	if reflection.NonDataOf(rt, nil) != reflection.Data {
		return nil
	}
	takes := takenRulesVisitor(rt)
	if takes.unchecked {
		return nil
	}
	var messages []string
	if objectRules && !takes.object {
		messages = append(messages, objectRulesRefused)
	}
	if (collection != "" && collection != takes.collection) || (len(rt.Contains) > 0 && takes.collection == "") {
		messages = append(messages, collectionRulesRefused)
	}
	return messages
}

// takenRules is which rules a type checks; collection is the format name of its own collection family.
type takenRules struct {
	object     bool
	collection string
	// unchecked types never get a message: non-data has its own error, a union's rule sits on each arm, `any` absorbs it.
	unchecked bool
}

//mion:visitor TestTakenRules_EveryKindHasARow
func takenRulesVisitor(rt *reflection.RunType) takenRules {
	switch rt.Kind {
	case reflection.KindObjectLiteral, reflection.KindObject:
		return takenRules{object: true}
	case reflection.KindArray, reflection.KindTuple:
		return takenRules{object: true, collection: "formattedArray"}
	case reflection.KindClass:
		switch rt.SubKind {
		case reflection.SubKindNone:
			return takenRules{object: true}
		case reflection.SubKindSet:
			return takenRules{collection: "formattedSet"}
		case reflection.SubKindMap:
			return takenRules{collection: "formattedMap"}
		}
		return takenRules{}
	case reflection.KindVoid, reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindBigInt,
		reflection.KindNull, reflection.KindUndefined, reflection.KindLiteral, reflection.KindTemplateLiteral, reflection.KindEnum:
		return takenRules{}
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindSymbol, reflection.KindRegexp,
		reflection.KindFunction, reflection.KindMethod, reflection.KindMethodSignature, reflection.KindCallSignature,
		reflection.KindPromise, reflection.KindUnion, reflection.KindIntersection, reflection.KindProperty,
		reflection.KindPropertySignature, reflection.KindIndexSignature, reflection.KindParameter, reflection.KindTypeParameter,
		reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest, reflection.KindInfer, reflection.KindRef:
		return takenRules{unchecked: true}
	}
	panic("unreachable")
}
