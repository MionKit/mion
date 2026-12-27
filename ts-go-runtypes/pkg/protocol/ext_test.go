package protocol

import (
	"encoding/json"
	"io"
	"math"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func TestRequestExt_Decodes(t *testing.T) {
	var request Request
	if err := json.Unmarshal([]byte(`{"op":"x","files":["a.ts"],"ext":{"checkA":true,"checkB":false,"opts":{"n":1}}}`), &request); err != nil {
		t.Fatal(err)
	}
	if request.Op != "x" || string(request.Ext["opts"]) != `{"n":1}` {
		t.Fatalf("decoded = %+v", request)
	}
	if !ExtFlag("checkA")(request) || ExtFlag("checkB")(request) || ExtFlag("missing")(request) || ExtFlag("opts")(request) {
		t.Fatal("ExtFlag must be true only for a literal true")
	}
}

func TestResponseExt_MarshalsSortedUnderExt(t *testing.T) {
	raw, err := json.Marshal(Response{OK: true, Ext: map[string]any{"zeta": 1, "alpha": []string{"a"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(raw)); got != `{"ext":{"alpha":["a"],"zeta":1},"ok":true}` {
		t.Fatalf("marshalled = %s", got)
	}
	raw, _ = json.Marshal(Response{OK: true, Ext: map[string]any{}})
	if strings.Contains(string(raw), "ext") {
		t.Fatalf("an empty Ext must stay off the wire: %s", raw)
	}
}

// JSON holds no NaN or Infinity: one such enum member failed the whole answer.
func TestRunTypesJSON_EnumMembersWithNoPlainNumber(t *testing.T) {
	enum := &reflection.RunType{ID: "E", Kind: reflection.KindEnum,
		EnumVal: map[string]any{"Low": math.Inf(-1), "None": math.NaN(), "One": int64(1), "Top": math.Inf(1)},
		Values:  []any{math.Inf(-1), int64(1), math.Inf(1)}}
	const want = `"enumVal":{"Low":"-Infinity","None":"NaN","One":1,"Top":"Infinity"},"values":["-Infinity",1,"Infinity"]`
	nodes := []*reflection.RunType{enum}
	raw, err := json.Marshal(Response{OK: true, Added: nodes, RunTypes: nodes})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(raw), want) != 2 {
		t.Errorf("response = %s", raw)
	}
	if err := (Dump{RunTypes: nodes}).WriteJSON(io.Discard); err != nil {
		t.Errorf("dump: %v", err)
	}
	if enum.Values[1] != int64(1) || enum.Values[2] != math.Inf(1) {
		t.Errorf("the live node changed: %v", enum.Values)
	}
}
