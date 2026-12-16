package server_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/go-api-libs/api/server"
)

func TestReply(t *testing.T) {
	err := fmt.Errorf("moving the card: %w", &server.Reply{Code: http.StatusNotFound, Body: map[string]string{"code": "object_not_found"}})

	r, ok := errors.AsType[*server.Reply](err)
	if !ok {
		t.Fatal("a wrapped Reply is not found")
	}

	if got, want := r.Error(), "404 Not Found"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}
