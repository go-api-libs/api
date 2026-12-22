package apitest

import (
	"errors"
	"flag"
	"io/fs"
	"os"
	"strings"
	"testing"
)

// Recordings is the file a library's calls are recorded to, from its package's directory, pkg/NAME.
const Recordings = "../../api/interactions.json"

// Recording starts a test that records a library's calls against the real API, and is the file to record them to,
// for the client's WithDebugFile. The test goes on only where it was asked for by itself, as make record does with
// -run '^TestRecord$': a run of every test, such as make ready's, skips it, so that a key in the environment is
// never spent on a recording nobody asked for. Asked for, it fails where one of the variables env names, the
// library's credentials, is not set, and removes the recordings there are, so that the file holds each call once, as
// this run answered it.
func Recording(tb testing.TB, env ...string) string {
	tb.Helper()

	if !ranAlone(tb.Name()) {
		tb.Skipf("recording only when asked for by itself: go test -run '^%s$'", tb.Name())
	}

	for _, name := range env {
		if os.Getenv(name) == "" {
			tb.Fatalf("%s is not set", name)
		}
	}

	if err := os.Remove(Recordings); err != nil && !errors.Is(err, fs.ErrNotExist) {
		tb.Fatal(err)
	}

	return Recordings
}

// ranAlone reports whether go test's -run names the test, and no other.
func ranAlone(name string) bool {
	run := flag.Lookup("test.run")
	if run == nil {
		return false
	}

	return strings.TrimSuffix(strings.TrimPrefix(run.Value.String(), "^"), "$") == name
}
