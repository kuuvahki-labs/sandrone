package inidoc

import (
	"bytes"
	"strings"
)

// Model is the JSON-shaped, ordered representation used by consumers that
// need to inspect or construct an INI document without collapsing duplicate
// sections or non-assignment lines.
type Model struct {
	BOM             bool           `json:"bom" jsonschema:"Whether the document starts with a UTF-8 BOM"`
	Newline         string         `json:"newline" jsonschema:"Document newline; must be LF or CRLF"`
	TrailingNewline bool           `json:"trailing_newline" jsonschema:"Whether the rendered document ends with its configured newline"`
	Preamble        []string       `json:"preamble" jsonschema:"Ordered lines before the first section"`
	Sections        []ModelSection `json:"sections" jsonschema:"Ordered physical sections; duplicate names are preserved"`
}

// ModelSection preserves a physical section and its ordered body lines.
type ModelSection struct {
	Name  string   `json:"name" jsonschema:"Canonical non-empty section name"`
	Lines []string `json:"lines" jsonschema:"Ordered raw body lines without newline characters"`
}

// ParseModel parses body into an ordered model. Per-line newline differences
// are intentionally normalized to the document's first observed newline.
func ParseModel(body []byte) (Model, error) {
	doc, err := Parse(body)
	if err != nil {
		return Model{}, err
	}
	model := Model{
		BOM:             doc.bom,
		Newline:         doc.newline,
		TrailingNewline: doc.endsWithNewline(),
		Preamble:        []string{},
		Sections:        []ModelSection{},
	}
	if len(doc.preamble) > 0 {
		model.Preamble = make([]string, len(doc.preamble))
		for index, current := range doc.preamble {
			model.Preamble[index] = current.text
		}
	}
	if len(doc.sections) > 0 {
		model.Sections = make([]ModelSection, len(doc.sections))
		for index, candidate := range doc.sections {
			model.Sections[index] = ModelSection{
				Name:  candidate.name,
				Lines: sectionBodyText(candidate),
			}
		}
	}
	return model, nil
}

// RenderModel validates and renders an ordered model using canonical section
// headers and a single document newline.
func RenderModel(model Model) ([]byte, error) {
	if model.Newline != "\n" && model.Newline != "\r\n" {
		return nil, &Error{Message: `model newline must be "\n" or "\r\n"`}
	}
	if model.Preamble == nil || model.Sections == nil {
		return nil, &Error{Message: "model preamble and sections must be arrays"}
	}

	totalLines := len(model.Preamble) + len(model.Sections)
	totalBytes := 0
	if model.BOM {
		totalBytes += len(utf8BOM)
	}
	for index, value := range model.Preamble {
		if err := validateModelLine(value, "", index+1); err != nil {
			return nil, err
		}
		totalBytes += len(value)
	}
	for _, candidate := range model.Sections {
		name := strings.TrimSpace(candidate.Name)
		if name == "" || name != candidate.Name || strings.ContainsAny(name, "[]\r\n") {
			return nil, &Error{Section: candidate.Name, Message: "invalid model section name"}
		}
		if candidate.Lines == nil {
			return nil, &Error{Section: name, Message: "model section lines must be an array"}
		}
		totalLines += len(candidate.Lines)
		totalBytes += len(name) + 2
		for index, value := range candidate.Lines {
			if err := validateModelLine(value, name, index+1); err != nil {
				return nil, err
			}
			totalBytes += len(value)
		}
	}
	if model.TrailingNewline && totalLines == 0 {
		return nil, &Error{Message: "model trailing_newline requires document content"}
	}
	if totalLines > 0 {
		newlines := totalLines - 1
		if model.TrailingNewline {
			newlines = totalLines
		}
		totalBytes += newlines * len(model.Newline)
	}

	var out bytes.Buffer
	out.Grow(totalBytes)
	if model.BOM {
		out.Write(utf8BOM)
	}
	written := 0
	writeLine := func(parts ...string) {
		for _, part := range parts {
			out.WriteString(part)
		}
		written++
		if written < totalLines || model.TrailingNewline {
			out.WriteString(model.Newline)
		}
	}
	for _, value := range model.Preamble {
		writeLine(value)
	}
	for _, candidate := range model.Sections {
		writeLine("[", candidate.Name, "]")
		for _, value := range candidate.Lines {
			writeLine(value)
		}
	}
	return out.Bytes(), nil
}

func validateModelLine(value, section string, lineNumber int) error {
	if strings.ContainsAny(value, "\r\n") {
		return &Error{Section: section, Line: lineNumber, Message: "model line must not contain a newline"}
	}
	_, header, err := parseHeader(line{text: value, number: lineNumber})
	if err != nil {
		return &Error{Section: section, Line: lineNumber, Message: "model line resembles an invalid section header"}
	}
	if header {
		return &Error{Section: section, Line: lineNumber, Message: "model line must not contain a section header"}
	}
	return nil
}
