package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func compileParseStrategy(t *testing.T, root *reflection.RunType, refTable map[string]*reflection.RunType, emitter Emitter, prefix string) string {
	t.Helper()
	walker := NewWalker(root, prefix+root.ID, emitter)
	walker.RefTable = refTable
	walker.FamilyTag = strings.TrimSuffix(prefix, "_")
	walker.InnerPrefix = prefix
	compiled := compileText(walker)
	if compiled.unsupported {
		t.Fatalf("expected %s to be supported, got CodeNS", root.ID)
	}
	return compiled.inner.js
}

func TestParseMutate_InPlaceShapes(t *testing.T) {
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	numRT := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	dateRT := &reflection.RunType{ID: "dt", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}

	t.Run("object mutates in place without allocating clone", func(t *testing.T) {
		obj := &reflection.RunType{
			ID:   "obj",
			Kind: reflection.KindObjectLiteral,
			Children: []*reflection.RunType{
				{ID: "p1", Kind: reflection.KindPropertySignature, Name: "name", Child: strRT},
				{ID: "p2", Kind: reflection.KindPropertySignature, Name: "at", Child: dateRT},
				{ID: "p3", Kind: reflection.KindPropertySignature, Name: "opt", Optional: true, Child: numRT},
			},
		}
		code := compileParseStrategy(t, obj, nil, ParseEmitter{strategy: parseStrategyMutate}, "prm_")
		for _, want := range []string{
			"typeof v === 'object'",
			"if (typeof el0 !== 'string') throw utl.invalid('string',",
			"if (typeof el1 !== 'string') throw utl.invalid('string',",
			"v['at'] = el1;",
			"if (v['opt'] !== undefined)",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want parseMutate object to contain %q, got:\n%s", want, code)
			}
		}
		if strings.Contains(code, "= {};") {
			t.Errorf("parseMutate object must not allocate a clone object, got:\n%s", code)
		}
	})

	t.Run("parseMutateStrict rejects unknown keys in place", func(t *testing.T) {
		obj := &reflection.RunType{
			ID:   "objStrict",
			Kind: reflection.KindObjectLiteral,
			Children: []*reflection.RunType{
				{ID: "p1", Kind: reflection.KindPropertySignature, Name: "a", Child: numRT},
			},
		}
		code := compileParseStrategy(t, obj, nil, ParseEmitter{strategy: parseStrategyMutate, keyCheck: keyCheckAll}, "prmt_")
		if !strings.Contains(code, "throw utl.invalid('never',") {
			t.Errorf("want parseMutateStrict to reject unknown keys, got:\n%s", code)
		}
		if strings.Contains(code, "= {};") {
			t.Errorf("parseMutateStrict must not allocate a clone object, got:\n%s", code)
		}
	})

	t.Run("array mutates in place without new Array", func(t *testing.T) {
		arr := &reflection.RunType{ID: "arr", Kind: reflection.KindArray, Child: dateRT}
		code := compileParseStrategy(t, arr, nil, ParseEmitter{strategy: parseStrategyMutate}, "prm_")
		for _, want := range []string{
			"if (!Array.isArray(v)) throw utl.invalid('array',",
			"v[i0] = el0;",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want parseMutate array to contain %q, got:\n%s", want, code)
			}
		}
		if strings.Contains(code, "new Array") {
			t.Errorf("parseMutate array must not allocate new Array, got:\n%s", code)
		}
	})

	t.Run("tuple mutates in place without new Array", func(t *testing.T) {
		p0, p1 := 0, 1
		tup := &reflection.RunType{
			ID:   "tup",
			Kind: reflection.KindTuple,
			Children: []*reflection.RunType{
				{ID: "m0", Kind: reflection.KindTupleMember, Position: &p0, Child: strRT},
				{ID: "m1", Kind: reflection.KindTupleMember, Position: &p1, Child: dateRT},
			},
		}
		code := compileParseStrategy(t, tup, nil, ParseEmitter{strategy: parseStrategyMutate}, "prm_")
		for _, want := range []string{
			"if (!Array.isArray(v)) throw utl.invalid('array',",
			"v[1] = el1;",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want parseMutate tuple to contain %q, got:\n%s", want, code)
			}
		}
		if strings.Contains(code, "new Array") {
			t.Errorf("parseMutate tuple must not allocate new Array, got:\n%s", code)
		}
	})

	t.Run("non-discriminated union probes non-last arm with parseClone before mutating", func(t *testing.T) {
		armA := &reflection.RunType{
			ID:   "armA",
			Kind: reflection.KindObjectLiteral,
			Children: []*reflection.RunType{
				{ID: "a1", Kind: reflection.KindPropertySignature, Name: "at", Child: dateRT},
				{ID: "a2", Kind: reflection.KindPropertySignature, Name: "val", Child: numRT},
			},
		}
		armB := &reflection.RunType{
			ID:   "armB",
			Kind: reflection.KindObjectLiteral,
			Children: []*reflection.RunType{
				{ID: "b1", Kind: reflection.KindPropertySignature, Name: "at", Child: dateRT},
				{ID: "b2", Kind: reflection.KindPropertySignature, Name: "val", Child: strRT},
			},
		}
		unionRT := &reflection.RunType{
			ID:       "uMut",
			Kind:     reflection.KindUnion,
			Children: []*reflection.RunType{armA, armB},
		}
		refTable := map[string]*reflection.RunType{"armA": armA, "armB": armB, "uMut": unionRT}
		code := compileParseStrategy(t, unionRT, refTable, ParseEmitter{strategy: parseStrategyMutate}, "prm_")
		if !strings.Contains(code, "_armA?.fn(") {
			t.Errorf("want non-last mutate union arm to probe via parseClone, got:\n%s", code)
		}
		if strings.Contains(code, "_armB?.fn(") {
			t.Errorf("last mutate union arm needs no probe, got:\n%s", code)
		}
	})

	t.Run("parseMutateUnionKeys checks member keys before mutating non-last union arm", func(t *testing.T) {
		armSub := &reflection.RunType{
			ID:   "armSub",
			Kind: reflection.KindObjectLiteral,
			Children: []*reflection.RunType{
				{ID: "s1", Kind: reflection.KindPropertySignature, Name: "at", Child: dateRT},
				{ID: "s2", Kind: reflection.KindPropertySignature, Name: "a", Child: numRT},
			},
		}
		armSup := &reflection.RunType{
			ID:   "armSup",
			Kind: reflection.KindObjectLiteral,
			Children: []*reflection.RunType{
				{ID: "p1", Kind: reflection.KindPropertySignature, Name: "at", Child: dateRT},
				{ID: "p2", Kind: reflection.KindPropertySignature, Name: "a", Child: numRT},
				{ID: "p3", Kind: reflection.KindPropertySignature, Name: "b", Child: strRT},
			},
		}
		unionRT := &reflection.RunType{
			ID:       "uMutKeys",
			Kind:     reflection.KindUnion,
			Children: []*reflection.RunType{armSub, armSup},
		}
		refTable := map[string]*reflection.RunType{"armSub": armSub, "armSup": armSup, "uMutKeys": unionRT}
		code := compileParseStrategy(t, unionRT, refTable, ParseEmitter{strategy: parseStrategyMutate, keyCheck: keyCheckUnionMembers}, "prmk_")
		probeIdx := strings.Index(code, "_armSub?.fn(")
		// The merged object is written bare, so the key check reports at the union's own path.
		keyCheckIdx := strings.Index(code, "throw utl.invalid('union','$',")
		mutateIdx := strings.Index(code, "['at'] = ")
		if probeIdx < 0 || keyCheckIdx < 0 || mutateIdx < 0 {
			t.Fatalf("expected probe, member-key check, and in-place mutation in:\n%s", code)
		}
		if !(probeIdx < keyCheckIdx && keyCheckIdx < mutateIdx) {
			t.Errorf("member-key check must run after probe and before in-place mutation (probe=%d keyCheck=%d mutate=%d):\n%s", probeIdx, keyCheckIdx, mutateIdx, code)
		}
	})

	t.Run("mutate union skips parseClone probe for non-mutating atomic arms but probes array arms", func(t *testing.T) {
		scalarUnion := &reflection.RunType{
			ID:       "uScalar",
			Kind:     reflection.KindUnion,
			Children: []*reflection.RunType{numRT, strRT},
		}
		scalarCode := compileParseStrategy(t, scalarUnion, map[string]*reflection.RunType{"num": numRT, "str": strRT, "uScalar": scalarUnion}, ParseEmitter{strategy: parseStrategyMutate}, "prm_")
		if strings.Contains(scalarCode, "_num?.fn(") {
			t.Errorf("non-mutating number arm should not emit parseClone probe, got:\n%s", scalarCode)
		}

		strArr := &reflection.RunType{ID: "strArr", Kind: reflection.KindArray, Child: strRT}
		arrUnion := &reflection.RunType{
			ID:       "uArr",
			Kind:     reflection.KindUnion,
			Children: []*reflection.RunType{strArr, strRT},
		}
		arrCode := compileParseStrategy(t, arrUnion, map[string]*reflection.RunType{"strArr": strArr, "str": strRT, "uArr": arrUnion}, ParseEmitter{strategy: parseStrategyMutate}, "prm_")
		if !strings.Contains(arrCode, "_strArr?.fn(") {
			t.Errorf("mutating string[] arm must probe via parseClone before mutating, got:\n%s", arrCode)
		}
	})
}

