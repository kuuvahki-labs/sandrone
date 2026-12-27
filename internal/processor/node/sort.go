package node

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

// SortParams sorts nodes stably. By is a comma-separated list of fields with
// optional + / - prefix to denote ascending / descending order. Default is
// "+name".
type SortParams struct {
	By string `json:"by,omitempty" jsonschema:"Comma-separated node fields with optional plus or minus direction prefixes" default:"+name"`
}

type sortKey struct {
	field string
	desc  bool
}

type sortProc struct {
	keys []sortKey
}

func buildSort(params SortParams) (domain.NodeProcessor, error) {
	raw := cmp.Or(strings.TrimSpace(params.By), "+name")
	keys := []sortKey{}
	for part := range strings.SplitSeq(raw, ",") {
		key := strings.TrimSpace(part)
		if key == "" {
			continue
		}
		k := sortKey{}
		switch key[0] {
		case '-':
			k.desc = true
			key = key[1:]
		case '+':
			key = key[1:]
		}
		k.field = strings.ToLower(strings.TrimSpace(key))
		if k.field == "" {
			return nil, fmt.Errorf("invalid sort key %q", part)
		}
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		return nil, errors.New("sort requires at least one key")
	}
	return &sortProc{keys: keys}, nil
}

func (p *sortProc) Name() string { return "sort" }

func (p *sortProc) ApplyNodes(_ context.Context, in domain.NodeProcessInput) (domain.NodeProcessOutput, error) {
	out := make([]domain.NodeIR, len(in.Nodes))
	copy(out, in.Nodes)
	slices.SortStableFunc(out, func(left, right domain.NodeIR) int {
		for _, k := range p.keys {
			a := fieldValueWide(left, k.field)
			b := fieldValueWide(right, k.field)
			if order := cmp.Compare(a, b); order != 0 {
				if k.desc {
					return -order
				}
				return order
			}
		}
		return 0
	})
	return domain.NodeProcessOutput{Nodes: out}, nil
}
