package union_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/go-api-libs/api/union"
)

func TestPasses(t *testing.T) {
	t.Parallel()

	a, b := map[string]bool{"a": true}, map[string]bool{"a": true, "b": true}

	for _, tc := range []struct {
		raw           string
		strict, exact bool
		want          string
	}{
		{`{"a":1,"b":1}`, true, true, "[{true [true true true]}]"},
		{`{"a":1,"b":1,"new":1}`, false, false, "[{true [true true true]} {false [false false true]} {false [false true false]} {false [true false false]}]"},
		{`{"a":1}`, false, false, "[{true [true true true]} {false [true true true]}]"},
		// b is known, so the alternative that declares a alone does not get to ignore it
		{`{"a":1,"b":1,"new":1}`, false, true, "[{true [true true true]} {false [false true true]}]"},
		{`"text"`, false, false, "[{true [true true true]} {false [true true true]}]"},
	} {
		if got := fmt.Sprint(union.Passes(jsontext.Value(tc.raw), tc.strict, tc.exact, a, b, nil)); got != tc.want {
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

// Ignoring unknown members forgives nothing else: neither a value an enum does not list, nor two alternatives that fit.
func TestChoose_IgnoreUnknown(t *testing.T) {
	t.Parallel()

	variants := []union.Variant{
		{Members: map[string]bool{"by": true}},
		{Members: map[string]bool{"by": true, "to": true}},
		{Required: []string{"kind"}, Members: map[string]bool{"kind": true}, Enums: map[string][]string{"kind": {`"a"`}}},
	}

	for raw, want := range map[string]int{
		`{"by":"x","to":"y","new":1}`: 1,
		`{"kind":"a","new":1}`:        2,
		`{"kind":"b"}`:                -1,
		`{"by":"x"}`:                  -1,
	} {
		got, err := union.Choose(jsontext.Value(raw), "", variants, nil, true, false, true)
		if want < 0 && err == nil || want >= 0 && (err != nil || !slices.Equal(got, []int{want})) {
			t.Errorf("%s: chose %v, %v, want %d", raw, got, err, want)
		}
	}
}

func TestExact(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		opts          json.Options
		strict, exact bool
	}{
		"by default":     {json.JoinOptions(), true, true},
		"ignoring":       {union.IgnoreUnknown(), false, true},
		"ignoring, last": {json.JoinOptions(json.RejectUnknownMembers(true), union.IgnoreUnknown()), false, true},
		"lenient":        {json.RejectUnknownMembers(false), false, false},
	} {
		dec := jsontext.NewDecoder(strings.NewReader("{}"), tc.opts)
		if strict, exact := union.Strict(dec), union.Exact(dec); strict != tc.strict || exact != tc.exact {
			t.Errorf("%s: strict %v, exact %v", name, strict, exact)
		}
	}
}
