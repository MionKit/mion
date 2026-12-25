package typefunctions

import (
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/scanner"
)

// checkSpacing asks the whole print, so it sees the gap between two nodes as well as one inside a text.
func checkSpacing(file *ast.SourceFile, fail func(problem string)) {
	text, literalEnds := file.Text(), literalSpans(file)
	for at := 0; at < len(text); at++ {
		if end := literalEnds[at]; end > at {
			at = end - 1
			continue
		}
		switch text[at] {
		case ';':
			if strings.HasPrefix(text[at+1:], "}") {
				fail("ends a statement right before a `}`: " + gapText(text, at))
				return
			}
		case ' ', '\n', '\t':
			if !needsGap(text[:at], text[at+1:]) {
				fail("holds a space the parser does not need: " + gapText(text, at))
				return
			}
		}
	}
}

func gapText(text string, at int) string {
	return preview(text[max(0, at-24):min(len(text), at+24)])
}

// literalSpans maps the start of each string, template and regex literal to its end.
func literalSpans(file *ast.SourceFile) map[int]int {
	ends := map[int]int{}
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		switch node.Kind {
		case ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral, ast.KindRegularExpressionLiteral,
			ast.KindTemplateHead, ast.KindTemplateMiddle, ast.KindTemplateTail:
			ends[scanner.GetTokenPosOfNode(node, file, false)] = node.End()
		}
		return node.ForEachChild(visit)
	}
	file.AsNode().ForEachChild(visit)
	return ends
}

// expressionKeywords take an expression, which a template cannot know starts with a bracket or a quote.
var expressionKeywords = map[string]bool{"return": true, "typeof": true, "in": true, "of": true, "instanceof": true, "new": true,
	"throw": true, "case": true, "void": true, "delete": true, "else": true, "do": true, "as": true, "is": true}

// wordOperators follow an expression, which a template cannot know ends with a bracket or a quote.
var wordOperators = map[string]bool{"in": true, "of": true, "instanceof": true, "as": true, "is": true}

// needsGap: without the space the parser reads another token, or a template beside a child could not know.
func needsGap(before, after string) bool {
	if before == "" || after == "" {
		return false
	}
	left, right := before[len(before)-1], after[0]
	word, next := lastWord(before), firstWord(after)
	switch {
	case word != "" && next != "":
		return true
	case expressionKeywords[word], wordOperators[next]:
		return true
	case left == right:
		return left == '+' || left == '-' || left == '/'
	case right == '.':
		return word != "" && word[0] >= '0' && word[0] <= '9'
	case left == '<':
		return strings.HasPrefix(after, "!--")
	}
	// The TS-only `!` of `a! = b`.
	return left == '!' && right == '='
}

func isWordByte(char byte) bool {
	return char == '_' || char == '$' || char >= 0x80 || char >= '0' && char <= '9' || char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z'
}

func lastWord(text string) string {
	from := len(text)
	for from > 0 && isWordByte(text[from-1]) {
		from--
	}
	return text[from:]
}

func firstWord(text string) string {
	to := 0
	for to < len(text) && isWordByte(text[to]) {
		to++
	}
	return text[:to]
}

func TestCheckSpacing_KeepsOnlyTheGapsTheParserNeeds(t *testing.T) {
	const space, fullStop = "holds a space", "ends a statement"
	for source, want := range map[string]string{
		"if(a in b)return c": "", "return 'x'": "", "return [a]": "", "throw new E(a)": "", "a- -b": "", "a+ +b": "", "a+b": "",
		"for(const k in(a))b()": "", "for(const [a] of b)c()": space, "f(a) in b": "", "(a as T)": "", "a! ===b": "", "'; }'": "",
		"/a ;}/.test(b)": "", "`a ;}${b} ;}`": "", "`${b }`": space, "5 .toFixed()": "", "a< !--b": "", "a/ /b/": "",
		"if (a)b": space, "a = b": space, "a + b": space, "f(a, b)": space, "{ a}": space, "a ;b": space, "a\n;b": space, "f() .b": space,
		"{a;}": fullStop, "if(a){b()}else{c();}": fullStop, "for(;;){}": "", "let x: T=1": space, "let x:A|B=1": "", "f(a)\n": space,
	} {
		var problems []string
		checkSpacing(parsePrint(source, core.ScriptKindTS), func(problem string) { problems = append(problems, problem) })
		if len(problems) != min(1, len(want)) || want != "" && !strings.HasPrefix(problems[0], want) {
			t.Errorf("%s: problems %q, want %q", source, problems, want)
		}
	}
}
