package nextflight_test

import (
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/go-api-libs/api/nextflight"
)

// payload is a flight payload with a row of each kind: a text row, which holds a newline and is followed by the next
// row without one, an import, a hint without an id, and JSON rows that refer to each other.
const payload = `1:"$Sreact.suspense"
66:I[604823,["/chunk.js"],"PublishProfileLiveStory"]
:HL["/style.css","style"]
24:T19,{"@type":"Person",
"a":1}` + `1f:{"name":"Ann","tagline":"$$5 off","none":"$undefined","about":"$24"}
22:[["$","$L66",null,{"entry":{"id":"x","playback":{"kind":"story"}},"profilePath":"/@ann"}],"$L67"]
30:{"publicProfile":{"user":"$1f","since":"$D2026-12-04T17:50:25.416Z","big":"$n12345678901"},"tabs":[{"playback":"$22:0:props:entry:playback"}]}
`

// page is a page that pushes s in chunks of n bytes, as Next.js does, and carries JSON-LD.
func page(s string, n int) string {
	var b strings.Builder

	b.WriteString(`<!DOCTYPE html><html><head><script type="application/ld+json">[{"@type":"ProfilePage"},{"@type":"VideoObject"}]</script>`)
	b.WriteString(`<script>(self.__next_f=self.__next_f||[]).push([0])</script></head><body>`)

	for len(s) > 0 {
		chunk := s[:min(n, len(s))]
		s = s[len(chunk):]

		quoted, err := json.Marshal(chunk)
		if err != nil {
			panic(err)
		}

		fmt.Fprintf(&b, `<script>self.__next_f.push([1,%s])</script>`, quoted)
	}

	b.WriteString(`</body></html>`)

	return b.String()
}

func TestRead(t *testing.T) {
	t.Parallel()

	for _, n := range []int{1, 7, 100, len(payload)} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			t.Parallel()

			var types []string

			p, err := nextflight.Read(strings.NewReader(page(payload, n)), nextflight.WithJSONLD(func(dec *jsontext.Decoder) error {
				var item struct {
					Type string `json:"@type"`
				}

				if err := json.UnmarshalDecode(dec, &item); err != nil {
					return err
				}

				types = append(types, item.Type)

				return nil
			}))
			if err != nil {
				t.Fatal(err)
			}

			if got := strings.Join(types, ","); got != "ProfilePage,VideoObject" {
				t.Fatalf("JSON-LD: %s", got)
			}

			testMember(t, p, "publicProfile", `{"user":{"name":"Ann","tagline":"$5 off","none":null,"about":"{\"@type\":\"Person\",\n\"a\":1}"},"since":"2026-12-04T17:50:25.416Z","big":12345678901}`)
			testMember(t, p, "playback", `{"kind":"story"}`)
			testProps(t, p, "PublishProfileLiveStory", `{"entry":{"id":"x","playback":{"kind":"story"}},"profilePath":"/@ann"}`)

			if _, ok, err := p.Member("missing"); ok || err != nil {
				t.Fatalf("missing member: %v, %v", ok, err)
			}

			if _, ok, err := p.Props("Missing"); ok || err != nil {
				t.Fatalf("missing component: %v, %v", ok, err)
			}
		})
	}
}

func testMember(t *testing.T, p *nextflight.Payload, name, want string) {
	t.Helper()

	v, ok, err := p.Member(name)
	if err != nil {
		t.Fatal(err)
	}

	if !ok || string(v) != want {
		t.Fatalf("%s: got %v %s\nwant %s", name, ok, v, want)
	}
}

func testProps(t *testing.T, p *nextflight.Payload, component, want string) {
	t.Helper()

	v, ok, err := p.Props(component)
	if err != nil {
		t.Fatal(err)
	}

	if !ok || string(v) != want {
		t.Fatalf("%s: got %v %s\nwant %s", component, ok, v, want)
	}
}

func TestRead_binary(t *testing.T) {
	t.Parallel()

	html := fmt.Sprintf(`<script>self.__next_f.push([1,"1:{\"a\":"])</script><script>self.__next_f.push([3,%q])</script>`,
		base64.StdEncoding.EncodeToString([]byte(`"b"}`+"\n")))

	p, err := nextflight.Read(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}

	testMember(t, p, "a", `"b"`)
}

func TestRead_empty(t *testing.T) {
	t.Parallel()

	p, err := nextflight.Read(strings.NewReader(`<html><script>var a = 1</script></html>`))
	if err != nil {
		t.Fatal(err)
	}

	if _, ok, err := p.Member("a"); ok || err != nil {
		t.Fatalf("got %v, %v", ok, err)
	}
}

// TestPath_Escaped: text that starts with $ is that text, also where a path leads to it through other references.
func TestPath_Escaped(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ name, payload string }{
		{"in the row", "1:{\"b\":\"$$5\"}\n3:{\"m\":\"$1:b\"}\n"},
		{"through a reference", "1:{\"b\":\"$$5\"}\n2:{\"a\":\"$1\"}\n3:{\"m\":\"$2:a:b\"}\n5:\"another row\"\n"},
		{"in a text row", "1:T2,$52:{\"a\":{\"b\":\"$1\"}}\n4:{\"c\":\"$2:a\"}\n3:{\"m\":\"$4:c:b\"}\n5:\"another row\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			p, err := nextflight.Read(strings.NewReader(page(tc.payload, 100)))
			if err != nil {
				t.Fatal(err)
			}

			testMember(t, p, "m", `"$5"`)
		})
	}
}

func TestErrors(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, payload, member, err string
	}{
		{"cycle", "1:{\"a\":\"$2\"}\n2:{\"b\":\"$1\"}\n", "a", "a cycle"},
		{"missing row", "1:{\"a\":\"$2\"}\n", "a", `"$2": no row 2`},
		{"lazy", "1:{\"a\":\"$L2\"}\n", "a", `"$L2": not a reference this package resolves`},
		{"import", "2:I[1,[],\"X\"]\n1:{\"a\":\"$2\"}\n", "a", `"$2": row 2 is of the tag I, which holds no value`},
		{"path", "2:{\"b\":1}\n1:{\"a\":\"$2:c\"}\n", "a", `"$2:c": c: no such member`},
		{"text length", "1:T10,abc", "a", "row 1: 16 bytes, only 3 left"},
		{"text length out of any range", "1:T7fffffffffffffff,abc", "a", "row 1: 9223372036854775807 bytes, only 3 left"},
		{"cycle of paths", "1:{\"a\":\"$1:a:b\"}\n", "a", "a cycle"},
		{"no id", "zz:{}\n", "a", "row 0: no id"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			p, err := nextflight.Read(strings.NewReader(page(tc.payload, 100)))
			if err == nil {
				_, _, err = p.Member(tc.member)
			}

			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Fatalf("got %v, want %q", err, tc.err)
			}
		})
	}
}
