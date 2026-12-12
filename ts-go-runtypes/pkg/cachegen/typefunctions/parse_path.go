package typefunctions

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
)

// A parse error names where it failed in scriptc's spelling (`$`, `.key`, `[index]`), the same on Node and native.
// Emit sites write a placeholder over the value's accessor; Walker.Compile resolves it once every local's binding
// is in the text, so the path costs nothing until a throw.
const (
	pathOpen  = "\x00path:"
	pathClose = "\x00"
)

func pathPlaceholder(accessor string) string {
	return pathOpen + accessor + pathClose
}

// invalidAt is the parse throw: what was expected, where, and the kind of value found there.
func invalidAt(expected, accessor string) string {
	return "utl.invalid(" + jsquote.Single(expected) + "," + pathPlaceholder(accessor) + ",utl.kindOf(" + accessor + "))"
}

// throwInvalidAt is invalidAt as a statement.
func throwInvalidAt(expected, accessor string) string {
	return "throw " + invalidAt(expected, accessor) + ";"
}

// throwMissingAt is the throw for a required key that is not there: its kind is always undefined, and reading it
// after an `in` test would narrow the value to never.
func throwMissingAt(expected, accessor string) string {
	return "throw utl.invalid(" + jsquote.Single(expected) + "," + pathPlaceholder(accessor) + ",'undefined');"
}

// wrapDepCallPath prefixes a nested parse error with where the dep read its value; anything else rethrows unchanged.
func wrapDepCallPath(ctx *EmitContext, call string, expression bool) RTCode {
	errVar := ctx.NextLocalVar("de")
	catch := "catch(" + errVar + "){throw utl.atPath(" + errVar + "," + pathPlaceholder(ctx.Vλl) + ");}"
	if expression {
		return RTCode{Code: "try{return " + call + ";}" + catch, Type: CodeRB}
	}
	return RTCode{Code: "try{" + call + ";}" + catch, Type: CodeS}
}

// resolveParsePaths turns every placeholder in code into a JS path expression, reading local bindings from sources.
// It also returns the identifiers those expressions read, which a hoisted ctx fn may not have in scope.
func resolveParsePaths(code string, rootArg string, sources []string) (string, []string) {
	if !strings.Contains(code, pathOpen) {
		return code, nil
	}
	bindings := map[string]string{}
	keyVars := map[string]bool{}
	for _, source := range sources {
		collectBindings(source, bindings)
		for _, match := range forInKey.FindAllStringSubmatch(source, -1) {
			keyVars[match[1]] = true
		}
	}
	var out strings.Builder
	var reads []string
	for {
		start := strings.Index(code, pathOpen)
		if start < 0 {
			out.WriteString(code)
			return out.String(), reads
		}
		end := strings.Index(code[start+len(pathOpen):], pathClose)
		accessor := code[start+len(pathOpen) : start+len(pathOpen)+end]
		out.WriteString(code[:start])
		expr, exprReads := pathExpr(accessor, rootArg, bindings, keyVars)
		out.WriteString(expr)
		reads = append(reads, exprReads...)
		code = code[start+len(pathOpen)+end+len(pathClose):]
	}
}

var (
	forInKey    = regexp.MustCompile(`for \((?:const|let) (\w+) in `)
	loopBinding = regexp.MustCompile(`for \((?:const|let) (\w+)\b`)
)

// pathExpr renders accessor's path as a JS string expression, `undefined` when its root is no known value.
// A for-in key reads as `.key` like scriptc prints it, any other dynamic piece as `[index]`.
func pathExpr(accessor, rootArg string, bindings map[string]string, keyVars map[string]bool) (string, []string) {
	pieces, ok := pathPieces(accessor, rootArg, bindings, 0)
	if !ok {
		return "undefined", nil
	}
	var parts, reads []string
	var static strings.Builder
	for _, piece := range pieces {
		if !piece.dynamic {
			static.WriteString(piece.text)
			continue
		}
		closer := "]"
		if keyVars[piece.text] {
			static.WriteString(".")
			closer = ""
		} else {
			static.WriteString("[")
		}
		parts = append(parts, jsquote.Single(static.String()), piece.text)
		reads = append(reads, identifiersIn(piece.text)...)
		static.Reset()
		static.WriteString(closer)
	}
	if static.Len() > 0 || len(parts) == 0 {
		parts = append(parts, jsquote.Single(static.String()))
	}
	return strings.Join(parts, "+"), reads
}

