package jsonvalue

import (
	"bytes"
	"encoding/json/v2"
	"errors"
)

// ErrEmptyInput reports that a JSON payload is empty or whitespace-only.
var ErrEmptyInput = errors.New("JSON resource definition is empty")

// ErrNotObject reports that an object-only JSON payload did not start with '{'.
var ErrNotObject = errors.New("resource definitions must use a JSON object")

// UnmarshalStrict decodes a non-empty JSON payload into out while preserving
// untyped numeric precision and rejecting unknown struct members.
func UnmarshalStrict[T any](body []byte, out *T) error {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return ErrEmptyInput
	}
	return json.Unmarshal(trimmed, out, PreserveNumbers, json.RejectUnknownMembers(true))
}

// UnmarshalStrictObject decodes a non-empty JSON object payload into out while
// preserving untyped numeric precision and rejecting unknown struct members.
func UnmarshalStrictObject[T any](body []byte, out *T) error {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return ErrEmptyInput
	}
	if trimmed[0] != '{' {
		return ErrNotObject
	}
	return json.Unmarshal(trimmed, out, PreserveNumbers, json.RejectUnknownMembers(true))
}
