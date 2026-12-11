package service_test

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
	"github.com/kuuvahki-labs/sandrone/internal/probe"
	"github.com/kuuvahki-labs/sandrone/internal/processor"
	"github.com/kuuvahki-labs/sandrone/internal/service"
	"github.com/kuuvahki-labs/sandrone/internal/store"
)

func TestServiceSubscriptionTrafficIsRemoteOnlyAndPreviewDetectsCycles(t *testing.T) {
	sub := base64.StdEncoding.EncodeToString([]byte("ss://YWVzLTEyOC1nY206c2VjcmV0@example.com:8388#remote-node"))
	subServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Subscription-Userinfo", "upload=1024; download=2048; total=10240")
		_, _ = w.Write([]byte(sub))
	}))
	defer subServer.Close()

	ctx := context.Background()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:   "remote/provider",
		Type:   domain.SubscriptionTypeRemote,
		Format: "base64",
		Remote: &domain.RemoteInput{URL: subServer.URL},
		Processors: []domain.ProcessorSpec{{
			Type:  "rename",
			Stage: domain.StageNodes,
			Params: params(t, map[string]any{
				"mode":  "prefix",
				"value": "remote-",
			}),
		}},
	}))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:    "local/raw",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "ss://aes-128-gcm:secret@example.org:8389#local-node",
	}))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name: "groups/live",
		Type: domain.SubscriptionTypeCollection,
		Inputs: []domain.NodeInput{
			{Name: "remote/provider", Type: "subscription", Ref: domain.ResourceRef{Kind: "subscription", Name: "remote/provider"}},
			{Name: "local/raw", Type: "subscription", Ref: domain.ResourceRef{Kind: "subscription", Name: "local/raw"}},
		},
		Processors: []domain.ProcessorSpec{{
			Type:  "filter",
			Stage: domain.StageNodes,
			Params: params(t, map[string]any{
				"action":  "drop",
				"field":   "name",
				"match":   "regex",
				"pattern": "local-node",
			}),
		}},
	}))

	remoteResult, err := svc.SubscriptionTraffic(ctx, domain.SubscriptionTrafficRequest{Name: "remote/provider"})
	require.NoError(t, err)
	require.NotNil(t, remoteResult.Traffic)
	require.Equal(t, "remote/provider", remoteResult.Traffic.SourceName)
	require.Equal(t, int64(3072), remoteResult.Traffic.UsedBytes)

	_, err = svc.SubscriptionTraffic(ctx, domain.SubscriptionTrafficRequest{Name: "local/raw"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "subscription traffic requires remote subscription")

	_, err = svc.SubscriptionTraffic(ctx, domain.SubscriptionTrafficRequest{Name: "groups/live"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "subscription traffic requires remote subscription")

	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name: "groups/a",
		Type: domain.SubscriptionTypeCollection,
		Inputs: []domain.NodeInput{{
			Name: "groups/b",
			Type: "subscription",
			Ref:  domain.ResourceRef{Kind: "subscription", Name: "groups/b"},
		}},
	}))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name: "groups/b",
		Type: domain.SubscriptionTypeCollection,
		Inputs: []domain.NodeInput{{
			Name: "groups/a",
			Type: "subscription",
			Ref:  domain.ResourceRef{Kind: "subscription", Name: "groups/a"},
		}},
	}))
	_, err = svc.PreviewSubscription(ctx, "groups/a")
	require.Error(t, err)
	require.Contains(t, err.Error(), "subscription dependency cycle")
}

func TestServiceSubscriptionScriptProduceSharesCycleDetection(t *testing.T) {
	ctx := context.Background()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	putScripted := func(name, dependency string) {
		require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
			Name: name, Type: domain.SubscriptionTypeLocal, Format: "uri-list",
			Content: "ss://aes-128-gcm:secret@example.com:8388#" + name,
			Processors: []domain.ProcessorSpec{{
				Type: "script", Stage: domain.StageNodes,
				Params: params(t, map[string]any{"source": inlineScriptSource(`function main(input, api) {
  input.nodes = api.subscription.produce("` + dependency + `").nodes;
  return input;
}`)}),
			}},
		}))
	}
	putScripted("script-a", "script-b")
	putScripted("script-b", "script-a")

	_, err := svc.PreviewSubscription(ctx, "script-a")
	require.Error(t, err)
	require.Contains(t, err.Error(), `subscription dependency cycle at "script-a"`)
}

func TestServiceSubscriptionScriptProduceMemoizesByRequestArgs(t *testing.T) {
	ctx := context.Background()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name: "argument-leaf", Type: domain.SubscriptionTypeLocal, Format: "uri-list",
		Content: "ss://aes-128-gcm:secret@example.com:8388#node",
		Processors: []domain.ProcessorSpec{{
			Type: "script", Stage: domain.StageNodes,
			Params: params(t, map[string]any{"source": inlineScriptSource(`function main(input) {
  input.nodes.forEach(function(node) { node.name = input.args.prefix + node.name; });
  return input;
}`)}),
		}},
	}))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name: "argument-parent", Type: domain.SubscriptionTypeLocal, Format: "uri-list",
		Content: "ss://aes-128-gcm:secret@placeholder.example:8388#placeholder",
		Processors: []domain.ProcessorSpec{{
			Type: "script", Stage: domain.StageNodes,
			Params: params(t, map[string]any{"source": inlineScriptSource(`function main(input, api) {
  var first = api.subscription.produce("argument-leaf", {args: {prefix: "first-"}});
  var second = api.subscription.produce("argument-leaf", {args: {prefix: "second-"}});
  input.nodes = first.nodes.concat(second.nodes);
  return input;
}`)}),
		}},
	}))

	preview, err := svc.PreviewSubscription(ctx, "argument-parent")
	require.NoError(t, err)
	require.Equal(t, []string{"first-node", "second-node"}, []string{
		preview.Nodes[0].After.Name,
		preview.Nodes[1].After.Name,
	})
}

func TestServiceProbeProcessorAllowsRuntimeProbeDefaults(t *testing.T) {
	seen := []domain.ProbeRequest{}
	svc := service.New(
		service.WithFS(afero.NewMemMapFs()),
		service.WithProbeEngine(fakeProbeEngine{probe: func(ctx context.Context, req domain.ProbeRequest, nodes []domain.NodeIR, payloads ...probe.Payload) (*domain.ProbeResult, error) {
			seen = append(seen, req)
			return &domain.ProbeResult{
				Results: []domain.NodeProbeResult{{
					NodeName:   "node-a",
					Method:     string(req.Method),
					Core:       req.Core,
					Target:     req.URL,
					Alive:      true,
					DurationMS: 7,
					CheckedAt:  time.Date(2026, 5, 28, 1, 2, 3, 0, time.UTC),
				}},
				Report: domain.Report{Probe: &domain.ProbeReport{Backend: "fake", Method: string(req.Method), Core: req.Core, SuccessCount: 1}},
			}, nil
		}}),
	)
	putProjectSettings(t, svc, context.Background(), func(update *domain.SettingsUpdate) {
		update.ProbeDefaults = domain.ProbeDefaults{
			Method:      "url_test",
			Core:        "mihomo",
			URL:         "https://probe.example/generate_204",
			NTPServer:   "time.example",
			TimeoutMS:   8000,
			Attempts:    2,
			Concurrency: 4,
		}
		update.CacheDefaults.ProbeTTLSeconds = 60
	})
	require.NoError(t, svc.PutSubscription(context.Background(), domain.Subscription{
		Name:    "provider",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "ss://aes-128-gcm:secret@example.com:8388#node-a",
		Processors: []domain.ProcessorSpec{{
			Type:   "probe",
			Stage:  domain.StageNodes,
			Params: params(t, map[string]any{}),
		}},
	}))

	_, err := svc.PreviewSubscription(context.Background(), "provider")
	require.NoError(t, err)

	require.Len(t, seen, 1)
	require.Equal(t, domain.ProbeURLTest, seen[0].Method)
	require.Equal(t, "mihomo", seen[0].Core)
	require.Equal(t, "https://probe.example/generate_204", seen[0].URL)
	require.Equal(t, 8000, seen[0].TimeoutMS)
	require.Equal(t, 2, seen[0].Attempts)
	require.Equal(t, 4, seen[0].Concurrency)
	require.Equal(t, 60, seen[0].CacheTTLSeconds)
}

