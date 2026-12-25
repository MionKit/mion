package resolver_test

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// TestCircularFlag_EveryLoopHasOne: a loop with no type flagged circular is written inline on every path, and
// rejectCircularRefs never sees a value that goes round it. Both getRunTypeId call shapes share the graph.
func TestCircularFlag_EveryLoopHasOne(t *testing.T) {
	for name, types := range map[string]string{
		"optional": `interface A {b?: B; c?: C}
			interface B {a?: A; c?: C}
			interface C {a?: A; b?: B}`,
		"nullable": `interface A {b: B | null; c: C | null}
			interface B {a: A | null; c: C | null}
			interface C {a: A | null; b: B | null}`,
		"optional and nullable": `interface A {b?: B | null; c?: C | null}
			interface B {a?: A | null; c?: C | null}
			interface C {a?: A | null; b?: B | null}`,
		"optional tuple slot": `type A = [B | null, (C | null)?]
			type B = [string, (C | null)?]
			type C = [string, (B | null)?]`,
		"merged tuples": `type A = [B] & [B | null | string]
			interface B {c?: C | null}
			interface C {tuple?: ([B | null | string] & [B | null | number]) | null}`,
	} {
		for shape, call := range map[string]string{"static": "getRunTypeId<A>()", "reflect": "getRunTypeId(value)"} {
			session := setupInline(t, map[string]string{"a.ts": `import {getRunTypeId} from '@mionjs/run-types';
			` + types + `
			declare const value: A;
			export const id = ` + call + `;`})
			response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeRunTypes: true})
			if response.Error != "" {
				t.Fatalf("%s, %s: %s", name, shape, response.Error)
			}
			nodes := map[string]*reflection.RunType{}
			flagged := false
			for _, node := range response.RunTypes {
				nodes[node.ID] = node
				flagged = flagged || node.IsCircular
			}
			if !flagged {
				t.Errorf("%s, %s: no type is flagged circular", name, shape)
			}
			if loop := unflaggedLoop(nodes); loop != "" {
				t.Errorf("%s, %s: type %s goes back to itself through no flagged type", name, shape, loop)
			}
		}
	}
}

// unflaggedLoop names a type on a loop with no circular type in it, "" when every loop has one.
func unflaggedLoop(nodes map[string]*reflection.RunType) string {
	const open, closed = 1, 2
	state := map[*reflection.RunType]int{}
	loop := ""
	var visit func(node *reflection.RunType)
	visit = func(node *reflection.RunType) {
		if node != nil && node.Kind == reflection.KindRef {
			node = nodes[node.ID]
		}
		if node == nil || node.IsCircular || state[node] == closed || loop != "" {
			return
		}
		if state[node] == open {
			loop = node.ID
			return
		}
		state[node] = open
		node.EachRefSlot(visit)
		state[node] = closed
	}
	for _, node := range nodes {
		visit(node)
	}
	return loop
}
