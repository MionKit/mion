package resolver_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

// repeated_types_id_test.go covers the ids of types that use the same type more than once at every level: past a length
// an id is a digest, and it must still follow the shape alone.

// chainedInterfaces declares <prefix>0..<prefix><depth>, each holding the one below twice. leaf is the body of the first.
func chainedInterfaces(prefix string, depth int, leaf string) string {
	var source strings.Builder
	fmt.Fprintf(&source, "interface %s0 {%s}\n", prefix, leaf)
	for level := 1; level <= depth; level++ {
		fmt.Fprintf(&source, "interface %[1]s%[2]d {a%[2]d: %[1]s%[3]d; b%[2]d: %[1]s%[3]d}\n", prefix, level, level-1)
	}
	return source.String()
}

// linkedInterfaces declares <prefix>1..<prefix><count>, each holding every other one. last is the last one's own field.
func linkedInterfaces(prefix string, count int, last string) []string {
	return testfixtures.LinkedInterfaces(prefix, count, "r%[1]d?: "+prefix+"%[1]d", func(self int) string {
		if self == count {
			return last
		}
		return fmt.Sprintf("n%d: string", self)
	})
}

// repeatedIDs scans one call per type name, in the order given, and returns the ids in that order.
func repeatedIDs(t *testing.T, declares string, typeNames ...string) []string {
	t.Helper()
	var calls strings.Builder
	for index, typeName := range typeNames {
		fmt.Fprintf(&calls, "declare const value%[1]d: %[2]s;\ngetRunTypeId<%[2]s>();\ngetRunTypeId(value%[1]d);\n", index, typeName)
	}
	session := setupInline(t, map[string]string{"test.ts": "import {getRunTypeId} from '@mionjs/run-types';\n" + declares + calls.String()})
	sites := scanSiteIDs(t, session)
	if len(sites) != 2*len(typeNames) {
		t.Fatalf("want %d sites, got %d", 2*len(typeNames), len(sites))
	}
	ids := make([]string, len(typeNames))
	for index := range typeNames {
		ids[index] = sites[2*index]
		if sites[2*index+1] != ids[index] {
			t.Errorf("%s: static id %q, value-first id %q", typeNames[index], ids[index], sites[2*index+1])
		}
	}
	return ids
}

// linkedTwins declares the same shapes as linkedInterfaces("M", …), as N1..N<count> and in reverse order.
func linkedTwins(count int, last string) string {
	declarations := linkedInterfaces("N", count, last)
	slices.Reverse(declarations)
	return strings.Join(declarations, "")
}

// A chain of 24 is past the length a type id is kept in full, a chain of 3 is not.
func TestRepeatedTypes_ChainIDsFollowTheShape(t *testing.T) {
	for _, depth := range []int{3, 24} {
		t.Run(fmt.Sprint(depth), func(t *testing.T) {
			declares := chainedInterfaces("L", depth, "v: number") + chainedInterfaces("Twin", depth, "v: number") +
				chainedInterfaces("Other", depth, "v: string")
			ids := repeatedIDs(t, declares, fmt.Sprintf("L%d", depth), fmt.Sprintf("Twin%d", depth), fmt.Sprintf("Other%d", depth))
			if ids[0] != ids[1] {
				t.Errorf("two spellings of one shape must share an id: %q, %q", ids[0], ids[1])
			}
			if ids[0] == ids[2] {
				t.Errorf("one different field at the end of the chain must give another id, both are %q", ids[0])
			}
		})
	}
}

