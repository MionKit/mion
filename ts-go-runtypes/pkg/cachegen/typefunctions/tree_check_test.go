package typefunctions

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"weak"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// The hooks are package state, safe while this package's tests run serially (no t.Parallel, no rendering goroutines).
func TestMain(m *testing.M) {
	factoryTreeHook = checkFactoryTree
	framePopHook = recordPoppedFrame
	guardReadHook = recordGuardRead
	headReadHook = recordHeadRead
	identityReadHook = recordIdentityRead
	localHook = recordLocal
	os.Exit(m.Run())
}

// prepareForJsonMutate and restoreFromJsonMutate stay out: a scriptc class with its own serializer drops the compiled
// structural body.
// The clone and compact families stay out: a scriptc class with its own serializer returns `X.ser(v)` or `X.des(v)`,
// dropping the structural body.
// The parse families stay out: a scriptc class with its own serializer drops the structural body, and the index loop
// compiles, never writes, overlapping signatures past the first unpatterned one and pattern arms behind a non-empty one.
var lostFrameFamilies = []string{"validate", "validateStrict", "validateUnionKeys",
	"validationErrors", "validationErrorsStrict", "validationErrorsUnionKeys", "formatTransform",
	"classSerializerReg", "jsonSchema", "removeUnknownKeys", "removeUnknownKeysShared", "removeUnknownKeysRefuse"}

// poppedFrames is by function key: a check deletes its entry, a new walker replaces one whose walk built no factory.
var poppedFrames = map[string]*poppedFrameRecord{}

type poppedFrameRecord struct {
	walker        *Walker
	frames        []*codenode.Node
	guardReads    []guardRead
	headReads     []*codenode.Node
	identityReads []accessorRead
	locals        []*codenode.Accessor
}

// guardRead is one build-time question: is code the block under condition?
type guardRead struct {
	code, condition *codenode.Node
}

// accessorRead is one build-time question: is code the accessor, unchanged?
type accessorRead struct {
	code     *codenode.Node
	accessor *codenode.Accessor
}

func frameRecordFor(walker *Walker) *poppedFrameRecord {
	record := poppedFrames[walker.FnName]
	if record == nil || record.walker != walker {
		record = &poppedFrameRecord{walker: walker}
		poppedFrames[walker.FnName] = record
	}
	return record
}

func recordPoppedFrame(walker *Walker, frame *codenode.Node) {
	record := frameRecordFor(walker)
	record.frames = append(record.frames, frame)
	if lifetimeWatch != nil {
		lifetimeWatch.watchNodes(walker.FnName+"'s frames", []*codenode.Node{frame}, []int{0})
	}
}

func recordGuardRead(walker *Walker, code, condition *codenode.Node) {
	record := frameRecordFor(walker)
	record.guardReads = append(record.guardReads, guardRead{code: code, condition: condition})
}

func recordIdentityRead(walker *Walker, code *codenode.Node, accessor *codenode.Accessor) {
	record := frameRecordFor(walker)
	record.identityReads = append(record.identityReads, accessorRead{code: code, accessor: accessor})
}

func recordHeadRead(walker *Walker, block *codenode.Node) {
	record := frameRecordFor(walker)
	record.headReads = append(record.headReads, block)
}

// checkFactoryTree prints each node on its own, in both modes, so its cost grows with the depth of a tree.
func checkFactoryTree(fnKey string, root *codenode.Node) {
	record := poppedFrames[fnKey]
	delete(poppedFrames, fnKey)
	nodes, depths := walkTree(root)
	if lifetimeWatch != nil {
		lifetimeWatch.watchNodes(fnKey, nodes, depths)
	}
	fail := func(node *codenode.Node, problem string) {
		panic(fmt.Sprintf("tree check: %s: %s, at node %q", fnKey, problem, preview(printsOf(node).ts)))
	}
	prints := make(map[*codenode.Node]printedText, len(nodes))
	for _, node := range nodes {
		prints[node] = printsOf(node)
	}
	checkChildPrints(nodes, prints, fail)
	checkFacts(nodes, prints, fail)
	checkHoistedBodyEdges(nodes, prints, fail)
	checkTypeNames(nodes, fail)
	if record != nil {
		checkFrameEdges(record, fail)
		checkGuardReads(record, fail)
		checkHeadReads(record, fail)
		checkIdentityReads(record, fail)
		checkAccessors(nodes, prints, fail)
		checkPathLocals(root, nodes, prints, fail)
	}
	checkSpelledLocals(record, nodes, fail)
	checkLostFrames(record, prints, fail)
	typed := isTypedFactory(root) || record != nil && record.walker.Typed
	if program := checkPrints(root, typed, fail); program != nil && isTypedFactory(root) {
		checkBindings(program, func(problem string) { fail(root, problem) })
	}
}

