package api

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
)

// ErrUnknownEnumValue is returned when a request body holds a value of an enum the specification does not list, before
// the request is sent.
var ErrUnknownEnumValue = errors.New("unknown enum value")

// KnownEnum writes nothing itself: it fails on a value its enum does not list, and lets the encoder write any other.
// A generated client encodes a request body with it for each enum type, so that an API never sees a value it does not
// know. A response is encoded and decoded without it, so that a value an API adds still reaches the caller.
func KnownEnum[T interface{ Valid() bool }](_ *jsontext.Encoder, v T) error {
	if v.Valid() {
		return errors.ErrUnsupported
	}

	return fmt.Errorf("%w: %v", ErrUnknownEnumValue, v)
}
