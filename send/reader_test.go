package send_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-api-libs/api/send"
)

//nolint:tparallel // the subtests share a file the function closes
func TestReader(t *testing.T) {
	t.Parallel()

	name := filepath.Join(t.TempDir(), "asset")
	if err := os.WriteFile(name, []byte("raw bytes"), 0o600); err != nil {
		t.Fatal(err)
	}

	file, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	moved := strings.NewReader("no raw bytes")
	if _, err := moved.Seek(3, io.SeekStart); err != nil {
		t.Fatal(err)
	}

	once := func(s string) io.Reader { return io.MultiReader(strings.NewReader(s)) }

	for name, tc := range map[string]struct {
		r      io.Reader
		want   string
		length int64
		again  bool
	}{
		"a file":                 {file, "raw bytes", 9, true},
		"from where it is":       {moved, "raw bytes", 9, true},
		"a buffer":               {bytes.NewBufferString("raw bytes"), "raw bytes", 9, true},
		"read once":              {once("raw bytes"), "raw bytes", -1, false},
		"read once, empty":       {once(""), "", -1, false},
		"empty":                  {strings.NewReader(""), "", 0, true},
		"length given":           {send.WithLength(once("raw bytes"), 9), "raw bytes", 9, false},
		"length given, part":     {send.WithLength(strings.NewReader("raw bytes"), 3), "raw", 3, true},
		"length given, none":     {send.WithLength(once(""), 0), "", 0, true},
		"length given, unknown":  {send.WithLength(once("raw bytes"), -1), "raw bytes", -1, false},
		"length given, too long": {send.WithLength(once("raw bytes and more"), 9), "raw bytes", 9, false},
	} {
		t.Run(name, func(t *testing.T) {
			var (
				got    string
				length int64
			)

			srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				got, length = string(b), r.ContentLength
			}))
			defer srv.Close()

			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL, http.NoBody)
			if err != nil {
				t.Fatal(err)
			}

			req.GetBody = nil

			send.Reader(req, tc.r)

			rsp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer rsp.Body.Close()

			if got != tc.want || length != tc.length || (req.GetBody != nil) != tc.again {
				t.Errorf("sent %q, length %d, GetBody set: %t", got, length, req.GetBody != nil)
			}

			if req.GetBody != nil {
				body, err := req.GetBody()
				if err != nil {
					t.Fatal(err)
				}

				if b, err := io.ReadAll(body); err != nil || string(b) != tc.want {
					t.Errorf("sent again: %q, %v", b, err)
				}
			}
		})
	}
}

// After its request is over, the caller's reader is the caller's again.
func TestReader_Closed(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "https://example.com", http.NoBody)
	r := io.MultiReader(strings.NewReader("raw bytes"))
	send.Reader(req, r)
	req.Body.Close()

	if n, err := req.Body.Read(make([]byte, 1)); n != 0 || err == nil {
		t.Errorf("read %d bytes, %v", n, err)
	}

	if b, err := io.ReadAll(r); err != nil || string(b) != "raw bytes" {
		t.Errorf("left %q, %v", b, err)
	}
}

func TestRecord(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "https://example.com", http.NoBody)
	req.Header.Set("Content-Type", "text/plain")
	send.Reader(req, strings.NewReader("a large text"))

	rec, err := send.Record(req)
	if err != nil {
		t.Fatal(err)
	}

	if rec.Body != nil || !rec.BodyOmitted || rec.Method != http.MethodPost {
		t.Errorf("recorded %+v", rec)
	}

	if b, err := io.ReadAll(req.Body); err != nil || string(b) != "a large text" {
		t.Errorf("left %q, %v", b, err)
	}

	send.JSON(req, "value")

	if rec, err = send.Record(req); err != nil || string(rec.Body) != `"value"` || rec.BodyOmitted {
		t.Errorf("recorded %+v, %v", rec, err)
	}
}