func TestServiceSubscriptionProcessorsRoundtripAndPreviewOrder(t *testing.T) {
	sub := base64.StdEncoding.EncodeToString([]byte("ss://YWVzLTEyOC1nY206c2VjcmV0@example.com:8388#remote-node"))
	subServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(sub))
	}))
	defer subServer.Close()

	ctx := context.Background()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	subscriptionProcessors := []domain.ProcessorSpec{{
		Type:  "rename",
		Stage: domain.StageNodes,
		Params: params(t, map[string]any{
			"mode":  "prefix",
			"value": "source-",
		}),
	}}
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:       "remote/provider",
		Type:       domain.SubscriptionTypeRemote,
		Format:     "base64",
		Remote:     &domain.RemoteInput{URL: subServer.URL},
		Processors: subscriptionProcessors,
	}))

	storedSource, err := svc.GetSubscription(ctx, "remote/provider")
	require.NoError(t, err)
	require.Len(t, storedSource.Processors, 1)
	require.Equal(t, subscriptionProcessors[0].Type, storedSource.Processors[0].Type)
	require.Equal(t, subscriptionProcessors[0].Stage, storedSource.Processors[0].Stage)
	require.JSONEq(t, string(subscriptionProcessors[0].Params.Values()["mode"]), string(storedSource.Processors[0].Params.Values()["mode"]))
	require.JSONEq(t, string(subscriptionProcessors[0].Params.Values()["value"]), string(storedSource.Processors[0].Params.Values()["value"]))

	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name: "groups/live",
		Type: domain.SubscriptionTypeCollection,
		Inputs: []domain.NodeInput{{
			Name: "provider",
			Type: "subscription",
			Ref:  domain.ResourceRef{Kind: "subscription", Name: "remote/provider"},
		}},
		Processors: []domain.ProcessorSpec{{
			Type:  "rename",
			Stage: domain.StageNodes,
			Params: params(t, map[string]any{
				"mode":  "prefix",
				"value": "collection-",
			}),
		}},
	}))
	result, err := svc.PreviewSubscription(ctx, "groups/live")
	require.NoError(t, err)
	require.Equal(t, 1, result.BeforeCount)
	require.Equal(t, 1, result.AfterCount)
	require.Contains(t, result.Report.Dependencies, domain.ResourceRef{Kind: "subscription", Name: "remote/provider"})
}

func TestServicePreviewSubscriptionDiffsByNodeRuntimeID(t *testing.T) {
	ctx := context.Background()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:    "remote/provider",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "ss://aes-128-gcm:secret@example.com:8388#keep\nss://aes-128-gcm:secret@example.org:8389#drop",
		Processors: []domain.ProcessorSpec{
			{
				Type:  "rename",
				Stage: domain.StageNodes,
				Params: params(t, map[string]any{
					"mode":  "prefix",
					"value": "source-",
				}),
			},
			{
				Type:  "filter",
				Stage: domain.StageNodes,
				Params: params(t, map[string]any{
					"action":  "drop",
					"field":   "name",
					"match":   "regex",
					"pattern": "source-drop",
				}),
			},
		},
	}))

	preview, err := svc.PreviewSubscription(ctx, "remote/provider")
	require.NoError(t, err)

	require.Equal(t, "remote/provider", preview.SubscriptionName)
	require.Equal(t, 2, preview.BeforeCount)
	require.Equal(t, 1, preview.AfterCount)
	require.Equal(t, map[string]int{"added": 0, "modified": 1, "removed": 1, "unchanged": 0}, preview.StatusCounts)
	require.Len(t, preview.Nodes, 2)
	require.Equal(t, "modified", preview.Nodes[0].Status)
	require.NotEmpty(t, preview.Nodes[0].RuntimeID)
	require.NotContains(t, preview.Nodes[0].RuntimeID, "secret")
	require.Equal(t, "keep", preview.Nodes[0].Before.Name)
	require.Equal(t, "source-keep", preview.Nodes[0].After.Name)
	require.Equal(t, "removed", preview.Nodes[1].Status)
	require.Equal(t, "drop", preview.Nodes[1].Before.Name)
	require.Nil(t, preview.Nodes[1].After)
	require.Equal(t, "subscription_preview", preview.Report.Kind)
}

func TestServicePreviewSubscriptionTreatsEmptyHysteriaRoundtripAsSameIdentity(t *testing.T) {
	ctx := context.Background()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:   "local/hysteria",
		Type:   domain.SubscriptionTypeLocal,
		Format: "uri-list",
		Content: "hysteria2://secret@example.com:443?peer=example.com&sni=example.com&alpn=h3#first\n" +
			"hysteria2://secret@example.org:8443?peer=example.org&sni=example.org&alpn=h3#second",
		Processors: []domain.ProcessorSpec{{
			Type:  "script",
			Stage: domain.StageNodes,
			Params: params(t, map[string]any{
				"source": inlineScriptSource(`function main(input) {
  input.nodes.forEach(function(node, index) { node.name = "renamed-" + (index + 1); });
  return input;
}`),
			}),
		}},
	}))

	preview, err := svc.PreviewSubscription(ctx, "local/hysteria")
	require.NoError(t, err)

	require.Equal(t, 2, preview.BeforeCount)
	require.Equal(t, 2, preview.AfterCount)
	require.Equal(t, map[string]int{"added": 0, "modified": 2, "removed": 0, "unchanged": 0}, preview.StatusCounts)
	require.Len(t, preview.Nodes, 2)
	require.Equal(t, "modified", preview.Nodes[0].Status)
	require.Equal(t, "first", preview.Nodes[0].Before.Name)
	require.Equal(t, "renamed-1", preview.Nodes[0].After.Name)
	require.Equal(t, preview.Nodes[0].Before.Server, preview.Nodes[0].After.Server)
	require.Equal(t, preview.Nodes[0].Before.Port, preview.Nodes[0].After.Port)
	require.Equal(t, "modified", preview.Nodes[1].Status)
	require.Equal(t, "second", preview.Nodes[1].Before.Name)
	require.Equal(t, "renamed-2", preview.Nodes[1].After.Name)
	require.Equal(t, preview.Nodes[1].Before.Server, preview.Nodes[1].After.Server)
	require.Equal(t, preview.Nodes[1].Before.Port, preview.Nodes[1].After.Port)
}

