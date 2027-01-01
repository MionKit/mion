package resolver_test

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
	"github.com/microsoft/typescript-go/shim/scanner"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// formatTransformMarker declares a wrapper naming the formatTransform function, which has no public factory.
const formatTransformMarker = `import type {InjectTypeFnArgs} from '@mionjs/run-types';
declare function formatTransformFn<T>(val?: T, id?: InjectTypeFnArgs<T, 'formatTransform'>): (value: unknown) => unknown;
`

// typedEmitSource reaches every family shape a typed factory can take: a dep-calling validator, the errors family,
// JSON composites over a Date and a Map, a union, a recursive type, a class with a method and the strip family.
const typedEmitSource = formatTransformMarker + `import {createValidateFn, createGetValidationErrorsFn, createJsonEncoderFn, createJsonDecoderFn,
  createRemoveUnknownKeysFn, createPrepareForJsonFn, createRestoreFromJsonFn, getRunTypeId} from '@mionjs/run-types';
export interface Address {street: string; zip: number; tags?: string[]}
export class Account {constructor(public id: number, public opened: Date) {} close(): void {}}
export enum Role {Admin = 'admin', User = 'user'}
export interface User {id: number; name: string; email?: string; createdAt: Date; address: Address; roles: ('admin' | 'user')[];
  meta: Record<string, number>; lookup: Map<string, Address>; big: bigint; account: Account; role: Role; greet(): string}
export type Shape = {kind: 'circle'; r: number} | {kind: 'square'; side: number};
export interface TreeNode {value: string; children: TreeNode[]}
export const isUser = createValidateFn<User>();
export const strictUser = createValidateFn<User>(undefined, {checkUnknowns: true});
export const userErrors = createGetValidationErrorsFn<User>();
export const isShape = createValidateFn<Shape>();
export const isTree = createValidateFn<TreeNode>();
export const encodeUser = createJsonEncoderFn<User>();
export const decodeUser = createJsonDecoderFn<User>();
export const compactUser = createJsonEncoderFn<User>(undefined, {strategy: 'compact'});
export const stripUser = createRemoveUnknownKeysFn<User>();
export const prepareShape = createPrepareForJsonFn<Shape>();
export const restoreShape = createRestoreFromJsonFn<Shape>();
export const formatTree = formatTransformFn<TreeNode>();
export const userId = getRunTypeId<User>();
export const treeStaticId = getRunTypeId<TreeNode>();
const sample: TreeNode = {value: 'a', children: []};
export const treeId = getRunTypeId(sample);
`

func typedEmitModules(t *testing.T, mode constants.EmitMode) map[string]string {
	t.Helper()
	session := setupInlineWith(t, map[string]string{"a.ts": typedEmitSource}, func(programOpts *program.Options, resolverOpts *resolver.Options) {
		programOpts.SingleThreaded = true
		resolverOpts.SingleThreaded = true
		resolverOpts.EmitMode = mode
	})
	resp := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
	if resp.Error != "" {
		t.Fatalf("scan (%s): %s", mode, resp.Error)
	}
	return resp.EntryModules
}

// exportStart opens a module's export: its name, then in emitMode ts the entry type it is annotated with.
var exportStart = regexp.MustCompile(`(?m)^export const [A-Za-z0-9_$]+(?:: ([A-Za-z]+))?=`)

// slotKeys names a kind's slots from slot 3 on, by the entry type emitMode ts annotates it with.
var slotKeys = map[string][]string{
	"RunTypeEntry":       entrymodules.RunTypeFieldKeys,
	"FnTypeEntry":        entrymodules.FnTypeKeys,
	"PureFnEntry":        entrymodules.PureFnKeys,
	"RunTypeBundleEntry": {"key", "rows", "rels"},
	"RunTypeFacadeEntry": {"key"},
	"MissingEntry":       {"key"},
}

