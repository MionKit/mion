package typefunctions

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// Every family that throws on non-data agrees with reflection.ValueNonData at the root: a non-data root throws its own
// code, a data root never falls to internal-kind-not-compilable.
// Roots only: TestNestedDiagCorpus_CoversEveryNonDataKind already makes every non-data kind run at every member position.

// shapeRoots are the non-data shapes a kind alone does not tell apart.
var shapeRoots = map[string]func() []*reflection.RunType{
	"unique symbol": func() []*reflection.RunType {
		return []*reflection.RunType{{ID: "root", Kind: reflection.KindLiteral, Flags: []string{"symbol"}}}
	},
	"callable interface": func() []*reflection.RunType { return callableInterface("root", true) },
	"typed array": func() []*reflection.RunType {
		return []*reflection.RunType{{ID: "root", Kind: reflection.KindClass, SubKind: reflection.SubKindNonSerializable, TypeName: "Uint8Array"}}
	},
	"union with no data member": func() []*reflection.RunType {
		return []*reflection.RunType{
			{ID: "buf", Kind: reflection.KindClass, SubKind: reflection.SubKindNonSerializable, TypeName: "ArrayBuffer"},
			{ID: "shared", Kind: reflection.KindClass, SubKind: reflection.SubKindNonSerializable, TypeName: "SharedArrayBuffer"},
			{ID: "root", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("buf"), makeRef("shared")}},
		}
	},
	"object whose every member is dropped": func() []*reflection.RunType {
		return []*reflection.RunType{
			mkSym(), {ID: "syms", Kind: reflection.KindArray, Child: makeRef("sym")},
			{ID: "prop", Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef("syms")},
			{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("prop")}},
		}
	},
	"record of non-data": func() []*reflection.RunType {
		return []*reflection.RunType{
			mkStr(), mkSym(), {ID: "index", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("sym")},
			{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("index")}},
		}
	},
	"class with only methods": func() []*reflection.RunType {
		return []*reflection.RunType{
			{ID: "run", Kind: reflection.KindMethod, Name: "run"},
			{ID: "root", Kind: reflection.KindClass, TypeName: "Runner", Children: []*reflection.RunType{makeRef("run")}},
		}
	},
	"Date": func() []*reflection.RunType {
		return []*reflection.RunType{{ID: "root", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}}
	},
	"URL": func() []*reflection.RunType {
		return []*reflection.RunType{{ID: "root", Kind: reflection.KindClass, SubKind: reflection.SubKindUrl}}
	},
}

// ownNonDataRule names the families that answer a non-data class on purpose instead of throwing.
func ownNonDataRule(emitter Emitter, nonData reflection.NonData) bool {
	switch emitter.(type) {
	case RemoveUnknownKeysEmitter:
		// Copies an immutable value as is; shares or refuses the rest under its sharedValues rules.
		return true
	case ValidateEmitter, ValidationErrorsEmitter:
		// `never` compiles to a check that always fails, which is what the type asks for.
		return nonData == reflection.NonDataNever
	}
	return false
}

func TestNonDataAgreement_RootThrowsWithItsOwnCode(t *testing.T) {
	roots := map[string]func() []*reflection.RunType{}
	for kind, build := range kindRoot {
		if !slices.Equal(gridRows[kind], rootless) {
			roots[fmt.Sprintf("kind %d", kind)] = build
		}
	}
	for name, build := range shapeRoots {
		roots[name] = build
	}
	// Their DiagCodeForLeaf answers "": they have no root code to throw with (a mock can hold non-data).
	noRootCodes := map[string]bool{"formatTransform": true, "jsonSchema": true, "classSerializerReg": true, "mock": true}
	for _, spec := range Families {
		for name, build := range roots {
			nodes := build()
			root := nodes[len(nodes)-1]
			refTable := map[string]*reflection.RunType{}
			for _, node := range nodes {
				refTable[node.ID] = node
			}
			resolve := func(ref *reflection.RunType) *reflection.RunType { return refTable[ref.ID] }
			nonData := reflection.ValueNonData(root, resolve)
			out, _ := renderWithDiag(t, protocol.Dump{RunTypes: nodes}, spec.Key, "root")
			throwsInternal := strings.Contains(out, "'["+diagnostics.CodeUnsupportedLeafNoCode+"] ")
			// A mock writes a member inside its owner, so a member alone has no code; every type a user can write has a mock
			// function (mock_demand_test.go).
			if throwsInternal && spec.Key != "mock" {
				t.Errorf("[%s] %s falls to %s: the family has no code for it", spec.Key, name, diagnostics.CodeUnsupportedLeafNoCode)
			}
			if noRootCodes[spec.Key] || nonData == reflection.Data || ownNonDataRule(spec.Emitter, nonData) {
				continue
			}
			code := spec.Emitter.DiagCodeForLeaf(root, resolve)
			if code == "" {
				t.Errorf("[%s] %s is non-data (class %d) and the family has no root code for it", spec.Key, name, nonData)
				continue
			}
			if !strings.Contains(out, "'["+code+"] ") {
				t.Errorf("[%s] %s is non-data (class %d) and must throw with %s; got:\n%s", spec.Key, name, nonData, code, out)
			}
		}
	}
}
