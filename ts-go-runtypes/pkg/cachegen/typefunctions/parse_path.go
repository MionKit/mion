package typefunctions

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/scanner"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// Parse error paths use scriptc's spelling (`$`, `.key`, `[index]`) on Node and native. Emit sites write a placeholder;
// Walker.Compile resolves it once every local's binding is in the text, so the path costs nothing until a throw.
const (
	pathOpen  = "\x00path:"
	pathClose = "\x00"
)

// addPath marks where the error path to at goes; Walker.Compile writes it.
func addPath(code *codenode.Builder, at *codenode.Accessor) {
	code.Add(pathOpen, at)
	if at.Step() == codenode.StepBeforeUnwrap {
		code.Add(beforeUnwrap, at.Item())
	}
	code.Text(pathClose)
}

// throwInvalidAt is the parse throw: what was expected, where, and the kind of value found there.
func throwInvalidAt(expected string, at *codenode.Accessor) *codenode.Node {
	return throwInvalid(jsquote.Single(expected), at)
}

// throwInvalid takes expected as code: texts and accessors.
func throwInvalid(expected any, at *codenode.Accessor) *codenode.Node {
	var throw codenode.Builder
	throw.Add("throw utl.invalid(", expected, ",")
	addPath(&throw, at)
	throw.Add(",utl.kindOf(", at, "));")
	return throw.Done()
}

// beforeUnwrap, then the unwrap's `[0]` reader, marks a path read before that in-place unwrap (`u0 = u0[1]`) ran.
const beforeUnwrap = "#before:"

// wrapDepCallPath prefixes a nested parse error with where the dep read its value; anything else rethrows unchanged.
func wrapDepCallPath(ctx *EmitContext, call *codenode.Node, expression bool) RTCode {
	errVar := ctx.NextLocalVar("de")
	open, codeType := "try{", CodeS
	if expression {
		open, codeType = "try{return ", CodeRB
	}
	var wrap codenode.Builder
	wrap.Add(open, call, ";}catch("+errVar+"){throw utl.atPath("+errVar+",")
	addPath(&wrap, ctx.Accessor())
	wrap.Text(");}")
	return RTCode{Node: wrap.Done(), Type: codeType}
}

