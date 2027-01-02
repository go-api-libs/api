package api

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

	for _, tc := range []struct {
		value string
		want  time.Duration
		ok    bool
	}{
		{"120", 2 * time.Minute, true},
		{"0", 0, true},
		{"-5", 0, true},
		{"Fri, 18 Dec 2026 12:00:30 GMT", 30 * time.Second, true},
		{"Fri, 18 Dec 2026 11:00:00 GMT", 0, true}, // a date already past: no wait
		{"", 0, false},
		{"soon", 0, false},
	} {
		got, ok := retryAfter(&http.Response{Header: http.Header{"Retry-After": {tc.value}}}, now)
		if got != tc.want || ok != tc.ok {
			t.Errorf("retryAfter(%q) = %v, %v; want %v, %v", tc.value, got, ok, tc.want, tc.ok)
		}
	}
}

// RetryAfter reads the header of the response the client's error carries, however it is wrapped.
func TestRetryAfterOfAnError(t *testing.T) {
	rsp := &http.Response{StatusCode: http.StatusTooManyRequests, Header: http.Header{"Retry-After": {"3"}}}
	err := fmt.Errorf("listing pages: %w", NewErrUnknownStatusCode(rsp))

	if d, ok := RetryAfter(err); !ok || d != 3*time.Second {
		t.Errorf("RetryAfter = %v, %v; want 3s", d, ok)
	}

	if _, ok := RetryAfter(errors.New("no response")); ok {
		t.Error("RetryAfter of an error without a response: ok")
	}
}

// An API that has no call left until a time it names in X-Ratelimit-Reset, as GitHub, asks to wait until then. Nothing
// is asked where the reset may mean something else, or the failure is no rate limit.
func TestRateLimitReset(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	in := func(d time.Duration) string { return strconv.FormatInt(now.Add(d).Unix(), 10) }

	for _, tc := range []struct {
		name                         string
		code                         int
		retryAfter, remaining, reset string
		want                         time.Duration
		ok                           bool
	}{
		{"forbidden", http.StatusForbidden, "", "0", in(20 * time.Minute), 20 * time.Minute, true},
		{"too many requests", http.StatusTooManyRequests, "", "0", in(time.Minute), time.Minute, true},
		{"reset since", http.StatusForbidden, "", "0", in(-time.Second), 0, true},
		{"Retry-After first", http.StatusForbidden, "60", "0", in(time.Hour), time.Minute, true},
		{"calls left: no permission", http.StatusForbidden, "", "4999", in(time.Hour), 0, false},
		{"remaining unsaid", http.StatusForbidden, "", "", in(time.Hour), 0, false},
		{"reset unsaid", http.StatusTooManyRequests, "", "0", "", 0, false},
		{"another failure", http.StatusNotFound, "", "0", in(time.Hour), 0, false},
		{"the last call allowed", http.StatusOK, "", "0", in(time.Hour), 0, false},
		{"seconds left", http.StatusTooManyRequests, "", "0", "3600", 0, false},
		{"milliseconds", http.StatusTooManyRequests, "", "0", in(time.Hour) + "000", 0, false},
		{"a fraction", http.StatusTooManyRequests, "", "0", in(time.Hour) + ".5", 0, false},
		{"beyond any number", http.StatusTooManyRequests, "", "0", "99999999999999999999", 0, false},
	} {
		h := http.Header{}
		for k, v := range map[string]string{
			"Retry-After": tc.retryAfter, "x-ratelimit-remaining": tc.remaining, "x-ratelimit-reset": tc.reset,
		} {
			if v != "" {
				h.Set(k, v)
			}
		}

		got, ok := retryAfter(&http.Response{StatusCode: tc.code, Header: h}, now)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: got %v, %v; want %v, %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

func TestNotSent(t *testing.T) {
	t.Run("connection refused", func(t *testing.T) {
		srv := httptest.NewServer(http.NotFoundHandler())
		url := srv.URL
		srv.Close() // nothing listens there any more

		_, err := http.Get(url) //nolint:noctx // the test needs no context
		if !NotSent(err) {
			t.Errorf("NotSent(%v) = false, want true", err)
		}
	})

	t.Run("host not found", func(t *testing.T) {
		err := &net.DNSError{Err: "no such host", Name: "nowhere.invalid", IsNotFound: true}
		if !NotSent(fmt.Errorf("get: %w", err)) {
			t.Error("NotSent of a DNS error = false, want true")
		}
	})

	t.Run("may have been sent", func(t *testing.T) {
		for _, err := range []error{
			context.DeadlineExceeded,
			&net.OpError{Op: "read", Err: errors.New("connection reset by peer")},
			NewErrStatusCode(&http.Response{StatusCode: http.StatusInternalServerError}),
		} {
			if NotSent(err) {
				t.Errorf("NotSent(%v) = true, want false", err)
			}
		}
	})
}
