package typefunctions

import (
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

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

// LiteralCheck is the code judging a fixed value by the format joined to it, empty when nothing can be decided.
func LiteralCheck(rt *reflection.RunType) (body string, pureFns []string) {
	if rt.Kind != reflection.KindLiteral || rt.FormatAnnotation == nil || rt.FormatAnnotation.Refused() != "" || readsClock(rt.FormatAnnotation.Params) {
		return "", nil
	}
	base, ok := plainBase(rt)
	if !ok {
		return "", nil
	}
	emitter, ok := formats.Lookup(base, rt.FormatAnnotation.Name)
	if !ok {
		return "", nil
	}
	// Only the run time knows what a user's own function does.
	return formats.LiteralCheck(emitter, rt.FormatAnnotation, literalText(rt), rt.Overrides["validate"] == "", rt.Overrides["formatTransform"] == "")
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

// readsClock: a `now` limit gives another answer on another day.
func readsClock(params map[string]any) bool {
	for _, value := range params {
		switch typed := value.(type) {
		case string:
			if strings.HasPrefix(typed, "now") {
				return true
			}
		case map[string]any:
			if readsClock(typed) {
				return true
			}
		}
	}
	return false
}

// UnreachedRewrites lists the rewrites of a union that never run: a plain member of the same base is tried first.
// Two rewrites together are fine: TypeScript asks for them in `{id: TF.Uppercase; [key: string]: TF.Lowercase | TF.Uppercase}`.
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
		rewrite := "the `transform` of `" + memberName(member) + "`"
		if member.Overrides["formatTransform"] != "" {
			rewrite = "the `overrideFormatTransform` function of `" + memberName(member) + "`"
		}
		messages = append(messages, rewrite+" never runs: its union also has `"+taker+"`, which takes every "+
			map[reflection.ReflectionKind]string{reflection.KindString: "text", reflection.KindNumber: "number", reflection.KindBigInt: "bigint"}[base]+
			" as written. Remove one of the two")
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
	return known && emitter.EmitValidateCheck(rt.FormatAnnotation, codenode.Argument("v"), formats.NewScratchEmitContext()) == nil
}

func memberName(rt *reflection.RunType) string {
	if rt.FormatAnnotation != nil {
		return schemadoc.FormatTypeName(rt.FormatAnnotation)
	}
	if rt.TypeName != "" {
		return rt.TypeName
	}
	base, _ := plainBase(rt)
	return map[reflection.ReflectionKind]string{reflection.KindString: "string", reflection.KindNumber: "number", reflection.KindBigInt: "bigint"}[base]
}
