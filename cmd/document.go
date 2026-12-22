package cmd

import (
	"bytes"
	"fmt"
	"io"

	"github.com/openkakutou/character/internal/textbom"
)

// Document is the write-path counterpart to Parse/Serialize: it exists so a
// .cmd file can be round-tripped — parsed, then serialized back out —
// without losing the comments, section ordering, and unrecognized sections
// that the pure-data CommandFile model deliberately does not carry.
//
// Document.File is decoded the same way Parse's return value is, for
// convenient structured access to what was parsed — but Serialize does not
// read it back. As long as Document.File is left untouched, ParseDocument
// followed by Serialize reproduces the original source byte-for-byte,
// comments and all. Mutating File has no effect on Serialize's output; to
// write an edited CommandFile while keeping the untouched comments, blank
// lines and ordering, use SerializeEdited (rules in edit.go).
type Document struct {
	File CommandFile

	mark   []byte // UTF-8 byte order mark that began the file, written back as it was
	source []byte // the text after the mark
}

// ParseDocument reads MUGEN/Ikemen GO .cmd input-command text from r,
// decoding it the same way Parse does while also retaining the exact
// source bytes needed for a faithful round trip through Serialize.
func ParseDocument(r io.Reader) (*Document, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("cmd: reading document source: %w", err)
	}
	mark, source := textbom.Split(data)

	file, err := Parse(bytes.NewReader(source))
	if err != nil {
		return nil, err
	}

	return &Document{File: file, mark: mark, source: source}, nil
}

// Serialize writes the Document's retained source back out to w verbatim,
// reproducing the exact text ParseDocument read — including comments,
// section ordering, unrecognized sections, and original line endings.
func (d *Document) Serialize(w io.Writer) error {
	if _, err := w.Write(d.mark); err != nil {
		return fmt.Errorf("cmd: writing document: %w", err)
	}
	if _, err := w.Write(d.source); err != nil {
		return fmt.Errorf("cmd: writing document: %w", err)
	}
	return nil
}
