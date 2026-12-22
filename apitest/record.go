package apitest

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/MarkRosemaker/cassette"
)

// Recordings is the file a library's calls are recorded to, from its package's directory, pkg/NAME.
const Recordings = "../../api/interactions.json"

// Recording starts a test that records a library's calls against the real API. It is the file to record them to,
// for the client's WithDebugFile, and the HTTP client to send them with, for its WithHTTPClient.
//
// The test goes on only where it was asked for by itself, as make record does with -run '^TestRecord$': a run of
// every test, such as make ready's, skips it, so that a key in the environment is never spent on a recording nobody
// asked for. Asked for, it fails where one of the variables env names, the library's credentials, is not set.
//
// A call the file has a recording of already is answered from it, and never reaches the API: only a call without
// one is sent, so that recording again, while a test is worked on, costs what is new. Which recording answers a
// request is cassette's to say (see [cassette.MatchRequest]): the same method, URL and body. A recording of an
// answer that says to try again, 429 or a server's error, answers none, and so is made anew, as is one of a request
// whose body was left out, since nothing tells it from another. The file is emptied first and the client records
// each call as it is made, so afterwards it holds the calls of this run, once each and in order, those answered from
// it as they were. Removing the file before the run records everything anew.
func Recording(tb testing.TB, env ...string) (string, *http.Client) {
	tb.Helper()

	if !ranAlone(tb.Name()) {
		tb.Skipf("recording only when asked for by itself: go test -run '^%s$'", tb.Name())
	}

	for _, name := range env {
		if os.Getenv(name) == "" {
			tb.Fatalf("%s is not set", name)
		}
	}

	recorded, err := cassette.InteractionsReadFile(Recordings)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		tb.Fatal(err)
	}

	if err := os.Remove(Recordings); err != nil && !errors.Is(err, fs.ErrNotExist) {
		tb.Fatal(err)
	}

	var kept cassette.Interactions

	for _, ia := range recorded {
		if !tryAgain(ia.Response.StatusCode) {
			kept = append(kept, ia)
		}
	}

	rec := cassette.Replay(kept, cassette.RecordMisses(nil), cassette.WithMatcher(matchRecorded))

	tb.Cleanup(func() {
		answered := len(kept) - len(rec.Unused())
		tb.Logf("%d calls answered from the recordings, %d sent to the API", answered, len(rec.Interactions())-answered)
	})

	return Recordings, &http.Client{Transport: rec}
}

// tryAgain reports whether a response with the status says nothing of the call but to make it again.
func tryAgain(status int) bool {
	return status == http.StatusTooManyRequests || status >= http.StatusInternalServerError
}

// matchRecorded matches a request to a recording as [cassette.MatchRequest] does, but to none whose body was left
// out of the recording, since any body would match it.
func matchRecorded(req *http.Request, rec cassette.Request) error {
	if rec.BodyOmitted {
		return fmt.Errorf("the recording of %s %s leaves out its body", rec.Method, &rec.URL)
	}

	return cassette.MatchRequest()(req, rec)
}

// ranAlone reports whether go test's -run names the test, and no other.
func ranAlone(name string) bool {
	run := flag.Lookup("test.run")
	if run == nil {
		return false
	}

	return strings.TrimSuffix(strings.TrimPrefix(run.Value.String(), "^"), "$") == name
}
