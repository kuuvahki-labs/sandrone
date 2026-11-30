package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/metacubex/age"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
	"github.com/kuuvahki-labs/sandrone/internal/store"
)

func (s *Service) PutSubscription(ctx context.Context, sub domain.Subscription) error {
	if s.metaStore == nil {
		return storeUnavailable()
	}
	normalized, err := normalizeSubscription(sub)
	if err != nil {
		return err
	}
	if err := s.metaStore.PutSubscription(ctx, normalized); err != nil {
		return err
	}
	s.invalidateResourceRead(ctx, "subscription", normalized.Name)
	s.logResource(ctx, "put", "subscription", normalized.Name)
	return nil
}

func (s *Service) PutFile(ctx context.Context, file domain.FileSpec) error {
	if err := s.validateFileSpecStructure(file); err != nil {
		return err
	}
	if s.metaStore == nil {
		return storeUnavailable()
	}
	if err := s.metaStore.PutFile(ctx, file); err != nil {
		return err
	}
	s.invalidateResourceRead(ctx, "file", file.Name)
	s.logResource(ctx, "put", "file", file.Name)
	return nil
}

func (s *Service) DeleteSubscription(ctx context.Context, name string) error {
	if s.metaStore == nil {
		return storeUnavailable()
	}
	if err := s.metaStore.DeleteSubscription(ctx, name); err != nil {
		return err
	}
	s.invalidateResourceRead(ctx, "subscription", name)
	s.deleteCacheOwner(ctx, cacheResourceSubscriptions, name)
	s.logResource(ctx, "delete", "subscription", name)
	return nil
}

func (s *Service) DeleteFile(ctx context.Context, name string) error {
	if s.metaStore == nil {
		return storeUnavailable()
	}
	if err := s.metaStore.DeleteFile(ctx, name); err != nil {
		return err
	}
	s.invalidateResourceRead(ctx, "file", name)
	s.deleteCacheOwner(ctx, cacheResourceFiles, name)
	s.logResource(ctx, "delete", "file", name)
	return nil
}

func (s *Service) GetSubscription(ctx context.Context, name string) (*domain.Subscription, error) {
	if s.metaStore == nil {
		return nil, storeUnavailable()
	}
	sub, err := s.loadSubscription(ctx, name)
	if err != nil {
		return nil, err
	}
	return &sub, nil
}

func (s *Service) ListSubscriptions(ctx context.Context) (*domain.ResourceListResult, error) {
	if s.metaStore == nil {
		return nil, storeUnavailable()
	}
	items, err := s.metaStore.ListSubscriptions(ctx)
	if err != nil {
		return nil, err
	}
	return &domain.ResourceListResult{Items: items}, nil
}

func (s *Service) GetFileSpec(ctx context.Context, name string) (*domain.FileSpec, error) {
	if s.metaStore == nil {
		return nil, storeUnavailable()
	}
	file, err := s.loadFileDefinition(ctx, name)
	if err != nil {
		return nil, err
	}
	return &file, nil
}

