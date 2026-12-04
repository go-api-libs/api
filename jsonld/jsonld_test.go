package jsonld_test

import (
	"testing"

	"github.com/go-api-libs/api/jsonld"
)

func TestExtract(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, html, want string
	}{
		{"none", `<html><script>var x = 1</script></html>`, `[]`},
		{
			"elements in page order",
			`<head><script type="application/ld+json">{"@type":"ProfilePage","name":"jeremstar"}</script></head>` +
				`<body><script async type='application/ld+json' id="v">
				  {"@type": "VideoObject"}
				</script></body>`,
			`[{"@type":"ProfilePage","name":"jeremstar"},{"@type":"VideoObject"}]`,
		},
		{"an array's items", `<script type=application/ld+json>[{"a":1},{"b":2}]</script>`, `[{"a":1},{"b":2}]`},
		{"case and other scripts", `<SCRIPT TYPE="Application/LD+JSON">{}</SCRIPT><script type="text/javascript">{</script>`, `[{}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := jsonld.Extract([]byte(tc.html))
			if err != nil {
				t.Fatal(err)
			}

			if string(got) != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestExtract_Invalid(t *testing.T) {
	t.Parallel()

	if _, err := jsonld.Extract([]byte(`<script type="application/ld+json">{"a":</script>`)); err == nil {
		t.Fatal("expected an error for an element that is not JSON")
	}
}