// 3 linked interfaces are spelled out in their id, 12 are past that limit.
func TestRepeatedTypes_LinkedIDsFollowTheShape(t *testing.T) {
	for _, count := range []int{3, 12} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			source := strings.Join(linkedInterfaces("M", count, "last: string"), "")
			names, reversed, twins := make([]string, count), make([]string, count), make([]string, count)
			for index := range count {
				names[index] = fmt.Sprintf("M%d", index+1)
				reversed[count-1-index] = names[index]
				twins[index] = fmt.Sprintf("N%d", index+1)
			}
			ids := repeatedIDs(t, source, names...)
			for index, id := range ids {
				if first := slices.Index(ids, id); first != index {
					t.Errorf("%s and %s have different shapes and share the id %q", names[first], names[index], id)
				}
			}
			fromTheEnd := repeatedIDs(t, source, reversed...)
			slices.Reverse(fromTheEnd)
			if !slices.Equal(ids, fromTheEnd) {
				t.Errorf("ids must not depend on the interface read first:\n%v\n%v", ids, fromTheEnd)
			}
			if twinIDs := repeatedIDs(t, source+linkedTwins(count, "last: string"), append(twins, names...)...); !slices.Equal(twinIDs, append(slices.Clone(ids), ids...)) {
				t.Errorf("two spellings of one shape must share ids:\n%v\n%v", ids, twinIDs)
			}
			for _, last := range []string{"last: number", "last?: string", "readonly last: string"} {
				changed := repeatedIDs(t, strings.Join(linkedInterfaces("M", count, last), ""), names...)
				for index := range ids {
					if ids[index] == changed[index] {
						t.Errorf("%s: `%s` in M%d must give another id, both are %q", names[index], last, count, ids[index])
					}
				}
			}
		})
	}
}

// An override of one interface changes the id of every interface that reaches it, in a group of any size.
func TestRepeatedTypes_OverrideInsideALinkedGroup(t *testing.T) {
	for _, count := range []int{3, 12} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			source := strings.Join(linkedInterfaces("M", count, "last: string"), "")
			scan := func(override string) []string {
				session := setupInline(t, map[string]string{"runtypes.d.ts": overrideDTS, "call.ts": `import {createValidateFn, getRunTypeId, overrideValidate} from '@mionjs/run-types';
` + source + linkedTwins(count, "last: string") + override + `
declare const value: M1;
getRunTypeId<M1>();
getRunTypeId(value);
getRunTypeId<N1>();
getRunTypeId<M2>();
export const isM1 = createValidateFn<M1>();
`})
				resp := scanWithModules(t, session, []string{"call.ts"})
				if redirects := overrideRedirectRE.MatchString(familyEntrySources(resp, "validate")); redirects != (override != "") {
					t.Errorf("a validate module that calls the override: %v, with override %q", redirects, override)
				}
				var ids []string
				for _, site := range resp.Sites {
					if site.FnId == "" {
						ids = append(ids, site.ID)
					}
				}
				if len(ids) != 4 {
					t.Fatalf("want 4 ids, got %v", ids)
				}
				if ids[0] != ids[1] || ids[0] != ids[2] || ids[0] == ids[3] {
					t.Errorf("M1 in both forms and its twin N1 share an id, M2 has another: %v", ids)
				}
				return ids
			}
			plain := scan("")
			overridden := scan(`overrideValidate<M2>((v) => typeof v === 'object' && v !== null);`)
			if plain[0] == overridden[0] || plain[3] == overridden[3] {
				t.Errorf("the override of M2 must change the ids of M1 and M2: %v, %v", plain, overridden)
			}
		})
	}
}

// groupWithLeftAndRight adds two types to a linked group: each interface holds both, and each of the two holds them all.
func groupWithLeftAndRight(count int, left string, right string) string {
	var links strings.Builder
	for index := range count {
		fmt.Fprintf(&links, " r%[1]d?: M%[1]d;", index+1)
	}
	group := testfixtures.LinkedInterfaces("M", count, "r%[1]d?: M%[1]d", func(self int) string {
		return fmt.Sprintf("left?: Left; right?: Right; n%d: string", self)
	})
	return strings.Join(group, "") + left + links.String() + "}\n" + right + links.String() + "}\n"
}

