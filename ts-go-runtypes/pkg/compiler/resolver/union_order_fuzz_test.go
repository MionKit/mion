package resolver_test

import (
	"fmt"
	"maps"
	"math/rand"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

// orderTypes is one random graph of types: unions and the interfaces they hold, which may hold the unions back.
type orderTypes struct {
	bodies map[string]string
	unions map[string][]string
}

func (types orderTypes) names() []string {
	return append(slices.Sorted(maps.Keys(types.bodies)), slices.Sorted(maps.Keys(types.unions))...)
}

func drawOrderTypes(rng *rand.Rand, recursive bool) orderTypes {
	types := orderTypes{bodies: map[string]string{}, unions: map[string][]string{}}
	interfaces, unions := 2+rng.Intn(6), 1+rng.Intn(3)
	leaves := []string{"Date", "string", "number", "bigint", "boolean", "null", "'a'", "'b'", "'v9'", "'v10'", "2", "10", "-1", "string[]", "Date[]"}
	draw := func(index int) string {
		switch pick := rng.Intn(10); {
		case !recursive && pick < 3 && index > 0:
			return fmt.Sprintf("I%d", rng.Intn(index))
		case !recursive:
			return leaves[rng.Intn(len(leaves))]
		case pick < 2:
			return fmt.Sprintf("U%d", rng.Intn(unions))
		case pick < 3:
			return fmt.Sprintf("U%d[]", rng.Intn(unions))
		case pick < 4:
			return fmt.Sprintf("I%d", rng.Intn(interfaces))
		default:
			return leaves[rng.Intn(len(leaves))]
		}
	}
	for i := range interfaces {
		// One fixed key order: a type's compact slots still follow the key order of the first type of its shape.
		var body strings.Builder
		for _, key := range []string{"a", "b", "k"} {
			if rng.Intn(3) == 0 {
				continue
			}
			child, mark := draw(i), ""
			if rng.Intn(2) == 0 || strings.HasPrefix(child, "I") || strings.HasPrefix(child, "U") {
				mark = "?"
			}
			fmt.Fprintf(&body, "%s%s: %s; ", key, mark, child)
		}
		types.bodies[fmt.Sprintf("I%d", i)] = body.String()
	}
	for i := range unions {
		members := []string{fmt.Sprintf("I%d", rng.Intn(interfaces))}
		for range 1 + rng.Intn(4) {
			switch rng.Intn(4) {
			case 0:
				members = append(members, leaves[rng.Intn(len(leaves))])
			case 1:
				members = append(members, fmt.Sprintf("I%d[]", rng.Intn(interfaces)))
			default:
				members = append(members, fmt.Sprintf("I%d", rng.Intn(interfaces)))
			}
		}
		types.unions[fmt.Sprintf("U%d", i)] = members
	}
	return types
}

// program writes the types as another build could: imports, first uses and union members shuffled, a file per type.
// Every type is named Item: TypeScript tells interfaces apart by load order, and a function carries the name its type was first seen by.
func (types orderTypes) program(rng *rand.Rand, call func(string) string) map[string]string {
	names := types.names()
	imports := func(skip string) string {
		var lines strings.Builder
		for _, i := range rng.Perm(len(names)) {
			// An alias may not import itself, an interface holds itself by this name.
			if _, isInterface := types.bodies[names[i]]; isInterface || names[i] != skip {
				fmt.Fprintf(&lines, "import type {Item as %[1]s} from './%[1]s';\n", names[i])
			}
		}
		return lines.String()
	}
	files := map[string]string{}
	for name, body := range types.bodies {
		files[name+".ts"] = imports(name) + "export interface Item {" + body + "}\n"
	}
	for name, members := range types.unions {
		shuffled := slices.Clone(members)
		rng.Shuffle(len(shuffled), func(i, k int) { shuffled[i], shuffled[k] = shuffled[k], shuffled[i] })
		files[name+".ts"] = imports(name) + "export type Item = " + strings.Join(shuffled, " | ") + ";\n"
	}
	main := "import {getRunTypeId, createJsonEncoderFn, createJsonDecoderFn, createMockDataFn, createValidateFn} from '@mionjs/run-types';\n" + imports("")
	for _, i := range rng.Perm(len(names)) {
		held := "{held: " + names[i] + "}"
		main += call(held)
		for _, create := range []string{"createJsonEncoderFn", "createJsonDecoderFn", "createMockDataFn", "createValidateFn"} {
			main += create + "<" + held + ">();\n"
		}
		main += "createJsonEncoderFn<" + held + ">(undefined, {strategy: 'compact'});\n"
	}
	files["main.ts"] = main
	return files
}

// orderBuild is what a build makes of an orderTypes program.
type orderBuild struct{ orders, code map[string]string }

// differs names what the two builds disagree on, "" for nothing. Code is compared on request.
func (build orderBuild) differs(other orderBuild, withCode bool) string {
	if !maps.Equal(build.orders, other.orders) {
		return fmt.Sprintf("the orders:\n%v\n%v", build.orders, other.orders)
	}
	if !withCode {
		return ""
	}
	for _, key := range slices.Sorted(maps.Keys(build.code)) {
		if build.code[key] != other.code[key] {
			return fmt.Sprintf("module %s:\n%s\n%s", key, build.code[key], other.code[key])
		}
	}
	if len(build.code) != len(other.code) {
		return fmt.Sprintf("the modules: %d and %d", len(build.code), len(other.code))
	}
	return ""
}

func TestFuzz_UnionOrderOracleFires(t *testing.T) {
	build := func(order string, modules ...string) orderBuild {
		made := orderBuild{orders: map[string]string{"union": order}, code: map[string]string{}}
		for _, module := range modules {
			made.code[module] = module[:1]
		}
		return made
	}
	clean := build("a b", "m1", "m2")
	changed := build("a b", "m1", "m2")
	changed.code["m2"] = "other"
	if found := clean.differs(build("a b", "m1", "m2"), true); found != "" {
		t.Errorf("equal builds differ: %s", found)
	}
	for name, broken := range map[string]orderBuild{"swapped members": build("b a", "m1", "m2"), "changed module": changed, "dropped module": build("a b", "m1")} {
		if clean.differs(broken, true) == "" || broken.differs(clean, true) == "" {
			t.Errorf("%s: not seen", name)
		}
	}
}

// TestFuzz_UnionOrder: two builds of the same types give every union one order, and write the same code.
// Code is compared without recursive types: which of their members is marked circular still follows the first use.
func TestFuzz_UnionOrder(t *testing.T) {
	if testing.Short() {
		t.Skip("randomized sweep skipped under -short")
	}
	seed, origin, err := testfixtures.FuzzSeed("unionorder")
	if err != nil {
		t.Fatal(err)
	}
	t.Log(origin)
	iterations := 10
	if raw := os.Getenv("MION_FUZZ_ITER"); raw != "" {
		if iterations, err = strconv.Atoi(raw); err != nil || iterations < 1 {
			t.Fatalf("MION_FUZZ_ITER must be a positive count, got %q", raw)
		}
	}
	rng := rand.New(rand.NewSource(seed))
	shapes := slices.Sorted(maps.Keys(orderCallShapes))
	compared, plain, codeCompared := 0, 0, 0
	for iteration := range iterations {
		t.Run(strconv.Itoa(iteration), func(t *testing.T) {
			recursive := iteration%4 < 2
			types, call := drawOrderTypes(rng, recursive), orderCallShapes[shapes[iteration%len(shapes)]]
			if !recursive {
				plain++
			}
			var want orderBuild
			var first map[string]string
			for index := range 3 {
				files := types.program(rng, call)
				session := setupInline(t, files)
				response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"main.ts"}, IncludeEntryModules: true})
				if response.Error != "" {
					t.Fatal(response.Error)
				}
				got := orderBuild{orders: unionOrders(t, session, "main.ts"), code: response.EntryModules}
				if index == 0 {
					want, first = got, files
					compared += len(got.orders)
					continue
				}
				withCode := !slices.ContainsFunc(dump(session), func(node *reflection.RunType) bool { return node.IsCircular })
				if withCode {
					codeCompared++
				}
				if found := got.differs(want, withCode); found != "" {
					t.Fatalf("replay with MION_FUZZ_SEED=%d: two builds differ in %s\none build %v\nthe other %v", seed, found, first, files)
				}
			}
		})
	}
	t.Logf("%d unions, and the code of %d builds", compared, codeCompared)
	if compared < iterations || codeCompared < 2*plain {
		t.Errorf("%d iterations: the generator writes too few", iterations)
	}
}