func TestServicePreviewSubscriptionTreatsConnectionChangesAsModificationOfSameNode(t *testing.T) {
	ctx := context.Background()
	svc := service.New(
		service.WithFS(afero.NewMemMapFs()),
		service.WithProcessor(func(r *processor.Registry) {
			r.RegisterNode("set_hysteria_auth", func(domain.ProcessorSpec) (domain.NodeProcessor, error) {
				return hysteriaAuthProcessor{}, nil
			})
		}),
	)
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:    "local/hysteria-auth",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "hysteria2://secret@example.com:443?peer=example.com&sni=example.com&alpn=h3#first",
		Processors: []domain.ProcessorSpec{{
			Type:  "set_hysteria_auth",
			Stage: domain.StageNodes,
		}},
	}))

	preview, err := svc.PreviewSubscription(ctx, "local/hysteria-auth")
	require.NoError(t, err)

	require.Equal(t, 1, preview.BeforeCount)
	require.Equal(t, 1, preview.AfterCount)
	require.Equal(t, map[string]int{"added": 0, "modified": 1, "removed": 0, "unchanged": 0}, preview.StatusCounts)
	require.Len(t, preview.Nodes, 1)
	require.Equal(t, "modified", preview.Nodes[0].Status)
	require.Empty(t, preview.Nodes[0].Before.Hysteria.Auth)
	require.Equal(t, "changed", preview.Nodes[0].After.Hysteria.Auth)
}

func TestServicePreviewSubscriptionTracksFilteredRenamedDuplicateConnectionNode(t *testing.T) {
	ctx := context.Background()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:   "local/duplicate-vless",
		Type:   domain.SubscriptionTypeLocal,
		Format: "json-nodes",
		Content: `{"nodes":[
  {"name":"[vless]剩余流量：94.15 GB","type":"vless","server":"example.com","port":443,"uuid":"11111111-1111-1111-1111-111111111111","encryption":"none"},
  {"name":"[vless]US massivegrid 0.1倍","type":"vless","server":"example.com","port":443,"uuid":"11111111-1111-1111-1111-111111111111","encryption":"none"},
  {"name":"[vless]套餐到期：长期有效","type":"vless","server":"example.com","port":443,"uuid":"11111111-1111-1111-1111-111111111111","encryption":"none"}
]}`,
		Processors: []domain.ProcessorSpec{{
			Type:  "script",
			Stage: domain.StageNodes,
			Params: params(t, map[string]any{
				"source": inlineScriptSource(`function main(input) {
  input.nodes = input.nodes
    .filter(function(node) { return !/(剩余流量|套餐到期)/.test(node.name); })
    .map(function(node) { return {...node, name: "🇺🇸 美国 01 0.1× VLESS"}; });
  return input;
}`),
			}),
		}},
	}))

	preview, err := svc.PreviewSubscription(ctx, "local/duplicate-vless")

	require.NoError(t, err)
	require.Equal(t, 3, preview.BeforeCount)
	require.Equal(t, 1, preview.AfterCount)
	require.Equal(t, map[string]int{"added": 0, "modified": 1, "removed": 2, "unchanged": 0}, preview.StatusCounts)
	require.Len(t, preview.Nodes, 3)
	require.Equal(t, "removed", preview.Nodes[0].Status)
	require.Equal(t, "[vless]剩余流量：94.15 GB", preview.Nodes[0].Before.Name)
	require.Equal(t, "modified", preview.Nodes[1].Status)
	require.Equal(t, "[vless]US massivegrid 0.1倍", preview.Nodes[1].Before.Name)
	require.Equal(t, "🇺🇸 美国 01 0.1× VLESS", preview.Nodes[1].After.Name)
	require.Equal(t, "removed", preview.Nodes[2].Status)
	require.Equal(t, "[vless]套餐到期：长期有效", preview.Nodes[2].Before.Name)
	for _, diff := range preview.Nodes {
		if diff.Before != nil {
			require.Empty(t, domain.NodeRuntimeID(*diff.Before))
		}
		if diff.After != nil {
			require.Empty(t, domain.NodeRuntimeID(*diff.After))
		}
	}
}

func TestServicePreviewSubscriptionDoesNotFallbackForRebuiltNode(t *testing.T) {
	ctx := context.Background()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:    "local/rebuilt",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "ss://aes-128-gcm:secret@example.com:8388#original",
		Processors: []domain.ProcessorSpec{{
			Type:  "script",
			Stage: domain.StageNodes,
			Params: params(t, map[string]any{
				"source": inlineScriptSource(`function main(input) {
  const node = input.nodes[0];
  input.nodes = [{
    name: "rebuilt",
    type: node.type,
    server: node.server,
    port: node.port,
    cipher: node.cipher,
    password: node.password
  }];
  return input;
}`),
			}),
		}},
	}))

	preview, err := svc.PreviewSubscription(ctx, "local/rebuilt")

	require.NoError(t, err)
	require.Equal(t, map[string]int{"added": 1, "modified": 0, "removed": 1, "unchanged": 0}, preview.StatusCounts)
	require.Len(t, preview.Nodes, 2)
	require.Equal(t, "added", preview.Nodes[0].Status)
	require.Equal(t, "rebuilt", preview.Nodes[0].After.Name)
	require.Equal(t, "removed", preview.Nodes[1].Status)
	require.Equal(t, "original", preview.Nodes[1].Before.Name)
}

func TestServicePreviewSubscriptionDoesNotShiftDuplicateConnectionIdentityAfterRemoval(t *testing.T) {
	ctx := context.Background()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:   "remote/duplicates",
		Type:   domain.SubscriptionTypeLocal,
		Format: "uri-list",
		Content: "ss://aes-128-gcm:secret@example.com:8388#drop-me\n" +
			"ss://aes-128-gcm:secret@example.com:8388#keep-one\n" +
			"ss://aes-128-gcm:secret@example.com:8388#keep-two",
		Processors: []domain.ProcessorSpec{{
			Type:  "filter",
			Stage: domain.StageNodes,
			Params: params(t, map[string]any{
				"action":  "drop",
				"field":   "name",
				"match":   "regex",
				"pattern": "drop-me",
			}),
		}},
	}))

	preview, err := svc.PreviewSubscription(ctx, "remote/duplicates")
	require.NoError(t, err)

	require.Equal(t, 3, preview.BeforeCount)
	require.Equal(t, 2, preview.AfterCount)
	require.Equal(t, map[string]int{"added": 0, "modified": 0, "removed": 1, "unchanged": 2}, preview.StatusCounts)
	require.Len(t, preview.Nodes, 3)
	require.Equal(t, "removed", preview.Nodes[0].Status)
	require.Equal(t, "drop-me", preview.Nodes[0].Before.Name)
	require.Nil(t, preview.Nodes[0].After)
	require.Equal(t, "unchanged", preview.Nodes[1].Status)
	require.Equal(t, "keep-one", preview.Nodes[1].Before.Name)
	require.Equal(t, "keep-one", preview.Nodes[1].After.Name)
	require.Equal(t, "unchanged", preview.Nodes[2].Status)
	require.Equal(t, "keep-two", preview.Nodes[2].Before.Name)
	require.Equal(t, "keep-two", preview.Nodes[2].After.Name)
}