// GetFileSource resolves the stored file input before typed configuration
// compilation and file-stage processors are applied.
func (s *Service) GetFileSource(ctx context.Context, name string) (*domain.FileDocument, error) {
	spec, err := s.GetFileSpec(ctx, name)
	if err != nil {
		return nil, err
	}
	if err := s.validateFileSpecStructure(*spec); err != nil {
		return nil, err
	}
	ctx = withFileCacheOwner(ctx, spec.Name)
	kind := spec.Kind
	var doc domain.FileDocument
	switch kind {
	case domain.FileKindStatic, domain.FileKindScript:
		doc, _, err = s.resolveFileSource(ctx, *spec)
		doc.Kind = string(kind)
		doc.MediaType = "text/plain; charset=utf-8"
		if kind == domain.FileKindScript {
			doc.MediaType = "text/javascript; charset=utf-8"
		}
	default:
		driver, lookupErr := s.typedFiles.Lookup(kind)
		if lookupErr != nil {
			return nil, lookupErr
		}
		descriptor := driver.Descriptor()
		if strings.TrimSpace(spec.Source.Type) == "" {
			doc = domain.FileDocument{
				Name: spec.Name, Kind: string(kind), MediaType: descriptor.MediaType,
				Content: append([]byte(nil), descriptor.DefaultBase...), Meta: cloneStringMap(spec.Meta),
			}
		} else {
			doc, _, err = s.resolveFileSource(ctx, *spec)
			doc.Kind = string(kind)
			doc.MediaType = descriptor.MediaType
		}
	}
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

func (s *Service) ListFiles(ctx context.Context) (*domain.ResourceListResult, error) {
	if s.metaStore == nil {
		return nil, storeUnavailable()
	}
	items, err := s.metaStore.ListFiles(ctx)
	if err != nil {
		return nil, err
	}
	return &domain.ResourceListResult{Items: items}, nil
}

func (s *Service) CreateShare(ctx context.Context, req domain.ShareCreateRequest) (*domain.ShareCreateResult, error) {
	if s.metaStore == nil {
		return nil, storeUnavailable()
	}
	if err := validateShareTarget(req.TargetKind, req.TargetName); err != nil {
		return nil, err
	}
	if err := validateShareTimeRange(req.ValidFrom, req.ValidUntil); err != nil {
		return nil, err
	}
	ageRecipient := strings.TrimSpace(req.AgeRecipient)
	if err := validateShareAgeRecipient(ageRecipient); err != nil {
		return nil, err
	}
	if err := s.ensureShareTargetExists(ctx, req.TargetKind, req.TargetName); err != nil {
		return nil, err
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		id = newShareID()
	}
	kind := strings.ToLower(strings.TrimSpace(req.TargetKind))
	targetFormat := strings.TrimSpace(req.TargetFormat)
	if kind == "subscription" && targetFormat == "" {
		targetFormat = "base64"
	}
	now := s.now().UTC()
	share := domain.Share{
		ID:           id,
		Name:         strings.TrimSpace(req.Name),
		TargetKind:   kind,
		TargetName:   strings.TrimSpace(req.TargetName),
		TargetFormat: targetFormat,
		ContentType:  strings.TrimSpace(req.ContentType),
		CreatedAt:    now,
		UpdatedAt:    now,
		ValidFrom:    req.ValidFrom.UTC(),
		ValidUntil:   req.ValidUntil.UTC(),
		AgeRecipient: ageRecipient,
		Meta:         cloneStringMap(req.Meta),
	}
	if err := share.ApplyArgs(req.Args); err != nil {
		return nil, err
	}
	if err := s.metaStore.PutShare(ctx, share); err != nil {
		return nil, err
	}
	s.logResource(ctx, "put", "share", share.ID)
	return &domain.ShareCreateResult{
		Share:        share,
		Presentation: PresentShare(share),
	}, nil
}

func (s *Service) ensureShareTargetExists(ctx context.Context, kind string, name string) error {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "file":
		_, err := s.loadFileDefinition(ctx, strings.TrimSpace(name))
		return err
	case "subscription":
		_, err := s.loadSubscription(ctx, strings.TrimSpace(name))
		return err
	default:
		return domain.NewError(domain.CodeInvalidArgument, "unsupported share target kind")
	}
}

func (s *Service) ListShares(ctx context.Context) (*domain.ShareListResult, error) {
	if s.metaStore == nil {
		return nil, storeUnavailable()
	}
	shares, err := s.metaStore.ListShares(ctx)
	if err != nil {
		return nil, err
	}
	presentations := make(map[string]domain.SharePresentation, len(shares))
	for _, share := range shares {
		presentations[share.ID] = PresentShare(share)
	}
	return &domain.ShareListResult{Shares: shares, Presentations: presentations}, nil
}

func (s *Service) GetShare(ctx context.Context, id string) (*domain.Share, error) {
	if s.metaStore == nil {
		return nil, storeUnavailable()
	}
	share, err := s.metaStore.GetShare(ctx, id)
	if err != nil {
		return nil, err
	}
	return &share, nil
}