// checkLostFrames finds a frame result pasted as text, which no print shows.
func checkLostFrames(record *poppedFrameRecord, prints map[*codenode.Node]printedText, fail func(*codenode.Node, string)) {
	isChecked := record != nil && slices.ContainsFunc(lostFrameFamilies, func(key string) bool {
		return FamilyByKey(key).Emitter == record.walker.Emitter
	})
	if !isChecked {
		return
	}
	// A return block counts through its head, which a parent lists without the closing `return true`;
	// a dropped constant `true` loses nothing, as `x && true` is `x`.
	for _, frame := range record.frames {
		_, isPrinted := prints[frame]
		_, isHeadPrinted := prints[frame.Head()]
		if !isPrinted && !isHeadPrinted && frame.Value() != codenode.ValueTrue {
			fail(frame, "a frame result is lost: the printed tree does not reach it")
		}
	}
}

// checkChildPrints: a node prints its own text and, in order, the whole print of each child it lists, and nothing else.
func checkChildPrints(nodes []*codenode.Node, prints map[*codenode.Node]printedText, fail func(*codenode.Node, string)) {
	for _, node := range nodes {
		listed := node.Children()
		if slices.Contains(listed, nil) {
			fail(node, "lists a nil child")
		}
		if prints[node].ts == "" {
			fail(node, "a node prints \"\"")
		}
		for _, mode := range []codenode.Mode{codenode.JS, codenode.TS} {
			own := codenode.OwnPieces(node, mode)
			if own == nil {
				continue
			}
			children := make([]string, len(listed))
			for i, child := range listed {
				children[i] = prints[child].in(mode)
			}
			if problem := childPrintProblem(prints[node].in(mode), own, children); problem != "" {
				fail(node, problem)
			}
		}
	}
}

// childPrintProblem compares a print with its node's own text, cut where each child prints, and its children's prints.
func childPrintProblem(printed string, own, children []string) string {
	if len(own) != len(children)+1 {
		return fmt.Sprintf("prints %d children, but lists %d", len(own)-1, len(children))
	}
	rest, starts := strings.CutPrefix(printed, own[0])
	if !starts {
		return fmt.Sprintf("the print does not start with the node's own %q", preview(own[0]))
	}
	for i, child := range children {
		var follows bool
		if rest, follows = strings.CutPrefix(rest, child+own[i+1]); !follows {
			return fmt.Sprintf("the child %q is missing from its place in the print", preview(child))
		}
	}
	if rest != "" {
		return fmt.Sprintf("prints %q beside its own text and its children", preview(rest))
	}
	return ""
}

func TestChildPrintProblem_FindsWhatAPrintLacksOrAdds(t *testing.T) {
	own, children := []string{"f(", ",", ")"}, []string{"a", "b"}
	for _, row := range []struct {
		printed       string
		own, children []string
		want          string
	}{
		{"f(a,b)", own, children, ""},
		{"f(a,)", own, children, `the child "b" is missing`},
		{"f(b,a)", own, children, `the child "a" is missing`},
		{"f(a,b)", own, children[:1], "prints 2 children, but lists 1"},
		{"f(a,b)", own[:2], children, "prints 1 children, but lists 2"},
		{"g(a,b)", own, children, `does not start with the node's own "f("`},
		{"f(a,b)c", own, children, `prints "c" beside`},
	} {
		if got := childPrintProblem(row.printed, row.own, row.children); !strings.Contains(got, row.want) || (got == "") != (row.want == "") {
			t.Errorf("%s: problem %q, want one naming %q", row.printed, got, row.want)
		}
	}
}