func TestServicePreviewSubscriptionKeepsInsertedDuplicateConnectionIdentityInPosition(t *testing.T) {
	ctx := context.Background()
	svc := service.New(
		service.WithFS(afero.NewMemMapFs()),
		service.WithProcessor(func(r *processor.Registry) {
			r.RegisterNode("insert_first", func(domain.ProcessorSpec) (domain.NodeProcessor, error) {
				return insertFirstProcessor{}, nil
			})
		}),
	)
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:   "remote/insert",
		Type:   domain.SubscriptionTypeLocal,
		Format: "uri-list",
		Content: "ss://aes-128-gcm:secret@example.com:8388#keep-one\n" +
			"ss://aes-128-gcm:secret@example.com:8388#keep-two",
		Processors: []domain.ProcessorSpec{{
			Type:  "insert_first",
			Stage: domain.StageNodes,
		}},
	}))

	preview, err := svc.PreviewSubscription(ctx, "remote/insert")
	require.NoError(t, err)

	require.Equal(t, map[string]int{"added": 1, "modified": 0, "removed": 0, "unchanged": 2}, preview.StatusCounts)
	require.Len(t, preview.Nodes, 3)
	require.Equal(t, "added", preview.Nodes[0].Status)
	require.Nil(t, preview.Nodes[0].Before)
	require.Equal(t, "inserted", preview.Nodes[0].After.Name)
	require.Equal(t, "unchanged", preview.Nodes[1].Status)
	require.Equal(t, "keep-one", preview.Nodes[1].Before.Name)
	require.Equal(t, "keep-one", preview.Nodes[1].After.Name)
	require.Equal(t, "unchanged", preview.Nodes[2].Status)
	require.Equal(t, "keep-two", preview.Nodes[2].Before.Name)
	require.Equal(t, "keep-two", preview.Nodes[2].After.Name)
}

func TestServicePreviewSubscriptionSortKeepsNodesUnchanged(t *testing.T) {
	ctx := context.Background()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:   "remote/sort",
		Type:   domain.SubscriptionTypeLocal,
		Format: "uri-list",
		Content: "ss://aes-128-gcm:secret@b.example:8388#b\n" +
			"ss://aes-128-gcm:secret@a.example:8389#a\n" +
			"ss://aes-128-gcm:secret@c.example:8390#c",
		Processors: []domain.ProcessorSpec{{
			Type:  "sort",
			Stage: domain.StageNodes,
			Params: params(t, map[string]any{
				"by": "+name",
			}),
		}},
	}))

	preview, err := svc.PreviewSubscription(ctx, "remote/sort")
	require.NoError(t, err)

	require.Equal(t, map[string]int{"added": 0, "modified": 0, "removed": 0, "unchanged": 3}, preview.StatusCounts)
	require.Len(t, preview.Nodes, 3)
	require.Equal(t, []string{"a", "b", "c"}, []string{
		preview.Nodes[0].After.Name,
		preview.Nodes[1].After.Name,
		preview.Nodes[2].After.Name,
	})
	for _, node := range preview.Nodes {
		require.Equal(t, "unchanged", node.Status)
		require.Equal(t, node.Before.Name, node.After.Name)
	}
}

func TestServicePreviewSubscriptionProbeAnnotationKeepsNodesUnchanged(t *testing.T) {
	ctx := context.Background()
	checkedAt := time.Date(2026, 6, 20, 1, 2, 3, 0, time.UTC)
	svc := service.New(
		service.WithFS(afero.NewMemMapFs()),
		service.WithProbeEngine(fakeProbeEngine{probe: func(context.Context, domain.ProbeRequest, []domain.NodeIR, ...probe.Payload) (*domain.ProbeResult, error) {
			return &domain.ProbeResult{
				Results: []domain.NodeProbeResult{{
					NodeName:   "node-a",
					Method:     "tcp_connect",
					Alive:      true,
					DurationMS: 11,
					CheckedAt:  checkedAt,
				}},
			}, nil
		}}),
	)
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:    "remote/probe",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "ss://aes-128-gcm:secret@example.com:8388#node-a",
		Processors: []domain.ProcessorSpec{{
			Type:  "probe",
			Stage: domain.StageNodes,
			Params: params(t, map[string]any{
				"method":   "tcp_connect",
				"annotate": true,
			}),
		}},
	}))

	preview, err := svc.PreviewSubscription(ctx, "remote/probe")
	require.NoError(t, err)

	require.Equal(t, map[string]int{"added": 0, "modified": 0, "removed": 0, "unchanged": 1}, preview.StatusCounts)
	require.Len(t, preview.Nodes, 1)
	require.Equal(t, "unchanged", preview.Nodes[0].Status)
	require.Equal(t, "node-a", preview.Nodes[0].Before.Name)
	require.Equal(t, "node-a", preview.Nodes[0].After.Name)
	require.Equal(t, "node-a", preview.Nodes[0].TargetNames["shadowrocket"])
}

func TestSavedSubscriptionCachesStayInTheirCanonicalResourceScopes(t *testing.T) {
	ctx := context.Background()
	fs := afero.NewMemMapFs()
	resourceStore := store.NewFSStore(fs)
	var calls [][]string
	svc := service.New(
		service.WithStore(resourceStore),
		service.WithProbeEngine(fakeProbeEngine{probe: func(_ context.Context, req domain.ProbeRequest, nodes []domain.NodeIR, _ ...probe.Payload) (*domain.ProbeResult, error) {
			servers := make([]string, len(nodes))
			results := make([]domain.NodeProbeResult, len(nodes))
			for index, node := range nodes {
				servers[index] = node.Server
				results[index] = domain.NodeProbeResult{Method: string(req.Method), Alive: true, CheckedAt: time.Now()}
			}
			calls = append(calls, servers)
			return &domain.ProbeResult{Results: results}, nil
		}}),
	)
	probeProcessor := domain.ProcessorSpec{
		Type: "probe", Stage: domain.StageNodes,
		Params: params(t, map[string]any{"method": "tcp_connect", "cache_ttl_seconds": 60}),
	}
	putLeaf := func(name, server string) {
		require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
			Name: name, Type: domain.SubscriptionTypeLocal, Format: "uri-list",
			Content:    "ss://aes-128-gcm:secret@" + server + ":8388#" + name,
			Processors: []domain.ProcessorSpec{probeProcessor},
		}))
	}
	putLeaf("B", "b.example")
	putLeaf("C", "c.example")
	a := domain.Subscription{
		Name: "A", Type: domain.SubscriptionTypeCollection,
		Inputs: []domain.NodeInput{
			{Name: "child-b", Type: "subscription", Ref: domain.ResourceRef{Kind: "subscription", Name: "B"}, Required: true},
			{Name: "child-c", Type: "subscription", Ref: domain.ResourceRef{Kind: "subscription", Name: "C"}, Required: true},
		},
		Processors: []domain.ProcessorSpec{probeProcessor},
	}
	require.NoError(t, svc.PutSubscription(ctx, a))

	_, err := svc.PreviewSubscription(ctx, "A")
	require.NoError(t, err)
	require.Equal(t, [][]string{{"b.example"}, {"c.example"}, {"b.example", "c.example"}}, calls)
	_, err = svc.PreviewSubscription(ctx, "A")
	require.NoError(t, err)
	require.Len(t, calls, 3)

	a.DisplayName = "renamed display"
	require.NoError(t, svc.PutSubscription(ctx, a))
	_, err = svc.PreviewSubscription(ctx, "A")
	require.NoError(t, err)
	require.Len(t, calls, 3)

	putLeaf("B", "changed.example")
	_, err = svc.PreviewSubscription(ctx, "A")
	require.NoError(t, err)
	require.Equal(t, [][]string{
		{"b.example"}, {"c.example"}, {"b.example", "c.example"},
		{"changed.example"}, {"changed.example"},
	}, calls)

	for _, name := range []string{"A", "B", "C"} {
		_, err := resourceStore.Stat(ctx, "cache/probe/subscriptions/"+name+".json")
		require.NoError(t, err)
	}
}

