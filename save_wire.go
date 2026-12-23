package character

import (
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
// holds in their lossy form. edited must be addressable (a pointer's Elem).
func restoreLostBytes(baseline, edited reflect.Value) {
	if !hasInvalidBytes(baseline) || baseline.Type() != edited.Type() {
		return
	}
	switch edited.Kind() {
	case reflect.String:
		edited.SetString(restoreLostBytesInString(baseline.String(), edited.String()))
	case reflect.Struct:
		for i := 0; i < edited.NumField(); i++ {
			if edited.Type().Field(i).IsExported() {
				restoreLostBytes(baseline.Field(i), edited.Field(i))
			}
		}
	case reflect.Slice:
		restoreLostBytesInSlice(baseline, edited)
	case reflect.Map:
		iter := edited.MapRange()
		for iter.Next() {
			original := baseline.MapIndex(iter.Key())
			if !original.IsValid() {
				continue
			}
			value := reflect.New(iter.Value().Type()).Elem()
			value.Set(iter.Value())
			restoreLostBytes(original, value)
			edited.SetMapIndex(iter.Key(), value)
		}
	case reflect.Pointer:
		if !baseline.IsNil() && !edited.IsNil() {
			restoreLostBytes(baseline.Elem(), edited.Elem())
		}
	}
}

// restoreLostBytesInString returns edited with the original bytes put back
// in the characters before and after the part the editor changed: the
// characters that edited and the lossy form of original share at its start
// and at its end.
func restoreLostBytesInString(original, edited string) string {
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
	var out strings.Builder
	out.WriteString(strings.Join(pieces[:prefix], ""))
	out.WriteString(string(runes[prefix : len(runes)-suffix]))
	out.WriteString(strings.Join(pieces[len(pieces)-suffix:], ""))
	return out.String()
}

// restoreLostBytesInSlice pairs the elements of two slices: the elements equal
// once lossy are paired in order, the elements left over are paired by position.
func restoreLostBytesInSlice(baseline, edited reflect.Value) {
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
			restoreLostBytes(baseline.Index(pairedWith[j]-1), edited.Index(j))
			continue
		}
		for free < baseline.Len() && taken[free] {
			free++
		}
		if free < baseline.Len() {
			restoreLostBytes(baseline.Index(free), edited.Index(j))
			taken[free] = true
		}
	}
}
