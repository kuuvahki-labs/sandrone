package mcpapi

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

type processorSpec struct {
	Type    string                 `json:"type"`
	Stage   domain.Stage           `json:"stage,omitempty"`
	Name    string                 `json:"name,omitempty"`
	Enabled *bool                  `json:"enabled,omitzero"`
	Params  domain.Parameters[any] `json:"params,omitempty"`
}

func (spec processorSpec) domain() (domain.ProcessorSpec, error) {
	params, err := rawParameters(spec.Params)
	if err != nil {
		return domain.ProcessorSpec{}, fmt.Errorf("processor params: %w", err)
	}
	return domain.ProcessorSpec{
		Type:    spec.Type,
		Stage:   spec.Stage,
		Name:    spec.Name,
		Enabled: spec.Enabled,
		Params:  params,
	}, nil
}

func processorSpecsDomain(specs []processorSpec) ([]domain.ProcessorSpec, error) {
	out := make([]domain.ProcessorSpec, len(specs))
	for index, spec := range specs {
		converted, err := spec.domain()
		if err != nil {
			return nil, fmt.Errorf("processor %d: %w", index, err)
		}
		out[index] = converted
	}
	return out, nil
}

func rawParameters(values domain.Parameters[any]) (domain.Parameters[jsontext.Value], error) {
	out := make(domain.Parameters[jsontext.Value], 0, len(values))
	for _, entry := range values {
		body, err := json.Marshal(entry.Value)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", entry.Key, err)
		}
		out = append(out, domain.Parameter[jsontext.Value]{Key: entry.Key, Value: body, Enabled: entry.Enabled, Comment: entry.Comment})
	}
	return out, out.Validate()
}

type fileConfig struct {
	Subscriptions []string       `json:"subscriptions,omitempty"`
	Settings      map[string]any `json:"settings,omitempty"`
}

func (config fileConfig) domain() (*domain.FileConfig, error) {
	var settings jsontext.Value
	if config.Settings != nil {
		body, err := json.Marshal(config.Settings)
		if err != nil {
			return nil, fmt.Errorf("config.settings: %w", err)
		}
		settings = body
	}
	return &domain.FileConfig{
		Subscriptions: config.Subscriptions,
		Settings:      settings,
	}, nil
}

type fileSpec struct {
	Name        string                 `json:"name"`
	DisplayName string                 `json:"display_name,omitempty"`
	Kind        domain.FileKind        `json:"kind"`
	Source      domain.FileSource      `json:"source"`
	Args        domain.Parameters[any] `json:"args,omitempty"`
	Config      *fileConfig            `json:"config,omitzero"`
	Processors  []processorSpec        `json:"processors,omitempty"`
	Meta        map[string]string      `json:"meta,omitempty"`
}

func (spec fileSpec) domain() (domain.FileSpec, error) {
	args, err := rawParameters(spec.Args)
	if err != nil {
		return domain.FileSpec{}, fmt.Errorf("args: %w", err)
	}
	processors, err := processorSpecsDomain(spec.Processors)
	if err != nil {
		return domain.FileSpec{}, err
	}
	var config *domain.FileConfig
	if spec.Config != nil {
		config, err = spec.Config.domain()
		if err != nil {
			return domain.FileSpec{}, err
		}
	}
	return domain.FileSpec{
		Name:        spec.Name,
		DisplayName: spec.DisplayName,
		Kind:        spec.Kind,
		Source:      spec.Source,
		Args:        args,
		Config:      config,
		Processors:  processors,
		Meta:        spec.Meta,
	}, nil
}

type subscription struct {
	Name               string                  `json:"name"`
	DisplayName        string                  `json:"display_name,omitempty"`
	Type               domain.SubscriptionType `json:"type"`
	Format             string                  `json:"format,omitempty"`
	Content            string                  `json:"content,omitempty"`
	Remote             *domain.RemoteInput     `json:"remote,omitzero"`
	Inputs             []domain.NodeInput      `json:"inputs,omitempty"`
	Processors         []processorSpec         `json:"processors,omitempty"`
	Nodes              []domain.NodeIR         `json:"nodes,omitempty"`
	SnapshotTTLSeconds *int                    `json:"snapshot_ttl_seconds,omitzero"`
	Meta               map[string]string       `json:"meta,omitempty"`
}

func (sub subscription) domain() (domain.Subscription, error) {
	processors, err := processorSpecsDomain(sub.Processors)
	if err != nil {
		return domain.Subscription{}, err
	}
	return domain.Subscription{
		Name:               sub.Name,
		DisplayName:        sub.DisplayName,
		Type:               sub.Type,
		Format:             sub.Format,
		Content:            sub.Content,
		Remote:             sub.Remote,
		Inputs:             sub.Inputs,
		Processors:         processors,
		Nodes:              sub.Nodes,
		SnapshotTTLSeconds: sub.SnapshotTTLSeconds,
		Meta:               sub.Meta,
	}, nil
}

type convertInput struct {
	RemoteBatch      *domain.RemoteBatchInput `json:"remote_batch,omitzero"`
	FromFormat       string                   `json:"from_format"`
	ToFormat         string                   `json:"to_format"`
	Content          string                   `json:"content,omitempty"`
	Remote           *domain.RemoteInput      `json:"remote,omitzero"`
	ParseProcessors  []processorSpec          `json:"parse_processors,omitempty"`
	RenderProcessors []processorSpec          `json:"render_processors,omitempty"`
	Options          domain.RenderOptions     `json:"options,omitempty"`
	Meta             map[string]string        `json:"meta,omitempty"`
}

type getFileInput struct {
	File    string            `json:"file"`
	Mode    string            `json:"mode,omitempty"`
	Target  string            `json:"target,omitempty"`
	Args    map[string]string `json:"args,omitempty"`
	Refresh bool              `json:"refresh,omitzero"`
}

type putSubscriptionInput struct {
	subscription
}

type deleteSubscriptionInput struct {
	Name string `json:"name"`
}

type putFileInput struct {
	fileSpec
}

type deleteFileInput struct {
	Name string `json:"name"`
}
