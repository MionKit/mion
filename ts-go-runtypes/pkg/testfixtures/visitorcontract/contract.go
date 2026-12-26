// Package visitorcontract is the test-only check that every switch on RunType kinds carries a label and every
// visitor a per-kind row test that loops every kind and reaches it. Standard library only: it reads the module
// from source, never imports it, so any package (reflection included) can call it from its own tests.
package visitorcontract

import (
	"fmt"
	"go/ast"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// finding is one broken rule; rule is a stable short code, message names the fix.
type finding struct {
	pos     token.Position
	fn      string
	rule    string
	message string
}

func (broken finding) String() string {
	return fmt.Sprintf("%s:%d: %s: %s", broken.pos.Filename, broken.pos.Line, broken.fn, broken.message)
}

const (
	labelVisitor   = "visitor"
	labelEveryKind = "every-kind"
	labelSubset    = "kind-subset"
	rowTestSuffix  = "_EveryKindHasARow"
	runTypeKind    = "ReflectionKind"
	runTypeCount   = "NumKinds"
)

// Check runs the contract over the package in the test's working directory and fails the test on each finding.
// frontDoorExempt maps a visitor's name to the reason it may call itself, skipping its walk's front door.
func Check(t testing.TB, frontDoorExempt map[string]string) {
	t.Helper()
	dir, root := locate(t)
	found, err := findings(dir, root, frontDoorExempt)
	if err != nil {
		t.Fatal(err)
	}
	for _, broken := range found {
		t.Error(broken.String())
	}
}

// locate returns the test's working directory and the module root above it.
func locate(t testing.TB) (dir, root string) {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err = findModuleRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir, root
}

// findings checks the package in dir against the module at moduleRoot; dir may sit under testdata/.
func findings(dir, moduleRoot string, frontDoorExempt map[string]string) ([]finding, error) {
	mod, err := loadModule(moduleRoot)
	if err != nil {
		return nil, err
	}
	here, err := mod.load(dir)
	if err != nil {
		return nil, err
	}
	base, err := mod.moduleGraph()
	if err != nil {
		return nil, err
	}
	run := &checkRun{mod: mod, here: here, exempt: frontDoorExempt, base: base, local: map[string]map[string]bool{},
		tests: map[string]map[string]bool{}, testFuncs: map[string]*ast.FuncDecl{}, named: map[string]bool{}}
	return run.check(), nil
}

type checkRun struct {
	mod       *module
	here      *pkg
	exempt    map[string]string
	base      map[string]map[string]bool
	local     map[string]map[string]bool
	tests     map[string]map[string]bool
	testFuncs map[string]*ast.FuncDecl
	named     map[string]bool
	found     []finding
}

type function struct {
	decl *ast.FuncDecl
	file *goFile
	name string
}

func (run *checkRun) check() []finding {
	var functions []function
	for _, file := range run.here.files {
		for _, decl := range file.ast.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			addNames(run.local, fn)
			if file.test {
				addNames(run.tests, fn)
				if fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") {
					run.testFuncs[fn.Name.Name] = fn
				}
			}
			name := fn.Name.Name
			if receiver := receiverType(fn); receiver != "" {
				name = receiver + "." + name
			}
			functions = append(functions, function{decl: fn, file: file, name: name})
		}
	}
	used := map[string]bool{}
	for _, fn := range functions {
		run.checkFunction(fn, used)
	}
	for name, decl := range run.testFuncs {
		if strings.HasSuffix(name, rowTestSuffix) && !run.named[name] {
			run.add(decl.Pos(), name, "unnamed-row-test",
				"no label names this row test: add //mion:visitor "+name+" (or every-kind) to the function it covers")
		}
	}
	for name := range run.exempt {
		if !used[name] {
			run.add(token.NoPos, name, "stale-exemption",
				"FrontDoorExempt names no visitor that calls itself here: delete the entry")
		}
	}
	sort.SliceStable(run.found, func(i, j int) bool {
		left, right := run.found[i].pos, run.found[j].pos
		if left.Filename != right.Filename {
			return left.Filename < right.Filename
		}
		return left.Line < right.Line
	})
	return run.found
}

