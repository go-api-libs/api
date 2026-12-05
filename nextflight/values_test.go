package nextflight_test

import (
	"bytes"
	"encoding/json/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/go-api-libs/api/nextflight"
)

type (
	profilePage struct {
		LinkedData []item  `json:"linkedData,omitempty"`
		Profile    *person `json:"profile,omitzero"`
		Story      *story  `json:"story,omitzero"`
	}

	item struct {
		Type string `json:"@type"`
		Name string `json:"name"`
	}

	person struct {
		Name    string `json:"name"`
		Tagline string `json:"tagline"`
	}

	story struct {
		Entry struct {
			ID string `json:"id"`
		} `json:"entry"`
		OpenAt *string `json:"openAt"`
	}
)

var sources = []nextflight.Source{
	{Name: "linkedData", JSONLD: true},
	{Name: "profile", Member: "publicProfile"},
	{Name: "story", Props: "LiveStory"},
}

func TestEncode_Decode(t *testing.T) {
	t.Parallel()

	want := profilePage{
		LinkedData: []item{{Type: "ProfilePage", Name: "Ann </script>"}, {Type: "VideoObject", Name: "$walk"}},
		Profile:    &person{Name: "Ann", Tagline: "$5 off </script> & more"},
		Story:      &story{},
	}
	want.Story.Entry.ID = "$1f"

	for _, tc := range []struct {
		name string
		want profilePage
	}{
		{"all", want},
		{"no story", profilePage{LinkedData: want.LinkedData, Profile: want.Profile}},
		{"nothing", profilePage{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer
			if err := nextflight.Encode(&buf, tc.want, sources); err != nil {
				t.Fatal(err)
			}

			if strings.Count(buf.String(), "</script>") != strings.Count(buf.String(), "<script") {
				t.Fatalf("a value ends a script early: %s", buf.String())
			}

			var got profilePage
			if err := nextflight.Decode(&buf, &got, sources, json.RejectUnknownMembers(true)); err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestDecode_unknownMember(t *testing.T) {
	t.Parallel()

	html := `<script>self.__next_f.push([1,"1:{\"publicProfile\":{\"name\":\"Ann\",\"age\":3}}\n"])</script>`

	var got profilePage
	if err := nextflight.Decode(strings.NewReader(html), &got, sources, json.RejectUnknownMembers(true)); err == nil ||
		!strings.Contains(err.Error(), "age") {
		t.Fatalf("got %v, want an error about the unknown member age", err)
	}
}

func TestSource_none(t *testing.T) {
	t.Parallel()

	src := []nextflight.Source{{Name: "a"}}

	if err := nextflight.Decode(strings.NewReader(""), &profilePage{}, src); err == nil {
		t.Fatal("Decode: expected an error")
	}

	if err := nextflight.Encode(&bytes.Buffer{}, map[string]int{"a": 1}, src); err == nil {
		t.Fatal("Encode: expected an error")
	}
}
