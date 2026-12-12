// Package guard turns a panic inside an exported WASM call into that call's
// documented error result. It lives outside the js-tagged glue so that
// `go test` can exercise it.
package guard

import "fmt"

// Recover runs call and returns its result. If call panics, the panic is
// recovered and failure is asked to build the call's documented result shape
// from an error naming the call (as OpenKakutouCharacter.<name>) and the
// panic value.
func Recover(name string, failure func(error) any, call func() any) (result any) {
	defer func() {
		if r := recover(); r != nil {
			result = failure(fmt.Errorf("OpenKakutouCharacter.%s: internal panic: %v", name, r))
		}
	}()
	return call()
}
