package send_test

import (
	"bytes"
	"encoding/json/v2"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"github.com/go-api-libs/api/send"
)

// sent is what req's body held, failing tb unless GetBody, where req has one, gives the same twice over.
func sent(tb testing.TB, req *http.Request) (string, bool) {
	tb.Helper()

	b, err := io.ReadAll(req.Body)
	if err != nil {
		tb.Fatal(err)
	}

	if req.GetBody == nil {
		return string(b), false
	}

	for range 2 {
		body, err := req.GetBody()
		if err != nil {
			tb.Fatal(err)
		}

		again, err := io.ReadAll(body)
		if err != nil {
			tb.Fatal(err)
		}

		if !bytes.Equal(again, b) {
			tb.Errorf("GetBody gave %q, the body held %q", again, b)
		}
	}

	return string(b), true
}

func TestJSON(t *testing.T) {
	t.Parallel()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "https://example.com", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}

	send.JSON(req, map[string]any{"name": "Ann"}, json.Deterministic(true))

	if got, again := sent(t, req); got != `{"name":"Ann"}` || !again {
		t.Errorf("sent %q, GetBody set: %t", got, again)
	}

	if req.ContentLength != -1 {
		t.Errorf("ContentLength %d, want -1: the length is not known before the body is written", req.ContentLength)
	}
}

func TestJSON_Error(t *testing.T) {
	t.Parallel()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "https://example.com", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}

	send.JSON(req, make(chan int))

	if _, err := io.ReadAll(req.Body); err == nil {
		t.Error("a value JSON cannot hold was read without an error")
	}
}

// chunk is a form of a text member and a file.
type chunk struct {
	ID   string
	Data io.Reader
}

func writeChunk(form *multipart.Writer, c chunk) error {
	if err := form.WriteField("id", c.ID); err != nil {
		return err
	}

	w, err := form.CreateFormFile("data", "data")
	if err != nil {
		return err
	}

	if c.Data != nil {
		if _, err := io.Copy(w, c.Data); err != nil {
			return err
		}
	}

	return form.Close()
}

func chunkFiles(c *chunk) []*io.Reader { return []*io.Reader{&c.Data} }

func TestForm(t *testing.T) {
	t.Parallel()

	partway := strings.NewReader("hello")
	if _, err := partway.Read(make([]byte, 2)); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name  string
		data  io.Reader
		files func(*chunk) []*io.Reader
		want  string
		again bool
	}{
		{"a file read again", bytes.NewReader([]byte("hello")), chunkFiles, "hello", true},
		{"a file read partway, sent from there", partway, chunkFiles, "llo", true},
		{"no file", nil, chunkFiles, "", true},
		{"no files to find", nil, nil, "", true},
		{"a file read once, sent whole", struct{ io.Reader }{strings.NewReader("hello")}, chunkFiles, "hello", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			left := -1
			if r, ok := tc.data.(interface{ Len() int }); ok {
				left = r.Len()
			}

			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "https://example.com", http.NoBody)
			if err != nil {
				t.Fatal(err)
			}

			send.Form(req, chunk{ID: "c1", Data: tc.data}, tc.files, writeChunk)

			body, again := sent(t, req)
			if again != tc.again {
				t.Errorf("GetBody set: %t, want %t", again, tc.again)
			}

			mt, params, err := mime.ParseMediaType(req.Header.Get("Content-Type"))
			if err != nil || mt != "multipart/form-data" {
				t.Fatalf("Content-Type %q: %v", req.Header.Get("Content-Type"), err)
			}

			form, err := multipart.NewReader(strings.NewReader(body), params["boundary"]).ReadForm(1 << 20)
			if err != nil {
				t.Fatal(err)
			}

			f, err := form.File["data"][0].Open()
			if err != nil {
				t.Fatal(err)
			}

			data, err := io.ReadAll(f)
			if err != nil {
				t.Fatal(err)
			}

			if id := form.Value["id"]; len(id) != 1 || id[0] != "c1" || string(data) != tc.want {
				t.Errorf("got id %q and file %q, want %q", id, data, tc.want)
			}

			// a file read again is left where it was, as a caller sending it again would want
			if r, ok := tc.data.(interface{ Len() int }); ok && r.Len() != left {
				t.Errorf("the file has %d bytes left, want %d", r.Len(), left)
			}
		})
	}
}