func (s *Service) UpdateShareArgs(ctx context.Context, id string, args domain.Parameters[string]) (*domain.Share, error) {
	if args == nil {
		return nil, domain.NewError(domain.CodeInvalidArgument, "args array is required")
	}
	return s.UpdateShare(ctx, id, domain.SharePatch{Args: args})
}

func (s *Service) UpdateShare(ctx context.Context, id string, patch domain.SharePatch) (*domain.Share, error) {
	if s.metaStore == nil {
		return nil, storeUnavailable()
	}
	if patch.Name == nil && patch.TargetKind == nil && patch.TargetName == nil && patch.TargetFormat == nil &&
		patch.ContentType == nil && patch.ValidFrom == nil && patch.ValidUntil == nil && patch.AgeRecipient == nil && patch.Args == nil {
		return nil, domain.NewError(domain.CodeInvalidArgument, "share patch must contain at least one field")
	}
	share, err := s.metaStore.UpdateShare(ctx, id, func(share *domain.Share, raw store.Store) error {
		for _, field := range []struct {
			value  *string
			target *string
		}{
			{patch.Name, &share.Name}, {patch.TargetKind, &share.TargetKind}, {patch.TargetName, &share.TargetName},
			{patch.TargetFormat, &share.TargetFormat}, {patch.ContentType, &share.ContentType}, {patch.AgeRecipient, &share.AgeRecipient},
		} {
			if field.value != nil {
				*field.target = strings.TrimSpace(*field.value)
			}
		}
		if patch.TargetKind != nil {
			share.TargetKind = strings.ToLower(share.TargetKind)
		}
		if (patch.TargetKind != nil || patch.TargetFormat != nil) && share.TargetKind == "subscription" && share.TargetFormat == "" {
			share.TargetFormat = "base64"
		}
		for _, field := range []struct {
			name   string
			value  *string
			target *time.Time
		}{
			{"valid_from", patch.ValidFrom, &share.ValidFrom}, {"valid_until", patch.ValidUntil, &share.ValidUntil},
		} {
			if field.value == nil {
				continue
			}
			*field.target = time.Time{}
			if *field.value != "" {
				parsed, err := time.Parse(time.RFC3339, *field.value)
				if err != nil {
					return domain.WrapError(domain.CodeInvalidArgument, "share "+field.name+" must be an RFC 3339 time or empty string", err)
				}
				*field.target = parsed.UTC()
			}
		}
		if err := validateShareTarget(share.TargetKind, share.TargetName); err != nil {
			return err
		}
		if err := validateShareTimeRange(share.ValidFrom, share.ValidUntil); err != nil {
			return err
		}
		if err := validateShareAgeRecipient(share.AgeRecipient); err != nil {
			return err
		}
		if patch.TargetKind != nil || patch.TargetName != nil {
			meta := store.NewMetaStore(raw)
			switch share.TargetKind {
			case "file":
				if _, err := meta.GetFile(ctx, share.TargetName); err != nil {
					return err
				}
			case "subscription":
				if _, err := meta.GetSubscription(ctx, share.TargetName); err != nil {
					return err
				}
			}
		}
		if patch.Args != nil {
			if err := share.ApplyArgs(patch.Args); err != nil {
				return err
			}
		}
		share.UpdatedAt = s.now().UTC()
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.logResource(ctx, "update", "share", id)
	return &share, nil
}

func (s *Service) DeleteShare(ctx context.Context, id string) error {
	if s.metaStore == nil {
		return storeUnavailable()
	}
	if err := s.metaStore.DeleteShare(ctx, id); err != nil {
		return err
	}
	s.logResource(ctx, "delete", "share", id)
	return nil
}

func (s *Service) logResource(ctx context.Context, action string, resourceType string, resourceName string) {
	message := "service resource updated"
	if action == "delete" {
		message = "service resource deleted"
	}
	s.log(ctx, slog.LevelInfo, message,
		"operation", action+"_resource",
		"resource_type", resourceType,
		"resource_name", strings.TrimSpace(resourceName),
	)
}

func (s *Service) RenderShare(ctx context.Context, req domain.ShareRenderRequest) (*domain.ShareRenderResult, error) {
	if s.metaStore == nil {
		return nil, storeUnavailable()
	}
	share, err := s.metaStore.GetShare(ctx, strings.TrimSpace(req.ID))
	if err != nil {
		return nil, err
	}
	if !shareCurrentlyValid(share, s.now()) {
		return nil, os.ErrNotExist
	}
	if err := share.Args.Validate(); err != nil {
		return nil, err
	}
	args := share.Args.Values()
	maps.Copy(args, req.Request.Args)
	req.Request.Args = args
	var out domain.ShareRenderResult
	var finalFileName string
	var format string
	switch strings.ToLower(strings.TrimSpace(share.TargetKind)) {
	case "file":
		result, err := s.GetFile(ctx, domain.FileRequest{Name: share.TargetName, Request: req.Request})
		if err != nil {
			return nil, err
		}
		out.ContentType = firstNonEmptyString(share.ContentType, result.Response.Headers["Content-Type"], result.ContentType, "application/octet-stream")
		out.Body = append([]byte{}, result.Content...)
		out.Headers = cloneStringMap(result.Response.Headers)
		out.Status = result.Response.Status
		finalFileName = result.File.Name
	case "subscription":
		format = strings.TrimSpace(req.Format)
		if format == "" {
			format = strings.TrimSpace(share.TargetFormat)
		}
		if format == "" {
			format = "base64"
		}
		result, err := s.RenderSubscription(ctx, share.TargetName, format, req.Request)
		if err != nil {
			return nil, err
		}
		out.ContentType = firstNonEmptyString(share.ContentType, result.ContentType, "application/octet-stream")
		out.Body = append([]byte{}, result.Body...)
	default:
		return nil, domain.NewError(domain.CodeInvalidArgument, "unsupported share target kind")
	}
	if share.AgeRecipient != "" {
		if err := encryptShareResult(&out, share.AgeRecipient); err != nil {
			return nil, err
		}
	}
	filename := shareResponseFilename(share, finalFileName, format)
	if req.PresentedFilename != "" && req.PresentedFilename != filename {
		return nil, domain.NewError(domain.CodeInvalidArgument, "share filename does not match the requested format")
	}
	setShareContentDisposition(&out, filename)
	return &out, nil
}

func encryptShareResult(result *domain.ShareRenderResult, recipientText string) error {
	recipient, err := age.ParseX25519Recipient(recipientText)
	if err != nil {
		return domain.WrapError(domain.CodeInvalidArgument, "parse share age recipient", err)
	}
	originalContentType := result.ContentType
	var encrypted bytes.Buffer
	writer, err := age.Encrypt(&encrypted, recipient)
	if err != nil {
		return domain.WrapError(domain.CodeRenderFailed, "initialize share age encryption", err)
	}
	if _, err := writer.Write(result.Body); err != nil {
		return domain.WrapError(domain.CodeRenderFailed, "encrypt shared content", err)
	}
	if err := writer.Close(); err != nil {
		return domain.WrapError(domain.CodeRenderFailed, "finalize share age encryption", err)
	}
	result.Body = encrypted.Bytes()
	result.ContentType = "application/age"
	if result.Headers == nil {
		result.Headers = map[string]string{}
	}
	result.Headers["X-Sandrone-Original-Content-Type"] = originalContentType
	result.Headers["Content-Type"] = "application/age"
	return nil
}

func (s *Service) Inspect(ctx context.Context) (*domain.InspectResult, error) {
	capabilityList, err := s.ListFormatCapabilities(ctx)
	if err != nil {
		return nil, err
	}

	result := &domain.InspectResult{
		Formats:    domain.InspectFormats{Parse: []string{}, Render: []string{}},
		Processors: domain.InspectProcessors{Nodes: []string{}, File: []string{}},
		FileKinds:  []domain.FileKind{},
		Probe:      domain.InspectProbe{Methods: []domain.ProbeMethod{}, Backends: []domain.ProbeBackendSummary{}},
		Store:      domain.InspectStore{Configured: s.metaStore != nil},
	}
	for _, capability := range capabilityList.Items {
		switch capability.Direction {
		case domain.CapabilityDirectionParse:
			result.Formats.Parse = append(result.Formats.Parse, capability.Format)
		case domain.CapabilityDirectionRender:
			result.Formats.Render = append(result.Formats.Render, capability.Format)
		}
	}
	for _, descriptor := range s.registry.PublicDescriptors() {
		switch descriptor.Stage {
		case domain.StageNodes:
			result.Processors.Nodes = append(result.Processors.Nodes, descriptor.Type)
		case domain.StageFile:
			result.Processors.File = append(result.Processors.File, descriptor.Type)
		}
	}
	for _, capability := range s.FileKindCapabilities() {
		result.FileKinds = append(result.FileKinds, capability.Kind)
	}
	if inspector, ok := s.prober.(interface {
		BackendSummary() []domain.ProbeBackendSummary
	}); ok {
		result.Probe.Backends = inspector.BackendSummary()
		seenMethods := map[domain.ProbeMethod]bool{}
		for _, backend := range result.Probe.Backends {
			if !seenMethods[backend.Method] {
				seenMethods[backend.Method] = true
				result.Probe.Methods = append(result.Probe.Methods, backend.Method)
			}
		}
		sort.Slice(result.Probe.Methods, func(i, j int) bool { return result.Probe.Methods[i] < result.Probe.Methods[j] })
	}
	if s.metaStore == nil {
		return result, nil
	}
	subscriptions, err := s.metaStore.ListSubscriptions(ctx)
	if err != nil {
		return nil, fmt.Errorf("inspect subscriptions: %w", err)
	}
	files, err := s.metaStore.ListFiles(ctx)
	if err != nil {
		return nil, fmt.Errorf("inspect files: %w", err)
	}
	subscriptionCount, fileCount := len(subscriptions), len(files)
	result.Store.Subscriptions = &subscriptionCount
	result.Store.Files = &fileCount
	return result, nil
}
func (s *Service) prepareReport(kind string, report domain.Report) domain.Report {
	if report.Kind == "" {
		report.Kind = kind
	}
	if report.Status == "" {
		report.Status = "ok"
	}
	if report.CreatedAt.IsZero() {
		report.CreatedAt = s.now().UTC()
	}
	if len(report.Refs) == 0 && len(report.Dependencies) > 0 {
		report.Refs = append([]domain.ResourceRef{}, report.Dependencies...)
	}
	for _, warning := range report.Warnings {
		if warning.Code == "lossy" || strings.Contains(warning.Code, "loss") || strings.Contains(warning.Code, "unsupported") {
			report.Lossy = true
			break
		}
	}
	if report.Render.LostFields > 0 {
		report.Lossy = true
	}
	return report
}
func validateShareTarget(kind, name string) error {
	kind = strings.ToLower(strings.TrimSpace(kind))
	name = strings.TrimSpace(name)
	switch kind {
	case "file", "subscription":
	default:
		return domain.NewError(domain.CodeInvalidArgument, "share target_kind must be file or subscription")
	}
	if name == "" {
		return domain.NewError(domain.CodeInvalidArgument, "share target_name is required")
	}
	return nil
}

func validateShareTimeRange(from, until time.Time) error {
	if !from.IsZero() && !until.IsZero() && !from.Before(until) {
		return domain.NewError(domain.CodeInvalidArgument, "share valid_from must be before valid_until")
	}
	return nil
}

func validateShareAgeRecipient(recipient string) error {
	if recipient != "" {
		if _, err := age.ParseX25519Recipient(recipient); err != nil {
			return domain.WrapError(domain.CodeInvalidArgument, "share age_recipient must be one X25519 public key", err)
		}
	}
	return nil
}

func shareCurrentlyValid(share domain.Share, now time.Time) bool {
	now = now.UTC()
	if !share.ValidFrom.IsZero() && now.Before(share.ValidFrom.UTC()) {
		return false
	}
	if !share.ValidUntil.IsZero() && !now.Before(share.ValidUntil.UTC()) {
		return false
	}
	return true
}

func newShareID() string {
	var suffix [6]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return fmt.Sprintf("sh_%d", time.Now().UnixNano())
	}
	return "sh_" + hex.EncodeToString(suffix[:])
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