func (run *checkRun) checkFunction(fn function, used map[string]bool) {
	labels := mionLabels(fn.decl)
	if fn.file.test && len(labels) == 0 {
		return
	}
	var switches []enumSwitch
	if fn.decl.Body != nil {
		switches = run.mod.enumSwitches(run.here, fn.file, fn.decl.Body)
	}
	var kindSwitches []enumSwitch
	for _, candidate := range switches {
		if run.mod.isRunTypeKind(candidate.key) {
			kindSwitches = append(kindSwitches, candidate)
		}
	}
	isVisitorName := strings.HasSuffix(fn.decl.Name.Name, "Visitor")
	if len(labels) == 0 {
		if len(kindSwitches) > 0 {
			run.add(fn.decl.Pos(), fn.name, "unlabelled-switch", "switches on RunType kinds with no label: add "+
				"//mion:visitor <RowTest> (a walk), //mion:every-kind <RowTest> (every kind, not a walk) or "+
				"//mion:kind-subset (only some kinds)")
		}
		if isVisitorName {
			run.add(fn.decl.Pos(), fn.name, "unlabelled-visitor",
				"a ...Visitor needs //mion:visitor <RowTest> naming its per-kind row test")
		}
		return
	}
	if len(labels) > 1 {
		run.add(fn.decl.Pos(), fn.name, "duplicate-label", "more than one //mion: label: keep one")
		return
	}
	label := labels[0]
	switch label.Name {
	case labelVisitor, labelEveryKind:
		if label.Name == labelVisitor && !isVisitorName {
			run.add(fn.decl.Pos(), fn.name, "label-name",
				"//mion:visitor sits on a function not named ...Visitor: use //mion:every-kind, or rename a real walk")
		}
		if label.Name == labelEveryKind && isVisitorName {
			run.add(fn.decl.Pos(), fn.name, "label-name", "a ...Visitor takes //mion:visitor, not //mion:every-kind")
		}
		run.checkComplete(fn, label, switches, kindSwitches, used)
	case labelSubset:
		if label.Args != "" {
			run.add(fn.decl.Pos(), fn.name, "label-args", "//mion:kind-subset takes no row test: drop "+label.Args)
		}
		if len(kindSwitches) == 0 {
			run.add(fn.decl.Pos(), fn.name, "subset-no-switch",
				"//mion:kind-subset on a function with no switch on RunType kinds: drop the label")
		}
		for _, candidate := range kindSwitches {
			kinds := run.mod.enumOf(candidate.key, fn.file.test)
			if len(missing(kinds, candidate)) == 0 {
				run.add(candidate.stmt.Pos(), fn.name, "subset-complete", "this switch names every kind, so it owes "+
					"a row test: use //mion:visitor <RowTest> or //mion:every-kind <RowTest>")
			}
		}
	default:
		run.add(fn.decl.Pos(), fn.name, "unknown-label",
			"unknown label //mion:"+label.Name+": use visitor, every-kind or kind-subset")
	}
}

func (run *checkRun) checkComplete(fn function, label ast.Directive, switches, kindSwitches []enumSwitch, used map[string]bool) {
	candidates := outermost(kindSwitches)
	if len(candidates) == 0 {
		candidates = outermost(switches)
	}
	var checked *enumSwitch
	switch {
	case len(candidates) == 1:
		checked = &candidates[0]
	case len(candidates) > 1:
		run.add(fn.decl.Pos(), fn.name, "two-switches", "more than one top-level enum switch: the labelled one "+
			"must be the function's only switch on its enum; move the other into a named helper")
	}
	var kinds enum
	if len(candidates) > 0 {
		kinds = run.mod.enumOf(candidates[0].key, fn.file.test)
	}
	if checked != nil {
		if gaps := missing(kinds, *checked); len(gaps) > 0 {
			run.add(checked.stmt.Pos(), fn.name, "missing-kinds",
				"switch misses "+strings.Join(gaps, ", ")+": add a case for each (shared case lines for one answer)")
		}
		if checked.hasDefault {
			run.add(checked.stmt.Pos(), fn.name, "default",
				"switch has a default: list every kind instead and put panic(\"unreachable\") after the switch")
		}
	}
	rowTest := label.Args
	if rowTest == "" || strings.ContainsAny(rowTest, " \t") {
		run.add(fn.decl.Pos(), fn.name, "label-args", "//mion:"+label.Name+" takes exactly one row test name")
		return
	}
	run.named[rowTest] = true
	if _, ok := run.testFuncs[rowTest]; !ok {
		run.add(fn.decl.Pos(), fn.name, "no-row-test", rowTest+" is not a Test function of this package: write "+
			"it (one row per kind, run against the real function) or fix the name")
		return
	}
	if !run.loopsEveryKind(rowTest, kinds) {
		count := kinds.count
		if count == "" {
			count = runTypeCount
		}
		run.add(fn.decl.Pos(), fn.name, "row-test-no-loop", rowTest+" never loops every kind: range up to "+
			count+" and fail on a kind with no row")
	}
	if !run.reaches(rowTest, fn.decl) {
		run.add(fn.decl.Pos(), fn.name, "row-test-no-reach", rowTest+" never reaches "+fn.decl.Name.Name+
			", its receiver type or the entry that builds its walk: run the real function in the row test")
	}
	if label.Name == labelVisitor && run.takesRunType(fn) && callsItself(fn.decl) {
		if _, exempt := run.exempt[fn.decl.Name.Name]; exempt {
			used[fn.decl.Name.Name] = true
		} else {
			run.add(fn.decl.Pos(), fn.name, "front-door", "calls itself directly, skipping its walk's front door "+
				"(ref resolve, cycle guard): recurse through the walk entry, or exempt it with a reason")
		}
	}
}