// checkFacts is the oracle for the end and value facts, so it may read the prints: a fact holds in both of them.
// Guard, head and identity facts are checked per read, through their read hooks.
func checkFacts(nodes []*codenode.Node, prints map[*codenode.Node]printedText, fail func(*codenode.Node, string)) {
	for _, node := range nodes {
		printed := prints[node]
		if printed.js == "" {
			continue // a TS-only node, whose facts no one asks for
		}
		want := codenode.Text(printed.js).End()
		if want != codenode.Text(printed.ts).End() {
			want = codenode.EndOther
		}
		if node.End() != want {
			fail(node, fmt.Sprintf("end fact %d, but the prints end in %q and %q", node.End(), tail(printed.js), tail(printed.ts)))
		}
		value := node.Value()
		for text, constant := range map[string]codenode.Value{
			"true": codenode.ValueTrue, "false": codenode.ValueFalse, "return true": codenode.ValueReturnsTrue,
			"return v": codenode.ValueReturnsInput,
		} {
			if (printed == printedText{js: text, ts: text}) != (value == constant) {
				fail(node, fmt.Sprintf("value fact %d disagrees with the print", value))
			}
		}
	}
}

// printsGuardedBlock reports printed is the one block `if (guard) {…}`.
func printsGuardedBlock(printed, guard string) bool {
	open := "if (" + guard + ") {"
	return strings.HasPrefix(printed, open) && closesAtEnd(printed, len(open)-1)
}

// closesAtEnd reports that the brace opening at code[open] closes on code's last byte, skipping quoted strings.
func closesAtEnd(code string, open int) bool {
	depth := 0
	var quote byte
	for i := open; i < len(code); i++ {
		char := code[i]
		switch {
		case quote != 0:
			if char == '\\' {
				i++
			} else if char == quote {
				quote = 0
			}
		case char == '\'' || char == '"' || char == '`':
			quote = char
		case char == '{':
			depth++
		case char == '}':
			depth--
			if depth == 0 {
				return i == len(code)-1
			}
		}
	}
	return false
}

func TestPrintsGuardedBlock(t *testing.T) {
	for code, want := range map[string]bool{
		"if (g) {a}":            true,
		"if (g) {a} if (h) {b}": false,
		"if (g) {a = '}';}":     true,
		"if (g) {a} b;":         false,
		"if (h) {a}":            false,
	} {
		if got := printsGuardedBlock(code, "g"); got != want {
			t.Errorf("printsGuardedBlock(%q) = %v, want %v", code, got, want)
		}
	}
}

// checkFrameEdges: no printed frame result starts or ends with whitespace, so parents list children untrimmed.
func checkFrameEdges(record *poppedFrameRecord, fail func(*codenode.Node, string)) {
	for _, frame := range record.frames {
		if hasEdgeSpace(printsOf(frame)) {
			fail(frame, "a frame result starts or ends with whitespace")
		}
	}
}

func hasEdgeSpace(printed printedText) bool {
	return printed.js != strings.TrimSpace(printed.js) || printed.ts != strings.TrimSpace(printed.ts)
}

// checkHoistedBodyEdges: a hoisted function lists its body as built, so a builder leaves no whitespace for it to trim.
func checkHoistedBodyEdges(nodes []*codenode.Node, prints map[*codenode.Node]printedText, fail func(*codenode.Node, string)) {
	for _, node := range nodes {
		if !strings.HasPrefix(prints[node].js, "function(") {
			continue
		}
		for _, body := range node.Children() {
			if hasEdgeSpace(prints[body]) {
				fail(body, "a hoisted body starts or ends with whitespace")
			}
		}
	}
}

// checkGuardReads catches a block built without its guard fact: no scan could tell it from other nodes opening with `if`.
func checkGuardReads(record *poppedFrameRecord, fail func(*codenode.Node, string)) {
	for _, read := range record.guardReads {
		printed, condition := printsOf(read.code), printsOf(read.condition)
		guard := read.code.Guard()
		fromFacts := guard != nil && codenode.SameBuild(guard, read.condition)
		fromPrint := printsGuardedBlock(printed.js, condition.js) && printsGuardedBlock(printed.ts, condition.ts)
		if fromFacts != fromPrint {
			fail(read.code, fmt.Sprintf("guard read of %q answers %v, but the print says %v", condition.js, fromFacts, fromPrint))
		}
	}
}

