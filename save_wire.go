package character

import (
	"fmt"
	"reflect"
	"strings"
	"unicode/utf8"
)

// A model that went through JSON (the WASM host sends it so) has lost the
// bytes that are not UTF-8: a Shift-JIS name arrives as one U+FFFD per
// invalid byte, and the model sent back to a save holds those characters. The
// original file still has the bytes, so a save takes them from the original
// for every string that reads as the lossy form of the string the original
// holds at the same place. In a string the editor changed, the characters
// before and after the change get their bytes back; the changed part is left
// as asked.
//
// restoreLostBytes pairs baseline and edited elements the way the edit code
// does: equal elements first, then the others in order. Two names that are
// different in the file but read alike after JSON are told apart by their
// place only; deleting one of two such neighbours, or inserting one between
// them, can give the bytes of the other (both read the same to the editor).

// lossyString is s as a JSON round trip returns it: one U+FFFD per invalid byte.
func lossyString(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	var out strings.Builder
	for _, r := range s {
		out.WriteRune(r)
	}
	return out.String()
}

// hasInvalidBytes reports whether a string under v is not valid UTF-8.
func hasInvalidBytes(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.String:
		return !utf8.ValidString(v.String())
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() && hasInvalidBytes(v.Field(i)) {
				return true
			}
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			if hasInvalidBytes(v.Index(i)) {
				return true
			}
		}
	case reflect.Map:
		iter := v.MapRange()
		for iter.Next() {
			if hasInvalidBytes(iter.Value()) {
				return true
			}
		}
	case reflect.Pointer:
		return !v.IsNil() && hasInvalidBytes(v.Elem())
	}
	return false
}

// equalLossy reports whether edited is baseline once its strings went through JSON.
func equalLossy(baseline, edited reflect.Value) bool {
	switch baseline.Kind() {
	case reflect.String:
		return baseline.String() == edited.String() || lossyString(baseline.String()) == edited.String()
	case reflect.Struct:
		for i := 0; i < baseline.NumField(); i++ {
			if baseline.Type().Field(i).IsExported() && !equalLossy(baseline.Field(i), edited.Field(i)) {
				return false
			}
		}
		return true
	case reflect.Slice, reflect.Array:
		if baseline.Len() != edited.Len() {
			return false
		}
		for i := 0; i < baseline.Len(); i++ {
			if !equalLossy(baseline.Index(i), edited.Index(i)) {
				return false
			}
		}
		return true
	case reflect.Map:
		if baseline.Len() != edited.Len() {
			return false
		}
		iter := baseline.MapRange()
		for iter.Next() {
			other := edited.MapIndex(iter.Key())
			if !other.IsValid() || !equalLossy(iter.Value(), other) {
				return false
			}
		}
		return true
	case reflect.Pointer:
		if baseline.IsNil() || edited.IsNil() {
			return baseline.IsNil() == edited.IsNil()
		}
		return equalLossy(baseline.Elem(), edited.Elem())
	}
	return reflect.DeepEqual(baseline.Interface(), edited.Interface())
}

// restoreLostBytes puts back, in edited, the strings of baseline that edited
// holds in their lossy form. edited must be addressable (a pointer's Elem). It
// fails, naming the field, for a string that keeps Shift-JIS bytes of the original
// and has text typed into it (see restoreLostBytesInString).
func restoreLostBytes(baseline, edited reflect.Value) error {
	r := &bytesRestorer{}
	r.restore(baseline, edited, "")
	if r.problem != "" {
		return fmt.Errorf("character: %s", r.problem)
	}
	return nil
}

// bytesRestorer walks the two models; problem is the first value it cannot save.
type bytesRestorer struct {
	problem string
}

