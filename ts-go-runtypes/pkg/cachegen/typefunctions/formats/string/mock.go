package string

import (
	"math"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// The forms, their order and their fallbacks are the walker's (packages/run-types/src/mocking/mockStringFormat.ts).

// mockText is a drawn string and the code point sizes it can have. No node: only the walker mocks it.
type mockText struct {
	node        *codenode.Node
	least, most float64
}

type textMocker struct {
	call *codenode.Accessor
	ctx  formats.EmitContext
}

func (stringFormatEmitter) EmitMock(annotation *reflection.FormatAnnotation, call *codenode.Accessor, ctx formats.EmitContext) (*codenode.Node, bool) {
	text := textMocker{call, ctx}.plain(annotation.Params, "")
	return text.node, text.node != nil
}

func (domainEmitter) EmitMock(annotation *reflection.FormatAnnotation, call *codenode.Accessor, ctx formats.EmitContext) (*codenode.Node, bool) {
	mocker := textMocker{call, ctx}
	return mocker.within(mocker.domain(annotation.Params), annotation.Params)
}

func (emailEmitter) EmitMock(annotation *reflection.FormatAnnotation, call *codenode.Accessor, ctx formats.EmitContext) (*codenode.Node, bool) {
	mocker := textMocker{call, ctx}
	return mocker.within(mocker.email(annotation.Params), annotation.Params)
}

func (urlEmitter) EmitMock(annotation *reflection.FormatAnnotation, call *codenode.Accessor, ctx formats.EmitContext) (*codenode.Node, bool) {
	mocker := textMocker{call, ctx}
	return mocker.within(mocker.url(annotation.Params), annotation.Params)
}

// The bounds are the href's: escapes and punycode make it at most 12 times the text plus 16, and it can be much shorter.
func (nativeUrlEmitter) EmitMock(annotation *reflection.FormatAnnotation, call *codenode.Accessor, ctx formats.EmitContext) (*codenode.Node, bool) {
	mocker := textMocker{call, ctx}
	text := mocker.url(annotation.Params)
	if !(mockText{nil, 0, 12*text.most + 16}).fits(annotation.Params) {
		text.node = mocker.redraw(codenode.Atom("new URL(", text.node, ").href"), annotation.Params)
	}
	return codenode.Atom("new URL(", text.node, ")"), true
}

func (uuidEmitter) EmitMock(annotation *reflection.FormatAnnotation, call *codenode.Accessor, ctx formats.EmitContext) (*codenode.Node, bool) {
	if annotation.Params["version"] == "7" {
		return formats.MockDraw(ctx, call, purefnids.MockUuidV7), true
	}
	return formats.MockDraw(ctx, call, purefnids.MockUuidV4), true
}

func (creditCardEmitter) EmitMock(annotation *reflection.FormatAnnotation, call *codenode.Accessor, ctx formats.EmitContext) (*codenode.Node, bool) {
	networks := codenode.Text("undefined")
	if names := samplesFromValue(annotation.Params["networks"]); len(names) > 0 {
		networks = hoistPool(ctx, names)
	}
	return formats.MockDraw(ctx, call, purefnids.MockCardNumber, networks, call.Member("o", true).Member("testCreditCards", true).Node()), true
}

func (ipEmitter) EmitMock(annotation *reflection.FormatAnnotation, call *codenode.Accessor, ctx formats.EmitContext) (*codenode.Node, bool) {
	version := ipVersion(annotation.Params)
	if version != "4" && version != "6" {
		version = "0"
	}
	flag := func(key string) *codenode.Node {
		on, _ := formats.ReadBoolParam(annotation.Params, key)
		return codenode.Constant(on)
	}
	return formats.MockDraw(ctx, call, purefnids.MockIp, codenode.Text(version), flag("allowLocalHost"), flag("allowPort")), true
}

func (text mockText) fits(params map[string]any) bool {
	minLength, hasMin := formats.ReadNumberParam(params, "minLength")
	maxLength, hasMax := formats.ReadNumberParam(params, "maxLength")
	return !(hasMin && text.least < minLength || hasMax && text.most > maxLength)
}

// within draws again only for a text the bounds may reject.
func (mocker textMocker) within(text mockText, params map[string]any) (*codenode.Node, bool) {
	if text.node == nil || text.fits(params) {
		return text.node, text.node != nil
	}
	return mocker.redraw(text.node, params), true
}

func (mocker textMocker) redraw(draw *codenode.Node, params map[string]any) *codenode.Node {
	bound := func(key string) string {
		if value, ok := formats.ReadNumberParam(params, key); ok {
			return formats.FormatNumber(value)
		}
		return "undefined"
	}
	return codenode.Atom(formats.PureFnAlias(mocker.ctx, purefnids.MockRedraw), "(()=>", draw, ","+bound("minLength")+","+bound("maxLength")+")")
}

func (left mockText) then(separator string, right mockText) mockText {
	if left.node == nil || right.node == nil {
		return mockText{}
	}
	size := float64(codePointLen(separator))
	return mockText{codenode.Code(left.node, "+"+jsquote.Double(separator)+"+", right.node), left.least + size + right.least, left.most + size + right.most}
}

func fixedText(text string) mockText {
	size := float64(codePointLen(text))
	return mockText{codenode.Text(jsquote.Double(text)), size, size}
}

// hoistPool declares a list once per content.
func hoistPool(ctx formats.EmitContext, pool []string) *codenode.Node {
	quoted := make([]string, len(pool))
	for i, sample := range pool {
		quoted[i] = jsquote.Double(sample)
	}
	return formats.HoistText(ctx, "pool", "["+strings.Join(quoted, ",")+"]")
}

// pick draws even from a pool of one, and nothing from an empty one.
func (mocker textMocker) pick(pool []string, fallback string) mockText {
	if len(pool) == 0 {
		return fixedText(fallback)
	}
	text := mockText{node: formats.MockDraw(mocker.ctx, mocker.call, purefnids.MockPick, hoistPool(mocker.ctx, pool)), least: math.Inf(1)}
	for _, sample := range pool {
		size := float64(codePointLen(sample))
		text.least, text.most = min(text.least, size), max(text.most, size)
	}
	return text
}

func paramObject(params map[string]any, key string) map[string]any {
	object, _ := params[key].(map[string]any)
	return object
}

// ownOrPatternSamples: an empty own list hides the pattern's.
func ownOrPatternSamples(params map[string]any) []string {
	if own := samplesFromValue(params["mockSamples"]); own != nil {
		return own
	}
	return samplesFromValue(paramObject(params, "pattern")["mockSamples"])
}

// plain is a `stringFormat`; part is the email param that holds it, empty for a format of its own.
func (mocker textMocker) plain(params map[string]any, part string) mockText {
	if allowed := paramObject(params, "allowedValues"); allowed != nil {
		return mocker.pick(samplesFromValue(allowed["val"]), "")
	}
	if hasGenerator(params) {
		return mocker.generated(params, part)
	}
	samples := ownOrPatternSamples(params)
	if samples == nil {
		samples = samplesFromValue(paramObject(params, "disallowedValues")["mockSamples"])
	}
	if fitting := lengthSurvivors(params, samples); len(fitting) > 0 {
		return mocker.pick(fitting, "")
	}
	if params["contentMediaType"] == "application/json" {
		if params["contentEncoding"] == "base64" {
			return fixedText("e30=")
		}
		return fixedText("{}")
	}
	chars, hasChars := paramObject(params, "allowedChars")["val"].(string)
	if !hasChars {
		chars, _ = paramObject(params, "disallowedChars")["mockSamples"].(string)
	}
	if chars == "" && params["pattern"] != nil {
		// A regex has no reverse, and no sample is left.
		return mockText{codenode.Atom(formats.PureFnAlias(mocker.ctx, purefnids.MockNoSample), "()"), 0, math.Inf(1)}
	}
	length := mocker.length(params)
	if chars != "" {
		if length.least < 1 {
			length = mockText{codenode.Atom("Math.max(1,", length.node, ")"), 1, max(1, length.most)}
		}
		length.node = formats.MockDraw(mocker.ctx, mocker.call, purefnids.MockChars, length.node, codenode.Text(jsquote.Double(chars)))
		return length
	}
	length.node = formats.MockDraw(mocker.ctx, mocker.call, purefnids.MockChars, length.node)
	return length
}

// length is the number expression of a drawn size, with its range.
func (mocker textMocker) length(params map[string]any) mockText {
	least, most := 1.0, 16.0
	if exact, ok := formats.ReadNumberParam(params, "length"); ok {
		return mockText{codenode.Text(formats.FormatNumber(exact)), exact, exact}
	}
	minLength, hasMin := formats.ReadNumberParam(params, "minLength")
	maxLength, hasMax := formats.ReadNumberParam(params, "maxLength")
	switch {
	case hasMin && hasMax:
		least, most = minLength, maxLength
	case hasMax:
		least, most = 0, maxLength
	case hasMin:
		least, most = minLength, minLength+8
	}
	drawn := formats.MockDraw(mocker.ctx, mocker.call, purefnids.MockInt, codenode.Text(formats.FormatNumber(least)), codenode.Text(formats.FormatNumber(most)))
	return mockText{drawn, least, most}
}

// domain leaves the length bounds to its caller: an email checks its own alone.
func (mocker textMocker) domain(params map[string]any) mockText {
	if allowed := samplesFromValue(paramObject(params, "allowedValues")["val"]); len(allowed) > 0 {
		return mocker.pick(allowed, "")
	}
	names, tld := paramObject(params, "names"), paramObject(params, "tld")
	if names != nil || tld != nil {
		return mocker.pick(ownOrPatternSamples(names), "example").then(".", mocker.pick(ownOrPatternSamples(tld), "com"))
	}
	return mocker.pick(ownOrPatternSamples(params), "example.com")
}

func (mocker textMocker) email(params map[string]any) mockText {
	localPart, domainPart := paramObject(params, "localPart"), paramObject(params, "domain")
	if localPart == nil && domainPart == nil {
		return mocker.pick(ownOrPatternSamples(params), "john@example.com")
	}
	local, domain := fixedText("user"), fixedText("example.com")
	if localPart != nil {
		local = mocker.plain(localPart, "localPart")
	}
	if domainPart != nil {
		domain = mocker.domain(domainPart)
	}
	return local.then("@", domain)
}

func (mocker textMocker) url(params map[string]any) mockText {
	return mocker.pick(ownOrPatternSamples(params), "https://example.com")
}
