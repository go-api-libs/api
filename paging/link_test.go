package paging_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/go-api-libs/api/paging"
)

func TestLinked(t *testing.T) {
	t.Parallel()

	const here = "https://api.example.com/v1/things?page=1"

	for name, tc := range map[string]struct {
		links []string
		want  string // the URL followed, or the error where it starts with "error: "
	}{
		"none":               {nil, ""},
		"no next":            {[]string{`<https://api.example.com/v1/things?page=1>; rel="prev"`}, ""},
		"after another":      {[]string{`<https://api.example.com/a,b>; rel="prev", <https://api.example.com/v1/things?page=2>; rel="next"`}, "https://api.example.com/v1/things?page=2"},
		"in another header":  {[]string{`<https://api.example.com/>; rel=first`, `<https://api.example.com/v1/things?after=x%3D>; rel=next`}, "https://api.example.com/v1/things?after=x%3D"},
		"several relations":  {[]string{`<?page=2>; title="a, \"b\"; rel=x"; REL="last Next"`}, "https://api.example.com/v1/things?page=2"},
		"the first rel":      {[]string{`<?page=2>; rel="prev"; rel="next"`}, ""},
		"another path":       {[]string{`</repositories/1/things?page=2>;rel="next"`}, "https://api.example.com/repositories/1/things?page=2"},
		"default port":       {[]string{`<https://API.example.com:443/x>; rel="next"`}, "https://API.example.com:443/x"},
		"the query as it is": {[]string{`<?b=%2C&key=secret&a=1>; rel="next"`}, "https://api.example.com/v1/things?b=%2C&key=secret&a=1"},
		"a flag":             {[]string{`<?page=2>; flag; rel="next"`}, "https://api.example.com/v1/things?page=2"},
		"another host":       {[]string{`<https://evil.example/things?page=2>; rel="next"`}, "error: next page: link to https://evil.example, not to https://api.example.com"},
		"another scheme":     {[]string{`<http://api.example.com/things?page=2>; rel="next"`}, "error: next page: link to http://api.example.com, not to https://api.example.com"},
		"another port":       {[]string{`<//api.example.com:8443/things>; rel="next"`}, "error: next page: link to https://api.example.com:8443, not to https://api.example.com"},
		"unclosed":           {[]string{`<https://api.example.com/`}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			base, err := url.Parse("https://api.example.com/v1")
			if err != nil {
				t.Fatal(err)
			}

			var (
				got   string
				pages int
			)

			for page, err := range paging.Linked(base, func(link *url.URL) (int, *http.Response, error) {
				if link != nil {
					got = link.String()
					return 2, &http.Response{}, nil
				}

				req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, here, http.NoBody)

				return 1, &http.Response{Request: req, Header: http.Header{"Link": tc.links}}, err
			}) {
				if err != nil {
					got = "error: " + err.Error()
					break
				}

				if pages++; page != pages {
					t.Errorf("page %d, want %d", page, pages)
				}
			}

			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}

			if want := 1; strings.HasPrefix(tc.want, "https") && pages != want+1 || !strings.HasPrefix(tc.want, "https") && pages != want {
				t.Errorf("%d pages", pages)
			}
		})
	}
}

// A page that fails ends the list, and so does a loop that breaks, without fetching another page.
func TestLinked_Stops(t *testing.T) {
	t.Parallel()

	base := &url.URL{Scheme: "https", Host: "api.example.com"}
	fetched := 0
	fetch := func(*url.URL) (int, *http.Response, error) {
		if fetched++; fetched == 2 {
			return 0, nil, http.ErrHandlerTimeout
		}

		return fetched, &http.Response{Header: http.Header{"Link": {`</>; rel="next"`}}}, nil
	}

	var last error
	for _, last = range paging.Linked(base, fetch) {
		break
	}

	if last != nil || fetched != 1 {
		t.Errorf("fetched %d pages", fetched)
	}

	for _, last = range paging.Linked(base, fetch) {
	}

	if last != http.ErrHandlerTimeout || fetched != 2 { //nolint:errorlint // the very error
		t.Errorf("got %v after %d pages", last, fetched)
	}
}