// loopsEveryKind looks only at the row test and the test-file functions it reaches: shipped code uses NumKinds too.
func (run *checkRun) loopsEveryKind(rowTest string, kinds enum) bool {
	seen := reachable(rowTest, run.tests)
	onKinds := kinds.key == enumKey{} || run.mod.isRunTypeKind(kinds.key)
	if (onKinds && seen[runTypeCount]) || (kinds.count != "" && seen[kinds.count]) {
		return true
	}
	if len(kinds.required) == 0 || kinds.count != "" || onKinds {
		return false
	}
	for _, name := range kinds.required {
		if !seen[name] {
			return false
		}
	}
	return true
}

func (run *checkRun) reaches(rowTest string, decl *ast.FuncDecl) bool {
	seen := reachable(rowTest, run.base, run.local)
	if seen[decl.Name.Name] {
		return true
	}
	receiver := receiverType(decl)
	return receiver != "" && seen[receiver]
}

// takesRunType: a parameter of type *reflection.RunType (*RunType inside reflection).
func (run *checkRun) takesRunType(fn function) bool {
	reflectionPath := run.mod.path + "/pkg/reflection"
	reflectionDir, _ := run.mod.dirOf(reflectionPath)
	for _, field := range fn.decl.Type.Params.List {
		star, ok := field.Type.(*ast.StarExpr)
		if !ok {
			continue
		}
		switch typ := star.X.(type) {
		case *ast.Ident:
			if typ.Name == "RunType" && run.here.dir == reflectionDir {
				return true
			}
		case *ast.SelectorExpr:
			local, ok := typ.X.(*ast.Ident)
			if ok && typ.Sel.Name == "RunType" && run.mod.importsOf(fn.file)[local.Name] == reflectionPath {
				return true
			}
		}
	}
	return false
}

// callsItself: a plain call to its own name, or a call on its own receiver.
func callsItself(decl *ast.FuncDecl) bool {
	if decl.Body == nil {
		return false
	}
	receiver := ""
	if decl.Recv != nil && len(decl.Recv.List) > 0 && len(decl.Recv.List[0].Names) > 0 {
		receiver = decl.Recv.List[0].Names[0].Name
	}
	found := false
	ast.Inspect(decl.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return !found
		}
		switch callee := call.Fun.(type) {
		case *ast.Ident:
			found = found || (decl.Recv == nil && callee.Name == decl.Name.Name)
		case *ast.SelectorExpr:
			local, ok := callee.X.(*ast.Ident)
			found = found || (ok && receiver != "" && local.Name == receiver && callee.Sel.Name == decl.Name.Name)
		}
		return !found
	})
	return found
}

func missing(kinds enum, checked enumSwitch) []string {
	var gaps []string
	for _, name := range kinds.required {
		if !checked.names[name] {
			gaps = append(gaps, name)
		}
	}
	return gaps
}

func mionLabels(decl *ast.FuncDecl) []ast.Directive {
	if decl.Doc == nil {
		return nil
	}
	var labels []ast.Directive
	for _, comment := range decl.Doc.List {
		if directive, ok := ast.ParseDirective(comment.Slash, comment.Text); ok && directive.Tool == "mion" {
			labels = append(labels, directive)
		}
	}
	return labels
}

func receiverType(decl *ast.FuncDecl) string {
	if decl.Recv == nil || len(decl.Recv.List) == 0 {
		return ""
	}
	typ := decl.Recv.List[0].Type
	if star, ok := typ.(*ast.StarExpr); ok {
		typ = star.X
	}
	switch generic := typ.(type) {
	case *ast.IndexExpr:
		typ = generic.X
	case *ast.IndexListExpr:
		typ = generic.X
	}
	if ident, ok := typ.(*ast.Ident); ok {
		return ident.Name
	}
	return ""
}

func (run *checkRun) add(pos token.Pos, fn, rule, message string) {
	position := run.mod.fset.Position(pos)
	if rel, err := filepath.Rel(run.mod.root, position.Filename); err == nil && position.Filename != "" {
		position.Filename = rel
	}
	run.found = append(run.found, finding{pos: position, fn: fn, rule: rule, message: message})
}
