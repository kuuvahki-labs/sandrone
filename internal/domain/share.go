package domain

import (
	"fmt"
	"maps"
	"strings"
	"time"
)

type Share struct {
	ID             string            `json:"id" yaml:"id"`
	Name           string            `json:"name,omitempty" yaml:"name,omitempty"`
	TargetKind     string            `json:"target_kind" yaml:"target_kind"`
	TargetName     string            `json:"target_name" yaml:"target_name"`
	TargetFormat   string            `json:"target_format,omitempty" yaml:"target_format,omitempty"`
	ContentType    string            `json:"content_type,omitempty" yaml:"content_type,omitempty"`
	CreatedAt      time.Time         `json:"created_at,omitzero" yaml:"created_at,omitempty"`
	UpdatedAt      time.Time         `json:"updated_at,omitzero" yaml:"updated_at,omitempty"`
	ValidFrom      time.Time         `json:"valid_from,omitzero" yaml:"valid_from,omitempty"`
	ValidUntil     time.Time         `json:"valid_until,omitzero" yaml:"valid_until,omitempty"`
	AgeRecipient   string            `json:"age_recipient,omitempty" yaml:"age_recipient,omitempty"`
	LinkArgs       map[string]string `json:"link_args,omitempty" yaml:"link_args,omitempty"`
	LinkArgEnabled map[string]bool   `json:"link_arg_enabled,omitempty" yaml:"link_arg_enabled,omitempty"`
	Meta           map[string]string `json:"meta,omitempty" yaml:"meta,omitempty"`
}

type ShareCreateRequest struct {
	ID             string            `json:"id,omitempty" yaml:"id,omitempty"`
	Name           string            `json:"name,omitempty" yaml:"name,omitempty"`
	TargetKind     string            `json:"target_kind" yaml:"target_kind"`
	TargetName     string            `json:"target_name" yaml:"target_name"`
	TargetFormat   string            `json:"target_format,omitempty" yaml:"target_format,omitempty"`
	ContentType    string            `json:"content_type,omitempty" yaml:"content_type,omitempty"`
	ValidFrom      time.Time         `json:"valid_from,omitzero" yaml:"valid_from,omitempty"`
	ValidUntil     time.Time         `json:"valid_until,omitzero" yaml:"valid_until,omitempty"`
	AgeRecipient   string            `json:"age_recipient,omitempty" yaml:"age_recipient,omitempty"`
	LinkArgs       map[string]string `json:"link_args,omitempty" yaml:"link_args,omitempty"`
	LinkArgEnabled map[string]bool   `json:"link_arg_enabled,omitempty" yaml:"link_arg_enabled,omitempty"`
	Meta           map[string]string `json:"meta,omitempty" yaml:"meta,omitempty"`
}

// ShareLinkArgsPatch replaces the argument definitions when LinkArgs is non-nil
// and changes only the switches named in LinkArgEnabled.
type ShareLinkArgsPatch struct {
	LinkArgs       map[string]string `json:"link_args,omitzero" yaml:"link_args,omitempty"`
	LinkArgEnabled map[string]bool   `json:"link_arg_enabled,omitzero" yaml:"link_arg_enabled,omitempty"`
}

func (s *Share) ApplyLinkArgs(patch ShareLinkArgsPatch) error {
	args := s.LinkArgs
	if patch.LinkArgs != nil {
		for name := range patch.LinkArgs {
			if name == "" || strings.TrimSpace(name) != name {
				return NewError(CodeInvalidArgument, "share link_args keys must be non-empty without surrounding whitespace")
			}
		}
		args = maps.Clone(patch.LinkArgs)
	}
	for name := range patch.LinkArgEnabled {
		if _, ok := args[name]; !ok {
			return NewError(CodeInvalidArgument, fmt.Sprintf("share link_arg_enabled references unknown argument %q", name))
		}
	}
	var disabled map[string]bool
	for name := range args {
		enabled, ok := patch.LinkArgEnabled[name]
		if !ok {
			enabled, ok = s.LinkArgEnabled[name]
		}
		if ok && !enabled {
			if disabled == nil {
				disabled = make(map[string]bool)
			}
			disabled[name] = false
		}
	}
	s.LinkArgs, s.LinkArgEnabled = args, disabled
	return nil
}

type ShareListResult struct {
	Shares        []Share                      `json:"shares" yaml:"shares"`
	Presentations map[string]SharePresentation `json:"-" yaml:"-"`
}

type ShareCreateResult struct {
	Share
	Presentation SharePresentation `json:"-" yaml:"-"`
}

type SharePresentation struct {
	PublicFilename  string            `json:"public_filename" yaml:"public_filename"`
	FormatFilenames map[string]string `json:"format_filenames,omitempty" yaml:"format_filenames,omitempty"`
}

type ShareRenderRequest struct {
	ID                string            `json:"id" yaml:"id"`
	Format            string            `json:"format,omitempty" yaml:"format,omitempty"`
	PresentedFilename string            `json:"presented_filename,omitempty" yaml:"presented_filename,omitempty"`
	Request           RequestInfo       `json:"request,omitempty" yaml:"request,omitempty"`
	Meta              map[string]string `json:"meta,omitempty" yaml:"meta,omitempty"`
}

type ShareRenderResult struct {
	ContentType string            `json:"content_type,omitempty" yaml:"content_type,omitempty"`
	Body        []byte            `json:"body,omitempty" yaml:"body,omitempty"`
	Headers     map[string]string `json:"headers,omitempty" yaml:"headers,omitempty"`
	Status      int               `json:"status,omitzero" yaml:"status,omitempty"`
}
