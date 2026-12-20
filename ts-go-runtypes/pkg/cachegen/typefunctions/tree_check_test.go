package typefunctions

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"weak"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
)

// The hooks are package state, safe while this package's tests run serially (no t.Parallel, no rendering goroutines).
func TestMain(m *testing.M) {
	codenode.FirstPrintHook = traceFirstPrint
	compiledTreeHook = checkCompiledTree
	framePopHook = recordPoppedFrame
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

// lostFrameFamilies: the families whose every frame result must reach the printed tree.
// Validate stays out: its phase A text reads drop frame results on purpose (the tuple rest strip, the propertyNames check).
var lostFrameFamilies = []string{"validationErrors", "validationErrorsStrict", "validationErrorsUnionKeys"}

// poppedFrames: per walker, its frame results; its tree check deletes them, so no record outlives the print.
var poppedFrames = map[*Walker][]*codenode.Node{}

func recordPoppedFrame(w *Walker, frame *codenode.Node) {
	if slices.ContainsFunc(lostFrameFamilies, func(key string) bool { return FamilyByKey(key).Emitter == w.Emitter }) {
		poppedFrames[w] = append(poppedFrames[w], frame)
	}
}

func resetTreeTrace() {
	treeTrace.printing = nil
	treeTrace.printedBy = nil
}

// checkCompiledTree blind spot: printed-by comes from first prints,
// so a child first printed at build time, then glued unlisted, passes.
func checkCompiledTree(w *Walker, root *codenode.Node) {
	defer resetTreeTrace()
	frames := poppedFrames[w]
	delete(poppedFrames, w)
	nodes, _ := walkTree(root)
	if lifetimeWatch != nil {
		lifetimeWatch.watch(w.FnName, root)
	}
	if root == nil || root.Kept() == "" {
		return // unsupported walk: nothing was printed
	}
	fail := func(node *codenode.Node, problem string) {
		panic(fmt.Sprintf("tree check: %s: %s, at node %q", w.FnName, problem, preview(node.Kept())))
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
	if w.IsUnsupported {
		return
	}
	for _, frame := range frames {
		if !inTree[frame] {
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
	checkCompiledTree(&Walker{FnName: "ok"}, root)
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
	walker := lostFrameWalker(t)
	child := textNode("x")
	recordPoppedFrame(walker, child)
	root := codenode.Wrap("(", child, ")")
	root.Src()
	checkCompiledTree(walker, root)
}

func TestTreeCheck_FailsOnAFrameResultPastedAsText(t *testing.T) {
	walker := lostFrameWalker(t)
	child := textNode("pasted child")
	recordPoppedFrame(walker, child)
	pasted := child.Src()
	root := codenode.Glue(func() string { return "(" + pasted + ")" })
	expectWalkerTreeCheckPanic(t, walker, root, `broken: a frame result is lost: the printed tree does not reach it, at node "pasted child"`)
}

// lostFrameWalker is a walker of a family the frame check covers.
func lostFrameWalker(t *testing.T) *Walker {
	t.Helper()
	families := lostFrameFamilies
	lostFrameFamilies = []string{"validationErrors"}
	t.Cleanup(func() { lostFrameFamilies = families })
	return &Walker{FnName: "broken", Emitter: FamilyByKey("validationErrors").Emitter}
}

func expectTreeCheckPanic(t *testing.T, root *codenode.Node, want string) {
	t.Helper()
	expectWalkerTreeCheckPanic(t, &Walker{FnName: "broken"}, root, want)
}

func expectWalkerTreeCheckPanic(t *testing.T, walker *Walker, root *codenode.Node, want string) {
	t.Helper()
	defer resetTreeTrace()
	root.Src()
	defer func() {
		recovered := recover()
		if recovered == nil || !strings.Contains(fmt.Sprint(recovered), want) {
			t.Fatalf("tree check panic = %v, want one naming %q", recovered, want)
		}
	}()
	checkCompiledTree(walker, root)
}
