package typefunctions

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// templatePart is a fixed text, a free `${string}`, or a `${number}` / `${bigint}`.
type templatePart struct {
	fixed        string
	free, number bool
}

func (part templatePart) String() string {
	if part.number {
		return "a `${number}` or `${bigint}`"
	}
	return "`" + part.fixed + "`"
}

// templatePartsOf joins fixed texts with literal placeholders.
func templatePartsOf(rt *reflection.RunType) ([]templatePart, bool) {
	texts, placeholders, ok := schemadoc.TemplateParts(rt)
	var parts []templatePart
	fixed := ""
	flush := func() {
		if fixed != "" {
			parts = append(parts, templatePart{fixed: fixed})
		}
		fixed = ""
	}
	for i, text := range texts {
		fixed += text
		if i == len(placeholders) {
			break
		}
		kind, _ := schemadoc.SpanKind(placeholders[i]["kind"])
		literal, hasLiteral := placeholders[i]["literal"]
		switch {
		case kind == reflection.KindLiteral && hasLiteral:
			fixed += stringifyLiteral(literal)
		case kind == reflection.KindNumber || kind == reflection.KindBigInt:
			flush()
			parts = append(parts, templatePart{number: true})
		default:
			flush()
			parts = append(parts, templatePart{free: true})
		}
	}
	flush()
	return parts, ok
}

// JoinedTemplateProblems says why a template and the format joined to it cannot both hold.
// It may refuse a rewrite that happens to fit, and never misses one that can break the template.
func JoinedTemplateProblems(rt *reflection.RunType) []string {
	if !isJoinedTemplate(rt) {
		return nil
	}
	parts, ok := templatePartsOf(rt)
	if !ok {
		return nil
	}
	var messages []string
	if rt.Overrides["validate"] == "" {
		if problem := templateContradiction(rt, parts); problem != "" {
			messages = append(messages, problem+" in the template "+templateText(rt)+", so no text passes both")
		}
	}
	// Only the run time knows what a user's own function does.
	if rt.Overrides["formatTransform"] == "" {
		if rewrite, touched := brokenByRewrite(parts, rt.FormatAnnotation.Params); rewrite != "" {
			messages = append(messages, fmt.Sprintf("`%s` can change %s in the template %s, which then refuses the text: remove the rewrite or change the template", rewrite, touched, templateText(rt)))
		}
	}
	return messages
}

func templateContradiction(rt *reflection.RunType, parts []templatePart) string {
	params := rt.FormatAnnotation.Params
	shortest := 0
	for _, part := range parts {
		if !part.free {
			shortest += max(1, jsquote.CodePointLen(part.fixed))
		}
	}
	for _, name := range []string{"maxLength", "length"} {
		if limit, ok := formats.ReadNumberParam(params, name); ok && limit < float64(shortest) {
			return fmt.Sprintf("`%s: %s` is less than the %d characters always", name, formats.FormatNumber(limit), shortest)
		}
	}
	if rt.FormatAnnotation.Name != "stringFormat" {
		return ""
	}
	for _, part := range parts {
		for _, char := range part.fixed {
			if char > 0xffff || char == utf8.RuneError {
				continue
			}
			if chars, flags, ok := formats.ReadCharParam(params, "allowedChars"); ok && !formats.ContainsChar(chars, char, flags != "") {
				return fmt.Sprintf("`allowedChars` leaves out `%c`, a fixed character", char)
			}
			if chars, flags, ok := formats.ReadCharParam(params, "disallowedChars"); ok && formats.ContainsChar(chars, char, flags != "") {
				return fmt.Sprintf("`disallowedChars` has `%c`, a fixed character", char)
			}
		}
	}
	allowed, _ := params["allowedValues"].(map[string]any)
	values, _ := allowed["val"].([]any)
	if len(values) == 0 {
		return ""
	}
	source, _ := buildTemplateLiteralRegex(rt)
	// Ignoring the case of both can only find more fits.
	template, err := regexp.Compile("(?i)" + source)
	if err != nil {
		return ""
	}
	if !slices.ContainsFunc(values, func(value any) bool {
		text, isText := value.(string)
		return !isText || template.MatchString(text)
	}) {
		return "no entry of `allowedValues` fits"
	}
	return ""
}

// brokenByRewrite names the first rewrite that can break the template and the part it changes, "" for none.
func brokenByRewrite(parts []templatePart, params map[string]any) (rewrite, touched string) {
	if separators, _ := params["separators"].(string); formats.ReadTransformParams(params)["stripSeparators"] == true {
		for _, separator := range separators {
			if part := touchedBySearch(parts, string(separator)); part != nil {
				return "transform.stripSeparators", part.String()
			}
		}
	}
	if rewrite, touched = brokenByText(parts, formats.ReadTransformParams(params)); rewrite != "" {
		return "transform." + rewrite, touched
	}
	// An email's halves are rewritten last, each on its own.
	for _, half := range []string{"localPart", "domain"} {
		own, _ := params[half].(map[string]any)
		transform := formats.ReadTransformParams(own)
		if transform == nil {
			continue
		}
		for _, halves := range emailHalvesOf(parts) {
			if rewrite, touched = brokenByText(halves[half], transform); rewrite != "" {
				return half + ".transform." + rewrite, touched
			}
		}
	}
	return "", ""
}