// splitTop splits text from just inside an opening bracket at its top-level commas, up to the matching close.
func splitTop(text string) (items []string, rest string) {
	depth, from := 0, 0
	for i := 0; i < len(text); i++ {
		switch c := text[i]; c {
		case '\'', '"', '`':
			for i++; i < len(text) && text[i] != c; i++ {
				if text[i] == '\\' {
					i++
				}
			}
		case '[', '{', '(':
			depth++
		case ']', '}', ')':
			if depth == 0 {
				return append(items, text[from:i]), text[i+1:]
			}
			depth--
		case ',':
			if depth == 0 {
				items = append(items, text[from:i])
				from = i + 1
			}
		}
	}
	return append(items, text[from:]), ""
}

// tupleMembers names a both-mode tuple's present slots: the head, then keys from slot 3 on.
func tupleMembers(slots []string, keys []string) map[string]string {
	members := map[string]string{}
	for i, slot := range slots {
		if slot == "" {
			continue
		}
		switch {
		case i == 1:
			members["deps"] = slot
		case i == 2:
			members["ini"] = slot
		case i == 0:
			members["head"] = slot
		case i-3 < len(keys):
			members[keys[i-3]] = slot
		default:
			members[fmt.Sprintf("slot %d", i)] = slot
		}
	}
	return members
}

// objectMembers reads an emitMode ts object's members by name, its head (entryKind or familyTag) as `head`.
func objectMembers(items []string) map[string]string {
	members := map[string]string{}
	for i, item := range items {
		key, value, _ := strings.Cut(item, ":")
		if i == 0 {
			key = "head"
		}
		members[key] = value
	}
	return members
}

// rowMembers reads a bundle's rows or rels slot, each row as named members, in both shapes.
func rowMembers(text string, keys []string, fromTuple bool) []map[string]string {
	if text == "" || text == "undefined" {
		return nil
	}
	rows, _ := splitTop(text[1:])
	out := make([]map[string]string, len(rows))
	for i, row := range rows {
		row = strings.TrimSpace(row)
		out[i] = map[string]string{}
		if row == "" || row == "{}" || row == "undefined" {
			continue
		}
		cells, _ := splitTop(row[1:])
		if fromTuple {
			for j, cell := range cells {
				if cell != "" {
					out[i][keys[j]] = cell
				}
			}
			continue
		}
		for _, cell := range cells {
			key, value, _ := strings.Cut(cell, ":")
			out[i][key] = value
		}
	}
	return out
}

// factoryMembers are the live factory slots: emitMode ts types them, so they are compared apart.
var factoryMembers = []string{"createRTFn", "createPureFn"}

// compareExport checks an export ships the same slots in both shapes, member by member; factories are skipped.
func compareExport(t *testing.T, name, bothModule, typedModule string) {
	t.Helper()
	bothAt, typedAt := exportStart.FindStringSubmatchIndex(bothModule), exportStart.FindStringSubmatchIndex(typedModule)
	if bothAt == nil || typedAt == nil {
		t.Errorf("module %q: no export in one mode", name)
		return
	}
	if bothPre, typedPre := modulePrelude(bothModule[:bothAt[0]]), modulePrelude(typedModule[:typedAt[0]]); bothPre != typedPre {
		t.Errorf("module %q: ts mode changed what precedes the export\nboth: %s\nts:   %s", name, bothPre, typedPre)
	}
	entryType := typedModule[typedAt[2]:typedAt[3]]
	keys, ok := slotKeys[entryType]
	if !ok {
		t.Errorf("module %q: unknown entry type %q", name, entryType)
		return
	}
	slots, _ := splitTop(bothModule[bothAt[1]+1:])
	items, _ := splitTop(typedModule[typedAt[1]+1:])
	both, typed := tupleMembers(slots, keys), objectMembers(items)
	if entryType == "RunTypeBundleEntry" {
		for _, rel := range []struct {
			key  string
			keys []string
		}{{"rows", entrymodules.RunTypeFieldKeys}, {"rels", entrymodules.RunTypeRelKeys}} {
			if b, ts := rowMembers(both[rel.key], rel.keys, true), rowMembers(typed[rel.key], rel.keys, false); !reflect.DeepEqual(b, ts) {
				t.Errorf("module %q: %s differ\nboth: %v\nts:   %v", name, rel.key, b, ts)
			}
			delete(both, rel.key)
			delete(typed, rel.key)
		}
	}
	for _, factory := range factoryMembers {
		if (both[factory] == "") != (typed[factory] == "") {
			t.Errorf("module %q: %s is present in one mode only", name, factory)
		}
		delete(both, factory)
		delete(typed, factory)
	}
	if !reflect.DeepEqual(both, typed) {
		t.Errorf("module %q: ts mode changed what it ships\nboth: %v\nts:   %v", name, both, typed)
	}
}