func TestServicePreviewSubscriptionSkipsProbeForDuplicateNodeNames(t *testing.T) {
	ctx := context.Background()
	probeCalls := 0
	svc := service.New(
		service.WithFS(afero.NewMemMapFs()),
		service.WithProbeEngine(fakeProbeEngine{probe: func(context.Context, domain.ProbeRequest, []domain.NodeIR, ...probe.Payload) (*domain.ProbeResult, error) {
			probeCalls++
			return nil, nil
		}}),
	)
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:   "local/duplicate-names",
		Type:   domain.SubscriptionTypeLocal,
		Format: "uri-list",
		Content: "ss://aes-128-gcm:secret@one.example:8388#same\n" +
			"ss://aes-128-gcm:secret@two.example:8388#same",
		Processors: []domain.ProcessorSpec{{
			Type:  "probe",
			Stage: domain.StageNodes,
			Params: params(t, map[string]any{
				"method":   "url_test",
				"annotate": true,
			}),
		}},
	}))

	preview, err := svc.PreviewSubscription(ctx, "local/duplicate-names")

	require.NoError(t, err)
	require.Zero(t, probeCalls)
	require.Equal(t, 2, preview.BeforeCount)
	require.Equal(t, 2, preview.AfterCount)
	require.Equal(t, map[string]int{"added": 0, "modified": 0, "removed": 0, "unchanged": 2}, preview.StatusCounts)
	require.Len(t, preview.Report.Warnings, 1)
	require.Equal(t, domain.Warning{
		Code:    "probe_skipped_duplicate_node_names",
		Message: "probe skipped because duplicate node names were detected: groups=1 affected_nodes=2",
		Source:  "probe",
	}, preview.Report.Warnings[0])
}

type insertFirstProcessor struct{}

func (insertFirstProcessor) Name() string { return "insert_first" }

func (insertFirstProcessor) ApplyNodes(_ context.Context, in domain.NodeProcessInput) (domain.NodeProcessOutput, error) {
	out := append([]domain.NodeIR{}, in.Nodes...)
	inserted := out[0]
	domain.ClearNodeRuntimeID(&inserted)
	inserted.Name = "inserted"
	out = append([]domain.NodeIR{inserted}, out...)
	return domain.NodeProcessOutput{Nodes: out}, nil
}

type hysteriaAuthProcessor struct{}

func (hysteriaAuthProcessor) Name() string { return "set_hysteria_auth" }

func (hysteriaAuthProcessor) ApplyNodes(_ context.Context, in domain.NodeProcessInput) (domain.NodeProcessOutput, error) {
	out := append([]domain.NodeIR{}, in.Nodes...)
	for i := range out {
		hysteria := out[i].Hysteria
		if hysteria == nil {
			hysteria = &domain.HysteriaOptions{}
		} else {
			copy := *hysteria
			hysteria = &copy
		}
		hysteria.Auth = "changed"
		out[i].Hysteria = hysteria
	}
	return domain.NodeProcessOutput{Nodes: out}, nil
}

func TestServicePreviewSubscriptionWithoutProcessorsLeavesNodesUnchanged(t *testing.T) {
	ctx := context.Background()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:    "local/raw",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "ss://aes-128-gcm:secret@example.com:8388#node-a",
	}))

	preview, err := svc.PreviewSubscription(ctx, "local/raw")
	require.NoError(t, err)

	require.Equal(t, 1, preview.BeforeCount)
	require.Equal(t, 1, preview.AfterCount)
	require.Equal(t, map[string]int{"added": 0, "modified": 0, "removed": 0, "unchanged": 1}, preview.StatusCounts)
	require.Len(t, preview.Nodes, 1)
	require.Equal(t, "unchanged", preview.Nodes[0].Status)
	require.Equal(t, "node-a", preview.Nodes[0].Before.Name)
	require.Equal(t, "node-a", preview.Nodes[0].After.Name)
}

func TestServicePreviewRemoteSubscriptionFetchesLatestWithoutWritingSnapshot(t *testing.T) {
	ctx := context.Background()
	body := "ss://aes-128-gcm:secret@example.com:8388#first"
	subServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer subServer.Close()

	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:   "remote/live",
		Type:   domain.SubscriptionTypeRemote,
		Format: "uri-list",
		Remote: &domain.RemoteInput{URL: subServer.URL},
	}))

	first, err := svc.PreviewSubscription(ctx, "remote/live")
	require.NoError(t, err)
	require.Equal(t, "first", first.Nodes[0].Before.Name)

	body = "ss://aes-128-gcm:secret@example.com:8388#second"
	second, err := svc.PreviewSubscription(ctx, "remote/live")
	require.NoError(t, err)
	require.Equal(t, "second", second.Nodes[0].Before.Name)

	stored, err := svc.GetSubscription(ctx, "remote/live")
	require.NoError(t, err)
	require.Empty(t, stored.Content)
	require.NotNil(t, stored.Remote)
	require.Equal(t, subServer.URL, stored.Remote.URL)
	subscriptions, err := svc.ListSubscriptions(ctx)
	require.NoError(t, err)
	require.Len(t, subscriptions.Items, 1)
}

func TestServicePreviewRemoteSubscriptionAutoFormatDetectsFetchedContent(t *testing.T) {
	ctx := context.Background()
	body := base64.StdEncoding.EncodeToString([]byte("ss://YWVzLTEyOC1nY206c2VjcmV0@example.com:8388#auto-node"))
	subServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer subServer.Close()

	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:   "aa",
		Type:   domain.SubscriptionTypeRemote,
		Format: "auto",
		Remote: &domain.RemoteInput{URL: subServer.URL},
		Processors: []domain.ProcessorSpec{{
			Type:  "quick_settings",
			Stage: domain.StageNodes,
		}},
	}))

	preview, err := svc.PreviewSubscription(ctx, "aa")
	require.NoError(t, err)

	require.Equal(t, "aa", preview.SubscriptionName)
	require.Equal(t, "auto", preview.Format)
	require.Equal(t, 1, preview.BeforeCount)
	require.Equal(t, 1, preview.AfterCount)
	require.Len(t, preview.Nodes, 1)
	require.Equal(t, "auto-node", preview.Nodes[0].Before.Name)
	require.Equal(t, "unchanged", preview.Nodes[0].Status)
}

func TestServiceSubscriptionTrafficIncludesRemoteHeadersAndPreviewStillWorks(t *testing.T) {
	ctx := context.Background()
	subServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Subscription-Userinfo", "upload=1024; download=2048; total=10240; expire=1780272000; reset_day=14")
		w.Header().Set("Profile-Web-Page-Url", "https://panel.example.test")
		w.Header().Set("Plan-Name", "VIP 1")
		_, _ = w.Write([]byte("ss://aes-128-gcm:secret@example.com:8388#remote-node"))
	}))
	defer subServer.Close()

	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:   "remote/provider",
		Type:   domain.SubscriptionTypeRemote,
		Format: "uri-list",
		Remote: &domain.RemoteInput{URL: subServer.URL},
	}))

	result, err := svc.SubscriptionTraffic(ctx, domain.SubscriptionTrafficRequest{Name: "remote/provider", Refresh: true})
	require.NoError(t, err)
	require.NotNil(t, result.Traffic)
	traffic := result.Traffic
	require.Equal(t, "remote/provider", traffic.SourceName)
	require.Equal(t, subServer.URL, traffic.SourceURL)
	require.Equal(t, int64(1024), traffic.UploadBytes)
	require.Equal(t, int64(2048), traffic.DownloadBytes)
	require.Equal(t, int64(3072), traffic.UsedBytes)
	require.NotNil(t, traffic.TotalBytes)
	require.Equal(t, int64(10240), *traffic.TotalBytes)
	require.NotNil(t, traffic.RemainingBytes)
	require.Equal(t, int64(7168), *traffic.RemainingBytes)
	require.Equal(t, "2026-06-01T00:00:00Z", traffic.ExpiresAt)
	require.NotNil(t, traffic.ResetDay)
	require.Equal(t, 14, *traffic.ResetDay)
	require.Equal(t, "https://panel.example.test", traffic.AppURL)
	require.Equal(t, "VIP 1", traffic.PlanName)

	preview, err := svc.PreviewSubscription(ctx, "remote/provider")
	require.NoError(t, err)
	require.Equal(t, 1, preview.BeforeCount)
	require.Equal(t, 1, preview.AfterCount)
}

