// Package agentcatalog defines wire schemas for agent catalog contracts.
package agentcatalog

import (
	"slices"

	"github.com/google/jsonschema-go/jsonschema"
)

// SubscriptionSchema returns the closed wire schema for a stored subscription.
func SubscriptionSchema() *jsonschema.Schema {
	return ClosedObject(map[string]*jsonschema.Schema{
		"name":                 StringSchema(),
		"display_name":         StringSchema(),
		"type":                 EnumSchema("remote", "local", "collection"),
		"format":               subscriptionFormatSchema(),
		"content":              StringSchema(),
		"remote":               RemoteInputSchema(),
		"inputs":               ArraySchema(nodeInputSchema()),
		"processors":           ArraySchema(ProcessorSpecSchema()),
		"nodes":                ArraySchema(openObjectSchema()),
		"snapshot_ttl_seconds": BoundedIntegerSchema(0, nil),
		"meta":                 StringMapSchema(),
	}, []string{"name", "type"})
}

// FileSpecSchema returns the closed wire schema for a stored file.
func FileSpecSchema(requireName bool) *jsonschema.Schema {
	required := []string{"kind", "source"}
	if requireName {
		required = []string{"name", "kind", "source"}
	}
	return ClosedObject(map[string]*jsonschema.Schema{
		"name":         StringSchema(),
		"display_name": StringSchema(),
		"kind":         EnumSchema("static", "script", "mihomo", "sing-box", "shadowrocket"),
		"source":       fileSourceSchema(),
		"args":         ParameterSchema(nil),
		"config":       fileConfigSchema(),
		"processors":   ArraySchema(ProcessorSpecSchema()),
		"meta":         StringMapSchema(),
	}, required)
}

// ProcessorSpecSchema returns the shared JSON Schema for a ProcessorSpec entry.
func ProcessorSpecSchema() *jsonschema.Schema {
	return ClosedObject(map[string]*jsonschema.Schema{
		"type":    StringSchema(),
		"stage":   EnumSchema("nodes", "file"),
		"name":    StringSchema(),
		"enabled": {Type: "boolean"},
		"params":  ParameterSchema(nil),
	}, []string{"type"})
}

func fileConfigSchema() *jsonschema.Schema {
	return ClosedObject(map[string]*jsonschema.Schema{
		"subscriptions": ArraySchema(StringSchema()),
		"settings":      openObjectSchema(),
	}, nil)
}

func fileSourceSchema() *jsonschema.Schema {
	return ClosedObject(map[string]*jsonschema.Schema{
		"type":    EnumSchema("inline", "remote"),
		"content": StringSchema(),
		"remote":  RemoteInputSchema(),
	}, nil)
}

// RemoteInputSchema returns the shared JSON Schema for a RemoteInput object.
func RemoteInputSchema() *jsonschema.Schema {
	return ClosedObject(map[string]*jsonschema.Schema{
		"url":               StringSchema(),
		"user_agent":        StringSchema(),
		"proxy":             StringSchema(),
		"timeout_ms":        BoundedIntegerSchema(0, nil),
		"cache_ttl_seconds": BoundedIntegerSchema(0, nil),
	}, []string{"url"})
}

func nodeInputSchema() *jsonschema.Schema {
	return ClosedObject(map[string]*jsonschema.Schema{
		"name":              StringSchema(),
		"type":              nodeInputTypeSchema(),
		"ref":               openObjectSchema(),
		"format":            ParseFormatSchema(),
		"target":            StringSchema(),
		"nodes":             ArraySchema(openObjectSchema()),
		"content":           StringSchema(),
		"path":              StringSchema(),
		"url":               StringSchema(),
		"user_agent":        StringSchema(),
		"proxy":             StringSchema(),
		"timeout_ms":        BoundedIntegerSchema(0, nil),
		"cache_ttl_seconds": BoundedIntegerSchema(0, nil),
		"required":          {Type: "boolean"},
		"meta":              StringMapSchema(),
	}, []string{"name", "type"})
}

