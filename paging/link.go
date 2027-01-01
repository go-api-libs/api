package paging

import (
	"cmp"
	"fmt"
	"iter"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// Linked yields each page of a list whose responses name the next page by a Link header with rel="next", as RFC 8288
// says. fetch returns the page at link, nil for the first, and its response. A link that leads away from base, the
// URL the client calls, is an error, so that no credential goes elsewhere. The query parameters named credentials are
// taken out of a link, as the client adds its own. It stops when the loop breaks, and at the first error, which it
// yields.
func Linked[P any](base *url.URL, fetch func(link *url.URL) (P, *http.Response, error), credentials ...string) iter.Seq2[P, error] {
	return func(yield func(P, error) bool) {
		var link *url.URL

		for {
			p, rsp, err := fetch(link)
			if err != nil {
				var zero P

				yield(zero, err)

				return
			}

			if !yield(p, nil) {
				return
			}

			if link, err = next(rsp, base, credentials); err != nil {
				var zero P

				yield(zero, fmt.Errorf("next page: %w", err))

				return
			}

			if link == nil {
				return
			}
		}
	}
}

// next is the URL of the page after the one rsp holds, nil if there is none.
func next(rsp *http.Response, base *url.URL, credentials []string) (*url.URL, error) {
	target, ok := nextTarget(rsp.Header.Values("Link"))
	if !ok {
		return nil, nil
	}

	at := base
	if rsp.Request != nil && rsp.Request.URL != nil {
		at = rsp.Request.URL
	}

	link, err := at.Parse(target)
	if err != nil {
		return nil, err
	}

	if link.Scheme != base.Scheme || !strings.EqualFold(link.Hostname(), base.Hostname()) || port(link) != port(base) {
		return nil, fmt.Errorf("link to %s://%s, not to %s://%s", link.Scheme, link.Host, base.Scheme, base.Host)
	}

	link.User, link.Fragment, link.RawFragment = nil, "", ""

	if len(credentials) > 0 && link.RawQuery != "" {
		link.RawQuery = strings.Join(slices.DeleteFunc(strings.Split(link.RawQuery, "&"), func(param string) bool {
			name, _, _ := strings.Cut(param, "=")
			if unescaped, err := url.QueryUnescape(name); err == nil {
				name = unescaped
			}

			return slices.Contains(credentials, name)
		}), "&")
	}

	return link, nil
}

// port is the port u names, or that of its scheme.
func port(u *url.URL) string {
	if u.Scheme == "http" {
		return cmp.Or(u.Port(), "80")
	}

	return cmp.Or(u.Port(), "443")
}

// nextTarget is the target of the first link of headers, the values of Link headers, whose relations include next.
func nextTarget(headers []string) (string, bool) {
	for _, h := range headers {
		for {
			_, rest, ok := strings.Cut(h, "<")
			if !ok {
				break
			}

			target, rest, ok := strings.Cut(rest, ">")
			if !ok {
				break
			}

			var rel string
			if rel, h = relation(rest); slices.ContainsFunc(strings.Fields(rel), func(r string) bool { return strings.EqualFold(r, "next") }) {
				return strings.TrimSpace(target), true
			}
		}
	}

	return "", false
}

// relation reads the parameters of a link, up to the comma before the next: the value of its first rel, and what
// follows the comma.
func relation(s string) (rel, rest string) {
	var found bool

	for {
		s = strings.TrimLeft(s, " \t;")
		if s == "" {
			return rel, ""
		}

		if s[0] == ',' {
			return rel, s[1:]
		}

		end := strings.IndexAny(s, "=;,")
		if end < 0 {
			return rel, ""
		}

		name := strings.TrimSpace(s[:end])
		if s[end] != '=' {
			s = s[end:]
			continue
		}

		var value string
		if value, s = parameter(strings.TrimLeft(s[end+1:], " \t")); !found && strings.EqualFold(name, "rel") {
			rel, found = value, true
		}
	}
}

// parameter reads the value of a link's parameter, a token or a quoted string, and returns what follows it.
func parameter(s string) (value, rest string) {
	if !strings.HasPrefix(s, `"`) {
		end := strings.IndexAny(s, ";,")
		if end < 0 {
			end = len(s)
		}

		return strings.TrimSpace(s[:end]), s[end:]
	}

	var b strings.Builder
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '"':
			return b.String(), s[i+1:]
		case '\\':
			if i++; i < len(s) {
				b.WriteByte(s[i])
			}
		default:
			b.WriteByte(s[i])
		}
	}

	return b.String(), ""
}