func TestServiceSubscriptionTrafficDoesNotParseNodeBody(t *testing.T) {
	ctx := context.Background()
	subServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Subscription-Userinfo", "upload=1024; download=2048; total=10240")
		_, _ = w.Write([]byte("not a node subscription"))
	}))
	defer subServer.Close()

	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name: "remote/headers", Type: domain.SubscriptionTypeRemote, Format: "uri-list",
		Remote: &domain.RemoteInput{URL: subServer.URL},
	}))

	result, err := svc.SubscriptionTraffic(ctx, domain.SubscriptionTrafficRequest{Name: "remote/headers", Refresh: true})
	require.NoError(t, err)
	require.NotNil(t, result.Traffic)
	require.Equal(t, int64(3072), result.Traffic.UsedBytes)
}

func TestServiceSubscriptionTrafficNoFlowFragmentSuppressesTraffic(t *testing.T) {
	ctx := context.Background()
	subServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Subscription-Userinfo", "upload=1024; download=2048; total=10240")
		_, _ = w.Write([]byte("ss://aes-128-gcm:secret@example.com:8388#remote-node"))
	}))
	defer subServer.Close()

	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:   "remote/noflow",
		Type:   domain.SubscriptionTypeRemote,
		Format: "uri-list",
		Remote: &domain.RemoteInput{URL: subServer.URL + "#noFlow&token=secret"},
	}))

	result, err := svc.SubscriptionTraffic(ctx, domain.SubscriptionTrafficRequest{Name: "remote/noflow", Refresh: true})
	require.NoError(t, err)
	require.Nil(t, result.Traffic)
}

func TestServiceSubscriptionTrafficDoesNotPersistNodesReportsOrLastReport(t *testing.T) {
	sub := base64.StdEncoding.EncodeToString([]byte("ss://YWVzLTEyOC1nY206c2VjcmV0@example.com:8388#remote-node"))
	subServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Subscription-Userinfo", "upload=1024; download=2048; total=10240")
		_, _ = w.Write([]byte(sub))
	}))
	defer subServer.Close()

	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(context.Background(), domain.Subscription{
		Name:   "remote/provider",
		Type:   domain.SubscriptionTypeRemote,
		Format: "base64",
		Remote: &domain.RemoteInput{URL: subServer.URL},
		Meta:   map[string]string{"origin": "remote"},
	}))
	require.NoError(t, svc.PutSubscription(context.Background(), domain.Subscription{
		Name: "collections/live",
		Type: domain.SubscriptionTypeCollection,
		Inputs: []domain.NodeInput{{
			Name: "provider",
			Type: "subscription",
			Ref:  domain.ResourceRef{Kind: "subscription", Name: "remote/provider"},
		}},
		Processors: []domain.ProcessorSpec{{
			Type:  "rename",
			Stage: domain.StageNodes,
			Params: params(t, map[string]any{
				"mode":  "prefix",
				"value": "live-",
			}),
		}},
		Meta: map[string]string{"profile": "default"},
	}))

	result, err := svc.SubscriptionTraffic(context.Background(), domain.SubscriptionTrafficRequest{Name: "remote/provider", Refresh: true})
	require.NoError(t, err)
	require.NotNil(t, result.Traffic)

	stored, err := svc.GetSubscription(context.Background(), "remote/provider")
	require.NoError(t, err)
	require.Empty(t, stored.Nodes)
	require.Equal(t, "remote", stored.Meta["origin"])
}

func TestServiceSubscriptionTrafficReusesRemoteFetchUntilForcedRefresh(t *testing.T) {
	ctx := context.Background()
	body := "ss://aes-128-gcm:secret@example.com:8388#first"
	upload := "1024"
	calls := 0
	subServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Subscription-Userinfo", "upload="+upload+"; download=2048; total=10240")
		_, _ = w.Write([]byte(body))
	}))
	defer subServer.Close()

	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	putProjectSettings(t, svc, ctx, func(update *domain.SettingsUpdate) {
		update.CacheDefaults.FetchTTLSeconds = 3600
	})
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:   "remote/live",
		Type:   domain.SubscriptionTypeRemote,
		Format: "uri-list",
		Remote: &domain.RemoteInput{URL: subServer.URL},
	}))

	first, err := svc.SubscriptionTraffic(ctx, domain.SubscriptionTrafficRequest{Name: "remote/live"})
	require.NoError(t, err)
	require.NotNil(t, first.Traffic)
	require.Equal(t, int64(1024), first.Traffic.UploadBytes)

	body = "ss://aes-128-gcm:secret@example.com:8388#first\nss://aes-128-gcm:secret@example.org:8389#second"
	upload = "4096"
	reused, err := svc.SubscriptionTraffic(ctx, domain.SubscriptionTrafficRequest{Name: "remote/live"})
	require.NoError(t, err)
	require.Equal(t, int64(1024), reused.Traffic.UploadBytes)
	require.Equal(t, 1, calls)

	fresh, err := svc.SubscriptionTraffic(ctx, domain.SubscriptionTrafficRequest{Name: "remote/live", Refresh: true})
	require.NoError(t, err)
	require.Equal(t, int64(4096), fresh.Traffic.UploadBytes)
	require.Equal(t, 2, calls)
}

func TestServiceSubscriptionPreviewCachesUntilForcedRefresh(t *testing.T) {
	ctx := context.Background()
	body := "ss://aes-128-gcm:secret@example.com:8388#first"
	calls := 0
	subServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = w.Write([]byte(body))
	}))
	defer subServer.Close()

	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	putProjectSettings(t, svc, ctx, func(update *domain.SettingsUpdate) {
		update.CacheDefaults.FetchTTLSeconds = 3600
	})
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:   "remote/live",
		Type:   domain.SubscriptionTypeRemote,
		Format: "uri-list",
		Remote: &domain.RemoteInput{URL: subServer.URL},
	}))

	first, err := svc.PreviewSubscriptionRequest(ctx, domain.SubscriptionPreviewRequest{Name: "remote/live"})
	require.NoError(t, err)
	require.Equal(t, 1, first.AfterCount)

	body += "\nss://aes-128-gcm:secret@example.org:8389#second"
	cached, err := svc.PreviewSubscriptionRequest(ctx, domain.SubscriptionPreviewRequest{Name: "remote/live"})
	require.NoError(t, err)
	require.Equal(t, 1, cached.AfterCount)
	require.Equal(t, 1, calls)

	fresh, err := svc.PreviewSubscriptionRequest(ctx, domain.SubscriptionPreviewRequest{Name: "remote/live", Refresh: true})
	require.NoError(t, err)
	require.Equal(t, 2, fresh.AfterCount)
	require.Equal(t, 2, calls)
}

