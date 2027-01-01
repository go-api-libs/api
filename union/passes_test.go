package union_test

import (
	"encoding/json/jsontext"
	"fmt"
	"testing"

	"github.com/go-api-libs/api/union"
)

func TestPasses(t *testing.T) {
	t.Parallel()

	a, b := map[string]bool{"a": true}, map[string]bool{"a": true, "b": true}

	for _, tc := range []struct {
		raw    string
		strict bool
		want   string
	}{
		{`{"a":1,"b":1}`, true, "[{true [true true true]}]"},
		{`{"a":1,"b":1,"new":1}`, false, "[{true [true true true]} {false [false false true]} {false [false true false]} {false [true false false]}]"},
		{`{"a":1}`, false, "[{true [true true true]} {false [true true true]}]"},
		{`"text"`, false, "[{true [true true true]} {false [true true true]}]"},
	} {
		if got := fmt.Sprint(union.Passes(jsontext.Value(tc.raw), tc.strict, a, b, nil)); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.raw, got, tc.want)
		}
	}
}

// Leniently, a member that only an alternative not chosen declares is as unknown to the one chosen as any other.
func TestChooseVariants_Lenient(t *testing.T) {
	t.Parallel()

	variants := []union.Variant{
		{Value: "one", Members: map[string]bool{"kind": true, "a": true}},
		{Value: "two", Members: map[string]bool{"kind": true, "b": true, "c": true}},
	}

	for _, tc := range []struct{ discriminator, raw, want string }{
		{"kind", `{"kind":"one","a":1,"c":1}`, "[0]"},
		{"", `{"a":1,"b":1,"c":1}`, "[1]"},
		{"", `{"a":1,"new":1}`, "[0]"},
	} {
		got, err := union.ChooseVariants(jsontext.Value(tc.raw), tc.discriminator, variants, nil, true, false)
		if err != nil || fmt.Sprint(got) != tc.want {
			t.Errorf("%s: got %v, %v, want %s", tc.raw, got, err, tc.want)
		}

		if _, err := union.ChooseVariants(jsontext.Value(tc.raw), tc.discriminator, variants, nil, true, true); err == nil {
			t.Errorf("%s: strictly, want an error", tc.raw)
		}
	}
}