// modulePrelude is a module's text before its export, minus what emitMode ts adds there (type-only imports, `declare
// const` lines, the typed ini parameters).
func modulePrelude(text string) string {
	// A pure fn's same-name fn type is a typed-only declaration.
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: "/prelude.ts", Path: tspath.Path("/prelude.ts")}, text, core.ScriptKindTS)
	for i := len(sourceFile.Statements.Nodes) - 1; i >= 0; i-- {
		if statement := sourceFile.Statements.Nodes[i]; statement.Kind == ast.KindTypeAliasDeclaration {
			text = text[:scanner.SkipTrivia(text, statement.Pos())] + strings.TrimPrefix(text[statement.End():], "\n")
		}
	}
	var lines []string
	for _, line := range strings.SplitAfter(text, "\n") {
		if !strings.HasPrefix(line, "import type ") && !strings.HasPrefix(line, "declare const ") {
			lines = append(lines, line)
		}
	}
	return strings.ReplaceAll(strings.Join(lines, ""), "(rtu: RTUtils){const c=(id: string)=>", "(rtu){const c=(id)=>")
}

// TestTypedEmit_CodeSlotMatchesBoth: emitMode ts ships every slot both does under its member name, the code strings byte
// for byte, and only its factories are typed.
func TestTypedEmit_CodeSlotMatchesBoth(t *testing.T) {
	both := typedEmitModules(t, constants.EmitBoth)
	typed := typedEmitModules(t, constants.EmitTS)
	typedFactories := 0
	for name, bothModule := range both {
		typedModule, ok := typed[name]
		if !ok {
			t.Errorf("module %q missing in ts mode", name)
			continue
		}
		if strings.Contains(bothModule, ":any") || strings.Contains(bothModule, ":T_") || strings.Contains(bothModule, ":W_") {
			t.Errorf("both-mode module %q carries a type annotation:\n%s", name, bothModule)
		}
		compareExport(t, name, bothModule, typedModule)
		if strings.Contains(typedModule, "(v:any)") {
			typedFactories++
		}
	}
	for name := range typed {
		if _, ok := both[name]; !ok && !strings.HasPrefix(name, constants.TypeModuleDir+"/") && !strings.HasPrefix(name, constants.WireTypeModuleDir+"/") &&
			!strings.HasPrefix(name, constants.CompactTypeModuleDir+"/") {
			t.Errorf("ts mode rendered %q, which both does not", name)
		}
	}
	if typedFactories == 0 {
		t.Fatal("no typed factory rendered")
	}
}

// TestTypedEmit_FunctionsCarryFamilySignatures: each family's function and lookups are typed, its factory is not.
func TestTypedEmit_FunctionsCarryFamilySignatures(t *testing.T) {
	typed := typedEmitModules(t, constants.EmitTS)
	all := strings.Join(sortedModuleBodies(typed), "\n")
	for _, want := range []string{
		"(_utl){function ",
		"(v:any):v is T_",
		"(v:any,pth:RTValidationErrorPathSegment[]=[],er:RTValidationError[]=[]):RTValidationError[]",
		"(s:string):T_",
		"utl.getRT<(v:unknown)=>v is T_",
		"')!",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no typed module contains %q", want)
		}
	}
}

