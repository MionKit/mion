package typefunctions

import (
	"fmt"
	"maps"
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
	codenode.FirstPrintHook = traceFirstPrint
	compiledTreeHook = checkCompiledTree
	framePopHook = recordPoppedFrame
	ctxFnBodyHook = recordCtxFnBody
	os.Exit(m.Run())
}

// treeTrace: per node, the node mid-print at its first print; reset after every checked tree.
var treeTrace struct {
	printing  []*codenode.Node
	printedBy map[*codenode.Node]*codenode.Node
}

func traceFirstPrint(node *codenode.Node, print func() string) string {
	if treeTrace.printedBy == nil {
		treeTrace.printedBy = map[*codenode.Node]*codenode.Node{}
	}
	var parent *codenode.Node
	if depth := len(treeTrace.printing); depth > 0 {
		parent = treeTrace.printing[depth-1]
	}
	treeTrace.printedBy[node] = parent
	treeTrace.printing = append(treeTrace.printing, node)
	text := print()
	treeTrace.printing = treeTrace.printing[:len(treeTrace.printing)-1]
	return text
}

// Validate stays out: its phase A text reads drop frame results on purpose (the tuple rest strip, the propertyNames check).
// prepareForJsonMutate and restoreFromJsonMutate stay out: a scriptc class with its own serializer drops the compiled
// structural body, and a trim that changes a child's text joins it as finished text.
// The clone and compact families stay out: a scriptc class with its own serializer returns `X.ser(v)` or `X.des(v)`,
// dropping the structural body.
// The parse families stay out: a scriptc class with its own serializer drops the structural body, and the index loop
// compiles, never writes, overlapping signatures past the first unpatterned one and pattern arms behind a non-empty one.
var lostFrameFamilies = []string{"validationErrors", "validationErrorsStrict", "validationErrorsUnionKeys", "formatTransform",
	"classSerializerReg", "jsonSchema", "removeUnknownKeys", "removeUnknownKeysShared", "removeUnknownKeysRefuse"}

// poppedFrames, by function key: the tree check deletes an entry, so no record outlives the print.
var poppedFrames = map[string]*poppedFrameRecord{}

// poppedFrameRecord keeps the walker, which tells the check whether the walk stopped unsupported.
// ctxFnBodies are hoisted as text: the frames they hold count as reached.
type poppedFrameRecord struct {
	walker      *Walker
	frames      []*codenode.Node
	ctxFnBodies []*codenode.Node
}

func frameRecordFor(walker *Walker) *poppedFrameRecord {
	if !slices.ContainsFunc(lostFrameFamilies, func(key string) bool { return FamilyByKey(key).Emitter == walker.Emitter }) {
		return nil
	}
	record := poppedFrames[walker.FnName]
	if record == nil {
		record = &poppedFrameRecord{walker: walker}
		poppedFrames[walker.FnName] = record
	}
	return record
}

func recordPoppedFrame(walker *Walker, frame *codenode.Node) {
	if record := frameRecordFor(walker); record != nil {
		record.frames = append(record.frames, frame)
	}
}

func recordCtxFnBody(walker *Walker, body *codenode.Node) {
	if record := frameRecordFor(walker); record != nil {
		record.ctxFnBodies = append(record.ctxFnBodies, body)
	}
}

func resetTreeTrace() {
	treeTrace.printing = nil
	treeTrace.printedBy = nil
}

// checkCompiledTree blind spot: printed-by comes from first prints,
// so a child first printed at build time, then glued unlisted, passes.
func checkCompiledTree(fnKey string, root *codenode.Node) {
	defer resetTreeTrace()
	record := poppedFrames[fnKey]
	delete(poppedFrames, fnKey)
	nodes, _ := walkTree(root)
	if lifetimeWatch != nil {
		lifetimeWatch.watch(fnKey, root)
	}
	if root == nil || root.Kept() == "" {
		return // unsupported walk: nothing was printed
	}
	fail := func(node *codenode.Node, problem string) {
		panic(fmt.Sprintf("tree check: %s: %s, at node %q", fnKey, problem, preview(node.Kept())))
	}
	inTree := make(map[*codenode.Node]bool, len(nodes))
	for _, node := range nodes {
		inTree[node] = true
	}
	for child, parent := range treeTrace.printedBy {
		if inTree[parent] && !listsChild(parent, child) {
			fail(parent, fmt.Sprintf("prints a child it does not list (%q)", preview(child.Kept())))
		}
	}
	for _, node := range nodes {
		if node.Kept() == "" {
			fail(node, "a node printed \"\" or was never printed")
		}
		rerun, problem := rerunTraced(node)
		if problem != "" {
			fail(node, problem)
		}
		if rerun != node.Kept() {
			fail(node, fmt.Sprintf("re-run prints %q, not the kept print", preview(rerun)))
		}
	}
	// The printed-by check above cannot see a frame result printed at build time, then pasted as text.
	// An unsupported walk keeps its last frame as root, so its siblings' frames are dropped on purpose.
	if record == nil || record.walker.IsUnsupported {
		return
	}
	reached := maps.Clone(inTree)
	for _, body := range record.ctxFnBodies {
		hoisted, _ := walkTree(body)
		for _, node := range hoisted {
			reached[node] = true
		}
	}
	for _, frame := range record.frames {
		if !reached[frame] {
			fail(frame, "a frame result is lost: the printed tree does not reach it")
		}
	}
}

