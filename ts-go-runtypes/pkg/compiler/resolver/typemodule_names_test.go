package resolver_test

import (
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// typeModuleNamesSource covers each module name spot: union arm, array item, optional and rest member, Set, alias twin.
const typeModuleNamesSource = `import {createJsonEncoderFn, createJsonDecoderFn, createValidateFn, getRunTypeId} from '@mionjs/run-types';
export type Obj = {a: string; when: Date};
export type Num = string | number;
export type Arms = Date | Obj | string;
export type MapArms = Map<string, 1> | Map<string, Obj>;
export type Kinds = {kind: 'a'; obj: Obj} | {kind: 'b'; n: 1};
export type List = Num[];
export type ObjList = Arms[];
export type Opt = [string, Num?];
export type Rest = [string, ...Num[]];
export type RoList = (readonly [string, Date])[];
export interface Holder {
  arms: Arms; mapArms: MapArms; kinds: Kinds; list: List; objList: ObjList; opt: Opt; rest: Rest; set: Set<Num>; roList: RoList;
  when: Date;
}
export const encode = createJsonEncoderFn<Holder>();
export const decode = createJsonDecoderFn<Holder>();
export const compact = createJsonEncoderFn<Holder>(undefined, {strategy: 'compact'});
export const isHolder = createValidateFn<Holder>();
declare const holder: Holder;
export const ids = [getRunTypeId<Obj>(), getRunTypeId<Num>(), getRunTypeId<Arms>(), getRunTypeId<MapArms>(), getRunTypeId<Kinds>(),
  getRunTypeId<List>(), getRunTypeId<ObjList>(), getRunTypeId<Opt>(), getRunTypeId<Rest>(), getRunTypeId<RoList>(), getRunTypeId<Holder>(), getRunTypeId(holder)];
`

// typeModuleNamesIDs names the getRunTypeId sites of typeModuleNamesSource, in source order.
var typeModuleNamesIDs = []string{"obj", "num", "arms", "mapArms", "kinds", "list", "objList", "opt", "rest", "roList", "holderStatic", "holder"}

func typeModuleNamesScan(t *testing.T, fixedTuples bool) (protocol.Response, map[string]string) {
	t.Helper()
	resp := scanFilesWith(t, map[string]string{"entry.ts": typeModuleNamesSource}, constants.TargetJS, func(opts *resolver.Options) {
		opts.EmitMode = constants.EmitTS
		opts.FixedTuples = fixedTuples
	})
	var idSites []protocol.Site
	for _, site := range resp.Sites {
		if site.FnId == "" && len(site.Demand) == 0 && site.ClassReg == nil {
			idSites = append(idSites, site)
		}
	}
	sort.Slice(idSites, func(i, j int) bool { return idSites[i].Pos < idSites[j].Pos })
	if len(idSites) != len(typeModuleNamesIDs) {
		t.Fatalf("want %d getRunTypeId sites, got %d", len(typeModuleNamesIDs), len(idSites))
	}
	ids := map[string]string{}
	for i, name := range typeModuleNamesIDs {
		ids[name] = idSites[i].ID
	}
	if ids["holderStatic"] != ids["holder"] {
		t.Fatalf("getRunTypeId<Holder>() gave %q, getRunTypeId(holder) gave %q", ids["holderStatic"], ids["holder"])
	}
	return resp, ids
}

// TestTypeModuleNames_PrintedNames: arms sort on name, no parens before `[]` or `?`, a twin still aliases its equal.
func TestTypeModuleNames_PrintedNames(t *testing.T) {
	for _, fixedTuples := range []bool{false, true} {
		resp, ids := typeModuleNamesScan(t, fixedTuples)
		valueName := func(name string) string { return typefunctions.TypeRef(ids[name]) }
		wireName := func(name string) string { return typefunctions.WireTypeRef(ids[name]) }
		compactName := func(name string) string { return constants.CompactTypeRefPrefix + ids[name] }
		module := func(dir, name string) string { return resp.EntryModules[dir+"/"+ids[name]] }
		assertContains(t, module("t", "arms"), "export type "+valueName("arms")+" = Date | "+valueName("obj")+" | string;\n")
		assertContains(t, module("t", "mapArms"), "export type "+valueName("mapArms")+" = Map<string, 1> | Map<string, "+valueName("obj")+">;\n")
		assertContains(t, module("t", "list"), "export type "+valueName("list")+" = "+valueName("num")+"[];\n")
		assertContains(t, module("t", "opt"), "export type "+valueName("opt")+" = [string, "+valueName("num")+"?];\n")
		assertContains(t, module("t", "rest"), "export type "+valueName("rest")+" = [string, ..."+valueName("num")+"[]];\n")
		assertContains(t, module("w", "num"), "export type "+wireName("num")+" = "+valueName("num")+";\n")
		assertContains(t, module("w", "objList"), "export type "+wireName("objList")+" = "+wireName("arms")+"[];\n")
		assertContains(t, module("c", "num"), "export type "+compactName("num")+" = "+wireName("num")+";\n")
		assertContains(t, module("w", "holder"), "; set: "+wireName("num")+"[]; ")
		assertContains(t, module("c", "holder"), ", "+compactName("rest")+", "+compactName("roList")+", "+compactName("num")+"[], string];\n")
		if fixedTuples {
			assertContains(t, module("w", "rest"), "export type "+wireName("rest")+" = [string, "+wireName("num")+"[]];\n")
		} else {
			assertContains(t, module("w", "rest"), "export type "+wireName("rest")+" = "+valueName("rest")+";\n")
			assertContains(t, module("c", "rest"), "export type "+compactName("rest")+" = "+wireName("rest")+";\n")
		}
	}
}

func TestTypeModuleNames_ImportsAreTheNamesUsed(t *testing.T) {
	short, _ := typeModuleNamesScan(t, false)
	fixed, _ := typeModuleNamesScan(t, true)
	point := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + pointNoHandler +
		"const point = new Point();\nexport const dec = createJsonDecoderFn(point);\nexport const id = getRunTypeId(point);\n"}, constants.TargetScriptc)
	money := scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + moneySerialize +
		"export const enc = createJsonEncoderFn<Money>();\nexport const dec = createJsonDecoderFn<Money>();\nexport const id = getRunTypeId<Money>();\n"}, constants.TargetScriptc)
	mock := scanFilesWithTarget(t, map[string]string{"entry.ts": "import {createMockDataFn} from '@mionjs/run-types/mocking';\n" +
		"export const mock = createMockDataFn<{name: string; when: Date; tags: string[]; near?: {x: number} | null}>();\n"}, constants.TargetScriptc)
	seen := map[string]int{}
	for _, resp := range []protocol.Response{short, fixed, point, money, mock} {
		for key, text := range resp.EntryModules {
			dir, _, _ := strings.Cut(key, "/")
			switch dir {
			case constants.TypeModuleDir, constants.WireTypeModuleDir, constants.CompactTypeModuleDir, constants.ClassDataModuleDir, constants.MockValuesModuleDir, constants.ClassHandlerModuleDir:
				seen[dir]++
				assertImportsAreTheNamesUsed(t, key, text)
			}
		}
	}
	for _, dir := range []string{constants.TypeModuleDir, constants.WireTypeModuleDir, constants.CompactTypeModuleDir, constants.ClassDataModuleDir, constants.MockValuesModuleDir, constants.ClassHandlerModuleDir} {
		if seen[dir] == 0 {
			t.Errorf("no %s/ module rendered", dir)
		}
	}
}

