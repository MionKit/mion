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
	headReadHook = recordHeadRead
	frameDropHook = recordDroppedFrame
	identityReadHook = recordIdentityRead
	localHook = recordLocal
	leftOutLineHook = refuseLeftOutLine
	os.Exit(m.Run())
}

// poppedFrames is by function key: a check deletes its entry, a new walker replaces one whose walk built no factory.
var poppedFrames = map[string]*poppedFrameRecord{}

type poppedFrameRecord struct {
	walker        *Walker
	frames        []*codenode.Node
	headReads     []*codenode.Node
	droppedFrames []*codenode.Node
	identityReads []accessorRead
	locals        []*codenode.Accessor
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

// refuseLeftOutLine: a hoisted line the factory leaves out was built for nothing, and so was all it depends on.
func refuseLeftOutLine(walker *Walker, line *codenode.Declaration) {
	panic(fmt.Sprintf("tree check: %s: the hoisted line %s is in no code", walker.FnName, preview(printsOf(line.Node()).js)))
}

// allowLeftOutLines is for a test that hoists a line no code reads, on purpose.
func allowLeftOutLines(t *testing.T) {
	t.Helper()
	leftOutLineHook = nil
	t.Cleanup(func() { leftOutLineHook = refuseLeftOutLine })
}

func recordIdentityRead(walker *Walker, code *codenode.Node, accessor *codenode.Accessor) {
	record := frameRecordFor(walker)
	record.identityReads = append(record.identityReads, accessorRead{code: code, accessor: accessor})
}

func recordHeadRead(walker *Walker, block *codenode.Node) {
	record := frameRecordFor(walker)
	record.headReads = append(record.headReads, block)
}

func recordDroppedFrame(walker *Walker, frame *codenode.Node) {
	record := frameRecordFor(walker)
	record.droppedFrames = append(record.droppedFrames, frame)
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
		checkHeadReads(record, fail)
		checkIdentityReads(record, fail)
		checkAccessors(nodes, prints, fail)
		checkPathLocals(root, nodes, prints, fail)
	}
	checkSpelledLocals(record, nodes, fail)
	checkLostFrames(record, prints, fail)
	checkBodyPrint(root, prints, fail)
	typed := isTypedFactory(root) || record != nil && record.walker.Typed
	if program := checkPrints(root, typed, fail); program != nil && isTypedFactory(root) {
		checkBindings(program, func(problem string) { fail(root, problem) })
	}
}

// checkBodyPrint: emitMode both reads the entry's code off the factory's print.
func checkBodyPrint(root *codenode.Node, prints map[*codenode.Node]printedText, fail func(*codenode.Node, string)) {
	function := root.FunctionCode()
	if function == nil {
		return
	}
	if _, body := codenode.PrintWithBody(root); body != prints[function.Body].js {
		fail(root, "the body prints otherwise inside its factory: "+firstDifference(body, prints[function.Body].js))
	}
}

// checkLostFrames finds a frame result pasted as text, which no print shows.
func checkLostFrames(record *poppedFrameRecord, prints map[*codenode.Node]printedText, fail func(*codenode.Node, string)) {
	if record == nil {
		return
	}
	// A group counts through its inner node: a place that needs no parentheses prints that alone.
	// A return block counts through its head, which a parent lists without the closing `return true`;
	// a dropped constant `true` loses nothing, as `x && true` is `x`.
	for _, frame := range record.frames {
		_, isPrinted := prints[frame.Ungrouped()]
		_, isHeadPrinted := prints[frame.Head()]
		if !isPrinted && !isHeadPrinted && frame.Value() != codenode.ValueTrue && !slices.Contains(record.droppedFrames, frame) {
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

// childPrintProblem: own is from OwnPieces, one piece longer than children.
func childPrintProblem(printed string, own, children []string) string {
	if len(own) != len(children)+1 {
		return fmt.Sprintf("prints %d children, but lists %d", len(own)-1, len(children))
	}
	want := own[0]
	for i, child := range children {
		if strings.HasPrefix(own[i+1], "}") {
			child = strings.TrimSuffix(child, ";")
		}
		if strings.HasPrefix(own[i+1], "=") && strings.HasSuffix(child, "!") {
			child += " "
		}
		want += child + own[i+1]
	}
	if printed != want {
		return "the print is not its own text and its children's: " + firstDifference(printed, want)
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
		{"f(a,)", own, children, `")", want "b)"`},
		{"f(b,a)", own, children, `"b,a)", want "a,b)"`},
		{"f(a,b)", own, children[:1], "prints 2 children, but lists 1"},
		{"f(a,b)c", own, children, `"c", want ""`},
		{"{a}", []string{"{", "}"}, []string{"a;"}, ""},
		{"a! =1", []string{"", "=1"}, []string{"a!"}, ""},
		{"{a;}", []string{"{", "}"}, []string{"a;"}, `";}", want "}"`},
	} {
		if got := childPrintProblem(row.printed, row.own, row.children); !strings.Contains(got, row.want) || (got == "") != (row.want == "") {
			t.Errorf("%s: problem %q, want one naming %q", row.printed, got, row.want)
		}
	}
}

// checkFacts is the oracle for the end and value facts, so it may read the prints: a fact holds in both of them.
// Head and identity facts are checked per read, through their read hooks.
func checkFacts(nodes []*codenode.Node, prints map[*codenode.Node]printedText, fail func(*codenode.Node, string)) {
	for _, node := range nodes {
		printed := prints[node]
		if printed.js == "" {
			continue // a TS-only node, whose facts no one asks for
		}
		want := codenode.Text(printed.js).Ended() && codenode.Text(printed.ts).Ended()
		if node.Ended() != want {
			fail(node, fmt.Sprintf("ended fact %v, but the prints end in %q and %q", node.Ended(), tail(printed.js), tail(printed.ts)))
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
		if function := node.FunctionCode(); function == nil || function.Name != nil {
			continue
		}
		for _, body := range node.Children() {
			if hasEdgeSpace(prints[body]) {
				fail(body, "a hoisted body starts or ends with whitespace")
			}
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
	checkFactoryTree("ok", codenode.Code("(", left, "&&", right, ")"))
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
	expectTreeCheckPanic(t, codenode.Cast(textNode("{}"), codenode.ObjectType(), 0), `ended fact false, but the prints end in "{}" and "{} as {}"`)
}

func TestTreeCheck_FailsOnAFrameResultWithEdgeWhitespace(t *testing.T) {
	walker := &Walker{FnName: "broken", Emitter: FamilyByKey("validate").Emitter}
	child := textNode(" x")
	recordPoppedFrame(walker, child)
	expectTreeCheckPanicFor(t, walker.FnName, codenode.Wrap("(", child, ")"), `a frame result starts or ends with whitespace, at node " x"`)
}

func TestTreeCheck_FailsOnAHoistedBodyWithEdgeWhitespace(t *testing.T) {
	walker := newTestWalker()
	call := walker.createFnInContext("", textBlock("return v; "), paramList("v"), argumentList("v"))
	expectTreeCheckPanic(t, codenode.Wrap("", call.Children()[0].Declaration().Node(), ";"),
		`a hoisted body starts or ends with whitespace, at node "return v; "`)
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