// resolveParsePaths also returns the identifiers its path expressions read: a hoisted ctx fn may lack them in scope.
// origins maps an object built empty from positional slots to their array, as its emitter recorded it.
func resolveParsePaths(code string, rootArg string, sources []string, origins map[string]string) (string, []string) {
	if !strings.Contains(code, pathOpen) {
		return code, nil
	}
	bindings := map[string]string{}
	for obj, source := range origins {
		bindings[obj+originSuffix] = source
	}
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

// pathExpr is `undefined` when accessor's root is unknown; a for-in key prints `.key` like scriptc, others `[index]`.
func pathExpr(accessor, rootArg string, bindings map[string]string, keyVars map[string]bool) (string, []string) {
	accessor, via, _ := strings.Cut(accessor, beforeUnwrap)
	pieces, ok := pathPieces(accessor, rootArg, bindings, 0, via)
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

// identifiersIn lists the names a piece of code reads, in first-appearance order.
// A quoted key (`v['q-i0']`) is a string token, not a read.
func identifiersIn(code string) []string {
	var names []string
	seen := map[string]bool{}
	tokens := scanner.NewScanner()
	tokens.SetText(code)
	previous := ast.KindUnknown
	for token := tokens.Scan(); token != ast.KindEndOfFile; token = tokens.Scan() {
		if token == ast.KindIdentifier && previous != ast.KindDotToken && previous != ast.KindQuestionDotToken {
			if name := tokens.TokenValue(); !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
		previous = token
	}
	return names
}

// resolvePathPieces takes a function's body, sources[0], and the hoisted lines after it as one scope.
func resolvePathPieces(sources []string, rootArg string, origins map[string]string) (pieces []string, rewritten []bool) {
	pieces = make([]string, len(sources))
	rewritten = make([]bool, len(sources))
	reads := make([][]string, len(sources))
	for i, source := range sources {
		pieces[i], reads[i] = resolveParsePaths(source, rootArg, sources, origins)
		rewritten[i] = strings.Contains(source, pathOpen)
	}
	passPathReads(pieces, reads, sources, rewritten)
	return pieces, rewritten
}

// passPathReads adds each out-of-scope index a ctx fn's paths read (caller's `i0`) as a param; a fixpoint, as callers
// may be ctx fns too. pieces[0] is the body, never a ctx fn.
func passPathReads(pieces []string, reads [][]string, sources []string, rewritten []bool) {
	for changed := true; changed; {
		changed = false
		for i := 1; i < len(pieces); i++ {
			name, paramsEnd, ok := ctxFnDef(pieces[i])
			if !ok {
				continue
			}
			declared := ctxFnScope(pieces[i], paramsEnd)
			for _, id := range reads[i] {
				if declared[id] {
					continue
				}
				declared[id] = true
				changed = true
				pieces[i] = addParam(pieces[i], paramsEnd, id, sources)
				rewritten[i] = true
				_, paramsEnd, _ = ctxFnDef(pieces[i])
				for caller := range pieces {
					if updated := addCallArg(pieces[caller], name, id); updated != pieces[caller] {
						pieces[caller] = updated
						rewritten[caller] = true
						reads[caller] = append(reads[caller], id)
					}
				}
			}
		}
	}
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

// addParam appends id as an optional param: a number for a loop counter (`let i0 = 0`), a string for a for-in key.
func addParam(def string, paramsEnd int, id string, sources []string) string {
	paramType := "any"
	for _, source := range sources {
		if strings.Contains(source, "let "+id+" = 0") {
			paramType = "number"
			break
		}
		if strings.Contains(source, "for (const "+id+" in ") {
			paramType = "string"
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
// via is the local whose binding is being read: an unwrap's reader reads its accessor before that unwrap.
func pathPieces(accessor, rootArg string, bindings map[string]string, depth int, via string) ([]pathPiece, bool) {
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
				return pathPieces(value+accessor[end+len(member[2]):], rootArg, bindings, depth+1, via)
			}
		}
		if origin := bindings[root+originSuffix]; origin != "" && firstMember(accessor[end:]) == "" {
			return pathPieces(origin+accessor[end:], rootArg, bindings, depth+1, via)
		}
	}
	var pieces []pathPiece
	switch {
	case root == rootArg:
		pieces = []pathPiece{{text: "$"}}
	case bindings[root] != "":
		parent, ok := pathPieces(bindings[root], rootArg, bindings, depth+1, root)
		if !ok {
			return nil, false
		}
		pieces = parent
	default:
		return nil, false
	}
	// A local's own binding already counts its alias's unwraps, so the root itself follows no alias.
	pieces = appendUnwraps(pieces, unwrapsBefore(root, via, bindings))
	rest := accessor[end:]
	for rest != "" {
		before := rest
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
		if prefix := accessor[:len(accessor)-len(rest)]; len(rest) < len(before) {
			pieces = appendUnwraps(pieces, aliasedUnwrapsBefore(prefix, root, via, bindings))
		}
	}
	return pieces, true
}

func appendUnwraps(pieces []pathPiece, count int) []pathPiece {
	for range count {
		pieces = append(pieces, pathPiece{text: "[1]"})
	}
	return pieces
}

// unwrapsBefore counts accessor's in-place unwraps a read sees: all, or only those before via's when via is a reader.
func unwrapsBefore(accessor, via string, bindings map[string]string) int {
	list, ok := bindings[accessor+unwrapSuffix]
	if !ok {
		return 0
	}
	readers := strings.Split(list, ",")
	for i, reader := range readers {
		if reader == via {
			return i
		}
	}
	return len(readers)
}

// aliasedUnwrapsBefore also reads a member through plain aliases of its root (`let el0 = obj0`).
func aliasedUnwrapsBefore(prefix, root, via string, bindings map[string]string) int {
	for range 32 {
		if _, ok := bindings[prefix+unwrapSuffix]; ok {
			return unwrapsBefore(prefix, via, bindings)
		}
		alias := bindings[root]
		if alias == "" || alias == root || !reflection.IsSafeName(alias) {
			return 0
		}
		prefix, root = alias+prefix[len(root):], alias
	}
	return 0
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

// unquoteJS undoes jsquote's escapes on a key literal.
func unquoteJS(text string) (string, bool) {
	if len(text) < 2 || (text[0] != '\'' && text[0] != '"') || skipQuoted(text, 0) != len(text)-1 {
		return "", false
	}
	var out strings.Builder
	for i := 1; i < len(text)-1; i++ {
		if text[i] != '\\' || i+1 >= len(text)-1 {
			out.WriteByte(text[i])
			continue
		}
		i++
		switch text[i] {
		case 'n':
			out.WriteByte('\n')
		case 'r':
			out.WriteByte('\r')
		case 't':
			out.WriteByte('\t')
		case 'u':
			if code, err := strconv.ParseUint(text[i+1:min(i+5, len(text)-1)], 16, 32); err == nil && i+5 <= len(text)-1 {
				out.WriteRune(rune(code))
				i += 4
				continue
			}
			out.WriteByte('u')
		default:
			out.WriteByte(text[i])
		}
	}
	return out.String(), true
}

// collectBindings records `let|const name[: T] = <accessor>`; emitters number every local, so a name binds once.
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

// collectMemberBindings binds `obj.key = <accessor>` on an object built empty (an unpacked positional union member).
func collectMemberBindings(code string, bindings map[string]string) {
	// `const sub0 = p0[0]; p0 = p0[1];` unwraps an envelope in place: later reads of p0 sit under its [1].
	for _, match := range inPlaceUnwrap.FindAllStringSubmatchIndex(code, -1) {
		accessor := code[match[4]:match[5]]
		if strings.HasPrefix(code[match[1]:], accessor+" = "+accessor+"[1];") {
			addUnwrap(stripAccessorNoise(accessor), code[match[2]:match[3]], bindings)
		}
	}
	for _, match := range memberAssignment.FindAllStringSubmatchIndex(code, -1) {
		root := code[match[2]:match[3]]
		if match[0] > 0 && isIdentPart(code[match[0]-1]) {
			continue
		}
		key := root + code[match[4]:match[5]]
		valueEnd := statementEnd(code, match[1])
		if valueEnd < 0 {
			continue
		}
		value := strings.TrimSpace(code[match[1]:valueEnd])
		if bindings[root] != "{}" {
			// `obj.key = sw[1]` with sw bound to that member: a sub-wrap unwrap, so later reads sit under its [1].
			if sw := subWrapValue.FindStringSubmatch(value); sw != nil &&
				(bindings[sw[1]] == key || bindings[sw[1]] == bindings[root]+code[match[4]:match[5]]) {
				addUnwrap(key, sw[1], bindings)
			}
			continue
		}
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

// addUnwrap records reader, the local read before an unwrap of accessor, after those of earlier unwraps.
func addUnwrap(accessor, reader string, bindings map[string]string) {
	if list, ok := bindings[accessor+unwrapSuffix]; ok {
		bindings[accessor+unwrapSuffix] = list + "," + reader
		return
	}
	bindings[accessor+unwrapSuffix] = reader
}

// unwrapSuffix keys an accessor unwrapped in place to its unwraps' readers, in text order.
const unwrapSuffix = "#unwrap"

var (
	subWrapValue  = regexp.MustCompile(`^([A-Za-z_$][\w$]*)\[1\]$`)
	inPlaceUnwrap = regexp.MustCompile(`const ([A-Za-z_$][\w$]*) = ([A-Za-z_$][^;=]*)\[0\]; `)
)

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