var moduleNamePrefixes = []string{constants.TypeRefPrefix, constants.WireTypeRefPrefix, constants.CompactTypeRefPrefix, constants.ClassDataRefPrefix,
	constants.MockValuesRefPrefix, constants.ClassHandlerRefPrefix, constants.ClassCheckRefPrefix}

func moduleNamePrefix(name string) string {
	for _, prefix := range moduleNamePrefixes {
		if strings.HasPrefix(name, prefix) {
			return prefix
		}
	}
	return ""
}

func isImportedName(name string) bool {
	_, runTypes := entrymodules.RuntimeTypeName(name)
	return runTypes || moduleNamePrefix(name) != ""
}

type parsedNames struct {
	// used leaves out the module's own exports.
	used, imported map[string]bool
	importOrder    map[string][]string
}

func parseModuleNames(text string) parsedNames {
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: "/module.ts", Path: tspath.Path("/module.ts")}, text, core.ScriptKindTS)
	names := parsedNames{used: map[string]bool{}, imported: map[string]bool{}, importOrder: map[string][]string{}}
	exported := map[string]bool{}
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		switch node.Kind {
		case ast.KindImportSpecifier, ast.KindImportClause:
			if node.Name() != nil {
				name := node.Name().Text()
				names.imported[name] = true
				prefix := moduleNamePrefix(name)
				names.importOrder[prefix] = append(names.importOrder[prefix], strings.TrimPrefix(name, prefix))
			}
		case ast.KindTypeAliasDeclaration, ast.KindInterfaceDeclaration, ast.KindClassDeclaration:
			exported[node.Name().Text()] = true
		case ast.KindTypeReference:
			if typeName := node.AsTypeReferenceNode().TypeName; ast.IsIdentifier(typeName) && isImportedName(typeName.Text()) {
				names.used[typeName.Text()] = true
			}
		case ast.KindExpressionWithTypeArguments:
			if typeName := node.AsExpressionWithTypeArguments().Expression; ast.IsIdentifier(typeName) && isImportedName(typeName.Text()) {
				names.used[typeName.Text()] = true
			}
		case ast.KindPropertyAccessExpression:
			// A handler is a value: `__rtcs_<id>.ser(v)`.
			if object := node.Expression(); ast.IsIdentifier(object) && strings.HasPrefix(object.Text(), constants.ClassHandlerRefPrefix) {
				names.used[object.Text()] = true
			}
		case ast.KindCallExpression:
			// Its class check too: `__rtcsIs_<id>(v)`.
			if callee := node.Expression(); ast.IsIdentifier(callee) && strings.HasPrefix(callee.Text(), constants.ClassCheckRefPrefix) {
				names.used[callee.Text()] = true
			}
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
	for name := range exported {
		delete(names.used, name)
	}
	return names
}

func assertImportsAreTheNamesUsed(t *testing.T, key, text string) {
	t.Helper()
	names := parseModuleNames(text)
	used, imported, importOrder := names.used, names.imported, names.importOrder
	var missing, unused []string
	for name := range used {
		if !imported[name] {
			missing = append(missing, name)
		}
	}
	for name := range imported {
		if !used[name] {
			unused = append(unused, name)
		}
	}
	if len(missing) > 0 || len(unused) > 0 {
		t.Errorf("%s: names used but not imported %v, imported but not used %v:\n%s", key, missing, unused, text)
	}
	for prefix, ids := range importOrder {
		if prefix != "" && !slices.IsSorted(ids) {
			t.Errorf("%s: %s imports not sorted by id %v:\n%s", key, prefix, ids, text)
		}
	}
}
