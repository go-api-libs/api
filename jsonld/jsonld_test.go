package jsonld_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/go-api-libs/api/jsonld"
)

type thing struct {
	Type string `json:"@type"`
	Name string `json:"name,omitzero"`
}

func TestDecodeAll(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, html string
		want       []thing
	}{
		{"none", `<html><script>var x = 1</script></html>`, nil},
		{
			"elements in page order",
			`<head><script type="application/ld+json">{"@type":"ProfilePage","name":"jeremstar"}</script></head>` +
				`<body><script async type='application/ld+json' id="v">
				  {"@type": "VideoObject"}
				</script></body>`,
			[]thing{{"ProfilePage", "jeremstar"}, {"VideoObject", ""}},
		},
		{"an array's items", `<script type=application/ld+json>[{"@type":"a"},{"@type":"b"}]</script>`, []thing{{"a", ""}, {"b", ""}}},
		{"case", `<SCRIPT TYPE="Application/LD+JSON">{"@type":"x"}</SCRIPT >`, []thing{{"x", ""}}},
		{
			"what is not markup",
			`<!-- <script type="application/ld+json">{"@type":"commented"}</script> -->` +
				`<script>document.write('<script type="application/ld+json">{}<\/script>')</script>` +
				`<scripts type="application/ld+json">{"@type":"not a script"}</scripts>` +
				`<script data-x=">" type="application/ld+json">{"@type":"kept"}</script>`,
			[]thing{{"kept", ""}},
		},
		{"a string with a tag in it", `<script type="application/ld+json">{"@type":"<b>bold</b>"}</script>`, []thing{{"<b>bold</b>", ""}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// one byte at a time, as a slow connection would deliver the page
			var got []thing
			if err := jsonld.DecodeAll(iotest.OneByteReader(strings.NewReader(tc.html)), &got); err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestDecodeAll_Invalid(t *testing.T) {
	t.Parallel()

	for _, html := range []string{
		`<script type="application/ld+json">{"a":</script>`,
		`<script type="application/ld+json"></script>`,
		`<script type="application/ld+json">{} {}</script>`,
		`<script type="application/ld+json">{"@type":"cut o`,
	} {
		var got []thing
		if err := jsonld.DecodeAll(strings.NewReader(html), &got); err == nil {
			t.Errorf("%s: expected an error", html)
		}
	}
}

func TestItems_MoreThanOne(t *testing.T) {
	t.Parallel()

	skip := func(dec *jsontext.Decoder) error { return dec.SkipValue() }

	if err := jsonld.Items([]byte(`{} {}`), skip); err == nil || err.Error() != "more than one JSON value" {
		t.Errorf("two values: %v", err)
	}

	if err := jsonld.Items([]byte(`{} nope`), skip); err == nil || !strings.HasPrefix(err.Error(), "after the JSON value: ") {
		t.Errorf("a value and what is not JSON: %v", err)
	}
}

func TestEach(t *testing.T) {
	t.Parallel()

	html := `<script type="application/ld+json">[{"a":1},{"b":2}]</script><script type="application/ld+json">{"c":3}</script>`

	var got []string
	if err := jsonld.Each(strings.NewReader(html), func(dec *jsontext.Decoder) error {
		v, err := dec.ReadValue()
		got = append(got, string(v))

		return err
	}); err != nil {
		t.Fatal(err)
	}

	if want := []string{`{"a":1}`, `{"b":2}`, `{"c":3}`}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}

	stop := errors.New("stop")
	if err := jsonld.Each(strings.NewReader(html), func(*jsontext.Decoder) error { return stop }); !errors.Is(err, stop) {
		t.Fatalf("got %v, want %v", err, stop)
	}

	var bad struct{ A string }
	if err := jsonld.DecodeAll(strings.NewReader(html), &[]struct{ A string }{bad}, json.RejectUnknownMembers(true)); err == nil {
		t.Fatal("expected options to apply")
	}
}