// checkIdentityReads: facts answer each identity read as the print does, so an unchanged accessor is known as one.
func checkIdentityReads(record *poppedFrameRecord, fail func(*codenode.Node, string)) {
	for _, read := range record.identityReads {
		fromFacts := read.code.Spells(read.accessor)
		if fromPrint := printsOf(read.code) == printsOf(read.accessor.Node()); fromFacts != fromPrint {
			fail(read.code, fmt.Sprintf("identity read of %q answers %v, but the print says %v", read.accessor.Text(), fromFacts, fromPrint))
		}
	}
}

// checkHeadReads: a return block's head is its print up to the closing `return true`, the print alone if none.
func checkHeadReads(record *poppedFrameRecord, fail func(*codenode.Node, string)) {
	for _, block := range record.headReads {
		for _, mode := range []codenode.Mode{codenode.JS, codenode.TS} {
			printed := printsOf(block).in(mode)
			fromFacts := printed
			if head := block.Head(); head != nil {
				fromFacts = printsOf(head).in(mode)
			}
			fromPrint := printed
			if trimmed := strings.TrimRight(printed, " \n\t;"); strings.HasSuffix(trimmed, "return true") {
				fromPrint = strings.TrimSuffix(trimmed, "return true")
			}
			if fromFacts != fromPrint {
				fail(block, fmt.Sprintf("head read answers …%q, but the print says …%q", tail(fromFacts), tail(fromPrint)))
			}
		}
	}
}

func walkTree(root *codenode.Node) ([]*codenode.Node, []int) {
	var nodes []*codenode.Node
	var depths []int
	seen := map[*codenode.Node]bool{}
	var visit func(node *codenode.Node, depth int)
	visit = func(node *codenode.Node, depth int) {
		if node == nil || seen[node] {
			return
		}
		seen[node] = true
		nodes = append(nodes, node)
		depths = append(depths, depth)
		for _, child := range node.Children() {
			visit(child, depth+1)
		}
	}
	visit(root, 0)
	return nodes, depths
}

func preview(text string) string {
	if len(text) > 80 {
		return text[:80]
	}
	return text
}

func tail(text string) string {
	if len(text) > 24 {
		return text[len(text)-24:]
	}
	return text
}

var lifetimeWatch *treeWatch

type treeWatch struct {
	trees []watchedTree
}

type watchedTree struct {
	fnKey  string
	nodes  []weak.Pointer[codenode.Node]
	depths []int
}

func (watch *treeWatch) watchNodes(fnKey string, nodes []*codenode.Node, depths []int) {
	if last := len(watch.trees) - 1; last < 0 || watch.trees[last].fnKey != fnKey {
		watch.trees = append(watch.trees, watchedTree{fnKey: fnKey})
	}
	tree := &watch.trees[len(watch.trees)-1]
	for i, node := range nodes {
		tree.nodes = append(tree.nodes, weak.Make(node))
		tree.depths = append(tree.depths, depths[i])
	}
}

func TestTreeCheck_PassesAGluedTree(t *testing.T) {
	left, right := textNode("a"), textNode("b")
	checkFactoryTree("ok", codenode.Code("(", left, " && ", right, ")"))
}

func TestTreeCheck_FailsOnANodePrintingEmpty(t *testing.T) {
	expectTreeCheckPanic(t, codenode.Code("x", &codenode.Node{}), `a node prints ""`)
}

func TestTreeCheck_PassesAListedFrameResult(t *testing.T) {
	walker := &Walker{FnName: "broken", Emitter: FamilyByKey("validationErrors").Emitter}
	child := textNode("x")
	recordPoppedFrame(walker, child)
	checkFactoryTree(walker.FnName, codenode.Wrap("(", child, ")"))
}

func TestTreeCheck_FailsOnAFrameResultPastedAsText(t *testing.T) {
	walker := &Walker{FnName: "broken", Emitter: FamilyByKey("validationErrors").Emitter}
	child := textNode("pasted child")
	recordPoppedFrame(walker, child)
	expectTreeCheckPanicFor(t, walker.FnName, textNode("("+child.Src()+")"), `broken: a frame result is lost: the printed tree does not reach it, at node "pasted child"`)
}

func TestTreeCheck_FailsOnAConstantBuiltAsPlainText(t *testing.T) {
	expectTreeCheckPanic(t, codenode.Wrap("(", textNode("true"), ")"), `value fact 0 disagrees with the print, at node "true"`)
}