// passPathReads gives a hoisted ctx fn each index its paths read but its scope lacks (`i0` of the caller's loop):
// a trailing param, passed at every call site, to a fixpoint since a caller may itself be a ctx fn.
func passPathReads(body string, items map[string]string, keys []string, reads map[string][]string, sources []string) string {
	for changed := true; changed; {
		changed = false
		for _, key := range keys {
			name, paramsEnd, ok := ctxFnDef(items[key])
			if !ok {
				continue
			}
			declared := ctxFnScope(items[key], paramsEnd)
			for _, id := range reads[key] {
				if declared[id] {
					continue
				}
				declared[id] = true
				changed = true
				items[key] = addParam(items[key], paramsEnd, id, sources)
				_, paramsEnd, _ = ctxFnDef(items[key])
				body = addCallArg(body, name, id)
				for _, other := range keys {
					if updated := addCallArg(items[other], name, id); updated != items[other] {
						items[other] = updated
						reads[other] = append(reads[other], id)
					}
				}
			}
		}
	}
	return body
}

const ctxFnDefPrefix = "const "

// ctxFnDef reads `const NAME = function(PARAMS)`: the name and the index of the params' closing paren.
func ctxFnDef(def string) (string, int, bool) {
	rest, ok := strings.CutPrefix(def, ctxFnDefPrefix)
	if !ok {
		return "", 0, false
	}
	name, rest, ok := strings.Cut(rest, " = function(")
	if !ok || name == "" {
		return "", 0, false
	}
	open := len(def) - len(rest) - 1
	close := matchingParen(def[open:])
	if close < 0 {
		return "", 0, false
	}
	return name, open + close, true
}

// ctxFnScope is a ctx fn's params plus the locals it declares.
func ctxFnScope(def string, paramsEnd int) map[string]bool {
	scope := map[string]bool{}
	open := strings.Index(def, "function(") + len("function(")
	for _, param := range strings.Split(JsText(def[open:paramsEnd]), ",") {
		if param = strings.TrimSpace(param); param != "" {
			scope[param] = true
		}
	}
	locals := map[string]string{}
	collectBindings(def[paramsEnd:], locals)
	for local := range locals {
		scope[local] = true
	}
	for _, match := range loopBinding.FindAllStringSubmatch(def[paramsEnd:], -1) {
		scope[match[1]] = true
	}
	return scope
}

// addParam appends id as an optional param, a number when it is a loop counter (`let i0 = 0`).
func addParam(def string, paramsEnd int, id string, sources []string) string {
	paramType := "any"
	for _, source := range sources {
		if strings.Contains(source, "let "+id+" = 0") {
			paramType = "number"
			break
		}
	}
	open := strings.Index(def, "function(") + len("function(")
	separator := ","
	if strings.TrimSpace(def[open:paramsEnd]) == "" {
		separator = ""
	}
	return def[:paramsEnd] + separator + id + tsMark + "?: " + paramType + tsMark + def[paramsEnd:]
}

// addCallArg appends id to every call of the ctx fn name in code.
func addCallArg(code, name, id string) string {
	call := name + "("
	var out strings.Builder
	for {
		index := strings.Index(code, call)
		if index < 0 {
			out.WriteString(code)
			return out.String()
		}
		if index > 0 && isIdentPart(code[index-1]) {
			out.WriteString(code[:index+len(call)])
			code = code[index+len(call):]
			continue
		}
		close := matchingParen(code[index+len(name):])
		if close < 0 {
			out.WriteString(code)
			return out.String()
		}
		end := index + len(name) + close
		separator := ","
		if end == index+len(call) {
			separator = ""
		}
		out.WriteString(code[:end] + separator + id + ")")
		code = code[end+1:]
	}
}

type pathPiece struct {
	text    string
	dynamic bool
}