// rerunTraced re-prints node with each listed child replaying its kept text, so only node's own print re-runs.
func rerunTraced(node *codenode.Node) (string, string) {
	for _, child := range node.Children() {
		if child == nil {
			return "", "lists a nil child"
		}
	}
	treeTrace.printedBy = map[*codenode.Node]*codenode.Node{}
	rerun := codenode.Reprint(node)
	printedBy := treeTrace.printedBy
	for _, child := range node.Children() {
		if printedBy[child] != node {
			return "", fmt.Sprintf("lists a child it does not print (%q)", preview(child.Kept()))
		}
	}
	return rerun, ""
}

func listsChild(parent, child *codenode.Node) bool {
	for _, listed := range parent.Children() {
		if listed == child {
			return true
		}
	}
	return false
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

var lifetimeWatch *treeWatch

type treeWatch struct {
	trees []watchedTree
}

type watchedTree struct {
	fnKey  string
	nodes  []weak.Pointer[codenode.Node]
	depths []int
}

func (watch *treeWatch) watch(fnKey string, root *codenode.Node) {
	nodes, depths := walkTree(root)
	tree := watchedTree{fnKey: fnKey, depths: depths, nodes: make([]weak.Pointer[codenode.Node], len(nodes))}
	for i, node := range nodes {
		tree.nodes[i] = weak.Make(node)
	}
	watch.trees = append(watch.trees, tree)
}

func TestTreeCheck_PassesAGluedTree(t *testing.T) {
	left, right := textNode("a"), textNode("b")
	root := codenode.Glue(func() string { return "(" + left.Src() + " && " + right.Src() + ")" }, left, right)
	root.Src()
	checkCompiledTree("ok", root)
}

func TestTreeCheck_FailsOnAChildPrintedButNotListed(t *testing.T) {
	hidden := codenode.Glue(func() string { return "(" + textNode("x").Src() + ")" })
	root := codenode.Glue(func() string { return "!" + hidden.Src() })
	expectTreeCheckPanic(t, root, "prints a child it does not list")
}

func TestTreeCheck_FailsOnAChildListedButNotPrinted(t *testing.T) {
	listed := textNode("x")
	root := codenode.Glue(func() string { return "true" }, listed)
	expectTreeCheckPanic(t, root, "lists a child it does not print")
}

func TestTreeCheck_FailsOnANodePrintingEmpty(t *testing.T) {
	empty := codenode.Glue(func() string { return "" })
	root := codenode.Glue(func() string { return "x" + empty.Src() }, empty)
	expectTreeCheckPanic(t, root, `printed ""`)
}

func TestTreeCheck_FailsOnAPrintReadingMovedState(t *testing.T) {
	name := "a"
	root := codenode.Glue(func() string { return "v." + name })
	root.Src()
	name = "b"
	expectTreeCheckPanic(t, root, "not the kept print")
}

func TestTreeCheck_PassesAListedFrameResult(t *testing.T) {
	walker := &Walker{FnName: "broken", Emitter: FamilyByKey("validationErrors").Emitter}
	child := textNode("x")
	recordPoppedFrame(walker, child)
	root := codenode.Wrap("(", child, ")")
	root.Src()
	checkCompiledTree(walker.FnName, root)
}

func TestTreeCheck_FailsOnAFrameResultPastedAsText(t *testing.T) {
	walker := &Walker{FnName: "broken", Emitter: FamilyByKey("validationErrors").Emitter}
	child := textNode("pasted child")
	recordPoppedFrame(walker, child)
	pasted := child.Src()
	root := codenode.Glue(func() string { return "(" + pasted + ")" })
	expectTreeCheckPanicFor(t, walker.FnName, root, `broken: a frame result is lost: the printed tree does not reach it, at node "pasted child"`)
}

func expectTreeCheckPanic(t *testing.T, root *codenode.Node, want string) {
	t.Helper()
	expectTreeCheckPanicFor(t, "broken", root, want)
}

func expectTreeCheckPanicFor(t *testing.T, fnKey string, root *codenode.Node, want string) {
	t.Helper()
	defer resetTreeTrace()
	root.Src()
	defer func() {
		recovered := recover()
		if recovered == nil || !strings.Contains(fmt.Sprint(recovered), want) {
			t.Fatalf("tree check panic = %v, want one naming %q", recovered, want)
		}
	}()
	checkCompiledTree(fnKey, root)
}

// optionlessEmitter sets no family option, as a test or derivation walker does.
type optionlessEmitter struct{ ValidateEmitter }

func (optionlessEmitter) FamilyOptions() FamilyOptions { return FamilyOptions{} }

// Every Compile builds and prints a tree, whatever the emitter's options, so the tree check sees it.
func TestCompile_OptionlessWalkerReachesTheTreeHook(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef("str")},
	}}
	walker := NewWalker(obj, "val_obj", optionlessEmitter{})
	walker.RefTable = map[string]*reflection.RunType{"str": str, "obj": obj}
	savedTreeHook := compiledTreeHook
	var checked []string
	compiledTreeHook = func(fnKey string, root *codenode.Node) {
		checked = append(checked, fnKey+": "+root.Kept())
		savedTreeHook(fnKey, root)
	}
	t.Cleanup(func() { compiledTreeHook = savedTreeHook })
	walker.Compile()
	if len(checked) != 1 || !strings.HasPrefix(checked[0], "val_obj: ") || !strings.Contains(checked[0], "v.a") {
		t.Fatalf("tree hook saw %q, want one val_obj tree that checks v.a", checked)
	}
}
