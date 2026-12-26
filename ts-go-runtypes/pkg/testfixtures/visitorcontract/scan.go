package visitorcontract

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// module is one Go module read from source: its packages, parsed once, and the name graph of its non-test functions.
type module struct {
	root, path string
	fset       *token.FileSet
	mu         sync.Mutex
	pkgs       map[string]*pkg
	graph      map[string]map[string]bool
}

type pkg struct {
	dir, name string
	files     []*goFile
	consts    map[string]constInfo
	testConst map[string]constInfo
}

type goFile struct {
	path    string
	test    bool
	ast     *ast.File
	imports map[string]string
}

type constInfo struct {
	typeName string
	block    int
	last     bool
}

type enumKey struct{ dir, typeName string }

type enum struct {
	key      enumKey
	required []string
	optional map[string]bool
	count    string
}

var (
	modulesMu sync.Mutex
	modules   = map[string]*module{}
)

func loadModule(root string) (*module, error) {
	modulesMu.Lock()
	defer modulesMu.Unlock()
	if mod, ok := modules[root]; ok {
		return mod, nil
	}
	path, err := modulePath(root)
	if err != nil {
		return nil, err
	}
	mod := &module{root: root, path: path, fset: token.NewFileSet(), pkgs: map[string]*pkg{}}
	modules[root] = mod
	return mod, nil
}

// modulePath reads the module directive; go.mod is not Go source, and its first `module` line is the whole answer.
func modulePath(root string) (string, error) {
	file, err := os.Open(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", err
	}
	defer file.Close()
	lines := bufio.NewScanner(file)
	for lines.Scan() {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(lines.Text()), "module "); ok {
			return strings.Trim(strings.TrimSpace(rest), `"`), nil
		}
	}
	return "", fmt.Errorf("no module directive in %s/go.mod", root)
}

func findModuleRoot(dir string) (string, error) {
	for at := dir; ; at = filepath.Dir(at) {
		if _, err := os.Stat(filepath.Join(at, "go.mod")); err == nil {
			return at, nil
		}
		if filepath.Dir(at) == at {
			return "", fmt.Errorf("no go.mod above %s", dir)
		}
	}
}

// packageDirs lists every package folder under pkg/ and cmd/; the one walker, so testdata/ is skipped in one place.
func (mod *module) packageDirs() []string {
	var dirs []string
	for _, top := range []string{"pkg", "cmd"} {
		filepath.WalkDir(filepath.Join(mod.root, top), func(path string, entry os.DirEntry, err error) error {
			if err != nil || !entry.IsDir() {
				return nil
			}
			name := entry.Name()
			if name == "testdata" || name == "third_party" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				return filepath.SkipDir
			}
			if path != mod.root {
				if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
					return filepath.SkipDir
				}
			}
			if goFiles, _ := filepath.Glob(filepath.Join(path, "*.go")); len(goFiles) > 0 {
				dirs = append(dirs, path)
			}
			return nil
		})
	}
	sort.Strings(dirs)
	return dirs
}

func (mod *module) load(dir string) (*pkg, error) {
	mod.mu.Lock()
	defer mod.mu.Unlock()
	return mod.loadLocked(dir)
}

