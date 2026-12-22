package apitest_test

import (
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/MarkRosemaker/cassette"
	"github.com/go-api-libs/api/apitest"
)

// TestRecording records only where the test is run by itself, with its credentials, and afresh.
func TestRecording(t *testing.T) {
	// a library's layout, with recordings of an earlier run
	root := t.TempDir()
	pkg := filepath.Join(root, "pkg", "example")

	for _, dir := range []string{pkg, filepath.Join(root, "api")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	old := filepath.Join(root, "api", "interactions.json")
	if err := os.WriteFile(old, []byte("[]"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Chdir(pkg)
	t.Setenv("EXAMPLE_API_KEY", "key")
	t.Setenv("EXAMPLE_API_SECRET", "")

	run := flag.Lookup("test.run")
	before := run.Value.String()

	t.Cleanup(func() { _ = run.Value.Set(before) })

	for name, c := range map[string]struct {
		run     string
		env     []string
		records bool
	}{
		"every test":       {run: "", env: []string{"EXAMPLE_API_KEY"}},
		"tests like it":    {run: "TestRecording", env: []string{"EXAMPLE_API_KEY"}},
		"by itself":        {run: "^TestRecording/by_itself$", env: []string{"EXAMPLE_API_KEY"}, records: true},
		"without anchors":  {run: "TestRecording/without_anchors", records: true},
		"missing a secret": {run: "^TestRecording/missing_a_secret$", env: []string{"EXAMPLE_API_KEY", "EXAMPLE_API_SECRET"}},
	} {
		if err := os.WriteFile(old, []byte("[]"), 0o644); err != nil {
			t.Fatal(err)
		}

		if err := run.Value.Set(c.run); err != nil {
			t.Fatal(err)
		}

		tb := &probe{TB: t, name: "TestRecording/" + strings.ReplaceAll(name, " ", "_")}
		recorded := false

		func() {
			defer func() { _ = recover() }()

			path, cli := apitest.Recording(tb, c.env...)
			recorded = path == apitest.Recordings && cli != nil
		}()

		if recorded != c.records {
			t.Errorf("%s: recorded %t, want %t", name, recorded, c.records)
		}

		if _, err := os.Stat(old); (err != nil) != c.records {
			t.Errorf("%s: the earlier recordings: %v, want them removed: %t", name, err, c.records)
		}

		if name == "missing a secret" && !tb.failed {
			t.Errorf("%s: skipped, want it to fail", name)
		}
	}
}

// TestRecording_Reuses: a call the file has a recording of is answered from it and never reaches the API; one
// without, and one whose recording says to try again, is sent. Afterwards the file holds the calls of this run alone.
func TestRecording_Reuses(t *testing.T) {
	root := t.TempDir()
	pkg := filepath.Join(root, "pkg", "example")

	for _, dir := range []string{pkg, filepath.Join(root, "api")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	t.Chdir(pkg)

	run := flag.Lookup("test.run")
	before := run.Value.String()

	t.Cleanup(func() { _ = run.Value.Set(before) })

	if err := run.Value.Set("^TestRecord$"); err != nil {
		t.Fatal(err)
	}

	var (
		hits  []string
		busy  = true
		calls = 0
	)

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits = append(hits, r.URL.Path)
		calls++

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Call", strconv.Itoa(calls)) // differs from call to call, as a date does

		if r.URL.Path == "/flaky" && busy {
			w.WriteHeader(http.StatusServiceUnavailable)
		}

		_, _ = w.Write([]byte(`{"path":"` + r.URL.Path + `"}`))
	}))
	t.Cleanup(api.Close)

	// record makes the calls as a generated client in recording mode does, and is the paths that reached the API
	record := func(paths ...string) []string {
		hits = nil

		t.Run("run", func(t *testing.T) {
			file, cli := apitest.Recording(&probe{TB: t, name: "TestRecord"})

			for _, path := range paths {
				req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, api.URL+path, nil)
				if err != nil {
					t.Fatal(err)
				}

				recReq, err := cassette.NewRequest(req)
				if err != nil {
					t.Fatal(err)
				}

				rsp, err := cli.Do(req)
				if err != nil {
					t.Fatal(err)
				}

				recRsp, err := cassette.NewResponse(rsp)
				if err != nil {
					t.Fatal(err)
				}

				rsp.Body.Close()

				if err := cassette.AddInteraction(file, &cassette.Interaction{Request: recReq, Response: recRsp}); err != nil {
					t.Fatal(err)
				}
			}
		})

		return hits
	}

	file := filepath.Join(root, "api", "interactions.json")
	read := func() string {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}

		return string(b)
	}

	if got := record("/a", "/flaky", "/stale"); len(got) != 3 {
		t.Fatalf("the first run sent %v, want all three", got)
	}

	first := read()
	busy = false

	// /a is recorded, /flaky was answered 503, /new is new, and /stale is no longer called
	if got := record("/a", "/flaky", "/new"); !slices.Equal(got, []string{"/flaky", "/new"}) {
		t.Errorf("the second run sent %v, want /flaky and /new", got)
	}

	second := read()

	ias, err := cassette.InteractionsReadFile(file)
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, ia := range ias {
		got = append(got, fmt.Sprintf("%s %d", ia.Request.URL.Path, ia.Response.StatusCode))
	}

	if want := []string{"/a 200", "/flaky 200", "/new 200"}; !slices.Equal(got, want) {
		t.Errorf("the file holds %v, want %v", got, want)
	}

	// what was answered from the file is in it as it was, its headers too
	if a := `"X-Call": "1"`; !strings.Contains(first, a) || !strings.Contains(second, a) {
		t.Errorf("the recording of /a changed:\n%s", second)
	}

	if got := record("/a", "/flaky", "/new"); len(got) != 0 || read() != second {
		t.Errorf("a third run sent %v, or changed the file", got)
	}

	// removing the file records everything anew
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}

	if got := record("/a"); len(got) != 1 {
		t.Errorf("without the file, sent %v, want /a", got)
	}
}

// probe is a test that stops by panicking, and notes whether it failed.
type probe struct {
	testing.TB

	name   string
	failed bool
}

func (p *probe) Name() string { return p.name }
func (p *probe) Helper()      {}

func (p *probe) Skipf(string, ...any) { panic("skipped") }

func (p *probe) Fatalf(string, ...any) {
	p.failed = true

	panic("failed")
}

func (p *probe) Fatal(...any) {
	p.failed = true

	panic("failed")
}
