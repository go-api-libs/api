package apitest_test

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

			recorded = apitest.Recording(tb, c.env...) == apitest.Recordings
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