func (mod *module) loadLocked(dir string) (*pkg, error) {
	if loaded, ok := mod.pkgs[dir]; ok {
		return loaded, nil
	}
	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	loaded := &pkg{dir: dir, consts: map[string]constInfo{}, testConst: map[string]constInfo{}}
	block := 0
	for _, path := range paths {
		parsed, err := parser.ParseFile(mod.fset, path, nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		file := &goFile{path: path, test: strings.HasSuffix(path, "_test.go"), ast: parsed}
		if !file.test || loaded.name == "" {
			loaded.name = strings.TrimSuffix(parsed.Name.Name, "_test")
		}
		consts := loaded.consts
		if file.test {
			consts = loaded.testConst
		}
		for _, decl := range parsed.Decls {
			if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.CONST {
				block++
				readConstBlock(gen, block, consts)
			}
		}
		loaded.files = append(loaded.files, file)
	}
	mod.pkgs[dir] = loaded
	return loaded, nil
}

// readConstBlock records each constant's declared type, following Go's implicit repetition of the previous spec.
func readConstBlock(gen *ast.GenDecl, block int, into map[string]constInfo) {
	typeName := ""
	for i, spec := range gen.Specs {
		value := spec.(*ast.ValueSpec)
		switch {
		case value.Type != nil:
			typeName = typeIdent(value.Type)
		case len(value.Values) > 0:
			typeName = ""
		}
		for _, name := range value.Names {
			if typeName != "" && name.Name != "_" {
				into[name.Name] = constInfo{typeName: typeName, block: block, last: i == len(gen.Specs)-1}
			}
		}
	}
}

func typeIdent(expr ast.Expr) string {
	if ident, ok := expr.(*ast.Ident); ok {
		return ident.Name
	}
	return ""
}

// importsOf maps each local import name to its path; an unaliased module import uses the package's real name.
func (mod *module) importsOf(file *goFile) map[string]string {
	if file.imports != nil {
		return file.imports
	}
	file.imports = map[string]string{}
	for _, spec := range file.ast.Imports {
		path := strings.Trim(spec.Path.Value, `"`)
		name := path[strings.LastIndex(path, "/")+1:]
		if spec.Name != nil {
			name = spec.Name.Name
		} else if dir, ok := mod.dirOf(path); ok {
			if imported, err := mod.loadLocked(dir); err == nil && imported.name != "" {
				name = imported.name
			}
		}
		if name != "_" && name != "." {
			file.imports[name] = path
		}
	}
	return file.imports
}

func (mod *module) dirOf(importPath string) (string, bool) {
	rest, ok := strings.CutPrefix(importPath, mod.path+"/")
	if !ok {
		return "", false
	}
	return filepath.Join(mod.root, filepath.FromSlash(rest)), true
}

// resolveConst finds the module constant a case value names: a bare name in this package, or pkg.Name of a module import.
func (mod *module) resolveConst(here *pkg, file *goFile, expr ast.Expr) (enumKey, string, bool) {
	switch value := expr.(type) {
	case *ast.Ident:
		if info, ok := here.consts[value.Name]; ok {
			return enumKey{here.dir, info.typeName}, value.Name, true
		}
		if info, ok := here.testConst[value.Name]; ok && file.test {
			return enumKey{here.dir, info.typeName}, value.Name, true
		}
	case *ast.SelectorExpr:
		local, ok := value.X.(*ast.Ident)
		if !ok {
			return enumKey{}, "", false
		}
		dir, ok := mod.dirOf(mod.importsOf(file)[local.Name])
		if !ok {
			return enumKey{}, "", false
		}
		imported, err := mod.loadLocked(dir)
		if err != nil {
			return enumKey{}, "", false
		}
		if info, ok := imported.consts[value.Sel.Name]; ok {
			return enumKey{dir, info.typeName}, value.Sel.Name, true
		}
	}
	return enumKey{}, "", false
}

// enumOf reads every constant of the type; those outside its biggest block, and that block's closing count, are optional.
func (mod *module) enumOf(key enumKey, testFile bool) enum {
	loaded, _ := mod.loadLocked(key.dir)
	members := map[string]constInfo{}
	for name, info := range loaded.consts {
		if info.typeName == key.typeName {
			members[name] = info
		}
	}
	if testFile {
		for name, info := range loaded.testConst {
			if info.typeName == key.typeName {
				members[name] = info
			}
		}
	}
	perBlock := map[int]int{}
	for _, info := range members {
		perBlock[info.block]++
	}
	main := 0
	for block, size := range perBlock {
		if size > perBlock[main] || (size == perBlock[main] && block < main) {
			main = block
		}
	}
	result := enum{key: key, optional: map[string]bool{}}
	for name, info := range members {
		switch {
		case info.block != main:
			result.optional[name] = true
		case info.last && isCountName(name):
			result.optional[name] = true
			result.count = name
		default:
			result.required = append(result.required, name)
		}
	}
	sort.Strings(result.required)
	return result
}

func isCountName(name string) bool {
	return strings.HasPrefix(name, "Num") || strings.HasSuffix(name, "Count") || strings.HasSuffix(name, "count")
}

// enumSwitch is a tagged switch whose every case value is a constant of one module enum.
type enumSwitch struct {
	stmt       *ast.SwitchStmt
	key        enumKey
	names      map[string]bool
	hasDefault bool
}

func (mod *module) enumSwitches(here *pkg, file *goFile, body *ast.BlockStmt) []enumSwitch {
	var found []enumSwitch
	ast.Inspect(body, func(node ast.Node) bool {
		stmt, ok := node.(*ast.SwitchStmt)
		if !ok || stmt.Tag == nil {
			return true
		}
		current := enumSwitch{stmt: stmt, names: map[string]bool{}}
		valid := true
		for _, clause := range stmt.Body.List {
			caseClause := clause.(*ast.CaseClause)
			if caseClause.List == nil {
				current.hasDefault = true
			}
			for _, value := range caseClause.List {
				key, name, ok := mod.resolveConst(here, file, value)
				if !ok || (current.key != enumKey{} && key != current.key) {
					valid = false
					break
				}
				current.key = key
				current.names[name] = true
			}
		}
		if valid && len(current.names) > 0 {
			found = append(found, current)
		}
		return true
	})
	return found
}

func (mod *module) isRunTypeKind(key enumKey) bool {
	dir, _ := mod.dirOf(mod.path + "/pkg/reflection")
	return key.dir == dir && key.typeName == runTypeKind
}

// outermost keeps the switches not nested inside another of the list.
func outermost(switches []enumSwitch) []enumSwitch {
	var result []enumSwitch
	for _, inner := range switches {
		nested := false
		for _, outer := range switches {
			if outer.stmt != inner.stmt && outer.stmt.Pos() <= inner.stmt.Pos() && inner.stmt.End() <= outer.stmt.End() {
				nested = true
				break
			}
		}
		if !nested {
			result = append(result, inner)
		}
	}
	return result
}

// addNames records a function body's names (calls, references, types) as edges of the name graph.
func addNames(graph map[string]map[string]bool, decl *ast.FuncDecl) {
	edges := graph[decl.Name.Name]
	if edges == nil {
		edges = map[string]bool{}
		graph[decl.Name.Name] = edges
	}
	if decl.Body == nil {
		return
	}
	ast.Inspect(decl.Body, func(node ast.Node) bool {
		if ident, ok := node.(*ast.Ident); ok {
			edges[ident.Name] = true
		}
		return true
	})
}

// moduleGraph is the name graph over every non-test function of the module, built once.
func (mod *module) moduleGraph() (map[string]map[string]bool, error) {
	if mod.graph != nil {
		return mod.graph, nil
	}
	graph := map[string]map[string]bool{}
	for _, dir := range mod.packageDirs() {
		loaded, err := mod.loadLocked(dir)
		if err != nil {
			return nil, err
		}
		for _, file := range loaded.files {
			if file.test {
				continue
			}
			for _, decl := range file.ast.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok {
					addNames(graph, fn)
				}
			}
		}
	}
	mod.graph = graph
	return graph, nil
}

// reachable walks the graphs from start and returns every name met, functions and the names in their bodies.
func reachable(start string, graphs ...map[string]map[string]bool) map[string]bool {
	seen := map[string]bool{start: true}
	queue := []string{start}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		for _, graph := range graphs {
			for next := range graph[name] {
				if !seen[next] {
					seen[next] = true
					queue = append(queue, next)
				}
			}
		}
	}
	return seen
}
