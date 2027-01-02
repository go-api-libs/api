package api_test

import (
	"encoding/json/v2"
	"testing"

	"github.com/go-api-libs/api"
)

func TestNullable(t *testing.T) {
	t.Parallel()

	type issue struct {
		Milestone api.Nullable[int]      `json:"milestone,omitzero"`
		Labels    api.Nullable[[]string] `json:"labels,omitzero"`
	}

	for want, in := range map[string]issue{
		`{}`:                             {},
		`{"milestone":null}`:             {Milestone: api.Null[int]()},
		`{"milestone":0,"labels":["a"]}`: {Milestone: api.NotNull(0), Labels: api.NotNull([]string{"a"})},
	} {
		got, err := json.Marshal(in)
		if err != nil || string(got) != want {
			t.Errorf("encoded %s, %v, want %s", got, err, want)
		}

		var out issue
		if err := json.Unmarshal([]byte(want), &out); err != nil {
			t.Fatal(err)
		}

		v, ok := out.Milestone.Get()
		if wantV, wantOK := in.Milestone.Get(); v != wantV || ok != wantOK || out.Milestone.Value() != wantV ||
			out.Milestone.IsNull() != in.Milestone.IsNull() || out.Milestone.IsZero() != in.Milestone.IsZero() {
			t.Errorf("decoded %s as %+v", want, out)
		}

		if p := out.Milestone.Ptr(); (p != nil) != ok || ok && *p != v {
			t.Errorf("decoded %s, pointing to %v", want, p)
		}
	}

	if b, err := json.Marshal(api.Nullable[int]{}); err != nil || string(b) != "null" {
		t.Errorf("left out, encoded %s, %v", b, err)
	}

	// options reach the value
	var n api.Nullable[struct{}]
	if err := json.Unmarshal([]byte(`{"new":1}`), &n, json.RejectUnknownMembers(true)); err == nil {
		t.Error("want an error")
	}
}
