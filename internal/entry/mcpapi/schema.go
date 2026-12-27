package mcpapi

import (
	"encoding/json/v2"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/kuuvahki-labs/sandrone/internal/agentcatalog"
	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func convertInputSchema() *jsonschema.Schema {
	return agentcatalog.ClosedObject(map[string]*jsonschema.Schema{
		"from_format":       agentcatalog.ParseFormatSchema(),
		"to_format":         agentcatalog.RenderFormatSchema(),
		"content":           agentcatalog.StringSchema(),
		"remote":            agentcatalog.RemoteInputSchema(),
		"remote_batch":      remoteBatchInputSchema(),
		"parse_processors":  agentcatalog.ArraySchema(agentcatalog.ProcessorSpecSchema()),
		"render_processors": agentcatalog.ArraySchema(agentcatalog.ProcessorSpecSchema()),
		"options": agentcatalog.ClosedObject(map[string]*jsonschema.Schema{
			"format": agentcatalog.RenderFormatSchema(),
		}, nil),
		"meta": agentcatalog.StringMapSchema(),
	}, []string{"to_format"},
		&jsonschema.Schema{
			Required: []string{"content", "from_format"},
			Not:      &jsonschema.Schema{AnyOf: []*jsonschema.Schema{{Required: []string{"remote"}}, {Required: []string{"remote_batch"}}}},
		},
		&jsonschema.Schema{
			Required: []string{"remote"},
			Not:      &jsonschema.Schema{AnyOf: []*jsonschema.Schema{{Required: []string{"content"}}, {Required: []string{"remote_batch"}}}},
		},
		&jsonschema.Schema{Required: []string{"remote_batch"}, Not: &jsonschema.Schema{AnyOf: []*jsonschema.Schema{{Required: []string{"content"}}, {Required: []string{"remote"}}}}},
	)
}

func remoteBatchInputSchema() *jsonschema.Schema {
	sources := agentcatalog.ArraySchema(agentcatalog.RemoteInputSchema())
	sources.MinItems = new(1)
	return agentcatalog.ClosedObject(map[string]*jsonschema.Schema{
		"sources":     sources,
		"concurrency": agentcatalog.BoundedIntegerSchema(0, new(float64(domain.MaxRemoteBatchConcurrency))),
	}, []string{"sources"})
}

func getFileInputSchema() *jsonschema.Schema {
	return agentcatalog.ClosedObject(map[string]*jsonschema.Schema{
		"file":    agentcatalog.StringSchema(),
		"mode":    defaultedSchema(agentcatalog.EnumSchema("spec", "source", "render"), "render"),
		"target":  agentcatalog.StringSchema(),
		"args":    agentcatalog.StringMapSchema(),
		"refresh": {Type: "boolean"},
	}, []string{"file"})
}

func subscriptionPreviewInputSchema() *jsonschema.Schema {
	return agentcatalog.ClosedObject(map[string]*jsonschema.Schema{
		"name": agentcatalog.StringSchema(),
		"args": agentcatalog.StringMapSchema(),
	}, []string{"name"})
}

func subscriptionRenderInputSchema() *jsonschema.Schema {
	return agentcatalog.ClosedObject(map[string]*jsonschema.Schema{
		"name":    agentcatalog.StringSchema(),
		"format":  agentcatalog.RenderFormatSchema(),
		"args":    agentcatalog.StringMapSchema(),
		"refresh": {Type: "boolean"},
	}, []string{"name", "format"})
}

func subscriptionTrafficInputSchema() *jsonschema.Schema {
	return agentcatalog.ClosedObject(map[string]*jsonschema.Schema{
		"name":    agentcatalog.StringSchema(),
		"refresh": {Type: "boolean"},
	}, []string{"name"})
}

func deleteSubscriptionInputSchema() *jsonschema.Schema {
	return agentcatalog.ClosedObject(map[string]*jsonschema.Schema{
		"name": agentcatalog.StringSchema(),
	}, []string{"name"})
}

func deleteFileInputSchema() *jsonschema.Schema {
	return agentcatalog.ClosedObject(map[string]*jsonschema.Schema{
		"name": agentcatalog.StringSchema(),
	}, []string{"name"})
}

func listResourcesInputSchema() *jsonschema.Schema {
	maximum := float64(maxResourceListLimit)
	return agentcatalog.ClosedObject(map[string]*jsonschema.Schema{
		"kind":   agentcatalog.EnumSchema("subscription", "file"),
		"cursor": agentcatalog.StringSchema(),
		"limit":  defaultedSchema(agentcatalog.BoundedIntegerSchema(1, &maximum), defaultResourceListLimit),
	}, nil)
}

func inspectInputSchema() *jsonschema.Schema {
	return agentcatalog.ClosedObject(map[string]*jsonschema.Schema{}, nil)
}

func defaultedSchema(schema *jsonschema.Schema, value any) *jsonschema.Schema {
	body, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	schema.Default = body
	return schema
}