func (r *bytesRestorer) restore(baseline, edited reflect.Value, path string) {
	if !hasInvalidBytes(baseline) || baseline.Type() != edited.Type() {
		return
	}
	switch edited.Kind() {
	case reflect.String:
		restored, mixed := restoreLostBytesInString(baseline.String(), edited.String())
		edited.SetString(restored)
		if mixed && r.problem == "" {
			r.problem = fmt.Sprintf("%s keeps Shift-JIS bytes of the file and has text typed into it: Ikemen GO decodes a value as Shift-JIS as a whole, so the typed text would be garbled; type the whole value again", path)
		}
	case reflect.Struct:
		for i := 0; i < edited.NumField(); i++ {
			field := edited.Type().Field(i)
			if !field.IsExported() {
				continue
			}
			name := jsonName(field)
			if path != "" && name != "" {
				name = path + "." + name
			}
			r.restore(baseline.Field(i), edited.Field(i), name)
		}
	case reflect.Slice:
		r.restoreSlice(baseline, edited, path)
	case reflect.Map:
		iter := edited.MapRange()
		for iter.Next() {
			original := baseline.MapIndex(iter.Key())
			if !original.IsValid() {
				continue
			}
			value := reflect.New(iter.Value().Type()).Elem()
			value.Set(iter.Value())
			r.restore(original, value, fmt.Sprintf("%s[%v]", path, iter.Key()))
			edited.SetMapIndex(iter.Key(), value)
		}
	case reflect.Pointer:
		if !baseline.IsNil() && !edited.IsNil() {
			r.restore(baseline.Elem(), edited.Elem(), path)
		}
	}
}

// restoreLostBytesInString returns edited with the original bytes put back
// in the characters before and after the part the editor changed: the
// characters that edited and the lossy form of original share at its start
// and at its end. mixed reports that the result holds bytes that are not UTF-8
// and, in the part the editor changed, a character that is not ASCII.
func restoreLostBytesInString(original, edited string) (restored string, mixed bool) {
	if !utf8.ValidString(edited) {
		return edited, false // it still holds raw bytes (a model that did not go through JSON)
	}
	var pieces []string // the bytes of each character of original
	for i := 0; i < len(original); {
		_, size := utf8.DecodeRuneInString(original[i:])
		pieces = append(pieces, original[i:i+size])
		i += size
	}
	runes := []rune(edited)
	same := func(piece string, r rune) bool {
		return lossyString(piece) == string(r)
	}
	prefix := 0
	for prefix < len(pieces) && prefix < len(runes) && same(pieces[prefix], runes[prefix]) {
		prefix++
	}
	suffix := 0
	for suffix < len(pieces)-prefix && suffix < len(runes)-prefix &&
		same(pieces[len(pieces)-1-suffix], runes[len(runes)-1-suffix]) {
		suffix++
	}
	changed := string(runes[prefix : len(runes)-suffix])
	var out strings.Builder
	out.WriteString(strings.Join(pieces[:prefix], ""))
	out.WriteString(changed)
	out.WriteString(strings.Join(pieces[len(pieces)-suffix:], ""))
	restored = out.String()
	return restored, !utf8.ValidString(restored) && strings.ContainsFunc(changed, func(r rune) bool { return r >= utf8.RuneSelf })
}

// restoreLostBytesInSlice pairs the elements of two slices: the elements equal
// once lossy are paired in order, the elements left over are paired by position.
func (r *bytesRestorer) restoreSlice(baseline, edited reflect.Value, path string) {
	pairedWith := make([]int, edited.Len()) // baseline index + 1, 0 when not paired
	taken := make([]bool, baseline.Len())
	next := 0
	for j := 0; j < edited.Len(); j++ {
		for i := next; i < baseline.Len(); i++ {
			if taken[i] || !equalLossy(baseline.Index(i), edited.Index(j)) {
				continue
			}
			pairedWith[j] = i + 1
			taken[i] = true
			next = i + 1
			break
		}
	}
	free := 0
	for j := 0; j < edited.Len(); j++ {
		if pairedWith[j] != 0 {
			r.restore(baseline.Index(pairedWith[j]-1), edited.Index(j), fmt.Sprintf("%s[%d]", path, j))
			continue
		}
		for free < baseline.Len() && taken[free] {
			free++
		}
		if free < baseline.Len() {
			r.restore(baseline.Index(free), edited.Index(j), fmt.Sprintf("%s[%d]", path, j))
			taken[free] = true
		}
	}
}
