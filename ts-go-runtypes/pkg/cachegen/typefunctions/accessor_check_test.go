package typefunctions

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/scanner"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func recordLocal(walker *Walker, local *codenode.Accessor) {
	record := frameRecordFor(walker)
	record.locals = append(record.locals, local)
}

// respell builds an accessor's print again from its facts and its base's print.
func respell(accessor *codenode.Accessor, mode codenode.Mode) string {
	base := ""
	if accessor.Base() != nil {
		base = printsOf(accessor.Base().Node()).in(mode)
	}
	printed := printsOf(accessor.Node()).in(mode)
	switch accessor.Step() {
	case codenode.StepMember, codenode.StepPosition, codenode.StepIndex, codenode.StepFromEnd, codenode.StepNonNull:
		if mode == codenode.TS && isBareCast(accessor.Base()) {
			base = "(" + base + ")"
		}
	case codenode.StepArgument, codenode.StepCounter, codenode.StepKey, codenode.StepElement,
		codenode.StepUnwrap, codenode.StepReplaced, codenode.StepCast:
	}
	switch accessor.Step() {
	case codenode.StepArgument, codenode.StepCounter, codenode.StepKey, codenode.StepElement:
		return accessor.Text()
	case codenode.StepMember:
		if accessor.InBrackets() {
			return base + "[" + quoteJS(accessor.Name()) + "]"
		}
		if !reflection.IsSafeName(accessor.Name()) {
			return "a bare name that is no identifier: " + accessor.Name()
		}
		return base + "." + accessor.Name()
	case codenode.StepPosition:
		return base + "[" + strconv.Itoa(accessor.Position()) + "]"
	case codenode.StepIndex:
		return base + "[" + printsOf(accessor.Item().Node()).in(mode) + "]"
	case codenode.StepFromEnd:
		return base + "[" + base + ".length-" + strconv.Itoa(accessor.Position()) + "]"
	case codenode.StepUnwrap, codenode.StepReplaced:
		return base
	case codenode.StepNonNull:
		if mode == codenode.TS {
			return base + "!"
		}
		return base
	case codenode.StepCast:
		// The cast's type is no fact of the accessor: in TypeScript only its base is checked.
		if mode == codenode.JS {
			return base
		}
		if !strings.Contains(printed, base+" as ") && !strings.Contains(printed, "("+base+") as ") {
			return "a cast of " + base
		}
		return printed
	}
	panic("unreachable")
}

// isBareCast reports the accessor prints a cast in no parentheses, which a read off it needs.
func isBareCast(accessor *codenode.Accessor) bool {
	for accessor.Step() == codenode.StepUnwrap || accessor.Step() == codenode.StepReplaced {
		accessor = accessor.Base()
	}
	return accessor.Step() == codenode.StepCast && !strings.HasSuffix(printsOf(accessor.Node()).ts, ")")
}

// checkAccessors: every accessor leaf prints what its facts say.
func checkAccessors(nodes []*codenode.Node, prints map[*codenode.Node]printedText, fail func(*codenode.Node, string)) {
	for _, node := range nodes {
		accessor := node.Accessor()
		if accessor == nil {
			continue
		}
		for _, mode := range []codenode.Mode{codenode.JS, codenode.TS} {
			if printed, want := prints[node].in(mode), respell(accessor, mode); printed != want {
				fail(node, fmt.Sprintf("an accessor prints %q, but its steps say %q", printed, want))
			}
		}
	}
}

