// Package sheets keeps sprite sheets in the module's memory between two calls
// of a host, by number. It lives outside the js-tagged glue so that `go test`
// can exercise it.
package sheets

import "fmt"

// Store is the open sheets. The zero value is ready.
type Store struct {
	last int
	open map[int][]byte
}

// Open keeps data, which the caller gives up, and returns its handle: a number
// from 1 that is never given twice.
func (s *Store) Open(data []byte) int {
	if s.open == nil {
		s.open = map[int][]byte{}
	}
	s.last++
	s.open[s.last] = data
	return s.last
}

// Get returns the sheet of an open handle.
func (s *Store) Get(handle int) ([]byte, error) {
	data, ok := s.open[handle]
	if !ok {
		return nil, fmt.Errorf("no open sheet has the handle %d", handle)
	}
	return data, nil
}

// Close lets the sheet of a handle go and reports whether it was open.
func (s *Store) Close(handle int) bool {
	_, ok := s.open[handle]
	delete(s.open, handle)
	return ok
}