// ClosedObject builds a strict JSON Schema object disallowing unknown properties.
func ClosedObject(properties map[string]*jsonschema.Schema, required []string, oneOf ...*jsonschema.Schema) *jsonschema.Schema {
	return &jsonschema.Schema{
		Type:                 "object",
		Properties:           properties,
		Required:             required,
		OneOf:                oneOf,
		AdditionalProperties: falseSchema(),
	}
}

func openObjectSchema() *jsonschema.Schema {
	return &jsonschema.Schema{Type: "object"}
}

// StringSchema returns a string JSON Schema.
func StringSchema() *jsonschema.Schema {
	return &jsonschema.Schema{Type: "string"}
}

// StringMapSchema returns a string-to-string map JSON Schema.
func StringMapSchema() *jsonschema.Schema {
	return &jsonschema.Schema{
		Type:                 "object",
		AdditionalProperties: StringSchema(),
	}
}

// ArraySchema returns an array JSON Schema for the given item schema.
func ArraySchema(items *jsonschema.Schema) *jsonschema.Schema {
	return &jsonschema.Schema{Type: "array", Items: items}
}

// EnumSchema returns a string enum JSON Schema.
func EnumSchema(values ...string) *jsonschema.Schema {
	enum := make([]any, len(values))
	for index, value := range values {
		enum[index] = value
	}
	return &jsonschema.Schema{Type: "string", Enum: enum}
}

// ParseFormatSchema returns the canonical enum of supported node input formats.
func ParseFormatSchema() *jsonschema.Schema {
	return EnumSchema("uri", "uri-list", "base64", "mihomo", "sing-box", "json-nodes")
}

// RenderFormatSchema returns the canonical enum of supported node output formats.
func RenderFormatSchema() *jsonschema.Schema {
	return EnumSchema("base64", "mihomo-proxies", "shadowrocket-proxies", "sing-box-outbounds", "json-nodes", "uri-list")
}

func subscriptionFormatSchema() *jsonschema.Schema {
	return EnumSchema("auto", "uri", "uri-list", "base64", "mihomo", "sing-box", "json-nodes")
}

func nodeInputTypeSchema() *jsonschema.Schema {
	return EnumSchema("inline_nodes", "inline", "local", "remote", "ref", "subscription")
}

// BoundedIntegerSchema returns an integer schema bounded by minimum and optional maximum.
func BoundedIntegerSchema(minimum float64, maximum *float64) *jsonschema.Schema {
	return &jsonschema.Schema{
		Type:    "integer",
		Minimum: &minimum,
		Maximum: maximum,
	}
}

func falseSchema() *jsonschema.Schema {
	return &jsonschema.Schema{Not: &jsonschema.Schema{}}
}

// ParameterSchema describes ordered parameter declarations; disabled values retain their JSON type.
func ParameterSchema(values *jsonschema.Schema) *jsonschema.Schema {
	item := ClosedObject(map[string]*jsonschema.Schema{"key": StringSchema(), "value": {}, "enabled": {Type: "boolean"}, "comment": StringSchema()}, []string{"key", "value", "enabled"})
	item.Properties["key"].Pattern = `^\S(?:[\s\S]*\S)?$`
	result := ArraySchema(item)
	if values == nil {
		return result
	}
	disabled := any(false)
	enabled := any(true)
	item.OneOf = []*jsonschema.Schema{{Properties: map[string]*jsonschema.Schema{"enabled": {Const: &disabled}}}}
	keys := make([]string, 0, len(values.Properties))
	for key := range values.Properties {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		value := values.Properties[key]
		name := any(key)
		item.OneOf = append(item.OneOf, &jsonschema.Schema{Properties: map[string]*jsonschema.Schema{"key": {Const: &name}, "value": value, "enabled": {Const: &enabled}}})
	}
	result.Defs = values.Defs
	return result
}
