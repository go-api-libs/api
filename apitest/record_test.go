package apitest_test

import (
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/MarkRosemaker/cassette"
	"github.com/go-api-libs/api/apitest"
)

// TestRecording records only where the test is run by itself, with its credentials.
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
		"in a group":       {run: "^(TestRecording/in_a_group)$", records: true},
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
			recorded = path != "" && cli != nil
		}()

		if recorded != c.records {
			t.Errorf("%s: recorded %t, want %t", name, recorded, c.records)
		}

		// the recordings there are stay until a run has others
		if _, err := os.Stat(old); err != nil {
			t.Errorf("%s: the earlier recordings: %v", name, err)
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
	record := func(failed bool, paths ...string) []string {
		hits = nil

		t.Run("run", func(t *testing.T) {
			file, cli := apitest.Recording(&probe{TB: t, name: "TestRecord", failed: failed})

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

	if got := record(false, "/a", "/flaky", "/stale"); len(got) != 3 {
		t.Fatalf("the first run sent %v, want all three", got)
	}

	first := read()
	busy = false

	// /a is recorded, /flaky was answered 503, /new is new, and /stale is no longer called
	if got := record(false, "/a", "/flaky", "/new"); !slices.Equal(got, []string{"/flaky", "/new"}) {
		t.Errorf("the second run sent %v, want /flaky and /new", got)
	}

	second := read()

	if got, want := held(t, file), []string{"/a 200", "/flaky 200", "/new 200"}; !slices.Equal(got, want) {
		t.Errorf("the file holds %v, want %v", got, want)
	}

	// what was answered from the file is in it as it was, its headers too
	if a := `"X-Call": "1"`; !strings.Contains(first, a) || !strings.Contains(second, a) {
		t.Errorf("the recording of /a changed:\n%s", second)
	}

	if got := record(false, "/a", "/flaky", "/new"); len(got) != 0 || read() != second {
		t.Errorf("a third run sent %v, or changed the file", got)
	}

	// once a call is sent, those after it are too, though the file has them: an answer may depend on what came before
	if got := record(false, "/a", "/first", "/flaky", "/new"); !slices.Equal(got, []string{"/first", "/flaky", "/new"}) {
		t.Errorf("after a new call, sent %v, want it and the two after it", got)
	}

	// a run that fails keeps what the file had, and what it recorded
	if got := record(true, "/a", "/late"); !slices.Equal(got, []string{"/late"}) {
		t.Errorf("the failing run sent %v, want /late", got)
	}

	if got, want := held(t, file), []string{"/a 200", "/first 200", "/flaky 200", "/new 200", "/late 200"}; !slices.Equal(got, want) {
		t.Errorf("after a failed run the file holds %v, want %v", got, want)
	}

	// removing the file records everything anew
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}

	if got := record(false, "/a"); len(got) != 1 {
		t.Errorf("without the file, sent %v, want /a", got)
	}

	// a recording answered 401 or 403, as with a wrong key, answers none and is made anew, as is one of a request whose
	// body was left out, since any body would match it; each is a run's first call, as one sent sends those after it
	for name, recorded := range map[string]cassette.Response{
		"answered 401":     {StatusCode: http.StatusUnauthorized},
		"answered 403":     {StatusCode: http.StatusForbidden},
		"its body omitted": {StatusCode: http.StatusOK},
	} {
		u, err := url.Parse(api.URL + "/again")
		if err != nil {
			t.Fatal(err)
		}

		req := cassette.Request{Method: http.MethodGet, URL: *u, BodyOmitted: name == "its body omitted"}
		if err := (cassette.Interactions{{Request: req, Response: recorded}}).WriteFile(file); err != nil {
			t.Fatal(err)
		}

		if got := record(false, "/again"); !slices.Equal(got, []string{"/again"}) {
			t.Errorf("a recording %s: sent %v, want /again", name, got)
		}
	}
}

// TestRecording_SendsWhatIsMasked: a recording whose body masks what the request sends, as a sign-in's does the
// credentials, answers none, since its answer, a session, is masked too; one answers a request that sends a masked
// value itself, as one taken from an answer the file gave does.
func TestRecording_SendsWhatIsMasked(t *testing.T) {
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

	var hits []string

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits = append(hits, r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"session":"live"}`))
	}))
	t.Cleanup(api.Close)

	recorded := cassette.Interactions{}

	for path, body := range map[string]string{
		"/login": `{"username":"john.doe@example.com","passwd":"********"}`,
		"/list":  `{"session":"********"}`,
	} {
		u, err := url.Parse(api.URL + path)
		if err != nil {
			t.Fatal(err)
		}

		recorded = append(recorded, &cassette.Interaction{
			Request:  cassette.Request{Method: http.MethodPost, URL: *u, Body: cassette.Body(body)},
			Response: cassette.Response{StatusCode: http.StatusOK, Body: cassette.Body(`{"session":"********"}`)},
		})
	}

	file := filepath.Join(root, "api", "interactions.json")

	for _, c := range []struct{ path, body, sent string }{
		{"/login", `{"username":"jane@example.org","passwd":"secret"}`, "/login"},
		{"/list", `{"session":"********"}`, ""},
	} {
		if err := recorded.WriteFile(file); err != nil {
			t.Fatal(err)
		}

		hits = nil

		t.Run("run", func(t *testing.T) {
			_, cli := apitest.Recording(&probe{TB: t, name: "TestRecord"})

			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, api.URL+c.path, strings.NewReader(c.body))
			if err != nil {
				t.Fatal(err)
			}

			req.Header.Set("Content-Type", "application/json")

			rsp, err := cli.Do(req)
			if err != nil {
				t.Fatal(err)
			}

			rsp.Body.Close()
		})

		if sent := strings.Join(hits, ""); sent != c.sent {
			t.Errorf("%s %s: sent %q, want %q", c.path, c.body, sent, c.sent)
		}
	}
}

// held are the calls the file at path holds, each as its path and status.
func held(t *testing.T, path string) []string {
	t.Helper()

	ias, err := cassette.InteractionsReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	var out []string
	for _, ia := range ias {
		out = append(out, fmt.Sprintf("%s %d", ia.Request.URL.Path, ia.Response.StatusCode))
	}

	return out
}

// probe is a test under another name that stops by panicking, and notes whether it failed, or is to count as failed.
type probe struct {
	testing.TB

	name   string
	failed bool
}

func (p *probe) Name() string { return p.name }
func (p *probe) Failed() bool { return p.failed || p.TB.Failed() }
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
