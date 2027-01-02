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

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

// orderTypes is one random graph of types: unions and the interfaces they hold, which may hold the unions back.
type orderTypes struct {
	bodies map[string][]string
	unions map[string][]string
}

func (types orderTypes) names() []string {
	return append(slices.Sorted(maps.Keys(types.bodies)), slices.Sorted(maps.Keys(types.unions))...)
}

func drawOrderTypes(rng *rand.Rand, recursive bool) orderTypes {
	types := orderTypes{bodies: map[string][]string{}, unions: map[string][]string{}}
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
		var body []string
		for _, key := range []string{"a", "b", "k"} {
			if rng.Intn(3) == 0 {
				continue
			}
			child, mark := draw(i), ""
			if rng.Intn(2) == 0 || strings.HasPrefix(child, "I") || strings.HasPrefix(child, "U") {
				mark = "?"
			}
			body = append(body, key+mark+": "+child+"; ")
		}
		types.bodies[fmt.Sprintf("I%d", i)] = body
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
// shuffleKeys shuffles the keys of every interface too.
// Every type is named Item: TypeScript tells interfaces apart by load order, and a function carries the name its type was first seen by.
func (types orderTypes) program(rng *rand.Rand, call func(string) string, shuffleKeys bool) map[string]string {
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
	shuffled := func(list []string) []string {
		list = slices.Clone(list)
		rng.Shuffle(len(list), func(i, k int) { list[i], list[k] = list[k], list[i] })
		return list
	}
	files := map[string]string{}
	for _, name := range names {
		if members, isUnion := types.unions[name]; isUnion {
			files[name+".ts"] = imports(name) + "export type Item = " + strings.Join(shuffled(members), " | ") + ";\n"
			continue
		}
		body := types.bodies[name]
		if shuffleKeys {
			body = shuffled(body)
		}
		files[name+".ts"] = imports(name) + "export interface Item {" + strings.Join(body, "") + "}\n"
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

// anyKeyOrder keeps what no written key order may change: the member orders, the compact types and the compact encoders.
// An encoder with helpers is out: they are listed in the written order.
// Discriminators are out: among equally good keys a member still takes the first written.
func (build orderBuild) anyKeyOrder() orderBuild {
	kept := orderBuild{orders: map[string]string{}, code: maps.Clone(build.code)}
	for id, order := range build.orders {
		kept.orders[id], _, _ = strings.Cut(order, ", discriminators")
	}
	maps.DeleteFunc(kept.code, func(name, code string) bool {
		if strings.HasPrefix(name, operations.PlainHash("compactForJson")+"_") {
			return slices.ContainsFunc([]string{"ctxFn", "(e1)", "getRT("}, func(helper string) bool { return strings.Contains(code, helper) })
		}
		return !strings.HasPrefix(name, constants.CompactTypeModuleDir+"/")
	})
	return kept
}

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
// The last build also writes its keys in another order, and only its compact types and encoders are compared.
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
	compared, plain, codeCompared, compactCompared := 0, 0, 0, 0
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
				shuffleKeys := index == 2
				files := types.program(rng, call, shuffleKeys)
				session := setupInlineWith(t, files, func(programOpts *program.Options, resolverOpts *resolver.Options) {
					programOpts.SingleThreaded, resolverOpts.SingleThreaded = true, true
					resolverOpts.EmitMode = constants.EmitTS
				})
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
				if shuffleKeys {
					got, want = got.anyKeyOrder(), want.anyKeyOrder()
					if withCode {
						compactCompared += len(got.code)
					}
				}
				if found := got.differs(want, withCode); found != "" {
					t.Fatalf("replay with MION_FUZZ_SEED=%d: two builds differ in %s\none build %v\nthe other %v", seed, found, first, files)
				}
			}
		})
	}
	t.Logf("%d unions, the code of %d builds, and %d compact types and encoders", compared, codeCompared, compactCompared)
	if compared < iterations || codeCompared < 2*plain || compactCompared < plain {
		t.Errorf("%d iterations: the generator writes too few", iterations)
	}
}