// pathPieces walks accessor left to right: its root is the fn's argument (`$`) or a local bound to another accessor.
func pathPieces(accessor, rootArg string, bindings map[string]string, depth int) ([]pathPiece, bool) {
	accessor = stripAccessorNoise(accessor)
	if depth > 32 || accessor == "" || !isIdentStart(accessor[0]) {
		return nil, false
	}
	end := 1
	for end < len(accessor) && isIdentPart(accessor[end]) {
		end++
	}
	root := accessor[:end]
	// A key of an object built empty binds on its own (collectMemberBindings).
	if bindings[root] == "{}" {
		if member := memberAssignment.FindStringSubmatch(accessor[:end] + firstMember(accessor[end:]) + " = "); member != nil {
			if value := bindings[root+member[2]]; value != "" {
				return pathPieces(value+accessor[end+len(member[2]):], rootArg, bindings, depth+1)
			}
		}
		if origin := bindings[root+originSuffix]; origin != "" && firstMember(accessor[end:]) == "" {
			return pathPieces(origin+accessor[end:], rootArg, bindings, depth+1)
		}
	}
	var pieces []pathPiece
	switch {
	case root == rootArg:
		pieces = []pathPiece{{text: "$"}}
	case bindings[root] != "":
		parent, ok := pathPieces(bindings[root], rootArg, bindings, depth+1)
		if !ok {
			return nil, false
		}
		pieces = parent
	default:
		return nil, false
	}
	rest := accessor[end:]
	for rest != "" {
		switch {
		case strings.HasPrefix(rest, "?."):
			rest = rest[1:]
		case rest[0] == '!':
			rest = rest[1:]
		case rest[0] == '.':
			nameEnd := 1
			for nameEnd < len(rest) && isIdentPart(rest[nameEnd]) {
				nameEnd++
			}
			pieces = append(pieces, pathPiece{text: rest[:nameEnd]})
			rest = rest[nameEnd:]
		case rest[0] == '[':
			close := matchingBracket(rest)
			if close < 0 {
				return nil, false
			}
			pieces = append(pieces, bracketPiece(strings.TrimSpace(rest[1:close])))
			rest = rest[close+1:]
		default:
			return nil, false
		}
	}
	return pieces, true
}

// bracketPiece is `.key` for a quoted key (scriptc prints even an unsafe key bare), `[n]` for an index.
func bracketPiece(inner string) pathPiece {
	if key, ok := unquoteJS(inner); ok {
		return pathPiece{text: "." + key}
	}
	if _, err := strconv.Atoi(inner); err == nil {
		return pathPiece{text: "[" + inner + "]"}
	}
	return pathPiece{text: inner, dynamic: true}
}

// firstMember is rest's leading `.key` or `['key']`, "" when it starts with neither.
func firstMember(rest string) string {
	if strings.HasPrefix(rest, ".") {
		end := 1
		for end < len(rest) && isIdentPart(rest[end]) {
			end++
		}
		return rest[:end]
	}
	if strings.HasPrefix(rest, "['") {
		if close := matchingBracket(rest); close > 0 {
			return rest[:close+1]
		}
	}
	return ""
}

// stripAccessorNoise drops TS-only spans, wrapping parens, a TS cast and a trailing non-null assertion.
func stripAccessorNoise(accessor string) string {
	accessor = strings.TrimSpace(JsText(accessor))
	for {
		trimmed := accessor
		if index := strings.Index(trimmed, " as "); index >= 0 {
			trimmed = strings.TrimSpace(trimmed[:index])
		}
		if strings.HasPrefix(trimmed, "(") && matchingParen(trimmed) == len(trimmed)-1 {
			trimmed = strings.TrimSpace(trimmed[1 : len(trimmed)-1])
		}
		trimmed = strings.TrimSuffix(trimmed, "!")
		if trimmed == accessor {
			return accessor
		}
		accessor = trimmed
	}
}

func matchingParen(text string) int {
	return matchingPair(text, '(', ')')
}

func matchingBracket(text string) int {
	return matchingPair(text, '[', ']')
}

// matchingPair finds the closer of text[0], skipping quoted strings.
func matchingPair(text string, open, closer byte) int {
	depth := 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\'', '"', '`':
			end := skipQuoted(text, i)
			if end < 0 {
				return -1
			}
			i = end
		case open:
			depth++
		case closer:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func skipQuoted(text string, start int) int {
	quote := text[start]
	for i := start + 1; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case quote:
			return i
		}
	}
	return -1
}

func unquoteJS(text string) (string, bool) {
	if len(text) < 2 || (text[0] != '\'' && text[0] != '"') || skipQuoted(text, 0) != len(text)-1 {
		return "", false
	}
	var out strings.Builder
	for i := 1; i < len(text)-1; i++ {
		if text[i] == '\\' && i+1 < len(text)-1 {
			i++
		}
		out.WriteByte(text[i])
	}
	return out.String(), true
}

