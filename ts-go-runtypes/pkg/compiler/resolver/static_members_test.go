package resolver_test

import (
	"maps"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

const staticMembersHead = `import {getRunTypeId} from '@mionjs/run-types';
export class Counter {
  static total = 0;
  static label = 'c';
  static step = 1;
  a = 'x';
}
`

// A class's static members sit in a map: each scan must still give them the same ids, so the same modules.
func checkStaticMembersStable(t *testing.T, source string) {
	t.Helper()
	first := scanWith(t, source, constants.EmitBoth).EntryModules
	if len(first) == 0 {
		t.Fatal("no modules written")
	}
	for range 12 {
		if again := scanWith(t, source, constants.EmitBoth).EntryModules; !maps.Equal(first, again) {
			t.Fatalf("two scans of one source wrote different modules:\n%v\n%v", first, again)
		}
	}
}

func TestStaticMembers_StableIds_Static(t *testing.T) {
	checkStaticMembersStable(t, staticMembersHead+"export const id = getRunTypeId<Counter>();\n")
}

func TestStaticMembers_StableIds_Value(t *testing.T) {
	checkStaticMembersStable(t, staticMembersHead+"const counter = new Counter();\nexport const id = getRunTypeId(counter);\n")
}