// Two members of one linked group, each holding every interface of it, share an id only when they are the same type.
func TestRepeatedTypes_TwoLikeMembersOfALinkedGroup(t *testing.T) {
	for _, count := range []int{3, 12} {
		for _, tc := range []struct {
			name  string
			left  string
			right string
			same  bool
		}{
			{"same shape", "interface Left {own: string;", "interface Right {own: string;", true},
			{"one field name differs", "interface Left {own: string;", "interface Right {other: string;", false},
			{"classes of two names", "declare class Left {own: string;", "declare class Right {own: string;", false},
		} {
			t.Run(fmt.Sprintf("%d/%s", count, tc.name), func(t *testing.T) {
				declares := groupWithLeftAndRight(count, tc.left, tc.right)
				ids := repeatedIDs(t, declares, "Left", "Right", "M1")
				if same := ids[0] == ids[1]; same != tc.same {
					t.Errorf("want one id: %v, got %v", tc.same, ids)
				}
				if slices.Contains(ids[:2], ids[2]) {
					t.Errorf("M1 is another type and needs its own id: %v", ids)
				}
				if back := repeatedIDs(t, declares, "M1", "Right", "Left"); back[0] != ids[2] || back[1] != ids[1] || back[2] != ids[0] {
					t.Errorf("ids must not depend on the type read first:\n%v\n%v", ids, back)
				}
			})
		}
	}
}

// An override follows the shape: a member of the same shape gets it too, one that differs in a name does not.
func TestRepeatedTypes_OverrideOfOneOfTwoLikeMembers(t *testing.T) {
	for _, count := range []int{3, 12} {
		for _, tc := range []struct {
			name       string
			rightField string
			same       bool
		}{{"same shape", "own", true}, {"one field name differs", "other", false}} {
			t.Run(fmt.Sprintf("%d/%s", count, tc.name), func(t *testing.T) {
				session := setupInline(t, map[string]string{"runtypes.d.ts": overrideDTS, "call.ts": `import {createValidateFn, overrideValidate} from '@mionjs/run-types';
` + groupWithLeftAndRight(count, "interface Left {own: string;", "interface Right {"+tc.rightField+": string;") + `
overrideValidate<Left>((v) => typeof v === 'object' && v !== null);
declare const left: Left;
declare const right: Right;
export const isLeft = createValidateFn<Left>();
export const isLeftValue = createValidateFn(left);
export const isRight = createValidateFn<Right>();
export const isRightValue = createValidateFn(right);
`})
				resp := scanWithModules(t, session, []string{"call.ts"})
				if len(resp.Sites) != 5 {
					t.Fatalf("want 5 sites, got %v", resp.Sites)
				}
				left, right := resp.Sites[1], resp.Sites[3]
				if left.ID != resp.Sites[2].ID || right.ID != resp.Sites[4].ID {
					t.Errorf("the static and value-first forms must share an id: %v", resp.Sites)
				}
				if (left.ID == right.ID) != tc.same {
					t.Errorf("want one id: %v, got %q and %q", tc.same, left.ID, right.ID)
				}
				if !overrideRedirectRE.MatchString(resp.EntryModules[left.FnId+"_"+left.ID]) {
					t.Errorf("Left must call its override")
				}
				if overridden := overrideRedirectRE.MatchString(resp.EntryModules[right.FnId+"_"+right.ID]); overridden != tc.same {
					t.Errorf("Right calls the override of Left: %v, want %v", overridden, tc.same)
				}
			})
		}
	}
}

// The id of L24 is past the length kept in full, the id of L0 is not: an override of either one still finds its type.
func TestRepeatedTypes_OverrideInAChain(t *testing.T) {
	scan := func(override string) (ids []string, redirects bool) {
		session := setupInline(t, map[string]string{"runtypes.d.ts": overrideDTS, "call.ts": `import {createValidateFn, overrideValidate} from '@mionjs/run-types';
` + chainedInterfaces("L", 24, "v: number") + override + `
declare const value: L24;
export const isL24 = createValidateFn<L24>();
export const isL24Value = createValidateFn(value);
`})
		resp := scanWithModules(t, session, []string{"call.ts"})
		// The override call is a site too, the first one.
		for _, site := range resp.Sites[len(resp.Sites)-2:] {
			ids = append(ids, site.ID)
		}
		return ids, overrideRedirectRE.MatchString(familyEntrySources(resp, "validate"))
	}
	plain, _ := scan("")
	for _, typeName := range []string{"L0", "L24"} {
		ids, redirects := scan("overrideValidate<" + typeName + ">((v) => typeof v === 'object' && v !== null);")
		if ids[0] != ids[1] || ids[0] == plain[0] {
			t.Errorf("the override of %s must change the id of L24 in both forms: %v, %v", typeName, plain, ids)
		}
		if !redirects {
			t.Errorf("no validate module calls the override of %s", typeName)
		}
	}
}
