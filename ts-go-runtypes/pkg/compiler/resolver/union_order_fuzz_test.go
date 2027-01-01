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

func drawOrderTypes(rng *rand.Rand) orderTypes {
	types := orderTypes{bodies: map[string]string{}, unions: map[string][]string{}}
	interfaces, unions := 2+rng.Intn(6), 1+rng.Intn(3)
	leaves := []string{"Date", "string", "number", "bigint", "boolean", "null", "'a'", "'b'", "'v9'", "'v10'", "2", "10", "-1", "string[]", "Date[]"}
	draw := func() string {
		switch pick := rng.Intn(10); {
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
			child, mark := draw(), ""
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

// program writes the same types as another build could: shuffled imports, first uses and union members, a file per type.
// Every interface is named Item: TypeScript tells those apart by load order.
func (types orderTypes) program(rng *rand.Rand, call func(string) string) map[string]string {
	names := types.names()
	imports := func(skip string) string {
		var lines strings.Builder
		for _, i := range rng.Perm(len(names)) {
			if _, isInterface := types.bodies[names[i]]; isInterface {
				fmt.Fprintf(&lines, "import type {Item as %[1]s} from './%[1]s';\n", names[i])
			} else if names[i] != skip {
				fmt.Fprintf(&lines, "import type {%[1]s} from './%[1]s';\n", names[i])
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
		files[name+".ts"] = imports(name) + "export type " + name + " = " + strings.Join(shuffled, " | ") + ";\n"
	}
	main := orderImport + imports("")
	for _, i := range rng.Perm(len(names)) {
		main += call("{held: " + names[i] + "}")
	}
	files["main.ts"] = main
	return files
}

// TestFuzz_UnionOrder: two builds of the same types give every union one order.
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
	compared := 0
	for iteration := range iterations {
		t.Run(strconv.Itoa(iteration), func(t *testing.T) {
			types, call := drawOrderTypes(rng), orderCallShapes[shapes[iteration%len(shapes)]]
			var want, first map[string]string
			for range 3 {
				files := types.program(rng, call)
				got := numbersOnly(unionOrders(t, setupInline(t, files), "main.ts"))
				if want == nil {
					want, first = got, files
					compared += len(got)
				} else if !maps.Equal(got, want) {
					t.Fatalf("replay with MION_FUZZ_SEED=%d:\n got %v\nwant %v\none build %v\nthe other %v", seed, got, want, first, files)
				}
			}
		})
	}
	if compared < iterations {
		t.Errorf("%d unions compared in %d iterations: the generator writes too few", compared, iterations)
	}
}