func sortedModuleBodies(modules map[string]string) []string {
	bodies := make([]string, 0, len(modules))
	for _, name := range sortedEntryNames(modules) {
		bodies = append(bodies, modules[name])
	}
	return bodies
}

// TestTypedEmit_OneTypeModulePerID: every T_ and W_ resolves to a type module with children by reference.
func TestTypedEmit_OneTypeModulePerID(t *testing.T) {
	typed := typedEmitModules(t, constants.EmitTS)
	typeRef := regexp.MustCompile(`\bT_([A-Za-z0-9_-]+)\b`)
	wireRef := regexp.MustCompile(`\bW_([A-Za-z0-9_-]+)\b`)
	user := ""
	addressWire := ""
	userWire := ""
	for name, module := range typed {
		for _, match := range typeRef.FindAllStringSubmatch(module, -1) {
			if _, ok := typed[constants.TypeModuleDir+"/"+match[1]]; !ok {
				t.Errorf("module %q names %s, which has no type module", name, match[0])
			}
		}
		for _, match := range wireRef.FindAllStringSubmatch(module, -1) {
			if _, ok := typed[constants.WireTypeModuleDir+"/"+match[1]]; !ok {
				t.Errorf("module %q names %s, which has no wire type module", name, match[0])
			}
		}
		if strings.HasPrefix(name, constants.TypeModuleDir+"/") && strings.Contains(module, "/** User */") {
			user = module
		}
		if strings.HasPrefix(name, constants.WireTypeModuleDir+"/") && strings.Contains(module, "/** Address */") {
			addressWire = module
		}
		if strings.HasPrefix(name, constants.WireTypeModuleDir+"/") && strings.Contains(module, "/** User */") {
			userWire = module
		}
	}
	if user == "" {
		t.Fatal("no type module for User")
	}
	if strings.Contains(user, "greet") || strings.Contains(user, "street") || !strings.Contains(user, "address: T_") {
		t.Errorf("User should drop its method and reference Address:\n%s", user)
	}
	if addressWire == "" || !regexp.MustCompile(`export type W_[A-Za-z0-9_-]+ = T_[A-Za-z0-9_-]+;`).MatchString(addressWire) {
		t.Errorf("identity wire type Address should alias T_<id>:\n%s", addressWire)
	}
	if userWire == "" || !strings.Contains(userWire, "createdAt: string") {
		t.Errorf("User wire type should transform Date to string:\n%s", userWire)
	}
}

// TestTypedEmit_NonDataRootWireIsNull: a non-data root's W_ prints `null`, and every W_ ref has its w/ module.
func TestTypedEmit_NonDataRootWireIsNull(t *testing.T) {
	const source = `import {createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';
// @mion-downgrade-error json-prepare-clone-non-data-root
export const encRe = createJsonEncoderFn<RegExp>();
// @mion-downgrade-error json-restore-non-data-root
export const decRe = createJsonDecoderFn<RegExp>();
// @mion-downgrade-error json-prepare-clone-function-root
export const encFn = createJsonEncoderFn<() => void>();
// @mion-downgrade-error json-restore-function-root
export const decFn = createJsonDecoderFn<() => void>();
`
	session := setupInlineWith(t, map[string]string{"a.ts": source}, func(programOpts *program.Options, resolverOpts *resolver.Options) {
		programOpts.SingleThreaded = true
		resolverOpts.SingleThreaded = true
		resolverOpts.EmitMode = constants.EmitTS
	})
	resp := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
	if resp.Error != "" {
		t.Fatalf("scan: %s", resp.Error)
	}
	wireRef := regexp.MustCompile(`\bW_([A-Za-z0-9_-]+)\b`)
	for name, module := range resp.EntryModules {
		if strings.HasPrefix(name, constants.WireTypeModuleDir+"/") && !strings.Contains(module, "= null;") {
			t.Errorf("wire module %q of a non-data root should be null:\n%s", name, module)
		}
		for _, match := range wireRef.FindAllStringSubmatch(module, -1) {
			if _, ok := resp.EntryModules[constants.WireTypeModuleDir+"/"+match[1]]; !ok {
				t.Errorf("module %q names %s, which has no wire module:\n%s", name, match[0], module)
			}
		}
	}
	for _, code := range []string{diagnostics.CodeWireTypeUnprintable, diagnostics.CodeValueTypeUnprintable} {
		if found := diagsWithCode(resp.Diagnostics, code); len(found) != 0 {
			t.Errorf("every type should print: %+v", found)
		}
	}
}