// collectBindings records `let|const name[: T] = <accessor>` declarations; the emitters number every local, so a
// name binds once per function.
func collectBindings(code string, bindings map[string]string) {
	for _, keyword := range []string{"let ", "const "} {
		for offset := 0; ; {
			index := strings.Index(code[offset:], keyword)
			if index < 0 {
				break
			}
			start := offset + index
			offset = start + len(keyword)
			if start > 0 && isIdentPart(code[start-1]) {
				continue
			}
			nameEnd := offset
			for nameEnd < len(code) && isIdentPart(code[nameEnd]) {
				nameEnd++
			}
			name := code[offset:nameEnd]
			if name == "" {
				continue
			}
			valueStart := initializerStart(code, nameEnd)
			if valueStart < 0 {
				continue
			}
			valueEnd := statementEnd(code, valueStart)
			if valueEnd < 0 {
				continue
			}
			if _, seen := bindings[name]; !seen {
				value := strings.TrimSpace(code[valueStart:valueEnd])
				// A shallow copy `{...x}` reads x's keys.
				if copied := objectCopy.FindStringSubmatch(value); copied != nil {
					value = copied[1]
				}
				bindings[name] = value
			}
		}
	}
	collectMemberBindings(code, bindings)
}

var (
	objectCopy       = regexp.MustCompile(`^\{\.\.\.([A-Za-z_$][\w$]*)\}$`)
	memberAssignment = regexp.MustCompile(`([A-Za-z_$][\w$]*)(\.[A-Za-z_$][\w$]*|\['(?:[^'\\]|\\.)*'\]) = `)
)

// collectMemberBindings records `obj.key = <accessor>` for an object built empty (`const obj = {}`), as a positional
// union member is unpacked, so a read of `obj.key` names the slot it came from and `obj` the array.
func collectMemberBindings(code string, bindings map[string]string) {
	for _, match := range memberAssignment.FindAllStringSubmatchIndex(code, -1) {
		root := code[match[2]:match[3]]
		if bindings[root] != "{}" || (match[0] > 0 && isIdentPart(code[match[0]-1])) {
			continue
		}
		key := root + code[match[4]:match[5]]
		valueEnd := statementEnd(code, match[1])
		if valueEnd < 0 {
			continue
		}
		value := strings.TrimSpace(code[match[1]:valueEnd])
		if _, seen := bindings[key]; !seen {
			bindings[key] = value
		}
		// The object as a whole stands where its slots came from: `obj.key = arr[1]` puts it at arr.
		if slot := indexedSlot.FindStringSubmatch(value); slot != nil {
			if _, seen := bindings[root+originSuffix]; !seen {
				bindings[root+originSuffix] = slot[1]
			}
		}
	}
}

// originSuffix keys an object built empty to the array its slots came from.
const originSuffix = "#origin"

var indexedSlot = regexp.MustCompile(`^([A-Za-z_$][\w$]*)\[\d+\]$`)

// initializerStart skips an optional type annotation to the `=` of a declaration, -1 when there is none.
func initializerStart(code string, from int) int {
	for i := from; i < len(code); i++ {
		switch code[i] {
		case ';', ',', ')':
			return -1
		case '=':
			if i+1 < len(code) && (code[i+1] == '=' || code[i+1] == '>') {
				i++
				continue
			}
			return i + 1
		}
	}
	return -1
}

// statementEnd is the `;` ending the expression at from, outside brackets and strings.
func statementEnd(code string, from int) int {
	depth := 0
	for i := from; i < len(code); i++ {
		switch code[i] {
		case '\'', '"', '`':
			end := skipQuoted(code, i)
			if end < 0 {
				return -1
			}
			i = end
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth == 0 {
				return i
			}
			depth--
		case ';', ',':
			if depth == 0 {
				return i
			}
		}
	}
	return len(code)
}

// depCallPather is an emitter whose dep calls can throw a parse error, so each call prefixes the child's path.
type depCallPather interface {
	prefixesDepPath(ctx *EmitContext) bool
}

func (ParseEmitter) prefixesDepPath(*EmitContext) bool { return true }

// The JSON restores throw on a wrong union index or fixed-tuple length, and the typed clone on any wrong shape.
func (RestoreFromJsonEmitter) prefixesDepPath(*EmitContext) bool      { return true }
func (RestoreFromJsonCloneEmitter) prefixesDepPath(*EmitContext) bool { return true }
func (CompactFromJsonEmitter) prefixesDepPath(*EmitContext) bool      { return true }
