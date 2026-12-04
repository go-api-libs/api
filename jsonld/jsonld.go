// Package jsonld reads the JSON-LD a web page carries for search engines: the linked data in its
// <script type="application/ld+json"> elements, such as a profile page's schema.org Person. It reads the page as it
// arrives, decoding each element where it stands, and keeps nothing of the page beyond a buffer.
package jsonld

import (
	"bufio"
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
)

// Each reads the page r and calls f with a decoder positioned at each item of its JSON-LD, in page order: what an
// element holds, or each item of an element that holds an array. f decodes exactly that one value from the decoder,
// which reads no further than the element. Each fails on an element that holds what is not JSON, and with the first
// error f returns.
func Each(r io.Reader, f func(dec *jsontext.Decoder) error, opts ...jsontext.Options) error {
	br := bufio.NewReader(r)

	for i := 0; ; i++ {
		found, err := nextElement(br)
		if err != nil || !found {
			return err
		}

		content := &elementReader{br: br}
		if err := eachItem(jsontext.NewDecoder(content, opts...), f); err != nil {
			return fmt.Errorf("JSON-LD element %d: %w", i, err)
		}

		// the rest of the element, whitespace after its value, up to its end tag
		if _, err := io.Copy(io.Discard, content); err != nil {
			return fmt.Errorf("JSON-LD element %d: %w", i, err)
		}
	}
}

// DecodeAll appends each item of the JSON-LD of the page r to s, decoded as its element type with opts, see [Each].
func DecodeAll[S ~[]E, E any](r io.Reader, s *S, opts ...json.Options) error {
	return Each(r, func(dec *jsontext.Decoder) error {
		var item E
		if err := json.UnmarshalDecode(dec, &item, opts...); err != nil {
			return err
		}

		*s = append(*s, item)

		return nil
	}, opts...)
}

// eachItem calls f for the one value dec holds, or for each item of it if it is an array, and fails on anything after
// it.
func eachItem(dec *jsontext.Decoder, f func(*jsontext.Decoder) error) error {
	switch dec.PeekKind() {
	case 0: // nothing, or not JSON: the decoder says which
		_, err := dec.ReadToken()
		if errors.Is(err, io.EOF) {
			return errors.New("empty")
		}

		return err
	case '[':
		if _, err := dec.ReadToken(); err != nil {
			return err
		}

		for dec.PeekKind() != ']' {
			if err := f(dec); err != nil {
				return err
			}
		}

		if _, err := dec.ReadToken(); err != nil {
			return err
		}
	default:
		if err := f(dec); err != nil {
			return err
		}
	}

	if _, err := dec.ReadToken(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("more than one JSON value: %w", err)
	}

	return nil
}

// nextElement reads br up to the start of the next JSON-LD element's content, and reports whether there is one. It
// skips comments, the content of other scripts, and every other tag.
func nextElement(br *bufio.Reader) (bool, error) {
	for {
		if _, err := br.ReadSlice('<'); errors.Is(err, io.EOF) {
			return false, nil
		} else if err != nil && !errors.Is(err, bufio.ErrBufferFull) {
			return false, err
		} else if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}

		if hasPrefixFold(br, "!--") {
			if err := skipPast(br, "-->"); err != nil {
				return false, err
			}

			continue
		}

		if !hasPrefixFold(br, "script") {
			continue
		}

		if next, err := br.Peek(len("script") + 1); err != nil || !isTagEnd(next[len("script")]) {
			continue // a tag whose name only starts with script
		}

		if _, err := br.Discard(len("script")); err != nil {
			return false, err
		}

		attrs, err := readTag(br)
		if err != nil {
			return false, err
		}

		if isJSONLD(attrs) {
			return true, nil
		}

		// another script: what it holds is not markup, and ends only at its end tag
		if _, err := io.Copy(io.Discard, &elementReader{br: br}); err != nil {
			return false, err
		}
	}
}

// readTag reads br up to and past the > that ends the tag it is in, and returns what lies before it, outside quotes as
// inside them.
func readTag(br *bufio.Reader) ([]byte, error) {
	var (
		attrs []byte
		quote byte
	)

	for {
		b, err := br.ReadByte()
		if err != nil {
			return nil, fmt.Errorf("unterminated script tag: %w", err)
		}

		switch {
		case quote != 0 && b == quote:
			quote = 0
		case quote == 0 && (b == '"' || b == '\''):
			quote = b
		case quote == 0 && b == '>':
			return attrs, nil
		}

		attrs = append(attrs, b)
	}
}

// isJSONLD reports whether the attributes of a script tag give it the type application/ld+json.
func isJSONLD(attrs []byte) bool {
	for {
		attrs = bytes.TrimLeft(attrs, " \t\n\r\f/")
		if len(attrs) == 0 {
			return false
		}

		end := bytes.IndexAny(attrs, "= \t\n\r\f")
		if end < 0 {
			end = len(attrs)
		}

		name := attrs[:end]
		attrs = bytes.TrimLeft(attrs[end:], " \t\n\r\f")

		var value []byte

		if len(attrs) > 0 && attrs[0] == '=' {
			value, attrs = attrValue(bytes.TrimLeft(attrs[1:], " \t\n\r\f"))
		}

		if bytes.EqualFold(name, []byte("type")) {
			return bytes.EqualFold(bytes.TrimSpace(value), []byte("application/ld+json"))
		}
	}
}

// attrValue splits an attribute's value, quoted or not, from the attributes after it.
func attrValue(attrs []byte) (value, rest []byte) {
	if len(attrs) > 0 && (attrs[0] == '"' || attrs[0] == '\'') {
		end := bytes.IndexByte(attrs[1:], attrs[0])
		if end < 0 {
			return attrs[1:], nil
		}

		return attrs[1 : 1+end], attrs[end+2:]
	}

	end := bytes.IndexAny(attrs, " \t\n\r\f")
	if end < 0 {
		return attrs, nil
	}

	return attrs[:end], attrs[end:]
}

// elementReader reads the content of a script element from br, up to its end tag, which it reads past.
type elementReader struct {
	br   *bufio.Reader
	done bool
}

// Read implements [io.Reader].
func (e *elementReader) Read(p []byte) (int, error) {
	n := 0

	for n < len(p) && !e.done {
		b, err := e.br.ReadByte()
		if err != nil {
			if n > 0 {
				return n, nil
			}

			return 0, fmt.Errorf("unterminated script element: %w", io.ErrUnexpectedEOF)
		}

		if b == '<' && hasPrefixFold(e.br, "/script") {
			if err := skipPast(e.br, ">"); err != nil {
				return n, err
			}

			e.done = true

			break
		}

		p[n] = b
		n++
	}

	if n == 0 && e.done {
		return 0, io.EOF
	}

	return n, nil
}

// hasPrefixFold reports whether what br holds next is prefix, in any case, without reading it.
func hasPrefixFold(br *bufio.Reader, prefix string) bool {
	next, _ := br.Peek(len(prefix))

	return bytes.EqualFold(next, []byte(prefix))
}

// skipPast reads br up to and past the next end.
func skipPast(br *bufio.Reader, end string) error {
	for {
		if _, err := br.ReadSlice(end[0]); err != nil && !errors.Is(err, bufio.ErrBufferFull) {
			return err
		} else if err != nil {
			continue
		}

		if hasPrefixFold(br, end[1:]) {
			_, err := br.Discard(len(end) - 1)

			return err
		}
	}
}

// isTagEnd reports whether b may follow a tag's name.
func isTagEnd(b byte) bool { return isSpace(b) || b == '>' || b == '/' }

// isSpace reports whether b is whitespace in HTML.
func isSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f' }