// checkPathLocals: a function has every local its error paths read and its calls pass on, or the throw itself fails.
func checkPathLocals(root *codenode.Node, nodes []*codenode.Node, prints map[*codenode.Node]printedText, fail func(*codenode.Node, string)) {
	hoisted := map[*codenode.Node]bool{}
	for _, node := range nodes {
		declaration, value := node.Declaration(), node.Children()
		if declaration != nil && len(value) == 1 && value[0].FunctionCode() != nil {
			hoisted[declaration.Reference()] = true
		}
	}
	for _, node := range nodes {
		// Checked one by one: each hoisted line and the inner function.
		if node == root || node.Declaration() == nil && !slices.Contains(root.Children(), node) {
			continue
		}
		has, needs := map[string]bool{}, map[string]*codenode.Node{}
		var visit func(node *codenode.Node, isPassed bool)
		visit = func(node *codenode.Node, isPassed bool) {
			if at := node.PathOf(); at != nil {
				for _, local := range at.AppendPathLocals(nil) {
					needs[local.Text()] = node
				}
			}
			if accessor := node.Accessor(); accessor != nil {
				for _, local := range accessor.AppendLocals(nil) {
					if isPassed {
						needs[local.Text()] = node
					} else {
						has[local.Text()] = true
					}
				}
			}
			children := node.Children()
			// An argument that is a local spells it whether the function has it or not.
			isCall := len(children) > 0 && hoisted[children[0]]
			for _, child := range children {
				visit(child, isCall)
			}
		}
		visit(node, false)
		for name, reader := range needs {
			if !has[name] {
				fail(reader, fmt.Sprintf("a path or a call reads %s, which its function does not have", name))
			}
		}
	}
}

// textArguments are the errors families' path and list: their code spells both as text, so nothing asks who reads them.
var textArguments = []string{"pth", "er"}

// checkSpelledLocals: no text spells a local, an argument or a function's own name, so the leaves hold every read.
func checkSpelledLocals(record *poppedFrameRecord, nodes []*codenode.Node, fail func(*codenode.Node, string)) {
	locals := map[string]bool{newUtl().Text(): true}
	if record != nil {
		for _, local := range record.locals {
			locals[local.Text()] = true
		}
	}
	for _, node := range nodes {
		if function := node.FunctionCode(); function != nil && function.Name != nil {
			locals[function.Name.Src()] = true
		}
		if accessor := node.Accessor(); accessor != nil && accessor.Step() == codenode.StepArgument && !slices.Contains(textArguments, accessor.Text()) {
			locals[accessor.Text()] = true
		}
	}
	for _, node := range nodes {
		for _, name := range namesSpelledIn(codenode.OwnText(node, codenode.JS)) {
			if locals[name] {
				fail(node, fmt.Sprintf("a text spells the local %s", name))
			}
		}
	}
}

// namesSpelledIn skips object keys: in `{p1:v.p1}` the property `p1` is no read of a local `p1`.
func namesSpelledIn(text string) []string {
	var names []string
	tokens := scanner.NewScanner()
	tokens.SetText(text)
	// After a template's `${x`, the `}` must be read again or the rest of the text is taken for a string.
	var openBraces []ast.Kind
	scan := func() ast.Kind {
		token := tokens.Scan()
		switch token {
		case ast.KindOpenBraceToken, ast.KindTemplateHead:
			openBraces = append(openBraces, token)
		case ast.KindCloseBraceToken:
			if last := len(openBraces) - 1; last >= 0 {
				if openBraces[last] == ast.KindTemplateHead {
					token = tokens.ReScanTemplateToken(false)
				}
				if token != ast.KindTemplateMiddle {
					openBraces = openBraces[:last]
				}
			}
		}
		return token
	}
	previous, token := ast.KindUnknown, scan()
	for token != ast.KindEndOfFile {
		name := tokens.TokenValue()
		next := scan()
		isKey := next == ast.KindColonToken && (previous == ast.KindUnknown || previous == ast.KindOpenBraceToken || previous == ast.KindCommaToken)
		if token == ast.KindIdentifier && !isKey && previous != ast.KindDotToken && previous != ast.KindQuestionDotToken {
			names = append(names, name)
		}
		previous, token = token, next
	}
	return names
}

func TestNamesSpelledIn_SkipsObjectKeysAndMembers(t *testing.T) {
	for text, want := range map[string]string{
		"p1:_":              "_",
		"{a:_,p1:p2}":       "_ p2",
		"_.p1 + _?.p2":      "_ _",
		"f(p1, 'p2')":       "f p1",
		"_ ? p1 : p2":       "_ p1 p2",
		"const p1: any = _": "p1 _",
		"_[p1 as `a${p2}b${p3}`] + {p1: `${p4}`}.p2 + p5": "_ p1 p2 p3 p4 p5",
	} {
		if got := strings.Join(namesSpelledIn(text), " "); got != want {
			t.Errorf("%s: spells %q, want %q", text, got, want)
		}
	}
}