// TestTypedEmit_NonDataChildTakesUnknownInput: a non-data tuple slot's throwing function still gets the value read.
func TestTypedEmit_NonDataChildTakesUnknownInput(t *testing.T) {
	cases := map[string]string{
		"static": `import {createJsonDecoderFn, createGetValidationErrorsFn} from '@mionjs/run-types';
// @mion-downgrade-error json-restore-non-data-root
export const dec = createJsonDecoderFn<[DataView, boolean]>();
// @mion-downgrade-error validation-errors-non-data-root
export const errs = createGetValidationErrorsFn<[DataView, boolean]>();
`,
		"value": `import {createJsonDecoderFn, createGetValidationErrorsFn} from '@mionjs/run-types';
const pair: [DataView, boolean] = [new DataView(new ArrayBuffer(1)), true];
// @mion-downgrade-error json-restore-non-data-root
export const dec = createJsonDecoderFn(pair);
// @mion-downgrade-error validation-errors-non-data-root
export const errs = createGetValidationErrorsFn(pair);
`,
	}
	for name, source := range cases {
		t.Run(name, func(t *testing.T) {
			text := nonDataEntryModules(t, source)
			nonDataIDs := regexp.MustCompile(`/\*\* DataView \*/\nexport type W_([A-Za-z0-9_-]+) = null;`).FindAllStringSubmatch(text, -1)
			if len(nonDataIDs) == 0 {
				t.Fatalf("the DataView slot should have a null wire:\n%s", text)
			}
			for _, match := range nonDataIDs {
				if strings.Contains(text, "getRT<(v:W_"+match[1]+")") {
					t.Errorf("a lookup takes W_%s, a wire no value is written to", match[1])
				}
				if !strings.Contains(text, "getRT<(v:unknown)=>T_"+match[1]+">") {
					t.Errorf("no unknown-input lookup of the non-data child %s:\n%s", match[1], text)
				}
			}
			// Only a wire input changes: the validation errors lookup keeps its path and error parameters.
			if !regexp.MustCompile(`getRT<\(v:[^,)]+,[^)]+\)=>RTValidationError\[\]>`).MatchString(text) {
				t.Errorf("the validation errors lookup lost its path and error parameters:\n%s", text)
			}
		})
	}
}

func nonDataEntryModules(t *testing.T, source string) string {
	t.Helper()
	session := setupInlineWith(t, map[string]string{"a.ts": source}, func(programOpts *program.Options, resolverOpts *resolver.Options) {
		programOpts.SingleThreaded = true
		resolverOpts.SingleThreaded = true
		resolverOpts.EmitMode = constants.EmitTS
	})
	resp := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
	if resp.Error != "" {
		t.Fatalf("scan: %s", resp.Error)
	}
	var all strings.Builder
	for _, module := range resp.EntryModules {
		all.WriteString(module)
	}
	return all.String()
}

