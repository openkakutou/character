package character

import (
	"fmt"
	"reflect"
	"strings"
)

// A save returns the text only when reading it again gives the model that
// was asked for; otherwise it fails and says which field differs.

// readOnlyFields are the model fields the write path never writes: Parse
// derives them from other fields (an editor that changes Triggers leaves
// TriggerAll, TriggerGroups and TriggerLines stale; Written says what the file
// wrote), or the file keeps its own text for them (a sent back localcoord
// leaves the line as written, see TestSerializeDef_LocalcoordSentBackChanged_LeavesTheLineAsWritten).
var readOnlyFields = map[string]bool{
	"TriggerAll":       true,
	"TriggerGroups":    true,
	"TriggerLines":     true,
	"Written":          true,
	"LocalCoordWidth":  true,
	"LocalCoordHeight": true,
}

// checkReadBack reads saved again with read and returns an error naming the
// first field where it differs from asked.
func checkReadBack[T any](format string, saved []byte, read func([]byte) (T, error), asked T) error {
	got, err := read(saved)
	if err != nil {
		return fmt.Errorf("character: the saved %s cannot be read again: %w", format, err)
	}
	difference := firstDifference("", reflect.ValueOf(got), reflect.ValueOf(asked))
	if difference != "" {
		return fmt.Errorf("character: the saved %s does not read back as asked: %s", format, difference)
	}
	return nil
}

// firstDifference names, by its JSON path, the first field where read (what
// the saved text gives) differs from asked, with both values; "" when none.
// An empty and a nil slice or map are the same.
func firstDifference(path string, read, asked reflect.Value) string {
	if read.Kind() != asked.Kind() {
		return path
	}
	switch read.Kind() {
	case reflect.Slice, reflect.Array:
		if read.Len() != asked.Len() {
			return fmt.Sprintf("%s has %d elements, %d asked", path, read.Len(), asked.Len())
		}
		for i := 0; i < read.Len(); i++ {
			difference := firstDifference(fmt.Sprintf("%s[%d]", path, i), read.Index(i), asked.Index(i))
			if difference != "" {
				return difference
			}
		}
	case reflect.Map:
		return firstMapDifference(path, read, asked)
	case reflect.Struct:
		return firstFieldDifference(path, read, asked)
	case reflect.Pointer:
		if read.IsNil() || asked.IsNil() {
			if read.IsNil() != asked.IsNil() {
				return path
			}
			return ""
		}
		return firstDifference(path, read.Elem(), asked.Elem())
	default:
		if !reflect.DeepEqual(read.Interface(), asked.Interface()) {
			return fmt.Sprintf("%s reads %v, %v asked", path, read.Interface(), asked.Interface())
		}
	}
	return ""
}

func firstMapDifference(path string, read, asked reflect.Value) string {
	if read.Len() != asked.Len() {
		return fmt.Sprintf("%s has %d entries, %d asked", path, read.Len(), asked.Len())
	}
	iter := asked.MapRange()
	for iter.Next() {
		entry := fmt.Sprintf("%s[%v]", path, iter.Key())
		got := read.MapIndex(iter.Key())
		if !got.IsValid() {
			return entry + " is missing"
		}
		difference := firstDifference(entry, got, iter.Value())
		if difference != "" {
			return difference
		}
	}
	return ""
}

func firstFieldDifference(path string, read, asked reflect.Value) string {
	for i := 0; i < read.NumField(); i++ {
		field := read.Type().Field(i)
		name := jsonName(field)
		if name == "" || readOnlyFields[field.Name] {
			continue
		}
		fieldPath := name
		if path != "" {
			fieldPath = path + "." + name
		}
		difference := firstDifference(fieldPath, read.Field(i), asked.Field(i))
		if difference != "" {
			return difference
		}
	}
	return ""
}

// jsonName is the name of a field on the wire; "" for a field that is not on it.
func jsonName(field reflect.StructField) string {
	if !field.IsExported() {
		return ""
	}
	tag, ok := field.Tag.Lookup("json")
	if !ok {
		return field.Name
	}
	name, _, _ := strings.Cut(tag, ",")
	if name == "-" {
		return ""
	}
	if name == "" {
		return field.Name
	}
	return name
}