// emailHalvesOf lists every way the last `@` can split the template: at a fixed one, or inside a free part.
func emailHalvesOf(parts []templatePart) []map[string][]templatePart {
	var found []map[string][]templatePart
	split := func(i int, before, after templatePart) {
		found = append(found, map[string][]templatePart{
			"localPart": append(slices.Clone(parts[:i]), before),
			"domain":    append([]templatePart{after}, parts[i+1:]...),
		})
	}
	for i := len(parts) - 1; i >= 0; i-- {
		if parts[i].free {
			split(i, parts[i], parts[i])
		} else if at := strings.LastIndexByte(parts[i].fixed, '@'); at >= 0 {
			split(i, templatePart{fixed: parts[i].fixed[:at]}, templatePart{fixed: parts[i].fixed[at+1:]})
			break
		}
	}
	return found
}

// brokenByText judges each step alone, for each keeps every text in the template; the case changes are one step.
func brokenByText(parts []templatePart, transform map[string]any) (rewrite, touched string) {
	parts = slices.DeleteFunc(slices.Clone(parts), func(part templatePart) bool { return part == templatePart{} })
	for _, name := range []string{"replace", "replaceAll"} {
		if replacement, ok := transform[name].(map[string]any); ok {
			search, _ := replacement["searchValue"].(string)
			if part := touchedBySearch(parts, search); part != nil {
				return name, part.String()
			}
		}
	}
	if transform["trim"] == true {
		if part := touchedByTrim(parts); part != nil {
			return "trim", part.String()
		}
	}
	lowers, uppers, capitalizes := transform["lowercase"] == true, transform["uppercase"] == true, transform["capitalize"] == true
	isFirst, isOnlyFirst := true, true
	for _, part := range parts {
		if part.free {
			isOnlyFirst = false
			continue
		}
		for i, char := range part.fixed {
			capital := capitalizes && isFirst && i == 0
			if !keepsCase(char, lowers, uppers, capital) || capital && !isOnlyFirst && !keepsCase(char, lowers, uppers, false) {
				return caseStep(char, lowers, uppers), part.String()
			}
		}
		isFirst = false
	}
	return "", ""
}

// caseStep is the first case change that does not keep char.
func caseStep(char rune, lowers, uppers bool) string {
	switch {
	case lowers && !keepsCase(char, true, false, false):
		return "lowercase"
	case uppers && !keepsCase(char, false, true, false):
		return "uppercase"
	}
	return "capitalize"
}

// touchedBySearch is the first part a match of search can overlap. An empty search matches everywhere.
func touchedBySearch(parts []templatePart, search string) *templatePart {
	half, _ := jsquote.HalfCharacter(search)
	for i, part := range parts {
		if part.free {
			continue
		}
		if len(search) == 0 || half >= 0 || part.number && strings.ContainsAny(search, "0123456789.-") {
			return &part
		}
		if part.number {
			continue
		}
		if fixedHalf, _ := jsquote.HalfCharacter(part.fixed); fixedHalf >= 0 {
			return &part
		}
		for start := 1 - len(search); start < len(part.fixed); start++ {
			end := start + len(search)
			if start < 0 && i == 0 || end > len(part.fixed) && i == len(parts)-1 {
				continue
			}
			from, to := max(start, 0), min(end, len(part.fixed))
			if part.fixed[from:to] == search[from-start:to-start] {
				return &part
			}
		}
	}
	return nil
}

// touchedByTrim: a free part can be empty, so the fixed text after it can stand at the edge.
func touchedByTrim(parts []templatePart) *templatePart {
	isSpace := func(char rune) bool { return char == 0xfeff || char != 0x85 && unicode.IsSpace(char) }
	held := slices.DeleteFunc(slices.Clone(parts), func(part templatePart) bool { return part.free })
	for i, part := range held {
		if i == 0 && strings.TrimLeftFunc(part.fixed, isSpace) != part.fixed ||
			i == len(held)-1 && strings.TrimRightFunc(part.fixed, isSpace) != part.fixed {
			return &part
		}
	}
	return nil
}

// keepsCase: the steps leave char as it is, in their order. Go lacks the mappings to several letters (`ß` to `SS`),
// so beyond ASCII a letter must be of the asked case already.
func keepsCase(char rune, lowers, uppers, capital bool) bool {
	uppers = uppers || capital && char <= 0xffff
	// Half a character can join the one beside it and change with it.
	if char == utf8.RuneError {
		return !lowers && !uppers
	}
	if char > unicode.MaxASCII {
		isOther := func(toCase func(rune) rune, other *unicode.RangeTable) bool {
			return toCase(char) != char || unicode.In(char, other, unicode.Title) || !unicode.In(char, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S, unicode.Z, unicode.C)
		}
		return !(lowers && isOther(unicode.ToLower, unicode.Upper)) && !(uppers && isOther(unicode.ToUpper, unicode.Lower))
	}
	result := char
	if lowers {
		result = unicode.ToLower(result)
	}
	if uppers {
		result = unicode.ToUpper(result)
	}
	return result == char
}