func TestServiceSubscriptionPreviewCachesOnlySuccessfulRemoteContent(t *testing.T) {
	ctx := t.Context()
	body := "temporary upstream error"
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()

	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	putProjectSettings(t, svc, ctx, func(update *domain.SettingsUpdate) {
		update.CacheDefaults.FetchTTLSeconds = 60
	})
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:   "remote/recovery",
		Type:   domain.SubscriptionTypeRemote,
		Format: "uri-list",
		Remote: &domain.RemoteInput{URL: server.URL},
	}))

	_, err := svc.PreviewSubscription(ctx, "remote/recovery")
	require.Error(t, err)

	body = "ss://aes-128-gcm:secret@example.com:8388#recovered"
	recovered, err := svc.PreviewSubscription(ctx, "remote/recovery")
	require.NoError(t, err)
	require.Equal(t, "recovered", recovered.Nodes[0].After.Name)

	body = "ss://aes-128-gcm:secret@example.com:8388#new-upstream-value"
	cached, err := svc.PreviewSubscription(ctx, "remote/recovery")
	require.NoError(t, err)
	require.Equal(t, "recovered", cached.Nodes[0].After.Name)
	require.Equal(t, 2, calls)
}

func TestServiceSubscriptionPreviewFailedRefreshPreservesLastSuccessfulRemoteContent(t *testing.T) {
	ctx := t.Context()
	body := "ss://aes-128-gcm:secret@example.com:8388#stable"
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()

	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	putProjectSettings(t, svc, ctx, func(update *domain.SettingsUpdate) {
		update.CacheDefaults.FetchTTLSeconds = 60
	})
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:   "remote/stable",
		Type:   domain.SubscriptionTypeRemote,
		Format: "uri-list",
		Remote: &domain.RemoteInput{URL: server.URL},
	}))

	first, err := svc.PreviewSubscription(ctx, "remote/stable")
	require.NoError(t, err)
	require.Equal(t, "stable", first.Nodes[0].After.Name)

	body = "temporary upstream error"
	_, err = svc.PreviewSubscriptionRequest(ctx, domain.SubscriptionPreviewRequest{Name: "remote/stable", Refresh: true})
	require.Error(t, err)

	cached, err := svc.PreviewSubscription(ctx, "remote/stable")
	require.NoError(t, err)
	require.Equal(t, "stable", cached.Nodes[0].After.Name)
	require.Equal(t, 2, calls)
}

func TestServiceSubscriptionPreviewValidRefreshReplacesCacheBeforeProcessorFailure(t *testing.T) {
	ctx := t.Context()
	body := "ss://aes-128-gcm:secret@example.com:8388#original"
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()

	processorFails := false
	svc := service.New(
		service.WithFS(afero.NewMemMapFs()),
		service.WithProcessor(func(registry *processor.Registry) {
			registry.RegisterNode("toggle_error", func(domain.ProcessorSpec) (domain.NodeProcessor, error) {
				return &toggleErrorProcessor{fails: &processorFails}, nil
			})
		}),
	)
	putProjectSettings(t, svc, ctx, func(update *domain.SettingsUpdate) {
		update.CacheDefaults.FetchTTLSeconds = 60
	})
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:   "remote/processor-failure",
		Type:   domain.SubscriptionTypeRemote,
		Format: "uri-list",
		Remote: &domain.RemoteInput{URL: server.URL},
		Processors: []domain.ProcessorSpec{{
			Type: "toggle_error", Stage: domain.StageNodes,
		}},
	}))

	original, err := svc.PreviewSubscription(ctx, "remote/processor-failure")
	require.NoError(t, err)
	require.Equal(t, "original", original.Nodes[0].After.Name)

	body = "ss://aes-128-gcm:secret@example.com:8388#refreshed"
	processorFails = true
	_, err = svc.PreviewSubscriptionRequest(ctx, domain.SubscriptionPreviewRequest{
		Name: "remote/processor-failure", Refresh: true,
	})
	require.ErrorContains(t, err, "processor failed")

	body = "temporary upstream error"
	processorFails = false
	cached, err := svc.PreviewSubscription(ctx, "remote/processor-failure")
	require.NoError(t, err)
	require.Equal(t, "refreshed", cached.Nodes[0].After.Name)
	require.Equal(t, 2, calls)
}

func TestServiceSubscriptionTrafficDoesNotCacheInvalidNodeBody(t *testing.T) {
	ctx := t.Context()
	body := "temporary upstream error"
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Header().Set("Subscription-Userinfo", "upload=1024; download=2048; total=10240")
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()

	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	putProjectSettings(t, svc, ctx, func(update *domain.SettingsUpdate) {
		update.CacheDefaults.FetchTTLSeconds = 60
	})
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:   "remote/traffic-recovery",
		Type:   domain.SubscriptionTypeRemote,
		Format: "uri-list",
		Remote: &domain.RemoteInput{URL: server.URL},
	}))

	traffic, err := svc.SubscriptionTraffic(ctx, domain.SubscriptionTrafficRequest{Name: "remote/traffic-recovery"})
	require.NoError(t, err)
	require.NotNil(t, traffic.Traffic)

	body = "ss://aes-128-gcm:secret@example.com:8388#recovered"
	preview, err := svc.PreviewSubscription(ctx, "remote/traffic-recovery")
	require.NoError(t, err)
	require.Equal(t, "recovered", preview.Nodes[0].After.Name)
	require.Equal(t, 2, calls)
}

func TestSavedRemoteFetchCacheIsResourceLocal(t *testing.T) {
	ctx := context.Background()
	calls := 0
	subServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		_, _ = w.Write([]byte("ss://aes-128-gcm:secret@example.com:8388#node"))
	}))
	defer subServer.Close()

	fs := afero.NewMemMapFs()
	resourceStore := store.NewFSStore(fs)
	svc := service.New(service.WithStore(resourceStore))
	putProjectSettings(t, svc, ctx, func(update *domain.SettingsUpdate) {
		update.CacheDefaults.FetchTTLSeconds = 60
	})
	for _, name := range []string{"A", "B"} {
		require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
			Name: name, Type: domain.SubscriptionTypeRemote, Format: "uri-list",
			Remote: &domain.RemoteInput{URL: subServer.URL},
		}))
	}

	_, err := svc.PreviewSubscription(ctx, "A")
	require.NoError(t, err)
	_, err = svc.PreviewSubscription(ctx, "B")
	require.NoError(t, err)
	_, err = svc.PreviewSubscription(ctx, "A")
	require.NoError(t, err)
	require.Equal(t, 2, calls)
	for _, name := range []string{"A", "B"} {
		_, err := resourceStore.Stat(ctx, "cache/fetch/subscriptions/"+name+".json")
		require.NoError(t, err)
	}
}

type toggleErrorProcessor struct {
	fails *bool
}

func (*toggleErrorProcessor) Name() string { return "toggle_error" }

func (p *toggleErrorProcessor) ApplyNodes(_ context.Context, input domain.NodeProcessInput) (domain.NodeProcessOutput, error) {
	if *p.fails {
		return domain.NodeProcessOutput{}, errors.New("processor failed")
	}
	return domain.NodeProcessOutput{Nodes: slices.Clone(input.Nodes)}, nil
}

