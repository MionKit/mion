package testfixtures

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestWithoutSourceCondition_DropsConditionsOnly(t *testing.T) {
	manifest := `{"name":"x","scriptc":{"source":true},"imports":{"#a":{"source":"./src/a.ts","default":"./dist/a.js"}},
"exports":{".":{"source":"./src/index.ts","scriptc":"./src/index.ts","types":{"scriptc":"./src/index.ts","default":"./dist/index.d.ts"},"default":"./dist/index.js"}}}`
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
"exports":{".":{"scriptc":"./src/index.ts","types":{"scriptc":"./src/index.ts","default":"./dist/index.d.ts"},"default":"./dist/index.js"}}}`), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %s", stripped)
	}
}

func TestShippedMarkerPackage_ShipsDistAndSource(t *testing.T) {
	files, err := ShippedMarkerPackage()
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"dist/index.js", "dist/index.d.ts", "src/index.ts", "src/runtime/index.ts"} {
		if _, ok := files[MarkerPackagePrefix+rel]; !ok {
			t.Errorf("the shipped package must carry %s", rel)
		}
	}
	for path := range files {
		if strings.HasPrefix(path, MarkerPackagePrefix+"dist/") && strings.HasSuffix(path, ".ts") && !strings.HasSuffix(path, ".d.ts") {
			t.Errorf("the dist ships no TypeScript source, got %s", path)
		}
	}
}
