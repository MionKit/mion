package typefunctions

import (
	"maps"
	"slices"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

var kindWords = map[reflection.ReflectionKind]string{reflection.KindString: "string", reflection.KindNumber: "number", reflection.KindBigInt: "bigint"}

// plainBase is the kind of a text, number or bigint type, fixed values and templates included.
func plainBase(rt *reflection.RunType) (reflection.ReflectionKind, bool) {
	kind := rt.Kind
	if kind == reflection.KindTemplateLiteral {
		kind = reflection.KindString
	}
	if kind == reflection.KindLiteral {
		switch rt.Literal.(type) {
		case string:
			kind = reflection.KindString
		case int, int64, float64:
			kind = reflection.KindNumber
		}
		if hasFlag(rt.Flags, "bigint") {
			kind = reflection.KindBigInt
		}
	}
	return kind, kind == reflection.KindString || kind == reflection.KindNumber || kind == reflection.KindBigInt
}

// LiteralFormat is the format joined to a fixed value, which LookupForRunType does not find.
func LiteralFormat(rt *reflection.RunType) (formats.Emitter, bool) {
	if rt.Kind != reflection.KindLiteral || rt.FormatAnnotation == nil || rt.FormatAnnotation.Refused() != "" {
		return nil, false
	}
	base, ok := plainBase(rt)
	if !ok {
		return nil, false
	}
	return formats.Lookup(base, rt.FormatAnnotation.Name)
}

// LiteralCheck is the code judging a fixed value by the format joined to it, empty when nothing can be decided.
func LiteralCheck(rt *reflection.RunType) (body string, pureFns []string) {
	emitter, ok := LiteralFormat(rt)
	if !ok {
		return "", nil
	}
	annotation := *rt.FormatAnnotation
	annotation.Params = withoutClock(annotation.Params)
	// Only the run time knows what a user's own function does.
	return formats.LiteralCheck(emitter, &annotation, literalText(rt), rt.Overrides["validate"] == "", rt.Overrides["formatTransform"] == "")
}

// LiteralProblem words the rule LiteralCheck found broken.
func LiteralProblem(rt *reflection.RunType, rule, becomes string) string {
	format, literal := schemadoc.FormatTypeName(rt.FormatAnnotation), literalText(rt)
	if rule == formats.RewriteRule {
		return "the `transform` of `" + format + "` changes the fixed value `" + literal + "` into `" + quoteJS(becomes) +
			"`, so it never runs: remove the rewrite or change the value"
	}
	return "`" + literal + "` is joined with `" + format + "` and breaks its `" + rule + "`, so no value passes both"
}

// withoutClock drops the `now` limits: they give another answer on another day.
func withoutClock(params map[string]any) map[string]any {
	kept := make(map[string]any, len(params))
	for name, value := range params {
		if nested, ok := value.(map[string]any); ok {
			value = withoutClock(nested)
		}
		limit, _ := value.(string)
		if slices.Contains([]string{"min", "max", "gt", "lt"}, name) && strings.HasPrefix(limit, "now") {
			continue
		}
		kept[name] = value
	}
	return kept
}

// UnreachedRewrites lists the rewrites of a union that never run: a plain member of the same base is tried first.
// Two rewrites are fine: TypeScript needs both in `{id: TF.Uppercase; [key: string]: TF.Lowercase | TF.Uppercase}`.
func UnreachedRewrites(union *reflection.RunType, resolve RefResolver) []string {
	if union.Kind != reflection.KindUnion {
		return nil
	}
	plain := map[reflection.ReflectionKind]string{}
	var rewriting []*reflection.RunType
	for _, ref := range union.Children {
		member := resolve(ref)
		if member == nil {
			continue
		}
		if member.Overrides["formatTransform"] != "" || formatTransformExpr(member, codenode.Argument("v"), formats.NewScratchEmitContext()) != nil {
			rewriting = append(rewriting, member)
		} else if takesEveryValue(member) && plain[member.Kind] == "" {
			plain[member.Kind] = memberName(member)
		}
	}
	var messages []string
	for _, member := range rewriting {
		base, _ := plainBase(member)
		taker := plain[base]
		if taker == "" {
			continue
		}
		rewrite := "the `" + rewriteName(member) + "` of `" + memberName(member) + "`"
		if member.Overrides["formatTransform"] != "" {
			rewrite = "the `overrideFormatTransform` function of `" + memberName(member) + "`"
		}
		messages = append(messages, rewrite+" never runs: its union also has `"+taker+"`, which takes every "+
			strings.Replace(kindWords[base], "string", "text", 1)+" as written. Remove one of the two")
	}
	return messages
}

// takesEveryValue: a text, number or bigint type with no rule.
func takesEveryValue(rt *reflection.RunType) bool {
	base, ok := plainBase(rt)
	if !ok || rt.Kind != base || rt.Overrides["validate"] != "" {
		return false
	}
	if rt.FormatAnnotation == nil {
		return true
	}
	emitter, known := formats.LookupForRunType(rt)
	// A brand with your own name has no rule to run.
	return rt.FormatAnnotation.Refused() == "" && (!known || emitter.EmitValidateCheck(rt.FormatAnnotation, codenode.Argument("v"), formats.NewScratchEmitContext()) == nil)
}

func memberName(rt *reflection.RunType) string {
	if rt.FormatAnnotation != nil {
		return schemadoc.FormatTypeName(rt.FormatAnnotation)
	}
	if rt.TypeName != "" {
		return rt.TypeName
	}
	base, _ := plainBase(rt)
	return kindWords[base]
}

// rewriteName is `transform.lowercase`, or `transform` when the rewrite is in a part (`localPart`) or built in.
func rewriteName(rt *reflection.RunType) string {
	var names []string
	if rt.FormatAnnotation != nil {
		transform, _ := rt.FormatAnnotation.Params["transform"].(map[string]any)
		for _, name := range slices.Sorted(maps.Keys(transform)) {
			if transform[name] != false {
				names = append(names, name)
			}
		}
	}
	if len(names) == 0 {
		return "transform"
	}
	return "transform." + strings.Join(names, ", ")
}
