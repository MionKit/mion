package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

const (
	objectRulesRefused = "object rules (`minProperties`, `maxProperties`, `patternProperties`, `propertyNames`, `closed`) need an object, record, " +
		"class, array or tuple: a Map, Set, Date, URL or Temporal type has no data keys"
	collectionRulesRefused = "collection rules (`minItems`, `maxItems`, `uniqueItems`, `contains`) need an array, tuple, Set or Map: " +
		"a class or interface that extends one is checked by its members, not as a collection"
)

// InvalidParams lists what is wrong with a node's rules: params that contradict, and rules its type never checks.
func InvalidParams(rt *reflection.RunType) []string {
	if rt == nil {
		return nil
	}
	var messages []string
	if emitter, ok := formats.LookupForRunType(rt); ok {
		if validator, ok := emitter.(formats.ParamValidator); ok {
			messages = append(messages, validator.ValidateParams(rt.FormatAnnotation)...)
		}
	}
	messages = append(messages, containsContradictions(rt)...)
	return append(messages, refusedRules(rt)...)
}

func reportInvalidParams(rt *reflection.RunType, ctx *EmitContext) {
	for _, message := range InvalidParams(rt) {
		ctx.EmitDiagnostic(diagnostics.CodeFMTInvalidParams, message)
	}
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
	// unchecked types never get a message: non-data has its own error, and the rest hold no value to check.
	unchecked bool
}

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