func TestServicePreviewSubscriptionCollectionInputsProbeAndSnapshotCache(t *testing.T) {
	ctx := context.Background()
	brokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "gone", http.StatusNotFound)
	}))
	defer brokenServer.Close()

	checkedAt := time.Date(2026, 8, 12, 9, 30, 0, 0, time.UTC)
	probeCalls := 0
	svc := service.New(
		service.WithFS(afero.NewMemMapFs()),
		service.WithProbeEngine(fakeProbeEngine{probe: func(_ context.Context, req domain.ProbeRequest, nodes []domain.NodeIR, _ ...probe.Payload) (*domain.ProbeResult, error) {
			probeCalls++
			results := make([]domain.NodeProbeResult, len(nodes))
			for index, node := range nodes {
				alive := strings.Contains(node.Server, "alive")
				item := domain.NodeProbeResult{
					RuntimeID: domain.NodeRuntimeID(node),
					NodeName:  node.Name,
					Method:    string(req.Method),
					Core:      req.Core,
					Alive:     alive,
					CheckedAt: checkedAt,
				}
				if alive {
					item.DurationMS = 42
				} else {
					item.ErrorCode = string(domain.CodeProbeTimeout)
					item.Error = "i/o timeout"
				}
				results[index] = item
			}
			return &domain.ProbeResult{
				Results: results,
				Report: domain.Report{
					Probe: &domain.ProbeReport{
						Method: string(req.Method),
						Core:   req.Core,
					},
				},
			}, nil
		}}),
	)

	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:   "healthy",
		Type:   domain.SubscriptionTypeLocal,
		Format: "uri-list",
		Content: "ss://aes-128-gcm:secret@alive-1.example:8388#hk-alive\n" +
			"ss://aes-128-gcm:secret@dead-1.example:8388#hk-dead",
	}))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:    "zombie",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "ss://aes-128-gcm:secret@dead-2.example:8388#sg-dead",
	}))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:   "broken",
		Type:   domain.SubscriptionTypeRemote,
		Format: "uri-list",
		Remote: &domain.RemoteInput{URL: brokenServer.URL},
	}))

	ttl := 60
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:               "bundle",
		Type:               domain.SubscriptionTypeCollection,
		SnapshotTTLSeconds: &ttl,
		Inputs: []domain.NodeInput{
			{Name: "healthy", Type: "subscription", Ref: domain.ResourceRef{Kind: "subscription", Name: "healthy"}},
			{Name: "zombie", Type: "subscription", Ref: domain.ResourceRef{Kind: "subscription", Name: "zombie"}},
			{Name: "broken", Type: "subscription", Ref: domain.ResourceRef{Kind: "subscription", Name: "broken"}},
			{Name: "healthy-copy", Type: "subscription", Ref: domain.ResourceRef{Kind: "subscription", Name: "healthy"}},
		},
		Processors: []domain.ProcessorSpec{
			{
				Type:  "dedup",
				Stage: domain.StageNodes,
				Params: params(t, map[string]any{
					"strategy": "connection",
				}),
			},
			{
				Type:  "probe",
				Stage: domain.StageNodes,
				Params: params(t, map[string]any{
					"method":    "url_test",
					"fail_mode": "drop",
					"annotate":  false,
				}),
			},
		},
	}))

	first, err := svc.PreviewSubscription(ctx, "bundle")
	require.NoError(t, err)
	require.Equal(t, "miss", first.SnapshotCacheStatus)
	require.Equal(t, 1, probeCalls)
	assertBundleCollectionPreview(t, first, checkedAt)

	second, err := svc.PreviewSubscription(ctx, "bundle")
	require.NoError(t, err)
	require.Equal(t, "hit", second.SnapshotCacheStatus)
	require.Equal(t, 1, probeCalls)
	assertBundleCollectionPreview(t, second, checkedAt)

	refreshed, err := svc.PreviewSubscriptionRequest(ctx, domain.SubscriptionPreviewRequest{
		Name:    "bundle",
		Refresh: true,
	})
	require.NoError(t, err)
	require.Equal(t, "bypass", refreshed.SnapshotCacheStatus)
	require.Equal(t, 2, probeCalls)
	assertBundleCollectionPreview(t, refreshed, checkedAt)
}

func assertBundleCollectionPreview(t *testing.T, preview *domain.SubscriptionPreviewResult, checkedAt time.Time) {
	t.Helper()
	require.Equal(t, 5, preview.BeforeCount)
	require.Equal(t, 1, preview.AfterCount)
	require.NotNil(t, preview.Probe)
	require.Equal(t, &domain.SubscriptionPreviewProbeSummary{
		TotalCount:  3,
		AliveCount:  1,
		FailedCount: 2,
		Method:      "url_test",
		Core:        "sing-box",
		CheckedAt:   checkedAt,
	}, preview.Probe)
	require.Equal(t, []domain.SubscriptionPreviewInput{
		{
			Index:       0,
			Name:        "healthy",
			Kind:        "subscription",
			RefName:     "healthy",
			Status:      domain.SubscriptionPreviewInputStatusOK,
			BeforeCount: 2,
			AfterCount:  1,
			Probe:       &domain.SubscriptionPreviewInputProbe{AliveCount: 1, FailedCount: 1},
		},
		{
			Index:       1,
			Name:        "zombie",
			Kind:        "subscription",
			RefName:     "zombie",
			Status:      domain.SubscriptionPreviewInputStatusEmpty,
			BeforeCount: 1,
			AfterCount:  0,
			Probe:       &domain.SubscriptionPreviewInputProbe{AliveCount: 0, FailedCount: 1},
		},
		{
			Index:       2,
			Name:        "broken",
			Kind:        "subscription",
			RefName:     "broken",
			Status:      domain.SubscriptionPreviewInputStatusError,
			BeforeCount: 0,
			AfterCount:  0,
			Error:       preview.Inputs[2].Error,
		},
		{
			Index:       3,
			Name:        "healthy",
			Kind:        "subscription",
			RefName:     "healthy",
			Status:      domain.SubscriptionPreviewInputStatusEmpty,
			BeforeCount: 2,
			AfterCount:  0,
		},
	}, preview.Inputs)
	require.NotNil(t, preview.Inputs[2].Error)
	require.Equal(t, string(domain.CodeFileInputNotFound), preview.Inputs[2].Error.Code)

	require.Len(t, preview.Nodes, 5)
	probedRemoved := 0
	dedupedRemoved := 0
	for _, diff := range preview.Nodes {
		require.NotNil(t, diff.InputIndex)
		if diff.After != nil {
			require.Empty(t, diff.After.Meta)
			require.NotNil(t, diff.Probe)
			require.True(t, diff.Probe.Alive)
			require.Equal(t, 42, diff.Probe.DurationMS)
		} else {
			require.Equal(t, "removed", diff.Status)
			if diff.Probe != nil {
				probedRemoved++
				require.False(t, diff.Probe.Alive)
				require.Equal(t, string(domain.CodeProbeTimeout), diff.Probe.ErrorCode)
			} else {
				dedupedRemoved++
			}
		}
	}
	require.Equal(t, 2, probedRemoved)
	require.Equal(t, 2, dedupedRemoved)
}

func TestServicePreviewSubscriptionWithoutProbeOmitsProbeFields(t *testing.T) {
	ctx := context.Background()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name:    "source-a",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "ss://aes-128-gcm:secret@example.com:8388#hk-1",
	}))
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{
		Name: "bundle-no-probe",
		Type: domain.SubscriptionTypeCollection,
		Inputs: []domain.NodeInput{
			{Name: "source-a", Type: "subscription", Ref: domain.ResourceRef{Kind: "subscription", Name: "source-a"}},
		},
	}))

	single, err := svc.PreviewSubscription(ctx, "source-a")
	require.NoError(t, err)
	require.Nil(t, single.Probe)
	require.Empty(t, single.Inputs)
	require.Nil(t, single.Nodes[0].Probe)
	require.Nil(t, single.Nodes[0].InputIndex)

	bundle, err := svc.PreviewSubscription(ctx, "bundle-no-probe")
	require.NoError(t, err)
	require.Nil(t, bundle.Probe)
	require.Len(t, bundle.Inputs, 1)
	require.Nil(t, bundle.Inputs[0].Probe)
	require.NotNil(t, bundle.Nodes[0].InputIndex)
	require.Equal(t, 0, *bundle.Nodes[0].InputIndex)
	require.Nil(t, bundle.Nodes[0].Probe)
}
