// Package textbom is the one place that deals with the UTF-8 byte order
// mark of the text formats. Ikemen GO drops it from every text file it loads
// (LoadText, src/common.go:503-520 @ 54d4148a: .def, .air, .cns, .st, .cmd,
// .zss, storyboards, move lists), so each parser reads the text after the
// mark, while a document keeps the mark to write it back.
package textbom

import (
	"bufio"
	"bytes"
	"io"
)

// Mark is the UTF-8 byte order mark.
var Mark = []byte{0xef, 0xbb, 0xbf}

// Split returns the mark at the start of data (nil when there is none) and
// the text after it. Only the three bytes at the very start are a mark, as
// in Ikemen GO.
func Split(data []byte) (mark, text []byte) {
	if bytes.HasPrefix(data, Mark) {
		return data[:len(Mark)], data[len(Mark):]
	}
	return nil, data
}

// ReadText reads r whole and returns the text after the mark.
func ReadText(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	_, text := Split(data)
	return text, nil
}

// WithMark returns a writer that writes mark just before the first byte (or
// the first empty write) it passes on to w, so a failure before anything is
// written leaves w untouched.
func WithMark(w io.Writer, mark []byte) io.Writer {
	return &markWriter{w: w, mark: mark}
}

type markWriter struct {
	w    io.Writer
	mark []byte
}

func (m *markWriter) Write(p []byte) (int, error) {
	if m.mark != nil {
		mark := m.mark
		m.mark = nil
		if _, err := m.w.Write(mark); err != nil {
			return 0, err
		}
	}
	return m.w.Write(p)
}

// Lines returns a scanner over the lines of text with no limit on a line's
// length: Ikemen GO splits the whole text on newlines (SplitAndTrim,
// src/common.go:799), so a line of any length is read.
func Lines(text []byte) *bufio.Scanner {
	scanner := bufio.NewScanner(bytes.NewReader(text))
	scanner.Buffer(nil, len(text)+2) // never smaller than the text, so never too short for a line
	return scanner
}
