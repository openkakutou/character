package storyboard

import (
	"math"
	"strconv"
	"strings"
)

// The setters below convert a raw value the way Ikemen GO's setFieldValue
// does (src/iniutils.go:594-843). A value that does not parse leaves the
// field as it was (src/storyboard.go:496-499).

// setString stores raw with surrounding double quotes trimmed. An empty
// value clears the field.
func setString(dst *string, raw string) {
	*dst = strings.Trim(strings.TrimSpace(raw), "\"")
}

// setBool stores a strconv.ParseBool value; an empty value changes nothing.
func setBool(dst *bool, raw string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return
	}
	parsed, err := strconv.ParseBool(raw)
	if err != nil {
		return
	}
	*dst = parsed
}

// parseInt reads a strict base 10 integer.
func parseInt(raw string) (int, error) {
	parsed, err := strconv.ParseInt(raw, 10, 64)
	return int(parsed), err
}

// parseFloat reads a strict float, narrowed to float32 like the engine's
// fields.
func parseFloat(raw string) (float32, error) {
	parsed, err := strconv.ParseFloat(raw, 64)
	return float32(parsed), err
}

// setNumber stores a number; an empty value changes nothing.
func setNumber[T int | float32](dst *T, raw string, parse func(string) (T, error)) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return
	}
	parsed, err := parse(raw)
	if err != nil {
		return
	}
	*dst = parsed
}

// setNumberOr is setNumber for a field with a default: an empty value
// stores the default.
func setNumberOr[T int | float32](dst *T, raw string, def T, parse func(string) (T, error)) {
	if strings.TrimSpace(raw) == "" {
		*dst = def
		return
	}
	setNumber(dst, raw, parse)
}

func setInt(dst *int, raw string)            { setNumber(dst, raw, parseInt) }
func setIntOr(dst *int, raw string, def int) { setNumberOr(dst, raw, def, parseInt) }
func setFloat(dst *float32, raw string)      { setNumber(dst, raw, parseFloat) }
func setFloatOr(dst *float32, raw string, def float32) {
	setNumberOr(dst, raw, def, parseFloat)
}

// setArray stores a comma separated list into dst. An empty value zeroes it.
// A list shorter than dst, or with a blank element, first resets dst to def
// (zeros when def is nil) and then applies the non-blank elements; an element
// that does not parse stops the assignment there.
func setArray[T int | float32](dst []T, raw string, def []T, parse func(string) (T, error)) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		clear(dst)
		return
	}
	setArrayParts(dst, strings.Split(raw, ","), def, parse)
}

func setArrayParts[T int | float32](dst []T, parts []string, def []T, parse func(string) (T, error)) {
	if isPartial(parts, len(dst)) {
		resetArray(dst, def)
	}
	for i := range dst {
		if i >= len(parts) {
			return
		}
		part := strings.TrimSpace(parts[i])
		if part == "" {
			continue
		}
		parsed, err := parse(part)
		if err != nil {
			return
		}
		dst[i] = parsed
	}
}

func isPartial(parts []string, size int) bool {
	if len(parts) < size {
		return true
	}
	for _, part := range parts {
		if strings.TrimSpace(part) == "" {
			return true
		}
	}
	return false
}

func resetArray[T int | float32](dst []T, def []T) {
	clear(dst)
	copy(dst, def)
}

func setIntArray(dst []int, raw string, def []int)           { setArray(dst, raw, def, parseInt) }
func setFloatArray(dst []float32, raw string, def []float32) { setArray(dst, raw, def, parseFloat) }

// setList stores a comma separated list of strings, each trimmed and
// unquoted. An empty value clears the list.
func setList(dst *[]string, raw string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		*dst = []string{}
		return
	}
	items := strings.Split(raw, ",")
	list := make([]string, 0, len(items))
	for _, item := range items {
		list = append(list, strings.Trim(strings.TrimSpace(item), "\""))
	}
	*dst = list
}

// isInteger reports whether s is an optionally signed run of digits
// (src/common.go:172 IsInt).
func isInteger(s string) bool {
	s = strings.TrimSpace(s)
	if s != "" && (s[0] == '+' || s[0] == '-') {
		s = s[1:]
	}
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// lenientInt reads the leading digits of s and clamps to the int32 range
// (src/common.go:191 Atoi), 0 when there are none.
func lenientInt(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	negative := s[0] == '-'
	digits := s
	if s[0] == '-' || s[0] == '+' {
		digits = s[1:]
	}
	limit := int64(math.MaxInt32)
	if negative {
		limit++
	}
	var n int64
	for i := 0; i < len(digits) && digits[i] >= '0' && digits[i] <= '9'; i++ {
		n = n*10 + int64(digits[i]-'0')
		if n > limit && negative {
			return math.MinInt32
		}
		if n > limit {
			return math.MaxInt32
		}
	}
	if negative {
		return int(-n)
	}
	return int(n)
}

// lenientFloat reads the leading decimal number of s with its exponent, a
// port of src/common.go:227-271 Atof: 0 when there is none, an exponent of
// 0 is ignored, and the exponent sign is read from the text after the first
// character, so a number with a leading sign never gets a negative exponent.
func lenientFloat(s string) float32 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	digits := s
	if s[0] == '-' || s[0] == '+' {
		digits = s[1:]
	}
	value := 0.0
	end, afterDot := 0, 0
	for ; end < len(digits); end++ {
		if digits[end] == '.' {
			if afterDot != 0 {
				break
			}
			afterDot = end + 1
			continue
		}
		if digits[end] < '0' || digits[end] > '9' {
			break
		}
		value = value*10 + float64(digits[end]-'0')
	}
	exponent := 0.0
	if end+1 < len(digits) && (digits[end] == 'e' || digits[end] == 'E') {
		j := end + 1
		if digits[j] == '-' || digits[j] == '+' {
			j++
		}
		for ; j < len(digits) && digits[j] >= '0' && digits[j] <= '9'; j++ {
			exponent = exponent*10 + float64(digits[j]-'0')
		}
		if exponent != 0 {
			if s[end+1] == '-' {
				exponent = -exponent
			}
			if afterDot == 0 {
				afterDot = end
			}
		}
	}
	if afterDot > 0 {
		value *= math.Pow10(afterDot - end + int(exponent))
	}
	if s[0] == '-' {
		value = -value
	}
	return float32(value)
}
