package resolver_test

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// TestCircularFlag_EveryLoopHasOne: a loop with no type flagged circular is written inline on every path, and
// rejectCircularRefs never sees a value that goes round it.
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
		"slot two tuples narrow together": `type Min3 = number & {__rtFormatName?: 'number'; __rtFormatParams?: {min: 3}};
			type Min5 = number & {__rtFormatName?: 'number'; __rtFormatParams?: {min: 5}};
			type A = [(B | null | Min3)?] & [(B | null | Min5)?]
			interface B {next: [string, (B | null | Min3)?] & [string, (B | null | Min5)?]}`,
	} {
		t.Run(name, func(t *testing.T) {
			session := setupInline(t, map[string]string{"a.ts": `import {getRunTypeId} from '@mionjs/run-types';
			` + types + `
			declare const value: A;
			export const staticId = getRunTypeId<A>();
			export const reflectedId = getRunTypeId(value);`})
			response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeRunTypes: true})
			if response.Error != "" {
				t.Fatal(response.Error)
			}
			if len(response.Sites) != 2 || response.Sites[0].ID != response.Sites[1].ID {
				t.Errorf("the static and value-first forms must share one id: %v", response.Sites)
			}
			nodes := map[string]*reflection.RunType{}
			flagged := false
			for _, node := range response.RunTypes {
				nodes[node.ID] = node
				flagged = flagged || node.IsCircular
			}
			if !flagged {
				t.Error("no type is flagged circular")
			}
			if loop := unflaggedLoop(nodes); loop != "" {
				t.Errorf("type %s goes back to itself through no flagged type", loop)
			}
		})
	}
}

// unflaggedLoop names a type on a loop with no circular type in it, "" when every loop has one.
func unflaggedLoop(nodes map[string]*reflection.RunType) string {
	loop := ""
	for _, start := range nodes {
		reflection.WalkGraph(start, nodes, func(node *reflection.RunType) reflection.WalkAction {
			if node.IsCircular {
				return reflection.WalkSkipChildren
			}
			node.EachRefSlot(func(child *reflection.RunType) {
				if child != nil && child.ID == start.ID {
					loop = start.ID
				}
			})
			return reflection.WalkContinue
		})
	}
	return loop
}
