package character

import (
	"reflect"
	"testing"

	"github.com/openkakutou/character/def"
)

// Every field of def.CharacterInfo that Character repeats under the same name and type reaches it
// through characterOf: Load, LoadFS and LoadBytes share it, so a field added to one path cannot be
// left at zero in another (backlog item 090, the drift of item 038).
func TestCharacterOf_CarriesEveryInfoFieldCharacterRepeats(t *testing.T) {
	info := def.CharacterInfo{}
	iv := reflect.ValueOf(&info).Elem()
	for i := 0; i < iv.NumField(); i++ {
		switch f := iv.Field(i); f.Kind() {
		case reflect.String:
			f.SetString("x-" + iv.Type().Field(i).Name)
		case reflect.Int:
			f.SetInt(int64(i + 1))
		case reflect.Slice:
			switch f.Type().Elem().Kind() {
			case reflect.String:
				f.Set(reflect.ValueOf([]string{"a-" + iv.Type().Field(i).Name}))
			case reflect.Int:
				f.Set(reflect.ValueOf([]int{i + 1}))
			}
		case reflect.Map:
			f.Set(reflect.ValueOf(map[string]int{"a": i + 1}))
		}
	}
	c := characterOf(info)
	cv := reflect.ValueOf(c).Elem()
	matched := 0
	for i := 0; i < iv.NumField(); i++ {
		name := iv.Type().Field(i).Name
		got := cv.FieldByName(name)
		if !got.IsValid() || got.Type() != iv.Field(i).Type() {
			continue
		}
		matched++
		if !reflect.DeepEqual(got.Interface(), iv.Field(i).Interface()) {
			t.Errorf("Character.%s = %v, the .def says %v", name, got.Interface(), iv.Field(i).Interface())
		}
	}
	if matched < 18 {
		t.Errorf("only %d fields are shared, expected at least 18", matched)
	}
}
