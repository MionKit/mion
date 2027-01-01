package typefunctions

import (
	"maps"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// isJoinedTemplate: a template literal joined to a format mion knows.
func isJoinedTemplate(rt *reflection.RunType) bool {
	_, known := formats.LookupForRunType(rt)
	return known && rt.Kind == reflection.KindTemplateLiteral
}

func mockJoinedTemplate(rt *reflection.RunType, ctx *EmitContext) RTCode {
	regex, ok := buildTemplateLiteralRegex(rt)
	if !ok {
		return mockThrow(mockWrongRules)
	}
	text := mockFittedTemplate(rt, func(text *codenode.Accessor) *codenode.Node {
		return codenode.Join([]*codenode.Node{codenode.Atom(ctx.hoistRegex(regex), ".test(", text, ")"), parseFormatCheck(rt, ctx, text)}, "&&")
	}, ctx)
	return RTCode{Node: codenode.Cast(text.Node, ctx.valueType(rt), codenode.GroupsChild), Type: CodeE}
}

// mockFittedTemplate draws a text that fits a template and its format, or throws. The two draws take turns:
// a UUID in `${string}-${string}` needs the format's, `id-${string}` the template's.
func mockFittedTemplate(template *reflection.RunType, fits func(text *codenode.Accessor) *codenode.Node, ctx *EmitContext) RTCode {
	asString := *template
	asString.Kind, asString.Literal = reflection.KindString, nil
	draw, known := mockFormat(&asString, ctx)
	if !known || draw == nil {
		return ctx.AsExpression(mockThrow(mockWrongRules))
	}
	ofTemplate := mockRewritten(&asString, mockTemplateText(template, mockFreeTexts(template, ctx), ctx), ctx)
	ofFormat := mockRewritten(&asString, draw, ctx)
	text := ctx.element("text", nil)
	isFit := codenode.Function(codenode.FunctionCode{Form: codenode.ArrowForm, Params: []codenode.Param{formats.Param(ctx, text, "string")}, Body: fits(text), Returns: true})
	fitted := codenode.Atom(ctx.UsePureFn(purefnids.MockFittedText), "(()=>", ofFormat, ",()=>", ofTemplate, ",", isFit, ",", quoteJS(templateText(template)), ")")
	// A registered function's answer is never replaced, as for any format: the caller drops a key that does not fit.
	// Its slot is the template's: a string's is shared with formats whose answers do not fit its type.
	valueType := ctx.valueType(template)
	given := mockGiven(template, valueType, ctx)
	asked := mockAsked(template, valueType, ctx.Accessor())
	return expr("(", given, "=", asked, ")===undefined?", fitted, ":", mockRewritten(&asString, given, ctx))
}

// mockFreeTexts draws each `${string}`; a string format gives its characters, and its length limits less the fixed text.
func mockFreeTexts(template *reflection.RunType, ctx *EmitContext) func() *codenode.Node {
	texts, placeholders, _ := schemadoc.TemplateParts(template)
	fixed, free, drawn := utf8.RuneCountInString(strings.Join(texts, "")), 0, 0
	for _, placeholder := range placeholders {
		if kind, _ := schemadoc.SpanKind(placeholder["kind"]); kind == reflection.KindString || kind == reflection.KindAny || kind == reflection.KindUnknown {
			free++
		}
	}
	params := map[string]any{}
	maps.Copy(params, template.FormatAnnotation.Params)
	maps.DeleteFunc(params, func(name string, _ any) bool {
		return name != "allowedChars" && name != "disallowedChars" && name != "length" && name != "minLength" && name != "maxLength"
	})
	emitter, _ := formats.LookupForRunType(template)
	mocker, isMocker := emitter.(formats.Mocker)
	return func() *codenode.Node {
		part := maps.Clone(params)
		for _, name := range []string{"length", "minLength", "maxLength"} {
			if limit, ok := formats.ReadNumberParam(params, name); ok {
				// The first parts take what is left over, so the shares add up to the limit.
				part[name] = math.Max(0, math.Ceil((limit-float64(fixed)-float64(drawn))/float64(free)))
			}
		}
		drawn++
		if template.FormatAnnotation.Name == "stringFormat" && isMocker && len(part) > 0 {
			if text, ok := mocker.EmitMock(&reflection.FormatAnnotation{Name: template.FormatAnnotation.Name, Params: part}, ctx.Accessor(), ctx); ok {
				return text
			}
		}
		return mockStringDraw(ctx)
	}
}

// templateText is a template as written, for a message.
func templateText(template *reflection.RunType) string {
	texts, placeholders, _ := schemadoc.TemplateParts(template)
	var text strings.Builder
	for i, fixed := range texts {
		text.WriteString(fixed)
		if i < len(placeholders) {
			kind, _ := schemadoc.SpanKind(placeholders[i]["kind"])
			text.WriteString("${" + schemadoc.KindLabel(kind) + "}")
		}
	}
	return "`" + text.String() + "`"
}
