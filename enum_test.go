package api_test

import (
	json "encoding/json/v2"
	"errors"
	"testing"

	"github.com/go-api-libs/api"
)

type color string

func (c color) Valid() bool { return c == "red" || c == "blue" }

type paint struct {
	Color color `json:"color,omitzero"`
}

func TestKnownEnum(t *testing.T) {
	opts := json.WithMarshalers(json.MarshalToFunc(api.KnownEnum[color]))

	b, err := json.Marshal(paint{Color: "red"}, opts)
	if err != nil {
		t.Fatal(err)
	}

	if want := `{"color":"red"}`; string(b) != want {
		t.Fatalf("got %s, want %s", b, want)
	}

	if b, err := json.Marshal(paint{}, opts); err != nil || string(b) != `{}` {
		t.Fatalf("left out: got %s, %v", b, err)
	}

	_, err = json.Marshal(paint{Color: "green"}, opts)
	if !errors.Is(err, api.ErrUnknownEnumValue) {
		t.Fatalf("got %v, want %v", err, api.ErrUnknownEnumValue)
	}

	var serr *json.SemanticError
	if !errors.As(err, &serr) || serr.JSONPointer != "/color" {
		t.Fatalf("got %v, want a semantic error at /color", err)
	}
}