func TestTreeCheck_FailsOnAnEndFactThePrintDenies(t *testing.T) {
	// No construct built by the emitters has a wrong one: here the cast and its type both end in a brace.
	expectTreeCheckPanic(t, codenode.Cast(textNode("{}"), codenode.ObjectType(), 0), `end fact 0, but the prints end in "{}" and "{} as {}"`)
}

func TestTreeCheck_FailsOnAFrameResultWithEdgeWhitespace(t *testing.T) {
	walker := &Walker{FnName: "broken", Emitter: FamilyByKey("validate").Emitter}
	child := textNode(" x")
	recordPoppedFrame(walker, child)
	expectTreeCheckPanicFor(t, walker.FnName, codenode.Wrap("(", child, ")"), `a frame result starts or ends with whitespace, at node " x"`)
}

func TestTreeCheck_FailsOnAHoistedBodyWithEdgeWhitespace(t *testing.T) {
	walker := newTestWalker()
	call := walker.createFnInContext(textBlock("return v; "), paramList("v"), argumentList("v"))
	expectTreeCheckPanic(t, codenode.Wrap("", call.Children()[0].Declaration().Node(), ";"),
		`a hoisted body starts or ends with whitespace, at node "return v; "`)
}

func TestTreeCheck_FailsOnAGuardedBlockBuiltAsPlainText(t *testing.T) {
	walker := &Walker{FnName: "broken", Emitter: FamilyByKey("restoreFromJsonMutate").Emitter}
	block := textNode("if (Array.isArray(v)) {a;}")
	recordGuardRead(walker, block, isArray(codenode.Argument("v")))
	expectTreeCheckPanicFor(t, walker.FnName, codenode.Wrap("", block, ";"),
		`guard read of "Array.isArray(v)" answers false, but the print says true, at node "if (Array.isArray(v)) {a;}"`)
}

func TestTreeCheck_FailsOnAReturnBlockBuiltAsPlainText(t *testing.T) {
	walker := &Walker{FnName: "broken", Emitter: FamilyByKey("validate").Emitter}
	block := textNode("x;return true")
	recordHeadRead(walker, block)
	expectTreeCheckPanicFor(t, walker.FnName, codenode.Wrap("(", block, ")"),
		`head read answers …"x;return true", but the print says …"x;", at node "x;return true"`)
}

func TestTreeCheck_FailsOnAnIdentityBuiltAsPlainText(t *testing.T) {
	walker := &Walker{FnName: "broken", Emitter: FamilyByKey("validate").Emitter}
	read := textNode("v.a")
	recordIdentityRead(walker, read, codenode.Argument("v").Member("a", true))
	expectTreeCheckPanicFor(t, walker.FnName, codenode.Wrap("(", read, ")"),
		`identity read of "v.a" answers false, but the print says true, at node "v.a"`)
}

func expectTreeCheckPanic(t *testing.T, root *codenode.Node, want string) {
	t.Helper()
	expectTreeCheckPanicFor(t, "broken", root, want)
}

func expectTreeCheckPanicFor(t *testing.T, fnKey string, root *codenode.Node, want string) {
	t.Helper()
	defer func() {
		recovered := recover()
		if recovered == nil || !strings.Contains(fmt.Sprint(recovered), want) {
			t.Fatalf("tree check panic = %v, want one naming %q", recovered, want)
		}
	}()
	checkFactoryTree(fnKey, root)
}

// Every factory print goes through the tree check, even with no family option set (a zero ValidateEmitter).
func TestCompile_OptionlessWalkerReachesTheTreeHook(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef("str")},
	}}
	walker := NewWalker(obj, "val_obj", ValidateEmitter{})
	walker.RefTable = map[string]*reflection.RunType{"str": str, "obj": obj}
	savedTreeHook := factoryTreeHook
	var checked []string
	factoryTreeHook = func(fnKey string, root *codenode.Node) {
		checked = append(checked, fnKey+": "+root.Src())
		savedTreeHook(fnKey, root)
	}
	t.Cleanup(func() { factoryTreeHook = savedTreeHook })
	compileText(walker)
	if len(checked) != 1 || !strings.HasPrefix(checked[0], "val_obj: ") || !strings.Contains(checked[0], "v.a") {
		t.Fatalf("tree hook saw %q, want one val_obj tree that checks v.a", checked)
	}
}