// TestTypedEmit_NoDeadBindingsOrLooseCast: a Map check that never reads its key (a `never` key) binds no key local,
// and a transform family returns its any-typed inner fn with no cast.
func TestTypedEmit_NoDeadBindingsOrLooseCast(t *testing.T) {
	const source = `import {createValidateFn, createGetValidationErrorsFn, createRemoveUnknownKeysFn, createParseFn} from '@mionjs/run-types';
export const isNeverMap = createValidateFn<Map<never, string>>();
export const neverMapErrors = createGetValidationErrorsFn<Map<never, string>>();
export const strip = createRemoveUnknownKeysFn<{a: number}>();
export const parse = createParseFn<{a: number}>();
`
	session := setupInlineWith(t, map[string]string{"a.ts": source}, func(programOpts *program.Options, resolverOpts *resolver.Options) {
		programOpts.SingleThreaded = true
		resolverOpts.SingleThreaded = true
		resolverOpts.EmitMode = constants.EmitTS
	})
	resp := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
	if resp.Error != "" {
		t.Fatalf("scan: %s", resp.Error)
	}
	all := strings.Join(sortedModuleBodies(resp.EntryModules), "\n")
	if regexp.MustCompile(`const k\d+=`).MatchString(all) {
		t.Errorf("a never key must bind no key local:\n%s", all)
	}
	if !regexp.MustCompile(`const val\d+=`).MatchString(all) {
		t.Errorf("the string value is read, so its local stays:\n%s", all)
	}
	if !strings.Contains(all, "(v:any):any{") || strings.Contains(all, " as unknown as (") {
		t.Errorf("the loose parse must return its inner fn with no cast:\n%s", all)
	}
}

// TestTypedEmit_RemoveUnknownKeysOverTransformFormatStaysTyped: a format's brand params (its `never` brand name, the
// transform object) are not value nodes, so they must not push removeUnknownKeys onto the loose any-typed body.
func TestTypedEmit_RemoveUnknownKeysOverTransformFormatStaysTyped(t *testing.T) {
	const source = `import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
export const strip = createRemoveUnknownKeysFn<{h: TF.String<{transform: {lowercase: true; trim: true}}>; s: number}>();
`
	session := setupInlineWith(t, map[string]string{"a.ts": source}, func(programOpts *program.Options, resolverOpts *resolver.Options) {
		programOpts.SingleThreaded = true
		resolverOpts.SingleThreaded = true
		resolverOpts.EmitMode = constants.EmitTS
	})
	resp := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
	if resp.Error != "" {
		t.Fatalf("scan: %s", resp.Error)
	}
	all := strings.Join(sortedModuleBodies(resp.EntryModules), "\n")
	if !strings.Contains(all, "familyTag:'ruk'") {
		t.Fatalf("no removeUnknownKeys entry:\n%s", all)
	}
	if !regexp.MustCompile(`function C85b_\w+\(v:T_\w+\):T_\w+\{`).MatchString(all) || strings.Contains(all, " as unknown as (v:T_") {
		t.Errorf("removeUnknownKeys over a transform format must stay typed:\n%s", all)
	}
}

// TestTypedEmit_TypesTheKeyListOfAShapeWithNoDataKey: TypeScript refuses `const k = []` read inside a nested function.
func TestTypedEmit_TypesTheKeyListOfAShapeWithNoDataKey(t *testing.T) {
	const declared = "import {createValidateFn} from '@mionjs/run-types';\nclass Hidden { static secret = 1; }\ntype Item = {id: string; hidden: Hidden};\n"
	for shape, call := range map[string]string{
		"static":     "export const isItem = createValidateFn<Item>(undefined, {checkUnknowns: true});\n",
		"reflection": "declare const item: Item;\nexport const isItem = createValidateFn(item, {checkUnknowns: true});\n",
	} {
		t.Run(shape, func(t *testing.T) {
			all := nonDataEntryModules(t, declared+call)
			if !regexp.MustCompile(`const k_\w+:string\[\]=\[\];`).MatchString(all) {
				t.Errorf("the empty key list has no type:\n%s", all)
			}
			if !regexp.MustCompile(`code:'const k_\w+=\[\];`).MatchString(all) {
				t.Errorf("the JavaScript half must stay untyped:\n%s", all)
			}
		})
	}
}
