package domain

import (
	"strings"
	"time"
)

type ResourceRef struct {
	Kind string `json:"kind" yaml:"kind"`
	Name string `json:"name" yaml:"name"`
}

type ResourceSummary struct {
	Kind          string            `json:"kind" yaml:"kind"`
	Type          string            `json:"type,omitempty" yaml:"type,omitempty"`
	Name          string            `json:"name" yaml:"name"`
	DisplayName   string            `json:"display_name,omitempty" yaml:"display_name,omitempty"`
	Size          int64             `json:"size,omitzero" yaml:"size,omitempty"`
	Format        string            `json:"format,omitempty" yaml:"format,omitempty"`
	Target        string            `json:"target,omitempty" yaml:"target,omitempty"`
	Subscriptions []string          `json:"subscriptions,omitempty" yaml:"subscriptions,omitempty"`
	InputCount    int               `json:"input_count,omitzero" yaml:"input_count,omitempty"`
	Processors    []ProcessorSpec   `json:"processors,omitempty" yaml:"processors,omitempty"`
	CreatedAt     time.Time         `json:"created_at,omitzero" yaml:"created_at,omitempty"`
	UpdatedAt     time.Time         `json:"updated_at,omitzero" yaml:"updated_at,omitempty"`
	Meta          map[string]string `json:"meta,omitempty" yaml:"meta,omitempty"`
	Warning       string            `json:"warning,omitempty" yaml:"warning,omitempty"`
}

type ResourceListResult struct {
	Items []ResourceSummary `json:"items" yaml:"items"`
}

// ValidatePublicResourceName enforces that a public resource identifier is a
// non-empty single path segment.
func ValidatePublicResourceName(label, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return NewError(CodeInvalidArgument, label+" is required")
	}
	if strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return NewError(CodeInvalidArgument, label+" must be a single path segment")
	}
	return nil
}