func TestParseCompact_PositionalShapes(t *testing.T) {
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	numRT := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	dateRT := &reflection.RunType{ID: "dt", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}

	t.Run("object checks exact positional length and rebuilds keyed object with optional absent marker", func(t *testing.T) {
		obj := &reflection.RunType{
			ID:   "cObj",
			Kind: reflection.KindObjectLiteral,
			Children: []*reflection.RunType{
				{ID: "p1", Kind: reflection.KindPropertySignature, Name: "name", Child: strRT},
				{ID: "p2", Kind: reflection.KindPropertySignature, Name: "at", Child: dateRT},
				{ID: "p3", Kind: reflection.KindPropertySignature, Name: "note", Optional: true, Child: strRT},
			},
		}
		code := compileParseStrategy(t, obj, nil, ParseEmitter{strategy: parseStrategyCompact}, "prc_")
		for _, want := range []string{
			"if (!Array.isArray(v) || v.length !== 3) throw utl.invalid('object',",
			"v[0]",
			"v[1]",
			"const r0 = {'name':el0,'at':el1};",
			"v[2]",
			"el2 !== 0 && el2 !== undefined",
			"r0['note'] = el2;",
			"v = r0;",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want parseCompact object to contain %q, got:\n%s", want, code)
			}
		}
	})

	t.Run("discriminated compact union uses positional merged array and parseCompactUnionKeys checks member keys", func(t *testing.T) {
		litA := &reflection.RunType{ID: "litA", Kind: reflection.KindLiteral, Literal: "a"}
		litB := &reflection.RunType{ID: "litB", Kind: reflection.KindLiteral, Literal: "b"}
		armA := &reflection.RunType{
			ID:   "cArmA",
			Kind: reflection.KindObjectLiteral,
			Children: []*reflection.RunType{
				{ID: "kA", Kind: reflection.KindPropertySignature, Name: "kind", Child: litA},
				{ID: "xA", Kind: reflection.KindPropertySignature, Name: "x", Child: numRT},
			},
		}
		armB := &reflection.RunType{
			ID:   "cArmB",
			Kind: reflection.KindObjectLiteral,
			Children: []*reflection.RunType{
				{ID: "kB", Kind: reflection.KindPropertySignature, Name: "kind", Child: litB},
				{ID: "yB", Kind: reflection.KindPropertySignature, Name: "y", Child: strRT},
			},
		}
		unionRT := &reflection.RunType{
			ID:       "cUnion",
			Kind:     reflection.KindUnion,
			Children: []*reflection.RunType{armA, armB},
		}
		refTable := map[string]*reflection.RunType{"cArmA": armA, "cArmB": armB, "cUnion": unionRT}

		plainCode := compileParseStrategy(t, unionRT, refTable, ParseEmitter{strategy: parseStrategyCompact}, "prc_")
		for _, want := range []string{
			"if (!Array.isArray(v) || v.length !== 3) throw utl.invalid('union',",
			"switch (",
			"case 'a':",
			"case 'b':",
		} {
			if !strings.Contains(plainCode, want) {
				t.Errorf("want parseCompact discriminated union to contain %q, got:\n%s", want, plainCode)
			}
		}

		unionKeysCode := compileParseStrategy(t, unionRT, refTable, ParseEmitter{strategy: parseStrategyCompact, keyCheck: keyCheckUnionMembers}, "prck_")
		if !strings.Contains(unionKeysCode, "throw utl.invalid('union',") {
			t.Errorf("want parseCompactUnionKeys to emit member key check, got:\n%s", unionKeysCode)
		}
	})

	t.Run("recursive compact object emits positional circular skeleton edge", func(t *testing.T) {
		nodeRef := &reflection.RunType{ID: "cNode", Kind: reflection.KindRef}
		nodeRT := &reflection.RunType{
			ID:         "cNode",
			Kind:       reflection.KindObjectLiteral,
			IsCircular: true,
			Children: []*reflection.RunType{
				{ID: "val", Kind: reflection.KindPropertySignature, Name: "val", Child: numRT},
				{ID: "next", Kind: reflection.KindPropertySignature, Name: "next", Optional: true, Child: nodeRef},
			},
		}
		refTable := map[string]*reflection.RunType{"cNode": nodeRT}
		skel := buildCircularSkeleton(nodeRT, refTable, true, true)
		if skel == nil {
			t.Fatal("expected non-nil compact wire circular skeleton")
		}
		lit := skel.JSLiteral()
		if !strings.Contains(lit, `['a']`) {
			t.Errorf("expected compact wire circular skeleton to include positional array edge ['a'], got %s", lit)
		}
	})
}
