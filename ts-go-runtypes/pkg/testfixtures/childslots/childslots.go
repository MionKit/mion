// Package childslots fills every child slot of a RunType through reflect, for the slot-coverage gates.
package childslots

import (
	"reflect"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

var runTypePointer = reflect.TypeOf(&reflection.RunType{})

// Fill sets every *RunType field under value to node(path), every []*RunType field to a one-element slice of it, and
// recurses into embedded structs and slices of struct pointers (the SchemaChecks entries). filled gets each path.
func Fill(value reflect.Value, prefix string, filled map[string]bool, node func(path string) *reflection.RunType) {
	for index := 0; index < value.Type().NumField(); index++ {
		field, slot := value.Type().Field(index), value.Field(index)
		name := prefix + field.Name
		switch {
		case field.Type == runTypePointer:
			slot.Set(reflect.ValueOf(node(name)))
			filled[name] = true
		case field.Type.Kind() == reflect.Slice && field.Type.Elem() == runTypePointer:
			slot.Set(reflect.ValueOf([]*reflection.RunType{node(name)}))
			filled[name] = true
		case field.Anonymous && field.Type.Kind() == reflect.Struct:
			Fill(slot, prefix, filled, node)
		case field.Type.Kind() == reflect.Slice && field.Type.Elem().Kind() == reflect.Ptr && field.Type.Elem().Elem().Kind() == reflect.Struct:
			entry := reflect.New(field.Type.Elem().Elem())
			before := len(filled)
			Fill(entry.Elem(), name+".", filled, node)
			if len(filled) > before {
				slot.Set(reflect.Append(reflect.MakeSlice(field.Type, 0, 1), entry))
			}
		}
	}
}
