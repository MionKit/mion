package testfixtures

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestWithoutSourceCondition_DropsConditionsOnly(t *testing.T) {
	manifest := `{"name":"x","scriptc":{"source":true},"imports":{"#a":{"source":"./src/a.ts","default":"./dist/a.js"}},
"exports":{".":{"source":"./src/index.ts","types":{"scriptc":"./dist/index.ts","default":"./dist/types/index.d.ts"},"default":"./dist/index.js"}}}`
	stripped, err := withoutSourceCondition([]byte(manifest))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(stripped), &got); err != nil {
		t.Fatal(err)
	}
	var want map[string]any
	if err := json.Unmarshal([]byte(`{"name":"x","scriptc":{"source":true},"imports":{"#a":{"default":"./dist/a.js"}},
"exports":{".":{"types":{"scriptc":"./dist/index.ts","default":"./dist/types/index.d.ts"},"default":"./dist/index.js"}}}`), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %s", stripped)
	}
}

func TestShippedMarkerPackage_ShipsTypeScriptBesideEachJs(t *testing.T) {
	files, err := ShippedMarkerPackage()
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"dist/index.js", "dist/index.ts", "dist/types/index.d.ts", "dist/runtime/index.ts"} {
		if _, ok := files[MarkerPackagePrefix+rel]; !ok {
			t.Errorf("the shipped package must carry %s", rel)
		}
	}
	if _, ok := files[MarkerPackagePrefix+"dist/index.d.ts"]; ok {
		t.Error("no declaration may sit beside a shipped .ts: a .d.ts import of ./x.js would resolve to x.ts")
	}
}
