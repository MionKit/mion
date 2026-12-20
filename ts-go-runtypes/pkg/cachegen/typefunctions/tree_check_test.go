package typefunctions

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"weak"
)

// TestMain runs the tree check on every node-mode Compile of the package tests. Safe as package state: the package's
// tests run serially (no t.Parallel, no goroutines rendering).
func TestMain(m *testing.M) {
	firstPrintHook = traceFirstPrint
	compiledTreeHook = checkCompiledTree
	os.Exit(m.Run())
}

// treeTrace records, per node, the node that was mid-print when it first printed; reset after every checked tree.
var treeTrace struct {
	printing  []*codeNode
	printedBy map[*codeNode]*codeNode
}

func traceFirstPrint(node *codeNode) string {
	if treeTrace.printedBy == nil {
		treeTrace.printedBy = map[*codeNode]*codeNode{}
	}
	var parent *codeNode
	if depth := len(treeTrace.printing); depth > 0 {
		parent = treeTrace.printing[depth-1]
	}
	treeTrace.printedBy[node] = parent
	treeTrace.printing = append(treeTrace.printing, node)
	text := node.print()
	treeTrace.printing = treeTrace.printing[:len(treeTrace.printing)-1]
	return text
}

func resetTreeTrace() {
	treeTrace.printing = nil
	treeTrace.printedBy = nil
}

// checkCompiledTree asserts, on a printed root, that each print function prints exactly the children it lists, that a
// re-run gives the kept print (no read of state that moved on) and that no node prints "". "Printed but not listed"
// comes from the first prints, so a child first printed at build time and later glued unlisted is not caught.
func checkCompiledTree(w *Walker, root *codeNode) {
	defer resetTreeTrace()
	nodes, _ := walkTree(root)
	if lifetimeWatch != nil {
		lifetimeWatch.watch(w.FnName, root)
	}
	if root == nil || root.text == "" {
		return // unsupported walk: nothing was printed
	}
	fail := func(node *codeNode, problem string) {
		panic(fmt.Sprintf("tree check: %s: %s, at node %q", w.FnName, problem, preview(node.text)))
	}
	inTree := make(map[*codeNode]bool, len(nodes))
	for _, node := range nodes {
		inTree[node] = true
	}
	for child, parent := range treeTrace.printedBy {
		if inTree[parent] && !listsChild(parent, child) {
			fail(parent, fmt.Sprintf("prints a child it does not list (%q)", preview(child.text)))
		}
	}
	for _, node := range nodes {
		if node.text == "" {
			fail(node, "a node printed \"\" or was never printed")
		}
		if node.print == nil {
			continue
		}
		rerun, problem := rerunTraced(node)
		if problem != "" {
			fail(node, problem)
		}
		if rerun != node.text {
			fail(node, fmt.Sprintf("re-run prints %q, not the kept print", preview(rerun)))
		}
	}
}

// rerunTraced runs node's print again with each listed child made to print afresh (its own kept text, through the
// first-print trace), checks that every listed child printed inside this print, and returns the output.
type savedChild struct {
	print func() string
	text  string
}

func rerunTraced(node *codeNode) (string, string) {
	saved := map[*codeNode]savedChild{}
	for _, child := range node.Children() {
		if child == nil {
			return "", "lists a nil child"
		}
		if _, seen := saved[child]; !seen {
			saved[child] = savedChild{print: child.print, text: child.text}
			text := child.text
			child.print, child.text = func() string { return text }, ""
		}
	}
	treeTrace.printedBy = map[*codeNode]*codeNode{}
	rerun := traceFirstPrint(node)
	printedBy := treeTrace.printedBy
	for child, kept := range saved {
		child.print, child.text = kept.print, kept.text
	}
	for _, child := range node.Children() {
		if printedBy[child] != node {
			return "", fmt.Sprintf("lists a child it does not print (%q)", preview(child.text))
		}
	}
	return rerun, ""
}

func listsChild(parent, child *codeNode) bool {
	for _, listed := range parent.Children() {
		if listed == child {
			return true
		}
	}
	return false
}

// walkTree lists every node reachable through the children lists, depth first, with its depth.
func walkTree(root *codeNode) ([]*codeNode, []int) {
	var nodes []*codeNode
	var depths []int
	seen := map[*codeNode]bool{}
	var visit func(node *codeNode, depth int)
	visit = func(node *codeNode, depth int) {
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

// lifetimeWatch, when set by a lifetime test, keeps a weak pointer to every node of every checked tree.
var lifetimeWatch *treeWatch

type treeWatch struct {
	trees []watchedTree
}

type watchedTree struct {
	fnKey  string
	nodes  []weak.Pointer[codeNode]
	depths []int
}

func (watch *treeWatch) watch(fnKey string, root *codeNode) {
	nodes, depths := walkTree(root)
	tree := watchedTree{fnKey: fnKey, depths: depths, nodes: make([]weak.Pointer[codeNode], len(nodes))}
	for i, node := range nodes {
		tree.nodes[i] = weak.Make(node)
	}
	watch.trees = append(watch.trees, tree)
}

func TestTreeCheck_PassesAGluedTree(t *testing.T) {
	left, right := textNode("a"), textNode("b")
	root := glue(func() string { return "(" + left.Src() + " && " + right.Src() + ")" }, left, right)
	root.Src()
	checkCompiledTree(&Walker{FnName: "ok"}, root)
}

func TestTreeCheck_FailsOnAChildPrintedButNotListed(t *testing.T) {
	hidden := glue(func() string { return "(" + textNode("x").Src() + ")" })
	root := glue(func() string { return "!" + hidden.Src() })
	expectTreeCheckPanic(t, root, "prints a child it does not list")
}

func TestTreeCheck_FailsOnAChildListedButNotPrinted(t *testing.T) {
	listed := textNode("x")
	root := glue(func() string { return "true" }, listed)
	expectTreeCheckPanic(t, root, "lists a child it does not print")
}

func TestTreeCheck_FailsOnANodePrintingEmpty(t *testing.T) {
	empty := glue(func() string { return "" })
	root := glue(func() string { return "x" + empty.Src() }, empty)
	expectTreeCheckPanic(t, root, `printed ""`)
}

func TestTreeCheck_FailsOnAPrintReadingMovedState(t *testing.T) {
	name := "a"
	root := glue(func() string { return "v." + name })
	root.Src()
	name = "b"
	expectTreeCheckPanic(t, root, "not the kept print")
}

func expectTreeCheckPanic(t *testing.T, root *codeNode, want string) {
	t.Helper()
	defer resetTreeTrace()
	root.Src()
	defer func() {
		recovered := recover()
		if recovered == nil || !strings.Contains(fmt.Sprint(recovered), want) {
			t.Fatalf("tree check panic = %v, want one naming %q", recovered, want)
		}
	}()
	checkCompiledTree(&Walker{FnName: "broken"}, root)
}
