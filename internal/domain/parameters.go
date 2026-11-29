package domain

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"strings"
)

// Parameter is one persisted parameter, including its editing and execution state.
type Parameter[T any] struct {
	Key     string `json:"key" yaml:"key"`
	Value   T      `json:"value" yaml:"value"`
	Enabled bool   `json:"enabled" yaml:"enabled"`
	Comment string `json:"comment,omitempty" yaml:"comment,omitempty"`
}

func (p *Parameter[T]) UnmarshalJSONFrom(decoder *jsontext.Decoder) error {
	var wire struct {
		Key     *string        `json:"key"`
		Value   jsontext.Value `json:"value"`
		Enabled *bool          `json:"enabled"`
		Comment jsontext.Value `json:"comment,omitempty"`
	}
	if err := json.UnmarshalDecode(decoder, &wire, json.RejectUnknownMembers(true)); err != nil {
		return err
	}
	if wire.Key == nil || wire.Enabled == nil || len(wire.Value) == 0 {
		return fmt.Errorf("parameter requires key, value, and boolean enabled")
	}
	var value T
	if _, ok := any(value).(string); ok && string(wire.Value) == "null" {
		return fmt.Errorf("parameter value must be a string")
	}
	if err := json.Unmarshal(wire.Value, &value); err != nil {
		return err
	}
	var comment string
	if len(wire.Comment) > 0 {
		if wire.Comment[0] != '"' {
			return fmt.Errorf("parameter comment must be a string")
		}
		if err := json.Unmarshal(wire.Comment, &comment); err != nil {
			return err
		}
	}
	*p = Parameter[T]{Key: *wire.Key, Value: value, Enabled: *wire.Enabled, Comment: comment}
	return nil
}

// Parameters preserves order, notes, and disabled values. Values is the execution projection.
type Parameters[T any] []Parameter[T]

func (p Parameters[T]) Validate() error {
	seen := make(map[string]bool, len(p))
	for _, entry := range p {
		if entry.Key == "" || strings.TrimSpace(entry.Key) != entry.Key {
			return NewError(CodeInvalidArgument, "parameter keys must be non-empty without surrounding whitespace")
		}
		if seen[entry.Key] {
			return NewError(CodeInvalidArgument, fmt.Sprintf("duplicate parameter %q", entry.Key))
		}
		seen[entry.Key] = true
		if raw, ok := any(entry.Value).(jsontext.Value); ok && !raw.IsValid() {
			return NewError(CodeInvalidArgument, fmt.Sprintf("invalid JSON value for parameter %q", entry.Key))
		}
	}
	return nil
}

func (p Parameters[T]) Values() map[string]T {
	out := make(map[string]T, len(p))
	for _, entry := range p {
		if entry.Enabled {
			out[entry.Key] = entry.Value
		}
	}
	return out
}

func (p Parameters[T]) Clone() Parameters[T] {
	if p == nil {
		return nil
	}
	out := append(Parameters[T]{}, p...)
	for i := range out {
		if raw, ok := any(out[i].Value).(jsontext.Value); ok {
			if value, ok := any(append(jsontext.Value{}, raw...)).(T); ok {
				out[i].Value = value
			}
		}
	}
	return out
}

func (p *Parameters[T]) UnmarshalJSONFrom(decoder *jsontext.Decoder) error {
	if decoder.PeekKind() != '[' {
		return fmt.Errorf("parameters must be an array")
	}
	type wire Parameters[T]
	var entries wire
	if err := json.UnmarshalDecode(decoder, &entries); err != nil {
		return err
	}
	*p = Parameters[T](entries)
	return p.Validate()
}

// ValidateProcessorParameters checks declarations before they are stored or executed.
func ValidateProcessorParameters(specs []ProcessorSpec) error {
	for _, spec := range specs {
		if err := spec.Params.Validate(); err != nil {
			return err
		}
		if spec.Type == "script" {
			for _, entry := range spec.Params {
				if entry.Key == "args" {
					var args Parameters[jsontext.Value]
					if err := json.Unmarshal(entry.Value, &args); err != nil {
						return WrapError(CodeInvalidArgument, "invalid script arguments", err)
					}
				}
			}
		}
	}
	return nil
}