func TestTreeCheck_FailsOnALocalSpelledAsText(t *testing.T) {
	build := func(spelling any) (*Walker, *codenode.Node) {
		walker := &Walker{FnName: "broken", Emitter: FamilyByKey("validate").Emitter, localVarCounters: map[string]int{}}
		counter := walker.getEmitContext(codenode.Argument("v")).counter("i")
		if spelling == nil {
			spelling = counter
		}
		return walker, codenode.Code("for(let ", spelling, "=0;;){x['i0']=v.i0}")
	}
	walker, listed := build(nil)
	checkFactoryTree(walker.FnName, listed)
	walker, text := build("i0")
	expectTreeCheckPanicFor(t, walker.FnName, text, "a text spells the local i0")
}

func TestTreeCheck_FailsOnAParameterSpelledAsText(t *testing.T) {
	v := codenode.Argument("v")
	inner := func(body *codenode.Node) *codenode.Node {
		function := codenode.Function(codenode.FunctionCode{Name: codenode.FunctionName("broken"), Params: []codenode.Param{{Local: v}}, Body: body})
		return newFactory("broken", newUtl(), nil, function, ClosureTypes{}).declaration()
	}
	expectTreeCheckPanic(t, inner(codenode.Code("return[", v, ",v.a]")), "a text spells the local v")
	expectTreeCheckPanic(t, inner(codenode.Code("return utl.kindOf(", v, ")")), "a text spells the local utl")
	expectTreeCheckPanic(t, inner(codenode.Code("return broken(", v, ")")), "a text spells the local broken")
}

func TestTreeCheck_FailsOnALoopVariableAFunctionLacks(t *testing.T) {
	v, index := codenode.Argument("v"), codenode.Counter("i0", 0)
	throw := throwInvalidAt((&Walker{}).getEmitContext(v), "string", codenode.Element("el0", v.Index(index)))
	hoist := func(name string, param *codenode.Accessor, body *codenode.Node) *codenode.Declaration {
		return codenode.Const(name, codenode.Function(codenode.FunctionCode{Params: []codenode.Param{{Local: param}}, Body: body}))
	}
	lacks, has := hoist("ctxFn0", codenode.Element("el0", nil), throw), hoist("ctxFn0", index, throw)
	passes := hoist("ctxFn1", v, codenode.Code(has.Reference(), "(", index, ")"))
	broken := func(param *codenode.Accessor, body *codenode.Node) *codenode.Node {
		return codenode.Function(codenode.FunctionCode{Name: codenode.FunctionName("broken"), Params: []codenode.Param{{Local: param}}, Body: body})
	}
	loop := func(line *codenode.Declaration) *codenode.Node {
		return broken(v, codenode.Code("for(let ", index, "=0;;){", codenode.Code(line.Reference(), "(", v, ")"), "}"))
	}
	walker := &Walker{FnName: "broken", Emitter: FamilyByKey("parseClone").Emitter}
	for _, row := range []struct {
		name  string
		lines []*codenode.Node
		inner *codenode.Node
	}{
		{"a hoisted function's path", []*codenode.Node{lacks.Node()}, loop(lacks)},
		{"the inner function's path", []*codenode.Node{lacks.Node()}, broken(codenode.Element("el0", nil), throw)},
		{"what a hoisted function passes on", []*codenode.Node{has.Node(), passes.Node()}, loop(passes)},
	} {
		t.Run(row.name, func(t *testing.T) {
			recordLocal(walker, index)
			factory := newFactory("broken", newUtl(), row.lines, row.inner, ClosureTypes{}).declaration()
			expectTreeCheckPanicFor(t, walker.FnName, factory, "reads i0, which its function does not have")
		})
	}
}
