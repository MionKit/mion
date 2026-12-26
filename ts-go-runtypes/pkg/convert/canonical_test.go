package convert_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/convert"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// The C6 projection's classification of reflection.RunType, shared with the
// printer-coverage tripwire (print_coverage_test.go): a COMPARED field carries
// information conversion must preserve, an EXCLUDED one is authoring trail or
// a derived pass's output (see canonical.go's header for the per-field
// reasons).
var canonicalCompared = map[string]bool{
	"ID": true, "Kind": true, "SubKind": true, "Name": true,
	"Optional": true, "Readonly": true, "NonEnumerable": true,
	"Visibility": true, "IsAbstract": true, "IsStatic": true,
	"Literal": true, "DefaultVal": true, "Flags": true, "Description": true,
	"FormatAnnotation": true, "EnumVal": true, "Values": true,
	"ClassRef": true, "Overrides": true,
	"Child": true, "Index": true, "Return": true, "IndexT": true,
	"Parameters": true, "Children": true, "Arguments": true, "TypeMeta": true,
	"SchemaChecks": true,
}

var canonicalExcluded = map[string]bool{
	"TypeName": true, "TypeArguments": true, "IsCircular": true,
	"NotSupported": true, "Family": true, "IsSafeName": true,
	"Position": true, "Extends": true, "ExtendsArguments": true,
	"Implements": true, "SafeUnionChildren": true, "UnionDiscriminators": true,
}

// Every SchemaChecks field is compared (all three are sentinel-lifted schema
// constraints — information by definition).
var canonicalChecksCompared = map[string]bool{
	"Contains": true, "PatternProps": true, "PropNames": true,
}

// Every reflection.RunType field must be CLASSIFIED by the C6 projection:
// either compared (canonical.go copies it) or excluded with a documented
// reason. A new field failing here means canonical.go needs a decision.
func TestCanonicalCoversRunType(t *testing.T) {
	runTypeStruct := reflect.TypeOf(reflection.RunType{})
	for index := 0; index < runTypeStruct.NumField(); index++ {
		fieldName := runTypeStruct.Field(index).Name
		if !canonicalCompared[fieldName] && !canonicalExcluded[fieldName] {
			t.Errorf("reflection.RunType field %q is not classified by the C6 canonical projection (canonical.go)", fieldName)
		}
		if canonicalCompared[fieldName] && canonicalExcluded[fieldName] {
			t.Errorf("reflection.RunType field %q is classified both compared and excluded", fieldName)
		}
	}
	checksStruct := reflect.TypeOf(reflection.SchemaChecks{})
	for index := 0; index < checksStruct.NumField(); index++ {
		fieldName := checksStruct.Field(index).Name
		if !canonicalChecksCompared[fieldName] {
			t.Errorf("reflection.SchemaChecks field %q is not classified by the C6 canonical projection (canonical.go)", fieldName)
		}
	}
}

var runTypePointer = reflect.TypeOf(&reflection.RunType{})

// fillChildSlots puts a node named after its field path in every child slot under value, SchemaChecks entries included.
func fillChildSlots(value reflect.Value, prefix string, filled map[string]bool) {
	for index := 0; index < value.Type().NumField(); index++ {
		field, slot := value.Type().Field(index), value.Field(index)
		name := prefix + field.Name
		node := &reflection.RunType{ID: name, Kind: reflection.KindString, Name: name}
		switch {
		case field.Type == runTypePointer:
			slot.Set(reflect.ValueOf(node))
			filled[name] = true
		case field.Type.Kind() == reflect.Slice && field.Type.Elem() == runTypePointer:
			slot.Set(reflect.ValueOf([]*reflection.RunType{node}))
			filled[name] = true
		case field.Anonymous && field.Type.Kind() == reflect.Struct:
			fillChildSlots(slot, prefix, filled)
		case field.Type.Kind() == reflect.Slice && field.Type.Elem().Kind() == reflect.Ptr && field.Type.Elem().Elem().Kind() == reflect.Struct:
			entry := reflect.New(field.Type.Elem().Elem())
			before := len(filled)
			fillChildSlots(entry.Elem(), name+".", filled)
			if len(filled) > before {
				slot.Set(reflect.Append(reflect.MakeSlice(field.Type, 0, 1), entry))
			}
		}
	}
}

// The projection copies each slot by hand, so the classification above must match what it does: every COMPARED
// child slot reaches the canonical output, no EXCLUDED one does, and the two together are exactly EachRefSlot's slots.
func TestCanonicalGraph_CopiesEveryComparedSlot(t *testing.T) {
	root := &reflection.RunType{ID: "root", Kind: reflection.KindObjectLiteral}
	filled := map[string]bool{}
	fillChildSlots(reflect.ValueOf(root).Elem(), "", filled)
	walked := map[string]bool{}
	root.EachRefSlot(func(child *reflection.RunType) { walked[child.Name] = true })
	rendered, err := convert.CanonicalGraph(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	var projected reflection.RunType
	if err := json.Unmarshal([]byte(rendered), &projected); err != nil {
		t.Fatal(err)
	}
	kept := map[string]bool{}
	projected.EachRefSlot(func(child *reflection.RunType) { kept[child.Name] = true })
	for slot := range filled {
		field, _, _ := strings.Cut(slot, ".")
		compared := canonicalCompared[field] || canonicalChecksCompared[field]
		switch {
		case !walked[slot]:
			t.Errorf("child slot %s is not walked by EachRefSlot", slot)
		case compared && !kept[slot]:
			t.Errorf("child slot %s is classified compared but the canonical projection drops it: copy it in canonical.go", slot)
		case canonicalExcluded[field] && kept[slot]:
			t.Errorf("child slot %s is classified excluded but the canonical projection keeps it", slot)
		case !compared && !canonicalExcluded[field]:
			t.Errorf("child slot %s is neither compared nor excluded", slot)
		}
	}
	for slot := range walked {
		if !filled[slot] {
			t.Errorf("EachRefSlot walks %s, which the filler did not fill", slot)
		}
	}
}
