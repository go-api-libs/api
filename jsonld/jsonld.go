// Package jsonld reads the JSON-LD a web page carries for search engines: the linked data in its
// <script type="application/ld+json"> elements, such as a profile page's schema.org Person.
package jsonld

import (
	"bytes"
	"encoding/json/jsontext"
	"fmt"
	"regexp"
)

// reScript matches a script element of JSON-LD, its type quoted or not and among other attributes, and captures what
// it holds.
var reScript = regexp.MustCompile(`(?is)<script\b[^>]*?\btype\s*=\s*["']?application/ld\+json["']?[^>]*>(.*?)</script\s*>`)

// Extract returns the JSON-LD of the page html as one JSON array: each element's object, in the order of the page, and
// the items of an element that holds an array. It is an empty array for a page with none, and fails on an element
// that holds what is not JSON.
func Extract(html []byte) (jsontext.Value, error) {
	var buf bytes.Buffer

	enc := jsontext.NewEncoder(&buf)
	if err := enc.WriteToken(jsontext.BeginArray); err != nil {
		return nil, err
	}

	for i, m := range reScript.FindAllSubmatch(html, -1) {
		v := jsontext.Value(bytes.TrimSpace(m[1]))
		if !v.IsValid() {
			return nil, fmt.Errorf("JSON-LD element %d: not valid JSON", i)
		}

		if v.Kind() != '[' {
			if err := enc.WriteValue(v); err != nil {
				return nil, fmt.Errorf("JSON-LD element %d: %w", i, err)
			}

			continue
		}

		dec := jsontext.NewDecoder(bytes.NewReader(v))
		if _, err := dec.ReadToken(); err != nil {
			return nil, fmt.Errorf("JSON-LD element %d: %w", i, err)
		}

		for dec.PeekKind() != ']' {
			item, err := dec.ReadValue()
			if err != nil {
				return nil, fmt.Errorf("JSON-LD element %d: %w", i, err)
			}

			if err := enc.WriteValue(item); err != nil {
				return nil, fmt.Errorf("JSON-LD element %d: %w", i, err)
			}
		}
	}

	if err := enc.WriteToken(jsontext.EndArray); err != nil {
		return nil, err
	}

	return bytes.TrimSpace(buf.Bytes()), nil
}
