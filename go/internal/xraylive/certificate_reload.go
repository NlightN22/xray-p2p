package xraylive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/NlightN22/xray-p2p/go/internal/apply"
	"github.com/NlightN22/xray-p2p/go/internal/layout"
	"github.com/NlightN22/xray-p2p/go/internal/logging"
	"github.com/NlightN22/xray-p2p/go/internal/runtimeapply"
	"github.com/NlightN22/xray-p2p/go/internal/xrayapi"
)

// CertificateReload replaces the inbounds that serve a certificate file whose
// content changed. The configuration stays the same, so no config diff shows it.
type CertificateReload struct {
	// CertificateFile selects the inbounds; its new content is already in place.
	CertificateFile string
	// Artifacts are compiled with the new certificate.
	Artifacts Artifacts
	// Restore puts the previous certificate files back.
	Restore func() error
	// Verify proves that the replaced inbounds present the new certificate.
	Verify func(context.Context, []map[string]any) error
}

// ReloadCertificate uses HandlerService RemoveInbound and AddInbound. On any
// failure the files and the inbounds return to their previous state. It reports
// ServiceLayerRequired when no inbound serves the file.
func ReloadCertificate(ctx context.Context, opts Options, reload CertificateReload) (RuntimeApplyResult, error) {
	req, err := apply.NewRequest(opts.Role)
	if err != nil {
		return RuntimeApplySkipped, err
	}
	failed := func(cause error) (RuntimeApplyResult, error) {
		if restoreErr := reload.Restore(); restoreErr != nil {
			cause = fmt.Errorf("%w; restore certificate files: %v", cause, restoreErr)
		}
		return RuntimeApplyFailed, cause
	}
	current, err := os.ReadFile(filepath.Join(opts.LiveDir, layout.XrayConfigFileName))
	if err != nil {
		return failed(fmt.Errorf("read live xray config: %w", err))
	}
	artifacts := reload.Artifacts
	normalized, err := preserveCurrentAPIListen(current, artifacts.XrayJSON)
	if err != nil {
		return failed(err)
	}
	if normalized != nil {
		artifacts.XrayJSON = normalized
	}
	diff, err := runtimeapply.ClassifyXrayConfigDiff(current, artifacts.XrayJSON)
	if err != nil {
		return failed(err)
	}
	if diff.Kind != runtimeapply.DiffNoop {
		return failed(errors.New("the server configuration has changes that are not applied yet"))
	}
	inbounds, err := inboundsServing(current, reload.CertificateFile)
	if err != nil {
		return failed(err)
	}
	if len(inbounds) == 0 {
		return RuntimeApplyServiceLayerRequired, nil
	}
	replace := runtimeapply.Diff{Kind: runtimeapply.DiffInboundOnly}
	for _, inbound := range inbounds {
		// Nothing is removed unless everything can be added again.
		if _, err := xrayapi.InboundFromMap(inbound); err != nil {
			return failed(fmt.Errorf("inbound cannot be replaced through the API: %w", err))
		}
		if runtimeapply.HasReverseUsers(inbound) {
			return RuntimeApplyServiceLayerRequired, nil
		}
		tag, _ := inbound["tag"].(string)
		change := runtimeapply.InboundChange{Tag: tag, Inbound: inbound}
		replace.RemovedInbounds = append(replace.RemovedInbounds, change)
		replace.RemovedInboundTags = append(replace.RemovedInboundTags, tag)
		replace.AddedInbounds = append(replace.AddedInbounds, change)
	}
	address, err := xrayapi.APIListenFromConfig(current)
	if err != nil || strings.TrimSpace(address) == "" {
		return failed(errors.Join(errors.New("xray API listen address is unknown"), err))
	}
	factory := opts.NewInbound
	if factory == nil {
		factory = DefaultInboundApplierFactory
	}
	applier, closeApplier, err := factory(ctx, address)
	if err != nil {
		return failed(err)
	}
	defer func() {
		if closeApplier != nil {
			_ = closeApplier()
		}
	}()
	rollback := func(cause error) (RuntimeApplyResult, error) {
		result, cause := failed(cause)
		for _, inbound := range inbounds {
			tag, _ := inbound["tag"].(string)
			_ = applier.RemoveInbound(ctx, tag)
			if err := applier.AddInbound(ctx, inbound); err != nil {
				cause = fmt.Errorf("%w; runtime rollback of %s failed: %v", cause, tag, err)
			}
		}
		writeRuntimeApplyError(opts, req, cause)
		return result, cause
	}
	if err := runtimeapply.ApplyInboundDiff(ctx, applier, replace); err != nil {
		return rollback(err)
	}
	if err := reload.Verify(ctx, inbounds); err != nil {
		return rollback(fmt.Errorf("runtime verification failed: %w", err))
	}
	if err := publishLiveArtifacts(opts, artifacts); err != nil {
		return rollback(err)
	}
	cleanupRuntimeApplyMarkers(opts, req)
	logging.Info("runtime certificate apply completed", "role", opts.Role, "inbounds", len(inbounds))
	return RuntimeApplyApplied, nil
}

func inboundsServing(config []byte, certificateFile string) ([]map[string]any, error) {
	var doc struct {
		Inbounds []map[string]any `json:"inbounds"`
	}
	if err := json.Unmarshal(config, &doc); err != nil {
		return nil, fmt.Errorf("parse live xray config: %w", err)
	}
	want := filepath.Clean(filepath.FromSlash(certificateFile))
	var result []map[string]any
	for _, inbound := range doc.Inbounds {
		stream, _ := inbound["streamSettings"].(map[string]any)
		settings, _ := stream["tlsSettings"].(map[string]any)
		certificates, _ := settings["certificates"].([]any)
		for _, raw := range certificates {
			entry, _ := raw.(map[string]any)
			path, _ := entry["certificateFile"].(string)
			// Windows paths differ only in case between writers.
			if path != "" && strings.EqualFold(filepath.Clean(filepath.FromSlash(path)), want) {
				result = append(result, inbound)
				break
			}
		}
	}
	return result, nil
}
